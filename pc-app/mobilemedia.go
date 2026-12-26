package main

// 手机端在线播放音频/视频：/m/media/<id>
//
// 关键是用 http.ServeContent——它自己认 Range 头、回 206、支持从中间某个字节开始发。
// 手机播放器拖动进度条时就是发一个 "Range: bytes=1234567-"，服务端必须能接着发，
// 否则只能整段下载完才能播。文件多大都不拦：这里只是「边读边发」，不转码、不进内存，
// 2 GB 的片子和 2 MB 的占用一样；真放不动是手机解码和带宽的事，不是电脑端。

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// mediaMime 给手机播放器一个准的 Content-Type：它靠这个决定用哪个解码器。
// 认不出来就按 kind 兜底（视频 mp4、音频 mp3），仍不行才交给 octet-stream。
func mediaMime(ext, kind string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "mp4", "m4v":
		return "video/mp4"
	case "mov":
		return "video/quicktime"
	case "mkv":
		return "video/x-matroska"
	case "webm":
		return "video/webm"
	case "avi":
		return "video/x-msvideo"
	case "wmv":
		return "video/x-ms-wmv"
	case "flv":
		return "video/x-flv"
	case "ts", "m2ts":
		return "video/mp2t"
	case "mpg", "mpeg":
		return "video/mpeg"
	case "3gp":
		return "video/3gpp"
	case "rmvb", "rm":
		return "application/vnd.rn-realmedia"
	case "mp3":
		return "audio/mpeg"
	case "m4a":
		return "audio/mp4"
	case "aac":
		return "audio/aac"
	case "wav":
		return "audio/wav"
	case "flac":
		return "audio/flac"
	case "ogg", "opus":
		return "audio/ogg"
	case "wma":
		return "audio/x-ms-wma"
	case "ape":
		return "audio/x-ape"
	}
	if ct := mimeByExt(ext); ct != "application/octet-stream" {
		return ct
	}
	switch strings.ToLower(kind) {
	case "video":
		return "video/mp4"
	case "audio":
		return "audio/mpeg"
	}
	return "application/octet-stream"
}

func (a *App) mobileMedia(w http.ResponseWriter, r *http.Request) {
	id, err := a.mobileLastID(r.URL.Path)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件 id 不对"})
		return
	}
	var abs, name, kind string
	if err := a.db.QueryRow("SELECT abs_path, name, kind FROM files WHERE id = ?", id).Scan(&abs, &name, &kind); err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "文件记录不存在"})
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "磁盘上的文件已不存在"})
		return
	}

	// 手机自带播放器解不了源文件的音轨时（例如 iPhone MOV 的 PCM 音频），
	// 改用电脑端 ffmpeg 按需转出的 AAC 版本；原文件音频兼容就直接发原文件。
	servePath := abs
	serveName := name
	if strings.EqualFold(kind, "video") {
		if p := a.mobilePlaybackPath(id, abs, st); p != "" && p != abs {
			servePath = p
			serveName = strings.TrimSuffix(name, filepath.Ext(name)) + ".mp4"
		}
	}

	f, err := os.Open(servePath)
	if err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "磁盘上的文件已不存在"})
		return
	}
	defer f.Close()
	st, err = f.Stat()
	if err != nil || st.IsDir() {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "磁盘上的文件已不存在"})
		return
	}

	w.Header().Set("Content-Type", mediaMime(filepath.Ext(servePath), kind))
	// 手机上要能不停拖动，所以别让浏览器/播放器缓存成整段；Range 交给 ServeContent 处理
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, serveName, st.ModTime(), f)
}
