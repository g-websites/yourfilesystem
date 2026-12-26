package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

const windowStateFileName = "window_state.json"

// windowState 记录上一次关闭时的窗口位置与宽高（物理像素，屏幕坐标）。
type windowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized,omitempty"`
}

var (
	procGetWindowRect      = windowUser32.NewProc("GetWindowRect")
	procSetWindowPos       = windowUser32.NewProc("SetWindowPos")
	procGetWindowPlacement = windowUser32.NewProc("GetWindowPlacement")
	procShowWindow         = windowUser32.NewProc("ShowWindow")
	procIsZoomed           = windowUser32.NewProc("IsZoomed")
	procGetClassNameW      = windowUser32.NewProc("GetClassNameW")
)

type winPoint struct {
	X, Y int32
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type windowPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    winPoint
	PtMaxPosition    winPoint
	RcNormalPosition winRect
}

const (
	swShowMaximized   = 3
	swShowMinimized   = 2
	swShowMinNoActive = 7
	swpNoZOrder       = 0x0004
	swpNoActivate     = 0x0010
)

func windowStatePath(dataDir string) string {
	return filepath.Join(dataDir, windowStateFileName)
}

func loadWindowState(dataDir string) (windowState, bool) {
	var st windowState
	data, err := os.ReadFile(windowStatePath(dataDir))
	if err != nil {
		return st, false
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, false
	}
	if st.Width < 200 || st.Height < 100 {
		return st, false
	}
	return st, true
}

func saveWindowState(dataDir string, st windowState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	path := windowStatePath(dataDir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(path, data, 0o644)
	}
	return nil
}

func virtualScreenRect() (left, top, width, height int) {
	if procGetSystemMetrics.Find() != nil {
		return 0, 0, 0, 0
	}
	const (
		smXVirtualScreen  = 76
		smYVirtualScreen  = 77
		smCxVirtualScreen = 78
		smCyVirtualScreen = 79
	)
	x, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	y, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	w, _, _ := procGetSystemMetrics.Call(smCxVirtualScreen)
	h, _, _ := procGetSystemMetrics.Call(smCyVirtualScreen)
	return int(int32(x)), int(int32(y)), int(w), int(h)
}

// fitWindowStateToScreen 把上次保存的窗口矩形收敛到当前虚拟桌面范围内，
// 防止换了分辨率或拔掉副屏后窗口落在屏幕外。
func fitWindowStateToScreen(st windowState) (windowState, bool) {
	vl, vt, vw, vh := virtualScreenRect()
	return fitWindowStateToRect(st, vl, vt, vw, vh)
}

func fitWindowStateToRect(st windowState, vl, vt, vw, vh int) (windowState, bool) {
	if st.Width < 200 || st.Height < 100 {
		return st, false
	}
	if vw <= 0 || vh <= 0 {
		return st, true
	}
	if st.Width > vw {
		st.Width = vw
	}
	if st.Height > vh {
		st.Height = vh
	}
	if st.X < vl {
		st.X = vl
	}
	if st.Y < vt {
		st.Y = vt
	}
	if st.X+st.Width > vl+vw {
		st.X = vl + vw - st.Width
	}
	if st.Y+st.Height > vt+vh {
		st.Y = vt + vh - st.Height
	}
	if st.X < vl {
		st.X = vl
	}
	if st.Y < vt {
		st.Y = vt
	}
	return st, true
}

// findMainWindowHandle 按「当前进程 + 窗口类名 wailsWindow」查找主窗口。
// 不能按窗口标题找：标题栏上的文字被清掉了（左侧栏顶部已有名称）。
func findMainWindowHandle() uintptr {
	pid := uint32(os.Getpid())
	var found uintptr
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		var p uint32
		procGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&p)))
		if p != pid {
			return 1
		}
		var buf [64]uint16
		n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 && syscall.UTF16ToString(buf[:n]) == "wailsWindow" {
			found = h
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return found
}

func captureWindowState() (windowState, bool) {
	var st windowState
	h := findMainWindowHandle()
	if h == 0 {
		return st, false
	}
	var wp windowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	ok, _, _ := procGetWindowPlacement.Call(h, uintptr(unsafe.Pointer(&wp)))
	if ok == 0 {
		return st, false
	}
	zoomed, _, _ := procIsZoomed.Call(h)
	st.Maximized = zoomed != 0
	if st.Maximized || wp.ShowCmd == swShowMinimized || wp.ShowCmd == swShowMinNoActive {
		// 最大化 / 最小化时保存还原后的正常窗口位置和大小
		st.X = int(wp.RcNormalPosition.Left)
		st.Y = int(wp.RcNormalPosition.Top)
		st.Width = int(wp.RcNormalPosition.Right - wp.RcNormalPosition.Left)
		st.Height = int(wp.RcNormalPosition.Bottom - wp.RcNormalPosition.Top)
	} else {
		var r winRect
		ok, _, _ = procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		if ok == 0 {
			return st, false
		}
		st.X = int(r.Left)
		st.Y = int(r.Top)
		st.Width = int(r.Right - r.Left)
		st.Height = int(r.Bottom - r.Top)
	}
	if st.Width < 200 || st.Height < 100 {
		return st, false
	}
	return st, true
}

// prepareWindowOptions 计算启动窗口尺寸：
// 有上次保存的记录就用上次的宽高（按当前 DPI 换算成 Wails 逻辑像素）；
// 没有则按屏幕的 80% × 80%。位置稍后在 startup 里恢复。
func (a *App) prepareWindowOptions() (width, height, minWidth, minHeight int) {
	if st, ok := loadWindowState(a.dataDir); ok {
		if fitted, valid := fitWindowStateToScreen(st); valid {
			a.windowMu.Lock()
			a.windowSaved = &fitted
			a.windowMu.Unlock()
			lw, lh := screenLogicalSize(fitted.Width, fitted.Height, systemDPI())
			if lw >= 200 && lh >= 100 {
				mw, mh := minSizesForWindow(lw, lh)
				return lw, lh, mw, mh
			}
		}
	}
	return initialWindowSize()
}

func (a *App) applySavedWindowBounds() {
	a.windowMu.Lock()
	st := a.windowSaved
	a.windowMu.Unlock()
	if st == nil {
		return
	}
	h := findMainWindowHandle()
	if h == 0 {
		log.Printf("window bounds: main window not found")
		return
	}
	procSetWindowPos.Call(
		h, 0,
		uintptr(st.X), uintptr(st.Y),
		uintptr(st.Width), uintptr(st.Height),
		swpNoZOrder|swpNoActivate,
	)
	if st.Maximized {
		procShowWindow.Call(h, swShowMaximized)
	}
}

// saveWindowBounds 把当前窗口位置 / 大小写入 window_state.json；
// force=false 时只在位置或大小变化时写盘。
func (a *App) saveWindowBounds(force bool) {
	st, ok := captureWindowState()
	if !ok {
		return
	}
	data, err := json.Marshal(st)
	if err != nil {
		return
	}
	key := string(data)
	a.windowMu.Lock()
	if !force && a.windowLastSaved == key {
		a.windowMu.Unlock()
		return
	}
	a.windowLastSaved = key
	a.windowMu.Unlock()
	if err := saveWindowState(a.dataDir, st); err != nil {
		log.Printf("save window bounds: %v", err)
	}
}

func (a *App) onBeforeClose(_ context.Context) bool {
	a.saveWindowBounds(true)
	return false
}

// startWindowBoundsWatcher 每 2 秒检查一次窗口位置/大小，变化就保存，
// 这样即使异常退出也能记住上一次的窗口状态。
func (a *App) startWindowBoundsWatcher() {
	a.windowMu.Lock()
	if a.windowWatchStop != nil {
		a.windowMu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.windowWatchStop = stop
	a.windowMu.Unlock()
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.saveWindowBounds(false)
			}
		}
	}()
}

func (a *App) stopWindowBoundsWatcher() {
	a.windowMu.Lock()
	stop := a.windowWatchStop
	a.windowWatchStop = nil
	a.windowMu.Unlock()
	if stop != nil {
		close(stop)
	}
}
