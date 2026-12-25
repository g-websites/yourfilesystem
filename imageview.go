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
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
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
	ff := a.findFFmpeg()
	if ff == "" {
		return nil, errors.New("这台电脑没找到 ffmpeg，" + strings.ToUpper(fileExt(abs)) + " 照片解不了。装一个 ffmpeg（或在设置里指定 ffmpeg 路径）即可预览。")
	}
	cmd := exec.Command(ff,
		"-hide_banner", "-loglevel", "error",
		"-i", abs,
		"-frames:v", "1",
		// 长边压到 viewMaxEdge，避免手机 4800 万像素的原图把内存撑爆；-2 保证高度是偶数
		"-vf", fmt.Sprintf("scale=%d:-2:force_original_aspect_ratio=decrease", viewMaxEdge),
		"-f", "image2pipe",
		"-c:v", "mjpeg",
		"-q:v", viewQuality,
		"-",
	)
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
