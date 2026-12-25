package main

// m3u8（HLS）视频下载：抓 playlist → 逐片下载 → 按用户选的方式收尾。
//
// 两种收尾（前端「下载」tab 里选的）：
//   - merge：把分片按顺序拼成一个文件。fMP4（有 EXT-X-MAP）直接拼就是合法 MP4；
//     TS 分片拼出来是 .ts，装了 ffmpeg 就无损转封装成 .mp4（-c copy，不重新编码）。
//   - keep：不动分片，按 m3u8 里写的相对路径原样保存成目录结构，m3u8 本身也存一份。
//
// 加密支持 AES-128（HLS 最常见的那种）。SAMPLE-AES / SAMPLE-AES-CTR 解不开，会直接说清楚。

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	m3u8MergeMode = "merge" // 分片合并成一个 MP4（默认）
	m3u8KeepMode  = "keep"  // 分片按相对路径原样保存

	m3u8MaxPlaylistBytes = 16 << 20 // playlist 最大的读取量，防止对方给个几百 MB 的怪文件
	m3u8MaxPieces        = 20000    // 分片数上限（一集片子一般几百片）
	m3u8PieceRetry       = 3
	m3u8TranscodeTimeout = 30 * time.Minute
)

// normalizeM3U8Mode 只认 keep，其余一律按 merge（默认值最安全）。
func normalizeM3U8Mode(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), m3u8KeepMode) {
		return m3u8KeepMode
	}
	return m3u8MergeMode
}

// isM3U8URL 看网址本身像不像 m3u8（大多数站点就是这个后缀）。
func isM3U8URL(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	p := strings.ToLower(u.Path)
	return strings.HasSuffix(p, ".m3u8") || strings.HasSuffix(p, ".m3u")
}

// isM3U8ContentType 兜底：有的站点把 m3u8 挂成 /play?id=xxx 这种没后缀的地址。
func isM3U8ContentType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "mpegurl") || strings.Contains(ct, "x-mpegurl")
}

type m3u8Piece struct {
	url  string // 绝对地址（分片、init 段都用它去取）
	rel  string // m3u8 里写的相对路径，保留分片时按它建目录
	size int64  // >0 表示只取这一段字节（EXT-X-BYTERANGE）
	off  int64
	key  string // AES-128 密钥地址，"" = 不加密
	iv   []byte
}

type m3u8Variant struct {
	url       string
	bandwidth int64
}

type m3u8Media struct {
	title       string // 用来当文件名 / 目录名
	pieces      []m3u8Piece
	initURL     string // EXT-X-MAP 的初始化段（fMP4 才有）
	initRel     string
	initKey     string
	initIV      []byte
	hasMap      bool
	variants    []m3u8Variant
	unsupported string // 不支持的加密方式，非空就直接报错
}

type m3u8KeyTag struct {
	method string
	uri    string
	iv     []byte
}

/* ---------------- playlist 读取与解析 ---------------- */

// loadM3U8 抓 playlist。遇到「多档清晰度」（master playlist）就自动挑带宽最高那档再抓一层。
// 返回 media、最后一层 playlist 的原文、最终的播放列表地址。
func (a *App) loadM3U8(ctx context.Context, client *http.Client, link string) (*m3u8Media, string, string, error) {
	cur := link
	for depth := 0; depth < 3; depth++ {
		body, finalURL, err := fetchPlaylistText(ctx, client, cur)
		if err != nil {
			return nil, "", "", err
		}
		m := parseM3U8Text(body, finalURL)
		if len(m.variants) > 0 {
			best := m.variants[0]
			for _, v := range m.variants {
				if v.bandwidth > best.bandwidth {
					best = v
				}
			}
			if best.url == "" || best.url == cur {
				return nil, "", "", errors.New("这个 m3u8 的清晰度列表指回了自己，没法继续")
			}
			cur = best.url
			continue
		}
		m.title = m3u8Title(link) // 名字按用户给的那个地址来（master 也照样用它）
		return m, body, finalURL, nil
	}
	return nil, "", "", errors.New("m3u8 的清晰度列表套得太深（超过 3 层），不往下找了")
}

func fetchPlaylistText(ctx context.Context, client *http.Client, link string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return "", link, errors.New("播放列表地址不对")
	}
	setDownloadHeaders(req)
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", link, ctx.Err()
		}
		return "", link, downloadNetError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", link, fmt.Errorf("播放列表返回 %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, m3u8MaxPlaylistBytes))
	if err != nil {
		if ctx.Err() != nil {
			return "", link, ctx.Err()
		}
		return "", link, fmt.Errorf("播放列表读不下来：%v", err)
	}
	final := link
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String() // 跟着重定向走，相对路径按真实地址算
	}
	return string(b), final, nil
}

// m3u8Attr 从标签里取一个属性值，值可能带引号。
// 属性前面可能是逗号，也可能是冒号（`#EXT-X-MAP:URI="..."` 第一个属性就是冒号后）。
func m3u8Attr(line, key string) string {
	pair := key + "="
	for i := 0; i+len(pair) <= len(line); i++ {
		if !strings.HasPrefix(line[i:], pair) {
			continue
		}
		if i > 0 {
			prev := line[i-1]
			if prev != ',' && prev != ':' {
				continue
			}
		}
		rest := line[i+len(pair):]
		if strings.HasPrefix(rest, `"`) {
			rest = rest[1:]
			if j := strings.Index(rest, `"`); j >= 0 {
				return rest[:j]
			}
			return rest
		}
		if j := strings.Index(rest, ","); j >= 0 {
			return strings.TrimSpace(rest[:j])
		}
		return strings.TrimSpace(rest)
	}
	return ""
}

func parseKeyTag(line string) *m3u8KeyTag {
	tag := &m3u8KeyTag{
		method: strings.ToUpper(strings.TrimSpace(m3u8Attr(line, "METHOD"))),
		uri:    m3u8Attr(line, "URI"),
	}
	if ivs := m3u8Attr(line, "IV"); ivs != "" {
		ivs = strings.TrimPrefix(strings.TrimPrefix(ivs, "0x"), "0X")
		if ivs != "" && len(ivs)%2 == 0 {
			if b, err := hex.DecodeString(ivs); err == nil && len(b) <= 16 {
				iv := make([]byte, 16)
				copy(iv[16-len(b):], b)
				tag.iv = iv
			}
		}
	}
	return tag
}

// ivFromSeq HLS 的默认 IV：没写 IV 时用分片序号（大端放在后 8 字节）。
func ivFromSeq(n int64) []byte {
	iv := make([]byte, 16)
	binary.BigEndian.PutUint64(iv[8:], uint64(n))
	return iv
}

// safePieceRel 把 m3u8 里写的地址变成安全的相对路径：保留目录层级，但绝不允许跳出目标目录。
func safePieceRel(raw string) string {
	p := raw
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" {
		p = u.Path
	}
	p = strings.SplitN(p, "?", 2)[0]
	p = strings.SplitN(p, "#", 2)[0]
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean("/" + p) // /a/../../b → /b，越界部分直接吃掉
	p = strings.TrimPrefix(p, "/")
	if p == "" || p == "." {
		return ""
	}
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		clean := sanitizeFileName(seg)
		if clean == "未命名文件" {
			clean = "_"
		}
		parts[i] = clean
	}
	return strings.Join(parts, "/")
}

// parseM3U8Text 解析一份 playlist（master 只填 variants）。
func parseM3U8Text(body, base string) *m3u8Media {
	m := &m3u8Media{}
	baseURL, _ := url.Parse(base)
	resolve := func(ref string) string {
		if ref == "" {
			return ""
		}
		u, err := url.Parse(ref)
		if err != nil {
			return ref
		}
		if baseURL != nil {
			return baseURL.ResolveReference(u).String()
		}
		return ref
	}

	var key *m3u8KeyTag
	var seq int64
	var pendingRange struct {
		size int64
		off  int64
		has  bool
	}
	var nextVariant bool
	var variantBW int64

	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#EXTM3U") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "#EXT-X-STREAM-INF:"):
			nextVariant = true
			variantBW, _ = strconv.ParseInt(strings.TrimSpace(m3u8Attr(line, "BANDWIDTH")), 10, 64)
			continue
		case strings.HasPrefix(line, "#EXT-X-MEDIA-SEQUENCE:"):
			seq, _ = strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-MEDIA-SEQUENCE:")), 10, 64)
			continue
		case strings.HasPrefix(line, "#EXT-X-KEY:"):
			key = parseKeyTag(line)
			continue
		case strings.HasPrefix(line, "#EXT-X-MAP:"):
			if u := m3u8Attr(line, "URI"); u != "" {
				m.initURL = resolve(u)
				m.initRel = safePieceRel(u)
				m.hasMap = true
				if key != nil && key.uri != "" {
					m.initKey = resolve(key.uri)
					m.initIV = key.iv
					if m.initIV == nil {
						m.initIV = ivFromSeq(seq)
					}
				}
			}
			continue
		case strings.HasPrefix(line, "#EXT-X-BYTERANGE:"):
			v := strings.TrimSpace(strings.TrimPrefix(line, "#EXT-X-BYTERANGE:"))
			lenPart, offPart := v, ""
			if i := strings.Index(v, "@"); i >= 0 {
				lenPart, offPart = v[:i], v[i+1:]
			}
			n, _ := strconv.ParseInt(strings.TrimSpace(lenPart), 10, 64)
			if n > 0 {
				pendingRange.size = n
				pendingRange.has = true
				if offPart != "" {
					pendingRange.off, _ = strconv.ParseInt(strings.TrimSpace(offPart), 10, 64)
				} else {
					pendingRange.off = -1 // 紧接着上一段
				}
			}
			continue
		case strings.HasPrefix(line, "#"):
			continue
		}

		if nextVariant {
			m.variants = append(m.variants, m3u8Variant{url: resolve(line), bandwidth: variantBW})
			nextVariant = false
			continue
		}

		pc := m3u8Piece{url: resolve(line), rel: safePieceRel(line)}
		if pendingRange.has {
			pc.size = pendingRange.size
			if pendingRange.off >= 0 {
				pc.off = pendingRange.off
			} else if n := len(m.pieces); n > 0 && m.pieces[n-1].url == pc.url {
				prev := m.pieces[n-1]
				pc.off = prev.off + prev.size
			}
			pendingRange.has = false
		}
		if key != nil {
			switch key.method {
			case "", "NONE":
				// 不加密
			case "AES-128":
				if key.uri != "" {
					pc.key = resolve(key.uri)
					pc.iv = key.iv
					if pc.iv == nil {
						pc.iv = ivFromSeq(seq)
					}
				}
			default:
				if m.unsupported == "" {
					m.unsupported = key.method
				}
			}
		}
		seq++
		m.pieces = append(m.pieces, pc)
	}
	return m
}

// m3u8Title 从播放列表地址里取个像样的名字。
func m3u8Title(link string) string {
	p := ""
	if u, err := url.Parse(link); err == nil {
		p = u.Path
	}
	base := path.Base(strings.TrimSuffix(p, "/"))
	base = strings.TrimSuffix(base, path.Ext(base))
	base = sanitizeFileName(base)
	if base == "" || base == "未命名文件" || base == "." {
		return "hls视频"
	}
	return base
}

/* ---------------- 下载 ---------------- */

// runM3U8 整个 HLS 下载：先抓列表，再按线程数并发抓分片，最后按模式收尾。
func (a *App) runM3U8(ctx context.Context, client *http.Client, t *DownloadTask) {
	media, playlist, _, err := a.loadM3U8(ctx, client, t.URL)
	if err != nil {
		if ctx.Err() != nil {
			a.dlSettle(t, dlCanceled, nil, nil)
			return
		}
		a.dlSettle(t, dlFailed, err, nil)
		return
	}
	if media.unsupported != "" {
		a.dlSettle(t, dlFailed, fmt.Errorf("这个 m3u8 用的是 %s 加密，暂时解不开；可以换个源再试", media.unsupported), nil)
		return
	}
	if len(media.pieces) == 0 {
		a.dlSettle(t, dlFailed, errors.New("这个 m3u8 里一个分片都没有（直播流还没生成分片时就是这样）"), nil)
		return
	}
	if len(media.pieces) > m3u8MaxPieces {
		a.dlSettle(t, dlFailed, fmt.Errorf("分片太多（%d 片），超过 %d 片就不下了", len(media.pieces), m3u8MaxPieces), nil)
		return
	}

	merge := t.mode != m3u8KeepMode
	var root, tmpDir string
	// 续传：临时目录（合并）或分片目录（保留）都留在 t.temp 里，接着用
	reuse := ""
	if t.temp != "" {
		if st, err := os.Stat(t.temp); err == nil && st.IsDir() {
			reuse = t.temp
		}
	}

	if merge {
		if reuse != "" {
			tmpDir = reuse
		} else {
			tmpDir = filepath.Join(t.Target, ".ofy-hls-"+strconv.FormatInt(t.ID, 10))
			if err := os.MkdirAll(tmpDir, 0o755); err != nil {
				a.dlSettle(t, dlFailed, errors.New("临时目录建不了："+err.Error()), nil)
				return
			}
		}
		t.temp = tmpDir // 收尾（完成/取消）时由 dlSettle 删掉
	} else {
		if reuse != "" {
			root = reuse
		} else {
			root = uniqueDir(t.Target, media.title)
			if err := os.MkdirAll(root, 0o755); err != nil {
				a.dlSettle(t, dlFailed, errors.New("目标目录建不了："+err.Error()), nil)
				return
			}
		}
		t.temp = root // 成功后置空：这目录是成果，不能被当成临时文件删掉
	}

	// 分片落地位置：合并模式全塞临时目录，保留模式按 m3u8 里的相对路径摆
	dests := make([]string, len(media.pieces))
	used := map[string]bool{}
	for i, pc := range media.pieces {
		name := pc.rel
		if name == "" {
			name = fmt.Sprintf("seg_%05d%s", i, pieceExt(pc.url))
		}
		if merge {
			dests[i] = filepath.Join(tmpDir, fmt.Sprintf("%06d.piece", i))
			continue
		}
		dst := filepath.Join(root, filepath.FromSlash(name))
		if !isInside(dst, root) || used[strings.ToLower(dst)] {
			dst = filepath.Join(root, fmt.Sprintf("seg_%05d%s", i, pieceExt(pc.url)))
		}
		used[strings.ToLower(dst)] = true
		dests[i] = dst
	}

	a.dlMu.Lock()
	t.Kind = "m3u8"
	t.Name = media.title
	if merge {
		t.Name = media.title + ".mp4"
	}
	t.Pieces = len(media.pieces)
	t.PiecesDone = 0
	t.Total = -1
	t.Segments = t.Threads
	a.dlMu.Unlock()
	a.emitTask(t)

	var written int64
	var donePieces int32

	// 续传：已经在盘上、而且不为空的分片不再重复下，直接算完成
	skip := make([]bool, len(dests))
	for i, dst := range dests {
		if st, err := os.Stat(dst); err == nil && !st.IsDir() && st.Size() > 0 {
			skip[i] = true
			atomic.AddInt32(&donePieces, 1)
			atomic.AddInt64(&written, st.Size())
		}
	}
	if pd := int(atomic.LoadInt32(&donePieces)); pd > 0 {
		a.dlMu.Lock()
		t.PiecesDone = pd
		t.Done = atomic.LoadInt64(&written)
		a.dlMu.Unlock()
	}

	// 进度泵：250ms 一次；总量按「已下片数 × 平均片大小」估，够进度条和剩余时间用
	pumpStop := make(chan struct{})
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		var meter speedMeter
		for {
			select {
			case <-pumpStop:
				return
			case now := <-tick.C:
				cur := atomic.LoadInt64(&written)
				pd := int(atomic.LoadInt32(&donePieces))
				a.dlMu.Lock()
				t.Done = cur
				t.PiecesDone = pd
				if pd > 0 && pd < len(media.pieces) {
					est := int64(float64(cur) / float64(pd) * float64(len(media.pieces)))
					if est > cur {
						t.Total = est
					}
				}
				meter.sample(t, now)
				a.dlMu.Unlock()
				a.emitTask(t)
			}
		}
	}()

	kc := &m3u8KeyCache{}

	// init 段（fMP4 的解码信息全在里面）先下，合并时要摆在最前面
	initPath := ""
	if media.initURL != "" {
		ipc := m3u8Piece{url: media.initURL, rel: media.initRel, key: media.initKey, iv: media.initIV}
		if merge {
			initPath = filepath.Join(tmpDir, "000000.init")
		} else {
			name := media.initRel
			if name == "" {
				name = "init" + pieceExt(media.initURL)
			}
			initPath = filepath.Join(root, filepath.FromSlash(name))
			if !isInside(initPath, root) {
				initPath = filepath.Join(root, "init"+pieceExt(media.initURL))
			}
		}
		var zero int32
		already := false
		if st, err := os.Stat(initPath); err == nil && st.Size() > 0 {
			already = true
			atomic.AddInt64(&written, st.Size())
		}
		if !already {
			if err := a.downloadPiece(ctx, client, ipc, initPath, kc, &written, &zero); err != nil {
				close(pumpStop)
				a.dlInterrupted(ctx, t, err)
				return
			}
		}
	}

	workers := t.Threads
	if workers < 1 {
		workers = 1
	}
	if workers > len(media.pieces) {
		workers = len(media.pieces)
	}
	errs := make([]error, len(media.pieces))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				errs[i] = a.downloadPiece(ctx, client, media.pieces[i], dests[i], kc, &written, &donePieces)
			}
		}()
	}
	go func() {
		defer close(jobs)
		for i := range media.pieces {
			if skip[i] {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case jobs <- i:
			}
		}
	}()
	wg.Wait()
	close(pumpStop)

	var firstErr error
	for _, e := range errs {
		if e != nil {
			firstErr = e
			break
		}
	}
	if firstErr != nil {
		a.dlMu.Lock()
		t.Done = atomic.LoadInt64(&written)
		t.PiecesDone = int(atomic.LoadInt32(&donePieces))
		a.dlMu.Unlock()
		a.dlInterrupted(ctx, t, firstErr)
		return
	}

	total := atomic.LoadInt64(&written)
	a.dlMu.Lock()
	t.Done = total
	t.Total = total
	t.PiecesDone = len(media.pieces)
	a.dlMu.Unlock()

	if !merge {
		// 保留分片：m3u8 本身也存一份，分片和它放在一起，播放器/工具能直接认这个目录
		if playlist != "" {
			_ = os.WriteFile(filepath.Join(root, media.title+".m3u8"), []byte(playlist), 0o644)
		}
		a.dlMu.Lock()
		t.temp = "" // 这个目录是成果，别让收尾把它当临时文件删了
		a.dlMu.Unlock()
		a.emit("files:changed", nil)
		where := t.DirName
		if t.Sub != "" {
			where += " / " + strings.ReplaceAll(t.Sub, "/", " / ")
		}
		a.dlSettle(t, dlDone, nil, &dlResult{
			Name: filepath.Base(root) + "/",
			Note: fmt.Sprintf("按 m3u8 里的相对路径存了 %d 个分片，没有合并；是目录不是单个文件，在电脑上打开「%s / %s」就能看到",
				len(media.pieces), where, filepath.Base(root)),
		})
		return
	}

	res, err := a.assembleHLS(ctx, t, media, tmpDir, initPath, dests)
	if err != nil {
		a.dlInterrupted(ctx, t, err)
		return
	}
	a.dlSettle(t, dlDone, nil, res)
}

// assembleHLS 把临时目录里的分片按顺序拼成一个文件，必要时（TS 分片）让 ffmpeg 无损转成 MP4。
func (a *App) assembleHLS(ctx context.Context, t *DownloadTask, m *m3u8Media, tmpDir, initPath string, pieces []string) (*dlResult, error) {
	part := filepath.Join(tmpDir, "joined.bin")
	out, err := os.Create(part)
	if err != nil {
		return nil, errors.New("合并文件建不了：" + err.Error())
	}
	appendFile := func(p string) error {
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(out, f)
		return err
	}
	if initPath != "" {
		if err := appendFile(initPath); err != nil {
			out.Close()
			return nil, fmt.Errorf("拼接初始化段失败：%v", err)
		}
	}
	for i, p := range pieces {
		if err := ctx.Err(); err != nil {
			out.Close()
			return nil, err
		}
		if err := appendFile(p); err != nil {
			out.Close()
			return nil, fmt.Errorf("拼接第 %d 片失败：%v", i+1, err)
		}
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return nil, err
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	st, err := os.Stat(part)
	if err != nil || st.Size() == 0 {
		return nil, errors.New("合并出来的文件是空的，分片可能都是坏响应")
	}

	ext := ".mp4"
	note := ""
	// fMP4（有 EXT-X-MAP）：init + 分片直接拼起来就是合法 MP4，不用转码
	if !m.hasMap {
		// TS 分片：拼出来是 .ts。装了 ffmpeg 就 -c copy 无损转封装成 MP4
		ext = ".ts"
		if ff := a.resolveTool(pluginFFmpeg); ff != "" {
			dst := filepath.Join(tmpDir, "joined.mp4")
			if terr := hlsTranscodeToMP4(ctx, ff, part, dst); terr == nil {
				part = dst
				ext = ".mp4"
				note = "已合并为 MP4（无损转封装，没有重新编码）"
			} else if ctx.Err() != nil {
				return nil, ctx.Err()
			} else {
				note = "已合并为 .ts（ffmpeg 转 MP4 没成功：" + terr.Error() + "）"
			}
		} else {
			note = "已合并为 .ts（没装 ffmpeg，转不成 MP4；播放器都能直接放这个 .ts）"
		}
	} else {
		note = "已合并为 MP4（fMP4 分片直接拼接，无损）"
	}

	digest, err := fileMD5(part)
	if err != nil {
		return nil, err
	}
	size := st.Size()
	if part != filepath.Join(tmpDir, "joined.bin") {
		if st2, err2 := os.Stat(part); err2 == nil {
			size = st2.Size()
		}
	}
	// 内容跟已有的重复也照样存（另起名字），只提醒一句
	dupID, dupName := a.findSameContent(t.DirID, digest, size)

	final := uniquePath(t.Target, m.title+ext)
	if err := os.Rename(part, final); err != nil {
		// 临时目录和落盘目录可能不在一个盘：退一步先复制再删
		if cerr := copyFileTo(part, final); cerr != nil {
			return nil, fmt.Errorf("合并后的文件存不下来：%v", err)
		}
		_ = os.Remove(part)
	}
	st2, err := os.Stat(final)
	if err != nil {
		return nil, err
	}
	item, err := a.registerUploadedFile(t.DirID, final, t.Sub, "download", st2.Size(), st2.ModTime().Unix(), digest)
	if err != nil {
		return nil, err
	}
	a.dlMu.Lock()
	t.Done = st2.Size()
	t.Total = st2.Size()
	a.dlMu.Unlock()
	n := len(m.pieces)
	if n > 0 {
		note = note + fmt.Sprintf("；%d 个分片", n)
	}
	if dupID > 0 && item.Name != dupName {
		note = note + "；内容跟已有的「" + dupName + "」一样，照样存了一份在「" + item.Name + "」"
	}
	return &dlResult{Name: item.Name, Note: note, FileID: item.ID, Segments: t.Threads}, nil
}

// hlsTranscodeToMP4 TS → MP4 的无损转封装（-c copy，不重新编码，速度是磁盘级）
func hlsTranscodeToMP4(ctx context.Context, ffmpeg, src, dst string) error {
	run := func(args []string) error {
		c, cancel := context.WithTimeout(ctx, m3u8TranscodeTimeout)
		defer cancel()
		cmd := exec.CommandContext(c, ffmpeg, args...)
		hideWindow(cmd)
		if b, err := cmd.CombinedOutput(); err != nil {
			msg := strings.TrimSpace(string(b))
			if len(msg) > 300 {
				msg = msg[:300]
			}
			if msg != "" {
				return fmt.Errorf("%v：%s", err, msg)
			}
			return err
		}
		_ = os.Remove(dst)
		return nil
	}
	base := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", src, "-c", "copy", "-movflags", "+faststart"}
	// 先带上 aac_adtstoasc（TS 里的 AAC 要它才能变 MP4 能用的 ADTS→ASC）
	if err := run(append(append([]string{}, base...), "-bsf:a", "aac_adtstoasc", dst)); err == nil {
		if st, serr := os.Stat(dst); serr == nil && st.Size() > 0 {
			return nil
		}
	}
	_ = os.Remove(dst)
	if err := run(append(append([]string{}, base...), dst)); err == nil {
		if st, serr := os.Stat(dst); serr == nil && st.Size() > 0 {
			return nil
		}
		_ = os.Remove(dst)
		return errors.New("ffmpeg 说成功了，但没生成文件")
	}
	return errors.New("ffmpeg 转封装失败")
}

/* ---------------- 单片下载 ---------------- */

type m3u8KeyCache struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (k *m3u8KeyCache) get(ctx context.Context, client *http.Client, link string) ([]byte, error) {
	k.mu.Lock()
	if k.m != nil {
		if b, ok := k.m[link]; ok {
			k.mu.Unlock()
			return b, nil
		}
	}
	k.mu.Unlock()

	b, err := fetchKeyBytes(ctx, client, link)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	if k.m == nil {
		k.m = map[string][]byte{}
	}
	k.m[link] = b
	k.mu.Unlock()
	return b, nil
}

func fetchKeyBytes(ctx context.Context, client *http.Client, link string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < m3u8PieceRetry; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
		if err != nil {
			return nil, errors.New("密钥地址不对")
		}
		setDownloadHeaders(req)
		resp, err := client.Do(req)
		if err != nil {
			lastErr = downloadNetError(err)
		} else {
			body, rerr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode > 299 {
				lastErr = fmt.Errorf("取密钥返回 %s", resp.Status)
			} else if rerr != nil {
				lastErr = fmt.Errorf("取密钥失败：%v", rerr)
			} else if len(body) != 16 {
				lastErr = fmt.Errorf("密钥长度不对（%d 字节，AES-128 应该是 16）", len(body))
			} else {
				return body, nil
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		time.Sleep(time.Duration(200*(attempt+1)) * time.Millisecond)
	}
	return nil, lastErr
}

// downloadPiece 下一片（加密的就地解密），断了重试 3 次。
func (a *App) downloadPiece(ctx context.Context, client *http.Client, pc m3u8Piece, dst string, kc *m3u8KeyCache, written *int64, done *int32) error {
	var lastErr error
	for attempt := 0; attempt < m3u8PieceRetry; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		lastErr = a.fetchPieceOnce(ctx, client, pc, dst, kc, written)
		if lastErr == nil {
			if done != nil {
				atomic.AddInt32(done, 1)
			}
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		time.Sleep(time.Duration(150*(attempt+1)) * time.Millisecond)
	}
	return lastErr
}

func (a *App) fetchPieceOnce(ctx context.Context, client *http.Client, pc m3u8Piece, dst string, kc *m3u8KeyCache, written *int64) error {
	req, err := http.NewRequestWithContext(ctx, "GET", pc.url, nil)
	if err != nil {
		return errors.New("分片地址不对")
	}
	setDownloadHeaders(req)
	if pc.size > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", pc.off, pc.off+pc.size-1))
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return downloadNetError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("分片返回 %s", resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	// 加密分片得整片读进来才能解密（AES-128 是 CBC，不能边读边解）
	if pc.key != "" {
		key, kerr := kc.get(ctx, client, pc.key)
		if kerr != nil {
			return kerr
		}
		buf, rerr := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
		if rerr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return downloadNetError(rerr)
		}
		plain, derr := decryptAES128(key, pc.iv, buf)
		if derr != nil {
			return derr
		}
		if err := os.WriteFile(dst, plain, 0o644); err != nil {
			return err
		}
		atomic.AddInt64(written, int64(len(plain)))
		return nil
	}

	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	n, cerr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if n > 0 {
		atomic.AddInt64(written, n)
	}
	if cerr != nil {
		_ = os.Remove(dst)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return downloadNetError(cerr)
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	if pc.size > 0 && n != pc.size {
		_ = os.Remove(dst)
		return fmt.Errorf("分片大小对不上（下到 %d，应该 %d）", n, pc.size)
	}
	if n == 0 {
		_ = os.Remove(dst)
		return errors.New("这一片是空的（服务器给了 0 字节）")
	}
	return nil
}

// decryptAES128 HLS 的 AES-128-CBC：解完顺手去掉 PKCS7 的填充。
func decryptAES128(key, iv, data []byte) ([]byte, error) {
	if len(key) != 16 {
		return nil, fmt.Errorf("密钥长度不对（%d 字节）", len(key))
	}
	if len(data) == 0 || len(data)%16 != 0 {
		return nil, errors.New("加密分片长度不是 16 的倍数，可能不是 AES-128 加密的")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(iv) != 16 {
		iv = make([]byte, 16)
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	// 有的打包器不补 padding，所以只有末字节是合法填充值、且整段都对得上时才去掉
	if n := len(out); n > 0 {
		pad := int(out[n-1])
		if pad > 0 && pad <= 16 && pad <= n {
			ok := true
			for i := n - pad; i < n; i++ {
				if out[i] != byte(pad) {
					ok = false
					break
				}
			}
			if ok {
				out = out[:n-pad]
			}
		}
	}
	return out, nil
}

// pieceExt 从分片地址猜扩展名，只用白名单，猜不到按 .ts 算。
func pieceExt(link string) string {
	p := ""
	if u, err := url.Parse(link); err == nil {
		p = u.Path
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".ts":
		return ".ts"
	case ".m4s", ".m4v", ".mp4":
		return strings.ToLower(path.Ext(p))
	case ".m4a", ".aac":
		return strings.ToLower(path.Ext(p))
	case ".key":
		return ".key"
	}
	return ".ts"
}

// uniqueDir 建个不冲突的目录名（重名加 (1)(2)…），保留分片模式用。
func uniqueDir(parent, name string) string {
	if name == "" {
		name = "hls视频"
	}
	base := filepath.Join(parent, name)
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return base
	}
	for i := 1; i < 10000; i++ {
		c := filepath.Join(parent, fmt.Sprintf("%s (%d)", name, i))
		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
	return filepath.Join(parent, fmt.Sprintf("%s_%d", name, time.Now().UnixNano()))
}
