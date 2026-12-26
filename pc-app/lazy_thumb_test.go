package main

// 缩略图「按需生成」：
//   - 建档（接管目录）时一张都不生成；
//   - 只有列表真正查出来、要显示给用户的文件才排队；
//   - 同一个文件重复翻页不会重复排队。

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestThumbsOnlyOnListQuery(t *testing.T) {
	lib := t.TempDir()
	for _, n := range []string{"一.jpg", "二.jpg", "三.jpg"} {
		makeJPEG(t, filepath.Join(lib, n), 320, 240)
	}
	for _, n := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(lib, n), []byte("text"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	// 只开一个缓冲通道，不启动 worker：这样能直接看到「谁被排了队」，而不会被立刻消费
	a.thumbCh = make(chan int64, 100)

	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '懒加载测试', 'linked', ?)`, lib, pathKey(lib), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()

	if _, err := a.scanDir(dirID); err != nil {
		t.Fatal(err)
	}
	if n := len(a.thumbCh); n != 0 {
		t.Fatalf("建档时不应该生成缩略图，实际排了 %d 个", n)
	}
	if entries, _ := os.ReadDir(a.thumbDir); len(entries) != 0 {
		t.Fatalf("建档后缩略图目录应该是空的，实际 %d 个文件", len(entries))
	}

	// 第一次打开列表：5 个文件里有 3 张图 → 只排这 3 个
	if _, err := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 60}); err != nil {
		t.Fatal(err)
	}
	if n := len(a.thumbCh); n != 3 {
		t.Fatalf("列表查出来后应该只排 3 张图，实际 %d", n)
	}

	// 再刷一次列表：不能重复排队
	if _, err := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 60}); err != nil {
		t.Fatal(err)
	}
	if n := len(a.thumbCh); n != 3 {
		t.Fatalf("重复刷新列表不应重复排队，实际 %d", n)
	}

	// 每次翻页只排这一页出现的文件
	drain := func() int {
		n := 0
		for {
			select {
			case <-a.thumbCh:
				n++
			default:
				return n
			}
		}
	}
	drain()
	for _, id := range []int64{} {
		_ = id
	}
	// 把队列清空 + 清掉去重记录，模拟「新的一页」
	a.thumbMu.Lock()
	a.thumbQueued = map[int64]bool{}
	a.thumbMu.Unlock()

	page, err := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	wantImages := 0
	for _, it := range page.Items {
		if it.Kind == "image" {
			wantImages++
		}
	}
	if n := drain(); n != wantImages {
		t.Fatalf("只应该给这一页里的 %d 张图排队，实际 %d", wantImages, n)
	}
}

// 生成失败（坏图）之后不再反复重试，避免每次翻页都白跑一遍解码。
func TestThumbsSkipFailed(t *testing.T) {
	lib := t.TempDir()
	bad := filepath.Join(lib, "坏图.jpg")
	if err := os.WriteFile(bad, bytes.Repeat([]byte("not-an-image"), 10), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	a.thumbCh = make(chan int64, 10)
	os.MkdirAll(a.thumbDir, 0o755)

	res, _ := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '坏图测试', 'linked', ?)`, lib, pathKey(lib), time.Now().Unix())
	dirID, _ := res.LastInsertId()
	if _, err := a.scanDir(dirID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 10}); err != nil {
		t.Fatal(err)
	}
	if n := len(a.thumbCh); n != 1 {
		t.Fatalf("第一次应该排 1 个，实际 %d", n)
	}
	var id int64
	select {
	case id = <-a.thumbCh:
	default:
		t.Fatal("队列里没有 id")
	}
	// 直接处理它（没有 ffmpeg 兜底时会标记 failed）
	a.processThumb(id)
	a.doneThumb(id)

	var status string
	a.db.QueryRow("SELECT thumb_status FROM files WHERE id = ?", id).Scan(&status)
	if status != "failed" {
		t.Skipf("这张图意外生成成功（status=%s），跳过后续断言", status)
	}
	if _, err := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 10}); err != nil {
		t.Fatal(err)
	}
	if n := len(a.thumbCh); n != 0 {
		t.Fatalf("failed 的文件不应该再自动排队，实际 %d", n)
	}
}
