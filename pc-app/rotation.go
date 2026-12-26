package main

// 手机竖着拍的视频，画面在文件里其实是横着存的，容器里用 tkhd 的变换矩阵记一句
// 「显示时转 90 度」。ffmpeg（缺省开 autorotate）和 mpv 会自己把它转正，
// Media Foundation 不会 —— 所以走系统解码器抓帧时得自己读矩阵、自己转，
// 否则封面会躺倒（相册里一眼就能看出来）。

import (
	"encoding/binary"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// mp4Rotation 返回「显示这个视频时该顺时针转多少度」：0 / 90 / 180 / 270。
// 只认 mp4 / mov / m4v（其它容器读不到就说 0，封面保持原样）。
func mp4Rotation(path string) int {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".m4v":
	default:
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0
	}

	deg := 0
	walkBoxes(f, 0, st.Size(), func(b mp4Box) bool {
		if b.typ != "moov" {
			return true
		}
		walkBoxes(f, b.start, b.end, func(t mp4Box) bool {
			if t.typ != "trak" {
				return true
			}
			if d := trakRotation(f, t); d != 0 {
				deg = d
				return false // 找到视频轨的旋转就够了
			}
			return true
		})
		return false
	})
	return deg
}

type mp4Box struct {
	typ   string
	start int64 // 内容起点（跳过头部）
	end   int64
}

// readBox 在 [off, limit) 里读一个 box 的头，算出它的内容范围。
func readBox(r io.ReaderAt, off, limit int64) (mp4Box, bool) {
	if off+8 > limit {
		return mp4Box{}, false
	}
	var hdr [16]byte
	if _, err := r.ReadAt(hdr[:8], off); err != nil {
		return mp4Box{}, false
	}
	size := int64(binary.BigEndian.Uint32(hdr[:4]))
	typ := string(hdr[4:8])
	hdrLen := int64(8)
	switch size {
	case 1: // 64 位长度
		if _, err := r.ReadAt(hdr[8:16], off+8); err != nil {
			return mp4Box{}, false
		}
		size = int64(binary.BigEndian.Uint64(hdr[8:16]))
		hdrLen = 16
	case 0: // 一直到文件尾
		size = limit - off
	}
	if size < hdrLen || off+size > limit {
		return mp4Box{}, false
	}
	return mp4Box{typ: typ, start: off + hdrLen, end: off + size}, true
}

// walkBoxes 顺序遍历一层 box；visit 返回 false 表示不用再往下走。
func walkBoxes(r io.ReaderAt, start, end int64, visit func(mp4Box) bool) {
	for off := start; off < end; {
		b, ok := readBox(r, off, end)
		if !ok {
			return
		}
		if !visit(b) {
			return
		}
		off = b.end
	}
}

// trakRotation 只对「视频轨」生效：音频轨的 tkhd 里也有矩阵，别拿它当旋转。
func trakRotation(r io.ReaderAt, trak mp4Box) int {
	var tkhd *mp4Box
	isVideo := false
	walkBoxes(r, trak.start, trak.end, func(b mp4Box) bool {
		switch b.typ {
		case "tkhd":
			bb := b
			tkhd = &bb
		case "mdia":
			walkBoxes(r, b.start, b.end, func(m mp4Box) bool {
				if m.typ != "hdlr" {
					return true
				}
				var buf [12]byte
				if _, err := r.ReadAt(buf[:], m.start); err == nil {
					// hdlr: version(1) + flags(3) + pre_defined(4) + handler_type(4)
					if string(buf[8:12]) == "vide" {
						isVideo = true
					}
				}
				return false
			})
		}
		return true
	})
	if tkhd == nil || !isVideo {
		return 0
	}

	var head [4]byte
	if _, err := r.ReadAt(head[:], tkhd.start); err != nil {
		return 0
	}
	off := tkhd.start + 4 // version + flags
	if head[0] == 1 {
		off += 8 + 8 + 4 + 4 + 8 // creation, modification, track_id, reserved, duration
	} else {
		off += 4 + 4 + 4 + 4 + 4
	}
	off += 8 + 2 + 2 + 2 + 2 // reserved[2], layer, alternate_group, volume, reserved

	var m [36]byte // 9 个 16.16 定点数
	if _, err := r.ReadAt(m[:], off); err != nil {
		return 0
	}
	a := int32(binary.BigEndian.Uint32(m[0:4]))
	b := int32(binary.BigEndian.Uint32(m[4:8]))
	c := int32(binary.BigEndian.Uint32(m[12:16]))
	d := int32(binary.BigEndian.Uint32(m[16:20]))
	const one = 0x10000
	switch {
	case a == 0 && b == one && c == -one && d == 0:
		return 90
	case a == 0 && b == -one && c == one && d == 0:
		return 270
	case a == -one && b == 0 && c == 0 && d == -one:
		return 180
	}
	return 0
}

// rotateImage 把整帧顺时针转 deg 度（只支持 90 的整数倍）。
func rotateImage(src image.Image, deg int) image.Image {
	deg = ((deg % 360) + 360) % 360
	if deg == 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	switch deg {
	case 90, 270:
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	case 180:
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	default:
		return src
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			var dx, dy int
			switch deg {
			case 90: // 顺时针：原 (x,y) → (h-1-y, x)
				dx, dy = h-1-y, x
			case 180:
				dx, dy = w-1-x, h-1-y
			case 270:
				dx, dy = y, w-1-x
			}
			i := dy*dst.Stride + dx*4
			dst.Pix[i+0] = uint8(r >> 8)
			dst.Pix[i+1] = uint8(g >> 8)
			dst.Pix[i+2] = uint8(bl >> 8)
			dst.Pix[i+3] = uint8(a >> 8)
		}
	}
	return dst
}