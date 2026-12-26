package main

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"onlyforyou/licensing"
)

// 离线授权：只为你管理固定用 yourfilesystem 这个软件标识（生成机器码 / 验签都用它），
// 验签公钥来自 licensing/public.pem（编译时一起打进 exe），私钥只在授权码生成工具里。
const (
	licenseSoftwareID   = "yourfilesystem"
	licenseSoftwareName = "只为你管理"
	licenseSettingKey   = "license_code"

	// 未授权 / 授权过期时，自动弹出授权窗口的次数累计保存；
	// 超过 licensePopupLimit 次后授权窗口锁定不可关闭，必须授权后才能继续使用；
	// 授权成功后清零，下一次授权过期重新从 0 开始计数。
	licensePopupCountKey = "license_popup_count"
	licensePopupLimit    = 30

	// 未授权 / 过期持续计时：从首次检测到未授权开始（保存到设置表，重启不重置；
	// 授权过期则从过期时刻开始算），满 licenseUnauthLimitSeconds（10 分钟）后授权窗口锁定。
	licenseUnauthSinceKey     = "license_unauth_since"
	licenseUnauthLimitSeconds = 10 * 60
)

// licenseCache 缓存本机硬件序列号（第一次读要起 PowerShell 查 CIM，约 1 秒）。
type licenseCache struct {
	done bool
	ser  licensing.HardwareSerials
	err  error
}

// LicenseInfo 授权页面要展示的全部信息（未授权时也带机器码，方便用户复制去换授权码）。
type LicenseInfo struct {
	SoftwareID    string `json:"softwareId"`
	SoftwareName  string `json:"softwareName"`
	Machine       string `json:"machine"`
	HardwareNote  string `json:"hardwareNote"`
	HardwareError string `json:"hardwareError"`
	Fingerprint   string `json:"fingerprint"`

	Authorized bool   `json:"authorized"` // 授权码有效且当前时间未过期
	Expired    bool   `json:"expired"`    // 授权码有效但已过期
	Reason     string `json:"reason"`     // 未授权 / 失败原因；成功时为空
	Warning    string `json:"warning"`    // 验证通过但保存失败之类的提醒

	IssuedAt      int64  `json:"issuedAt"`
	IssuedText    string `json:"issuedText"`
	Expiry        int64  `json:"expiry"`
	ExpiryText    string `json:"expiryText"`
	Permanent     bool   `json:"permanent"`
	RemainSeconds int64  `json:"remainSeconds"`
	RemainText    string `json:"remainText"`

	PopupCount int  `json:"popupCount"` // 未授权 / 过期期间自动弹出授权窗口的累计次数（授权后清零）
	Locked     bool `json:"locked"`     // 自动弹出超过 30 次，或未授权使用满 10 分钟：授权窗口不可关闭，必须授权才能使用

	UnauthSeconds     int64 `json:"unauthSeconds"`     // 本轮未授权 / 过期已持续的秒数
	LockRemainSeconds int64 `json:"lockRemainSeconds"` // 距离「未授权满 10 分钟锁定」还剩多少秒（已锁定为 0）
}

// requireAuthorized 检查软件是否处于已授权且未过期状态；
// 未授权 / 过期时禁止开启手机 App 连接和手机扫码上传服务。
func (a *App) requireAuthorized(action string) error {
	if a.testSkipLicenseGate {
		return nil
	}
	if a.GetLicenseInfo().Authorized {
		return nil
	}
	return fmt.Errorf("软件未授权或授权已过期，无法开启%s，请先完成授权", action)
}

// licensePopupCount 读取已保存的自动弹窗计数。
func (a *App) licensePopupCount() int {
	if a.db == nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(a.getSetting(licensePopupCountKey, "0")))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// setLicensePopupCount 保存自动弹窗计数（db 不可用时忽略，不影响授权本身）。
func (a *App) setLicensePopupCount(n int) {
	if a.db == nil || n < 0 {
		return
	}
	_ = a.setSetting(licensePopupCountKey, strconv.Itoa(n))
}

// licenseUnauthSince 读取本轮未授权 / 过期开始计时的时间戳（Unix 秒，0 表示还没开始计时）。
func (a *App) licenseUnauthSince() int64 {
	if a.db == nil {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(a.getSetting(licenseUnauthSinceKey, "0")), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func (a *App) setLicenseUnauthSince(ts int64) {
	if a.db == nil || ts < 0 {
		return
	}
	_ = a.setSetting(licenseUnauthSinceKey, strconv.FormatInt(ts, 10))
}

// applyUnauthGate 计算本轮未授权 / 过期持续时间并决定是否锁定：
// sinceOverride > 0 表示已知起点（例如授权码里的过期时间，过期即开始计时）；
// 否则沿用已保存的起点，没有就从现在开始并存起来（程序重启不会把计时清零）。
func (a *App) applyUnauthGate(info *LicenseInfo, sinceOverride int64) {
	now := time.Now().Unix()
	since := sinceOverride
	if since <= 0 {
		since = a.licenseUnauthSince()
		if since <= 0 {
			since = now
			a.setLicenseUnauthSince(since)
		}
	} else {
		if since > now {
			since = now
		}
		if since != a.licenseUnauthSince() {
			a.setLicenseUnauthSince(since)
		}
	}
	elapsed := now - since
	if elapsed < 0 {
		elapsed = 0
	}
	info.UnauthSeconds = elapsed
	remain := int64(licenseUnauthLimitSeconds) - elapsed
	if remain < 0 {
		remain = 0
	}
	info.LockRemainSeconds = remain
	info.Locked = info.PopupCount > licensePopupLimit || elapsed >= licenseUnauthLimitSeconds
}

// resetLicenseGate 授权成功后把自动弹窗计数与未授权计时一起清零。
func (a *App) resetLicenseGate() {
	a.setLicensePopupCount(0)
	a.setLicenseUnauthSince(0)
}

// RecordLicensePopup 每次「自动弹出」授权窗口时调用：未授权 / 过期则计数 +1；
// 弹出超过 30 次或未授权使用满 10 分钟都会导致 Locked=true（窗口不可关闭）。
// 已授权时不计数并把计数保持为 0。
func (a *App) RecordLicensePopup() LicenseInfo {
	info := a.GetLicenseInfo()
	if info.Authorized {
		return info
	}
	count := info.PopupCount + 1
	info.PopupCount = count
	info.Locked = count > licensePopupLimit || info.UnauthSeconds >= licenseUnauthLimitSeconds
	a.setLicensePopupCount(count)
	return info
}

func newLicenseInfo() LicenseInfo {
	return LicenseInfo{
		SoftwareID:   licenseSoftwareID,
		SoftwareName: licenseSoftwareName,
		Fingerprint:  licensing.Fingerprint(),
	}
}

// licensePublicKey 返回验签公钥：生产环境用 licensing 内置公钥；测试可注入临时公钥。
func (a *App) licensePublicKey() (ed25519.PublicKey, error) {
	if len(a.testLicenseKey) == ed25519.PublicKeySize {
		return a.testLicenseKey, nil
	}
	return licensing.Key()
}

// licenseMachine 生成当前机器的机器码（主板/硬盘序列号 + 软件标识 yourfilesystem）。
func (a *App) licenseMachine() (string, licensing.HardwareSerials, error) {
	a.licMu.Lock()
	defer a.licMu.Unlock()
	if !a.lic.done {
		a.lic.ser, a.lic.err = licensing.ReadHardwareSerials()
		a.lic.done = true
	}
	if a.lic.err != nil {
		return "", a.lic.ser, a.lic.err
	}
	return licensing.MachineCode(a.lic.ser.Mainboard, a.lic.ser.Disk, licenseSoftwareID), a.lic.ser, nil
}

// fillAuthInfo 把一份校验通过的授权信息填进结果。
func fillAuthInfo(info *LicenseInfo, res licensing.VerifyResult, now time.Time) {
	info.Authorized = true
	info.Reason = ""
	info.IssuedAt, info.IssuedText = res.IssuedAt, res.IssuedText
	info.Expiry, info.ExpiryText, info.Permanent = res.Expiry, res.ExpiryText, res.Permanent
	if res.Permanent {
		info.RemainSeconds = 0
		info.RemainText = "永久有效"
		return
	}
	left := res.Expiry - now.Unix()
	if left < 0 {
		left = 0
	}
	info.RemainSeconds = left
	info.RemainText = licensing.FormatRemain(left)
}

// GetLicenseInfo 读取当前授权状态：从设置表取已保存的授权码，用内置公钥按当前时间重新校验。
// 每次打开授权页、每分钟轮询都会调用它，所以过期能被及时发现。
func (a *App) GetLicenseInfo() LicenseInfo {
	info := newLicenseInfo()
	info.Reason = "还未授权：把本机机器码发给授权方换取授权码，粘贴后点「验证」"
	// 先把当前自动弹窗计数带上（未授权 / 过期状态下的每个提前返回分支都保留它）
	info.PopupCount = a.licensePopupCount()

	machine, hw, herr := a.licenseMachine()
	info.HardwareNote = hw.Note
	if herr != nil {
		info.HardwareError = herr.Error()
		info.Reason = herr.Error()
		a.applyUnauthGate(&info, 0)
		return info
	}
	info.Machine = machine

	pub, err := a.licensePublicKey()
	if err != nil {
		info.Reason = "内置公钥读取失败：" + err.Error()
		a.applyUnauthGate(&info, 0)
		return info
	}

	code := ""
	if a.db != nil {
		code = strings.TrimSpace(a.getSetting(licenseSettingKey, ""))
	}
	if code == "" {
		a.applyUnauthGate(&info, 0)
		return info
	}

	now := time.Now()
	c := licensing.CheckExpiry(pub, code, licenseSoftwareID, machine, now)
	if !c.Valid {
		info.Reason = "已保存的授权码无效：" + c.Reason
		a.applyUnauthGate(&info, 0)
		return info
	}
	info.IssuedAt, info.IssuedText = c.IssuedAt, c.IssuedText
	info.Expiry, info.ExpiryText, info.Permanent = c.Expiry, c.ExpiryText, c.Permanent
	if c.Expired {
		info.Expired = true
		info.RemainSeconds = 0
		info.RemainText = "已过期 " + licensing.FormatRemain(-c.Remaining)
		info.Reason = "授权已过期：有效期到 " + c.ExpiryText + "，请重新授权"
		// 授权过期：本轮未授权计时从过期时刻重新开始
		a.applyUnauthGate(&info, c.Expiry)
		return info
	}
	info.Authorized = true
	info.Reason = ""
	// 授权有效：自动弹窗次数和未授权计时一起清零，下一次过期后重新开始
	if info.PopupCount != 0 || a.licenseUnauthSince() != 0 {
		a.resetLicenseGate()
	}
	info.PopupCount = 0
	info.Locked = false
	info.UnauthSeconds = 0
	info.LockRemainSeconds = 0
	if c.Permanent {
		info.RemainText = "永久有效"
	} else {
		info.RemainSeconds = c.Remaining
		info.RemainText = licensing.FormatRemain(c.Remaining)
	}
	return info
}

// VerifyLicense 「验证」按钮：用内置公钥校验用户粘贴的授权码。
// 通过（签名正确、软件标识是 yourfilesystem、机器码是本机、未过期）后保存授权码，下次启动自动认。
func (a *App) VerifyLicense(code string) LicenseInfo {
	info := newLicenseInfo()
	// 验证失败时保持当前锁定状态（超过 30 次 / 满 10 分钟不能因为输错一次就解锁）
	info.PopupCount = a.licensePopupCount()
	a.applyUnauthGate(&info, 0)
	code = strings.TrimSpace(code)
	if code == "" {
		info.Reason = "先把授权码粘贴进来"
		return info
	}

	machine, hw, herr := a.licenseMachine()
	info.HardwareNote = hw.Note
	if herr != nil {
		info.HardwareError = herr.Error()
		info.Reason = herr.Error()
		return info
	}
	info.Machine = machine

	pub, err := a.licensePublicKey()
	if err != nil {
		info.Reason = "内置公钥读取失败：" + err.Error()
		return info
	}

	now := time.Now()
	res := licensing.Verify(pub, code, licenseSoftwareID, machine, now)
	if !res.OK {
		info.Reason = res.Reason
		return info
	}
	fillAuthInfo(&info, res, now)
	// 授权成功：自动弹窗计数和未授权计时一起重置为 0（下一次过期重新开始）
	info.PopupCount = 0
	info.Locked = false
	info.UnauthSeconds = 0
	info.LockRemainSeconds = 0

	// 保存规范化后的授权码（去掉首尾空白）
	if a.db != nil {
		if err := a.setSetting(licenseSettingKey, code); err != nil {
			info.Warning = "验证通过，但授权码没能保存下来（下次启动要重新输入）：" + err.Error()
		}
	} else {
		info.Warning = "验证通过，但数据库不可用，授权码没能保存（重启后要重新输入）"
	}
	a.resetLicenseGate()
	return info
}

// licenseSelfServiceURL 自助授权入口网站：进入「软件工具授权」产品 →「演示环境」即可打开自助授权页面。
const licenseSelfServiceURL = "https://pdshow.cn"

// OpenSelfServiceLicense 授权页「前往自助授权」按钮：用系统默认浏览器打开自助授权入口网站。
// 用户可以自己在该网站进入「软件工具授权」→「演示环境」自助获取授权码，不需要再找授权方人工签发。
func (a *App) OpenSelfServiceLicense() (string, error) {
	if !shellOpen(licenseSelfServiceURL) {
		return "", errors.New("打不开浏览器，请手动访问 " + licenseSelfServiceURL)
	}
	return "已在浏览器打开 " + licenseSelfServiceURL + "，点击进入「软件工具授权」→「演示环境」即可打开自助授权页面", nil
}
