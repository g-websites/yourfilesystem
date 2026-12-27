package main

// 图片「转码视图」：iPhone 默认拍 HEIC/HEIF，Chromium（WebView2）至今不能解码，
// TIFF 也不行。这类格式的缩略图早就靠 ffmpeg 生成了，但点开看大图时前端是
// <img src="/media/id"> 直接把原始字节交给浏览器 → 一片空白。
//
// 这里给图片加一个 /view/<id> 路由：
//   - 浏览器能自己显示的格式（jpg/png/gif/webp/avif/svg…）→ 原样透传，零开销；
//   - 不能显示的（heic/heif/tif/tiff）→ 用 ffmpeg 转成 JPEG 再发。
//
// 转码结果**只放内存**（最近若干张的 LRU），不往磁盘写任何文件：
// 翻几千张 HEIC 照片，磁盘占用始终是 0，内存封顶 memViewBudget。
// 这也是为什么用 `-f image2pipe -` 让 ffmpeg 把 JPEG 吐到 stdout，而不是写临时文件。

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// webSafeImage 判断 WebView2 能不能自己解码这个图片扩展名。
func webSafeImage(ext string) bool {
	switch ext {
	case "heic", "heif", "tif", "tiff":
		return false
	}
	return true
}

// 转码出来的预览图：长边 1920（手机/窗口都显示不到这么大，放大看也够），
// 单张大约 400~500 KB。
const (
	viewMaxEdge   = 1920
	viewQuality   = "4"
	memViewBudget = 32 << 20 // 内存里最多留 32 MB 的转码结果
)

type memView struct {
	body []byte
	used int64
}

var viewMem = struct {
	sync.Mutex
	items map[string]*memView
	bytes int
	seq   int64
}{items: map[string]*memView{}}

// viewLocks 保证同一张图不会被并发转码（列表里同一张图可能被点两次）。
var viewLocks sync.Map

func (a *App) serveView(w http.ResponseWriter, r *http.Request) {
	id, err := fileIDFromPath(r.URL.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var abs string
	var mtime int64
	if err := a.db.QueryRow("SELECT abs_path, mtime FROM files WHERE id = ?", id).Scan(&abs, &mtime); err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(abs); err != nil {
		http.NotFound(w, r)
		return
	}
	if webSafeImage(fileExt(abs)) {
		a.serveMedia(w, r)
		return
	}
	body, err := a.imageViewBytes(id, abs, mtime)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(body)
}

// imageViewBytes 返回转码后的 JPEG 字节（内存缓存优先）。
func (a *App) imageViewBytes(id int64, abs string, mtime int64) ([]byte, error) {
	key := fmt.Sprintf("%d_%d", id, mtime)
	viewMem.Lock()
	if it, ok := viewMem.items[key]; ok {
		viewMem.seq++
		it.used = viewMem.seq
		body := it.body
		viewMem.Unlock()
		return body, nil
	}
	viewMem.Unlock()

	muAny, _ := viewLocks.LoadOrStore(key, &sync.Mutex{})
	mu := muAny.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	// 排队等锁期间可能已经被别的请求转好了
	viewMem.Lock()
	if it, ok := viewMem.items[key]; ok {
		viewMem.seq++
		it.used = viewMem.seq
		body := it.body
		viewMem.Unlock()
		return body, nil
	}
	viewMem.Unlock()

	body, err := a.transcodeImageJPEG(abs)
	if err != nil {
		return nil, err
	}
	viewMem.Lock()
	viewMem.seq++
	viewMem.items[key] = &memView{body: body, used: viewMem.seq}
	viewMem.bytes += len(body)
	// 超预算就按「最久没用」淘汰，内存占用有硬上限
	for viewMem.bytes > memViewBudget && len(viewMem.items) > 1 {
		var oldestKey string
		var oldest int64 = 1<<62 - 1
		for k, v := range viewMem.items {
			if v.used < oldest {
				oldest, oldestKey = v.used, k
			}
		}
		if oldestKey == "" || oldestKey == key {
			break
		}
		viewMem.bytes -= len(viewMem.items[oldestKey].body)
		delete(viewMem.items, oldestKey)
	}
	viewMem.Unlock()
	return body, nil
}

// transcodeImageJPEG 让 ffmpeg 把第一帧转成 JPEG 从 stdout 吐出来，全程不落盘。
func (a *App) transcodeImageJPEG(abs string) ([]byte, error) {
	return a.transcodeImageJPEGAt(abs, viewMaxEdge, viewQuality)
}

// transcodeImageJPEGAt 按指定长边和 JPEG 质量转码。
func (a *App) transcodeImageJPEGAt(abs string, maxEdge int, quality string) ([]byte, error) {
	ff := a.findFFmpeg()
	if ff == "" {
		return nil, errors.New("这台电脑没找到 ffmpeg，" + strings.ToUpper(fileExt(abs)) + " 照片解不了。装一个 ffmpeg（或在设置里指定 ffmpeg 路径）即可预览。")
	}
	ext := fileExt(abs)
	if ext == "heic" || ext == "heif" {
		// iPhone 的 HEIC 常见分块（Tile Grid）编码，ffmpeg 会自动生成 complex filtergraph；
		// 这时再叠加 -vf scale 会被拒绝（Simple and complex filtering cannot be used together）。
		// 先用 `ffmpeg -i` 探出转正后的显示尺寸，再用输出参数 -s WxH 缩放。
		if w, h, ok := probeFFmpegDisplaySize(ff, abs); ok {
			if tw, th := fitFFmpegSize(w, h, maxEdge); tw > 0 && th > 0 {
				size := fmt.Sprintf("%dx%d", tw, th)
				if body, err := runFFmpegImageJPEG(ff, abs, "", size, quality); err == nil {
					return body, nil
				} else {
					log.Printf("HEIC 缩放转码失败（%s），改用原始尺寸重试：%v", abs, err)
				}
			}
		}
		// 探测失败或缩放失败：不加缩放滤镜直接出图，保证至少能预览
		return runFFmpegImageJPEG(ff, abs, "", "", quality)
	}
	// 非 HEIC（TIFF 等）沿用滤镜缩放，长边压到 maxEdge，-2 保证高度是偶数
	vf := fmt.Sprintf("scale=%d:-2:force_original_aspect_ratio=decrease", maxEdge)
	return runFFmpegImageJPEG(ff, abs, vf, "", quality)
}

// runFFmpegImageJPEG 执行 ffmpeg 把首帧转成 JPEG 输出到 stdout。
// vf 与 size 二选一：size 是输出分辨率（WxH），用于不能叠加 -vf 的分块 HEIC。
func runFFmpegImageJPEG(ff, abs, vf, size, quality string) ([]byte, error) {
	args := []string{"-hide_banner", "-loglevel", "error", "-i", abs, "-frames:v", "1"}
	if vf != "" {
		args = append(args, "-vf", vf)
	}
	if size != "" {
		args = append(args, "-s", size)
	}
	args = append(args, "-f", "image2pipe", "-c:v", "mjpeg", "-q:v", quality, "-")
	cmd := exec.Command(ff, args...)
	hideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("这张照片解码失败：%s", msg)
	}
	if len(out) == 0 {
		return nil, errors.New("这条照片解码出来是空的（文件可能不完整）")
	}
	return out, nil
}

var (
	ffmpegStreamResRe = regexp.MustCompile(`\b(\d{2,5})x(\d{2,5})\b`)
	ffmpegRotateRe    = regexp.MustCompile(`rotation of (-?\d+(?:\.\d+)?) degrees`)
)

// probeFFmpegDisplaySize 让 ffmpeg 只读文件头，拿到首条视频流转正后的显示宽高。
func probeFFmpegDisplaySize(ff, abs string) (int, int, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ff, "-hide_banner", "-i", abs)
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput() // 没有输出文件时 ffmpeg 固定返回非 0，信息都在输出里
	return parseFFmpegImageDisplaySize(string(out))
}

// parseFFmpegImageDisplaySize 从 `ffmpeg -i` 的输出里解析首条视频流的拼接尺寸和旋转。
// 例：Stream group #0:0[0x31]: Tile Grid: hevc ..., 4032x3024 (default)
// 后面的 Display Matrix 若为 ±90°，ffmpeg 输出时会自动转正，宽高需要交换。
func parseFFmpegImageDisplaySize(out string) (int, int, bool) {
	lines := strings.Split(out, "\n")
	start := -1
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "Stream group #0:") || strings.HasPrefix(t, "Stream #0:0") {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, 0, false
	}
	w, h := 0, 0
	for i := start; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if i > start && strings.HasPrefix(t, "Stream #") {
			break // 只看首条流的 side data，别被缩略图/封面流的旋转干扰
		}
		if w == 0 {
			if m := ffmpegStreamResRe.FindStringSubmatch(t); m != nil {
				w, _ = strconv.Atoi(m[1])
				h, _ = strconv.Atoi(m[2])
			}
		}
		if m := ffmpegRotateRe.FindStringSubmatch(t); m != nil {
			if rot, err := strconv.ParseFloat(m[1], 64); err == nil {
				deg := int(math.Round(rot))
				if ((deg%180)+180)%180 == 90 {
					w, h = h, w
				}
			}
		}
	}
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}

// fitFFmpegSize 按长边上限等比例算出输出尺寸；MJPEG 用 yuvj420p，宽高取偶数。
func fitFFmpegSize(w, h, maxEdge int) (int, int) {
	if w <= 0 || h <= 0 || maxEdge <= 0 {
		return 0, 0
	}
	if w > maxEdge || h > maxEdge {
		scale := float64(maxEdge) / float64(w)
		if h > w {
			scale = float64(maxEdge) / float64(h)
		}
		w = int(math.Round(float64(w) * scale))
		h = int(math.Round(float64(h) * scale))
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	if w%2 != 0 {
		w--
	}
	if h%2 != 0 {
		h--
	}
	return w, h
}

// dropLegacyViewCache 清掉 1.13.0 之前那版写在磁盘上的转码缓存。
// 现在改成纯内存了，这个目录不该再占空间。
func (a *App) dropLegacyViewCache() {
	dir := a.dataDir + string(os.PathSeparator) + "view"
	if _, err := os.Stat(dir); err == nil {
		if err := os.RemoveAll(dir); err == nil {
			log.Printf("cleaned legacy view cache: %s", dir)
		}
	}
}
