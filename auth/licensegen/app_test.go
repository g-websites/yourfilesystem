package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"onlyforyou/auth/core"
	"onlyforyou/auth/keys/pubkey"
)

// newTestApp 每个测试用独立的临时 SQLite 文件当历史记录库，不碰真实数据。
func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("OFY_HISTORY_DB", filepath.Join(t.TempDir(), "license-history.db"))
	a := NewApp()
	t.Cleanup(a.Close)
	return a
}

// 生成工具签出来的授权码，拿「软件授权工具」里内置的公钥能验过（两边是同一对钥匙）。
func TestGenerateSignedWithEmbeddedPrivateKey(t *testing.T) {
	a := newTestApp(t)
	if len(a.GetSoftwares()) == 0 {
		t.Fatal("软件列表不该是空的")
	}
	machine := core.MachineCode("MB-TEST", "DISK-TEST", "onlyforyou")
	res, err := a.Generate(GenOptions{SoftwareID: "onlyforyou", Days: 30, Machine: machine})
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	if res.SoftwareID != "onlyforyou" || res.SoftwareName != "只为你管理（旧标识）" || res.Machine != machine {
		t.Fatalf("结果字段不对：%+v", res)
	}
	if res.ID <= 0 || res.Warning != "" {
		t.Fatalf("生成后应写入历史记录：%+v", res)
	}
	if res.Permanent || res.ExpiryText == "" || res.IssuedText == "" {
		t.Fatalf("时间字段不对：%+v", res)
	}
	// 到期时间应该在 30 天左右
	delta := res.Expiry - time.Now().Unix()
	if delta < 29*86400 || delta > 31*86400 {
		t.Fatalf("30 天的有效期算出来不对：%d 秒", delta)
	}
	// 授权码 = base64(软件标识|签发时间戳|有效期时间戳|机器码|签名)
	lic, err := core.ParseLicense(res.Code)
	if err != nil {
		t.Fatalf("授权码解析失败：%v", err)
	}
	if lic.SoftwareID != "onlyforyou" || lic.Expiry != res.Expiry || lic.Machine != machine {
		t.Fatalf("授权码内容不对：%+v", lic)
	}
	// 签发时间戳签进了授权码里，就是结果里展示的「签发时间」
	if lic.IssuedAt != res.IssuedAt || lic.IssuedAt < time.Now().Unix()-10 || lic.IssuedAt > time.Now().Unix()+10 {
		t.Fatalf("授权码里的签发时间不对：码里 %d，结果里 %d", lic.IssuedAt, res.IssuedAt)
	}
	// 公钥（软件授权工具里内置的那把）验签通过
	pub, err := pubkey.Key()
	if err != nil {
		t.Fatal(err)
	}
	if vr := core.Verify(pub, res.Code, "onlyforyou", machine, time.Now()); !vr.OK {
		t.Fatalf("用内置公钥验不过：%s", vr.Reason)
	}
}

// 自定义到期时间：传绝对时间戳（精确到秒），签出来的授权码有效期就是那一秒
func TestGenerateCustomExpiry(t *testing.T) {
	a := newTestApp(t)
	machine := core.MachineCode("MB-TEST", "DISK-TEST", "demo")
	want := time.Date(2027, 3, 8, 9, 30, 45, 0, time.Local)
	res, err := a.Generate(GenOptions{SoftwareID: "demo", Expiry: want.Unix(), Machine: machine})
	if err != nil {
		t.Fatalf("自定义到期时间生成失败：%v", err)
	}
	if res.Expiry != want.Unix() || res.Permanent {
		t.Fatalf("到期时间没按自定义的来：%+v（想要 %d）", res, want.Unix())
	}
	if res.ExpiryText != "2027-03-08 09:30:45" {
		t.Fatalf("到期时间文本不对：%q", res.ExpiryText)
	}
	lic, err := core.ParseLicense(res.Code)
	if err != nil || lic.Expiry != want.Unix() {
		t.Fatalf("授权码里的时间戳不对：%+v %v", lic, err)
	}

	// 过去的时刻不让签
	if _, err := a.Generate(GenOptions{SoftwareID: "demo", Expiry: time.Now().Add(-time.Minute).Unix(), Machine: machine}); err == nil || !strings.Contains(err.Error(), "晚于现在") {
		t.Fatalf("过去的到期时间应该报错：%v", err)
	}
	// 太远的（超过 9999-12-31）也不让签
	if _, err := a.Generate(GenOptions{SoftwareID: "demo", Expiry: core.PermanentExpiry + 1, Machine: machine}); err == nil {
		t.Fatal("超过 9999-12-31 的到期时间应该报错")
	}
}

func TestGeneratePermanentAndErrors(t *testing.T) {
	a := newTestApp(t)
	machine := core.MachineCode("MB-TEST", "DISK-TEST", "demo")
	res, err := a.Generate(GenOptions{SoftwareID: "demo", Permanent: true, Machine: machine})
	if err != nil {
		t.Fatalf("永久授权生成失败：%v", err)
	}
	if !res.Permanent || res.Expiry != core.PermanentExpiry || res.ExpiryText != "永久有效" {
		t.Fatalf("永久授权字段不对：%+v", res)
	}

	bad := []GenOptions{
		{SoftwareID: "", Days: 30, Machine: machine},                   // 没选软件
		{SoftwareID: "not-exist", Days: 30, Machine: machine},          // 不在列表里
		{SoftwareID: "demo", Days: 30, Machine: ""},                    // 没填机器码
		{SoftwareID: "demo", Days: 30, Machine: "ABCD-EFGH"},           // 机器码不完整
		{SoftwareID: "demo", Days: 30, Machine: "ABCD-EFGH-IKLM-NPQR"}, // 含字母表外的 I
		{SoftwareID: "demo", Days: 0, Machine: machine},                // 0 天
		{SoftwareID: "demo", Days: 40000, Machine: machine},            // 太长
	}
	for i, opt := range bad {
		if _, err := a.Generate(opt); err == nil {
			t.Fatalf("第 %d 种非法输入应该报错：%+v", i+1, opt)
		}
	}

	// 机器码小写、带空格，软件标识带大写，都能签；签出来统一成标准写法
	res2, err := a.Generate(GenOptions{SoftwareID: "OnlyForYou", Days: 1, Machine: " " + strings.ToLower(machine) + " "})
	if err != nil {
		t.Fatalf("小写 / 带空格的输入应该也能签：%v", err)
	}
	if res2.SoftwareID != "onlyforyou" || res2.Machine != machine {
		t.Fatalf("没整理成标准写法：%+v", res2)
	}
}
