package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

/* ---------------- 解析 ---------------- */

func TestParseM3U8Basic(t *testing.T) {
	body := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-TARGETDURATION:4
#EXTINF:4.0,
seg/a.m4s
#EXTINF:4.0,
seg/b.m4s?token=abc
#EXTINF:4.0,
../up/c.ts
#EXT-X-ENDLIST
`
	m := parseM3U8Text(body, "http://cdn.example.com/vod/节目1.m3u8")
	if len(m.pieces) != 3 {
		t.Fatalf("应该 3 片，实际 %d", len(m.pieces))
	}
	// 相对路径要保留层级，且带上父目录解析成绝对地址
	if m.pieces[0].rel != "seg/a.m4s" {
		t.Fatalf("相对路径被改了：%q", m.pieces[0].rel)
	}
	if m.pieces[0].url != "http://cdn.example.com/vod/seg/a.m4s" {
		t.Fatalf("分片绝对地址不对：%q", m.pieces[0].url)
	}
	// query 不该进文件名
	if m.pieces[1].rel != "seg/b.m4s" {
		t.Fatalf("query 没去掉：%q", m.pieces[1].rel)
	}
	// ../ 不能把文件带出目标目录
	if m.pieces[2].rel != "up/c.ts" {
		t.Fatalf("../ 处理不对：%q", m.pieces[2].rel)
	}
	if strings.Contains(m.pieces[2].rel, "..") {
		t.Fatalf("相对路径里还留着 ..：%q", m.pieces[2].rel)
	}
}

func TestParseM3U8Master(t *testing.T) {
	body := `#EXTM3U
#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
low/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080
high/index.m3u8
`
	m := parseM3U8Text(body, "http://cdn.example.com/show/master.m3u8")
	if len(m.variants) != 2 {
		t.Fatalf("应该识别出 2 档清晰度，实际 %d", len(m.variants))
	}
	if len(m.pieces) != 0 {
		t.Fatalf("master 里不该有分片，实际 %d", len(m.pieces))
	}
	// 挑带宽最高那档
	best := m.variants[0]
	for _, v := range m.variants {
		if v.bandwidth > best.bandwidth {
			best = v
		}
	}
	if best.url != "http://cdn.example.com/show/high/index.m3u8" {
		t.Fatalf("最高档地址不对：%q", best.url)
	}
}

func TestParseM3U8MapByteRangeAndKey(t *testing.T) {
	body := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-KEY:METHOD=AES-128,URI="../key/k1.bin",IV=0x000102030405060708090a0b0c0d0e0f
#EXT-X-MAP:URI="init/head.mp4"
#EXTINF:4.0,
#EXT-X-BYTERANGE:1000@0
all.m4s
#EXTINF:4.0,
#EXT-X-BYTERANGE:500
all.m4s
#EXT-X-ENDLIST
`
	m := parseM3U8Text(body, "http://cdn.example.com/v/1/index.m3u8")
	if !m.hasMap || m.initURL != "http://cdn.example.com/v/1/init/head.mp4" {
		t.Fatalf("EXT-X-MAP 没解析对：%q", m.initURL)
	}
	if len(m.pieces) != 2 {
		t.Fatalf("应该 2 片，实际 %d", len(m.pieces))
	}
	if m.pieces[0].size != 1000 || m.pieces[0].off != 0 {
		t.Fatalf("第一段 BYTERANGE 不对：%+v", m.pieces[0])
	}
	// 第二个只给了长度，偏移应该紧接着上一段
	if m.pieces[1].size != 500 || m.pieces[1].off != 1000 {
		t.Fatalf("续接的 BYTERANGE 不对：%+v", m.pieces[1])
	}
	if m.pieces[0].key != "http://cdn.example.com/v/key/k1.bin" {
		t.Fatalf("密钥地址不对：%q", m.pieces[0].key)
	}
	if len(m.pieces[0].iv) != 16 || m.pieces[0].iv[15] != 0x0f {
		t.Fatalf("IV 没解析对：%x", m.pieces[0].iv)
	}
}

func TestParseM3U8DefaultIV(t *testing.T) {
	body := `#EXTM3U
#EXT-X-MEDIA-SEQUENCE:7
#EXT-X-KEY:METHOD=AES-128,URI="k.bin"
#EXTINF:4.0,
s1.ts
#EXT-X-ENDLIST
`
	m := parseM3U8Text(body, "http://a/b.m3u8")
	if len(m.pieces) != 1 {
		t.Fatalf("应该 1 片，实际 %d", len(m.pieces))
	}
	iv := m.pieces[0].iv
	if len(iv) != 16 || iv[15] != 7 {
		t.Fatalf("没给 IV 时应该用分片序号（7）：%x", iv)
	}
}

func TestParseM3U8UnsupportedEncryption(t *testing.T) {
	body := `#EXTM3U
#EXT-X-KEY:METHOD=SAMPLE-AES,URI="skd://x"
#EXTINF:4.0,
s1.ts
#EXT-X-ENDLIST
`
	m := parseM3U8Text(body, "http://a/b.m3u8")
	if m.unsupported != "SAMPLE-AES" {
		t.Fatalf("应该标出不支持的加密方式，实际 %q", m.unsupported)
	}
}

func TestIsM3U8(t *testing.T) {
	yes := []string{
		"http://a/b/c.m3u8",
		"https://a/b/c.M3U8?token=1",
		"https://a/b/c.m3u",
	}
	for _, s := range yes {
		if !isM3U8URL(s) {
			t.Fatalf("%q 应该认成 m3u8", s)
		}
	}
	no := []string{"http://a/b/c.mp4", "http://a/b/c.m3u8.mp4", "http://a/b/x"}
	for _, s := range no {
		if isM3U8URL(s) {
			t.Fatalf("%q 不该认成 m3u8", s)
		}
	}
	if !isM3U8ContentType("application/vnd.apple.mpegurl") {
		t.Fatal("Content-Type 没认出来")
	}
	if isM3U8ContentType("video/mp4") {
		t.Fatal("video/mp4 不该认成 m3u8")
	}
}

/* ---------------- 解密 ---------------- */

func TestDecryptAES128(t *testing.T) {
	key := []byte("0123456789abcdef")
	iv := make([]byte, 16)
	plain := []byte("这是分片的明文内容-0123456789")
	// PKCS7 补齐
	pad := 16 - len(plain)%16
	data := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)

	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	enc := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(enc, data)

	got, err := decryptAES128(key, iv, enc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("解密结果不对：%q", got)
	}
	// 长度不对要给个明白的错误，不能默默返回半截
	if _, err := decryptAES128(key, iv, enc[:len(enc)-1]); err == nil {
		t.Fatal("长度不是 16 的倍数应该报错")
	}
}

/* ---------------- 端到端 ---------------- */

// hlsSrv 起一个 HLS 站点：playlist + init + 若干分片
func hlsSrv(t *testing.T, playlist string, files map[string][]byte) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "v/节目1.m3u8" || p == "v/master.m3u8" {
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = io.WriteString(w, playlist)
			return
		}
		if b, ok := files[p]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
}

func hlsLib(t *testing.T) (*App, string) {
	t.Helper()
	a := newTestApp(t)
	lib := filepath.Join(t.TempDir(), "库")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES(?,?,?,?,0)",
		lib, pathKey(lib), "库", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	return a, lib
}

func TestDownloadM3U8MergeFMP4(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	initSeg := bytes.Repeat([]byte("INIT"), 100)
	p1 := bytes.Repeat([]byte("A"), 3000)
	p2 := bytes.Repeat([]byte("B"), 2000)
	p3 := bytes.Repeat([]byte("C"), 1000)

	playlist := "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-MAP:URI=\"init.mp4\"\n" +
		"#EXTINF:4.0,\nseg/a.m4s\n#EXTINF:4.0,\nseg/b.m4s\n#EXTINF:4.0,\nsub/c.m4s\n#EXT-X-ENDLIST\n"
	srv := hlsSrv(t, playlist, map[string][]byte{
		"v/init.mp4":  initSeg,
		"v/seg/a.m4s": p1,
		"v/seg/b.m4s": p2,
		"v/sub/c.m4s": p3,
	})
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/节目1.m3u8", 1, "", 4, "merge")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", err)
	}
	if got.Kind != "m3u8" {
		t.Fatalf("应该标成 m3u8 任务，实际 %q", got.Kind)
	}
	if got.Pieces != 3 || got.PiecesDone != 3 {
		t.Fatalf("分片计数不对：%d/%d", got.PiecesDone, got.Pieces)
	}
	final := filepath.Join(lib, "节目1.mp4")
	buf, err := os.ReadFile(final)
	if err != nil {
		t.Fatalf("合并后的文件没落地: %v", err)
	}
	want := append(append(append(append([]byte{}, initSeg...), p1...), p2...), p3...)
	if !bytes.Equal(buf, want) {
		t.Fatalf("合并顺序/内容不对（%d vs %d 字节）", len(buf), len(want))
	}
	if got.FileID == 0 {
		t.Fatal("合并完成应该已经建档")
	}
	if !strings.Contains(got.Note, "MP4") {
		t.Fatalf("提示里该说明合并成了什么：%q", got.Note)
	}
	// 临时目录要清干净
	entries, _ := os.ReadDir(lib)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ofy-hls") {
			t.Fatalf("留下了临时目录 %q", e.Name())
		}
	}
}

func TestDownloadM3U8KeepPieces(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	initSeg := bytes.Repeat([]byte("H"), 64)
	p1 := bytes.Repeat([]byte("1"), 500)
	p2 := bytes.Repeat([]byte("2"), 400)

	playlist := "#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:4.0,\nseg/a.m4s\n#EXTINF:4.0,\nseg/b.m4s\n#EXT-X-ENDLIST\n"
	srv := hlsSrv(t, playlist, map[string][]byte{
		"v/init.mp4":  initSeg,
		"v/seg/a.m4s": p1,
		"v/seg/b.m4s": p2,
	})
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/节目1.m3u8", 1, "", 4, "keep")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	root := filepath.Join(lib, "节目1")
	// 分片必须按 m3u8 里的相对路径摆，目录层级不能塌
	for rel, want := range map[string][]byte{
		"init.mp4":  initSeg,
		"seg/a.m4s": p1,
		"seg/b.m4s": p2,
	} {
		buf, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s 没落盘: %v", rel, err)
		}
		if !bytes.Equal(buf, want) {
			t.Fatalf("%s 内容不对", rel)
		}
	}
	// playlist 本身也存一份，这个目录能直接被播放器认
	if _, err := os.Stat(filepath.Join(root, "节目1.m3u8")); err != nil {
		t.Fatalf("m3u8 没一起存下来: %v", err)
	}
	// 保留模式不该把整体视频再合并一份出来
	if _, err := os.Stat(filepath.Join(lib, "节目1.mp4")); err == nil {
		t.Fatal("保留分片模式不该再生成合并文件")
	}
	if got.FileID != 0 {
		t.Fatal("保留分片模式不该给单个文件建档")
	}
	if !strings.Contains(got.Note, "没有合并") {
		t.Fatalf("提示不对：%q", got.Note)
	}
}

func TestDownloadM3U8MergeTS(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	// 假的 TS 数据：ffmpeg 转封装必然失败，所以这里只验证「拼起来、落盘、建档」这一路，
	// 不假设机器上有没有 ffmpeg（有也转不动假数据，会退回 .ts 并说明原因）
	p1 := bytes.Repeat([]byte{0x47}, 1880)
	p2 := bytes.Repeat([]byte{0x47}, 940)
	playlist := "#EXTM3U\n#EXTINF:4.0,\ns1.ts\n#EXTINF:4.0,\ns2.ts\n#EXT-X-ENDLIST\n"
	srv := hlsSrv(t, playlist, map[string][]byte{"v/s1.ts": p1, "v/s2.ts": p2})
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/节目1.m3u8", 1, "", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	var found string
	for _, ext := range []string{".ts", ".mp4"} {
		p := filepath.Join(lib, "节目1"+ext)
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			found = p
		}
	}
	if found == "" {
		t.Fatal("既没有 .ts 也没有 .mp4，合并结果没落盘")
	}
	if !strings.Contains(got.Note, "合并") {
		t.Fatalf("提示该说明合并结果：%q", got.Note)
	}
	if got.FileID == 0 {
		t.Fatal("应该已经建档")
	}
}

func TestDownloadM3U8AES128(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	key := []byte("abcdefghijklmnop")
	iv := make([]byte, 16)
	plain1 := bytes.Repeat([]byte("P1"), 700)
	plain2 := bytes.Repeat([]byte("P2"), 900)

	encrypt := func(p []byte) []byte {
		pad := 16 - len(p)%16
		data := append(append([]byte{}, p...), bytes.Repeat([]byte{byte(pad)}, pad)...)
		block, _ := aes.NewCipher(key)
		out := make([]byte, len(data))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
		return out
	}

	playlist := "#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXT-X-KEY:METHOD=AES-128,URI=\"k.bin\",IV=0x00000000000000000000000000000000\n" +
		"#EXTINF:4.0,\na.m4s\n#EXTINF:4.0,\nb.m4s\n#EXT-X-ENDLIST\n"
	initSeg := []byte("INITSEG")
	srv := hlsSrv(t, playlist, map[string][]byte{
		"v/init.mp4": initSeg,
		"v/k.bin":    key,
		"v/a.m4s":    encrypt(plain1),
		"v/b.m4s":    encrypt(plain2),
	})
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/节目1.m3u8", 1, "", 2, "merge")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	buf, err := os.ReadFile(filepath.Join(lib, "节目1.mp4"))
	if err != nil {
		t.Fatalf("合并文件没落地: %v", err)
	}
	want := append(append(append([]byte{}, initSeg...), plain1...), plain2...)
	if !bytes.Equal(buf, want) {
		t.Fatalf("解密后拼接不对（%d vs %d 字节）", len(buf), len(want))
	}
}

func TestDownloadM3U8RejectsUnsupported(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	playlist := "#EXTM3U\n#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"skd://k\"\n#EXTINF:4.0,\na.ts\n#EXT-X-ENDLIST\n"
	srv := hlsSrv(t, playlist, map[string][]byte{})
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/节目1.m3u8", 1, "", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlFailed {
		t.Fatalf("SAMPLE-AES 应该直接判失败，实际 %q", got.Status)
	}
	if !strings.Contains(got.Error, "SAMPLE-AES") {
		t.Fatalf("错误信息该说清楚原因：%q", got.Error)
	}
	if entries, _ := os.ReadDir(lib); len(entries) != 0 {
		t.Fatalf("失败后目录里不该留东西：%v", entries)
	}
}

func TestDownloadM3U8MasterPicksBest(t *testing.T) {
	a, lib := hlsLib(t)
	defer a.db.Close()

	media := "#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXTINF:4.0,\nonly.m4s\n#EXT-X-ENDLIST\n"
	master := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100000\nlow.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=900000\nhigh.m3u8\n"
	initSeg := []byte("INIT")
	payload := bytes.Repeat([]byte("Z"), 800)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "v/master.m3u8":
			_, _ = io.WriteString(w, master)
		case "v/low.m3u8":
			_, _ = io.WriteString(w, "#EXTM3U\n#EXTINF:4.0,\nlow.m4s\n#EXT-X-ENDLIST\n")
		case "v/high.m3u8":
			_, _ = io.WriteString(w, media)
		case "v/low.m4s":
			_, _ = w.Write([]byte("LOW"))
		case "v/init.mp4":
			_, _ = w.Write(initSeg)
		case "v/only.m4s":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	task, err := a.StartDownload(srv.URL+"/v/master.m3u8", 1, "", 2, "merge")
	if err != nil {
		t.Fatal(err)
	}
	got := waitDownload(t, a, task.ID)
	if got.Status != dlDone {
		t.Fatalf("下载失败: %+v", got)
	}
	buf, err := os.ReadFile(filepath.Join(lib, "master.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf, append(append([]byte{}, initSeg...), payload...)) {
		t.Fatalf("没有挑最高清晰度那档：%q", string(buf[:20]))
	}
}
