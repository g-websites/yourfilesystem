package main

// 暂停 / 继续 / 失败重试 / 卡死超时 的测试

import (
	"bytes"
	"fmt"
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

// slowSrv 支持 Range 的慢速服务器：每 chunk 字节歇一会，方便在下载中途按暂停。
// resumed 统计「带 Range 且起点 > 0」的请求数，用来证明续传真的从断点接着下。
type slowSrv struct {
	srv      *httptest.Server
	resumed  int32
	abortMid int32 // 1 = 正式下载时只吐一半就掐断（模拟断网）
}

func newSlowSrv(t *testing.T, payload []byte, chunk int, sleep time.Duration) *slowSrv {
	t.Helper()
	s := &slowSrv{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"v1"`)

		start, end := 0, len(payload)
		partial := false
		rh := r.Header.Get("Range")
		if rh != "" {
			if ifr := r.Header.Get("If-Range"); ifr != "" && ifr != `"v1"` {
				// 文件被换过：老老实实回整个文件
				rh = ""
			}
		}
		if rh != "" {
			got, e, ok := parseTestRange(rh, len(payload))
			if !ok {
				http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
				return
			}
			start, end, partial = got, e, true
			if start > 0 {
				atomic.AddInt32(&s.resumed, 1)
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(end-start))
		if partial {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end-1, len(payload)))
			w.WriteHeader(http.StatusPartialContent)
		}
		if r.Method == http.MethodHead {
			return
		}

		limit := end
		abort := atomic.LoadInt32(&s.abortMid) == 1 && end-start > 1
		if abort {
			limit = start + (end-start)/2
		}
		for p := start; p < limit; p += chunk {
			q := p + chunk
			if q > limit {
				q = limit
			}
			if _, err := w.Write(payload[p:q]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			if sleep > 0 {
				time.Sleep(sleep)
			}
		}
		if abort {
			// 半路掐连接：客户端应该判失败，而不是当成下完了
			panic(http.ErrAbortHandler)
		}
	}))
	return s
}

func (s *slowSrv) close() { s.srv.Close() }

func waitStatus(t *testing.T, a *App, id int64, want string, limit time.Duration) DownloadTask {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		got := waitDownloadStatus(a, id)
		if got.Status == want {
			return got
		}
		time.Sleep(20 * time.Millisecond)
	}
	cur := waitDownloadStatus(a, id)
	t.Fatalf("等不到状态 %q，当前是 %q（%s）", want, cur.Status, cur.Error)
	return cur
}

// waitProgress 等到已下字节数 > 0，才好在中途暂停
func waitProgress(t *testing.T, a *App, id int64, limit time.Duration) DownloadTask {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		got := waitDownloadStatus(a, id)
		if got.Done > 0 {
			return got
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等了 %v 一个字节都没下来", limit)
	return DownloadTask{}
}

// waitDownloadStatus 拿一条任务当前快照（不等待结束）
func waitDownloadStatus(a *App, id int64) DownloadTask {
	for _, d := range a.ListDownloads() {
		if d.ID == id {
			return d
		}
	}
	return DownloadTask{}
}

// onlyFile 目录里唯一的那个成品文件（临时文件除外）
func onlyFile(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".part") {
			continue
		}
		found = append(found, filepath.Join(dir, e.Name()))
	}
	if len(found) != 1 {
		t.Fatalf("目录里应该有 1 个成品文件，实际 %d 个：%v", len(found), found)
	}
	return found[0]
}

func countParts(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			n++
		}
	}
	return n
}

// 分段并行下载：中途暂停 → 继续 → 内容完整，而且是从断点接着下的
func TestPauseResumeSegmented(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("0123456789abcdef"), (9<<20)/16)
	s := newSlowSrv(t, payload, 128<<10, 40*time.Millisecond)
	defer s.close()

	task, err := a.StartDownload(s.srv.URL+"/big.bin", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	waitProgress(t, a, task.ID, 8*time.Second)
	if err := a.PauseDownload(task.ID); err != nil {
		t.Fatalf("暂停失败: %v", err)
	}
	paused := waitStatus(t, a, task.ID, dlPaused, 5*time.Second)
	if paused.Done <= 0 {
		t.Fatalf("暂停时应该已经下了一点，实际 %d", paused.Done)
	}
	// 暂停不该删临时文件，也不该留下成品
	if countParts(t, lib) == 0 {
		t.Fatal("暂停后临时文件不该被删掉")
	}
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		if !e.IsDir() && !strings.HasSuffix(e.Name(), ".part") {
			t.Fatalf("还没下完就出现了成品文件 %q", e.Name())
		}
	}

	before := atomic.LoadInt32(&s.resumed)
	if _, err := a.ResumeDownload(task.ID); err != nil {
		t.Fatalf("继续失败: %v", err)
	}
	got := waitStatus(t, a, task.ID, dlDone, 30*time.Second)
	if got.Done != int64(len(payload)) {
		t.Fatalf("下完的字节数不对：%d / %d", got.Done, len(payload))
	}
	buf, err := os.ReadFile(onlyFile(t, lib))
	if err != nil {
		t.Fatalf("成品没落地: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("续传拼出来的内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
	if atomic.LoadInt32(&s.resumed) <= before {
		t.Fatal("继续时没有从断点发 Range 请求，等于是从头重下了")
	}
	if n := countParts(t, lib); n != 0 {
		t.Fatalf("下完还留着 %d 个临时文件", n)
	}
}

// 单连接（线程数 1）下载也能暂停/继续
func TestPauseResumeSingleConnection(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("single"), (3<<20)/6)
	s := newSlowSrv(t, payload, 64<<10, 30*time.Millisecond)
	defer s.close()

	task, err := a.StartDownload(s.srv.URL+"/one.bin", 1, "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	waitProgress(t, a, task.ID, 8*time.Second)
	if err := a.PauseDownload(task.ID); err != nil {
		t.Fatalf("暂停失败: %v", err)
	}
	if paused := waitStatus(t, a, task.ID, dlPaused, 5*time.Second); paused.Done <= 0 {
		t.Fatal("暂停时应该已经下了点东西")
	}

	before := atomic.LoadInt32(&s.resumed)
	if _, err := a.ResumeDownload(task.ID); err != nil {
		t.Fatalf("继续失败: %v", err)
	}
	got := waitStatus(t, a, task.ID, dlDone, 30*time.Second)
	if got.Done != int64(len(payload)) {
		t.Fatalf("下完的字节数不对：%d / %d", got.Done, len(payload))
	}
	buf, err := os.ReadFile(onlyFile(t, lib))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("续传内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
	if atomic.LoadInt32(&s.resumed) <= before {
		t.Fatal("单连接续传也应该带 Range 从断点接着下")
	}
}

// 下载中断（失败）：已下的部分留着，点「重试」从断点续上
func TestRetryAfterFailure(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("retry"), (4<<20)/5)
	s := newSlowSrv(t, payload, 64<<10, 0)
	atomic.StoreInt32(&s.abortMid, 1)
	defer s.close()

	task, err := a.StartDownload(s.srv.URL+"/r.bin", 1, "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	failed := waitStatus(t, a, task.ID, dlFailed, 20*time.Second)
	if failed.Done <= 0 {
		t.Fatalf("失败前应该已经下了一半，实际 %d", failed.Done)
	}
	if failed.Error == "" {
		t.Fatal("失败要给出原因")
	}
	if countParts(t, lib) == 0 {
		t.Fatal("失败后已下的部分要留着，否则重试就没法续传")
	}

	atomic.StoreInt32(&s.abortMid, 0)
	before := atomic.LoadInt32(&s.resumed)
	if _, err := a.ResumeDownload(task.ID); err != nil {
		t.Fatalf("重试失败: %v", err)
	}
	final := waitStatus(t, a, task.ID, dlDone, 20*time.Second)
	if final.Done != int64(len(payload)) {
		t.Fatalf("重试后字节数不对：%d / %d", final.Done, len(payload))
	}
	buf, err := os.ReadFile(onlyFile(t, lib))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("重试后内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
	if atomic.LoadInt32(&s.resumed) <= before {
		t.Fatal("重试应该从断点接着下，而不是从头来")
	}
}

// 网络彻底卡住：短时间内没字节就判失败，并提示能重试（把两个时间调小来测）
func TestStallTimeoutFails(t *testing.T) {
	oldTimeout, oldCheck := dlStallTimeout, dlStallCheck
	dlStallTimeout, dlStallCheck = 300*time.Millisecond, 40*time.Millisecond
	defer func() { dlStallTimeout, dlStallCheck = oldTimeout, oldCheck }()

	a, _ := hlsLib(t)
	defer a.db.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", "1048576")
		if r.Method == http.MethodHead {
			return
		}
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		// 之后一个字节都不发，也不主动断
		<-r.Context().Done()
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/dead.bin", 1, "", 1, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitStatus(t, a, task.ID, dlFailed, 10*time.Second)
	if !strings.Contains(got.Error, "卡住") {
		t.Fatalf("错误信息该说清楚是卡住了：%q", got.Error)
	}
	if !strings.Contains(got.Error, "重试") {
		t.Fatalf("错误信息该告诉用户能重试：%q", got.Error)
	}
}

// m3u8：暂停后继续，已经下完的分片不再重复请求
func TestPauseResumeM3U8(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	initSeg := []byte("INIT")
	pieces := make([][]byte, 8)
	files := map[string][]byte{"v/init.mp4": initSeg}
	var playlist strings.Builder
	playlist.WriteString("#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n")
	for i := range pieces {
		pieces[i] = bytes.Repeat([]byte{byte('a' + i)}, 200*1024)
		name := "p" + strconv.Itoa(i) + ".m4s"
		files["v/"+name] = pieces[i]
		playlist.WriteString("#EXTINF:4.0,\n" + name + "\n")
	}
	playlist.WriteString("#EXT-X-ENDLIST\n")

	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "v/节目1.m3u8" {
			_, _ = w.Write([]byte(playlist.String()))
			return
		}
		if b, ok := files[p]; ok {
			atomic.AddInt32(&hits, 1)
			time.Sleep(60 * time.Millisecond) // 慢一点，好在中途暂停
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/节目1.m3u8", 1, "", 1, "merge")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if waitDownloadStatus(a, task.ID).PiecesDone >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := a.PauseDownload(task.ID); err != nil {
		t.Fatalf("暂停失败: %v", err)
	}
	paused := waitStatus(t, a, task.ID, dlPaused, 5*time.Second)
	if paused.PiecesDone < 2 {
		t.Fatalf("暂停时应该已下了几片，实际 %d", paused.PiecesDone)
	}
	// 临时目录要留着，续传靠它
	hlsDir := filepath.Join(lib, ".ofy-hls-"+strconv.FormatInt(task.ID, 10))
	if _, err := os.Stat(hlsDir); err != nil {
		t.Fatalf("暂停后分片目录不该被删: %v", err)
	}

	beforeHits := atomic.LoadInt32(&hits)
	doneBefore := paused.PiecesDone
	if _, err := a.ResumeDownload(task.ID); err != nil {
		t.Fatalf("继续失败: %v", err)
	}
	final := waitStatus(t, a, task.ID, dlDone, 30*time.Second)
	if final.PiecesDone != len(pieces) {
		t.Fatalf("继续后应该下完 %d 片，实际 %d", len(pieces), final.PiecesDone)
	}
	// 继续时只该补剩下的片，不能把下过的重下一遍
	extra := atomic.LoadInt32(&hits) - beforeHits
	if int(extra) > len(pieces)-int(doneBefore)+1 {
		t.Fatalf("继续时重复下了：多请求 %d 次，应该只补 %d 片", extra, len(pieces)-int(doneBefore))
	}
	buf, err := os.ReadFile(onlyFile(t, lib))
	if err != nil {
		t.Fatalf("合并结果没落地: %v", err)
	}
	var want []byte
	want = append(want, initSeg...)
	for _, p := range pieces {
		want = append(want, p...)
	}
	if !bytes.Equal(buf, want) {
		t.Fatalf("暂停续传后合并的内容不对（%d vs %d 字节）", len(buf), len(want))
	}
}

// 暂停的任务再取消：临时文件也要清干净
func TestCancelPausedLeavesNothing(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("x"), 6<<20)
	s := newSlowSrv(t, payload, 64<<10, 30*time.Millisecond)
	defer s.close()

	task, err := a.StartDownload(s.srv.URL+"/c.bin", 1, "", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	waitProgress(t, a, task.ID, 8*time.Second)
	if err := a.PauseDownload(task.ID); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, a, task.ID, dlPaused, 5*time.Second)
	if err := a.CancelDownload(task.ID); err != nil {
		t.Fatalf("取消暂停中的任务失败: %v", err)
	}
	waitStatus(t, a, task.ID, dlCanceled, 5*time.Second)
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") || strings.Contains(e.Name(), "c.bin") {
			t.Fatalf("取消后目录里还留着 %q", e.Name())
		}
	}
}
