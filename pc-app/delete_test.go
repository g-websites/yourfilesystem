package main

// 删除必须是「真删除」：磁盘上的文件真的没有了，不只是把档案记录抹掉。
// 这里全部用测试自己建的临时文件夹和临时文件验证，不碰任何真实数据。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newDeleteTestApp(t *testing.T) (*App, string, int64) {
	t.Helper()
	lib := t.TempDir()
	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.db.Close() })
	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '删除测试目录', 'linked', ?)`, lib, pathKey(lib), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return a, lib, id
}

func TestDeleteFileRemovesFromDisk(t *testing.T) {
	a, lib, dirID := newDeleteTestApp(t)

	// 自己建两个文件 + 一个子目录里的文件（子目录不该被建档）
	p1 := filepath.Join(lib, "要删掉的.txt")
	p2 := filepath.Join(lib, "留下的.txt")
	if err := os.WriteFile(p1, []byte("delete me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(lib, "子目录")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "深层.txt"), []byte("deep"), 0o644)

	if _, err := a.scanDir(dirID); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := a.db.QueryRow("SELECT id FROM files WHERE abs_path = ?", p1).Scan(&id); err != nil {
		t.Fatalf("档案没建出来: %v", err)
	}

	// 造一个缩略图文件，删除时应该一起清掉
	os.MkdirAll(a.thumbDir, 0o755)
	if _, err := a.db.Exec("UPDATE files SET thumb_status = 'ready' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	thumbReal := filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg")
	os.WriteFile(thumbReal, []byte("jpg"), 0o644)

	// 真删除
	if err := a.DeleteFiles([]int64{id}, true); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("磁盘上的文件没有被删掉: %v", err)
	}
	var left int
	a.db.QueryRow("SELECT COUNT(*) FROM files WHERE id = ?", id).Scan(&left)
	if left != 0 {
		t.Fatal("档案记录没删掉")
	}
	if _, err := os.Stat(thumbReal); !os.IsNotExist(err) {
		t.Fatalf("缩略图没清掉: %v", err)
	}

	// 同目录的另一个文件必须完好
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("误删了同目录的其它文件: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, "深层.txt")); err != nil {
		t.Fatalf("误删了子目录里的文件: %v", err)
	}
}

func TestDeleteUploadedFileRemovesFromDisk(t *testing.T) {
	a, lib, dirID := newDeleteTestApp(t)

	// 走上传落盘（source=upload），验证上传来的文件也是真删
	item, err := a.archiveStream(strings.NewReader("upload-body"), "手机拍的照片.jpg", dirID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(item.AbsPath); err != nil {
		t.Fatal("上传文件没落盘")
	}
	if err := a.DeleteFiles([]int64{item.ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(item.AbsPath); !os.IsNotExist(err) {
		t.Fatalf("手机上传的文件没有被真删: %v", err)
	}
	if entries, _ := os.ReadDir(lib); len(entries) != 0 {
		t.Fatalf("目录里还有残留: %v", entries)
	}
}
