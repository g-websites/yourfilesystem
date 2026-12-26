package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// /view 对浏览器自己能解的格式要原样透传，不能白白转码。
func TestServeViewPassesThroughWebSafe(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	dir := t.TempDir()
	jpgPath := filepath.Join(dir, "普通照片.jpg")
	makeJPEG(t, jpgPath, 640, 480)
	st, err := os.Stat(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, thumb_status, created_at, missing)
		VALUES(?,?,?,?,?,?,?,?,?,?,0)`,
		"普通照片.jpg", "jpg", "image", st.Size(), st.ModTime().Unix(), jpgPath, pathKey(jpgPath), "dir", "none", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	sid := strconv.FormatInt(id, 10)

	rec := httptest.NewRecorder()
	a.serveView(rec, httptest.NewRequest("GET", "/view/"+sid, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("jpg 走 /view 应该 200，实际 %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
		t.Fatalf("Content-Type 应为 image/jpeg，实际 %q", got)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("返回内容为空")
	}

	// /media/<id> 也要照常工作（两个前缀共用 fileIDFromPath）
	rec2 := httptest.NewRecorder()
	a.serveMedia(rec2, httptest.NewRequest("GET", "/media/"+sid, nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("/media 应 200，实际 %d", rec2.Code)
	}
}

// 哪些格式必须走转码，别把 jpg/png 也拖进去。
func TestWebSafeImage(t *testing.T) {
	for _, e := range []string{"heic", "heif", "tif", "tiff"} {
		if webSafeImage(e) {
			t.Fatalf("%s 应该被判为需要转码", e)
		}
	}
	for _, e := range []string{"jpg", "jpeg", "png", "gif", "webp", "avif", "svg", "bmp"} {
		if !webSafeImage(e) {
			t.Fatalf("%s 浏览器自己能解，不该转码", e)
		}
	}
}
