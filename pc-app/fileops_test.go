package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRenameFile(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()

	src := filepath.Join(dir, "旧名字.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '测试目录', 'linked', ?)`, dir, pathKey(dir), now)
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()
	res, err = a.db.Exec(`INSERT INTO files(source, dir_id, abs_path, path_key, rel_path, name, ext, kind, size, mtime, thumb_status, created_at)
		VALUES('dir', ?, ?, ?, '旧名字.txt', '旧名字.txt', 'txt', 'doc', 5, ?, 'ready', ?)`,
		dirID, src, pathKey(src), now, now)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()

	// 正常改名：磁盘与档案都要跟着变
	if err := a.RenameFile(id, "新名字.txt"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	target := filepath.Join(dir, "新名字.txt")
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("磁盘上没有改名后的文件: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("旧文件还在")
	}
	var name, abs, rel string
	if err := a.db.QueryRow("SELECT name, abs_path, rel_path FROM files WHERE id = ?", id).Scan(&name, &abs, &rel); err != nil {
		t.Fatal(err)
	}
	if name != "新名字.txt" || abs != target || rel != "新名字.txt" {
		t.Fatalf("档案没同步: name=%q abs=%q rel=%q", name, abs, rel)
	}

	// 非法字符要拒绝
	if err := a.RenameFile(id, `a/b.txt`); err == nil {
		t.Fatal("带路径分隔符的名字应该被拒绝")
	}
	if err := a.RenameFile(id, ""); err == nil {
		t.Fatal("空名字应该被拒绝")
	}

	// 重名要拒绝，并且不动磁盘
	other := filepath.Join(dir, "占位.txt")
	if err := os.WriteFile(other, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.RenameFile(id, "占位.txt"); err == nil || !strings.Contains(err.Error(), "已经有") {
		t.Fatalf("重名应该报错，实际: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("重名失败时不该动已有的同名文件")
	}
}
