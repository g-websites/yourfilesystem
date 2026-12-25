package main

// 垃圾清理：扫描统计、清理、安全拦截

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mkJunk 造一棵「垃圾」目录：两个文件 + 一个子目录带一个文件
func mkJunk(t *testing.T, root string) int64 {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeBytes(t, filepath.Join(root, "a.txt"), 1000)
	writeBytes(t, filepath.Join(root, "b.bin"), 2000)
	writeBytes(t, filepath.Join(root, "sub", "c.tmp"), 4000)
	return 7000
}

func writeBytes(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.WriteFile(path, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestJunkAddAndList(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	junk := t.TempDir()
	d, err := a.addJunkDirPath(junk)
	if err != nil {
		t.Fatal(err)
	}
	if d.Path != filepath.Clean(junk) {
		t.Fatalf("路径不对：%q", d.Path)
	}
	if d.Size != -1 {
		t.Fatalf("刚加的还没扫描，size 该是 -1，实际 %d", d.Size)
	}
	// 重复加要拒掉
	if _, err := a.addJunkDirPath(junk); err == nil {
		t.Fatal("同一个目录不该加两次")
	}

	// 备注能改能读
	if err := a.SetJunkDirNote(d.ID, "  某软件缓存  "); err != nil {
		t.Fatal(err)
	}
	list, err := a.ListJunkDirs()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Note != "某软件缓存" {
		t.Fatalf("备注没存住：%+v", list)
	}

	// 移除只删记录，目录还在
	if err := a.RemoveJunkDir(d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(junk); err != nil {
		t.Fatal("移除记录不该动磁盘上的目录")
	}
	list, _ = a.ListJunkDirs()
	if len(list) != 0 {
		t.Fatalf("移除后列表该空，实际 %d 条", len(list))
	}
}

func TestJunkScanCounts(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	j1 := filepath.Join(t.TempDir(), "缓存A")
	j2 := filepath.Join(t.TempDir(), "缓存B")
	want1 := mkJunk(t, j1)
	os.MkdirAll(j2, 0o755)
	writeBytes(t, filepath.Join(j2, "x.log"), 300)

	if _, err := a.addJunkDirPath(j1); err != nil {
		t.Fatal(err)
	}
	if _, err := a.addJunkDirPath(j2); err != nil {
		t.Fatal(err)
	}

	list, err := a.ScanJunkDirs()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 条，实际 %d", len(list))
	}
	// 最大的排最上面
	if !strings.HasSuffix(list[0].Path, "缓存A") {
		t.Fatalf("该按占用从大到小排，第一个是 %q", list[0].Path)
	}
	if list[0].Size != want1 {
		t.Fatalf("大小算错：%d，应为 %d", list[0].Size, want1)
	}
	if list[0].Files != 3 || list[0].Dirs != 1 {
		t.Fatalf("文件/目录数不对：files=%d dirs=%d", list[0].Files, list[0].Dirs)
	}
	if list[1].Size != 300 || list[1].Files != 1 {
		t.Fatalf("第二个算错：%+v", list[1])
	}
}

func TestJunkSingleClean(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	j1 := filepath.Join(t.TempDir(), "缓存A")
	j2 := filepath.Join(t.TempDir(), "缓存B")
	total1 := mkJunk(t, j1)
	os.MkdirAll(j2, 0o755)
	writeBytes(t, filepath.Join(j2, "keep.log"), 300)
	d1, _ := a.addJunkDirPath(j1)
	if _, err := a.addJunkDirPath(j2); err != nil {
		t.Fatal(err)
	}

	res, err := a.CleanJunkDirs([]int64{d1.ID})
	if err != nil {
		t.Fatal(err)
	}
	if res.Freed != total1 {
		t.Fatalf("释放字节数不对：%d，应为 %d", res.Freed, total1)
	}
	if res.Files != 3 {
		t.Fatalf("清掉的文件数不对：%d", res.Files)
	}
	if res.Failed != 0 {
		t.Fatalf("不该有失败项：%+v", res)
	}
	// 目录本身还在，里面空了
	entries, err := os.ReadDir(j1)
	if err != nil {
		t.Fatalf("目录本身该留着：%v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("清理后该是空的，还剩 %d 项", len(entries))
	}
	// 另一个目录没被动
	if _, err := os.Stat(filepath.Join(j2, "keep.log")); err != nil {
		t.Fatal("单目录清理不该动别的目录")
	}
}

func TestJunkCleanAll(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	j1 := filepath.Join(t.TempDir(), "缓存A")
	j2 := filepath.Join(t.TempDir(), "缓存B")
	mkJunk(t, j1)
	os.MkdirAll(j2, 0o755)
	writeBytes(t, filepath.Join(j2, "x.log"), 300)
	d1, _ := a.addJunkDirPath(j1)
	d2, _ := a.addJunkDirPath(j2)

	res, err := a.CleanJunkDirs([]int64{d1.ID, d2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if res.Freed != 7300 {
		t.Fatalf("一键清理的字节数不对：%d", res.Freed)
	}
	for _, p := range []string{j1, j2} {
		entries, err := os.ReadDir(p)
		if err != nil || len(entries) != 0 {
			t.Fatalf("%s 没清空（err=%v 剩 %d 项）", p, err, len(entries))
		}
	}
}

// 危险目录一律不准加：盘根、应用资料目录、受管文件夹及其父目录
func TestJunkGuardRejectsDanger(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	cases := []struct {
		dir  string
		want string
	}{
		{filepath.VolumeName(lib) + `\`, "磁盘根目录"},
		{a.dataDir, "应用自己的资料目录"},
		{lib, "受管文件夹"},
		{filepath.Join(lib, "sub"), "受管文件夹"},
		{filepath.Dir(lib), "受管文件夹"},
	}
	for _, c := range cases {
		os.MkdirAll(c.dir, 0o755) // 父目录要真存在才能走到目录检查
		why := a.junkGuard(c.dir)
		if why == "" {
			t.Fatalf("%q 应该被拦住，结果放过了", c.dir)
		}
		if !strings.Contains(why, c.want) {
			t.Fatalf("%q 的拒绝理由不对（该含 %q）：%s", c.dir, c.want, why)
		}
		if _, err := a.addJunkDirPath(c.dir); err == nil {
			t.Fatalf("%q 不该被加进清理列表", c.dir)
		}
	}

	// 正常目录要放行
	ok := filepath.Join(t.TempDir(), "随便一个缓存")
	os.MkdirAll(ok, 0o755)
	if why := a.junkGuard(ok); why != "" {
		t.Fatalf("普通目录被误拦：%s", why)
	}
}

// 清理掉的东西如果已经建档，档案要标成缺失，列表里不能留幽灵
func TestJunkCleanMarksFilesMissing(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	junk := filepath.Join(t.TempDir(), "缓存C")
	os.MkdirAll(junk, 0o755)
	p := filepath.Join(junk, "old.txt")
	writeBytes(t, p, 10)

	// 手动塞一条档案（模拟这个目录以前被接管过）
	if _, err := a.db.Exec(`INSERT INTO files(dir_id, source, abs_path, path_key, rel_path, name, ext, kind, size, mtime, missing)
		VALUES(0, 'dir', ?, ?, '', 'old.txt', 'txt', 'other', 10, ?, 0)`, p, pathKey(p), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	d, err := a.addJunkDirPath(junk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.CleanJunkDirs([]int64{d.ID}); err != nil {
		t.Fatal(err)
	}

	var missing int
	if err := a.db.QueryRow("SELECT missing FROM files WHERE path_key = ?", pathKey(p)).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != 1 {
		t.Fatal("清掉的文件应该标成缺失")
	}
}

// 目录被外面删掉了：扫描要能说明情况，清理不能报错
func TestJunkMissingDir(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	junk := filepath.Join(t.TempDir(), "会被删掉")
	os.MkdirAll(junk, 0o755)
	d, err := a.addJunkDirPath(junk)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(junk); err != nil {
		t.Fatal(err)
	}

	list, err := a.ScanJunkDirs()
	if err != nil {
		t.Fatal(err)
	}
	if !list[0].Missing || list[0].Err == "" {
		t.Fatalf("该标成「目录不在了」：%+v", list[0])
	}
	res, err := a.CleanJunkDirs([]int64{d.ID})
	if err != nil {
		t.Fatalf("目录不在了不该报错：%v", err)
	}
	if res.Freed != 0 {
		t.Fatalf("没东西可清，释放量该是 0，实际 %d", res.Freed)
	}
}
