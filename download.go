package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 下载任务的状态。
// 这几个值会原样进 JSON，前端按它决定显示「下载中 / 已完成 / 失败 / 已取消」。
const (
	dlRunning  = "running"
	dlPaused   = "paused"
	dlDone     = "done"
	dlFailed   = "failed"
	dlCanceled = "canceled"

	// 历史记录只留在内存里，最多留这么多条，免得一直下载把内存撑大
	downloadKeep = 100

	// 分段并行下载：同时开几条连接、多大以上才值得分段、每段失败重试几次。
	// 单连接容易被服务器限速，也吃 RTT/丢包；分段后多个连接叠加速度（1.62.0）。
	// 线程数交给用户选（1.64.0）：1 = 只用一条连接，默认 4，最多 10。
	dlSegDefault  = 4
	dlSegMax      = 10
	dlSegMinBytes = 8 << 20
	dlSegRetry    = 3
)

// 网络卡住多久算失败（1.66.0）：这么久一个字节都没进来，就不干等了，
// 判失败并把已经下到的部分留着，点「重试」能从断点接着下。
// 做成变量是为了测试里能调小，不用真等两分钟。
var (
	dlStallTimeout = 2 * time.Minute
	dlStallCheck   = 5 * time.Second
)

// DownloadTask 一条下载记录。整个结构是给前端的快照（JSON），
// 进度更新时也是发一份完整快照出去，前端不用自己算。
type DownloadTask struct {
	ID         int64  `json:"id"`
	URL        string `json:"url"`
	Name       string `json:"name"` // 正在下载的文件名（先按网址猜，拿到响应头后再校正）
	DirID      int64  `json:"dirId"`
	DirName    string `json:"dirName"`
	Sub        string `json:"sub"`    // 相对文件夹根目录的子路径，"" 表示根目录
	Target     string `json:"target"` // 落盘的绝对目录
	Total      int64  `json:"total"`  // -1 = 服务器没给长度（进度只能显示已下载多少）
	Done       int64  `json:"done"`
	Speed      int64  `json:"speed"`      // 字节/秒，只在下载中有效
	ETA        int64  `json:"eta"`        // 预计还要多少秒；-1 = 算不出来（总长未知或速度太低）
	Threads    int    `json:"threads"`    // 用户选的线程数（1..10）
	Segments   int    `json:"segments"`   // 实际开了几条连接（1 = 单连接，>1 = 分段并行）
	Kind       string `json:"kind"`       // "" = 普通文件，"m3u8" = HLS 分片
	Pieces     int    `json:"pieces"`     // m3u8 一共多少片
	PiecesDone int    `json:"piecesDone"` // 已经下完几片
	Status     string `json:"status"`
	Error      string `json:"error"`
	Note       string `json:"note"`     // 比如「文件夹里已有相同内容，没重复保存」
	FileName   string `json:"fileName"` // 真正落盘的名字（重名会自动加 (1)）
	FileID     int64  `json:"fileId"`
	StartAt    int64  `json:"startAt"`
	EndAt      int64  `json:"endAt"`

	mode string // m3u8 的收尾方式（merge / keep），不用给前端看

	// 断点续传用的内部状态（不进 JSON）
	temp     string     // 临时文件 / 临时目录（暂停、失败都留着，续传接着用）
	segs     [][2]int64 // 分段方案（续传时要和上次一致才能按偏移接上）
	segOff   []int64    // 分段模式下每段已经写到哪个绝对偏移
	pausing  bool       // 这次中断是「用户点了暂停」而不是「取消/出错」
	stallErr error      // 网络卡死时记下的原因，收尾时报给用户
}

// StartDownload 右键「下载…」：把网络上的文件拉进受管文件夹的某一层。
// dirID + sub 决定落盘位置，sub 可以细到子文件夹（"" 就是文件夹根目录）。
// threads 是用户选的线程数，收进 1..10，传 0 就当默认 4。
// m3u8Mode 只对 m3u8 视频有效："merge" 合并为 MP4（默认）、"keep" 分片按原路径保留。
func (a *App) StartDownload(rawURL string, dirID int64, sub string, threads int, m3u8Mode string) (*DownloadTask, error) {
	link, err := normalizeDownloadURL(rawURL)
	if err != nil {
		return nil, err
	}
	if a.db == nil {
		return nil, errors.New("数据未就绪")
	}
	if dirID <= 0 {
		return nil, errors.New("请先选一个保存位置")
	}
	var root, dirName string
	if err := a.db.QueryRow("SELECT path, name FROM managed_dirs WHERE id = ?", dirID).Scan(&root, &dirName); err != nil || root == "" {
		return nil, errors.New("保存位置不存在，可能已被移除")
	}
	rel := cleanSubPath(sub)
	abs := root
	if rel != "" {
		abs = filepath.Join(root, filepath.FromSlash(rel))
	}
	if !isInside(abs, root) {
		return nil, errors.New("目录层级不合法")
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, errors.New("目标目录建不了：" + err.Error())
	}

	ctx, cancel := context.WithCancel(context.Background())
	t := &DownloadTask{
		URL: link, Name: downloadNameFromURL(link),
		DirID: dirID, DirName: dirName, Sub: rel, Target: abs,
		Threads: clampThreads(threads),
		Total:   -1, Status: dlRunning, StartAt: time.Now().Unix(),
		mode: normalizeM3U8Mode(m3u8Mode),
	}

	a.dlMu.Lock()
	a.dlInit()
	a.dlSeq++
	t.ID = a.dlSeq
	a.downloads = append([]*DownloadTask{t}, a.downloads...)
	if len(a.downloads) > downloadKeep {
		a.downloads = a.downloads[:downloadKeep]
	}
	a.dlCancels[t.ID] = cancel
	snap := *t
	a.dlMu.Unlock()

	go a.runDownload(ctx, t)
	a.emit("download:progress", snap)
	return &snap, nil
}

// DownloadNameCheck 开始下载前的同名检查结果。
type DownloadNameCheck struct {
	Name         string `json:"name"`         // 这次打算存成什么名字
	Existing     string `json:"existing"`     // 目标文件夹里已有的同名文件（空 = 没冲突）
	DirName      string `json:"dirName"`      // 存到哪个受管文件夹
	Sub          string `json:"sub"`          // 文件夹内的子路径
	ExistingSize int64  `json:"existingSize"` // 已有那个文件多大
	SameSize     bool   `json:"sameSize"`     // 大小跟这次要下的一样（很可能就是同一个文件）
}

// dlNameProbeTimeout 只为了问个文件名，不值得等太久；超时就退回按网址猜。
const dlNameProbeTimeout = 12 * time.Second

// CheckDownloadName 在真正开始下载前，先看看目标文件夹里有没有同名文件，
// 有就带回去让界面问一句「当前文件目录中已存在同名文件，是否继续下载？」。
// 文件名优先用服务器给的（Content-Disposition 重命名过的那些网址也能认对），
// 探测失败就按网址最后一段猜。m3u8 的名字得先解析播放列表才知道，这里不拦，
// 交给合并文件名 / 分片目录那套避让逻辑（不会覆盖已有内容）。
func (a *App) CheckDownloadName(link string, dirID int64, sub string) (*DownloadNameCheck, error) {
	link, err := normalizeDownloadURL(link)
	if err != nil {
		return nil, err
	}
	if dirID <= 0 {
		return nil, errors.New("请先选一个保存位置")
	}
	var root, dirName string
	if err := a.db.QueryRow("SELECT path, name FROM managed_dirs WHERE id = ?", dirID).Scan(&root, &dirName); err != nil || root == "" {
		return nil, errors.New("保存位置不存在，可能已被移除")
	}
	rel := cleanSubPath(sub)
	out := &DownloadNameCheck{DirName: dirName, Sub: rel}
	if isM3U8URL(link) {
		return out, nil
	}

	name := downloadNameFromURL(link)
	total := int64(-1)
	ctx, cancel := context.WithTimeout(context.Background(), dlNameProbeTimeout)
	p, err := a.probeDownload(ctx, newDownloadClient(), link)
	cancel()
	if err == nil {
		if p.name != "" {
			name = p.name
		}
		total = p.total
	}
	out.Name = name
	if name == "" {
		return out, nil
	}

	abs := root
	if rel != "" {
		abs = filepath.Join(root, filepath.FromSlash(rel))
	}
	if !isInside(abs, root) {
		abs = root // 层级不合法就当在根目录，真正的下载会自己报错
	}
	if st, serr := os.Stat(filepath.Join(abs, name)); serr == nil && !st.IsDir() {
		out.Existing = name
		out.ExistingSize = st.Size()
		out.SameSize = total > 0 && st.Size() == total
	}
	return out, nil
}

// clampThreads 把界面传来的线程数收进 1..10：0 或负数当默认 4，超过 10 按 10 算。
func clampThreads(n int) int {
	if n <= 0 {
		return dlSegDefault
	}
	if n > dlSegMax {
		return dlSegMax
	}
	return n
}

// ListDownloads 历史记录（新的在前）。只读内存，重启就清空。
func (a *App) ListDownloads() []DownloadTask {
	a.dlMu.Lock()
	defer a.dlMu.Unlock()
	out := make([]DownloadTask, 0, len(a.downloads))
	for _, t := range a.downloads {
		out = append(out, *t)
	}
	return out
}

// PauseDownload 暂停：打断当前连接，但临时文件留着，点「继续」能从断点接着下。
func (a *App) PauseDownload(id int64) error {
	a.dlMu.Lock()
	var cancel context.CancelFunc
	found := false
	for _, t := range a.downloads {
		if t.ID == id {
			if t.Status != dlRunning {
				a.dlMu.Unlock()
				return errors.New("这条下载没在进行中")
			}
			t.pausing = true
			cancel = a.dlCancels[id]
			found = true
			break
		}
	}
	a.dlMu.Unlock()
	if !found || cancel == nil {
		return errors.New("这条下载没在进行中")
	}
	cancel()
	return nil
}

// ResumeDownload 继续：暂停的接着下；失败的也走这里（相当于「重试」），
// 已经下到的部分不会白下——普通文件按 Range 从断点续，m3u8 跳过已经下完的分片。
func (a *App) ResumeDownload(id int64) (*DownloadTask, error) {
	a.dlMu.Lock()
	a.dlInit()
	var t *DownloadTask
	for _, d := range a.downloads {
		if d.ID == id {
			t = d
			break
		}
	}
	if t == nil {
		a.dlMu.Unlock()
		return nil, errors.New("找不到这条下载记录")
	}
	if t.Status != dlPaused && t.Status != dlFailed {
		a.dlMu.Unlock()
		return nil, errors.New("这条下载不在暂停/失败状态，没法继续")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Status = dlRunning
	t.Error = ""
	t.Note = ""
	t.EndAt = 0
	t.Speed = 0
	t.ETA = -1
	t.pausing = false
	a.dlCancels[t.ID] = cancel
	snap := *t
	a.dlMu.Unlock()

	go a.runDownload(ctx, t)
	a.emit("download:progress", snap)
	return &snap, nil
}

// CancelDownload 彻底不要这条下载了。
// 跑着的、暂停的、失败的都能取消：临时文件一并删掉，目录里不留残片。
func (a *App) CancelDownload(id int64) error {
	a.dlMu.Lock()
	var t *DownloadTask
	for _, d := range a.downloads {
		if d.ID == id {
			t = d
			break
		}
	}
	if t == nil {
		a.dlMu.Unlock()
		return errors.New("找不到这条下载记录")
	}
	cancel := a.dlCancels[id]
	t.pausing = false
	// 暂停/失败状态下没有协程在跑，可以直接收尾
	idle := t.Status == dlPaused || t.Status == dlFailed
	temp := t.temp
	if idle {
		t.temp = ""
	}
	status := t.Status
	a.dlMu.Unlock()

	if idle {
		if temp != "" {
			_ = os.RemoveAll(temp)
		}
		a.dlSettle(t, dlCanceled, nil, nil)
		return nil
	}
	if status != dlRunning || cancel == nil {
		return errors.New("这条下载已经结束了")
	}
	cancel()
	return nil
}

// OpenDownloadLink 用系统默认浏览器打开这条下载的原始地址。
// 有些站点会拦「程序下载」（403），交给浏览器就能过，至少让用户有条路走。
func (a *App) OpenDownloadLink(id int64) error {
	a.dlMu.Lock()
	var link string
	for _, d := range a.downloads {
		if d.ID == id {
			link = d.URL
			break
		}
	}
	a.dlMu.Unlock()
	if link == "" {
		return errors.New("找不到这条下载记录")
	}
	if !shellStart(link, "") {
		return errors.New("没能唤起浏览器，可以把地址复制到浏览器里打开")
	}
	return nil
}

func (a *App) dlInit() {
	if a.dlCancels == nil {
		a.dlCancels = map[int64]context.CancelFunc{}
	}
}

func (a *App) emitTask(t *DownloadTask) {
	a.dlMu.Lock()
	snap := *t
	a.dlMu.Unlock()
	a.emit("download:progress", snap)
}

// speedMeter 算速度和预计剩余时间。
// 用指数平滑：瞬时速度每 250ms 抖得厉害，直接拿它算「还剩多久」会来回跳。
type speedMeter struct {
	lastBytes int64
	lastAt    time.Time
	ema       float64 // 平滑后的速度（字节/秒）
}

// sample 更新 task 的 Speed / ETA。调用方自己保证串行（一般都在 dlMu 里）。
func (m *speedMeter) sample(t *DownloadTask, now time.Time) {
	if m.lastAt.IsZero() {
		m.lastAt = now
		m.lastBytes = t.Done
		return
	}
	el := now.Sub(m.lastAt).Seconds()
	if el < 0.5 {
		return
	}
	inst := float64(t.Done-m.lastBytes) / el
	if inst < 0 {
		inst = 0
	}
	if m.ema == 0 {
		m.ema = inst
	} else {
		// 老值权重高一点，数字更稳；同时又跟得上带宽突然变快/变慢
		m.ema = m.ema*0.65 + inst*0.35
	}
	m.lastBytes = t.Done
	m.lastAt = now
	t.Speed = int64(m.ema)
	// 速度太低时算出来的剩余时间没意义（会显示成好几天），不如不显示
	if t.Total > 0 && m.ema > 1024 {
		remain := float64(t.Total-t.Done) / m.ema
		if remain < 0 {
			remain = 0
		}
		t.ETA = int64(remain + 0.5)
	} else {
		t.ETA = -1
	}
}

// dlResult 下载收尾的结果：落盘名字、提示、档案 id、用了几条连接
type dlResult struct {
	Name     string
	Note     string
	FileID   int64
	Segments int
}

// dlSettle 收尾：状态、结束时间、错误/结果一次写全，然后通知前端。
func (a *App) dlSettle(t *DownloadTask, status string, err error, res *dlResult) {
	a.dlMu.Lock()
	t.Status = status
	t.Speed = 0
	t.ETA = 0 // 结束了就不该再显示「剩余多久」
	t.EndAt = time.Now().Unix()
	if err != nil {
		t.Error = err.Error()
	}
	if res != nil {
		if res.Name != "" {
			t.FileName = res.Name
		}
		if res.Note != "" {
			t.Note = res.Note
		}
		t.FileID = res.FileID
		if res.Segments > 0 {
			t.Segments = res.Segments
		}
	}
	if status == dlDone && t.Total < 0 {
		t.Total = t.Done
	}
	// 临时文件只在「真的结束了」的时候清掉：
	// 暂停、失败都留着——暂停要接着下，失败点「重试」也要从断点续。
	var drop string
	if status == dlDone || status == dlCanceled {
		drop = t.temp
		t.temp = ""
	}
	t.pausing = false
	snap := *t
	a.dlMu.Unlock()
	if drop != "" {
		_ = os.RemoveAll(drop)
	}
	a.emit("download:progress", snap)
	a.emit("download:changed", nil)
}

// newDownloadClient 下载专用 HTTP 客户端：不设总超时（大文件要下很久），
// 只限制「连不上 / 握手 / 等响应头」这几种卡死。
func newDownloadClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 20 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   16,
	}}
}

// dlUA 对外的浏览器标识。必须是「格式合法」的 Chrome UA：版本号四段齐全、后面不加任何自定义后缀。
// 写成 Chrome/120.0 这种缺补丁号的，Akamai 一类防护会直接判成机器人回 403
// （dev.mysql.com 实测：Chrome/120.0 带后缀 → 403，改成 Chrome/131.0.0.0 → 200）。
const dlUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func setDownloadHeaders(req *http.Request) {
	req.Header.Set("User-Agent", dlUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	// 别让服务器压缩：分段、总长度都按原始字节算，gzip 一来就对不上了
	req.Header.Set("Accept-Encoding", "identity")
	// 这几样浏览器每次都会带，缺了容易被当成脚本
	req.Header.Set("sec-ch-ua", `"Google Chrome";v="131", "Chromium";v="131", "Not_A Brand";v="24"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"Windows"`)
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-User", "?1")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	// 防盗链的站点会看 Referer：给它本站的根地址，等于「从站内点进来的」
	if req.URL != nil && req.URL.Host != "" {
		req.Header.Set("Referer", req.URL.Scheme+"://"+req.URL.Host+"/")
	}
}

// dlStatusError 把 HTTP 状态码翻成用户看得懂、并且知道下一步该干什么的话。
func dlStatusError(code int, status string) error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotAcceptable, http.StatusUnavailableForLegalReasons:
		return fmt.Errorf("站点不让程序下载（%s）：多半开了防盗链或人机校验。可以点「浏览器打开」用浏览器自己下，下完拖回来就行", status)
	case http.StatusNotFound, http.StatusGone:
		return fmt.Errorf("链接失效了（%s）：文件可能已经被删掉或改名", status)
	case http.StatusTooManyRequests:
		return fmt.Errorf("请求太频繁被限流了（%s）：等一会儿点「重试」", status)
	}
	if code >= 500 {
		return fmt.Errorf("对方服务器出错了（%s）：过一会儿点「重试」，已下的部分不会白下", status)
	}
	return fmt.Errorf("服务器返回 %s", status)
}

// dlProbe 探测结果：能不能分段、总共多大、叫什么名字、校验用的 ETag。
type dlProbe struct {
	total       int64
	ranges      bool
	etag        string
	name        string
	contentType string
}

func (a *App) runDownload(ctx context.Context, t *DownloadTask) {
	defer func() {
		if r := recover(); r != nil {
			a.dlSettle(t, dlFailed, fmt.Errorf("下载中断：%v", r), nil)
		}
		a.dlMu.Lock()
		delete(a.dlCancels, t.ID)
		a.dlMu.Unlock()
	}()

	client := newDownloadClient()
	stopWatch := a.watchStall(ctx, t)
	defer stopWatch()

	// 网址本身是 .m3u8 → 直接按 HLS 走，不用先 HEAD 一遍
	if isM3U8URL(t.URL) {
		a.runM3U8(ctx, client, t)
		return
	}

	probe, err := a.probeDownload(ctx, client, t.URL)
	if err != nil {
		a.dlInterrupted(ctx, t, err)
		return
	}
	name := probe.name
	if name == "" {
		name = downloadNameFromURL(t.URL)
	}
	// 没后缀、但服务器说这是 mpegurl → 也是 m3u8 播放列表
	if isM3U8ContentType(probe.contentType) {
		a.runM3U8(ctx, client, t)
		return
	}
	a.dlMu.Lock()
	t.Name = name
	t.Total = probe.total
	a.dlMu.Unlock()
	a.emitTask(t)

	// 能分段、文件够大、而且用户没把线程数设成 1 → 开多条连接并行分段下
	// （服务器按连接限速时，这个才是提速的关键）
	if t.Threads > 1 && probe.ranges && probe.total >= dlSegMinBytes {
		a.downloadParallel(ctx, client, t, probe, name)
		return
	}

	a.downloadSingle(ctx, client, t, probe, name)
}

// dlInterrupted 一次中断的收场：用户点了暂停就记成「已暂停」，
// 网络卡死就是失败，被取消了就是已取消。临时文件怎么处置交给 dlSettle。
func (a *App) dlInterrupted(ctx context.Context, t *DownloadTask, cause error) {
	a.dlMu.Lock()
	paused := t.pausing
	stall := t.stallErr
	t.stallErr = nil
	a.dlMu.Unlock()
	if paused {
		a.dlSettle(t, dlPaused, nil, nil)
		return
	}
	if stall != nil {
		a.dlSettle(t, dlFailed, stall, nil)
		return
	}
	// ctx 被取消时，底层错误常常已经被翻译成人话了，这里先按 ctx 判断
	if ctx != nil && ctx.Err() != nil {
		a.dlSettle(t, dlCanceled, nil, nil)
		return
	}
	if cause == nil || errors.Is(cause, context.Canceled) {
		a.dlSettle(t, dlCanceled, nil, nil)
		return
	}
	a.dlSettle(t, dlFailed, cause, nil)
}

// watchStall 盯着「有没有新字节进来」：两分钟一个字节都没有就判失败。
// 断网、Wi-Fi 掉了、服务器不吐数据都会卡在这里——不干等，让用户能点重试。
func (a *App) watchStall(ctx context.Context, t *DownloadTask) func() {
	stop := make(chan struct{})
	go func() {
		tick := time.NewTicker(dlStallCheck)
		defer tick.Stop()
		last := int64(-1)
		var staleSince time.Time
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case now := <-tick.C:
				a.dlMu.Lock()
				cur := t.Done
				status := t.Status
				a.dlMu.Unlock()
				if status != dlRunning {
					return
				}
				if cur != last {
					last = cur
					staleSince = now
					continue
				}
				if staleSince.IsZero() {
					staleSince = now
					continue
				}
				if now.Sub(staleSince) >= dlStallTimeout {
					a.dlMu.Lock()
					if t.Status == dlRunning && !t.pausing {
						t.stallErr = errors.New("网速卡住了：已经 " + strconv.Itoa(int(dlStallTimeout/time.Minute)) + " 分钟没有新数据，先停下（点「重试」能从断点接着下）")
					}
					a.dlMu.Unlock()
					a.abortTask(t.ID)
					return
				}
			}
		}
	}()
	return func() { close(stop) }
}

// abortTask 从内部打断一个任务（网络卡死时用），不动 pausing 标记。
func (a *App) abortTask(id int64) {
	a.dlMu.Lock()
	cancel := a.dlCancels[id]
	a.dlMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// probeDownload 先搞清楚三件事：文件名、总长度、支不支持按段取。
// 先试 HEAD（最省），不行再用「只取第 1 个字节」的 GET 确认。
func (a *App) probeDownload(ctx context.Context, client *http.Client, link string) (*dlProbe, error) {
	p := &dlProbe{total: -1}

	req, err := http.NewRequestWithContext(ctx, "HEAD", link, nil)
	if err == nil {
		setDownloadHeaders(req)
		if resp, herr := client.Do(req); herr == nil {
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				p.total = resp.ContentLength
				p.name = downloadFileName(resp, link)
				p.etag = resp.Header.Get("ETag")
				p.contentType = resp.Header.Get("Content-Type")
				if strings.Contains(strings.ToLower(resp.Header.Get("Accept-Ranges")), "bytes") {
					p.ranges = true
				}
			}
		}
	}
	if p.ranges && p.total > 0 {
		return p, nil
	}

	// Range: bytes=0-0 探一下：206 = 支持分段，200 = 不支持
	req2, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return nil, errors.New("下载地址不对")
	}
	setDownloadHeaders(req2)
	req2.Header.Set("Range", "bytes=0-0")
	resp, err := client.Do(req2)
	if err != nil {
		return nil, downloadNetError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, dlStatusError(resp.StatusCode, resp.Status)
	}
	if resp.StatusCode == http.StatusPartialContent {
		p.ranges = true
		if n := contentRangeTotal(resp.Header.Get("Content-Range")); n > 0 {
			p.total = n
		}
	} else {
		p.ranges = false
		if p.total <= 0 {
			p.total = resp.ContentLength
		}
	}
	if p.name == "" {
		p.name = downloadFileName(resp, link)
	}
	if p.etag == "" {
		p.etag = resp.Header.Get("ETag")
	}
	if p.contentType == "" {
		p.contentType = resp.Header.Get("Content-Type")
	}
	return p, nil
}

// contentRangeTotal 从 "bytes 0-0/12345" 里取总长度；"bytes 0-0/*" 返回 -1。
func contentRangeTotal(cr string) int64 {
	i := strings.LastIndex(cr, "/")
	if i < 0 {
		return -1
	}
	n, err := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64)
	if err != nil || n <= 0 {
		return -1
	}
	return n
}

// splitSegments 把总长度切成 n 段（每段至少 1 MB），返回 [start, end) 列表。
// n 就是用户选的线程数；文件不够大时自动少切几段（切太碎反而更慢）。
func splitSegments(total int64, n int) [][2]int64 {
	if total <= 0 {
		return [][2]int64{{0, -1}}
	}
	if n < 1 {
		n = 1
	}
	if n > dlSegMax {
		n = dlSegMax
	}
	cnt := int64(n)
	if byMin := (total + (1 << 20) - 1) / (1 << 20); byMin < cnt {
		cnt = byMin
	}
	if cnt < 1 {
		cnt = 1
	}
	segLen := (total + cnt - 1) / cnt
	out := make([][2]int64, 0, cnt)
	for start := int64(0); start < total; start += segLen {
		end := start + segLen
		if end > total {
			end = total
		}
		out = append(out, [2]int64{start, end})
	}
	return out
}

// offsetWriter 往文件的指定位置写，同时把「这次写了多少字节」累加到一个计数器上。
type offsetWriter struct {
	f   *os.File
	off int64
	add *int64
}

func (w *offsetWriter) Write(p []byte) (int, error) {
	n, err := w.f.WriteAt(p, w.off)
	if n > 0 {
		w.off += int64(n)
		if w.add != nil {
			atomic.AddInt64(w.add, int64(n))
		}
	}
	return n, err
}

// downloadParallel 分段并行下载：按用户选的线程数开连接，各下一段，直接写进同一个临时文件的对应偏移，
// 全部写完再算 MD5、查重、改名、建档。某一段断了就从它停下的位置续（Range 续传）。
// 暂停/失败后再进来时，临时文件和各段的偏移都还在，没下完的段接着下。
func (a *App) downloadParallel(ctx context.Context, client *http.Client, t *DownloadTask, p *dlProbe, name string) {
	total := p.total
	segs := splitSegments(total, t.Threads)

	// 续传：分段方案得跟上次一模一样才能按偏移接上，对不上就老老实实重下
	resume := false
	if t.temp != "" && len(t.segs) == len(segs) && len(t.segOff) == len(segs) {
		same := true
		for i := range segs {
			if t.segs[i][0] != segs[i][0] || t.segs[i][1] != segs[i][1] {
				same = false
				break
			}
		}
		if same {
			if st, err := os.Stat(t.temp); err == nil && st.Size() > 0 && st.Size() <= total {
				resume = true
			}
		}
	}

	a.dlMu.Lock()
	t.Segments = len(segs)
	a.dlMu.Unlock()
	a.emitTask(t)

	var part string
	var f *os.File
	var err error
	if resume {
		part = t.temp
		f, err = os.OpenFile(part, os.O_RDWR, 0o644)
	} else {
		t.temp = ""
		part = filepath.Join(t.Target, ".ofy-dl-"+strconv.FormatInt(t.ID, 10)+".part")
		f, err = os.OpenFile(part, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
		if err == nil {
			t.temp = part
			t.segs = segs
			t.segOff = make([]int64, len(segs))
			for i := range segs {
				t.segOff[i] = segs[i][0]
			}
		}
	}
	if err != nil {
		a.dlSettle(t, dlFailed, errors.New("临时文件建不了："+err.Error()), nil)
		return
	}

	// 已经下到的字节数：续传时从各段偏移里算，进度条才不会从 0 跳回去
	var written int64
	for i := range segs {
		if t.segOff[i] > segs[i][0] {
			written += t.segOff[i] - segs[i][0]
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, len(segs))

	// 进度泵：250ms 报一次进度，速度/剩余时间交给 speedMeter 平滑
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
				a.dlMu.Lock()
				t.Done = cur
				meter.sample(t, now)
				a.dlMu.Unlock()
				a.emitTask(t)
			}
		}
	}()

	for i, rg := range segs {
		start, end := rg[0], rg[1]
		// 这一段已经下完的就不用再动了（续传时很常见）
		if t.segOff[i] >= end {
			continue
		}
		from := t.segOff[i]
		if from < start {
			from = start
		}
		wg.Add(1)
		go func(idx int, s, e, off int64) {
			defer wg.Done()
			w := &offsetWriter{f: f, off: off, add: &written}
			errs[idx] = a.downloadSegment(ctx, client, t.URL, w, off, e, p.etag, t, idx)
		}(i, start, end, from)
	}
	wg.Wait()
	close(pumpStop)

	// 有段没下完：暂停/取消/出错都收场，临时文件按 dlSettle 的规矩处置
	var firstErr error
	for _, e := range errs {
		if e != nil {
			firstErr = e
			break
		}
	}
	if firstErr != nil {
		_ = f.Close()
		a.dlMu.Lock()
		t.Done = atomic.LoadInt64(&written)
		a.dlMu.Unlock()
		a.dlInterrupted(ctx, t, firstErr)
		return
	}

	if err := f.Sync(); err != nil {
		_ = f.Close()
		a.dlSettle(t, dlFailed, err, nil)
		return
	}
	if err := f.Close(); err != nil {
		a.dlSettle(t, dlFailed, err, nil)
		return
	}

	st, err := os.Stat(part)
	if err != nil || st.Size() != total {
		got := int64(0)
		if st != nil {
			got = st.Size()
		}
		// 大小对不上说明这堆分片拼不成完整文件，留着也没用
		_ = os.Remove(part)
		a.dlMu.Lock()
		t.temp = ""
		a.dlMu.Unlock()
		a.dlSettle(t, dlFailed, fmt.Errorf("下完的文件大小不对（%s / %s），可能中途被服务器改过", humanBytes(got), humanBytes(total)), nil)
		return
	}

	a.dlMu.Lock()
	t.Done = total
	a.dlMu.Unlock()
	a.finishDownloadedFile(t, part, name, total, len(segs))
}

// downloadSingle 单连接下载：自己管临时文件，所以暂停/失败后能带着 Range 从断点接着下。
func (a *App) downloadSingle(ctx context.Context, client *http.Client, t *DownloadTask, p *dlProbe, name string) {
	total := p.total

	// 上次留下的临时文件还能不能用
	var have int64
	if t.temp != "" {
		if st, err := os.Stat(t.temp); err == nil && st.Size() > 0 && (total <= 0 || st.Size() < total) {
			if p.ranges {
				have = st.Size()
			} else {
				// 服务器不支持按段取，续不了，只能从头来
				_ = os.Remove(t.temp)
				t.temp = ""
			}
		} else if err == nil && total > 0 && st.Size() == total {
			// 上次其实已经下完了，就差收尾
			have = st.Size()
		} else {
			_ = os.Remove(t.temp)
			t.temp = ""
		}
	}

	var part string
	if have > 0 && t.temp != "" {
		part = t.temp
	} else {
		part = filepath.Join(t.Target, ".ofy-dl-"+strconv.FormatInt(t.ID, 10)+".part")
		_ = os.Remove(part)
		t.temp = part
	}

	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		a.dlSettle(t, dlFailed, errors.New("临时文件建不了："+err.Error()), nil)
		return
	}
	if have == 0 {
		if err := f.Truncate(0); err != nil {
			_ = f.Close()
			a.dlSettle(t, dlFailed, err, nil)
			return
		}
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		_ = f.Close()
		a.dlSettle(t, dlFailed, err, nil)
		return
	}

	a.dlMu.Lock()
	t.Segments = 1
	t.Done = have
	if total > 0 {
		t.Total = total
	}
	a.dlMu.Unlock()

	// 上次已经下完整了 → 跳过网络直接收尾
	if total > 0 && have == total {
		_ = f.Close()
		a.finishDownloadedFile(t, part, name, total, 1)
		return
	}

	req, reqErr := http.NewRequestWithContext(ctx, "GET", t.URL, nil)
	if reqErr != nil {
		_ = f.Close()
		a.dlSettle(t, dlFailed, errors.New("下载地址不对"), nil)
		return
	}
	setDownloadHeaders(req)
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		if p.etag != "" {
			req.Header.Set("If-Range", p.etag)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		_ = f.Close()
		a.dlInterrupted(ctx, t, downloadNetError(err))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && have > 0 {
		_ = f.Close()
		if total > 0 && have >= total {
			// 服务器说这个范围没意义：其实已经下全了，收尾去
			a.finishDownloadedFile(t, part, name, have, 1)
			return
		}
		// 服务器不认这个断点。绝不能把半截文件当成品，清掉让用户重试从头下。
		_ = os.Remove(part)
		a.dlMu.Lock()
		t.temp = ""
		t.Done = 0
		a.dlMu.Unlock()
		a.dlSettle(t, dlFailed, errors.New("服务器不接受从断点继续，已把下了一半的清掉（点「重试」会从头下）"), nil)
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_ = f.Close()
		a.dlSettle(t, dlFailed, dlStatusError(resp.StatusCode, resp.Status), nil)
		return
	}
	// 要了 Range 却回了 200：服务器不支持续传，只能从零重写，不能把两段拼一起
	if have > 0 && resp.StatusCode != http.StatusPartialContent {
		if err := f.Truncate(0); err != nil {
			_ = f.Close()
			a.dlSettle(t, dlFailed, err, nil)
			return
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			_ = f.Close()
			a.dlSettle(t, dlFailed, err, nil)
			return
		}
		have = 0
		a.dlMu.Lock()
		t.Done = 0
		a.dlMu.Unlock()
	}
	if resp.ContentLength > 0 {
		a.dlMu.Lock()
		t.Total = have + resp.ContentLength
		a.dlMu.Unlock()
	}

	// 进度：读多少加多少，速度/剩余时间照旧交给 speedMeter
	stopPump := make(chan struct{})
	go func() {
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		var meter speedMeter
		for {
			select {
			case <-stopPump:
				return
			case now := <-tick.C:
				a.dlMu.Lock()
				meter.sample(t, now)
				a.dlMu.Unlock()
				a.emitTask(t)
			}
		}
	}()

	buf := make([]byte, 128*1024)
	cur := have
	var copyErr error
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				copyErr = werr
				break
			}
			cur += int64(n)
			a.dlMu.Lock()
			t.Done = cur
			a.dlMu.Unlock()
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			copyErr = downloadNetError(rerr)
			break
		}
	}
	close(stopPump)
	_ = f.Close()

	if copyErr != nil {
		a.dlMu.Lock()
		t.Done = cur
		a.dlMu.Unlock()
		a.dlInterrupted(ctx, t, copyErr)
		return
	}
	if total > 0 && cur != total {
		a.dlMu.Lock()
		t.Done = cur
		a.dlMu.Unlock()
		a.dlSettle(t, dlFailed, fmt.Errorf("只下到 %s / %s，连接提前断了（点「重试」能接着下）", humanBytes(cur), humanBytes(total)), nil)
		return
	}

	a.dlMu.Lock()
	t.Done = cur
	t.Total = cur
	a.dlMu.Unlock()
	a.finishDownloadedFile(t, part, name, cur, 1)
}

// finishDownloadedFile 文件已经完整落在 part 上了：算 MD5、改名、建档、收尾。
// 下载的东西一律存下来——同名就改名（xxx (1).zip），内容跟已有的重复也照存，
// 只是给一句提示。绝不覆盖、也绝不因为「看起来是同一个文件」把用户要的东西丢掉。
func (a *App) finishDownloadedFile(t *DownloadTask, part, name string, total int64, segments int) {
	digest, err := fileMD5(part)
	if err != nil {
		a.dlSettle(t, dlFailed, err, nil)
		return
	}
	// 内容跟文件夹里已有的某个文件一模一样：照样保存，只是提醒一句（可能白下一次）
	dupID, dupName := a.findSameContent(t.DirID, digest, total)

	final := uniquePath(t.Target, name)
	if err := os.Rename(part, final); err != nil {
		a.dlSettle(t, dlFailed, err, nil)
		return
	}
	st, statErr := os.Stat(final)
	if statErr != nil {
		a.dlSettle(t, dlFailed, statErr, nil)
		return
	}
	item, err := a.registerUploadedFile(t.DirID, final, t.Sub, "download", total, st.ModTime().Unix(), digest)
	if err != nil {
		a.dlSettle(t, dlFailed, err, nil)
		return
	}
	note := ""
	if dupID > 0 && item.Name != dupName {
		note = "内容跟已有的「" + dupName + "」一样，按你的要求照样存了一份：「" + item.Name + "」"
	}
	// 文件已经改名落地，临时文件不存在了，别再让 settle 去删
	a.dlMu.Lock()
	t.temp = ""
	t.Done = total
	a.dlMu.Unlock()
	a.dlSettle(t, dlDone, nil, &dlResult{Name: item.Name, Note: note, FileID: item.ID, Segments: segments})
}

// downloadSegment 下 [start, end) 这一段。断了就带着已经写到的偏移重新发 Range，
// 所以「断点续传」是天然有的；每前进一点就记进 t.segOff[idx]，暂停/失败后再下时接着用。
func (a *App) downloadSegment(ctx context.Context, client *http.Client, link string, w *offsetWriter, start, end int64, etag string, t *DownloadTask, idx int) error {
	off := start
	w.off = off
	var lastErr error
	for attempt := 0; attempt < dlSegRetry; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if off >= end {
			return nil
		}
		req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
		if err != nil {
			return errors.New("下载地址不对")
		}
		setDownloadHeaders(req)
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, end-1))
		if etag != "" {
			// 文件在下载过程中被换掉了，服务器会改用 200 回整个文件 —— 这时候必须停，不能拼出个坏文件
			req.Header.Set("If-Range", etag)
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = downloadNetError(err)
			time.Sleep(300 * time.Millisecond)
			continue
		}
		if resp.StatusCode != http.StatusPartialContent {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return errors.New("服务器这次不肯按段返回了，可能文件被换过")
			}
			lastErr = dlStatusError(resp.StatusCode, resp.Status)
			time.Sleep(300 * time.Millisecond)
			continue
		}
		w.off = off
		_, cerr := io.Copy(w, resp.Body)
		resp.Body.Close()
		off = w.off
		if t != nil && idx >= 0 {
			a.dlMu.Lock()
			if idx < len(t.segOff) {
				t.segOff[idx] = off
			}
			a.dlMu.Unlock()
		}
		if cerr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// 网络抖了一下：off 已经前进了，下一轮从这儿接着下
			lastErr = cerr
			time.Sleep(300 * time.Millisecond)
			continue
		}
		if off >= end {
			return nil
		}
		lastErr = errors.New("连接提前断开了")
	}
	if lastErr == nil {
		lastErr = errors.New("分段下载失败")
	}
	return lastErr
}

// normalizeDownloadURL 补协议、挡非法链接。用户经常直接粘 "example.com/a.zip"。
func normalizeDownloadURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("请先粘贴下载地址")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("下载地址看不懂，检查一下有没有复制全")
	}
	switch u.Scheme {
	case "http", "https":
	default:
		return "", errors.New("只支持 http / https 链接")
	}
	if u.Host == "" {
		return "", errors.New("下载地址缺少域名")
	}
	return u.String(), nil
}

// downloadNameFromURL 没拿到响应头之前，先用网址里最后一段当文件名。
func downloadNameFromURL(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return "下载文件"
	}
	base := path.Base(u.Path)
	if base == "" || base == "/" || base == "." {
		return "下载文件"
	}
	if d, derr := url.PathUnescape(base); derr == nil {
		base = d
	}
	return sanitizeFileName(base)
}

// downloadFileName 定最终文件名：优先 Content-Disposition，其次网址最后一段。
func downloadFileName(resp *http.Response, link string) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if n := dispositionFileName(cd); n != "" {
			return sanitizeFileName(n)
		}
	}
	return downloadNameFromURL(link)
}

// dispositionFileName 从 Content-Disposition 里取文件名。
// 注意 filename*=UTF-8”%E4%B8%AD.zip 这种（RFC 5987）优先于老的 filename=。
func dispositionFileName(cd string) string {
	if _, params, err := mime.ParseMediaType(cd); err == nil {
		if v := strings.TrimSpace(params["filename"]); v != "" {
			return v
		}
	}
	// mime.ParseMediaType 认不了时才手工兜底
	lower := strings.ToLower(cd)
	for _, key := range []string{"filename*=", "filename="} {
		i := strings.Index(lower, key)
		if i < 0 {
			continue
		}
		v := strings.TrimSpace(cd[i+len(key):])
		if j := strings.IndexAny(v, ";"); j >= 0 {
			v = v[:j]
		}
		v = strings.Trim(v, `"' `)
		if key == "filename*=" {
			// UTF-8''xxx 或 gbk''xxx，只取最后一段
			if p := strings.LastIndex(v, "''"); p >= 0 {
				v = v[p+2:]
			}
			if d, err := url.PathUnescape(v); err == nil {
				v = d
			}
		}
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}

// downloadNetError 把 Go 的网络错误翻成用户看得懂的一句话。
func downloadNetError(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "no such host"):
		return errors.New("域名解析不了，检查网址有没有写错")
	case strings.Contains(msg, "connection refused"):
		return errors.New("对方服务器拒绝了连接")
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline exceeded"):
		return errors.New("连接超时，稍后再试或换个链接")
	case strings.Contains(msg, "certificate"), strings.Contains(msg, "tls"):
		return errors.New("对方站点的 HTTPS 证书有问题，下不了")
	case strings.Contains(msg, "proxyconnect"):
		return errors.New("代理服务器连不上，检查一下系统代理设置")
	}
	return errors.New("连不上对方服务器：" + msg)
}
