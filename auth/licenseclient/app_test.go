package main

import (
	"strings"
	"testing"
	"time"

	"onlyforyou/auth/core"
	"onlyforyou/auth/keys/privkey"
)

// 走一遍真实流程：本机硬件 → 机器码 → 生成工具私钥签发 → 本工具用内置公钥验证。
func TestVerifyOnThisMachine(t *testing.T) {
	a := NewApp()
	info := a.GetMachineInfo("onlyforyou")
	if info.Error != "" {
		t.Skip("这台机器读不到硬件序列号，跳过：" + info.Error)
	}
	if info.Machine == "" || info.Mainboard == "" || info.Disk == "" {
		t.Fatalf("机器码 / 硬件信息不该为空：%+v", info)
	}
	// 同样的软件标识再问一次，机器码稳定不变；换一个软件标识就变
	if again := a.GetMachineInfo(" OnlyForYou "); again.Machine != info.Machine {
		t.Fatalf("机器码不稳定：%q vs %q", again.Machine, info.Machine)
	}
	if other := a.GetMachineInfo("demo"); other.Machine == info.Machine {
		t.Fatal("换了软件标识机器码应该变")
	}
	// 没填软件标识时只给硬件信息，不强算机器码
	if empty := a.GetMachineInfo("  "); empty.Machine != "" || empty.Mainboard == "" {
		t.Fatalf("空软件标识不该算机器码：%+v", empty)
	}

	priv, err := privkey.Key()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	issued := now.Unix() - 120 // 两分钟前签发：故意和「现在」错开，证明授权开始时间取自授权码而不是验证时刻
	expiry := now.Add(2 * 24 * time.Hour).Unix()
	code, err := core.MakeLicense(priv, "onlyforyou", issued, expiry, info.Machine)
	if err != nil {
		t.Fatal(err)
	}

	out := a.Verify("onlyforyou", code)
	if !out.OK {
		t.Fatalf("应该验证通过，却失败：%s", out.Reason)
	}
	if out.SoftwareName != "只为你管理（旧标识）" || out.Machine != info.Machine {
		t.Fatalf("结果字段不对：%+v", out)
	}
	if out.StartText == "" || out.ExpiryText == "" {
		t.Fatalf("开始 / 截止时间不该为空：%+v", out)
	}
	// 授权开始时间 = 授权码解析出来的签发时间
	if out.StartAt != issued || out.StartText != core.FormatTS(issued) {
		t.Fatalf("授权开始时间应该是授权码里的签发时间 %d（%s），实际 %d（%s）", issued, core.FormatTS(issued), out.StartAt, out.StartText)
	}
	if out.Expiry != expiry || out.Permanent {
		t.Fatalf("到期时间不对：%+v", out)
	}
	// 剩余时间：约 2 天，秒数按验证那一刻算，文案是「X 年 X 天 X 小时 X 分钟 X 秒」
	if out.RemainSeconds < 2*86400-10 || out.RemainSeconds > 2*86400 {
		t.Fatalf("剩余秒数不对：%d", out.RemainSeconds)
	}
	if out.RemainText != core.FormatRemain(out.RemainSeconds) {
		t.Fatalf("剩余时间文案不对：%q（秒数 %d）", out.RemainText, out.RemainSeconds)
	}
	if !strings.Contains(out.RemainText, "天") || !strings.Contains(out.RemainText, "小时") ||
		!strings.Contains(out.RemainText, "分钟") || !strings.Contains(out.RemainText, "秒") {
		t.Fatalf("剩余时间应该包含天/小时/分钟/秒：%q", out.RemainText)
	}

	// 再验一次：授权开始时间还是授权码里的签发时间，不随验证时刻变化；剩余时间按新的「现在」重新算
	out2 := a.Verify("onlyforyou", code)
	if !out2.OK || out2.StartAt != issued || out2.StartText != out.StartText {
		t.Fatalf("第二次验证的开始时间应该还是签发时间：%+v vs %+v", out2, out)
	}
	if out2.RemainSeconds > out.RemainSeconds {
		t.Fatalf("后一次验证的剩余时间不该变多：%d → %d", out.RemainSeconds, out2.RemainSeconds)
	}
}

// 「检测是否已过期」：真授权码看当前时间过没过期；假码 / 别的电脑直接说没法检测
func TestCheckExpiryOnThisMachine(t *testing.T) {
	a := NewApp()
	info := a.GetMachineInfo("onlyforyou")
	if info.Error != "" {
		t.Skip("这台机器读不到硬件序列号，跳过：" + info.Error)
	}
	priv, _ := privkey.Key()
	now := time.Now()
	issued := now.Unix() - 60
	future, _ := core.MakeLicense(priv, "onlyforyou", issued, now.Add(2*time.Hour).Unix(), info.Machine)
	past, _ := core.MakeLicense(priv, "onlyforyou", now.Add(-4*time.Hour).Unix(), now.Add(-3*time.Hour).Unix(), info.Machine)
	perm, _ := core.MakeLicense(priv, "onlyforyou", issued, core.PermanentExpiry, info.Machine)
	otherMachine, _ := core.MakeLicense(priv, "onlyforyou", issued, now.Add(time.Hour).Unix(), "ABCD-EFGH-JKLM-NPQR")

	// 还没过期：Valid、没过期、剩 2 小时左右、文案写「未过期」
	out := a.CheckExpiry("onlyforyou", future)
	if !out.Valid || out.Expired || out.Permanent {
		t.Fatalf("未过期的检测结果不对：%+v", out)
	}
	if out.RemainSeconds < 7100 || out.RemainSeconds > 7200 {
		t.Fatalf("剩余秒数不对：%d", out.RemainSeconds)
	}
	if out.RemainText != core.FormatRemain(out.RemainSeconds) || !strings.Contains(out.RemainText, "小时") {
		t.Fatalf("未过期的剩余时间文案不对：%q", out.RemainText)
	}
	if out.IssuedAt != issued || out.IssuedText != core.FormatTS(issued) {
		t.Fatalf("检测结果里的签发时间不对：%+v", out)
	}
	if !strings.Contains(out.Message, "授权未过期") || !strings.Contains(out.Message, "还剩") {
		t.Fatalf("未过期文案不对：%q", out.Message)
	}

	// 已过期：Valid、Expired、文案写「已过期」+ 过期了多久
	out = a.CheckExpiry("onlyforyou", past)
	if !out.Valid || !out.Expired || out.SinceSeconds < 10700 || out.SinceSeconds > 10800 {
		t.Fatalf("已过期的检测结果不对：%+v", out)
	}
	if out.RemainText != "已过期 "+core.FormatRemain(out.SinceSeconds) {
		t.Fatalf("已过期的剩余时间文案不对：%q（已过期 %d 秒）", out.RemainText, out.SinceSeconds)
	}
	if !strings.Contains(out.Message, "授权已过期") || !strings.Contains(out.Message, "已经过期") {
		t.Fatalf("过期文案不对：%q", out.Message)
	}

	// 永久授权：不算过期，剩余时间显示「永久有效」
	out = a.CheckExpiry("onlyforyou", perm)
	if !out.Valid || out.Expired || !out.Permanent || out.RemainText != "永久有效" || !strings.Contains(out.Message, "永久有效") {
		t.Fatalf("永久授权检测结果不对：%+v", out)
	}

	// 别的电脑的授权码：没法检测（Valid=false，原因里说到另一台电脑）
	out = a.CheckExpiry("onlyforyou", otherMachine)
	if out.Valid || out.Expired || !strings.Contains(out.Reason, "另一台电脑") || out.Message != "" {
		t.Fatalf("别的电脑的授权码不该能检测：%+v", out)
	}

	// 没填东西 / 乱码
	if out := a.CheckExpiry("  ", future); out.Valid || !strings.Contains(out.Reason, "软件标识") {
		t.Fatalf("没填软件标识应该提示：%+v", out)
	}
	if out := a.CheckExpiry("onlyforyou", "  "); out.Valid || !strings.Contains(out.Reason, "授权码") {
		t.Fatalf("没填授权码应该提示：%+v", out)
	}
	if out := a.CheckExpiry("onlyforyou", "不是授权码"); out.Valid || out.Reason == "" {
		t.Fatalf("乱码不该能检测：%+v", out)
	}
}

func TestVerifyFailures(t *testing.T) {
	a := NewApp()
	info := a.GetMachineInfo("onlyforyou")
	if info.Error != "" {
		t.Skip("这台机器读不到硬件序列号，跳过：" + info.Error)
	}
	priv, _ := privkey.Key()
	now := time.Now()
	good, _ := core.MakeLicense(priv, "onlyforyou", now.Unix(), now.Add(time.Hour).Unix(), info.Machine)
	expired, _ := core.MakeLicense(priv, "onlyforyou", now.Add(-2*time.Hour).Unix(), now.Add(-time.Hour).Unix(), info.Machine)
	otherMachine, _ := core.MakeLicense(priv, "onlyforyou", now.Unix(), now.Add(time.Hour).Unix(), "ABCD-EFGH-JKLM-NPQR")
	otherSoft, _ := core.MakeLicense(priv, "demo", now.Unix(), now.Add(time.Hour).Unix(), a.GetMachineInfo("demo").Machine)

	cases := []struct {
		name   string
		sid    string
		code   string
		expect string
	}{
		{"没填软件标识", "  ", good, "软件标识"},
		{"没填授权码", "onlyforyou", "  ", "授权码"},
		{"乱写的授权码", "onlyforyou", "不是授权码", "base64"},
		{"已过期", "onlyforyou", expired, "过期"},
		{"机器码对不上", "onlyforyou", otherMachine, "另一台电脑"},
		{"软件标识对不上", "onlyforyou", otherSoft, "对不上"},
	}
	for _, c := range cases {
		out := a.Verify(c.sid, c.code)
		if out.OK {
			t.Fatalf("%s：应该验不过", c.name)
		}
		if !strings.Contains(out.Reason, c.expect) {
			t.Fatalf("%s：失败原因里应该提到「%s」，实际是「%s」", c.name, c.expect, out.Reason)
		}
		if out.StartText != "" || out.ExpiryText != "" {
			t.Fatalf("%s：验不过时不该给出授权时间：%+v", c.name, out)
		}
	}

	// 永久授权：剩多少天不显示具体天数，标记 Permanent
	perm, _ := core.MakeLicense(priv, "onlyforyou", now.Unix(), core.PermanentExpiry, info.Machine)
	if out := a.Verify("onlyforyou", perm); !out.OK || !out.Permanent || out.ExpiryText != "永久有效" || out.RemainText != "永久有效" || out.RemainSeconds != 0 {
		t.Fatalf("永久授权应该验证通过：%+v", out)
	}
}
