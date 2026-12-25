//go:build windows

package main

// 删不掉的情况（文件正被别的程序占用）不能假装删掉了：
// 保留档案并把原因报出来，避免出现「列表里没了、磁盘上还在」。

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestDeleteKeepsRecordWhenFileBusy(t *testing.T) {
	a, lib, dirID := newDeleteTestApp(t)

	p := filepath.Join(lib, "正被占用的.txt")
	if err := os.WriteFile(p, []byte("busy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.scanDir(dirID); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := a.db.QueryRow("SELECT id FROM files WHERE abs_path = ?", p).Scan(&id); err != nil {
		t.Fatal(err)
	}

	// 共享模式给 0 = 独占打开，这期间别的进程删不掉它（Windows 上的经典「文件被占用」）
	ptr, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(ptr, syscall.GENERIC_READ, 0, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("独占打开失败: %v", err)
	}

	derr := a.DeleteFiles([]int64{id}, true)
	syscall.CloseHandle(h)

	if derr == nil {
		t.Fatal("被占用的文件应该删不掉并报错")
	}
	if _, statErr := os.Stat(p); statErr != nil {
		t.Fatal("文件被删了，不该是这样")
	}
	var left int
	a.db.QueryRow("SELECT COUNT(*) FROM files WHERE id = ?", id).Scan(&left)
	if left != 1 {
		t.Fatal("磁盘删不掉时不应该把档案也删掉")
	}

	// 释放占用后能正常删掉
	if err := a.DeleteFiles([]int64{id}, true); err != nil {
		t.Fatalf("释放占用后仍删不掉: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("释放占用后文件应该被删除")
	}
}
