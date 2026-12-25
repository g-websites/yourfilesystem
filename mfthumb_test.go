package main

import (
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// 视频封面第三条腿：没装 ffmpeg / mpv 的机器上，靠系统自带的 Media Foundation 抓帧。
// 用 testdata 里一段真实的 H.264 MP4 验证，抓出来的必须是一张能解码、边长不超上限的 JPEG。
func TestMakeMFThumbOnRealVideo(t *testing.T) {
	if !mfAvailable() {
		t.Skip("这台电脑没有可用的 Media Foundation")
	}
	src := filepath.Join("testdata", "sample.mp4")
	if _, err := os.Stat(src); err != nil {
		t.Skip("缺少测试素材 testdata/sample.mp4")
	}

	dst := filepath.Join(t.TempDir(), "mf.jpg")
	if err := makeMFThumb(src, dst); err != nil {
		t.Fatalf("系统解码器抓帧失败: %v", err)
	}

	st, err := os.Stat(dst)
	if err != nil || st.Size() == 0 {
		t.Fatalf("没有生成封面文件: err=%v", err)
	}
	f, err := os.Open(dst)
	if err != nil {
		t.Fatalf("打不开生成的封面: %v", err)
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatalf("生成的封面不是有效图片: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("封面格式应为 jpeg，实际 %s", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		t.Fatalf("封面尺寸异常: %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.Width > thumbMaxEdge || cfg.Height > thumbMaxEdge {
		t.Fatalf("封面超出上限 %d：%dx%d", thumbMaxEdge, cfg.Width, cfg.Height)
	}
	t.Logf("系统解码器抓帧成功：%dx%d，%d 字节", cfg.Width, cfg.Height, st.Size())
}

// 整条链：没装任何插件时，makeVideoThumb 也应该能出图（走系统解码器）。
func TestMakeVideoThumbWithoutPlugins(t *testing.T) {
	src := filepath.Join("testdata", "sample.mp4")
	if _, err := os.Stat(src); err != nil {
		t.Skip("缺少测试素材 testdata/sample.mp4")
	}
	a := &App{}
	if a.findFFmpeg() != "" || a.findMpv() != "" {
		t.Skip("这台电脑装了插件，走不到系统解码器那条路")
	}
	dst := filepath.Join(t.TempDir(), "chain.jpg")
	if err := a.makeVideoThumb(src, dst); err != nil {
		t.Fatalf("三个来源都失败: %v", err)
	}
	if st, err := os.Stat(dst); err != nil || st.Size() == 0 {
		t.Fatalf("没有生成封面文件: err=%v", err)
	}
}