package main

// 性能体检：接管大目录的建档、列表分页、搜索、统计各要多久。
// 默认跳过（造几万个文件太慢），需要时：
//   $env:PERF="1"; go test -run TestPerfScan -v .
// 全部在临时目录里进行，不碰真实数据。

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPerfScan(t *testing.T) {
	if os.Getenv("PERF") == "" {
		t.Skip("设置 PERF=1 才跑")
	}
	const n = 5000
	lib := t.TempDir()
	for i := 0; i < n; i++ {
		p := filepath.Join(lib, fmt.Sprintf("file-%05d.txt", i))
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '性能测试', 'linked', ?)`, lib, pathKey(lib), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()

	t0 := time.Now()
	count, err := a.scanDir(dirID)
	first := time.Since(t0)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("首次建档 %d 个文件：%v（%.0f 个/秒）", count, first, float64(count)/first.Seconds())

	t0 = time.Now()
	_, _ = a.scanDir(dirID)
	t.Logf("无变化重扫：%v", time.Since(t0))

	t0 = time.Now()
	r, _ := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 1, PageSize: 60})
	t.Logf("第 1 页 60 条：%v（total=%d）", time.Since(t0), r.Total)

	t0 = time.Now()
	_, _ = a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Page: 40, PageSize: 60})
	t.Logf("第 40 页（深翻页）：%v", time.Since(t0))

	t0 = time.Now()
	kr, _ := a.ListFiles(ListQuery{Scope: "dir", DirID: dirID, Keyword: "file-04", Page: 1, PageSize: 60})
	t.Logf("关键字搜索：%v（命中 %d）", time.Since(t0), kr.Total)

	t0 = time.Now()
	_, _ = a.ListFiles(ListQuery{Scope: "all", Page: 1, PageSize: 60})
	t.Logf("全部范围第 1 页：%v", time.Since(t0))

	t0 = time.Now()
	_, _ = a.stats()
	t.Logf("统计聚合（侧栏数字）：%v", time.Since(t0))
}
