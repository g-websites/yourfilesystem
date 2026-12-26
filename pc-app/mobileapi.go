package main

// 手机 App（Android）用的局域网 JSON 接口。
//
// 和「扫码上传」那套给浏览器看的 HTML 页面分开：这里只给 App 用，返回 JSON，
// 一条链路把「看目录 → 看文件 → 下载 → 上传」都覆盖掉：
//
//	GET  /m/ping                       探活（不要配对码，用来判断地址通不通）
//	GET  /m/dirs                       所有受管文件夹
//	GET  /m/subdirs?dirId=&sub=        某一层的子文件夹（空文件夹也列）
//	GET  /m/files?dirId=&sub=&page=    某一层的文件（带缩略图可用标记）
//	GET  /m/thumb/<id>                 缩略图 JPEG
//	GET  /m/download/<id>              下载原文件（支持 Range，手机能看到进度）
//	POST /m/upload?dirId=&sub=         上传（multipart，边写边算 MD5，重复就跳过）
//
// 鉴权用的是「一次性 6 位数字配对码 + 配对后下发的会话令牌」：
// 配对码每次启动 / 每次配对成功都会换新的，配对成功后手机改用返回的令牌访问，
// 不会因为配对码刷新而掉线。服务默认**不启动**，用户在窗口菜单「手机 App…」里点「开启」才监听端口；
// 调试/演示时可以用环境变量 ONLYFORYOU_MOBILE_API=1 让它在启动后自动开。

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	mobileAPIFirstPort = 18980
	mobileAPILastPort  = 19019
	// 单个文件上限，和扫码上传保持一致
	mobileAPIMaxFile = 8 << 30
	// 新配对设备的默认连接有效期（7 天）；PC 端可对每台设备单独修改或断开
	mobileDefaultSessionTTL = 7 * 24 * time.Hour
	// 手机 App 心跳：App 每 15 秒轮询一次心跳（启动/退出还额外立即发一次），
	// 电脑端超过 45 秒（连续丢 3 次）没收到心跳、或收到退出心跳，就判定为离线。
	mobileHeartbeatInterval = 15 * time.Second
	mobileHeartbeatWindow   = 45 * time.Second
	// 记录「用户上次是否开启了手机连接」：程序启动时按它自动恢复服务
	settingMobileEnabled = "mobile_api_enabled"
)

// MobileDevice 一条「已连接设备」记录：手机配对时上报设备信息，电脑端落库保存。
type MobileDevice struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Model         string `json:"model"`
	OS            string `json:"os"`
	IP            string `json:"ip"`
	PairCount     int    `json:"pairCount"`
	FirstPairedAt int64  `json:"firstPairedAt"`
	LastPairedAt  int64  `json:"lastPairedAt"`
	LastSeenAt    int64  `json:"lastSeenAt"`
	ExpiresAt     int64  `json:"expiresAt"` // 连接有效期截止时间（unix 秒）
	Online        bool   `json:"online"`    // 服务开着、令牌有效（未断开、未过期）且最近有心跳
	Expired       bool   `json:"expired"`   // 令牌还在但已经过了有效期
	Revoked       bool   `json:"revoked"`   // 已被电脑端单独断开
	Exited        bool   `json:"exited"`    // 手机端主动退出时发过 exit 心跳（重新发心跳即恢复在线）
}

// MobileAPIInfo 给设置/弹窗显示：监听到哪、配对码是什么、连过哪些设备。
type MobileAPIInfo struct {
	Running bool           `json:"running"`
	IP      string         `json:"ip"`
	Port    int            `json:"port"`
	Pair    string         `json:"pair"`
	URL     string         `json:"url"`
	Error   string         `json:"error"`
	Hint    string         `json:"hint"`
	Devices []MobileDevice `json:"devices"`
}

// 会话令牌不存明文：数据库里存 SHA-256，鉴权时哈希后查 mobile_devices。
func hashMobileToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type mobileServer struct {
	srv  *http.Server
	ln   net.Listener
	port int
}

// mobilePairBody 手机配对时提交的信息（除 pair 外都是可选的，旧版 App 只带配对码）。
type mobilePairBody struct {
	Pair     string `json:"pair"`
	DeviceID string `json:"deviceId"`
	Name     string `json:"name"`
	Model    string `json:"model"`
	OS       string `json:"os"`
}

// randomPairCode 生成 6 位数字配对码（000000–999999，补足前导 0）；exclude 非空时保证跟它不一样。
func randomPairCode(exclude string) string {
	for i := 0; i < 32; i++ {
		var b [4]byte
		code := ""
		if _, err := rand.Read(b[:]); err == nil {
			n := (uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])) % 1000000
			code = fmt.Sprintf("%06d", n)
		} else {
			code = fmt.Sprintf("%06d", time.Now().UnixNano()%1000000)
		}
		if code != exclude {
			return code
		}
	}
	// 极端情况兜底：在上一个码基础上 +1（仍然 6 位）
	n, err := strconv.Atoi(exclude)
	if err != nil {
		n = 0
	}
	return fmt.Sprintf("%06d", (n+1)%1000000)
}

func randomToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// 理论上不会走到；退回时间戳和纳秒混出来的十六进制
		return fmt.Sprintf("%032x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// pairCode 返回当前 6 位数字配对码（没有就随机生成一个）。
func (a *App) pairCode() string {
	a.mobMu.Lock()
	defer a.mobMu.Unlock()
	return a.pairCodeLocked()
}

func (a *App) pairCodeLocked() string {
	if a.mobPair == "" {
		a.mobPair = randomPairCode("")
	}
	return a.mobPair
}

func (a *App) mobileInfo() MobileAPIInfo {
	a.mobMu.Lock()
	info := a.mobileInfoLocked()
	a.mobMu.Unlock()
	info.Devices = a.listMobileDevices()
	return info
}

// GetMobileAPIInfo 界面打开「手机 App…」时调用。
func (a *App) GetMobileAPIInfo() MobileAPIInfo {
	return a.mobileInfo()
}

// StartMobileAPI 开启手机 App 连接（只监听局域网，仍然要配对码才能读）。
// 未授权 / 授权过期时禁止开启。
func (a *App) StartMobileAPI() (MobileAPIInfo, error) {
	if err := a.requireAuthorized("手机 App 连接"); err != nil {
		info := a.mobileInfo()
		info.Error = err.Error()
		return info, err
	}
	a.mobMu.Lock()
	if a.mob != nil {
		info := a.mobileInfoLocked()
		a.mobMu.Unlock()
		info.Devices = a.listMobileDevices()
		return info, nil
	}
	var ln net.Listener
	port := 0
	for p := mobileAPIFirstPort; p <= mobileAPILastPort; p++ {
		l, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p))
		if err == nil {
			ln, port = l, p
			break
		}
	}
	if ln == nil {
		info := a.mobileInfoLocked()
		info.Error = "本机端口都被占用了，关掉占用端口的程序再试"
		a.mobMu.Unlock()
		info.Devices = a.listMobileDevices()
		return info, errors.New(info.Error)
	}
	s := &mobileServer{port: port, ln: ln}
	s.srv = &http.Server{Handler: http.HandlerFunc(a.serveMobileHTTP), ReadHeaderTimeout: 20 * time.Second}
	a.mob = s
	a.mobMu.Unlock()
	// 记住用户开启过：PC 程序关闭重开时自动恢复，不用再点一次
	if a.db != nil {
		_ = a.setSetting(settingMobileEnabled, "1")
	}
	log.Printf("mobile api started on port %d", port)
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("mobile api stopped: %v", err)
		}
	}()
	info := a.mobileInfo()
	info.Hint = a.uploadHint()
	return info, nil
}

// mobileAutoStart 程序启动时是否自动开启手机连接：
// 上次用户点过「开启」且没手动点「关闭连接」就自动开；环境变量 ONLYFORYOU_MOBILE_API=1 仍可用于调试。
func (a *App) mobileAutoStart() bool {
	if v := strings.TrimSpace(os.Getenv("ONLYFORYOU_MOBILE_API")); v == "1" || strings.EqualFold(v, "true") {
		return true
	}
	return a.db != nil && a.getSetting(settingMobileEnabled, "0") == "1"
}

func (a *App) mobileInfoLocked() MobileAPIInfo {
	info := MobileAPIInfo{Running: a.mob != nil, Pair: a.pairCodeLocked()}
	ip := lanIP()
	if ip == "" {
		ip = "127.0.0.1"
	}
	info.IP = ip
	if a.mob != nil {
		info.Port = a.mob.port
	} else {
		info.Port = mobileAPIFirstPort
	}
	info.URL = fmt.Sprintf("http://%s:%d", ip, info.Port)
	return info
}

// StopMobileAPI 用户手动点「关闭连接」：停服务并记住关闭状态（下次启动不再自动开）。
// 注意：只是停止监听，不会吊销各设备已保存的连接令牌；重新开启后未过期的设备仍可直接连。
func (a *App) StopMobileAPI() (MobileAPIInfo, error) {
	a.closeMobileServer()
	if a.db != nil {
		_ = a.setSetting(settingMobileEnabled, "0")
	}
	return a.mobileInfo(), nil
}

func (a *App) closeMobileServer() {
	a.mobMu.Lock()
	s := a.mob
	a.mob = nil
	if s != nil && s.srv != nil {
		_ = s.srv.Close()
	}
	a.mobMu.Unlock()
}

// stopMobileAPI 程序退出时调用：只释放端口，不改「上次是否开启」也不吊销设备令牌，
// 这样重新打开程序后按上次状态自动开启、已连接设备依然有效。
func (a *App) stopMobileAPI() {
	a.closeMobileServer()
}

// ---------- 鉴权 / 工具 ----------

// mobileTokenRecord 用令牌哈希查持久会话：令牌存在、未被单台断开、且未过期才有效。
func (a *App) mobileTokenRecord(token string) int64 {
	if token == "" || a.db == nil {
		return 0
	}
	var id int64
	now := time.Now().Unix()
	err := a.db.QueryRow(`SELECT id FROM mobile_devices
		WHERE token_hash=? AND revoked=0 AND token_expires_at>?`, hashMobileToken(token), now).Scan(&id)
	if err != nil {
		return 0
	}
	return id
}

func (a *App) touchMobileDevice(id int64) {
	if id == 0 || a.db == nil {
		return
	}
	_, _ = a.db.Exec("UPDATE mobile_devices SET last_seen_at=? WHERE id=?", time.Now().Unix(), id)
}

func (a *App) mobileAuthed(r *http.Request) bool {
	// 配对成功过的手机用持久会话令牌；没配对过（或旧版 App）仍可用当前配对码直接访问
	gotToken := r.Header.Get("X-Ofy-Token")
	if gotToken == "" {
		gotToken = r.URL.Query().Get("token")
	}
	if gotToken != "" {
		if id := a.mobileTokenRecord(gotToken); id != 0 {
			a.touchMobileDevice(id)
			return true
		}
	}
	got := r.Header.Get("X-Ofy-Pair")
	if got == "" {
		got = r.URL.Query().Get("pair")
	}
	want := a.pairCode()
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// clipText 规整设备信息：去掉控制字符、压成一行，按字符数截断。
func clipText(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		if r < 32 || r == 127 {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	runes := []rune(out)
	if max > 0 && len(runes) > max {
		out = string(runes[:max])
	}
	return out
}

func remoteHostIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// recordMobileDevice 配对成功后写入 / 更新设备记录（同一 deviceId 只保留一条，连接次数累加）。
// 新配对会签发新令牌（只存哈希）并把有效期重置为默认 7 天，同时解除之前的单台断开状态。
func (a *App) recordMobileDevice(body mobilePairBody, ip string, now int64, tokenHash string, expiresAt int64) int64 {
	if a.db == nil {
		return 0
	}
	deviceID := clipText(body.DeviceID, 128)
	if deviceID == "" {
		deviceID = "ip:" + ip
	}
	model := clipText(body.Model, 80)
	name := clipText(body.Name, 80)
	if name == "" {
		name = model
	}
	if name == "" {
		name = "Android 手机"
	}
	osName := clipText(body.OS, 60)
	_, err := a.db.Exec(`
		INSERT INTO mobile_devices(device_id, name, model, os, ip, pair_count, first_paired_at, last_paired_at, last_seen_at,
			exited, token_hash, token_expires_at, revoked)
		VALUES(?,?,?,?,?,1,?,?,?,0,?,?,0)
		ON CONFLICT(device_id) DO UPDATE SET
			name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE mobile_devices.name END,
			model = CASE WHEN excluded.model <> '' THEN excluded.model ELSE mobile_devices.model END,
			os = CASE WHEN excluded.os <> '' THEN excluded.os ELSE mobile_devices.os END,
			ip = excluded.ip,
			pair_count = mobile_devices.pair_count + 1,
			last_paired_at = excluded.last_paired_at,
			last_seen_at = excluded.last_seen_at,
			exited = 0,
			token_hash = excluded.token_hash,
			token_expires_at = excluded.token_expires_at,
			revoked = 0`,
		deviceID, name, model, osName, ip, now, now, now, tokenHash, expiresAt)
	if err != nil {
		log.Printf("record mobile device: %v", err)
		return 0
	}
	var id int64
	if err := a.db.QueryRow("SELECT id FROM mobile_devices WHERE device_id=?", deviceID).Scan(&id); err != nil {
		log.Printf("read mobile device id: %v", err)
		return 0
	}
	return id
}

// mobileDeviceOnline 判定一台设备当前是否「在线」：服务开着、没被断开、没被手机主动退出、
// 令牌未过期，并且最近 45 秒内收到过心跳（配对成功/任何带令牌请求也算活跃）。
func mobileDeviceOnline(d MobileDevice, running bool, now int64) bool {
	if !running || d.Revoked || d.Exited || d.ExpiresAt <= 0 || d.ExpiresAt <= now || d.LastSeenAt <= 0 {
		return false
	}
	return now-d.LastSeenAt <= int64(mobileHeartbeatWindow/time.Second)
}

// listMobileDevices 已连接设备记录（按最近活跃倒序）。
// 在线 = 服务开着、未断开、未过期、手机没有退出，且最近有心跳；服务没开时不算在线。
func (a *App) listMobileDevices() []MobileDevice {
	if a.db == nil {
		return nil
	}
	a.mobMu.Lock()
	running := a.mob != nil
	a.mobMu.Unlock()
	now := time.Now().Unix()
	rows, err := a.db.Query(`SELECT id, name, model, os, ip, pair_count, first_paired_at, last_paired_at, last_seen_at,
			token_expires_at, revoked, exited, CASE WHEN token_hash <> '' THEN 1 ELSE 0 END
		FROM mobile_devices ORDER BY last_seen_at DESC, id DESC LIMIT 100`)
	if err != nil {
		log.Printf("list mobile devices: %v", err)
		return []MobileDevice{}
	}
	defer rows.Close()
	out := make([]MobileDevice, 0, 4)
	for rows.Next() {
		var d MobileDevice
		var hasToken, revoked, exited int
		if err := rows.Scan(&d.ID, &d.Name, &d.Model, &d.OS, &d.IP, &d.PairCount,
			&d.FirstPairedAt, &d.LastPairedAt, &d.LastSeenAt, &d.ExpiresAt, &revoked, &exited, &hasToken); err != nil {
			continue
		}
		d.Revoked = revoked != 0
		d.Exited = exited != 0
		plain := hasToken != 0 && !d.Revoked
		d.Expired = plain && d.ExpiresAt > 0 && d.ExpiresAt <= now
		d.Online = plain && mobileDeviceOnline(d, running, now)
		out = append(out, d)
	}
	return out
}

// SetMobileDeviceExpiry 修改某一台设备的连接有效期（截止时间，unix 秒）。
// 已过期但未被断开的设备把有效期改到将来即可恢复连接；已断开的设备需要手机重新配对。
func (a *App) SetMobileDeviceExpiry(id int64, expiresAt int64) (MobileAPIInfo, error) {
	if a.db == nil {
		return a.mobileInfo(), errors.New("数据库不可用")
	}
	if id <= 0 {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	if expiresAt <= time.Now().Unix() {
		return a.mobileInfo(), errors.New("有效期截止时间必须晚于当前时间")
	}
	res, err := a.db.Exec("UPDATE mobile_devices SET token_expires_at=? WHERE id=?", expiresAt, id)
	if err != nil {
		return a.mobileInfo(), err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	log.Printf("mobile device %d expiry set to %d", id, expiresAt)
	return a.mobileInfo(), nil
}

// mobileDeviceByID 按主键读一台设备并算好当前在线状态（规则同 listMobileDevices）。
func (a *App) mobileDeviceByID(id int64) (MobileDevice, bool) {
	if a.db == nil || id <= 0 {
		return MobileDevice{}, false
	}
	a.mobMu.Lock()
	running := a.mob != nil
	a.mobMu.Unlock()
	now := time.Now().Unix()
	var d MobileDevice
	var revoked, exited, hasToken int
	err := a.db.QueryRow(`SELECT id, name, model, os, ip, pair_count, first_paired_at, last_paired_at, last_seen_at,
			token_expires_at, revoked, exited, CASE WHEN token_hash <> '' THEN 1 ELSE 0 END
		FROM mobile_devices WHERE id=?`, id).
		Scan(&d.ID, &d.Name, &d.Model, &d.OS, &d.IP, &d.PairCount, &d.FirstPairedAt, &d.LastPairedAt, &d.LastSeenAt,
			&d.ExpiresAt, &revoked, &exited, &hasToken)
	if err != nil {
		return MobileDevice{}, false
	}
	d.Revoked = revoked != 0
	d.Exited = exited != 0
	plain := hasToken != 0 && !d.Revoked
	d.Expired = plain && d.ExpiresAt > 0 && d.ExpiresAt <= now
	d.Online = plain && mobileDeviceOnline(d, running, now)
	return d, true
}

// DisconnectMobileDevice 单台断开：清掉该设备的会话令牌并标记已断开，手机会在下次请求时 401。
// 只有「在线」的设备才允许在电脑端断开（手机离线时按钮不可点，这里再兜底校验一次）。
// 设备记录保留，手机需要输入电脑上最新的 6 位配对码重新配对。
func (a *App) DisconnectMobileDevice(id int64) (MobileAPIInfo, error) {
	if a.db == nil {
		return a.mobileInfo(), errors.New("数据库不可用")
	}
	if id <= 0 {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	d, ok := a.mobileDeviceByID(id)
	if !ok {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	if !d.Online {
		if d.Revoked {
			return a.mobileInfo(), errors.New("这台手机已经断开连接了")
		}
		return a.mobileInfo(), errors.New("这台手机当前离线，只有在线状态的设备才能断开连接")
	}
	res, err := a.db.Exec("UPDATE mobile_devices SET token_hash='', revoked=1, exited=0 WHERE id=?", id)
	if err != nil {
		return a.mobileInfo(), err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	log.Printf("mobile device %d disconnected by PC", id)
	return a.mobileInfo(), nil
}

// DeleteMobileDevice 永久删除一台设备的连接记录（任何状态都可以删）。
// 删除后这条记录不再出现在「已连接设备记录」里，令牌也随之失效（手机再发请求会 401）；
// 这台手机下次重新输入配对码配对成功后，才会作为一条新记录重新出现（连接次数从 1 开始）。
func (a *App) DeleteMobileDevice(id int64) (MobileAPIInfo, error) {
	if a.db == nil {
		return a.mobileInfo(), errors.New("数据库不可用")
	}
	if id <= 0 {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	res, err := a.db.Exec("DELETE FROM mobile_devices WHERE id=?", id)
	if err != nil {
		return a.mobileInfo(), err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return a.mobileInfo(), errors.New("设备不存在")
	}
	log.Printf("mobile device %d deleted by PC", id)
	return a.mobileInfo(), nil
}

// mobilePair 配对接口：校验手机输入的 6 位数字配对码。
// 配对成功后立刻刷新 PC 上显示的配对码（旧码作废），给这部手机发一枚会话令牌，
// 并通知 PC 界面「手机连接成功」后自动关闭手机连接页。
func (a *App) mobilePair(w http.ResponseWriter, r *http.Request) {
	// 请求体是 JSON：{pair, deviceId, name, model, os}；旧版 App 可能只带 header/query。
	var body mobilePairBody
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body)
	}
	got := strings.TrimSpace(r.Header.Get("X-Ofy-Pair"))
	if got == "" {
		got = strings.TrimSpace(r.URL.Query().Get("pair"))
	}
	if got == "" {
		got = strings.TrimSpace(body.Pair)
	}

	a.mobMu.Lock()
	s := a.mob
	if s == nil {
		a.mobMu.Unlock()
		mobileJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "电脑端还没开启手机 App 连接"})
		return
	}
	want := a.pairCodeLocked()
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		a.mobMu.Unlock()
		mobileJSON(w, http.StatusUnauthorized, map[string]string{"error": "配对码不对，请重新输入"})
		return
	}
	// 配对成功：换新配对码；令牌只存哈希进数据库，默认有效期 7 天
	a.mobPair = randomPairCode(want)
	token := randomToken()
	a.mobMu.Unlock()

	ip := remoteHostIP(r)
	now := time.Now().Unix()
	expiresAt := now + int64(mobileDefaultSessionTTL/time.Second)
	recID := a.recordMobileDevice(body, ip, now, hashMobileToken(token), expiresAt)
	if recID == 0 && a.db != nil {
		log.Printf("mobile pair: save device record failed")
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "电脑端保存设备记录失败"})
		return
	}

	devName := clipText(body.Name, 80)
	if devName == "" {
		devName = clipText(body.Model, 80)
	}
	if devName == "" {
		devName = "未知设备"
	}
	log.Printf("mobile paired from %s (%s), pair code refreshed, expires %d", ip, devName, expiresAt)
	a.emit("mobile:paired", map[string]interface{}{
		"message":   "手机连接成功",
		"at":        now,
		"device":    devName,
		"expiresAt": expiresAt,
	})
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"token":     token,
		"app":       "只为你管理",
		"version":   appVersion,
		"expiresAt": expiresAt,
	})
}

func mobileJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// mobileSessionToken 取请求里的会话令牌：请求头优先，其次查询参数。
func mobileSessionToken(r *http.Request) string {
	tok := strings.TrimSpace(r.Header.Get("X-Ofy-Token"))
	if tok == "" {
		tok = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return tok
}

// mobileSessionDevice 按会话令牌找设备记录：只认令牌（当前配对码不算），
// 令牌有效（未断开、未过期）才返回 ok=true。
func (a *App) mobileSessionDevice(r *http.Request) (MobileDevice, bool) {
	token := mobileSessionToken(r)
	if token == "" || a.db == nil {
		return MobileDevice{}, false
	}
	now := time.Now().Unix()
	var d MobileDevice
	var revoked, exited int
	err := a.db.QueryRow(`SELECT id, name, model, os, ip, pair_count, first_paired_at, last_paired_at, last_seen_at,
			token_expires_at, revoked, exited FROM mobile_devices WHERE token_hash=?`, hashMobileToken(token)).
		Scan(&d.ID, &d.Name, &d.Model, &d.OS, &d.IP, &d.PairCount, &d.FirstPairedAt, &d.LastPairedAt,
			&d.LastSeenAt, &d.ExpiresAt, &revoked, &exited)
	if err != nil {
		return MobileDevice{}, false
	}
	d.Revoked = revoked != 0
	d.Exited = exited != 0
	d.Expired = !d.Revoked && d.ExpiresAt > 0 && d.ExpiresAt <= now
	d.Online = !d.Revoked && d.ExpiresAt > now
	return d, d.Online
}

// mobileSession 给手机端「连接信息」抽屉用：当前会话的连接时间、有效期与电脑端时间。
// 只认会话令牌；用配对码访问（旧版 App）拿不到这些信息。
func (a *App) mobileSession(w http.ResponseWriter, r *http.Request) {
	d, ok := a.mobileSessionDevice(r)
	if !ok {
		mobileJSON(w, http.StatusUnauthorized, map[string]string{"error": "连接已失效，请重新配对"})
		return
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"device":     d,
		"pairedAt":   d.LastPairedAt,
		"expiresAt":  d.ExpiresAt,
		"serverTime": time.Now().Unix(),
	})
}

// mobileHeartbeatBody 心跳请求体：event 可选 start（App 启动/连上电脑）/ poll（定时轮询，默认）/ exit（App 退出）。
type mobileHeartbeatBody struct {
	Event string `json:"event"`
}

// mobileHeartbeat 手机 App 心跳接口（POST，只认会话令牌）。
// 电脑端用 last_seen_at + exited 实时判定在线状态：
//   - poll / start：刷新 last_seen_at 并清掉 exited，设备变回在线；
//   - exit：保留 last_seen_at 但标记 exited=1，电脑端立刻显示离线。
func (a *App) mobileHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "心跳要用 POST"})
		return
	}
	token := mobileSessionToken(r)
	id := a.mobileTokenRecord(token)
	if id == 0 || a.db == nil {
		mobileJSON(w, http.StatusUnauthorized, map[string]string{"error": "连接已失效，请重新配对"})
		return
	}
	var body mobileHeartbeatBody
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&body)
	}
	event := strings.ToLower(strings.TrimSpace(body.Event))
	if event == "" {
		event = "poll"
	}
	now := time.Now().Unix()
	if event == "exit" {
		if _, err := a.db.Exec("UPDATE mobile_devices SET exited=1, last_seen_at=? WHERE id=?", now, id); err != nil {
			log.Printf("mobile heartbeat exit: %v", err)
			mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "心跳失败"})
			return
		}
		a.emit("mobile:heartbeat", map[string]interface{}{"id": id, "online": false, "event": event})
		mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "online": false, "now": now})
		return
	}
	ip := remoteHostIP(r)
	if _, err := a.db.Exec(`UPDATE mobile_devices SET exited=0, last_seen_at=?,
			ip = CASE WHEN ? <> '' THEN ? ELSE ip END WHERE id=?`, now, ip, ip, id); err != nil {
		log.Printf("mobile heartbeat: %v", err)
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "心跳失败"})
		return
	}
	var expiresAt int64
	_ = a.db.QueryRow("SELECT token_expires_at FROM mobile_devices WHERE id=?", id).Scan(&expiresAt)
	online := expiresAt > now
	a.emit("mobile:heartbeat", map[string]interface{}{"id": id, "online": online, "event": event})
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"online":    online,
		"expiresAt": expiresAt,
		"now":       now,
	})
}

// mobileLogout 手机端主动「断开连接」：吊销本机令牌并标记已断开，电脑端设备列表同步显示已断开。
func (a *App) mobileLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "断开连接要用 POST"})
		return
	}
	token := mobileSessionToken(r)
	if token == "" {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少会话令牌"})
		return
	}
	if a.db != nil {
		if _, err := a.db.Exec("UPDATE mobile_devices SET token_hash='', revoked=1 WHERE token_hash=?", hashMobileToken(token)); err != nil {
			log.Printf("mobile logout: %v", err)
			mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "断开连接失败，请重试"})
			return
		}
	}
	log.Printf("mobile device logged out from %s", remoteHostIP(r))
	mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

// cleanMobileSub 规整「往下钻到哪一层」：统一 / 分隔、不许 ..、
// 空串代表文件夹根目录。
func cleanMobileSub(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("目录层级不合法")
		}
	}
	return p, nil
}

func (a *App) mobileLastID(path string) (int64, error) {
	p := strings.TrimSuffix(path, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return strconv.ParseInt(p, 10, 64)
}

// ---------- HTTP 入口 ----------

func (a *App) serveMobileHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	// 探活不需要配对码：手机端要先确认「这个地址上是不是只为你管理」
	if path == "/m/ping" {
		mobileJSON(w, http.StatusOK, map[string]interface{}{
			"ok":      true,
			"app":     "只为你管理",
			"version": appVersion,
			"pair":    true,
		})
		return
	}
	// 配对：用当前 6 位数字配对码换会话令牌，成功后 PC 会刷新配对码
	if path == "/m/pair" {
		a.mobilePair(w, r)
		return
	}
	if !strings.HasPrefix(path, "/m/") {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个接口"})
		return
	}
	if !a.mobileAuthed(r) {
		mobileJSON(w, http.StatusUnauthorized, map[string]string{"error": "配对码不对，请重新输入"})
		return
	}
	switch {
	case path == "/m/heartbeat":
		a.mobileHeartbeat(w, r)
	case path == "/m/session":
		a.mobileSession(w, r)
	case path == "/m/logout":
		a.mobileLogout(w, r)
	case path == "/m/dirs":
		a.mobileDirs(w, r)
	case path == "/m/subdirs":
		a.mobileSubDirs(w, r)
	case path == "/m/files":
		a.mobileFiles(w, r)
	case path == "/m/cats":
		a.mobileCats(w, r)
	case path == "/m/cat/create":
		a.mobileCatCreate(w, r)
	case path == "/m/cat/rename":
		a.mobileCatRename(w, r)
	case path == "/m/cat/delete":
		a.mobileCatDelete(w, r)
	case path == "/m/cat/assign":
		a.mobileCatAssign(w, r)
	case path == "/m/up/init":
		a.mobileUploadInit(w, r)
	case path == "/m/up/chunk":
		a.mobileUploadChunk(w, r)
	case path == "/m/up/done":
		a.mobileUploadDone(w, r)
	case path == "/m/up/abort":
		a.mobileUploadAbort(w, r)
	case strings.HasPrefix(path, "/m/doc/"):
		a.mobileDoc(w, r)
	case strings.HasPrefix(path, "/m/media/"):
		a.mobileMedia(w, r)
	case strings.HasPrefix(path, "/m/thumb/"):
		a.mobileThumb(w, r)
	case strings.HasPrefix(path, "/m/view/"):
		a.mobileView(w, r)
	case strings.HasPrefix(path, "/m/download/"):
		a.mobileDownload(w, r)
	case path == "/m/upload":
		if r.Method != http.MethodPost {
			mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "上传要用 POST"})
			return
		}
		a.mobileUpload(w, r)
	default:
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "没有这个接口"})
	}
}

// ---------- 目录 / 文件 ----------

type mobDir struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Count      int    `json:"count"`
	TotalSize  int64  `json:"totalSize"`
	LastScanAt int64  `json:"lastScanAt"`
}

func (a *App) mobileDirs(w http.ResponseWriter, r *http.Request) {
	dirs, err := a.listDirs()
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	out := make([]mobDir, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, mobDir{
			ID: d.ID, Name: d.Name, Path: d.Path, Kind: d.Kind,
			Count: d.Count, TotalSize: d.TotalSize, LastScanAt: d.LastScanAt,
		})
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{"dirs": out})
}

func (a *App) mobileSubDirs(w http.ResponseWriter, r *http.Request) {
	dirID, _ := strconv.ParseInt(r.URL.Query().Get("dirId"), 10, 64)
	sub, err := cleanMobileSub(r.URL.Query().Get("sub"))
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	subs, err := a.ListSubDirs(dirID, sub)
	if err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if subs == nil {
		subs = []SubDir{}
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{"subs": subs, "sub": sub})
}

type mobFile struct {
	ID       int64       `json:"id"`
	Name     string      `json:"name"`
	Kind     string      `json:"kind"`
	Ext      string      `json:"ext"`
	Size     int64       `json:"size"`
	Mtime    int64       `json:"mtime"`
	RelPath  string      `json:"relPath"`
	Thumb    bool        `json:"thumb"`
	Dup      bool        `json:"dup"`
	DupCount int         `json:"dupCount"`
	DirID    int64       `json:"dirId"`
	DirName  string      `json:"dirName"`
	Cats     []mobCatRef `json:"cats"`
}

type mobCatRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (a *App) mobileFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	// scope=dir（默认，按文件夹浏览）或 scope=category（按分类浏览，含子分类）
	// 或 scope=uncategorized（还没归类的）
	scope := q.Get("scope")
	if scope == "" {
		scope = "dir"
	}
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(q.Get("size"))
	if size < 1 || size > 200 {
		size = 60
	}
	sort := q.Get("sort")
	switch sort {
	case "mtime_desc", "mtime_asc", "name_asc", "name_desc", "size_desc", "size_asc", "created_desc":
	default:
		sort = "mtime_desc"
	}
	query := ListQuery{
		Keyword:  q.Get("keyword"),
		Kind:     q.Get("kind"),
		Sort:     sort,
		Page:     page,
		PageSize: size,
	}
	sub := ""
	switch scope {
	case "category", "uncategorized":
		query.Scope = scope
		if scope == "category" {
			catID, _ := strconv.ParseInt(q.Get("catId"), 10, 64)
			if catID <= 0 {
				mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 catId"})
				return
			}
			query.CategoryID = catID
		}
	default:
		query.Scope = "dir"
		query.DirID, _ = strconv.ParseInt(q.Get("dirId"), 10, 64)
		if query.DirID <= 0 {
			mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 dirId"})
			return
		}
		var err error
		sub, err = cleanMobileSub(q.Get("sub"))
		if err != nil {
			mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		query.SubPath = sub
	}

	res, err := a.ListFiles(query)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	items := make([]mobFile, 0, len(res.Items))
	for _, f := range res.Items {
		cats := make([]mobCatRef, 0, len(f.Categories))
		for _, c := range f.Categories {
			cats = append(cats, mobCatRef{ID: c.ID, Name: c.Name})
		}
		items = append(items, mobFile{
			ID: f.ID, Name: f.Name, Kind: f.Kind, Ext: f.Ext, Size: f.Size,
			Mtime: f.Mtime, RelPath: f.RelPath, DirID: f.DirID, DirName: f.DirName,
			Thumb: f.ThumbStatus == "ready", Dup: f.Dup, DupCount: f.DupCount,
			Cats: cats,
		})
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"items":    items,
		"total":    res.Total,
		"page":     res.Page,
		"pageSize": res.PageSize,
		"scope":    scope,
		"sub":      sub,
	})
}

// ---------- 缩略图 / 下载 ----------

func (a *App) mobileThumb(w http.ResponseWriter, r *http.Request) {
	id, err := a.mobileLastID(r.URL.Path)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件 id 不对"})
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
		// 缺插件 / 坏文件，别每次请求都重试一遍
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(file); err != nil || status != "ready" {
		// 还没生成、或者被 LRU 淘汰了：重新排一次，这次先回 404，手机端显示类型图标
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

// mobileView 给手机看大图：WebView 能解的格式直接发原图，
// HEIC/TIFF 这种手机也解不了的，让 ffmpeg 转成 JPEG 再发（和电脑端 /view 一个路子）。
func (a *App) mobileView(w http.ResponseWriter, r *http.Request) {
	id, err := a.mobileLastID(r.URL.Path)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件 id 不对"})
		return
	}
	var abs string
	var mtime int64
	if err := a.db.QueryRow("SELECT abs_path, mtime FROM files WHERE id = ?", id).Scan(&abs, &mtime); err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "文件记录不存在"})
		return
	}
	if _, err := os.Stat(abs); err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "磁盘上的文件已不存在"})
		return
	}
	if webSafeImage(fileExt(abs)) {
		if ct := mimeByExt(strings.ToLower(fileExt(abs))); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFile(w, r, abs)
		return
	}
	body, err := a.imageViewBytes(id, abs, mtime)
	if err != nil {
		mobileJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(body)
}

func (a *App) mobileDownload(w http.ResponseWriter, r *http.Request) {
	id, err := a.mobileLastID(r.URL.Path)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件 id 不对"})
		return
	}
	var abs, name string
	if err := a.db.QueryRow("SELECT abs_path, name FROM files WHERE id = ?", id).Scan(&abs, &name); err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "文件记录不存在"})
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "磁盘上的文件已不存在"})
		return
	}
	// 文件名里有中文/空格/引号都要能下得去，按 RFC 5987 给一份 filename*
	if ct := mimeByExt(strings.ToLower(filepath.Ext(abs))); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
			asciiFallback(name), url.PathEscape(name)))
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	http.ServeFile(w, r, abs)
	log.Printf("mobile download: id=%d %s (%d bytes)", id, name, st.Size())
}

// asciiFallback 给老客户端一个纯 ASCII 的兜底文件名。
func asciiFallback(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 128 && r != '"' && r != '\\' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if strings.Trim(out, "_") == "" {
		return "file"
	}
	return out
}

// ---------- 上传 ----------

func (a *App) mobileUpload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dirID, _ := strconv.ParseInt(q.Get("dirId"), 10, 64)
	if dirID <= 0 {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 dirId"})
		return
	}
	sub, err := cleanMobileSub(q.Get("sub"))
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var root string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", dirID).Scan(&root); err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "目标文件夹不存在"})
		return
	}
	target := root
	if sub != "" {
		target = filepath.Join(root, filepath.FromSlash(sub))
	}
	if !isInside(target, root) {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "目录层级不合法"})
		return
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "目标目录建不了：" + err.Error()})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, mobileAPIMaxFile)
	mr, err := r.MultipartReader()
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "请用 multipart/form-data 上传"})
		return
	}

	saved := []string{}
	skipped := []map[string]string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			mobileJSON(w, http.StatusBadRequest, map[string]interface{}{
				"error":   "上传中断：" + err.Error(),
				"saved":   saved,
				"skipped": skipped,
			})
			return
		}
		name := part.FileName()
		if name == "" {
			_ = part.Close()
			continue
		}
		item, aerr := a.archiveStreamInto(dirID, target, sub, part, name)
		_ = part.Close()
		if aerr != nil {
			var de *dupError
			if errors.As(aerr, &de) {
				skipped = append(skipped, map[string]string{"name": name, "reason": "已经在这个文件夹里了（内容相同）"})
				continue
			}
			skipped = append(skipped, map[string]string{"name": name, "reason": aerr.Error()})
			continue
		}
		saved = append(saved, item.Name)
	}
	a.emit("files:changed", nil)
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"count":   len(saved),
		"saved":   saved,
		"skipped": skipped,
		"sub":     sub,
	})
}
