package main

// 请求头伪装成浏览器 + 状态码文案 的测试
// 起因：dev.mysql.com 的 Akamai 会把 UA 写成 Chrome/120.0（缺补丁号）的请求判成机器人，直接 403。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 合法 Chrome UA：四段版本号，后面不带任何自定义后缀
var chromeUARe = regexp.MustCompile(`^Mozilla/5\.0 \(Windows NT 10\.0; Win64; x64\) AppleWebKit/537\.36 \(KHTML, like Gecko\) Chrome/\d+\.\d+\.\d+\.\d+ Safari/537\.36$`)

func TestDownloadHeadersLookLikeBrowser(t *testing.T) {
	req, _ := http.NewRequest("GET", "https://dev.mysql.com/get/Downloads/x.zip", nil)
	setDownloadHeaders(req)

	ua := req.Header.Get("User-Agent")
	if !chromeUARe.MatchString(ua) {
		t.Fatalf("UA 不是合法的 Chrome：%q", ua)
	}
	if strings.Contains(strings.ToLower(ua), "onlyfor") {
		t.Fatalf("UA 不能带自家标识：%q", ua)
	}
	if req.Header.Get("Accept-Encoding") != "identity" {
		t.Fatal("必须禁压缩，否则分段按字节算就对不上了")
	}
	for _, k := range []string{"Accept", "Accept-Language", "sec-ch-ua", "sec-ch-ua-platform", "Sec-Fetch-Mode", "Sec-Fetch-Dest"} {
		if req.Header.Get(k) == "" {
			t.Fatalf("缺了浏览器都会带的 %s", k)
		}
	}
	if got := req.Header.Get("Referer"); got != "https://dev.mysql.com/" {
		t.Fatalf("Referer 该是本站根地址，实际 %q", got)
	}

	// HEAD 探测也得同一套头，不然探测就被拦了
	head, _ := http.NewRequest("HEAD", "https://dev.mysql.com/get/Downloads/x.zip", nil)
	setDownloadHeaders(head)
	if !chromeUARe.MatchString(head.Header.Get("User-Agent")) || head.Header.Get("Referer") != "https://dev.mysql.com/" {
		t.Fatal("HEAD 请求的头跟 GET 不一致")
	}
}

// 只有带上合法 UA + 同源 Referer 才放行（模拟 Akamai 那种防护）
func TestDownloadBrowserOnlySite(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	payload := bytes.Repeat([]byte("akamai"), (2<<20)/6)
	var origin string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !chromeUARe.MatchString(r.Header.Get("User-Agent")) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<h1>Technical Difficulties</h1>"))
			return
		}
		if r.Header.Get("Referer") != origin+"/" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		start, end := 0, len(payload)
		if rh := r.Header.Get("Range"); rh != "" {
			s, e, ok := parseTestRange(rh, len(payload))
			if !ok {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			start, end = s, e
			w.Header().Set("Content-Range", "bytes "+strconv.Itoa(start)+"-"+strconv.Itoa(end-1)+"/"+strconv.Itoa(len(payload)))
			w.Header().Set("Content-Length", strconv.Itoa(end-start))
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		}
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(payload[start:end])
	}))
	origin = srv.URL
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/mysql.zip", 1, "", 4, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitStatus(t, a, task.ID, dlDone, 30*time.Second)
	if got.Done != int64(len(payload)) {
		t.Fatalf("字节数不对：%d / %d", got.Done, len(payload))
	}
	buf, err := os.ReadFile(onlyFile(t, lib))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("内容不对（%d vs %d 字节）", len(buf), len(payload))
	}
}

// 被站点拦住时，错误文案得说清楚「为什么」和「怎么办」
func TestDLStatusErrorMessages(t *testing.T) {
	cases := []struct {
		code int
		text string
		want []string
	}{
		{403, "403 Forbidden", []string{"403", "浏览器打开"}},
		{401, "401 Unauthorized", []string{"不让程序下载"}},
		{404, "404 Not Found", []string{"链接失效"}},
		{410, "410 Gone", []string{"链接失效"}},
		{429, "429 Too Many Requests", []string{"限流", "重试"}},
		{503, "503 Service Unavailable", []string{"服务器出错", "重试"}},
	}
	for _, c := range cases {
		msg := dlStatusError(c.code, c.text).Error()
		for _, w := range c.want {
			if !strings.Contains(msg, w) {
				t.Fatalf("%d 的文案里没有 %q：%s", c.code, w, msg)
			}
		}
	}
}
