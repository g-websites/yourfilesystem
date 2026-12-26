package main

// 临时诊断：对真实的 D:\英语 跑一次扫描，量一下耗时（只读扫描，不碰用户数据目录）。

import (
	"testing"
	"time"
)

func TestScanRealEnglishTmp(t *testing.T) {
	dir := `D:\英语`
	app := &App{dataDir: t.TempDir(), thumbDir: t.TempDir()}
	if err := app.initDB(); err != nil {
		t.Fatal(err)
	}
	defer app.db.Close()
	res, err := app.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '英语', 'linked', ?)`, dir, pathKey(dir), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()

	start := time.Now()
	n, err := app.scanDir(id)
	t.Logf("scanDir -> n=%d err=%v cost=%s", n, err, time.Since(start))

	start = time.Now()
	if err := app.computeDirMD5(id, nil); err != nil {
		t.Logf("computeDirMD5 err=%v", err)
	}
	t.Logf("computeDirMD5 cost=%s", time.Since(start))

	start = time.Now()
	d, err := app.ListDuplicates(id)
	t.Logf("ListDuplicates groups=%d redundant=%d err=%v cost=%s", len(d.Groups), d.Redundant, err, time.Since(start))
}
