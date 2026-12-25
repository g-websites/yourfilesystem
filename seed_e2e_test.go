package main

// 仅用于端到端联调：准备好隔离数据目录后，用环境变量触发，打印出目录 id 与上传口令。
// 正常 go test 时自动跳过，不影响其它用例。

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSeedE2E(t *testing.T) {
	dd := os.Getenv("SEED_DATA")
	if dd == "" {
		t.Skip("未设置 SEED_DATA")
	}
	target := os.Getenv("SEED_TARGET")
	if target == "" {
		target = filepath.Join(dd, "手机上传 2026-12")
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	a := &App{dataDir: dd}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '手机上传 2026-12', 'linked', ?)`, target, pathKey(target), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if os.Getenv("SEED_SCAN") != "" {
		n, serr := a.scanDir(id)
		t.Logf("SEED scan=%d err=%v", n, serr)
	}
	t.Logf("SEED dirID=%d token=%s target=%s", id, a.dirToken(id), target)
}

// 只看数据不做改动：用来核对「启动到底有没有扫描」。
func TestDumpScanAt(t *testing.T) {
	dd := os.Getenv("DUMP_DATA")
	if dd == "" {
		t.Skip("未设置 DUMP_DATA")
	}
	a := &App{dataDir: dd}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	rows, err := a.db.Query("SELECT id, name, last_scan_at FROM managed_dirs ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, at int64
		var name string
		if rows.Scan(&id, &name, &at) == nil {
			t.Logf("DIR id=%d name=%s last_scan_at=%d", id, name, at)
		}
	}
	rows.Close()
	var files int
	a.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&files)
	t.Logf("FILES=%d", files)
}
