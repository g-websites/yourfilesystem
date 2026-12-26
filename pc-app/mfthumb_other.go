//go:build !windows

package main

import "errors"

// Media Foundation 是 Windows 专有的：别的系统上这条路直接判为不可用，
// 视频封面仍然靠 ffmpeg / mpv（装了哪个用哪个）。
func makeMFThumb(srcPath, dstPath string) error {
	return errors.New("当前系统没有 Media Foundation")
}

func mfAvailable() bool { return false }