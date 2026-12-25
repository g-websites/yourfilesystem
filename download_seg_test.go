package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSplitSegments(t *testing.T) {
	if got := splitSegments(0, 4); len(got) != 1 {
		t.Fatalf("未知长度应返回单段: %v", got)
	}
	// 12 MB、4 线程 → 4 段，每段 3 MB
	segs := splitSegments(12<<20, 4)
	if len(segs) != 4 {
		t.Fatalf("12MB 应切 4 段，实际 %d", len(segs))
	}
	if segs[0][0] != 0 || segs[3][1] != 12<<20 {
		t.Fatalf("分段首尾不对: %v", segs)
	}
	for i := 1; i < len(segs); i++ {
		if segs[i][0] != segs[i-1][1] {
			t.Fatalf("分段不连续: %v", segs)
		}
	}
	// 3 MB 只切 3 段（每段不小于 1 MB），且不越界
	if got := splitSegments(3<<20, 4); len(got) != 3 || got[2][1] != 3<<20 {
		t.Fatalf("3MB 分段不对: %v", got)
	}
	// 1 MB 以下就一段
	if got := splitSegments(200<<10, 4); len(got) != 1 {
		t.Fatalf("小文件应单段: %v", got)
	}
	// 用户选 1 线程 → 哪怕文件很大也只切 1 段（就是不并行）
	if got := splitSegments(64<<20, 1); len(got) != 1 {
		t.Fatalf("1 线程应只切 1 段，实际 %d", len(got))
	}
	// 用户选 10 线程、文件够大 → 10 段，且每段都不小于 1 MB
	if got := splitSegments(100<<20, 10); len(got) != 10 {
		t.Fatalf("10 线程应切 10 段，实际 %d", len(got))
	}
	// 传 0 / 超过 10 都要被收进 1..10
	if got := splitSegments(100<<20, 0); len(got) != 1 {
		t.Fatalf("0 线程应按单段处理，实际 %d", len(got))
	}
	if got := splitSegments(100<<20, 99); len(got) != dlSegMax {
		t.Fatalf("超过上限应按 %d 段，实际 %d", dlSegMax, len(got))
	}
}

func TestClampThreads(t *testing.T) {
	cases := map[int]int{-5: 4, 0: 4, 1: 1, 4: 4, 7: 7, 10: 10, 11: 10, 99: 10}
	for in, want := range cases {
		if got := clampThreads(in); got != want {
			t.Fatalf("clampThreads(%d) = %d，want %d", in, got, want)
		}
	}
}

func TestContentRangeTotal(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"bytes 0-0/12345", 12345},
		{"bytes 100-199/2048", 2048},
		{"bytes 0-0/*", -1},
		{"", -1},
		{"garbage", -1},
	}
	for _, c := range cases {
		if got := contentRangeTotal(c.in); got != c.want {
			t.Fatalf("%q → %d，want %d", c.in, got, c.want)
		}
	}
}

// rangeSrv 起一个真正支持 Range 的服务器（ServeContent 负责 206 / Content-Range / If-Range），
// 顺便统计同时在跑的请求数，用来确认真的开了多条连接。
func rangeSrv(t *testing.T, payload []byte) (*httptest.Server, *int32) {
	t.Helper()
	var inflight, peak int32
	h := func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt32(&inflight, 1)
		defer atomic.AddInt32(&inflight, -1)
		for {
			old := atomic.LoadInt32(&peak)
			if cur <= old || atomic.CompareAndSwapInt32(&peak, old, cur) {
				break
			}
		}
		w.Header().Set("ETag", `"abc123"`)
		w.Header().Set("Content-Disposition", `attachment; filename="大文件.bin"`)
		http.ServeContent(w, r, "大文件.bin", time.Unix(1700000000, 0), bytes.NewReader(payload))
	}
	return httptest.NewServer(http.HandlerFunc(h)), &peak
}

func TestDownloadSegmented(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("0123456789abcdef"), (12<<20)/16) // 12 MB
	srv, peak := rangeSrv(t, payload)
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/big.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	if got.Segments != 4 {
		t.Fatalf("12MB 应该开 4 段并行，实际 %d", got.Segments)
	}
	if got.Total != int64(len(payload)) || got.Done != int64(len(payload)) {
		t.Fatalf("字节数不对: done=%d total=%d want=%d", got.Done, got.Total, len(payload))
	}
	if p := atomic.LoadInt32(peak); p < 2 {
		t.Fatalf("并发峰值只有 %d，没有真正并行", p)
	}
	saved := filepath.Join(lib, "大文件.bin")
	buf, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("文件没落地: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("分段拼出来的内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
	// 临时文件要清干净
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Fatalf("留下了临时文件 %q", e.Name())
		}
	}
	if got.FileID == 0 {
		t.Fatal("下载完成应该已经建档")
	}
}

// 用户把线程数设成 1：文件再大、服务器再支持 Range，也只能用一条连接
func TestDownloadThreadsOneUsesSingleConnection(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("single"), (12<<20)/6)
	srv, peak := rangeSrv(t, payload)
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/one.bin", 1, "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	if got.Threads != 1 || got.Segments != 1 {
		t.Fatalf("选了 1 线程就该走单连接，threads=%d segments=%d", got.Threads, got.Segments)
	}
	if p := atomic.LoadInt32(peak); p > 1 {
		t.Fatalf("单连接下载不该出现并发，峰值 %d", p)
	}
	buf, err := os.ReadFile(filepath.Join(lib, "大文件.bin"))
	if err != nil {
		t.Fatalf("文件没落地: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("单连接下下来的内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
}

// 用户把线程数拉满：10 条连接都要真的开出来，拼出来的内容还得一字不差
func TestDownloadThreadsTen(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("0123456789abcdef"), (40<<20)/16) // 40 MB，够切 10 段
	srv, peak := rangeSrv(t, payload)
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/ten.bin", 1, "", 10, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	if got.Threads != 10 || got.Segments != 10 {
		t.Fatalf("选了 10 线程应该真开 10 段，threads=%d segments=%d", got.Threads, got.Segments)
	}
	if p := atomic.LoadInt32(peak); p < 2 {
		t.Fatalf("并发峰值只有 %d，没有真正并行", p)
	}
	buf, err := os.ReadFile(filepath.Join(lib, "大文件.bin"))
	if err != nil {
		t.Fatalf("文件没落地: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("10 段拼出来的内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			t.Fatalf("留下了临时文件 %q", e.Name())
		}
	}
}

func TestDownloadSegmentedFallsBackWhenNoRange(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("x"), 12<<20)
	// 完全无视 Range 的老实服务器：HEAD 不给 Accept-Ranges，GET 永远 200 全量
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			return
		}
		w.Write(payload)
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/plain.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("应回退单连接并成功: %+v", got)
	}
	if got.Segments != 1 {
		t.Fatalf("不支持 Range 时应单连接，实际 %d", got.Segments)
	}
	if st, err := os.Stat(filepath.Join(lib, "plain.bin")); err != nil || st.Size() != int64(len(payload)) {
		t.Fatalf("文件不对: %v", err)
	}
}

func TestDownloadSegmentedRetriesOneSegment(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("retry-test-"), (12<<20)/11+1)[:12<<20]
	var failed int32
	inner, _ := rangeSrv(t, payload)
	defer inner.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 掐掉一次真正的分段请求（probe 用的 bytes=0-0 放过）
		if r.Method == http.MethodGet {
			rg := r.Header.Get("Range")
			if rg != "" && rg != "bytes=0-0" && atomic.CompareAndSwapInt32(&failed, 0, 1) {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		// 转发时把 Range 等头一并带上，否则内层只会回 200 全量
		freq, _ := http.NewRequestWithContext(r.Context(), r.Method, inner.URL+r.URL.Path, nil)
		for k, vs := range r.Header {
			for _, v := range vs {
				freq.Header.Add(k, v)
			}
		}
		resp, err := http.DefaultClient.Do(freq)
		if err != nil {
			w.WriteHeader(502)
			return
		}
		defer resp.Body.Close()
		for k, vs := range resp.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/retry.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("某一段失败过一次，应该重试后成功: %+v", got)
	}
	if atomic.LoadInt32(&failed) != 1 {
		t.Fatal("测试没真的制造失败")
	}
	buf, err := os.ReadFile(filepath.Join(lib, got.FileName))
	if err != nil {
		t.Fatalf("重试后文件没落地: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("重试后内容不一致（%d vs %d）", len(buf), len(payload))
	}
}

func TestDownloadSegmentedCancel(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("z"), 12<<20)
	// 慢速服务器：每块 64 KB、间隔 25 ms，够在下载中途取消
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			return
		}
		start, end, ok := parseTestRange(r.Header.Get("Range"), len(payload))
		if !ok {
			start, end = 0, len(payload)
		}
		if start > 0 {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end-1, len(payload)))
			w.Header().Set("Content-Length", strconv.Itoa(end-start))
			w.WriteHeader(http.StatusPartialContent)
		}
		chunk := 64 << 10
		for p := start; p < end; p += chunk {
			q := p + chunk
			if q > end {
				q = end
			}
			if _, err := w.Write(payload[p:q]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(25 * time.Millisecond)
		}
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/slow.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		list := a.ListDownloads()
		if len(list) == 1 && list[0].Done > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := a.CancelDownload(task.ID); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlCanceled {
		t.Fatalf("状态 = %q，want canceled（%s）", got.Status, got.Error)
	}
	time.Sleep(200 * time.Millisecond)
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		t.Fatalf("取消后目录里不该有残留，发现 %q", e.Name())
	}
	var n int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&n); err != nil || n != 0 {
		t.Fatalf("取消的下载不该建档，档案 %d 条 (%v)", n, err)
	}
}

func TestSpeedMeterETA(t *testing.T) {
	var m speedMeter
	task := &DownloadTask{Total: 10 << 20}
	base := time.Now()
	m.sample(task, base) // 只记基准，不出速度
	task.Done = 1 << 20  // 1 秒下了 1 MB
	m.sample(task, base.Add(time.Second))
	if task.Speed < (1<<20)-1 || task.Speed > (1<<20)+1 {
		t.Fatalf("速度算得不对: %d", task.Speed)
	}
	// 还剩 9 MB、速度 1 MB/s → 大约 9 秒
	if task.ETA < 8 || task.ETA > 10 {
		t.Fatalf("剩余时间算得不对: %d 秒", task.ETA)
	}

	// 总长未知 → 不该编一个剩余时间出来
	m2 := speedMeter{}
	unknown := &DownloadTask{Total: -1}
	m2.sample(unknown, base)
	unknown.Done = 2 << 20
	m2.sample(unknown, base.Add(time.Second))
	if unknown.ETA != -1 {
		t.Fatalf("总长未知时 ETA 应为 -1，实际 %d", unknown.ETA)
	}

	// 速度太低（< 1KB/s）也不显示，免得写出「还要 3 天」
	m3 := speedMeter{}
	slow := &DownloadTask{Total: 100 << 20}
	m3.sample(slow, base)
	slow.Done = 100
	m3.sample(slow, base.Add(time.Second))
	if slow.ETA != -1 {
		t.Fatalf("速度太慢时 ETA 应为 -1，实际 %d", slow.ETA)
	}
}

// 下载过程中要能报出「还剩多久」，下完则归零
func TestDownloadEtaDuringProgress(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "库")
	os.MkdirAll(lib, 0o755)
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("eta!"), (12<<20)/4)
	// 不支持 Range 的老实服务器 + 每 96KB 歇 25ms：整条大约 3 秒，
	// 中途剩余时间明显大于 1 秒，才能验证 ETA 真的算出来了
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		if r.Method == http.MethodHead {
			return
		}
		chunk := 96 << 10
		for p := 0; p < len(payload); p += chunk {
			q := p + chunk
			if q > len(payload) {
				q = len(payload)
			}
			if _, err := w.Write(payload[p:q]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			time.Sleep(25 * time.Millisecond)
		}
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/eta.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}

	maxEta := int64(0)
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var cur DownloadTask
		for _, d := range a.ListDownloads() {
			if d.ID == task.ID {
				cur = d
			}
		}
		if cur.Status != dlRunning {
			break
		}
		if cur.ETA > maxEta {
			maxEta = cur.ETA
		}
		time.Sleep(40 * time.Millisecond)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	if maxEta <= 0 {
		t.Fatal("下载过程中一直没算出剩余时间")
	}
	if got.ETA != 0 {
		t.Fatalf("下完后 ETA 应归零，实际 %d", got.ETA)
	}
	if got.Segments > 1 {
		t.Logf("分段并行 %d 条连接，过程中最大 ETA %d 秒", got.Segments, maxEta)
	}
}

// parseTestRange 解析 "bytes=a-b" 或 "bytes=a-"（测试里的简化版，只处理单段）。
func parseTestRange(h string, size int) (int, int, bool) {
	if !strings.HasPrefix(h, "bytes=") {
		return 0, 0, false
	}
	spec := strings.TrimPrefix(h, "bytes=")
	i := strings.Index(spec, "-")
	if i < 0 {
		return 0, 0, false
	}
	start, err1 := strconv.Atoi(spec[:i])
	if err1 != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	tail := spec[i+1:]
	end := size - 1
	if tail != "" {
		n, err2 := strconv.Atoi(tail)
		if err2 != nil || n < start {
			return 0, 0, false
		}
		end = n
	}
	if end >= size {
		end = size - 1
	}
	return start, end + 1, true
}
