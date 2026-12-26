package main

import (
	"math"
	"syscall"
	"unsafe"
)

const (
	defaultWindowWidth  = 1320
	defaultWindowHeight = 860
	// 与 Wails 窗口的最小宽高保持一致
	minWindowWidth  = 1040
	minWindowHeight = 660
)

var (
	windowUser32         = syscall.NewLazyDLL("user32.dll")
	windowShcore         = syscall.NewLazyDLL("shcore.dll")
	procGetSystemMetrics = windowUser32.NewProc("GetSystemMetrics")
	procGetDpiForSystem  = windowUser32.NewProc("GetDpiForSystem")
	procMonitorFromPoint = windowUser32.NewProc("MonitorFromPoint")
	procGetDpiForMonitor = windowShcore.NewProc("GetDpiForMonitor")
)

// primaryScreenSize 读取主屏幕物理宽高（像素）；失败返回 0。
func primaryScreenSize() (int, int) {
	const smCxScreen = 0
	const smCyScreen = 1
	if procGetSystemMetrics.Find() != nil {
		return 0, 0
	}
	w, _, _ := procGetSystemMetrics.Call(smCxScreen)
	h, _, _ := procGetSystemMetrics.Call(smCyScreen)
	return int(w), int(h)
}

// systemDPI 读取主屏的有效 DPI（100% 缩放为 96，150% 为 144）；读不到按 96 处理。
func systemDPI() int {
	// 优先用 GetDpiForMonitor 直接读主屏（(0,0) 点对应的主显示器，MDT_EFFECTIVE_DPI）
	if procGetDpiForMonitor.Find() == nil && procMonitorFromPoint.Find() == nil {
		if hmon, _, _ := procMonitorFromPoint.Call(0, 1); hmon != 0 {
			var dpiX, dpiY uint32
			hr, _, _ := procGetDpiForMonitor.Call(
				hmon, 0,
				uintptr(unsafe.Pointer(&dpiX)),
				uintptr(unsafe.Pointer(&dpiY)),
			)
			if hr == 0 && dpiX > 0 {
				return int(dpiX)
			}
		}
	}
	if procGetDpiForSystem.Find() != nil {
		return 96
	}
	dpi, _, _ := procGetDpiForSystem.Call()
	if dpi == 0 {
		return 96
	}
	return int(dpi)
}

// screenLogicalSize 把物理屏幕像素换算成 Wails 使用的 96-DPI 逻辑像素。
// Wails 创建窗口时会把 Width/Height 再乘以窗口所在屏幕的 DPI 缩放比例，
// 所以这里必须先除掉缩放，否则在 125% / 150% 缩放的电脑上窗口会超出屏幕。
func screenLogicalSize(screenW, screenH, dpi int) (int, int) {
	if screenW <= 0 || screenH <= 0 {
		return 0, 0
	}
	if dpi <= 0 {
		dpi = 96
	}
	return int(math.Round(float64(screenW) * 96 / float64(dpi))), int(math.Round(float64(screenH) * 96 / float64(dpi)))
}

// windowSizeForScreen 按屏幕宽高的 80% 计算启动窗口大小（输入为逻辑像素）；
// 屏幕无效时退回默认尺寸。
func windowSizeForScreen(screenW, screenH int) (int, int) {
	if screenW <= 0 || screenH <= 0 {
		return defaultWindowWidth, defaultWindowHeight
	}
	w := int(math.Round(float64(screenW) * 0.8))
	h := int(math.Round(float64(screenH) * 0.8))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

// minSizesForWindow 计算启动窗口的最小尺寸：常规屏幕沿用 1040×660；
// 高分屏逻辑屏幕本身较小、90% 达不到这个尺寸时，不再强行放大到超出屏幕。
func minSizesForWindow(w, h int) (int, int) {
	mw, mh := minWindowWidth, minWindowHeight
	if w < mw {
		mw = w
	}
	if h < mh {
		mh = h
	}
	if mw < 1 {
		mw = 1
	}
	if mh < 1 {
		mh = 1
	}
	return mw, mh
}

// initialWindowSize 启动前读取电脑屏幕物理宽高与系统 DPI，
// 换算成逻辑像素后取 80% 作为默认窗口尺寸，并返回不超出该窗口的最小尺寸。
func initialWindowSize() (width, height, minWidth, minHeight int) {
	screenW, screenH := primaryScreenSize()
	logicalW, logicalH := screenLogicalSize(screenW, screenH, systemDPI())
	width, height = windowSizeForScreen(logicalW, logicalH)
	minWidth, minHeight = minSizesForWindow(width, height)
	return width, height, minWidth, minHeight
}
