package main

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseFFmpegStreams(t *testing.T) {
	out := `Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'IMG_5929.MOV':
  Duration: 00:00:28.03, start: 0.000000, bitrate: 10682 kb/s
  Stream #0:0[0x1](und): Video: hevc (Main) (hvc1 / 0x31637668), yuvj420p(pc), 1920x1440, 9930 kb/s, 30 fps
  Stream #0:1[0x2](und): Audio: pcm_s16le (lpcm / 0x6C70636D), 44100 Hz, mono, s16, 705 kb/s (default)
  Stream #0:2[0x3](und): Data: none (mebx / 0x7862656D), 0 kb/s (default)`
	v, as, ok := parseFFmpegStreams(out)
	if !ok || v != "hevc" || len(as) != 1 || as[0] != "pcm_s16le" {
		t.Fatalf("解析不对：video=%q audio=%v ok=%v", v, as, ok)
	}
	if mobileAudioOK(as[0]) {
		t.Fatal("PCM 音频不该被当成手机原生支持")
	}
	if _, as2, ok2 := parseFFmpegStreams("  Stream #0:1: Audio: aac (LC) (mp4a / 0x6134706D), 44100 Hz, stereo, fltp"); !ok2 || len(as2) != 1 || !mobileAudioOK(as2[0]) {
		t.Fatalf("AAC 应识别为兼容：%v %v", as2, ok2)
	}
	if _, _, ok3 := parseFFmpegStreams("not a media file"); ok3 {
		t.Fatal("没有流信息时 found 应为 false")
	}
}

// 造一个「HEVC/普通视频 + PCM 音频」的 MOV，验证 /m/media 会自动转出带 AAC 音的 MP4，
// 并且 Range 拖动在转码后的文件上照常工作。
func TestMobileMediaRemuxPCMAudio(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	ff := a.findFFmpeg()
	if ff == "" {
		t.Skip("本机没有 ffmpeg，跳过转码测试")
	}

	root := filepath.Join(t.TempDir(), "苹果备份")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(root, "IMG_0001.MOV")
	gen := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "1", "-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "pcm_s16le", "-f", "mov", clip)
	hideWindow(gen)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("本机 ffmpeg 造不出测试 MOV（%v）：%s", err, strings.TrimSpace(string(out)))
	}

	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,0,0)",
		root, pathKey(root), "苹果备份", "linked")
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()
	if _, err := a.scanDir(dirID); err != nil {
		t.Fatalf("scanDir: %v", err)
	}
	var id int64
	if err := a.db.QueryRow("SELECT id FROM files WHERE name = 'IMG_0001.MOV'").Scan(&id); err != nil {
		t.Fatal(err)
	}

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	resp := mobileReq(t, "GET", base+"/m/media/"+strconv.FormatInt(id, 10), nil, pair, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("取流转码失败：status=%d body=%s", resp.StatusCode, string(body))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("转码后 Content-Type 应为 video/mp4，实际 %q", ct)
	}
	if len(body) < 12 || string(body[4:8]) != "ftyp" {
		t.Fatalf("返回的不是 MP4 文件（前 12 字节 % x）", body[:minInt(12, len(body))])
	}

	caches, _ := filepath.Glob(filepath.Join(a.dataDir, "mobile-cache", "*.mp4"))
	if len(caches) != 1 {
		t.Fatalf("应在数据目录生成 1 个转码缓存，实际 %v", caches)
	}
	_, audioCodecs, ok := probeMediaStreams(ff, caches[0])
	if !ok || len(audioCodecs) == 0 || audioCodecs[0] != "aac" {
		t.Fatalf("转码缓存音轨应变成 AAC，实际 %v", audioCodecs)
	}

	// 转码后的缓存同样支持 Range
	req, _ := http.NewRequest("GET", base+"/m/media/"+strconv.FormatInt(id, 10), nil)
	req.Header.Set("X-Ofy-Pair", pair)
	req.Header.Set("Range", "bytes=1024-2047")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusPartialContent || !bytes.Equal(part, body[1024:2048]) {
		t.Fatalf("转码后 Range 不对：status=%d len=%d", resp2.StatusCode, len(part))
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
