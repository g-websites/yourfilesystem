package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// HEIC 转码的手工验证：需要本机有 ffmpeg 和一张真实 HEIC 样例（%TEMP%\apple-media 下）。
// 没有样例就跳过，不阻塞常规测试。
func TestHeicViewTranscode(t *testing.T) {
	src := filepath.Join(os.TempDir(), "apple-media", "libheif-example.heic")
	if _, err := os.Stat(src); err != nil {
		t.Skip("没有 HEIC 样例")
	}
	a := newTestApp(t)
	defer a.db.Close()
	if a.findFFmpeg() == "" {
		t.Skip("本机没有 ffmpeg")
	}

	dst := filepath.Join(t.TempDir(), "样例.heic")
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(dst)
	res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, thumb_status, created_at, missing)
		VALUES(?,?,?,?,?,?,?,?,?,?,0)`, "样例.heic", "heic", "image", st.Size(), st.ModTime().Unix(), dst, pathKey(dst), "dir", "none", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()

	body, err := a.imageViewBytes(id, dst, st.ModTime().Unix())
	if err != nil {
		t.Fatalf("HEIC 转码失败: %v", err)
	}
	if len(body) < 1024 || body[0] != 0xFF || body[1] != 0xD8 {
		t.Fatalf("转出来的不像 JPEG（%d 字节）", len(body))
	}
	t.Logf("转码成功: %d 字节", len(body))

	// 第二次应命中内存缓存，内容一致
	body2, err := a.imageViewBytes(id, dst, st.ModTime().Unix())
	if err != nil || len(body2) != len(body) {
		t.Fatalf("第二次应命中内存缓存，得到 %d 字节 err=%v", len(body2), err)
	}

	// 磁盘上不该留任何转码文件
	if entries, err := os.ReadDir(filepath.Join(a.dataDir, "view")); err == nil && len(entries) > 0 {
		t.Fatalf("不应该再往磁盘写转码缓存，却发现了 %d 个文件", len(entries))
	}
}
