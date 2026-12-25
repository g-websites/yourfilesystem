package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"onlyforyou/auth/core"
	"onlyforyou/auth/keys/privkey"
)

// App 授权码生成工具的后端（暴露给前端调用的方法都在这个结构体上）。
type App struct {
	ctx       context.Context
	priv      ed25519.PrivateKey
	softwares []core.Software

	store    *Store // 历史记录库（SQLite）
	storeErr error  // 打开数据库失败的原因（不影响生成授权码，只影响记历史）
}

// NewApp 读内置私钥 + 软件列表（同目录有 softwares.json 就用它，否则用内置的），
// 并打开历史记录数据库（exe 同目录 license-history.db；环境变量 OFY_HISTORY_DB 可改路径）。
func NewApp() *App {
	priv, err := privkey.Key()
	if err != nil {
		panic("内置私钥读不出来（keys/privkey/private.pem）：" + err.Error())
	}
	a := &App{priv: priv, softwares: core.SoftwaresNearExe()}
	a.store, a.storeErr = OpenStore(defaultHistoryPath())
	return a
}

// Close 关闭历史记录数据库（正常退出或测试收尾用）。
func (a *App) Close() {
	if a.store != nil {
		_ = a.store.Close()
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// GetSoftwares 下拉框里的软件列表。
func (a *App) GetSoftwares() []core.Software {
	return a.softwares
}

// GenOptions 生成授权码的输入。
type GenOptions struct {
	SoftwareID string `json:"softwareId"`
	Days       int    `json:"days"`      // 有效期天数（Permanent 为 true 时忽略）
	Permanent  bool   `json:"permanent"` // 永久有效
	Machine    string `json:"machine"`   // 用户发来的机器码
	Expiry     int64  `json:"expiry"`    // 自定义到期时间（Unix 秒）；> 0 时按它算，不看 Days
	Note       string `json:"note"`      // 用户备注：只记进历史记录，不参与签名，也不进授权码
}

// GenResult 生成结果，顺带把解出来的几段给界面展示，方便核对。
type GenResult struct {
	ID           int64  `json:"id"` // 历史记录里的 id（保存失败时为 0）
	Code         string `json:"code"`
	SoftwareID   string `json:"softwareId"`
	SoftwareName string `json:"softwareName"`
	Machine      string `json:"machine"`
	Expiry       int64  `json:"expiry"`
	ExpiryText   string `json:"expiryText"`
	IssuedAt     int64  `json:"issuedAt"`
	IssuedText   string `json:"issuedText"`
	Days         int    `json:"days"`
	Permanent    bool   `json:"permanent"`
	Signature    string `json:"signature"` // 签名（base64）
	Note         string `json:"note"`      // 用户备注（原样回显）
	Warning      string `json:"warning"`   // 授权码生成成功但历史没存上时的提示
}

// Generate 用私钥签发授权码：base64(软件标识|签发时间戳|有效期时间戳|机器码|签名)。
// 签发时间戳就是此刻的 Unix 秒（精确到秒），签进授权码里，软件那边把它当「授权开始时间」。
func (a *App) Generate(opt GenOptions) (*GenResult, error) {
	sid := strings.ToLower(strings.TrimSpace(opt.SoftwareID))
	if sid == "" {
		return nil, errors.New("先选择软件")
	}
	known := false
	for _, s := range a.softwares {
		if s.ID == sid {
			known = true
			break
		}
	}
	if !known {
		return nil, errors.New("这个软件不在列表里：" + sid)
	}
	machine := core.NormalizeMachine(opt.Machine)
	if machine == "" {
		return nil, errors.New("先填机器码（用户发过来的 16 位机器码）")
	}
	if err := core.ValidateMachine(machine); err != nil {
		return nil, err
	}
	now := time.Now()
	var expiry int64
	days := opt.Days
	switch {
	case opt.Permanent:
		expiry = core.PermanentExpiry
		days = 0
	case opt.Expiry > 0:
		// 自定义到期时间：具体到年月日时分秒（前端按本地时间转成 Unix 秒传过来）
		if opt.Expiry <= now.Unix() {
			return nil, errors.New("自定义的到期时间要晚于现在")
		}
		if opt.Expiry > core.PermanentExpiry {
			return nil, errors.New("自定义的到期时间太远了（最晚 9999-12-31）")
		}
		expiry = opt.Expiry
	default:
		if opt.Days < 1 || opt.Days > 36500 {
			return nil, errors.New("有效期天数要在 1 到 36500 天之间")
		}
		expiry = now.Add(time.Duration(opt.Days) * 24 * time.Hour).Unix()
	}
	issuedAt := now.Unix()
	code, err := core.MakeLicense(a.priv, sid, issuedAt, expiry, machine)
	if err != nil {
		return nil, err
	}
	notice := strings.TrimSpace(opt.Note)
	res := &GenResult{
		Code:         code,
		SoftwareID:   sid,
		SoftwareName: core.SoftwareName(a.softwares, sid),
		Machine:      machine,
		Expiry:       expiry,
		ExpiryText:   core.ExpiryText(expiry),
		IssuedAt:     issuedAt,
		IssuedText:   core.FormatTS(issuedAt),
		Days:         days,
		Permanent:    opt.Permanent,
		Signature:    signatureOfCode(code),
		Note:         notice,
	}
	// 记入历史记录（SQLite）。备注只存库，不参与签名、不进授权码。
	item := HistoryItem{
		SoftwareID:   res.SoftwareID,
		SoftwareName: res.SoftwareName,
		IssuedAt:     res.IssuedAt,
		Expiry:       res.Expiry,
		Machine:      res.Machine,
		Code:         res.Code,
		Signature:    res.Signature,
		Note:         notice,
	}
	if a.store == nil {
		reason := "历史记录数据库没打开"
		if a.storeErr != nil {
			reason = a.storeErr.Error()
		}
		res.Warning = "授权码已生成，但没能记入历史记录：" + reason
		return res, nil
	}
	id, ierr := a.store.Add(item)
	if ierr != nil {
		res.Warning = "授权码已生成，但没能记入历史记录：" + ierr.Error()
		return res, nil
	}
	res.ID = id
	return res, nil
}

// ListHistory 查历史授权码记录（最新在最前）。keyword 为空查全部；
// 不为空时按 软件标识 / 软件名称 / 机器码 / 授权码 / 签名 / 用户备注 模糊匹配。
func (a *App) ListHistory(keyword string) ([]HistoryItem, error) {
	if a.store == nil {
		if a.storeErr != nil {
			return []HistoryItem{}, errors.New("历史记录数据库没打开：" + a.storeErr.Error())
		}
		return []HistoryItem{}, errors.New("历史记录数据库没打开")
	}
	return a.store.List(keyword, 500)
}

// CopyText 把文本放进系统剪贴板。
func (a *App) CopyText(text string) error {
	if a.ctx == nil {
		return errors.New("窗口还没准备好")
	}
	return runtime.ClipboardSetText(a.ctx, text)
}
