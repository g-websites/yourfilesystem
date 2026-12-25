package main

import (
	"context"
	"crypto/ed25519"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"onlyforyou/auth/core"
	"onlyforyou/auth/keys/pubkey"
)

// App 软件授权工具（模拟一个要授权的软件）的后端。
type App struct {
	ctx       context.Context
	pub       ed25519.PublicKey
	softwares []core.Software

	// 本机硬件序列号只读一次，读一次要 ~1 秒（起 PowerShell 查 WMI），缓存起来
	hwOnce sync.Once
	hw     core.HardwareSerials
	hwErr  error
}

// NewApp 读内置公钥（只用来验签，签不出新授权码）+ 软件列表（用来把标识翻成名字）。
func NewApp() *App {
	pub, err := pubkey.Key()
	if err != nil {
		panic("内置公钥读不出来（keys/pubkey/public.pem）：" + err.Error())
	}
	return &App{pub: pub, softwares: core.SoftwaresNearExe()}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// hardware 读本机硬件序列号（第一次调用时读，之后用缓存）。
func (a *App) hardware() (core.HardwareSerials, error) {
	a.hwOnce.Do(func() {
		a.hw, a.hwErr = core.ReadHardwareSerials()
	})
	return a.hw, a.hwErr
}

// MachineInfo 本机的硬件信息 + 按软件标识算出来的机器码。
type MachineInfo struct {
	SoftwareID string `json:"softwareId"`
	Mainboard  string `json:"mainboard"`
	Disk       string `json:"disk"`
	Machine    string `json:"machine"`
	Note       string `json:"note"`
	Error      string `json:"error"`
}

// GetMachineInfo 输入软件标识后自动算本机机器码：
// 机器码 = f(主板序列号, 硬盘序列号, 软件标识)。
// 软件标识为空时不报错，只返回硬件信息、机器码留空。
func (a *App) GetMachineInfo(softwareID string) MachineInfo {
	sid := strings.ToLower(strings.TrimSpace(softwareID))
	info := MachineInfo{SoftwareID: sid}
	hw, err := a.hardware()
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Mainboard = hw.Mainboard
	info.Disk = hw.Disk
	info.Note = hw.Note
	if sid != "" {
		info.Machine = core.MachineCode(hw.Mainboard, hw.Disk, sid)
	}
	return info
}

// VerifyOut 提交授权码验证后的结果。
type VerifyOut struct {
	OK            bool   `json:"ok"`
	Reason        string `json:"reason"`
	SoftwareID    string `json:"softwareId"`
	SoftwareName  string `json:"softwareName"`
	Machine       string `json:"machine"` // 本机机器码
	StartAt       int64  `json:"startAt"` // 授权开始时间：授权码里的签发时间戳（由私钥签名保护）
	StartText     string `json:"startText"`
	Expiry        int64  `json:"expiry"`
	ExpiryText    string `json:"expiryText"`
	Permanent     bool   `json:"permanent"`
	RemainSeconds int64  `json:"remainSeconds"` // 剩余秒数：验证那一刻算的（永久为 0）
	RemainText    string `json:"remainText"`    // 剩余时间文案：X 年 X 天 X 小时 X 分钟 X 秒；永久为「永久有效」
}

// Verify 提交验证：用公钥验授权码，再核对软件标识、机器码、有效期。
// 通过后「授权开始时间」直接取授权码里解出来的签发时间戳（不依赖本机记录，换台电脑验也是同一个时间）。
func (a *App) Verify(softwareID, code string) *VerifyOut {
	sid := strings.ToLower(strings.TrimSpace(softwareID))
	out := &VerifyOut{SoftwareID: sid}
	if sid == "" {
		out.Reason = "先在上面填软件标识"
		return out
	}
	if strings.TrimSpace(code) == "" {
		out.Reason = "先粘贴授权码，再点提交验证"
		return out
	}
	hw, err := a.hardware()
	if err != nil {
		out.Reason = err.Error()
		return out
	}
	machine := core.MachineCode(hw.Mainboard, hw.Disk, sid)
	out.Machine = machine

	now := time.Now()
	res := core.Verify(a.pub, code, sid, machine, now)
	out.OK = res.OK
	out.Reason = res.Reason
	out.SoftwareName = core.SoftwareName(a.softwares, sid)
	if !res.OK {
		return out
	}
	out.StartAt = res.IssuedAt
	out.StartText = res.IssuedText
	out.Expiry = res.Expiry
	out.ExpiryText = res.ExpiryText
	out.Permanent = res.Permanent
	if res.Permanent {
		out.RemainText = "永久有效"
	} else {
		left := res.Expiry - now.Unix()
		if left < 0 {
			left = 0
		}
		out.RemainSeconds = left
		out.RemainText = core.FormatRemain(left)
	}
	return out
}

// ExpiryCheckOut 「检测是否已过期」的结果。
type ExpiryCheckOut struct {
	Valid         bool   `json:"valid"`   // 授权码是真的、是给这个软件、是给这台电脑的（签名 / 绑定都没问题）
	Expired       bool   `json:"expired"` // 已过期
	Reason        string `json:"reason"`  // Valid=false 时不能检测的原因
	SoftwareID    string `json:"softwareId"`
	SoftwareName  string `json:"softwareName"`
	Machine       string `json:"machine"`
	IssuedAt      int64  `json:"issuedAt"`
	IssuedText    string `json:"issuedText"` // 签发时间（授权开始时间）
	Expiry        int64  `json:"expiry"`
	ExpiryText    string `json:"expiryText"`
	Permanent     bool   `json:"permanent"`
	RemainSeconds int64  `json:"remainSeconds"` // 还没过期时：还剩多少秒（永久为 0）
	RemainText    string `json:"remainText"`    // 剩余时间文案：未过期「X 年 X 天 X 小时 X 分钟 X 秒」；永久「永久有效」；已过期「已过期 X 天 X 小时 X 分钟 X 秒」
	SinceSeconds  int64  `json:"sinceSeconds"`  // 已过期时：已经过期多少秒
	Message       string `json:"message"`       // 直接给人看的一句话
}

// CheckExpiry 检测授权是否已过期：先确认授权码本身是真的（签名 / 软件标识 / 本机机器码都对），
// 再拿当前时间和有效期截止时间比。不管之前有没有点过「提交验证」都能检测。
func (a *App) CheckExpiry(softwareID, code string) *ExpiryCheckOut {
	sid := strings.ToLower(strings.TrimSpace(softwareID))
	out := &ExpiryCheckOut{SoftwareID: sid}
	if sid == "" {
		out.Reason = "先在上面填软件标识"
		return out
	}
	if strings.TrimSpace(code) == "" {
		out.Reason = "先把授权码粘贴进来"
		return out
	}
	hw, err := a.hardware()
	if err != nil {
		out.Reason = err.Error()
		return out
	}
	machine := core.MachineCode(hw.Mainboard, hw.Disk, sid)
	out.Machine = machine
	out.SoftwareName = core.SoftwareName(a.softwares, sid)

	c := core.CheckExpiry(a.pub, code, sid, machine, time.Now())
	out.Valid = c.Valid
	out.Reason = c.Reason
	if !c.Valid {
		return out
	}
	out.IssuedAt = c.IssuedAt
	out.IssuedText = c.IssuedText
	out.Expiry = c.Expiry
	out.ExpiryText = c.ExpiryText
	out.Permanent = c.Permanent
	switch {
	case c.Permanent:
		out.RemainText = "永久有效"
		out.Message = "授权未过期：永久有效"
	case c.Expired:
		out.Expired = true
		out.SinceSeconds = -c.Remaining
		out.RemainText = "已过期 " + core.FormatRemain(out.SinceSeconds)
		out.Message = "授权已过期：有效期到 " + c.ExpiryText + "，已经过期 " + core.HumanDuration(out.SinceSeconds)
	default:
		out.RemainSeconds = c.Remaining
		out.RemainText = core.FormatRemain(out.RemainSeconds)
		out.Message = "授权未过期：有效期到 " + c.ExpiryText + "，还剩 " + core.HumanDuration(out.RemainSeconds)
	}
	return out
}

// CopyText 把文本放进系统剪贴板。
func (a *App) CopyText(text string) error {
	if a.ctx == nil {
		return nil
	}
	return runtime.ClipboardSetText(a.ctx, text)
}

// KeyFingerprint 内置公钥的指纹，界面底部显示，方便核对用的是哪把钥匙。
func (a *App) KeyFingerprint() string {
	return pubkey.Fingerprint()
}
