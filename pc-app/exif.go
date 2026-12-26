package main

import (
	"encoding/binary"
	"image"
	"io"
	"os"
)

// jpegOrientation 读取 JPEG 的 EXIF Orientation 标记，失败返回 1。
func jpegOrientation(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 1
	}
	defer f.Close()
	buf := make([]byte, 256*1024)
	n, _ := io.ReadFull(f, buf)
	head := buf[:n]
	if len(head) < 4 || head[0] != 0xFF || head[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(head) {
		if head[i] != 0xFF {
			i++
			continue
		}
		marker := head[i+1]
		if marker == 0xFF {
			i++
			continue
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		segLen := int(binary.BigEndian.Uint16(head[i+2 : i+4]))
		if segLen < 2 {
			break
		}
		segStart := i + 4
		segEnd := i + 2 + segLen
		if segEnd > len(head) {
			segEnd = len(head)
		}
		if marker == 0xE1 && segEnd-segStart > 8 && string(head[segStart:segStart+4]) == "Exif" {
			if o := parseTIFFOrientation(head[segStart+6 : segEnd]); o >= 1 && o <= 8 {
				return o
			}
		}
		i = segEnd
	}
	return 1
}

func parseTIFFOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch {
	case b[0] == 'I' && b[1] == 'I':
		order = binary.LittleEndian
	case b[0] == 'M' && b[1] == 'M':
		order = binary.BigEndian
	default:
		return 1
	}
	ifdOffset := int(order.Uint32(b[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(b) {
		return 1
	}
	count := int(order.Uint16(b[ifdOffset : ifdOffset+2]))
	pos := ifdOffset + 2
	for i := 0; i < count; i++ {
		if pos+12 > len(b) {
			return 1
		}
		tag := order.Uint16(b[pos : pos+2])
		typ := order.Uint16(b[pos+2 : pos+4])
		val := order.Uint16(b[pos+8 : pos+10])
		_ = typ
		if tag == 0x0112 {
			if val >= 1 && val <= 8 {
				return int(val)
			}
			return 1
		}
		pos += 12
	}
	return 1
}

func applyOrientation(src image.Image, o int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || o <= 1 || o > 8 {
		return src
	}
	var dst *image.RGBA
	swap := o >= 5
	if swap {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			dst.Set(nx, ny, c)
		}
	}
	return dst
}
