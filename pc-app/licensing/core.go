// Package core 授权码的生成、解析与校验，用的是 Ed25519 非对称签名。
//
// 约定（全项目统一，别改字段顺序）：
//
//		授权码 = base64( 软件标识 | 签发时间戳 | 有效期时间戳 | 机器码 | 签名 )
//
//	  - 软件标识：小写英文/数字，比如 onlyforyou
//	  - 签发时间戳：授权码生成那一刻的 Unix 秒（十进制数字），也就是这份授权的「授权开始时间」，由私钥签名保护
//	  - 有效期时间戳：到期时刻的 Unix 秒（十进制数字）；「永久」记为 PermanentExpiry
//	  - 机器码：XXXX-XXXX-XXXX-XXXX（16 位，由主板序列号 + 硬盘序列号 + 软件标识算出；
//	    序列号读不到时用空字符串占位参与计算，不报错）
//	  - 签名：Ed25519 签名（64 字节原始字节，直接接在第四个 | 后面），
//	    被签名的原文是前面四段：软件标识|签发时间戳|有效期时间戳|机器码
//
// 旧版四段格式 base64(软件标识|有效期时间戳|机器码|签名) 已停用，不再认。
package licensing

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Software 一个可以授权的软件。
type Software struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DefaultSoftwares 内置的软件列表（授权码生成工具的下拉框用）。
// 生成工具所在目录放了 softwares.json 时，会用那份覆盖这份。
var DefaultSoftwares = []Software{
	{ID: "yourfilesystem", Name: "只为你管理"},
	{ID: "onlyforyou", Name: "只为你管理（旧标识）"},
	{ID: "goplayer", Name: "goPlayer 播放器"},
	{ID: "demo", Name: "演示软件"},
}

// SoftwareName 按标识找软件名，找不到就原样返回标识。
func SoftwareName(list []Software, id string) string {
	for _, s := range list {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}

// LoadSoftwares 读软件列表：exeDir 下的 softwares.json（[{"id":"xxx","name":"某某软件"}]）
// 存在且格式对就用它，否则用内置的 DefaultSoftwares。
func LoadSoftwares(exeDir string) []Software {
	if exeDir != "" {
		if data, err := os.ReadFile(filepath.Join(exeDir, "softwares.json")); err == nil {
			var list []Software
			if json.Unmarshal(data, &list) == nil {
				out := make([]Software, 0, len(list))
				for _, s := range list {
					id := strings.ToLower(strings.TrimSpace(s.ID))
					if id == "" || strings.ContainsAny(id, "|/\\ \t\n") {
						continue
					}
					name := strings.TrimSpace(s.Name)
					if name == "" {
						name = id
					}
					out = append(out, Software{ID: id, Name: name})
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}
	return DefaultSoftwares
}

// SoftwaresNearExe 按 exe 所在目录读软件列表（两个工具共用同一份判断）。
func SoftwaresNearExe() []Software {
	exe, err := os.Executable()
	if err != nil {
		return DefaultSoftwares
	}
	return LoadSoftwares(filepath.Dir(exe))
}

// PermanentExpiry 「永久有效」在授权码里记的时间戳：9999-12-31 23:59:59 UTC。
// 验签时到期时间 >= 这个值就当作不过期，界面显示「永久有效」。
const PermanentExpiry int64 = 253402300799

// IsPermanent 是不是「永久」。
func IsPermanent(expiry int64) bool {
	return expiry >= PermanentExpiry
}

// FormatTS Unix 秒 → 本地时间文本（精确到秒）。
func FormatTS(sec int64) string {
	if IsPermanent(sec) {
		return "永久有效"
	}
	return time.Unix(sec, 0).Format("2006-01-02 15:04:05")
}

// ExpiryText 到期时间的展示文案。
func ExpiryText(expiry int64) string {
	if IsPermanent(expiry) {
		return "永久有效"
	}
	return FormatTS(expiry)
}

// ---------- 机器码 ----------

// 机器码字母表：去掉了容易看混的 I、O、0、1，剩下 32 个字符（正好 5 bit 一个）。
const machineAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NormalizeMachine 把机器码整理成标准写法：大写、去掉各种分隔符、每 4 位用 - 连起来。
// 这样用户从聊天工具里粘过来带空格、小写、没横线，都能认。
func NormalizeMachine(s string) string {
	b := strings.ToUpper(strings.TrimSpace(s))
	b = strings.NewReplacer("-", "", "–", "", "—", "", " ", "", "\t", "", "\n", "", "\r", "", "_", "").Replace(b)
	var out strings.Builder
	for i, c := range b {
		if i > 0 && i%4 == 0 {
			out.WriteByte('-')
		}
		out.WriteRune(c)
	}
	return out.String()
}

// ValidateMachine 检查机器码是不是合法的 XXXX-XXXX-XXXX-XXXX（16 位，字母都在字母表里）。
// 传进来的应该是 NormalizeMachine 之后的写法。
func ValidateMachine(m string) error {
	plain := strings.ReplaceAll(m, "-", "")
	if len(plain) != 16 {
		return fmt.Errorf("机器码应该是 XXXX-XXXX-XXXX-XXXX 这样的 16 位，现在是 %d 位", len(plain))
	}
	for _, c := range plain {
		if !strings.ContainsRune(machineAlphabet, c) {
			return fmt.Errorf("机器码里有不认识的字符「%c」（机器码只会出现大写字母和 2-9，没有 I、O、0、1）", c)
		}
	}
	return nil
}

// normPart 硬件序列号归一化：去首尾空白、连续空白压成一个、转大写。
func normPart(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), " "))
}

// MachineCode 根据「主板序列号 + 硬盘序列号 + 软件标识」算机器码。
// 同样三个输入永远得到同一个机器码；换了硬盘、主板，或者把授权给另一个软件，机器码都会变。
// 序列号读不到时调用方传空字符串参与计算（不报错，这类机器共享同一个机器码）。
func MachineCode(mainboard, disk, softwareID string) string {
	key := "OFY-MACHINE-V1|" + normPart(mainboard) + "|" + normPart(disk) + "|" + strings.ToLower(strings.TrimSpace(softwareID))
	sum := sha256.Sum256([]byte(key))
	// 取前 10 个字节 = 80 bit = 16 个 5 bit 字符
	out := make([]byte, 0, 16)
	var buf uint32
	bits := 0
	for _, by := range sum[:10] {
		buf = buf<<8 | uint32(by)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out = append(out, machineAlphabet[(buf>>uint(bits))&31])
		}
	}
	var sb strings.Builder
	for i, c := range out {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(c)
	}
	return sb.String()
}

// ---------- 授权码 ----------

// License 解析后的授权码。
type License struct {
	SoftwareID string
	IssuedAt   int64 // 签发时间（Unix 秒），作为授权开始时间
	Expiry     int64
	Machine    string
	Signature  []byte
	Raw        []byte
}

// minIssuedAt 签发时间戳的合理下限：2000-01-01 00:00:00 UTC。
// 比这还早的当作格式不对（防止手改出来的 1、123 之类混过去）。
const minIssuedAt int64 = 946684800

// SigningMessage 被签名 / 验签的原文：软件标识|签发时间戳|有效期时间戳|机器码（不含签名本身）。
func SigningMessage(softwareID string, issuedAt, expiry int64, machine string) string {
	return softwareID + "|" + strconv.FormatInt(issuedAt, 10) + "|" + strconv.FormatInt(expiry, 10) + "|" + machine
}

// MakeLicense 用私钥签发授权码：base64(软件标识|签发时间戳|有效期时间戳|机器码|签名)。
// issuedAt 是签发时间（Unix 秒），签发时间戳和有效期时间戳都在签名范围内，改不了。
func MakeLicense(priv ed25519.PrivateKey, softwareID string, issuedAt, expiry int64, machine string) (string, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", errors.New("私钥不对，没法签名")
	}
	softwareID = strings.ToLower(strings.TrimSpace(softwareID))
	if softwareID == "" {
		return "", errors.New("软件标识不能为空")
	}
	if strings.ContainsAny(softwareID, "|/\\ \t\n") {
		return "", errors.New("软件标识里不能有空格、斜线或竖线")
	}
	if issuedAt < minIssuedAt || issuedAt > PermanentExpiry {
		return "", errors.New("签发时间戳不对")
	}
	if expiry <= 0 || expiry > PermanentExpiry {
		return "", errors.New("有效期时间戳不对")
	}
	if expiry < issuedAt {
		return "", errors.New("有效期时间戳不能早于签发时间戳")
	}
	machine = NormalizeMachine(machine)
	if err := ValidateMachine(machine); err != nil {
		return "", err
	}
	msg := SigningMessage(softwareID, issuedAt, expiry, machine)
	sig := ed25519.Sign(priv, []byte(msg))
	raw := make([]byte, 0, len(msg)+1+len(sig))
	raw = append(raw, msg...)
	raw = append(raw, '|')
	raw = append(raw, sig...)
	return base64.StdEncoding.EncodeToString(raw), nil
}

// ParseLicense 把授权码解回五段。只做格式检查，不验签。
func ParseLicense(code string) (*License, error) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, strings.TrimSpace(code))
	if clean == "" {
		return nil, errors.New("授权码是空的")
	}
	raw, err := base64.StdEncoding.DecodeString(clean)
	if err != nil {
		// 容忍少了结尾 = 的写法
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(clean, "="))
	}
	if err != nil {
		return nil, errors.New("授权码不是合法的 base64，看看是不是复制漏了字符")
	}
	// 先认一下旧版四段格式 base64(软件标识|有效期时间戳|机器码|签名)：
	// 前面 3 个 | 之后剩下的正好是 64 字节签名就是旧版（新版第四段至少是「有效期数字|机器码|签名」，远长于 64 字节）。
	// 必须在按 5 段切之前判断：签名是二进制，里面可能碰巧有 '|' 字节，直接按 5 段切会被带偏。
	if legacy := bytes.SplitN(raw, []byte("|"), 4); len(legacy) == 4 && len(legacy[3]) == ed25519.SignatureSize {
		return nil, errors.New("旧版四段授权码已经停用，请用新版重新生成（新格式：base64(软件标识|签发时间戳|有效期时间戳|机器码|签名)）")
	}
	parts := bytes.SplitN(raw, []byte("|"), 5)
	if len(parts) != 5 {
		return nil, errors.New("授权码内容不完整，应该是 base64(软件标识|签发时间戳|有效期时间戳|机器码|签名) 五段")
	}
	lic := &License{Raw: raw}
	lic.SoftwareID = strings.ToLower(strings.TrimSpace(string(parts[0])))
	if lic.SoftwareID == "" {
		return nil, errors.New("授权码里没有软件标识")
	}
	issued, err := strconv.ParseInt(string(parts[1]), 10, 64)
	if err != nil || issued < minIssuedAt || issued > PermanentExpiry {
		return nil, errors.New("授权码里的签发时间戳不对")
	}
	lic.IssuedAt = issued
	exp, err := strconv.ParseInt(string(parts[2]), 10, 64)
	if err != nil || exp <= 0 || exp > PermanentExpiry {
		return nil, errors.New("授权码里的有效期时间戳不对")
	}
	if exp < issued {
		return nil, errors.New("授权码里的有效期时间戳早于签发时间戳")
	}
	lic.Expiry = exp
	lic.Machine = NormalizeMachine(string(parts[3]))
	if lic.Machine == "" {
		return nil, errors.New("授权码里没有机器码")
	}
	lic.Signature = append([]byte(nil), parts[4]...)
	if len(lic.Signature) != ed25519.SignatureSize {
		return nil, fmt.Errorf("授权码里的签名长度不对（应该是 %d 字节，实际 %d 字节）", ed25519.SignatureSize, len(lic.Signature))
	}
	return lic, nil
}

// VerifyResult 验签结果。失败时 Reason 是给人看的原因。
type VerifyResult struct {
	OK         bool   `json:"ok"`
	Reason     string `json:"reason"`
	SoftwareID string `json:"softwareId"`
	Machine    string `json:"machine"` // 授权码里带的机器码
	IssuedAt   int64  `json:"issuedAt"`
	IssuedText string `json:"issuedText"` // 签发时间文本，就是「授权开始时间」
	Expiry     int64  `json:"expiry"`
	ExpiryText string `json:"expiryText"`
	Permanent  bool   `json:"permanent"`
}

// ExpiryCheck 「授权码是真的吗 + 到没到期」的检测结果（「检测是否已过期」用）。
type ExpiryCheck struct {
	Valid      bool   `json:"valid"`   // 授权码是真的：签名对、软件标识对、机器码就是本机
	Expired    bool   `json:"expired"` // 已过期（只有 Valid 为 true 时才有意义）
	Reason     string `json:"reason"`  // Valid 为 false 时的原因
	SoftwareID string `json:"softwareId"`
	Machine    string `json:"machine"` // 授权码里带的机器码
	IssuedAt   int64  `json:"issuedAt"`
	IssuedText string `json:"issuedText"`
	Expiry     int64  `json:"expiry"`
	ExpiryText string `json:"expiryText"`
	Permanent  bool   `json:"permanent"`
	Remaining  int64  `json:"remaining"` // 还剩多少秒：未过期 > 0；永久为 0；已过期为负数（过期了多久）
}

// CheckExpiry 只查「授权码是不是真的」和「当前时间有没有超过有效期」。
// 前面三项（签名 / 软件标识 / 机器码）有一项不过就谈不上过期不过期，Valid=false 并给出原因。
func CheckExpiry(pub ed25519.PublicKey, code, softwareID, machine string, now time.Time) ExpiryCheck {
	if len(pub) != ed25519.PublicKeySize {
		return ExpiryCheck{Reason: "公钥不对，没法校验"}
	}
	lic, err := ParseLicense(code)
	if err != nil {
		return ExpiryCheck{Reason: err.Error()}
	}
	res := ExpiryCheck{
		SoftwareID: lic.SoftwareID,
		Machine:    lic.Machine,
		IssuedAt:   lic.IssuedAt,
		IssuedText: FormatTS(lic.IssuedAt),
		Expiry:     lic.Expiry,
		ExpiryText: ExpiryText(lic.Expiry),
		Permanent:  IsPermanent(lic.Expiry),
	}
	msg := SigningMessage(lic.SoftwareID, lic.IssuedAt, lic.Expiry, lic.Machine)
	if !ed25519.Verify(pub, []byte(msg), lic.Signature) {
		res.Reason = "签名校验没通过：授权码被改过，或者不是用配套的私钥签发的"
		return res
	}
	sid := strings.ToLower(strings.TrimSpace(softwareID))
	if lic.SoftwareID != sid {
		res.Reason = fmt.Sprintf("这个授权码是给「%s」的，当前软件的标识是「%s」，对不上", lic.SoftwareID, sid)
		return res
	}
	if lic.Machine != NormalizeMachine(machine) {
		res.Reason = "这个授权码是给另一台电脑的：里面的机器码和本机算出来的对不上"
		return res
	}
	res.Valid = true
	if res.Permanent {
		return res
	}
	res.Remaining = lic.Expiry - now.Unix()
	res.Expired = res.Remaining < 0
	return res
}

// Verify 用公钥验一份授权码：
// ① 能解开、格式对 ② 签名对得上 ③ 软件标识一致 ④ 机器码就是本机 ⑤ 还没过期。
// machine 传本机（按当前软件标识）算出来的机器码。
func Verify(pub ed25519.PublicKey, code, softwareID, machine string, now time.Time) VerifyResult {
	c := CheckExpiry(pub, code, softwareID, machine, now)
	res := VerifyResult{
		SoftwareID: c.SoftwareID,
		Machine:    c.Machine,
		IssuedAt:   c.IssuedAt,
		IssuedText: c.IssuedText,
		Expiry:     c.Expiry,
		ExpiryText: c.ExpiryText,
		Permanent:  c.Permanent,
	}
	if !c.Valid {
		res.Reason = c.Reason
		return res
	}
	if c.Expired {
		res.Reason = "授权已过期：有效期到 " + c.ExpiryText
		return res
	}
	res.OK = true
	return res
}

// yearSeconds 格式化剩余时间时按 365 天 = 1 年。
const yearSeconds int64 = 365 * 86400

// FormatRemain 把剩余秒数格式化成「X 年 X 天 X 小时 X 分钟 X 秒」：
// 从最大的非零单位开始，后面的单位都写出来（比如 30 天整 →「30 天 0 小时 0 分钟 0 秒」）；
// 全是 0 显示「0 秒」。按 365 天 = 1 年算。负数按绝对值算。
func FormatRemain(sec int64) string {
	if sec < 0 {
		sec = -sec
	}
	y := sec / yearSeconds
	d := (sec % yearSeconds) / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case y > 0:
		return fmt.Sprintf("%d 年 %d 天 %d 小时 %d 分钟 %d 秒", y, d, h, m, s)
	case d > 0:
		return fmt.Sprintf("%d 天 %d 小时 %d 分钟 %d 秒", d, h, m, s)
	case h > 0:
		return fmt.Sprintf("%d 小时 %d 分钟 %d 秒", h, m, s)
	case m > 0:
		return fmt.Sprintf("%d 分钟 %d 秒", m, s)
	default:
		return fmt.Sprintf("%d 秒", s)
	}
}

// HumanDuration 把秒数说成人话，比如「29 天 23 小时 12 分」「2 小时 5 分 30 秒」「45 秒」。
// 最多说到三个单位（天 / 小时 / 分），再小就到秒。
func HumanDuration(sec int64) string {
	if sec < 0 {
		sec = -sec
	}
	if sec < 1 {
		return "不到 1 秒"
	}
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	switch {
	case d > 0:
		if h > 0 {
			return fmt.Sprintf("%d 天 %d 小时 %d 分", d, h, m)
		}
		if m > 0 {
			return fmt.Sprintf("%d 天 %d 分", d, m)
		}
		return fmt.Sprintf("%d 天", d)
	case h > 0:
		if m > 0 {
			return fmt.Sprintf("%d 小时 %d 分 %d 秒", h, m, s)
		}
		return fmt.Sprintf("%d 小时 %d 秒", h, s)
	case m > 0:
		return fmt.Sprintf("%d 分 %d 秒", m, s)
	default:
		return fmt.Sprintf("%d 秒", s)
	}
}

// ---------- 密钥 ----------

// NewKeyPair 生成一对新的 Ed25519 密钥。
func NewKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(nil)
}

// MarshalPrivateKeyPEM 私钥 → PKCS#8 PEM。
func MarshalPrivateKeyPEM(priv ed25519.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

// MarshalPublicKeyPEM 公钥 → PKIX PEM。
func MarshalPublicKeyPEM(pub ed25519.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), nil
}

// ParsePrivateKeyPEM PEM → Ed25519 私钥。
func ParsePrivateKeyPEM(data []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("私钥文件不是 PEM 格式")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("私钥解析失败：%w", err)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("这不是 Ed25519 私钥")
	}
	return priv, nil
}

// ParsePublicKeyPEM PEM → Ed25519 公钥。
func ParsePublicKeyPEM(data []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("公钥文件不是 PEM 格式")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("公钥解析失败：%w", err)
	}
	pub, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("这不是 Ed25519 公钥")
	}
	return pub, nil
}
