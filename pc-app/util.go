package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

var kindExts = map[string]map[string]bool{
	"image": {
		"jpg": true, "jpeg": true, "jpe": true, "jfif": true, "png": true, "gif": true,
		"bmp": true, "webp": true, "tif": true, "tiff": true, "heic": true, "heif": true,
		"avif": true, "svg": true, "ico": true,
	},
	"video": {
		"mp4": true, "m4v": true, "mov": true, "avi": true, "mkv": true, "wmv": true,
		"flv": true, "webm": true, "mpg": true, "mpeg": true, "m2ts": true, "ts": true,
		"3gp": true, "rmvb": true, "rm": true,
	},
	"audio": {
		"mp3": true, "wav": true, "flac": true, "aac": true, "ogg": true, "m4a": true,
		"wma": true, "ape": true, "opus": true,
	},
	"doc": {
		"pdf": true, "doc": true, "docx": true, "xls": true, "xlsx": true, "ppt": true,
		"pptx": true, "txt": true, "md": true, "markdown": true, "csv": true, "json": true,
		"xml": true, "yaml": true, "yml": true, "html": true, "htm": true, "rtf": true,
		"epub": true, "zip": true, "rar": true, "7z": true, "tar": true, "gz": true,
		"bz2": true, "psd": true, "ai": true, "sketch": true, "fig": true, "xmind": true,
		"key": true, "numbers": true, "pages": true,
		// Office 2007+ 的「同一族」格式：启用宏的、模板、放映版，内部都是同一个 zip+XML，
		// 结构跟 docx/xlsx/pptx 一模一样，所以预览走同一套解析。
		"docm": true, "dotx": true, "dotm": true,
		"xlsm": true, "xltx": true, "xltm": true,
		"pptm": true, "potx": true, "potm": true, "ppsx": true, "ppsm": true,
	},
}

func fileExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	return strings.TrimPrefix(ext, ".")
}

func kindOf(name string) string {
	ext := fileExt(name)
	for kind, set := range kindExts {
		if set[ext] {
			return kind
		}
	}
	return "other"
}

func pathKey(p string) string {
	return strings.ToLower(filepath.Clean(p))
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	return fmt.Sprintf("%.1f %s", float64(n)/float64(div), units[exp])
}

// sanitizeFileName 去掉路径分隔符与 Windows 非法字符，保留中文。
func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			b.WriteRune('_')
		default:
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	out = strings.Trim(out, ".")
	if out == "" {
		return "未命名文件"
	}
	if len([]rune(out)) > 120 {
		ext := filepath.Ext(out)
		base := []rune(strings.TrimSuffix(out, ext))
		if len(base) > 100 {
			base = base[:100]
		}
		out = string(base) + ext
	}
	return out
}

// uniquePath 在目录内生成不冲突的文件路径，重名时追加 (1)(2)...
func uniquePath(dir, name string) string {
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); os.IsNotExist(err) {
		return target
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, time.Now().UnixNano(), ext))
}

// lanIP 挑选用于手机访问的局域网 IPv4，优先 192.168 段。
// 每次实时探测：换 Wi-Fi、插拔网线之后地址会变，缓存住就会把手机指向一个打不开的旧地址。
func lanIP() string {
	type cand struct {
		ip   net.IP
		prio int
	}
	var best *cand
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.Contains(name, "vmware") || strings.Contains(name, "virtualbox") ||
			strings.Contains(name, "vethernet") || strings.Contains(name, "loopback") ||
			strings.Contains(name, "bluetooth") || strings.Contains(name, "蓝牙") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipnet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			prio := 0
			switch {
			case ip[0] == 192 && ip[1] == 168:
				prio = 3
			case ip[0] == 10:
				prio = 2
			case ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31:
				prio = 1
			default:
				continue
			}
			if best == nil || prio > best.prio {
				best = &cand{ip: ip, prio: prio}
			}
		}
	}
	if best != nil {
		return best.ip.String()
	}
	return ""
}