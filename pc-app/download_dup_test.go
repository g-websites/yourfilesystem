package main

// 下载前「同名文件」检查的测试

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 目标文件夹里已经有同名文件时，检查要认出来
func TestCheckDownloadNameFindsExisting(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("a"), 4096)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	// 先放一个同名文件（大小不同）
	old := filepath.Join(lib, "mysql-8.0.46-winx64.zip")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := a.CheckDownloadName(srv.URL+"/mysql-8.0.46-winx64.zip", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "mysql-8.0.46-winx64.zip" {
		t.Fatalf("名字取错了：%q", got.Name)
	}
	if got.Existing != "mysql-8.0.46-winx64.zip" {
		t.Fatalf("应该认出同名文件，实际 existing=%q", got.Existing)
	}
	if got.SameSize {
		t.Fatal("大小明显不一样，不该标 sameSize")
	}

	// 大小也一样 → 额外标出来
	if err := os.WriteFile(old, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	got2, err := a.CheckDownloadName(srv.URL+"/mysql-8.0.46-winx64.zip", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if !got2.SameSize {
		t.Fatal("大小一样时该标 sameSize，好提示「可能是同一个文件」")
	}
}

// 没有同名文件时不能误报（否则每次下载都要弹一次确认）
func TestCheckDownloadNameNoConflict(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := []byte("hello")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	// 名字相近但不是同名
	_ = os.WriteFile(filepath.Join(lib, "mysql-8.0.46-winx64 (1).zip"), []byte("x"), 0o644)

	got, err := a.CheckDownloadName(srv.URL+"/mysql-8.0.46-winx64.zip", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Existing != "" {
		t.Fatalf("不该报冲突，实际报到 %q", got.Existing)
	}
}

// 子文件夹要分开看：根目录有同名不算进子目录的冲突
func TestCheckDownloadNameRespectsSub(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "3")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte("abc"))
	}))
	defer srv.Close()

	_ = os.WriteFile(filepath.Join(lib, "a.zip"), []byte("root"), 0o644)
	sub := filepath.Join(lib, "2026", "12")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	got, _ := a.CheckDownloadName(srv.URL+"/a.zip", 1, "2026/12")
	if got.Existing != "" {
		t.Fatalf("子目录里没有 a.zip，不该报冲突：%q", got.Existing)
	}

	_ = os.WriteFile(filepath.Join(sub, "a.zip"), []byte("in sub"), 0o644)
	got2, _ := a.CheckDownloadName(srv.URL+"/a.zip", 1, "2026/12")
	if got2.Existing != "a.zip" {
		t.Fatalf("子目录里的同名文件没认出来：%q", got2.Existing)
	}
	if got2.Sub != "2026/12" {
		t.Fatalf("子路径带错了：%q", got2.Sub)
	}
}

// 服务器给的 Content-Disposition 名字优先于网址最后一段
func TestCheckDownloadNameUsesDisposition(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="real-name.zip"`)
		w.Header().Set("Content-Length", "3")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write([]byte("abc"))
	}))
	defer srv.Close()

	_ = os.WriteFile(filepath.Join(lib, "real-name.zip"), []byte("old"), 0o644)

	got, err := a.CheckDownloadName(srv.URL+"/download.php?id=9", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "real-name.zip" {
		t.Fatalf("该用 Content-Disposition 里的名字，实际 %q", got.Name)
	}
	if got.Existing != "real-name.zip" {
		t.Fatalf("该认出已存在的 real-name.zip，实际 %q", got.Existing)
	}
}

// 网址打不通时不能把下载卡住：检查失败就当没冲突，让下载自己去报错
func TestCheckDownloadNameSurvivesBadSite(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	got, err := a.CheckDownloadName(srv.URL+"/x.zip", 1, "")
	if err != nil {
		t.Fatalf("探测失败不该直接报错：%v", err)
	}
	if got.Name != "x.zip" {
		t.Fatalf("探测失败时该退回按网址猜名字，实际 %q", got.Name)
	}
	if got.Existing != "" {
		t.Fatal("探测失败时不该报冲突")
	}
}

// 地址本身不合法要明确拒掉
func TestCheckDownloadNameRejectsEmpty(t *testing.T) {
	a, _ := hlsLib(t)
	defer a.db.Close()

	if _, err := a.CheckDownloadName("   ", 1, ""); err == nil {
		t.Fatal("空地址该报错")
	}
	if _, err := a.CheckDownloadName("https://example.com/a.zip", 999, ""); err == nil {
		t.Fatal("不存在的文件夹该报错")
	}
}

// 确认「继续下载」之后的实际行为：另存成 (1)，原文件一个字节都不动
func TestDownloadSameNameSavesAside(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("new"), 1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	oldPath := filepath.Join(lib, "dup.zip")
	oldBody := []byte("OLD CONTENT")
	if err := os.WriteFile(oldPath, oldBody, 0o644); err != nil {
		t.Fatal(err)
	}

	task, err := a.StartDownload(srv.URL+"/dup.zip", 1, "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	waitStatus(t, a, task.ID, dlDone, 20*time.Second)

	// 老文件没被动过
	if buf, _ := os.ReadFile(oldPath); !bytes.Equal(buf, oldBody) {
		t.Fatal("同名老文件被覆盖了")
	}
	// 新文件按 (1) 另存
	newPath := filepath.Join(lib, "dup (1).zip")
	buf, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatalf("没另存成 dup (1).zip: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatal("另存的文件内容不对")
	}
	if !strings.Contains(task.Name, "dup") {
		t.Fatalf("任务名字不对：%q", task.Name)
	}
}

// m3u8 合并出来的文件内容相同也照存：第二份起自动改名
func TestDownloadM3U8SameContentSavedAside(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	files := map[string][]byte{"v/init.mp4": []byte("INIT"), "v/a.m4s": []byte("AAAA")}
	var pl strings.Builder
	pl.WriteString("#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:4.0,\na.m4s\n#EXT-X-ENDLIST\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "v/片子.m3u8" {
			_, _ = w.Write([]byte(pl.String()))
			return
		}
		if b, ok := files[p]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	for i := 0; i < 2; i++ {
		task, err := a.StartDownload(srv.URL+"/v/片子.m3u8", 1, "", 1, "merge")
		if err != nil {
			t.Fatal(err)
		}
		got := waitStatus(t, a, task.ID, dlDone, 20*time.Second)
		if i == 1 && !strings.Contains(got.Note, "照样存了一份") {
			t.Fatalf("第二份该提示内容重复但已另存，实际 Note=%q", got.Note)
		}
	}

	entries, _ := os.ReadDir(lib)
	var mp4 []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".mp4") {
			mp4 = append(mp4, e.Name())
		}
	}
	if len(mp4) != 2 {
		t.Fatalf("两份都要留着，实际 %d 个 mp4：%v", len(mp4), mp4)
	}
	for _, name := range mp4 {
		buf, err := os.ReadFile(filepath.Join(lib, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(buf) != "INITAAAA" {
			t.Fatalf("%s 内容不对：%q", name, string(buf))
		}
	}
}
