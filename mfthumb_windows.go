//go:build windows

package main

// 视频封面第三条路：Media Foundation 源读取器（IMFSourceReader）。
//
// 装了 ffmpeg 或 mpv 时轮不到它；两个插件都没装的机器，就用 Windows 自带的解码器
// （H.264 一定有，HEVC / AV1 取决于系统装了扩展没有）从视频里抓一帧出来。
// 这样「没装插件 = 没有封面」这件事在多数机器上不再成立。
//
// 全部用 syscall 手写 COM 的 vtable 调用：不引第三方库、不加 CGO，
// 和项目里 shell 相关的那套写法一致。方法序号按 mfobjects.h / mfreadwrite.h 的声明顺序。
// 句柄一律用 unsafe.Pointer 存（不是 uintptr），这样 go vet 的 unsafeptr 检查是干净的。

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/image/draw"
)

var (
	mfplatDLL      = syscall.NewLazyDLL("mfplat.dll")
	mfreadwriteDLL = syscall.NewLazyDLL("mfreadwrite.dll")

	procMFStartup                   = mfplatDLL.NewProc("MFStartup")
	procMFCreateMediaType           = mfplatDLL.NewProc("MFCreateMediaType")
	procMFCreateSourceReaderFromURL = mfreadwriteDLL.NewProc("MFCreateSourceReaderFromURL")
)

// MF_VERSION：2.0（Windows 7 之后都认这个值）
const mfVersion = 0x00020070

var (
	mfOnce    sync.Once
	mfInitErr error
)

// mfStartup 整个进程只需要成功调一次 MFStartup；不调 MFShutdown，
// 让 Media Foundation 跟着进程一起退出，省掉「关了还能不能再用」的状态管理。
func mfStartup() error {
	mfOnce.Do(func() {
		if err := procMFStartup.Find(); err != nil {
			mfInitErr = fmt.Errorf("这台电脑没有 Media Foundation：%v", err)
			return
		}
		hr, _, _ := procMFStartup.Call(uintptr(mfVersion), 0)
		if hrFail(hr) {
			mfInitErr = fmt.Errorf("MFStartup 失败：%s", hrString(hr))
		}
	})
	return mfInitErr
}

type mfGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// MF 的通用媒体类型基准 GUID：{XXXXXXXX-0000-0010-8000-00AA00389B71}
func mfFormatGUID(code uint32) mfGUID {
	return mfGUID{code, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
}

var (
	mfMTMajorType    = mfGUID{0x48eba18e, 0xf8c9, 0x4687, [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfMTSubtype      = mfGUID{0xf7e34c9a, 0x42e8, 0x4714, [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfMTFrameSize    = mfGUID{0x1652c33d, 0xd6b2, 0x4012, [8]byte{0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d}}
	mfMediaTypeVideo = mfFormatGUID(0x73646976) // "vids"

	mfVideoFormatNV12   = mfFormatGUID(0x3231564e) // "NV12"
	mfVideoFormatYUY2   = mfFormatGUID(0x32595559) // "YUY2"
	mfVideoFormatRGB32  = mfFormatGUID(0x00000016) // D3DFMT_X8R8G8B8
	mfVideoFormatARGB32 = mfFormatGUID(0x00000015) // D3DFMT_A8R8G8B8
	mfVideoFormatRGB24  = mfFormatGUID(0x00000014) // D3DFMT_R8G8B8
)

// IMFSourceReader 的流索引常量
const (
	mfAllStreams      = 0xFFFFFFFE
	mfFirstVideoStrem = 0xFFFFFFFC
)

// IMFSourceReader::ReadSample 回的 stream flags
const (
	mfReaderfMediaTypeChanged = 0x1
	mfReaderfEndOfStream      = 0x2
)

// ---- COM 的最小封装 ----

// comCall 按方法序号调 COM 接口（vtable[index]），第一个参数永远是 this 指针。
func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	if obj == nil {
		return 0x80004003 // E_POINTER
	}
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(obj))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func comRelease(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, 2) // Release
	}
}

func hrFail(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func hrString(hr uintptr) string { return fmt.Sprintf("HRESULT 0x%08X", uint32(hr)) }

// propVariant 只需要 VT_I8 这一种形态，够 SetCurrentPosition 用。
type propVariant struct {
	vt  uint16
	r1  uint16
	r2  uint16
	r3  uint16
	val [16]byte
}

// mediaFrame 是「抓出来的一帧」：原始像素 + 尺寸 + 像素格式。
type mediaFrame struct {
	w, h   int
	subtyp mfGUID
	data   []byte
}

// makeMFThumb 用 Media Foundation 抓一帧，缩放后写成 JPEG。
func makeMFThumb(srcPath, dstPath string) error {
	if err := mfStartup(); err != nil {
		return err
	}
	srcPtr, err := syscall.UTF16PtrFromString(srcPath)
	if err != nil {
		return err
	}

	var reader unsafe.Pointer
	if hr, _, _ := procMFCreateSourceReaderFromURL.Call(
		uintptr(unsafe.Pointer(srcPtr)), 0, uintptr(unsafe.Pointer(&reader))); hrFail(hr) {
		return fmt.Errorf("系统解码器打不开这个文件（%s）", hrString(hr))
	}
	defer comRelease(reader)

	// 只要视频流：少解一路音频，抓帧快一点
	comCall(reader, 4, uintptr(mfAllStreams), 0)      // SetStreamSelection(ALL, false)
	comCall(reader, 4, uintptr(mfFirstVideoStrem), 1) // SetStreamSelection(video, true)

	// 让源读取器给出「未压缩的帧」。MS 的源读取器默认只做解复用（吐出来还是 H.264 压缩包），
	// 要拿到像素就得明确设一个未压缩的输出类型，它会自己插解码器 + 视频处理器。
	// 从最省事的开始试：NV12（H.264 解码器的原生输出，几乎都成功）→ YUY2 → RGB32 → RGB24。
	// 这里不依赖 MF_SOURCE_READER_ENABLE_VIDEO_PROCESSING 这类属性 GUID（那些值记错就静默失效），
	// 直接按「哪种类型接受得了」来协商，失败了也看得见 HRESULT。
	var lastHR uintptr
	ok := false
	for _, sub := range []mfGUID{mfVideoFormatNV12, mfVideoFormatYUY2, mfVideoFormatRGB32, mfVideoFormatRGB24} {
		mt := mfCreateVideoType(sub)
		if mt == nil {
			continue
		}
		hr := comCall(reader, 7, uintptr(mfFirstVideoStrem), 0, uintptr(mt)) // SetCurrentMediaType
		comRelease(mt)
		if !hrFail(hr) {
			ok = true
			break
		}
		lastHR = hr
	}
	if !ok {
		return fmt.Errorf("系统解码器不接受任何未压缩的像素格式（%s）", hrString(lastHR))
	}

	frame, err := mfGrabFrame(reader)
	if err != nil {
		return err
	}

	img, err := frame.toImage()
	if err != nil {
		return err
	}
	// 手机竖拍的视频在文件里是横着存的，靠容器里的矩阵记「显示时转多少度」。
	// ffmpeg / mpv 会自己转正，系统解码器不会，这里补上，免得封面躺倒。
	if deg := mp4Rotation(srcPath); deg != 0 {
		img = rotateImage(img, deg)
	}
	return writeJPEGScaled(img, dstPath)
}

// mfCreateVideoType 造一个「video / 指定子类型」的媒体类型。
func mfCreateVideoType(sub mfGUID) unsafe.Pointer {
	var mt unsafe.Pointer
	if hr, _, _ := procMFCreateMediaType.Call(uintptr(unsafe.Pointer(&mt))); hrFail(hr) || mt == nil {
		return nil
	}
	comCall(mt, 24, uintptr(unsafe.Pointer(&mfMTMajorType)), uintptr(unsafe.Pointer(&mfMediaTypeVideo))) // SetGUID
	subCopy := sub
	comCall(mt, 24, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&subCopy)))           // SetGUID
	return mt
}

// mfGrabFrame 跳到 1 秒处抓一帧；太短的片子（跳不过去）就从第 0 帧开始抓。
func mfGrabFrame(reader unsafe.Pointer) (*mediaFrame, error) {
	var lastErr error
	for _, ms := range []int64{1000, 0} {
		if err := mfSeek(reader, ms); err != nil {
			lastErr = err
			continue
		}
		frame, err := mfReadOne(reader)
		if err == nil {
			return frame, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("没能从这个视频里抓到画面")
	}
	return nil, lastErr
}

func mfSeek(reader unsafe.Pointer, ms int64) error {
	var pv propVariant
	pv.vt = 20 // VT_I8：100 纳秒为单位
	hrs := ms * 10000
	copy(pv.val[:8], unsafe.Slice((*byte)(unsafe.Pointer(&hrs)), 8))
	// 第一个参数是时间格式 GUID 的指针：指向全 0 的 GUID_NULL 表示「100 纳秒」
	// （不能传 NULL，MF 会直接解引用）
	zero := mfGUID{}
	hr := comCall(reader, 8, uintptr(unsafe.Pointer(&zero)), uintptr(unsafe.Pointer(&pv))) // SetCurrentPosition
	if hrFail(hr) {
		return fmt.Errorf("跳转到 %d 毫秒失败（%s）", ms, hrString(hr))
	}
	return nil
}

// mfReadOne 一直读到真的拿到一帧画面为止（前几个 sample 可能是空包 / 类型变更通知）。
func mfReadOne(reader unsafe.Pointer) (*mediaFrame, error) {
	for i := 0; i < 90; i++ {
		var (
			actualStream uint32
			flags        uint32
			ts           int64
			sample       unsafe.Pointer
		)
		hr := comCall(reader, 9, uintptr(mfFirstVideoStrem), 0,
			uintptr(unsafe.Pointer(&actualStream)), uintptr(unsafe.Pointer(&flags)),
			uintptr(unsafe.Pointer(&ts)), uintptr(unsafe.Pointer(&sample)))
		if hrFail(hr) {
			return nil, fmt.Errorf("读帧失败（%s）", hrString(hr))
		}
		if sample == nil {
			if flags&mfReaderfEndOfStream != 0 {
				return nil, errors.New("视频已经读到底了也没拿到画面")
			}
			continue
		}
		frame, err := mfSampleToFrame(reader, sample)
		comRelease(sample)
		if err != nil {
			return nil, err
		}
		if frame != nil {
			return frame, nil
		}
		// frame 为 nil 说明这一个包没有像素（比如类型刚变更），继续读下一个
	}
	return nil, errors.New("连续读了 90 个 sample 都没拿到画面")
}

// mfSampleToFrame 把一个 IMFSample 里的像素拷出来，顺便问清尺寸和格式。
func mfSampleToFrame(reader, sample unsafe.Pointer) (*mediaFrame, error) {
	var buf unsafe.Pointer
	if hr := comCall(sample, 41, uintptr(unsafe.Pointer(&buf))); hrFail(hr) || buf == nil { // ConvertToContiguousBuffer
		return nil, fmt.Errorf("取不到这一帧的数据（%s）", hrString(hr))
	}
	defer comRelease(buf)

	var data unsafe.Pointer
	var curLen uint32
	// Lock 的第三个参数就是当前有效长度，省得再单独问一次
	if hr := comCall(buf, 3, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&curLen))); hrFail(hr) { // Lock
		return nil, fmt.Errorf("锁定缓冲区失败（%s）", hrString(hr))
	}
	raw := make([]byte, curLen)
	if curLen > 0 && data != nil {
		copy(raw, unsafe.Slice((*byte)(data), curLen))
	}
	comCall(buf, 4) // Unlock
	if curLen == 0 {
		return nil, nil
	}

	// 抓完这一帧再问当前输出格式：源读取器可能刚插了转换器，类型会变
	sub, w, h, err := mfCurrentFormat(reader)
	if err != nil {
		return nil, err
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("系统解码器没给出画面尺寸")
	}
	return &mediaFrame{w: w, h: h, subtyp: sub, data: raw}, nil
}

func mfCurrentFormat(reader unsafe.Pointer) (mfGUID, int, int, error) {
	var mt unsafe.Pointer
	if hr := comCall(reader, 6, uintptr(mfFirstVideoStrem), uintptr(unsafe.Pointer(&mt))); hrFail(hr) || mt == nil { // GetCurrentMediaType
		mt = nil
		if hr2 := comCall(reader, 5, uintptr(mfFirstVideoStrem), 0, uintptr(unsafe.Pointer(&mt))); hrFail(hr2) || mt == nil { // GetNativeMediaType
			return mfGUID{}, 0, 0, fmt.Errorf("拿不到视频的像素格式（%s）", hrString(hr))
		}
	}
	defer comRelease(mt)

	var sub mfGUID
	if hr := comCall(mt, 10, uintptr(unsafe.Pointer(&mfMTSubtype)), uintptr(unsafe.Pointer(&sub))); hrFail(hr) { // GetGUID
		return mfGUID{}, 0, 0, fmt.Errorf("读不到像素格式（%s）", hrString(hr))
	}
	var packed uint64
	if hr := comCall(mt, 8, uintptr(unsafe.Pointer(&mfMTFrameSize)), uintptr(unsafe.Pointer(&packed))); hrFail(hr) { // GetUINT64
		return sub, 0, 0, fmt.Errorf("读不到画面尺寸（%s）", hrString(hr))
	}
	w := int(packed >> 32)
	h := int(packed & 0xFFFFFFFF)
	return sub, w, h, nil
}

func (f *mediaFrame) sameFormat(g mfGUID) bool { return f.subtyp == g }

// toImage 把原始像素转成 Go 的图片；系统给什么格式就转什么格式。
func (f *mediaFrame) toImage() (image.Image, error) {
	switch {
	case f.sameFormat(mfVideoFormatRGB32), f.sameFormat(mfVideoFormatARGB32):
		// 每像素 B/G/R/X，行尾可能有对齐填充
		if len(f.data) < f.w*f.h*4 {
			return nil, errors.New("RGB32 数据长度不够")
		}
		stride := len(f.data) / f.h
		if stride < f.w*4 {
			stride = f.w * 4
		}
		img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
		for y := 0; y < f.h; y++ {
			row := f.data[y*stride:]
			dst := img.Pix[y*img.Stride:]
			for x := 0; x < f.w; x++ {
				dst[x*4+0] = row[x*4+2] // R
				dst[x*4+1] = row[x*4+1] // G
				dst[x*4+2] = row[x*4+0] // B
				dst[x*4+3] = 0xFF
			}
		}
		return img, nil

	case f.sameFormat(mfVideoFormatNV12):
		need := f.w * f.h * 3 / 2
		if len(f.data) < need {
			return nil, errors.New("NV12 数据长度不够")
		}
		ycbcr := image.NewYCbCr(image.Rect(0, 0, f.w, f.h), image.YCbCrSubsampleRatio420)
		for y := 0; y < f.h; y++ {
			copy(ycbcr.Y[y*ycbcr.YStride:], f.data[y*f.w:(y+1)*f.w])
		}
		uv := f.data[f.w*f.h:]
		for y := 0; y < f.h/2; y++ {
			for x := 0; x < f.w/2; x++ {
				i := (y*(f.w/2) + x) * 2
				ycbcr.Cb[y*ycbcr.CStride+x] = uv[i]
				ycbcr.Cr[y*ycbcr.CStride+x] = uv[i+1]
			}
		}
		return ycbcr, nil

	case f.sameFormat(mfVideoFormatYUY2):
		if len(f.data) < f.w*f.h*2 {
			return nil, errors.New("YUY2 数据长度不够")
		}
		img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
		for y := 0; y < f.h; y++ {
			row := f.data[y*f.w*2:]
			for x := 0; x+1 < f.w; x += 2 {
				y0 := row[x*2]
				u := row[x*2+1]
				y1 := row[x*2+2]
				v := row[x*2+3]
				r0, g0, b0 := color.YCbCrToRGB(y0, u, v)
				r1, g1, b1 := color.YCbCrToRGB(y1, u, v)
				img.SetRGBA(x, y, color.RGBA{r0, g0, b0, 0xFF})
				img.SetRGBA(x+1, y, color.RGBA{r1, g1, b1, 0xFF})
			}
		}
		return img, nil

	case f.sameFormat(mfVideoFormatRGB24):
		if len(f.data) < f.w*f.h*3 {
			return nil, errors.New("RGB24 数据长度不够")
		}
		stride := f.w * 3
		img := image.NewRGBA(image.Rect(0, 0, f.w, f.h))
		for y := 0; y < f.h; y++ {
			row := f.data[y*stride:]
			dst := img.Pix[y*img.Stride:]
			for x := 0; x < f.w; x++ {
				dst[x*4+0] = row[x*3+0]
				dst[x*4+1] = row[x*3+1]
				dst[x*4+2] = row[x*3+2]
				dst[x*4+3] = 0xFF
			}
		}
		return img, nil
	}

	return nil, fmt.Errorf("系统解码器给的像素格式（%08X）暂时转不了", f.subtyp.Data1)
}

// writeJPEGScaled 把整帧缩到 thumbMaxEdge 以内（不放大），按和质量写 JPEG。
// 和 makeImageThumb 一样先写 .tmp 再改名，避免半张图被前端读到。
func writeJPEGScaled(img image.Image, dstPath string) error {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return errors.New("画面是空的")
	}
	out := img
	long := w
	if h > long {
		long = h
	}
	if long > thumbMaxEdge {
		nw := w * thumbMaxEdge / long
		nh := h * thumbMaxEdge / long
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		rgba := image.NewRGBA(image.Rect(0, 0, nw, nh))
		draw.ApproxBiLinear.Scale(rgba, rgba.Bounds(), img, b, draw.Src, nil)
		out = rgba
	}

	tmp := dstPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := jpeg.Options{Quality: 82}
	if err := jpeg.Encode(f, out, &enc); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dstPath)
}

// mfAvailable 探测这台电脑有没有可用的 Media Foundation（给测试和诊断用）。
func mfAvailable() bool { return mfStartup() == nil }