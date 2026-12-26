package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizeDownloadURL(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"https://a.com/x.zip", "https://a.com/x.zip", false},
		{"  http://a.com/x.zip  ", "http://a.com/x.zip", false},
		{"a.com/x.zip", "http://a.com/x.zip", false},
		{"", "", true},
		{"   ", "", true},
		{"ftp://a.com/x.zip", "", true},
		{"file:///C:/x.zip", "", true},
	}
	for _, c := range cases {
		got, err := normalizeDownloadURL(c.in)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%q 应该报错，实际得到 %q", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q 报错: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("%q → %q，want %q", c.in, got, c.want)
		}
	}
}

func TestDispositionFileName(t *testing.T) {
	cases := []struct{ cd, want string }{
		{`attachment; filename="report.pdf"`, "report.pdf"},
		{`attachment; filename=报告.zip`, "报告.zip"},
		{`attachment; filename*=UTF-8''%E4%B8%AD%E6%96%87.zip`, "中文.zip"},
		{`attachment; filename="a.zip"; size=12`, "a.zip"},
	}
	for _, c := range cases {
		if got := dispositionFileName(c.cd); got != c.want {
			t.Fatalf("%q → %q，want %q", c.cd, got, c.want)
		}
	}
}

// waitDownload 等这一条跑完（成功/失败/取消都算跑完）。
func waitDownload(t *testing.T, a *App, id int64) DownloadTask {
	t.Helper()
	for i := 0; i < 300; i++ {
		for _, d := range a.ListDownloads() {
			if d.ID == id && d.Status != dlRunning {
				return d
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("下载任务 %d 一直没结束", id)
	return DownloadTask{}
}

func TestDownloadToSubFolder(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "资料库")
	if err := os.MkdirAll(filepath.Join(lib, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "资料库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := strings.Repeat("onlyforyou-", 200000) // ≈2.2 MB
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="资料.zip"`)
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write([]byte(payload))
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/get", 1, "a/b", 4, "")
	if err != nil {
		t.Fatalf("StartDownload: %v", err)
	}
	if task.Status != dlRunning || task.Sub != "a/b" {
		t.Fatalf("任务初始状态不对: %+v", task)
	}

	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载没成功: %+v", got)
	}
	if got.Total != int64(len(payload)) || got.Done != int64(len(payload)) {
		t.Fatalf("字节数不对: done=%d total=%d want=%d", got.Done, got.Total, len(payload))
	}
	if got.FileName != "资料.zip" {
		t.Fatalf("文件名应取 Content-Disposition，实际 %q", got.FileName)
	}

	// 落盘位置：lib/a/b/资料.zip，内容一致
	saved := filepath.Join(lib, "a", "b", "资料.zip")
	buf, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("文件没落到子目录: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("文件内容不一致，%d vs %d 字节", len(buf), len(payload))
	}

	// 档案：source=download、rel_path 带子目录、能按子路径查出来
	var source, rel string
	if err := a.db.QueryRow("SELECT source, rel_path FROM files WHERE id = ?", got.FileID).Scan(&source, &rel); err != nil {
		t.Fatalf("档案没建: %v", err)
	}
	if source != "download" {
		t.Fatalf("source = %q，want download", source)
	}
	if rel != "a/b/资料.zip" {
		t.Fatalf("rel_path = %q，want a/b/资料.zip", rel)
	}

	// 历史记录：新的在前，第一条就是刚才这条
	list := a.ListDownloads()
	if len(list) != 1 || list[0].ID != task.ID {
		t.Fatalf("历史记录不对: %+v", list)
	}
}

// 内容相同的照存不误：另起名字，原来的一个字节都不动，只给一句提示
func TestDownloadSameContentSavedAside(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	payload := "同一个文件的内容"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write([]byte(payload))
	}))
	defer srv.Close()

	first, err := a.StartDownload(srv.URL+"/one.txt", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := waitDownload(t, a, first.ID); d.Status != dlDone {
		t.Fatalf("第一次下载失败: %+v", d)
	}

	second, err := a.StartDownload(srv.URL+"/two.txt", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	d := waitDownload(t, a, second.ID)
	if d.Status != dlDone {
		t.Fatalf("第二次下载状态 %q，应记为已完成", d.Status)
	}
	if d.Note == "" {
		t.Fatal("内容重复时该给一句提示，实际 Note 为空")
	}
	// 两份都在，且内容都对
	entries, _ := os.ReadDir(lib)
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, e.Name())
		}
	}
	if len(files) != 2 {
		t.Fatalf("内容重复也要存下来，目录里应有 2 个文件，实际 %d 个：%v", len(files), files)
	}
	for _, name := range files {
		buf, err := os.ReadFile(filepath.Join(lib, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(buf) != payload {
			t.Fatalf("%s 的内容不对", name)
		}
	}
}

func TestDownloadCancelLeavesNothing(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	// 慢速服务器：每 20ms 吐 32KB，足够在下载中途按下取消
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(8*1024*1024))
		chunk := make([]byte, 32*1024)
		for i := 0; i < 256; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/big.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	// 等它真的开始写数据
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		list := a.ListDownloads()
		if len(list) == 1 && list[0].Done > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := a.CancelDownload(task.ID); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlCanceled {
		t.Fatalf("状态 = %q，want canceled（%s）", got.Status, got.Error)
	}

	// 等一小会儿让写盘的临时文件删干净，再确认目录里什么都没留下
	time.Sleep(150 * time.Millisecond)
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		t.Fatalf("取消后目录里不该有残留，发现 %q", e.Name())
	}
	var n int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("取消的下载不该建档，档案里有 %d 条", n)
	}
}

func TestDownloadBadHost(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	task, err := a.StartDownload("http://这个域名不存在.invalid/x.zip", 1, "", 4, "")
	if err != nil {
		t.Fatalf("建任务不该失败: %v", err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlFailed || got.Error == "" {
		t.Fatalf("应失败并带错误说明，实际 %+v", got)
	}
}

func TestDownloadRejectsBadTarget(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	if _, err := a.StartDownload("https://example.com/a.zip", 0, "", 4, ""); err == nil {
		t.Fatal("没选文件夹应该报错")
	}
	if _, err := a.StartDownload("https://example.com/a.zip", 999, "", 4, ""); err == nil {
		t.Fatal("文件夹不存在应该报错")
	}
	if _, err := a.StartDownload("不是链接", 1, "", 4, ""); err == nil {
		t.Fatal("非法链接应该报错")
	}
}
