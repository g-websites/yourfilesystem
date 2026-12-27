package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseFFmpegImageDisplaySize(t *testing.T) {
	cases := []struct {
		name string
		out  string
		w, h int
		ok   bool
	}{
		{
			name: "分块 HEIC 未旋转",
			out: "  Stream group #0:0[0x31]: Tile Grid: hevc (Main Still Picture) (hvc1 / 0x31637668), yuvj420p(pc, bt709), 4032x3024 (default)\n" +
				"    Side data:\n      EXIF metadata: (2753 bytes)\n      ICC Profile: (536 bytes)\n",
			w: 4032, h: 3024, ok: true,
		},
		{
			name: "分块 HEIC 旋转 -90",
			out: "  Stream group #0:0[0x31]: Tile Grid: hevc (Main Still Picture), 4032x3024 (default)\n" +
				"    Side data:\n      Display Matrix: rotation of -90.00 degrees\n" +
				"  Stream #0:0[0x1]: Video: hevc, 512x512\n",
			w: 3024, h: 4032, ok: true,
		},
		{
			name: "普通视频流",
			out:  "  Stream #0:0[0x1](hvc1): Video: hevc (Main Still Picture), yuvj420p, 1920x1080\n",
			w:    1920, h: 1080, ok: true,
		},
		{name: "无关输出", out: "not a media file", ok: false},
	}
	for _, c := range cases {
		w, h, ok := parseFFmpegImageDisplaySize(c.out)
		if ok != c.ok || w != c.w || h != c.h {
			t.Fatalf("%s: 得到 %dx%d ok=%v，期望 %dx%d ok=%v", c.name, w, h, ok, c.w, c.h, c.ok)
		}
	}
}

func TestFitFFmpegSize(t *testing.T) {
	cases := []struct{ w, h, max, ew, eh int }{
		{4032, 3024, 1920, 1920, 1440},
		{3024, 4032, 1920, 1440, 1920},
		{4032, 3024, 720, 720, 540},
		{100, 80, 1920, 100, 80},
	}
	for _, c := range cases {
		w, h := fitFFmpegSize(c.w, c.h, c.max)
		if w != c.ew || h != c.eh || w%2 != 0 || h%2 != 0 {
			t.Fatalf("fitFFmpegSize(%d,%d,%d)=%dx%d，期望 %dx%d", c.w, c.h, c.max, w, h, c.ew, c.eh)
		}
	}
}

// TestHeicViewTranscodeDir 批量验证一个目录里的 HEIC 照片（设置环境变量 ONLYFORYOU_HEIC_DIR 才跑）。
func TestHeicViewTranscodeDir(t *testing.T) {
	dir := os.Getenv("ONLYFORYOU_HEIC_DIR")
	if dir == "" {
		t.Skip("未设置 ONLYFORYOU_HEIC_DIR")
	}
	a := newTestApp(t)
	defer a.db.Close()
	if a.findFFmpeg() == "" {
		t.Skip("本机没有 ffmpeg")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := fileExt(e.Name())
		if ext != "heic" && ext != "heif" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		body, err := a.transcodeImageJPEG(path)
		if err != nil {
			t.Fatalf("%s 转码失败: %v", e.Name(), err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > viewMaxEdge || cfg.Height > viewMaxEdge {
			t.Fatalf("%s 输出异常: %+v err=%v", e.Name(), cfg, err)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("目录里没有 HEIC/HEIF 文件")
	}
	t.Logf("批量转码通过: %d 张", checked)
}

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
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("转出来的 JPEG 解不开: %v", err)
	}
	if cfg.Width > viewMaxEdge || cfg.Height > viewMaxEdge {
		t.Fatalf("转码尺寸 %dx%d 超过长边上限 %d", cfg.Width, cfg.Height, viewMaxEdge)
	}
	if cfg.Width%2 != 0 || cfg.Height%2 != 0 {
		t.Fatalf("转码尺寸 %dx%d 不是偶数", cfg.Width, cfg.Height)
	}
	t.Logf("转码成功: %d 字节，%dx%d", len(body), cfg.Width, cfg.Height)

	// 缩略图兜底路径也要能解分块 HEIC
	thumbOut := filepath.Join(t.TempDir(), "thumb.jpg")
	if err := a.makeFFmpegImageThumb(dst, thumbOut); err != nil {
		t.Fatalf("HEIC 缩略图生成失败: %v", err)
	}
	tb, err := os.ReadFile(thumbOut)
	if err != nil {
		t.Fatal(err)
	}
	tcfg, _, err := image.DecodeConfig(bytes.NewReader(tb))
	if err != nil || tcfg.Width > thumbMaxEdge || tcfg.Height > thumbMaxEdge {
		t.Fatalf("HEIC 缩略图异常: cfg=%+v err=%v", tcfg, err)
	}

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
