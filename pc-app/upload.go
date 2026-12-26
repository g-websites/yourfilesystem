package main

import (
	"bufio"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/skip2/go-qrcode"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed frontend/mobile/upload.html
var mobilePageHTML string

// uploadServer 是本机局域网上传服务：一个服务同时服务多个文件夹，
// 每个被管理的文件夹各自持有一个 token，二维码即 http://ip:port/u/<token>。
type uploadServer struct {
	srv     *http.Server
	ln      net.Listener
	port    int
	ip      string
	base    string
	started time.Time
	total   atomic.Int64

	mu     sync.Mutex
	tokens map[string]int64 // token -> dirID
	byDir  map[int64]string // dirID -> token
	qrs    map[int64]string // dirID -> 二维码 dataURL
	recv   map[int64]int64  // dirID -> 已接收文件数
	last   map[int64]string // dirID -> 最近文件名
}

func newToken() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// ensureUploadServer 保证局域网服务已启动（启动本身不绑定任何文件夹）。
// 未授权 / 授权过期时禁止开启手机扫码上传服务。
func (a *App) ensureUploadServer() (*uploadServer, error) {
	if err := a.requireAuthorized("手机扫码上传服务"); err != nil {
		a.upMu.Lock()
		a.upErr = err.Error()
		a.upMu.Unlock()
		return nil, err
	}
	a.upMu.Lock()
	defer a.upMu.Unlock()
	if a.up != nil {
		return a.up, nil
	}
	s, err := a.newUploadServer()
	if err != nil {
		a.upErr = err.Error()
		return nil, err
	}
	a.up = s
	a.upErr = ""
	return s, nil
}

func (a *App) newUploadServer() (*uploadServer, error) {
	var ln net.Listener
	port := 0
	for p := 18923; p < 18960; p++ {
		l, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			ln = l
			port = p
			break
		}
	}
	if ln == nil {
		return nil, errors.New("本机端口被占用，无法开启手机上传服务")
	}
	ip := lanIP()
	if ip == "" {
		ip = "127.0.0.1"
	}
	s := &uploadServer{
		ln:      ln,
		port:    port,
		ip:      ip,
		base:    fmt.Sprintf("http://%s:%d", ip, port),
		started: time.Now(),
		tokens:  map[string]int64{},
		byDir:   map[int64]string{},
		qrs:     map[int64]string{},
		recv:    map[int64]int64{},
		last:    map[int64]string{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		a.serveUploadHTTP(s, w, r)
	})
	s.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 20 * time.Second,
	}
	log.Printf("upload server started at %s", s.base)
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("upload server stopped: %v", err)
		}
	}()
	go a.ensureFirewall()
	return s, nil
}

// uploadSecret 是安装级的随机密钥，用来派生每个文件夹固定的上传口令，
// 这样即使程序重启，同一个文件夹的二维码也不会失效。
func (a *App) uploadSecret() string {
	secret := a.getSetting("upload_secret", "")
	if secret == "" {
		secret = newToken() + newToken()
		_ = a.setSetting("upload_secret", secret)
	}
	return secret
}

func (a *App) dirToken(dirID int64) string {
	sum := sha256.Sum256([]byte(a.uploadSecret() + ":" + strconv.FormatInt(dirID, 10)))
	return hex.EncodeToString(sum[:8])
}

// tokenFor 取某个文件夹的上传口令（固定值，重启后不变）。
func (s *uploadServer) tokenFor(a *App, dirID int64) string {
	t := a.dirToken(dirID)
	s.mu.Lock()
	s.tokens[t] = dirID
	s.byDir[dirID] = t
	s.mu.Unlock()
	return t
}

func (s *uploadServer) dirOf(a *App, token string) int64 {
	s.mu.Lock()
	if id, ok := s.tokens[token]; ok {
		s.mu.Unlock()
		return id
	}
	s.mu.Unlock()
	rows, err := a.db.Query("SELECT id FROM managed_dirs")
	if err != nil {
		return 0
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if a.dirToken(id) == token {
			return id
		}
	}
	return 0
}

func (s *uploadServer) dirURL(a *App, dirID int64) string {
	s.mu.Lock()
	base := s.base
	s.mu.Unlock()
	// 结尾保留斜杠：手机页面里的相对路径（如 upload）只有在这个目录语义下才解析正确
	return base + "/u/" + s.tokenFor(a, dirID) + "/"
}

// refreshBase 重新探测本机局域网地址。笔记本换 Wi-Fi、插拔网线之后 IP 会变，
// 地址一变就把二维码全部作废重画，否则手机扫到的还是打不开的旧地址。
func (s *uploadServer) refreshBase() {
	ip := lanIP()
	if ip == "" {
		return
	}
	s.mu.Lock()
	changed := ip != s.ip
	if changed {
		s.ip = ip
		s.base = fmt.Sprintf("http://%s:%d", ip, s.port)
		s.qrs = map[int64]string{}
	}
	s.mu.Unlock()
	if changed {
		log.Printf("upload server address changed to %s", ip)
	}
}

func (s *uploadServer) qrFor(a *App, dirID int64) string {
	s.mu.Lock()
	if q, ok := s.qrs[dirID]; ok {
		s.mu.Unlock()
		return q
	}
	s.mu.Unlock()
	url := s.dirURL(a, dirID)
	png, err := qrcode.Encode(url, qrcode.Medium, 512)
	if err != nil {
		return ""
	}
	q := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	s.mu.Lock()
	s.qrs[dirID] = q
	s.mu.Unlock()
	return q
}

// statusWriter 只为记日志：把响应码留下来，方便事后判断手机那边到底发生了什么。
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) {
	w.code = c
	w.ResponseWriter.WriteHeader(c)
}

func (a *App) serveUploadHTTP(s *uploadServer, w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{ResponseWriter: w, code: 200}
	start := time.Now()
	w = sw
	defer func() {
		log.Printf("upload http %s %s -> %d %s (%s)", r.Method, r.URL.Path, sw.code,
			r.RemoteAddr, time.Since(start).Round(time.Millisecond))
	}()

	if !strings.HasPrefix(r.URL.Path, "/u/") {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/u/")
	token, tail, _ := strings.Cut(rest, "/")
	dirID := s.dirOf(a, token)
	if dirID == 0 {
		// 手机端最常见的失败：相对路径把 token 吃掉了（/u/upload）。留一行日志好定位。
		log.Printf("upload: 未知口令 %q（路径 %s），请求来自 %s", token, r.URL.Path, r.RemoteAddr)
		http.NotFound(w, r)
		return
	}
	switch {
	case tail == "":
		var name, path string
		_ = a.db.QueryRow("SELECT name, path FROM managed_dirs WHERE id = ?", dirID).Scan(&name, &path)
		if name == "" {
			name = "未命名文件夹"
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		html := strings.ReplaceAll(mobilePageHTML, "{{TARGET}}", name)
		html = strings.ReplaceAll(html, "{{VERSION}}", appVersion)
		_, _ = io.WriteString(w, html)
	case tail == "upload" && r.Method == http.MethodPost:
		a.handleUpload(s, dirID, w, r)
	case tail == "health":
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	case tail == "favicon.ico":
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (a *App) handleUpload(s *uploadServer, dirID int64, w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<30)
	mr, err := r.MultipartReader()
	if err != nil {
		log.Printf("upload: 请求不是 multipart（Content-Type=%q）: %v", r.Header.Get("Content-Type"), err)
		writeJSON(w, 400, map[string]interface{}{"ok": false, "error": "请求格式不正确"})
		return
	}
	type uploaded struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Size int64  `json:"size"`
		Kind string `json:"kind"`
	}
	var saved []uploaded
	var skipped []map[string]interface{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Printf("upload part: %v", err)
			break
		}
		name := part.FileName()
		if name == "" {
			part.Close()
			continue
		}
		item, err := a.archiveStream(part, name, dirID)
		part.Close()
		if err != nil {
			// 内容重复不算错误：告诉手机「这个文件夹里已经有了」，然后继续传下一个
			if de, ok := err.(*dupError); ok {
				skipped = append(skipped, map[string]interface{}{
					"name":   name,
					"sameAs": de.Name,
					"id":     de.ID,
				})
				log.Printf("upload: 跳过重复文件 %q（同 %q）", name, de.Name)
				continue
			}
			log.Printf("archive %s: %v", name, err)
			writeJSON(w, 500, map[string]interface{}{"ok": false, "error": "保存失败：" + err.Error()})
			return
		}
		s.total.Add(1)
		s.mu.Lock()
		s.recv[dirID]++
		s.last[dirID] = item.Name
		s.mu.Unlock()
		saved = append(saved, uploaded{ID: item.ID, Name: item.Name, Size: item.Size, Kind: item.Kind})
		a.emit("upload:received", item)
	}
	resp := map[string]interface{}{"ok": true, "files": saved, "count": len(saved)}
	if len(skipped) > 0 {
		resp["skipped"] = skipped
		resp["skippedCount"] = len(skipped)
	}
	writeJSON(w, 200, resp)
	if len(saved) > 0 {
		log.Printf("upload: %d 个文件已保存到文件夹 %d（%s）", len(saved), dirID, saved[len(saved)-1].Name)
	}
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func extFromMime(ct string) string {
	switch {
	case strings.HasPrefix(ct, "image/jpeg"):
		return "jpg"
	case strings.HasPrefix(ct, "image/png"):
		return "png"
	case strings.HasPrefix(ct, "image/gif"):
		return "gif"
	case strings.HasPrefix(ct, "image/webp"):
		return "webp"
	case strings.HasPrefix(ct, "image/heic"), strings.HasPrefix(ct, "image/heif"):
		return "heic"
	case strings.HasPrefix(ct, "video/mp4"):
		return "mp4"
	case strings.HasPrefix(ct, "video/quicktime"):
		return "mov"
	case strings.HasPrefix(ct, "application/pdf"):
		return "pdf"
	case strings.HasPrefix(ct, "text/plain"):
		return "txt"
	}
	return ""
}

// archiveStream 把上传流直接写入目标文件夹这一层，并建立档案。
func (a *App) archiveStream(r io.Reader, origName string, dirID int64) (*FileItem, error) {
	var dir string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", dirID).Scan(&dir); err != nil || dir == "" {
		return nil, errors.New("上传目标文件夹不存在，请在电脑上重新打开二维码")
	}
	return a.archiveStreamInto(dirID, dir, "", r, origName)
}

// archiveStreamInto 把上传流落到「某个受管文件夹里的某一层」。
// relDir 是相对文件夹根目录的层级（"" 表示根目录，手机 App 上传到子文件夹时用），
// 落盘路径和档案里的 rel_path 两边都按它算，界面上就能在对应那一层看到。
func (a *App) archiveStreamInto(dirID int64, dir, relDir string, r io.Reader, origName string) (*FileItem, error) {
	return a.saveStreamInto(dirID, dir, relDir, "upload", r, origName)
}

// saveStreamInto 是真正干活的那个：source 决定档案里记成什么来源
// （"upload" = 上传/导入，"download" = 右键下载）。下载器也走这里，
// 所以网络文件和上传文件一样会自动算 MD5 查重、排缩略图、发 files:changed。
func (a *App) saveStreamInto(dirID int64, dir, relDir, source string, r io.Reader, origName string) (*FileItem, error) {
	if dir == "" {
		return nil, errors.New("上传目标文件夹不存在，请在电脑上重新打开二维码")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := sanitizeFileName(origName)
	if name == "" {
		name = "未命名文件"
	}
	br := bufio.NewReaderSize(r, 128*1024)
	if fileExt(name) == "" {
		if peek, err := br.Peek(512); err == nil {
			if ext := extFromMime(http.DetectContentType(peek)); ext != "" {
				name = name + "." + ext
			}
		}
	}

	// 先写到临时文件并边写边算 MD5：算完才知道是不是重复，
	// 重复的话直接删掉临时文件，目录里不会留下占位垃圾。
	tmp, err := os.CreateTemp(dir, ".ofy-upload-*.part")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	sum := md5.New()
	written, copyErr := io.Copy(io.MultiWriter(tmp, sum), br)
	closeErr := tmp.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return nil, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return nil, closeErr
	}
	if written == 0 {
		_ = os.Remove(tmpPath)
		return nil, errors.New("文件内容为空")
	}
	digest := hex.EncodeToString(sum.Sum(nil))

	// 同一个文件夹里已经有内容一模一样的文件 → 不保存，交给调用方提示「已存在」
	if dupID, dupName := a.findSameContent(dirID, digest, written); dupID > 0 {
		_ = os.Remove(tmpPath)
		return nil, &dupError{ID: dupID, Name: dupName}
	}

	// 定最终名字：同名但内容不同（MD5 不一样）就自动加 (1) (2) 后缀，绝不覆盖
	var target string
	for attempt := 0; attempt < 6; attempt++ {
		target = uniquePath(dir, name)
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}

	st, statErr := os.Stat(target)
	if statErr != nil {
		return nil, statErr
	}
	// 档案里的层级路径：上传到子文件夹时是 "子目录/文件名"，
	// 界面按它分层展示，所以必须和磁盘上的位置对得上。
	return a.registerUploadedFile(dirID, target, relDir, source, written, st.ModTime().Unix(), digest)
}

// registerUploadedFile 给已经落盘的文件建档（普通上传、手机分片续传、右键下载都走这里）。
// target 是磁盘上的绝对路径，relDir 是相对文件夹根目录的层级（"" 表示根目录），
// source 是档案里的来源标记（"upload" / "download"）。
func (a *App) registerUploadedFile(dirID int64, target, relDir, source string, size, mtime int64, digest string) (*FileItem, error) {
	if source == "" {
		source = "upload"
	}
	kind := kindOf(target)
	ext := fileExt(target)
	thumb := "none"
	if kind == "image" || kind == "video" {
		thumb = "pending"
	}
	rel := filepath.Base(target)
	if relDir != "" {
		rel = relDir + "/" + rel
	}
	res, err := a.db.Exec(`INSERT INTO files
		(source, dir_id, abs_path, path_key, rel_path, name, ext, kind, size, mtime, thumb_status, created_at, missing, md5)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		source, dirID, target, pathKey(target), rel, filepath.Base(target), ext, kind,
		size, mtime, thumb, time.Now().Unix(), digest)
	if err != nil {
		_ = os.Remove(target)
		return nil, err
	}
	id, _ := res.LastInsertId()
	a.enqueueThumb(id)
	a.emit("files:changed", nil)
	return a.GetFile(id)
}

// ImportFromComputer 从电脑选择文件，直接放进当前文件夹。
func (a *App) ImportFromComputer(dirID int64) (int, error) {
	if a.ctx == nil {
		return 0, errors.New("应用尚未就绪")
	}
	if dirID <= 0 {
		return 0, errors.New("请先进入一个文件夹")
	}
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "选择要放进这个文件夹的文件（会复制一份进去）",
		DefaultDirectory: a.defaultBrowseDir(),
	})
	if err != nil {
		return 0, err
	}
	count := 0
	dup := 0
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		_, aerr := a.archiveStream(f, filepath.Base(p), dirID)
		f.Close()
		if aerr == nil {
			count++
		} else if _, ok := aerr.(*dupError); ok {
			dup++
			log.Printf("import %s: 内容重复，已跳过", p)
		} else {
			log.Printf("import %s: %v", p, aerr)
		}
	}
	if count == 0 && dup > 0 {
		return 0, errors.New("选中的文件在文件夹里已经有了（内容完全相同），没有重复保存")
	}
	if dup > 0 {
		a.emit("import:skipped", map[string]int{"count": dup})
	}
	return count, nil
}

func (a *App) sessionFor(dirID int64) UploadSession {
	a.upMu.Lock()
	s := a.up
	errText := a.upErr
	a.upMu.Unlock()
	if s == nil {
		return UploadSession{Running: false, DirID: dirID, Error: errText, Hint: a.uploadHint()}
	}
	s.refreshBase()
	ip, port := s.addr()
	s.mu.Lock()
	recv := s.recv[dirID]
	last := s.last[dirID]
	s.mu.Unlock()
	session := UploadSession{
		Running:   true,
		URL:       s.dirURL(a, dirID),
		QR:        s.qrFor(a, dirID),
		IP:        ip,
		Port:      port,
		DirID:     dirID,
		Received:  recv,
		LastFile:  last,
		StartedAt: s.started.Unix(),
		Hint:      a.uploadHint(),
	}
	if dirID > 0 {
		var name, path string
		if a.db != nil {
			_ = a.db.QueryRow("SELECT name, path FROM managed_dirs WHERE id = ?", dirID).Scan(&name, &path)
		}
		session.Target = name
		session.TargetPath = path
	}
	return session
}

func (s *uploadServer) addr() (string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ip, s.port
}

// StartUploadForDir 打开某个文件夹的手机上传二维码。
func (a *App) StartUploadForDir(dirID int64) (*UploadSession, error) {
	if dirID <= 0 {
		return nil, errors.New("请先进入一个文件夹")
	}
	var exists int64
	if err := a.db.QueryRow("SELECT id FROM managed_dirs WHERE id = ?", dirID).Scan(&exists); err != nil {
		return nil, errors.New("文件夹不存在")
	}
	if _, err := a.ensureUploadServer(); err != nil {
		s := a.sessionFor(dirID)
		return &s, err
	}
	s := a.sessionFor(dirID)
	return &s, nil
}

// GetUploadSessionForDir 供界面轮询某个文件夹的接收进度。
func (a *App) GetUploadSessionForDir(dirID int64) (*UploadSession, error) {
	s := a.sessionFor(dirID)
	return &s, nil
}

// GetUploadSession 返回服务的总体状态（不绑定具体文件夹）。
func (a *App) GetUploadSession() *UploadSession {
	a.upMu.Lock()
	s := a.up
	errText := a.upErr
	a.upMu.Unlock()
	if s == nil {
		return &UploadSession{Running: false, Error: errText, Hint: a.uploadHint()}
	}
	s.refreshBase()
	ip, port := s.addr()
	s.mu.Lock()
	base := s.base
	s.mu.Unlock()
	return &UploadSession{
		Running:   true,
		URL:       base,
		IP:        ip,
		Port:      port,
		Received:  s.total.Load(),
		StartedAt: s.started.Unix(),
		Hint:      a.uploadHint(),
	}
}

func (a *App) StopUpload() (*UploadSession, error) {
	a.stopUpload()
	s := a.GetUploadSession()
	return s, nil
}

func (a *App) stopUpload() {
	a.upMu.Lock()
	s := a.up
	a.up = nil
	a.upMu.Unlock()
	if s == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
	// 兜底：Serve 还在 goroutine 里没跑到 trackListener 时，Shutdown 不认这个 listener，
	// 端口会一直挂着（界面显示「已关闭」但手机还能连上）。这里自己关一次，重复关是安全的。
	_ = s.ln.Close()
}

// ---------- 手机打不开？防火墙 ----------

const (
	// fwRuleName 是我们自己建的入站放行规则名。用英文，避免不同系统语言下 netsh 处理中文出岔子。
	fwRuleName = "OnlyForYouManage Mobile Upload"
	// legacyBlockRuleName 是 Windows 防火墙第一次弹窗时自动生成的「阻止」规则，
	// 名字取自 exe 的文件描述。用户当时点了取消，系统以后就不再问了，
	// 表现就是「二维码扫得出来，但手机一直转圈、打不开页面」。
	legacyBlockRuleName = "文件分类管理 · 手机扫码上传"
)

func netshOutput(args ...string) (string, error) {
	cmd := exec.Command("netsh", args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return decodeOutput(out), err
}

// looksLikeAllow 判断 netsh show rule 的输出里这条规则是不是「允许」（中英文系统都认）。
func looksLikeAllow(out string) bool {
	l := strings.ToLower(out)
	if strings.Contains(out, "阻止") || strings.Contains(l, "block") {
		return false
	}
	return strings.Contains(out, "允许") || strings.Contains(l, "allow")
}

func (a *App) setFw(state, msg string) {
	a.fwMu.Lock()
	a.fwState = state
	a.fwMsg = msg
	a.fwMu.Unlock()
}

// ensureFirewall 在手机上传服务启动后调用：确认防火墙放行了本程序的入站连接。
// 顺序是「先查再改」——已经有放行规则就直接认定可用（普通权限也能 show），
// 只有缺规则或存在历史「阻止」规则时才尝试修改，改不动就标记 need-admin 交给界面引导。
func (a *App) ensureFirewall() {
	a.fwMu.Lock()
	state := a.fwState
	a.fwMu.Unlock()
	if state == "ok" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}

	hasBlock := func() bool {
		out, err := netshOutput("advfirewall", "firewall", "show", "rule", "name="+legacyBlockRuleName, "verbose")
		return err == nil && strings.TrimSpace(out) != ""
	}
	hasAllow := func() bool {
		// 一定要 verbose：不加的话部分系统版本只回显端口、不回显 Action，会误判成「没放行」
		out, err := netshOutput("advfirewall", "firewall", "show", "rule", "name="+fwRuleName, "verbose")
		return err == nil && looksLikeAllow(out)
	}

	block, allow := hasBlock(), hasAllow()
	log.Printf("firewall probe: legacy-block=%v allow-rule=%v", block, allow)
	if allow && !block {
		a.setFw("ok", "")
		return
	}

	// 尽力修：删掉历史阻止规则（没有就报「没有匹配的规则」，忽略），再建放行规则
	if block {
		_, _ = netshOutput("advfirewall", "firewall", "delete", "rule", "name="+legacyBlockRuleName)
	}
	if !allow {
		_, _ = netshOutput("advfirewall", "firewall", "delete", "rule", "name="+fwRuleName)
		if _, err := netshOutput("advfirewall", "firewall", "add", "rule",
			"name="+fwRuleName, "dir=in", "action=allow", "program="+exe,
			"enable=yes", "profile=private,domain", "protocol=TCP", "localport=18923-18960"); err != nil {
			a.setFw("need-admin", err.Error())
			log.Printf("firewall rule not applied (needs admin): %v", err)
			return
		}
	}

	// 复核一次，别自己骗自己
	if hasAllow() && !hasBlock() {
		a.setFw("ok", "")
		log.Printf("firewall: inbound rule for mobile upload is in place")
	} else {
		a.setFw("need-admin", "需要管理员权限才能修改防火墙规则")
	}
}

// uploadHint 给界面的提示语：手机打不开时怎么自救。
func (a *App) uploadHint() string {
	a.fwMu.Lock()
	state := a.fwState
	a.fwMu.Unlock()
	switch state {
	case "need-admin":
		return "手机扫码后一直打不开？通常是 Windows 防火墙拦住了局域网访问。点「放行防火墙」，在弹出的授权窗口里点【是】，然后重新扫码。"
	case "ok":
		return ""
	}
	return ""
}

// fixFirewallScript 是提权后执行的修复脚本。走 PowerShell 脚本文件而不是一长串
// cmd 命令，是因为脚本里要按「程序路径」匹配规则，而路径带中文时经过 cmd 的
// 代码页容易乱码；-File + -Exe 参数在 Windows 上是按 Unicode 命令行传递的，稳。
const fixFirewallScript = `param([Parameter(Mandatory=$true)][string]$Exe)
$ErrorActionPreference = 'Continue'
# 1) 清掉历史上「点取消」留下的阻止规则（按程序路径匹配，不按名字，避免语言差异）
Get-NetFirewallApplicationFilter | Where-Object { $_.Program -eq $Exe } | ForEach-Object {
  $r = $_ | Get-NetFirewallRule
  if ($r.Action -eq 'Block') { Remove-NetFirewallRule -Name $r.Name -ErrorAction SilentlyContinue }
}
# 2) 建一条明确的入站放行（专用网络 + 域网络）
Remove-NetFirewallRule -DisplayName 'OnlyForYouManage Mobile Upload' -ErrorAction SilentlyContinue
New-NetFirewallRule -DisplayName 'OnlyForYouManage Mobile Upload' -Direction Inbound -Action Allow ` + "`" + `
  -Program $Exe -Protocol TCP -LocalPort 18923-18960 -Profile Private,Domain -Enabled True ` + "`" + `
  -Description '只为你管理 · 手机扫码上传' | Out-Null
`

// FixFirewall 提权修一次防火墙：删掉历史阻止规则 + 加一条放行规则。
// 会弹一个 Windows 授权窗（UAC），用户点【是】之后规则长期有效，不用每次点。
func (a *App) FixFirewall() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", errors.New("找不到本程序的位置")
	}
	script := filepath.Join(os.TempDir(), "ofy-fix-firewall.ps1")
	// UTF-8 BOM：Windows PowerShell 5.1 靠 BOM 才认 UTF-8，否则中文会乱码
	if err := os.WriteFile(script, append([]byte("\ufeff"), []byte(fixFirewallScript)...), 0o644); err != nil {
		return "", fmt.Errorf("准备修复脚本失败：%v", err)
	}
	args := fmt.Sprintf(`-NoProfile -ExecutionPolicy Bypass -File "%s" -Exe "%s"`, script, exe)
	if err := shellRunAs("powershell.exe", args); err != nil {
		return "", fmt.Errorf("弹出授权窗口失败：%v", err)
	}
	a.setFw("ok", "")
	return "已弹出授权窗口：点【是】放行之后，回到手机重新扫码即可。", nil
}
