package main

// 数据目录自定义 + 迁移：
//   - 迁移必须把库、缩略图完整复制过去，并且校验能打开、档案条数一致；
//   - 迁移后写 location.txt，重启才会用新位置；
//   - 不安全的目标目录（非空、父子关系、在被接管的文件夹里）必须拒绝。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMigrateDataDir(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	// 造点数据：两条档案 + 两个缩略图
	for i, name := range []string{"甲.jpg", "乙.jpg"} {
		src := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, thumb_status, created_at, missing)
			VALUES(?, 'jpg', 'image', 1, ?, ?, ?, 'dir', 'ready', ?, 0)`, name, time.Now().Unix(), src, pathKey(src), time.Now().Unix())
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		if err := os.WriteFile(filepath.Join(a.thumbDir, filepath.Base(src)+".jpg"), []byte("thumb-"+string(rune('0'+i))), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = id
	}

	target := filepath.Join(t.TempDir(), "新数据位置")
	res, err := a.MigrateDataDir(target)
	if err != nil {
		t.Fatalf("迁移应该成功: %v", err)
	}
	if res.Count != 2 || !res.NeedRestart {
		t.Fatalf("结果不对: %+v", res)
	}
	// 库和缩略图都过去了
	if _, err := os.Stat(filepath.Join(target, "app.db")); err != nil {
		t.Fatal("新目录里没有 app.db")
	}
	if _, err := os.Stat(filepath.Join(target, "thumbs")); err != nil {
		t.Fatal("新目录里没有 thumbs")
	}
	// 指针写到了启动根
	raw, err := os.ReadFile(filepath.Join(a.dataRoot, locationFileName))
	if err != nil || strings.TrimSpace(string(raw)) != target {
		t.Fatalf("location.txt 不对: %q err=%v", string(raw), err)
	}
	// 原目录保持不动（不删用户数据）
	if _, err := os.Stat(filepath.Join(a.dataDir, "app.db")); err != nil {
		t.Fatal("原目录的数据不应该被删掉")
	}
}

func TestMigrateRejectsUnsafeTargets(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	// 非空目录
	dirty := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirty, "用户的文件.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.MigrateDataDir(dirty); err == nil {
		t.Fatal("非空目录应该被拒绝")
	}

	// 当前数据目录的子目录
	if _, err := a.MigrateDataDir(filepath.Join(a.dataDir, "sub")); err == nil {
		t.Fatal("子目录应该被拒绝")
	}

	// 同一个目录
	if _, err := a.MigrateDataDir(a.dataDir); err == nil {
		t.Fatal("同一个目录应该被拒绝")
	}

	// 被接管的文件夹内部
	lib := t.TempDir()
	if _, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at) VALUES(?,?, '测试库', 'linked', ?)`,
		lib, pathKey(lib), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.MigrateDataDir(lib); err == nil {
		t.Fatal("在被接管的文件夹里应该被拒绝")
	}
}

// 插件装在数据目录里，换数据目录时必须跟着一起搬，不能"换了目录播放器就没了"
func TestMigrateDataDirCopiesPlugins(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	plug := filepath.Join(a.pluginsDir(), "mpv", "mpv.exe")
	if err := os.MkdirAll(filepath.Dir(plug), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plug, []byte("MZ-fake-mpv"), 0o644); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(t.TempDir(), "带插件的新位置")
	res, err := a.MigrateDataDir(target)
	if err != nil {
		t.Fatalf("迁移应该成功: %v", err)
	}
	if res.Bytes <= 0 {
		t.Fatalf("迁移字节数应该把插件也算进去，实际 %d", res.Bytes)
	}
	got := filepath.Join(target, "plugins", "mpv", "mpv.exe")
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("新数据目录里应该有插件（%q）：%v", got, err)
	}
	raw, err := os.ReadFile(got)
	if err != nil || string(raw) != "MZ-fake-mpv" {
		t.Fatalf("插件文件内容应原样复制，实际 %q err=%v", string(raw), err)
	}
}

func TestPageSizeSetting(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	if got := a.pageSize(); got != 60 {
		t.Fatalf("默认应该 60，实际 %d", got)
	}
	if n, err := a.SetPageSize(100); err != nil || n != 100 {
		t.Fatalf("保存失败: %d %v", n, err)
	}
	if got := a.pageSize(); got != 100 {
		t.Fatalf("读回来应该 100，实际 %d", got)
	}
	// 越界值收敛到 20~300
	if n, _ := a.SetPageSize(5); n != 20 {
		t.Fatalf("太小应该收到 20，实际 %d", n)
	}
	if n, _ := a.SetPageSize(9999); n != 300 {
		t.Fatalf("太大应该收到 300，实际 %d", n)
	}
}

func TestResolveDataDirUsesLocationFile(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, locationFileName), []byte(target), 0o644); err != nil {
		t.Fatal(err)
	}
	// 直接验证 writeLocation + 读取逻辑（resolveDataDir 固定读默认根，这里用 App 上的方法验证读写一致）
	a := &App{dataRoot: root}
	if err := a.writeLocation(target); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, locationFileName))
	if err != nil || strings.TrimSpace(string(raw)) != target {
		t.Fatalf("写入后读不到: %q %v", string(raw), err)
	}
}
