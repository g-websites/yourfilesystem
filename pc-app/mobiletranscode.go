package main

// 手机在线播放的音频兼容层。
//
// 苹果手机备份出来的 .MOV 里，老机型的录音/视频常用 PCM（lpcm）音轨：
// 安卓自带的 MediaPlayer 能解视频画面，却解不了 MOV 里的 PCM 音频，表现就是
// 「在线播放没声音，下载到手机用本地播放器（自带软解）放就有声音」。
//
// 这里在电脑端按需转一份手机能播的 MP4：视频流直接复制（不重新编码，无损也快），
// 只把音频转成 AAC，并加 faststart；结果按「文件 id + 修改时间」缓存在数据目录里，
// 同一个文件之后每次播放（包括拖动进度条的 Range 请求）都直接命中缓存。

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// mobileCacheMaxBytes 转码缓存总量上限。按「最久没被看过」淘汰，删掉的下次播放会再转一份。
const mobileCacheMaxBytes int64 = 2 << 30

// mobPlayEntry 记住某个源文件结论：path 为空表示原文件手机就能直接播。
type mobPlayEntry struct {
	key  string
	path string
}

// mobileAudioOK 判断音频编码安卓原生播放器（MP4/MOV 容器）能正常出声。
// 只列确定兼容的；PCM(lpcm)、AC3、DTS、ALAC 等一律转成 AAC。
func mobileAudioOK(codec string) bool {
	switch strings.ToLower(codec) {
	case "aac", "mp3":
		return true
	}
	return false
}

// parseFFmpegCodecName 从 ffmpeg -i 的一行里取出编码名（逗号/空格/括号前的那一段）。
func parseFFmpegCodecName(s string) string {
	s = strings.TrimSpace(s)
	for i, r := range s {
		if r == ' ' || r == ',' || r == '(' {
			s = s[:i]
			break
		}
	}
	return strings.ToLower(strings.TrimSpace(s))
}

// parseFFmpegStreams 从 `ffmpeg -i` 的输出里提取视频编码和所有音频编码。
// found=false 表示输出里根本没有流信息（多半不是有效媒体文件），调用方应原样发送。
func parseFFmpegStreams(out string) (videoCodec string, audioCodecs []string, found bool) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, ": Audio: "); i >= 0 {
			if c := parseFFmpegCodecName(line[i+len(": Audio: "):]); c != "" {
				audioCodecs = append(audioCodecs, c)
			}
			continue
		}
		if j := strings.Index(line, ": Video: "); j >= 0 && videoCodec == "" {
			videoCodec = parseFFmpegCodecName(line[j+len(": Video: "):])
		}
	}
	found = videoCodec != "" || len(audioCodecs) > 0
	return
}

// probeMediaStreams 让 ffmpeg 只读文件头，拿到视频/音频编码（不转码、很快）。
func probeMediaStreams(ff, src string) (videoCodec string, audioCodecs []string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ff, "-hide_banner", "-nostdin", "-i", src)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput() // ffmpeg -i 没有输出文件时固定返回 1，输出在 stderr 里
	videoCodec, audioCodecs, found := parseFFmpegStreams(string(out))
	return videoCodec, audioCodecs, found
}

// mobilePlaybackPath 返回手机在线播放实际要发送的文件路径：
// 原文件音频本来就能播就直接返回 abs；否则返回转好（或已经缓存好）的 MP4 路径。
// 没有 ffmpeg 或处理失败时退回原文件，至少画面还能看。
func (a *App) mobilePlaybackPath(id int64, abs string, st os.FileInfo) string {
	if st == nil {
		return abs
	}
	key := fmt.Sprintf("%d|%s|%d|%d", id, abs, st.ModTime().UnixNano(), st.Size())

	a.mobPlayMu.Lock()
	if a.mobPlayCache != nil {
		if e, ok := a.mobPlayCache[key]; ok {
			if e.path == "" {
				a.mobPlayMu.Unlock()
				return abs
			}
			if _, err := os.Stat(e.path); err == nil {
				a.mobPlayMu.Unlock()
				return e.path
			}
		}
	}
	if a.mobPlayLocks == nil {
		a.mobPlayLocks = make(map[string]*sync.Mutex)
	}
	lock := a.mobPlayLocks[key]
	if lock == nil {
		lock = &sync.Mutex{}
		a.mobPlayLocks[key] = lock
	}
	a.mobPlayMu.Unlock()

	lock.Lock()
	defer lock.Unlock()

	// 等锁期间可能已经被另一个并发请求（比如播放器同时发几个 Range 请求）处理好了
	a.mobPlayMu.Lock()
	if e, ok := a.mobPlayCache[key]; ok {
		a.mobPlayMu.Unlock()
		if e.path == "" {
			return abs
		}
		if _, err := os.Stat(e.path); err == nil {
			return e.path
		}
	} else {
		a.mobPlayMu.Unlock()
	}

	remember := func(path string) {
		a.mobPlayMu.Lock()
		if a.mobPlayCache == nil {
			a.mobPlayCache = make(map[string]mobPlayEntry)
		}
		a.mobPlayCache[key] = mobPlayEntry{key: key, path: path}
		a.mobPlayMu.Unlock()
	}

	ff := a.findFFmpeg()
	if ff == "" {
		return abs
	}
	videoCodec, audioCodecs, ok := probeMediaStreams(ff, abs)
	if !ok {
		// 不是 ffmpeg 认得的媒体（比如测试里的假数据、损坏文件）：别碰，原样发
		return abs
	}
	need := false
	for _, ac := range audioCodecs {
		if !mobileAudioOK(ac) {
			need = true
			break
		}
	}
	if !need {
		remember("")
		return abs
	}

	dir := filepath.Join(a.dataDir, "mobile-cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("mobile media: 创建转码缓存目录失败：%v", err)
		return abs
	}
	// 同一个文件改了内容（mtime/size 变了）旧缓存就没用了，顺手清掉
	if old, _ := filepath.Glob(filepath.Join(dir, fmt.Sprintf("%d_*.mp4", id))); len(old) > 0 {
		for _, p := range old {
			_ = os.Remove(p)
		}
	}
	dst := filepath.Join(dir, fmt.Sprintf("%d_%d.mp4", id, st.ModTime().Unix()))
	part := dst + ".part"
	_ = os.Remove(part)

	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", abs,
		"-map", "0:v:0", "-map", "0:a:0?",
		"-c:v", "copy",
	}
	if strings.EqualFold(videoCodec, "hevc") {
		// 显式标成 hvc1，苹果/安卓播放器都认；默认的 hev1 个别老机型不认
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args,
		"-c:a", "aac", "-b:a", "160k",
		"-movflags", "+faststart",
		"-f", "mp4", part,
	)
	runFF := func(a []string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, ff, a...)
		hideWindow(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if len(msg) > 300 {
				msg = msg[:300]
			}
			if msg != "" {
				return fmt.Errorf("%v：%s", err, msg)
			}
			return err
		}
		if fi, serr := os.Stat(part); serr != nil || fi.Size() == 0 {
			return fmt.Errorf("ffmpeg 没有生成有效文件")
		}
		return nil
	}

	err := runFF(args)
	fallback := false
	if err != nil {
		_ = os.Remove(part)
		// 视频流复制失败（编码/像素格式 MP4 装不下）：退一步把视频也转成 H.264
		fallback = true
		args = []string{
			"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-i", abs,
			"-map", "0:v:0", "-map", "0:a:0?",
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
			"-c:a", "aac", "-b:a", "160k",
			"-movflags", "+faststart",
			"-f", "mp4", part,
		}
		err = runFF(args)
	}
	if err != nil {
		_ = os.Remove(part)
		log.Printf("mobile media: id=%d 转码失败，继续发送原文件：%v", id, err)
		return abs
	}
	if err := os.Rename(part, dst); err != nil {
		_ = os.Remove(part)
		log.Printf("mobile media: id=%d 保存转码缓存失败：%v", id, err)
		return abs
	}
	sweepMobileCache(dir, dst, mobileCacheMaxBytes)
	if fallback {
		log.Printf("mobile media: id=%d 音频 %v 手机解不了，已转成 H.264+AAC（画质有压缩）", id, audioCodecs)
	} else {
		log.Printf("mobile media: id=%d 音频 %v 手机解不了，已转成 AAC（视频无损复制）", id, audioCodecs)
	}
	remember(dst)
	return dst
}

// sweepMobileCache 把 mobile-cache 控制在 maxBytes 以内：保留刚生成的，先删最早生成的。
func sweepMobileCache(dir, keep string, maxBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path  string
		size  int64
		mtime time.Time
	}
	var items []item
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".mp4") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		total += info.Size()
		items = append(items, item{filepath.Join(dir, name), info.Size(), info.ModTime()})
	}
	if total <= maxBytes {
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].mtime.Before(items[j].mtime) })
	for _, it := range items {
		if total <= maxBytes {
			break
		}
		if samePath(it.path, keep) {
			continue
		}
		if err := os.Remove(it.path); err == nil {
			total -= it.size
		}
	}
}
