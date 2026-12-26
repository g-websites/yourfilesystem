package main

import (
	"os"
	"testing"
)

func TestWindowStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := windowState{X: 120, Y: 80, Width: 1400, Height: 900, Maximized: true}
	if err := saveWindowState(dir, want); err != nil {
		t.Fatal(err)
	}
	got, ok := loadWindowState(dir)
	if !ok {
		t.Fatal("loadWindowState returned false")
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := os.Stat(windowStatePath(dir)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadWindowStateMissingOrInvalid(t *testing.T) {
	dir := t.TempDir()
	if _, ok := loadWindowState(dir); ok {
		t.Fatal("missing file should not load")
	}
	if err := os.WriteFile(windowStatePath(dir), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadWindowState(dir); ok {
		t.Fatal("invalid json should not load")
	}
	if err := saveWindowState(dir, windowState{X: 0, Y: 0, Width: 50, Height: 50}); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadWindowState(dir); ok {
		t.Fatal("too small window state should not load")
	}
}

func TestFitWindowStateToRect(t *testing.T) {
	// 在屏幕范围内：保持原样
	st := windowState{X: 200, Y: 120, Width: 1200, Height: 800}
	if got, ok := fitWindowStateToRect(st, 0, 0, 1920, 1080); !ok || got != st {
		t.Fatalf("inside screen changed: %+v ok=%v", got, ok)
	}
	// 落在屏幕右下角外：拉回屏幕内
	got, ok := fitWindowStateToRect(windowState{X: 1800, Y: 1000, Width: 1200, Height: 800}, 0, 0, 1920, 1080)
	if !ok || got.X != 720 || got.Y != 280 || got.Width != 1200 || got.Height != 800 {
		t.Fatalf("off-screen fit got %+v ok=%v", got, ok)
	}
	// 超出当前屏幕尺寸：宽高收敛到屏幕大小
	got, ok = fitWindowStateToRect(windowState{X: -100, Y: -50, Width: 4000, Height: 3000}, 0, 0, 1920, 1080)
	if !ok || got.X != 0 || got.Y != 0 || got.Width != 1920 || got.Height != 1080 {
		t.Fatalf("oversize fit got %+v ok=%v", got, ok)
	}
	// 副屏在主屏左侧（负坐标）：保持在副屏内
	st = windowState{X: -1600, Y: 50, Width: 1200, Height: 800}
	if got, ok := fitWindowStateToRect(st, -1920, 0, 3840, 1080); !ok || got != st {
		t.Fatalf("left secondary monitor changed: %+v ok=%v", got, ok)
	}
	// 无效尺寸：丢弃
	if _, ok := fitWindowStateToRect(windowState{X: 0, Y: 0, Width: 100, Height: 100}, 0, 0, 1920, 1080); ok {
		t.Fatal("too small state should be invalid")
	}
}

func TestPrepareWindowOptionsUsesSavedSize(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	// 用物理像素保存一个 1200×700 的窗口，按当前主屏 DPI 换算成 Wails 逻辑像素
	st := windowState{X: 100, Y: 60, Width: 1200, Height: 700}
	if err := saveWindowState(a.dataDir, st); err != nil {
		t.Fatal(err)
	}
	w, h, mw, mh := a.prepareWindowOptions()
	dpi := systemDPI()
	wantW, wantH := screenLogicalSize(1200, 700, dpi)
	if w != wantW || h != wantH {
		t.Fatalf("got %dx%d, want %dx%d (dpi=%d)", w, h, wantW, wantH, dpi)
	}
	if mw > w || mh > h {
		t.Fatalf("min %dx%d exceeds saved window %dx%d", mw, mh, w, h)
	}
	if a.windowSaved == nil || a.windowSaved.Width != 1200 || a.windowSaved.Height != 700 {
		t.Fatalf("saved state not kept: %+v", a.windowSaved)
	}
}

func TestPrepareWindowOptionsDefaultIs80Percent(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	w, h, _, _ := a.prepareWindowOptions()
	wantW, wantH, _, _ := initialWindowSize()
	if w != wantW || h != wantH {
		t.Fatalf("no saved state: got %dx%d, want default %dx%d", w, h, wantW, wantH)
	}
	if a.windowSaved != nil {
		t.Fatalf("should not have saved state: %+v", a.windowSaved)
	}
}
