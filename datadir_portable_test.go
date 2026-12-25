package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// 默认数据目录就是软件所在目录（便携）
func TestDefaultDataDirIsExeDir(t *testing.T) {
	exe := exeDirPath()
	if exe == "" {
		t.Skip("拿不到 exe 目录")
	}
	if !dirWritable(exe) {
		t.Skip("exe 目录不可写，走的是回退逻辑")
	}
	if got := defaultDataRoot(); !samePath(got, exe) {
		t.Fatalf("默认数据目录应该是程序所在目录 %q，实际 %q", exe, got)
	}
}

// 老 %APPDATA% 里的数据要整份搬到便携目录，旧目录改名留底
func TestMoveLegacyDataMovesAndKeepsBackup(t *testing.T) {
	legacy := t.TempDir()
	temp := t.TempDir()

	mkdb(t, filepath.Join(legacy, "app.db"), 3)
	if err := os.WriteFile(filepath.Join(legacy, "app.log"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	thumbs := filepath.Join(legacy, "thumbs")
	if err := os.MkdirAll(thumbs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(thumbs, "a.jpg"), make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	// 插件里放一个随包没有的文件（模拟用户自己装的 ffmpeg）
	plug := filepath.Join(legacy, "plugins", "ffmpeg")
	if err := os.MkdirAll(plug, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plug, "ffmpeg.exe"), make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := moveLegacyData(legacy, temp)
	if err != nil {
		t.Fatalf("搬家失败：%v", err)
	}
	if !moved {
		t.Fatal("应该真的搬了")
	}
	if !fileExists(filepath.Join(temp, "app.db")) {
		t.Fatal("新目录里没有 app.db")
	}
	if !fileExists(filepath.Join(temp, "thumbs", "a.jpg")) {
		t.Fatal("缩略图没搬过去")
	}
	if !fileExists(filepath.Join(temp, "plugins", "ffmpeg", "ffmpeg.exe")) {
		t.Fatal("插件没搬过去")
	}
	// 旧目录应该被改名留底，不删除
	if fileExists(filepath.Join(legacy, "app.db")) {
		t.Fatal("旧目录不该还在原路径上")
	}
	matches, _ := filepath.Glob(legacy + ".moved-*")
	if len(matches) == 0 {
		t.Fatal("旧目录应该改名留底")
	}
	if !fileExists(filepath.Join(matches[0], "app.db")) {
		t.Fatal("留底目录里应该还有原来的库")
	}
	if n, err := countFilesInDB(filepath.Join(temp, "app.db")); err != nil || n != 3 {
		t.Fatalf("新库条数不对：%d / %v", n, err)
	}
}

// 目标位置已经有库了，绝不能覆盖
func TestMoveLegacyDataSkipsWhenTargetHasDB(t *testing.T) {
	legacy := t.TempDir()
	target := t.TempDir()
	mkdb(t, filepath.Join(legacy, "app.db"), 5)
	mkdb(t, filepath.Join(target, "app.db"), 2)

	moved, err := moveLegacyData(legacy, target)
	if err != nil {
		t.Fatalf("不该报错：%v", err)
	}
	if moved {
		t.Fatal("目标已有库时不该搬")
	}
	if n, _ := countFilesInDB(filepath.Join(target, "app.db")); n != 2 {
		t.Fatalf("目标库被改了：%d 条", n)
	}
	if !fileExists(filepath.Join(legacy, "app.db")) {
		t.Fatal("跳过后旧库应该原地不动")
	}
}

// 老位置没有数据时什么都不做
func TestMoveLegacyDataNoopWhenLegacyEmpty(t *testing.T) {
	legacy := t.TempDir()
	target := t.TempDir()
	moved, err := moveLegacyData(legacy, target)
	if err != nil || moved {
		t.Fatalf("空目录应该什么都不做：moved=%v err=%v", moved, err)
	}
}

// 缩略图只补缺：目标里已有的文件不覆盖（便携目录随包 mpv 不被老版本覆盖）
func TestCopyMissingTreeSkipsExisting(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "keep.bin"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "add.bin"), []byte("added"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "keep.bin"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := copyMissingTree(src, dst); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dst, "keep.bin"))
	if string(b) != "old" {
		t.Fatalf("已存在的文件不该被覆盖，实际 %q", b)
	}
	if !fileExists(filepath.Join(dst, "add.bin")) {
		t.Fatal("缺的文件应该补上")
	}
}

// mkdb 造一个只有 files 表的迷你库，塞 n 条记录（countFilesInDB 只查条数）
func mkdb(t *testing.T, path string, n int) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE files (id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if _, err := db.Exec(`INSERT INTO files (path) VALUES (?)`, "x"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
}