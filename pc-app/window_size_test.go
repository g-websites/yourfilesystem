package main

import "testing"

func TestWindowSizeForScreen(t *testing.T) {
	cases := []struct {
		name         string
		sw, sh       int
		wantW, wantH int
	}{
		{"1920x1080", 1920, 1080, 1536, 864},
		{"2560x1440", 2560, 1440, 2048, 1152},
		{"1366x768", 1366, 768, 1093, 614},
		{"1024x768", 1024, 768, 819, 614},
		{"屏幕尺寸无效回退默认", 0, 0, 1320, 860},
	}
	for _, c := range cases {
		w, h := windowSizeForScreen(c.sw, c.sh)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: got %dx%d, want %dx%d", c.name, w, h, c.wantW, c.wantH)
		}
	}
}

func TestScreenLogicalSize(t *testing.T) {
	cases := []struct {
		name         string
		sw, sh, dpi  int
		wantW, wantH int
	}{
		{"100% 缩放 1920x1080", 1920, 1080, 96, 1920, 1080},
		{"125% 缩放 1920x1080", 1920, 1080, 120, 1536, 864},
		{"150% 缩放 1920x1080", 1920, 1080, 144, 1280, 720},
		{"175% 缩放 1920x1080", 1920, 1080, 168, 1097, 617},
		{"100% 缩放 2560x1440", 2560, 1440, 96, 2560, 1440},
		{"屏幕无效", 0, 1080, 144, 0, 0},
	}
	for _, c := range cases {
		w, h := screenLogicalSize(c.sw, c.sh, c.dpi)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: got %dx%d, want %dx%d", c.name, w, h, c.wantW, c.wantH)
		}
	}
}

func TestMinSizesForWindow(t *testing.T) {
	cases := []struct {
		w, h           int
		wantMW, wantMH int
	}{
		{1728, 972, 1040, 660},
		{1152, 648, 1040, 648},
		{987, 555, 987, 555},
	}
	for _, c := range cases {
		mw, mh := minSizesForWindow(c.w, c.h)
		if mw != c.wantMW || mh != c.wantMH {
			t.Errorf("window %dx%d: got min %dx%d, want %dx%d", c.w, c.h, mw, mh, c.wantMW, c.wantMH)
		}
	}
}

func TestInitialWindowSizeReadsScreen(t *testing.T) {
	sw, sh := primaryScreenSize()
	dpi := systemDPI()
	lw, lh := screenLogicalSize(sw, sh, dpi)
	w, h, mw, mh := initialWindowSize()
	t.Logf("primary screen: %dx%d physical, dpi=%d, logical=%dx%d -> window %dx%d (min %dx%d), physical window ≈ %dx%d",
		sw, sh, dpi, lw, lh, w, h, mw, mh, w*dpi/96, h*dpi/96)
	if w <= 0 || h <= 0 || mw <= 0 || mh <= 0 {
		t.Fatalf("invalid window size: %dx%d min %dx%d", w, h, mw, mh)
	}
	if mw > w || mh > h {
		t.Fatalf("min %dx%d exceeds window %dx%d", mw, mh, w, h)
	}
	if sw > 0 && sh > 0 {
		wantW, wantH := windowSizeForScreen(lw, lh)
		if w != wantW || h != wantH {
			t.Fatalf("initial size %dx%d, want %dx%d (logical screen %dx%d)", w, h, wantW, wantH, lw, lh)
		}
	}
}
