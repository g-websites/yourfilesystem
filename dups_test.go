package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 扫描时识别重复文件：只有「大小撞车」的候选才算 MD5，大小唯一的文件绝不读盘。
func TestScanFindsDuplicates(t *testing.T) {
	dir := t.TempDir()

	// 一模一样的两份（大小相同、内容相同）
	same := bytes.Repeat([]byte("same-content-"), 500)
	mustWrite(t, filepath.Join(dir, "歌曲.mp3"), same)
	mustWrite(t, filepath.Join(dir, "歌曲 - 副本.mp3"), same)

	// 大小相同但内容不同：不能算重复
	a := bytes.Repeat([]byte("AAAA"), 100)
	b := bytes.Repeat([]byte("BBBB"), 100)
	mustWrite(t, filepath.Join(dir, "同大小1.txt"), a)
	mustWrite(t, filepath.Join(dir, "同大小2.txt"), b)

	// 大小独一无二：正常情况应该连 MD5 都不用算
	mustWrite(t, filepath.Join(dir, "独一份.mp4"), []byte("unique-size-file"))

	app := &App{dataDir: t.TempDir()}
	if err := app.initDB(); err != nil {
		t.Fatal(err)
	}
	defer app.db.Close()

	res, err := app.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '重复测试', 'linked', ?)`, dir, pathKey(dir), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()

	if _, err := app.scanDir(dirID); err != nil {
		t.Fatalf("scanDir: %v", err)
	}

	// 大小不撞车的文件不应该有 MD5（证明没有全量读盘）
	var uniqueMD5 string
	if err := app.db.QueryRow("SELECT md5 FROM files WHERE name = '独一份.mp4'").Scan(&uniqueMD5); err != nil {
		t.Fatal(err)
	}
	if uniqueMD5 != "" {
		t.Fatalf("大小唯一的文件不该算 MD5，实际 %q", uniqueMD5)
	}

	dup, err := app.ListDuplicates(dirID)
	if err != nil {
		t.Fatalf("ListDuplicates: %v", err)
	}
	if len(dup.Groups) != 1 {
		t.Fatalf("应该只有 1 组重复，实际 %d 组", len(dup.Groups))
	}
	g := dup.Groups[0]
	if len(g.Files) != 2 {
		t.Fatalf("这一组应该有 2 个文件，实际 %d", len(g.Files))
	}
	if g.Size != int64(len(same)) {
		t.Fatalf("组大小 = %d，期望 %d", g.Size, len(same))
	}
	if dup.Redundant != 1 {
		t.Fatalf("多余副本 = %d，期望 1", dup.Redundant)
	}
	if dup.WastedBytes != int64(len(same)) {
		t.Fatalf("可释放空间 = %d，期望 %d", dup.WastedBytes, len(same))
	}
	for _, f := range g.Files {
		if f.Name != "歌曲.mp3" && f.Name != "歌曲 - 副本.mp3" {
			t.Fatalf("分组里混进了不该有的文件：%s", f.Name)
		}
		if !f.Dup || f.DupCount != 2 {
			t.Fatalf("分组文件标记不对：%+v", f)
		}
	}

	// 列表页也要带标记（同一个文件夹内部比较）
	list, err := app.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 60})
	if err != nil {
		t.Fatal(err)
	}
	marked := 0
	for _, f := range list.Items {
		if f.Dup {
			marked++
			if f.DupCount != 2 {
				t.Fatalf("%s 的副本数 = %d", f.Name, f.DupCount)
			}
		}
	}
	if marked != 2 {
		t.Fatalf("列表里应该有 2 个文件带重复标记，实际 %d", marked)
	}

	// 删掉多余的那份之后，这一组就消失了
	var victim int64
	for _, f := range g.Files {
		if f.Name == "歌曲 - 副本.mp3" {
			victim = f.ID
		}
	}
	if victim == 0 {
		t.Fatal("没找到要删的副本")
	}
	if err := app.DeleteFiles([]int64{victim}, true); err != nil {
		t.Fatalf("DeleteFiles: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "歌曲 - 副本.mp3")); !os.IsNotExist(err) {
		t.Fatalf("磁盘上的副本没被删掉：%v", err)
	}
	dup2, err := app.ListDuplicates(dirID)
	if err != nil {
		t.Fatal(err)
	}
	if len(dup2.Groups) != 0 || dup2.Redundant != 0 {
		t.Fatalf("删完之后不该再有重复：%+v", dup2)
	}
}

// 文件内容变了（大小或修改时间变化）要重算 MD5，不能拿旧指纹冒充。
func TestScanResetsMD5WhenFileChanges(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.bin"), bytes.Repeat([]byte("x"), 300))
	mustWrite(t, filepath.Join(dir, "b.bin"), bytes.Repeat([]byte("x"), 300))

	app := &App{dataDir: t.TempDir()}
	if err := app.initDB(); err != nil {
		t.Fatal(err)
	}
	defer app.db.Close()
	res, _ := app.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '变化测试', 'linked', ?)`, dir, pathKey(dir), time.Now().Unix())
	dirID, _ := res.LastInsertId()
	if _, err := app.scanDir(dirID); err != nil {
		t.Fatal(err)
	}
	dup, _ := app.ListDuplicates(dirID)
	if len(dup.Groups) != 1 {
		t.Fatalf("两份相同内容应该成一组，实际 %d 组", len(dup.Groups))
	}

	// 改掉其中一份的内容（大小不变，只变内容），扫描后指纹必须重算
	p := filepath.Join(dir, "b.bin")
	mustWrite(t, p, bytes.Repeat([]byte("y"), 300))
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
	if _, err := app.scanDir(dirID); err != nil {
		t.Fatal(err)
	}
	var md5b string
	if err := app.db.QueryRow("SELECT md5 FROM files WHERE name = 'b.bin'").Scan(&md5b); err != nil {
		t.Fatal(err)
	}
	want, _ := fileMD5(p)
	if md5b != want {
		t.Fatalf("文件变了之后 MD5 应该重算：得到 %q，期望 %q", md5b, want)
	}
	dup2, _ := app.ListDuplicates(dirID)
	if len(dup2.Groups) != 0 {
		t.Fatalf("内容已经不同了，不该还算重复：%+v", dup2)
	}
}

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
