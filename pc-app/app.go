package main

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// 版本号以仓库根目录的 VERSION 文件为准，构建脚本会通过 -ldflags -X 注入；
// 这里的默认值仅用于 `go run` / `wails dev` 这类不走脚本的场景。
var appVersion = "1.9.1"

// 打包时间同样由 build.ps1 通过 -ldflags -X main.buildTime 注入。
var buildTime = "开发版（未走构建脚本）"

// 作者
const appAuthor = "小小软件藏宝阁"

// GetAbout 「关于」面板的数据：软件名称、版本、打包时间、作者、公众号图。
func (a *App) GetAbout() AboutInfo {
	return AboutInfo{
		Name:      "只为你管理",
		Version:   appVersion,
		BuildTime: buildTime,
		Author:    appAuthor,
		Wechat:    "/assets/wechat_qrcode.jpg",
	}
}

type App struct {
	ctx      context.Context
	db       *sql.DB
	dataDir  string
	thumbDir string
	web      fs.FS
	static   http.Handler

	// 启动时数据目录不可用（比如上次设的移动硬盘没插）回退默认位置的提示
	dataDirMsg string
	// 固定不动的「启动根」：默认 %APPDATA%\OnlyForYouManage，里面放 location.txt 指路
	dataRoot string
	// 迁移数据目录时互斥，并且只允许「停一次」后台任务
	migrateMu sync.Mutex
	stopOnce  sync.Once

	thumbCh chan int64
	readyCh chan int64
	stopCh  chan struct{}
	workers sync.WaitGroup

	upMu  sync.Mutex
	up    *uploadServer
	upErr string

	// 手机 App（Android）用的局域网 JSON 接口，默认不开，见 mobileapi.go
	mobMu sync.Mutex
	mob   *mobileServer
	// 当前显示给手机输入的 6 位数字配对码：首次用到时随机生成，每次配对成功立刻换一个新的
	mobPair string

	// 手机上传的防火墙状态："" 未检查 / "ok" 已放行 / "need-admin" 需要提权放行
	fwMu    sync.Mutex
	fwState string
	fwMsg   string

	scanMu   sync.Mutex
	scanning map[int64]bool

	// 缩略图队列去重：同一个文件不重复排队（列表反复刷新、翻页回来都不会重跑）
	thumbMu     sync.Mutex
	thumbQueued map[int64]bool

	// 缩略图缓存（有上限的 LRU）：thumbSeen 只在内存里节流「访问时间」的写库次数，
	// sweepMu 同时保护 thumbGen（自上次清理以来新生成了几张）和清理本身。
	thumbSeen map[int64]int64
	sweepMu   sync.Mutex
	thumbGen  int

	ffMu   sync.Mutex
	ffPath string

	// 手机播放兼容缓存：源文件的音频不是安卓原生能解的（例如 iPhone MOV 里的 PCM），
	// 第一次播放时用 ffmpeg 把音频转成 AAC 另存一份，之后相同文件直接走缓存。
	mobPlayMu    sync.Mutex
	mobPlayCache map[string]mobPlayEntry
	mobPlayLocks map[string]*sync.Mutex

	// 插件（mpv / ffmpeg）的安装进度和版本号缓存，只在内存里
	pluginMu   sync.Mutex
	pluginProg map[string]*pluginProgress
	pluginVer  map[string]string

	// 内置播放器 mpv（查找结果缓存）
	mpvMu   sync.Mutex
	mpvPath string
	mpvVer  string

	// 找 mpv / ffmpeg 时「跑不起来」的候选：缺 dll、被杀软拦、下载不完整都会走到这里。
	// 记下来就别再反复起进程试同一个坏文件；装了新插件（resetPluginCaches）会清空。
	toolMu  sync.Mutex
	toolBad map[string]bool

	// 预览自动起播用：同一时刻只保留一个内置播放器窗口。
	// 同一文件重复请求直接忽略；换了文件先把上一个窗口关掉再开，避免翻看视频时窗口越堆越多。
	playerMu  sync.Mutex
	playerCmd *exec.Cmd
	playerID  int64

	// 右键「下载…」拉网络文件用的任务表，只在内存里（见 download.go）。
	// dlCancels 存每条的取消函数，取消后由下载协程自己收尾。
	dlMu      sync.Mutex
	downloads []*DownloadTask
	dlCancels map[int64]context.CancelFunc
	dlSeq     int64

	// 离线授权（见 license.go）：本机硬件序列号只读一次并缓存
	licMu sync.Mutex
	lic   licenseCache

	// 仅测试用：跳过手机 App 连接 / 扫码上传的授权校验，便于原有测试继续跑
	testSkipLicenseGate bool

	// 仅测试用：临时注入验签公钥（与测试生成的私钥配对），不依赖真实私钥文件
	testLicenseKey ed25519.PublicKey

	// 窗口位置 / 宽高记忆（window_state.json），见 window_state.go
	windowMu        sync.Mutex
	windowSaved     *windowState
	windowLastSaved string
	windowWatchStop chan struct{}

	// 仅测试用：覆盖「程序所在目录」，便于验证随包 mpv 的查找逻辑
	exeDirOverride string
}

func NewApp(assets embed.FS) *App {
	dataDir, dataRoot, dirWarn := resolveDataDir()
	thumbDir := filepath.Join(dataDir, "thumbs")
	// 排查/演示用：临时收紧缩略图缓存（正常不看这几个环境变量）
	if v := strings.TrimSpace(os.Getenv("ONLYFORYOU_THUMB_MAX")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			thumbCacheMaxItems = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("ONLYFORYOU_THUMB_MAX_MB")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			thumbCacheMaxBytes = int64(n) << 20
		}
	}
	if v := strings.TrimSpace(os.Getenv("ONLYFORYOU_THUMB_GRACE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			thumbKeepRecentSec = n
		}
	}
	_ = os.MkdirAll(thumbDir, 0o755)
	_ = os.MkdirAll(filepath.Join(dataDir, "webview"), 0o755)

	if f, err := os.OpenFile(filepath.Join(dataDir, "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(f)
	}

	web, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		panic(err)
	}

	return &App{
		dataDir:    dataDir,
		dataDirMsg: dirWarn,
		dataRoot:   dataRoot,
		thumbDir:   thumbDir,
		web:        web,
		static:     http.FileServer(http.FS(web)),
		scanning:   map[int64]bool{},
	}
}

func (a *App) webviewDir() string {
	return filepath.Join(a.dataDir, "webview")
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// 恢复上次关闭时的窗口位置 / 宽高，并开始监听后续的移动与缩放
	a.applySavedWindowBounds()
	a.startWindowBoundsWatcher()
	if legacyMoveNote != "" {
		log.Print(legacyMoveNote)
	}
	if err := a.initDB(); err != nil {
		log.Printf("init db: %v", err)
		a.emit("app:fatal", err.Error())
		return
	}
	a.startThumbWorkers(3)
	// 修复 HEIC 分块图不能缩放后，把旧版本记成 failed 的 HEIC 缩略图重新排队一次
	a.retryFailedHeicThumbsOnce()
	// 随包带的 mpv / ffmpeg 搬到数据目录的 plugins 下（只搬缺的，体积大所以放后台）
	go a.adoptBundledPlugins()
	// 不再开机全量排队缩略图：改为「列表查到哪些才生成哪些」，见 ListFiles。
	// 顺手清掉旧版 HEIC 转码留在磁盘上的缓存（现在改成纯内存了）。
	a.dropLegacyViewCache()

	// 启动时**也**不开手机上传服务：只有用户点「扫码上传」才会监听端口（StartUploadForDir
	// 内部会 ensureUploadServer），挂着 Wi-Fi 的笔记本不用一直守着一个局域网服务。
	// 用户可以在上传弹窗或状态栏上随时「关闭上传服务」（StopUpload）。

	// 手机 App 的接口：默认不开，窗口菜单「手机 App…」里点开启才监听端口，并记住「已开启」。
	// 程序退出后重新打开时按上次状态自动开启；用户手动点过「关闭连接」则不自动开。
	// 调试/演示时仍可用环境变量 ONLYFORYOU_MOBILE_API=1 强制随启动自动开。
	if a.mobileAutoStart() {
		// 未授权 / 授权过期时禁止自动开启手机 App 连接
		if err := a.requireAuthorized("手机 App 连接"); err != nil {
			log.Printf("mobile api: %v", err)
		} else {
			go func() {
				if _, err := a.StartMobileAPI(); err != nil {
					log.Printf("mobile api: %v", err)
				}
			}()
		}
	}

	// 启动时**不**扫描任何目录：接管几万个文件的文件夹时，开机就把磁盘和 CPU 拉满
	// 是用户明确不要的。需要刷新档案时，在文件夹上点「重新扫描」（ScanDir）即可。
}

// domReady：界面加载完，窗口已建好，这时把「设置…」挂进窗口左上角的系统菜单。
func (a *App) domReady(_ context.Context) {
	a.setupSystemMenu()
}

func (a *App) shutdown(ctx context.Context) {
	a.saveWindowBounds(true)
	a.stopWindowBoundsWatcher()
	a.stopUpload()
	a.stopMobileAPI()
	close(a.stopCh)
	a.workers.Wait()
	if a.db != nil {
		_ = a.db.Close()
	}
}

func (a *App) emit(event string, data interface{}) {
	if a.ctx == nil {
		return
	}
	runtime.EventsEmit(a.ctx, event, data)
}

// ---------- asset handling ----------

type assetHandler struct {
	app *App
}

func (h *assetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/thumb/"):
		h.app.serveThumb(w, r)
	case strings.HasPrefix(r.URL.Path, "/media/"):
		h.app.serveMedia(w, r)
	case strings.HasPrefix(r.URL.Path, "/view/"):
		h.app.serveView(w, r)
	case strings.HasPrefix(r.URL.Path, "/preview/"):
		h.app.servePreview(w, r)
	default:
		h.app.static.ServeHTTP(w, r)
	}
}

func (a *App) serveThumb(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/thumb/"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var status string
	var mtime int64
	if err := a.db.QueryRow("SELECT thumb_status, mtime FROM files WHERE id = ?", id).Scan(&status, &mtime); err != nil {
		http.NotFound(w, r)
		return
	}
	file := filepath.Join(a.thumbDir, fmt.Sprintf("%d.jpg", id))
	if status == "needplugin" || status == "failed" {
		// 解不出来（缺插件 / 坏文件）就不必再试一遍，直接回 404 让前端显示类型图标
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(file); err != nil || status != "ready" {
		// 可能是还没生成，也可能是被 LRU 淘汰掉了——两种都重新排一次，状态顺手对齐
		if status == "ready" {
			_, _ = a.db.Exec("UPDATE files SET thumb_status = 'none', thumb_bytes = 0 WHERE id = ?", id)
		}
		a.enqueueThumb(id)
		http.NotFound(w, r)
		return
	}
	a.touchThumb(id)
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	http.ServeFile(w, r, file)
}

// fileIDFromPath 取出 /media/<id>、/view/<id> 这类路由最后一段的数字 id。
func fileIDFromPath(p string) (int64, error) {
	p = strings.TrimSuffix(p, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return strconv.ParseInt(p, 10, 64)
}

func (a *App) serveMedia(w http.ResponseWriter, r *http.Request) {
	id, err := fileIDFromPath(r.URL.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var abs string
	if err := a.db.QueryRow("SELECT abs_path FROM files WHERE id = ?", id).Scan(&abs); err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(abs); err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(abs))); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeFile(w, r, abs)
}

// ---------- settings ----------

func (a *App) getSetting(key, def string) string {
	var v string
	if err := a.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&v); err != nil {
		return def
	}
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func (a *App) setSetting(key, value string) error {
	_, err := a.db.Exec("INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// pageSize 是「列表每页多少个」，用户可以改；限制在 20~300，乱填也不会把界面拖死。
func (a *App) pageSize() int {
	n := 60
	if a.db != nil {
		var raw string
		if err := a.db.QueryRow("SELECT value FROM settings WHERE key = 'page_size'").Scan(&raw); err == nil {
			if v, err2 := strconv.Atoi(strings.TrimSpace(raw)); err2 == nil && v > 0 {
				n = v
			}
		}
	}
	if n < 20 {
		n = 20
	}
	if n > 300 {
		n = 300
	}
	return n
}

// SetPageSize 保存「每页显示数量」，前端会立刻按新值重新拉列表。
func (a *App) SetPageSize(n int) (int, error) {
	if n < 20 {
		n = 20
	}
	if n > 300 {
		n = 300
	}
	if err := a.setSetting("page_size", strconv.Itoa(n)); err != nil {
		return 0, err
	}
	a.emit("settings:changed", nil)
	return n, nil
}

// exeDir 返回程序自身所在目录 —— 「新建文件夹」的选择器默认从这里打开。
func (a *App) exeDir() string {
	if a.exeDirOverride != "" {
		return a.exeDirOverride
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return a.dataDir
}

// ---------- bootstrap ----------

func (a *App) GetBootstrap() (*Bootstrap, error) {
	return a.buildBootstrap(), nil
}

func (a *App) buildBootstrap() *Bootstrap {
	cats, _ := a.listCategories()
	dirs, _ := a.listDirs()
	stats, _ := a.stats()
	return &Bootstrap{
		Categories: cats,
		Dirs:       dirs,
		Stats:      stats,
		Settings: Settings{
			ExeDir:     a.exeDir(),
			DataDir:    a.dataDir,
			FFmpeg:     a.findFFmpeg(),
			Mpv:        a.findMpv(),
			Version:    appVersion,
			PageSize:   a.pageSize(),
			DataDirMsg: a.dataDirMsg,
		},
		Upload: *a.GetUploadSession(),
	}
}

func (a *App) stats() (Stats, error) {
	var s Stats
	row := a.db.QueryRow(`SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN kind='image' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='video' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='audio' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='doc' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='other' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN source='upload' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN thumb_status='pending' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN thumb_status='ready' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN thumb_status='ready' THEN thumb_bytes ELSE 0 END),0),
		COALESCE(SUM(size),0)
		FROM files WHERE missing = 0`)
	err := row.Scan(&s.Total, &s.Images, &s.Videos, &s.Audios, &s.Docs, &s.Others, &s.Uploads, &s.Pending, &s.Thumbed, &s.ThumbBytes, &s.TotalSize)
	return s, err
}

// ---------- dialogs / shell ----------

func (a *App) AddManagedDir() (*ManagedDir, error) {
	if a.ctx == nil {
		return nil, errors.New("应用尚未就绪")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "选择要接管建档的目录",
		DefaultDirectory:     a.defaultBrowseDir(),
		CanCreateDirectories: false,
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	dir = filepath.Clean(dir)
	key := pathKey(dir)

	var dup int64
	_ = a.db.QueryRow("SELECT id FROM managed_dirs WHERE path_key = ?", key).Scan(&dup)
	if dup > 0 {
		return nil, errors.New("当前目录已存在，无需重复添加")
	}
	rows, err := a.db.Query("SELECT path_key, name FROM managed_dirs")
	if err == nil {
		for rows.Next() {
			var k, nm string
			if rows.Scan(&k, &nm) == nil {
				// 父子包含也算「已经有了」，别说成"存在包含关系"这种技术话
				if strings.HasPrefix(key, k+`\`) {
					rows.Close()
					return nil, fmt.Errorf("该目录已经在「%s」里，无需重复添加", nm)
				}
				if strings.HasPrefix(k, key+`\`) {
					rows.Close()
					return nil, fmt.Errorf("「%s」已经在这个目录里，无需重复添加", nm)
				}
			}
		}
		rows.Close()
	}
	if isInside(dir, a.dataDir) || isInside(dir, a.thumbDir) {
		return nil, errors.New("不能接管应用自身的资料目录")
	}

	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,?,0)",
		dir, key, filepath.Base(dir), "linked", time.Now().Unix())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	a.startScan(id)
	a.emit("dirs:changed", nil)
	return a.getDir(id)
}

// PickFolderLocation 让用户自己挑「新建文件夹」要建在哪个目录下。
// 返回空字符串表示用户取消。
func (a *App) PickFolderLocation() (string, error) {
	if a.ctx == nil {
		return "", errors.New("应用尚未就绪")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "选择新文件夹要建在哪里",
		DefaultDirectory:     a.exeDir(),
		CanCreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(dir) == "" {
		return "", nil
	}
	return filepath.Clean(dir), nil
}

// CreateFolder 在指定位置（parentDir，留空则用程序所在目录）下新建一个空文件夹，
// 并立即纳入管理；之后进入这个文件夹即可手机扫码上传，文件会直接保存到它里面。
func (a *App) CreateFolder(parentDir string, name string) (*ManagedDir, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("文件夹名称不能为空")
	}
	if len([]rune(name)) > 60 {
		return nil, errors.New("文件夹名称过长")
	}
	name = sanitizeFileName(name)
	if name == "" || name == "." || name == ".." {
		return nil, errors.New("文件夹名称不合法")
	}

	parent := strings.TrimSpace(parentDir)
	if parent == "" {
		parent = a.exeDir()
	} else {
		parent = filepath.Clean(parent)
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return nil, errors.New("选择的位置不存在或不是文件夹")
	}
	if isInside(parent, a.dataDir) || isInside(parent, a.thumbDir) {
		return nil, errors.New("不能建在应用自身的资料目录里")
	}

	dir := filepath.Join(parent, name)
	key := pathKey(dir)

	var dup int64
	_ = a.db.QueryRow("SELECT id FROM managed_dirs WHERE path_key = ?", key).Scan(&dup)
	if dup > 0 {
		return nil, errors.New("这个文件夹已经在管理中了")
	}
	rows, err := a.db.Query("SELECT path_key FROM managed_dirs")
	if err == nil {
		for rows.Next() {
			var k string
			if rows.Scan(&k) == nil && (strings.HasPrefix(key, k+`\`) || strings.HasPrefix(k, key+`\`)) {
				rows.Close()
				return nil, errors.New("该文件夹与已有档案目录存在包含关系，请换一个位置")
			}
		}
		rows.Close()
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,?,0)",
		dir, key, name, "created", time.Now().Unix())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	a.startScan(id)
	a.emit("dirs:changed", nil)
	return a.getDir(id)
}

// OpenDir 在资源管理器里打开这个文件夹。
func (a *App) OpenDir(id int64) error {
	var p string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", id).Scan(&p); err != nil {
		return errors.New("文件夹不存在")
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		return errors.New("文件夹已不可访问，可能已被移动或删除")
	}
	return openPath(p)
}

func (a *App) defaultBrowseDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return a.exeDir()
	}
	return home
}

// OpenDataDir 在资源管理器里打开当前数据目录（设置界面用）。
func (a *App) OpenDataDir() error {
	if st, err := os.Stat(a.dataDir); err != nil || !st.IsDir() {
		if err := os.MkdirAll(a.dataDir, 0o755); err != nil {
			return fmt.Errorf("数据目录不可访问：%v", err)
		}
	}
	return openPath(a.dataDir)
}

// DataDirInfo 给设置界面用：当前数据目录、它的实际占用、以及启动根位置。
func (a *App) DataDirInfo() map[string]any {
	var total int64
	var files int
	_ = filepath.Walk(a.dataDir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
			files++
		}
		return nil
	})
	return map[string]any{
		"dir":      a.dataDir,
		"root":     a.dataRoot,
		"bytes":    total,
		"files":    files,
		"isCustom": !samePath(a.dataDir, a.dataRoot),
		"warning":  a.dataDirMsg,
	}
}

func (a *App) RenameManagedDir(id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("名称不能为空")
	}
	_, err := a.db.Exec("UPDATE managed_dirs SET name = ? WHERE id = ?", name, id)
	if err == nil {
		a.emit("dirs:changed", nil)
	}
	return err
}

func (a *App) RemoveManagedDir(id int64) error {
	var root string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", id).Scan(&root); err != nil {
		return err
	}
	rows, err := a.db.Query("SELECT id FROM files WHERE dir_id = ?", id)
	if err == nil {
		var ids []int64
		for rows.Next() {
			var fid int64
			if rows.Scan(&fid) == nil {
				ids = append(ids, fid)
			}
		}
		rows.Close()
		for _, fid := range ids {
			_ = os.Remove(filepath.Join(a.thumbDir, fmt.Sprintf("%d.jpg", fid)))
		}
	}
	if _, err := a.db.Exec("DELETE FROM file_categories WHERE file_id IN (SELECT id FROM files WHERE dir_id = ?)", id); err != nil {
		return err
	}
	if _, err := a.db.Exec("DELETE FROM files WHERE dir_id = ?", id); err != nil {
		return err
	}
	if _, err := a.db.Exec("DELETE FROM managed_dirs WHERE id = ?", id); err != nil {
		return err
	}
	a.emit("dirs:changed", nil)
	a.emit("files:changed", nil)
	return nil
}

func (a *App) RescanDir(id int64) error {
	var exists int64
	if err := a.db.QueryRow("SELECT id FROM managed_dirs WHERE id = ?", id).Scan(&exists); err != nil {
		return errors.New("档案目录不存在")
	}
	a.startScan(id)
	return nil
}

func (a *App) RescanAll() error {
	dirs, err := a.listDirs()
	if err != nil {
		return err
	}
	for _, d := range dirs {
		a.startScan(d.ID)
	}
	return nil
}

func (a *App) OpenFile(id int64) error {
	var p, kind string
	if err := a.db.QueryRow("SELECT abs_path, kind FROM files WHERE id = ?", id).Scan(&p, &kind); err != nil {
		return errors.New("文件记录不存在")
	}
	if _, err := os.Stat(p); err != nil {
		return errors.New("磁盘上的文件已不存在")
	}
	// 视频、音频交给 PlayVideo：有 mpv 插件就用 mpv，没有就直接走系统默认播放器
	if kind == "video" || kind == "audio" {
		_, err := a.PlayVideo(id)
		return err
	}
	return openPath(p)
}

// OpenFileWith 弹出 Windows 的「打开方式」，让用户自己选程序打开这个文件。
// 音频、视频也走系统选择（用户明确要「用某个程序打开」时不该强制内置播放器）。
func (a *App) OpenFileWith(id int64) error {
	var p string
	if err := a.db.QueryRow("SELECT abs_path FROM files WHERE id = ?", id).Scan(&p); err != nil {
		return errors.New("文件记录不存在")
	}
	return openWithDialog(p)
}

func (a *App) RevealFile(id int64) error {
	var p string
	if err := a.db.QueryRow("SELECT abs_path FROM files WHERE id = ?", id).Scan(&p); err != nil {
		log.Printf("reveal: id=%d 查不到记录", id)
		return errors.New("文件记录不存在")
	}
	if _, err := os.Stat(p); err != nil {
		log.Printf("reveal: id=%d 路径不存在 %s", id, p)
		return errors.New("磁盘上的文件已不存在")
	}
	err := revealPath(p)
	if err != nil {
		log.Printf("reveal: id=%d %s 打开失败: %v", id, p, err)
	} else {
		log.Printf("reveal: id=%d 已打开所在文件夹 %s", id, filepath.Dir(p))
	}
	return err
}

func isInside(child, parent string) bool {
	c := pathKey(child)
	p := pathKey(parent)
	return c == p || strings.HasPrefix(c, p+`\`)
}

func samePath(a, b string) bool {
	return pathKey(a) == pathKey(b)
}

func (a *App) GetStats() (*Stats, error) {
	s, err := a.stats()
	if err != nil {
		return nil, err
	}
	return &s, nil
}
