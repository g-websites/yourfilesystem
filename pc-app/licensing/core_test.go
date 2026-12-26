package licensing

import (
	"crypto/ed25519"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
	"time"
)

var machineRe = regexp.MustCompile(`^[ABCDEFGHJKLMNPQRSTUVWXYZ2-9]{4}(-[ABCDEFGHJKLMNPQRSTUVWXYZ2-9]{4}){3}$`)

func TestMachineCodeDeterministicAndBound(t *testing.T) {
	a := MachineCode("BBKT65225S001285", "YMA1512JA22023044B", "onlyforyou")
	if !machineRe.MatchString(a) {
		t.Fatalf("机器码格式不对：%q", a)
	}
	// 同样输入永远同一个结果（大小写 / 前后空格不影响）
	if b := MachineCode(" bbkt65225s001285 ", "YMA1512JA22023044B  ", "OnlyForYou"); b != a {
		t.Fatalf("同样的输入算出不一样的机器码：%q vs %q", a, b)
	}
	// 换硬盘、换主板、换软件标识都要变
	if b := MachineCode("BBKT65225S001285", "OTHERDISK123", "onlyforyou"); b == a {
		t.Fatal("换了硬盘序列号机器码居然没变")
	}
	if b := MachineCode("OTHERBOARD999", "YMA1512JA22023044B", "onlyforyou"); b == a {
		t.Fatal("换了主板序列号机器码居然没变")
	}
	if b := MachineCode("BBKT65225S001285", "YMA1512JA22023044B", "goplayer"); b == a {
		t.Fatal("换了软件标识机器码居然没变")
	}
}

func TestNormalizeAndValidateMachine(t *testing.T) {
	// 小写、带空格、没横线都整理成标准写法
	if got := NormalizeMachine(" abcd efgh jklm npqr "); got != "ABCD-EFGH-JKLM-NPQR" {
		t.Fatalf("整理机器码不对：%q", got)
	}
	if err := ValidateMachine("ABCD-EFGH-JKLM-NPQR"); err != nil {
		t.Fatalf("合法机器码被判错：%v", err)
	}
	if err := ValidateMachine("ABCD-EFGH-JKLM-NPQ"); err == nil {
		t.Fatal("15 位应该判错")
	}
	// I、O、0、1 不在机器码字母表里
	if err := ValidateMachine("ABCD-EFGH-IKLM-NPQR"); err == nil {
		t.Fatal("含 I 应该判错")
	}
	if err := ValidateMachine("ABCD-EFGH-0KLM-NPQR"); err == nil {
		t.Fatal("含 0 应该判错")
	}
}

func TestMakeParseVerifyRoundTrip(t *testing.T) {
	pub, priv, err := NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	machine := MachineCode("MB123", "DISK456", "onlyforyou")
	now := time.Unix(1766000000, 0)
	issued := now.Unix() - 3600 // 一小时前签发
	expiry := now.Add(30 * 24 * time.Hour).Unix()

	code, err := MakeLicense(priv, "onlyforyou", issued, expiry, machine)
	if err != nil {
		t.Fatalf("签发失败：%v", err)
	}

	// base64 解出来应该是 软件标识|签发时间戳|有效期时间戳|机器码|签名 五段
	raw, derr := base64.StdEncoding.DecodeString(code)
	if derr != nil {
		t.Fatalf("授权码不是合法 base64：%v", derr)
	}
	parts := strings.SplitN(string(raw), "|", 5)
	if len(parts) != 5 {
		t.Fatalf("解出来不是 5 段：%d", len(parts))
	}
	if parts[0] != "onlyforyou" || parts[1] != "1765996400" || parts[2] != "1768592000" || parts[3] != machine {
		t.Fatalf("五段内容不对：%q", parts[:4])
	}
	if len(parts[4]) != ed25519.SignatureSize {
		t.Fatalf("签名长度不对：%d", len(parts[4]))
	}
	// 签名的原文就是前四段：软件标识|签发时间戳|有效期时间戳|机器码
	msg := "onlyforyou|1765996400|1768592000|" + machine
	if !ed25519.Verify(pub, []byte(msg), []byte(parts[4])) {
		t.Fatal("签名不是对「软件标识|签发时间戳|有效期时间戳|机器码」签的")
	}

	// 解析回来内容一致
	lic, err := ParseLicense(code)
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if lic.SoftwareID != "onlyforyou" || lic.IssuedAt != issued || lic.Expiry != expiry || lic.Machine != machine {
		t.Fatalf("解析结果不对：%+v", lic)
	}

	// 正常验证通过，签发时间原样带出（作为授权开始时间）
	res := Verify(pub, code, "onlyforyou", machine, now)
	if !res.OK {
		t.Fatalf("应该验证通过，却失败：%s", res.Reason)
	}
	if res.Expiry != expiry || res.Permanent || res.SoftwareID != "onlyforyou" || res.Machine != machine {
		t.Fatalf("验证结果字段不对：%+v", res)
	}
	if res.IssuedAt != issued || res.IssuedText != FormatTS(issued) {
		t.Fatalf("验证结果里的签发时间不对：%+v", res)
	}

	// 粘贴时带换行 / 空格也认
	messy := "  " + code[:20] + "\n" + code[20:] + "  "
	if res := Verify(pub, messy, "onlyforyou", machine, now); !res.OK {
		t.Fatalf("带换行的授权码应该也认：%s", res.Reason)
	}

	// 同一天到期那一刻（now == expiry）还允许，过一秒就不行
	if res := Verify(pub, code, "onlyforyou", machine, time.Unix(expiry, 0)); !res.OK {
		t.Fatalf("到期那一刻应该还算有效：%s", res.Reason)
	}
	if res := Verify(pub, code, "onlyforyou", machine, time.Unix(expiry+1, 0)); res.OK || !strings.Contains(res.Reason, "过期") {
		t.Fatalf("过期后应该失败并说明过期：%+v", res)
	}
}

func TestVerifyRejectsWrongMachineAndSoftware(t *testing.T) {
	pub, priv, _ := NewKeyPair()
	now := time.Unix(1766000000, 0)
	machine := MachineCode("MB123", "DISK456", "onlyforyou")
	code, err := MakeLicense(priv, "onlyforyou", now.Unix(), now.Add(24*time.Hour).Unix(), machine)
	if err != nil {
		t.Fatal(err)
	}

	// 另一台电脑的机器码
	other := MachineCode("MB999", "DISK888", "onlyforyou")
	if res := Verify(pub, code, "onlyforyou", other, now); res.OK || !strings.Contains(res.Reason, "另一台电脑") {
		t.Fatalf("换台电脑应该验不过：%+v", res)
	}

	// 软件标识对不上
	if res := Verify(pub, code, "goplayer", machine, now); res.OK || !strings.Contains(res.Reason, "对不上") {
		t.Fatalf("软件标识不一致应该验不过：%+v", res)
	}
}

func TestVerifyRejectsTamperedAndWrongKey(t *testing.T) {
	pub, priv, _ := NewKeyPair()
	now := time.Unix(1766000000, 0)
	machine := MachineCode("MB123", "DISK456", "demo")
	expiry := now.Add(time.Hour).Unix()
	code, _ := MakeLicense(priv, "demo", now.Unix(), expiry, machine)

	raw, _ := base64.StdEncoding.DecodeString(code)
	parts := strings.SplitN(string(raw), "|", 5)
	rebuild := func(issued, exp, mach string) string {
		return base64.StdEncoding.EncodeToString([]byte(parts[0] + "|" + issued + "|" + exp + "|" + mach + "|" + parts[4]))
	}

	// 改有效期：把有效期时间戳改长一点再拼回去（签名没变）
	tampered := rebuild(parts[1], "9999999999", parts[3])
	if res := Verify(pub, tampered, "demo", machine, now); res.OK || !strings.Contains(res.Reason, "签名") {
		t.Fatalf("改了有效期的授权码应该被签名拦住：%+v", res)
	}
	// 改签发时间（想把授权开始时间改早）也不行
	tamperedIssued := rebuild("1700000000", parts[2], parts[3])
	if res := Verify(pub, tamperedIssued, "demo", machine, now); res.OK || !strings.Contains(res.Reason, "签名") {
		t.Fatalf("改了签发时间的授权码应该被签名拦住：%+v", res)
	}
	// 改机器码也不行
	tamperedMachine := rebuild(parts[1], parts[2], "ABCD-EFGH-JKLM-NPQR")
	if res := Verify(pub, tamperedMachine, "demo", machine, now); res.OK || !strings.Contains(res.Reason, "签名") {
		t.Fatalf("改了机器码的授权码应该被签名拦住：%+v", res)
	}

	// 不是配套私钥签的
	pub2, _, _ := NewKeyPair()
	if res := Verify(pub2, code, "demo", machine, now); res.OK || !strings.Contains(res.Reason, "签名") {
		t.Fatalf("别的密钥签的应该验不过：%+v", res)
	}

	// 旧版四段格式 base64(软件标识|有效期时间戳|机器码|签名) 已停用，明确说旧版不认
	sig, _ := base64.StdEncoding.DecodeString(code)
	oldParts := strings.SplitN(string(sig), "|", 5)
	oldCode := base64.StdEncoding.EncodeToString([]byte(oldParts[0] + "|" + oldParts[2] + "|" + oldParts[3] + "|" + oldParts[4]))
	if res := Verify(pub, oldCode, "demo", machine, now); res.OK || !strings.Contains(res.Reason, "旧版") {
		t.Fatalf("旧版四段授权码应该被拒绝并说明原因：%+v", res)
	}

	// 乱写的东西
	for _, bad := range []string{"", "这不是授权码", "aGVsbG8=", base64.StdEncoding.EncodeToString([]byte("demo|123|X|short"))} {
		if res := Verify(pub, bad, "demo", machine, now); res.OK {
			t.Fatalf("乱码 %q 居然验过了", bad)
		}
	}
}

func TestPermanentLicense(t *testing.T) {
	pub, priv, _ := NewKeyPair()
	now := time.Now()
	machine := MachineCode("MB123", "DISK456", "onlyforyou")
	code, err := MakeLicense(priv, "onlyforyou", now.Unix(), PermanentExpiry, machine)
	if err != nil {
		t.Fatal(err)
	}
	// 几十年以后也照样有效
	far := now.AddDate(80, 0, 0)
	res := Verify(pub, code, "onlyforyou", machine, far)
	if !res.OK || !res.Permanent || res.ExpiryText != "永久有效" {
		t.Fatalf("永久授权应该一直有效：%+v", res)
	}
	if res.IssuedAt != now.Unix() {
		t.Fatalf("永久授权也该带签发时间：%+v", res)
	}
}

func TestMakeLicenseValidation(t *testing.T) {
	_, priv, _ := NewKeyPair()
	machine := MachineCode("MB123", "DISK456", "onlyforyou")
	const issued int64 = 1766000000
	if _, err := MakeLicense(priv, "", issued, issued+3600, machine); err == nil {
		t.Fatal("空软件标识应该报错")
	}
	if _, err := MakeLicense(priv, "only|foryou", issued, issued+3600, machine); err == nil {
		t.Fatal("带竖线的软件标识应该报错")
	}
	if _, err := MakeLicense(priv, "onlyforyou", 0, issued+3600, machine); err == nil {
		t.Fatal("没有签发时间应该报错")
	}
	if _, err := MakeLicense(priv, "onlyforyou", issued, 0, machine); err == nil {
		t.Fatal("没有有效期应该报错")
	}
	if _, err := MakeLicense(priv, "onlyforyou", issued+7200, issued+3600, machine); err == nil {
		t.Fatal("有效期早于签发时间应该报错")
	}
	if _, err := MakeLicense(priv, "onlyforyou", issued, PermanentExpiry+1, machine); err == nil {
		t.Fatal("超过 9999-12-31 的有效期应该报错")
	}
	if _, err := MakeLicense(priv, "onlyforyou", issued, issued+3600, "ABCD"); err == nil {
		t.Fatal("半截机器码应该报错")
	}
	// 机器码传小写 / 带空格也能签，签出来的是标准写法
	code, err := MakeLicense(priv, "OnlyForYou", issued, issued+3600, " "+strings.ToLower(machine)+" ")
	if err != nil {
		t.Fatalf("标准化后的机器码应该能签：%v", err)
	}
	lic, err := ParseLicense(code)
	if err != nil || lic.SoftwareID != "onlyforyou" || lic.Machine != machine || lic.IssuedAt != issued || lic.Expiry != issued+3600 {
		t.Fatalf("签出来的内容不对：%+v %v", lic, err)
	}
}

func TestParseLicenseRejectsBadFields(t *testing.T) {
	_, priv, _ := NewKeyPair()
	machine := MachineCode("MB123", "DISK456", "onlyforyou")
	const issued int64 = 1766000000
	sig := make([]byte, ed25519.SignatureSize)
	// 手工拼各段：格式检查要能拦住
	mk := func(s string) string { return base64.StdEncoding.EncodeToString(append([]byte(s+"|"), sig...)) }
	if _, err := ParseLicense(mk("onlyforyou|abc|1766003600|" + machine)); err == nil || !strings.Contains(err.Error(), "签发时间戳") {
		t.Fatalf("签发时间不是数字应该报错：%v", err)
	}
	if _, err := ParseLicense(mk("onlyforyou|123|1766003600|" + machine)); err == nil || !strings.Contains(err.Error(), "签发时间戳") {
		t.Fatalf("签发时间太早应该报错：%v", err)
	}
	if _, err := ParseLicense(mk("onlyforyou|1766000000|1765990000|" + machine)); err == nil || !strings.Contains(err.Error(), "早于签发时间") {
		t.Fatalf("有效期早于签发时间应该报错：%v", err)
	}
	if _, err := ParseLicense(mk("onlyforyou|1766000000|1766003600|" + machine)); err != nil {
		t.Fatalf("合法格式不该报错：%v", err)
	}
	_ = priv
	_ = issued
}

func TestCheckExpiry(t *testing.T) {
	pub, priv, _ := NewKeyPair()
	now := time.Unix(1766000000, 0)
	machine := MachineCode("MB123", "DISK456", "onlyforyou")
	expiry := now.Add(3 * time.Hour).Unix()
	code, _ := MakeLicense(priv, "onlyforyou", now.Unix(), expiry, machine)

	// 未过期：Valid、没过期、还剩 10800 秒，签发时间带出来
	c := CheckExpiry(pub, code, "onlyforyou", machine, now)
	if !c.Valid || c.Expired || c.Remaining != 10800 || c.Expiry != expiry || c.Permanent {
		t.Fatalf("未过期的检测结果不对：%+v", c)
	}
	if c.IssuedAt != now.Unix() || c.IssuedText != FormatTS(now.Unix()) {
		t.Fatalf("检测结果里的签发时间不对：%+v", c)
	}
	// 过期 1 秒：Valid 但 Expired，Remaining 为负
	c = CheckExpiry(pub, code, "onlyforyou", machine, time.Unix(expiry+1, 0))
	if !c.Valid || !c.Expired || c.Remaining != -1 {
		t.Fatalf("过期的检测结果不对：%+v", c)
	}
	// 永久：Valid、不过期、Remaining 0
	perm, _ := MakeLicense(priv, "onlyforyou", now.Unix(), PermanentExpiry, machine)
	c = CheckExpiry(pub, perm, "onlyforyou", machine, now.AddDate(100, 0, 0))
	if !c.Valid || c.Expired || !c.Permanent || c.Remaining != 0 {
		t.Fatalf("永久的检测结果不对：%+v", c)
	}
	// 假授权码 / 别的电脑 / 别的软件：都不算 Valid，谈不上过期不过期
	if c := CheckExpiry(pub, "乱码", "onlyforyou", machine, now); c.Valid || c.Expired || c.Reason == "" {
		t.Fatalf("乱码不该算 Valid：%+v", c)
	}
	if c := CheckExpiry(pub, code, "onlyforyou", MachineCode("X", "Y", "onlyforyou"), now); c.Valid || !strings.Contains(c.Reason, "另一台电脑") {
		t.Fatalf("别的电脑不该算 Valid：%+v", c)
	}
	if c := CheckExpiry(pub, code, "demo", machine, now); c.Valid || !strings.Contains(c.Reason, "对不上") {
		t.Fatalf("别的软件不该算 Valid：%+v", c)
	}
	// 被改过的授权码
	raw, _ := base64.StdEncoding.DecodeString(code)
	parts := strings.SplitN(string(raw), "|", 5)
	tampered := base64.StdEncoding.EncodeToString([]byte(parts[0] + "|" + parts[1] + "|" + "9999999999" + "|" + parts[3] + "|" + parts[4]))
	if c := CheckExpiry(pub, tampered, "onlyforyou", machine, now); c.Valid || !strings.Contains(c.Reason, "签名") {
		t.Fatalf("改过的授权码不该算 Valid：%+v", c)
	}
}

func TestFormatRemain(t *testing.T) {
	const year = 365 * 86400
	cases := []struct {
		sec  int64
		want string
	}{
		{0, "0 秒"},
		{1, "1 秒"},
		{45, "45 秒"},
		{90, "1 分钟 30 秒"},
		{3600, "1 小时 0 分钟 0 秒"},
		{3661, "1 小时 1 分钟 1 秒"},
		{86400, "1 天 0 小时 0 分钟 0 秒"},
		{30 * 86400, "30 天 0 小时 0 分钟 0 秒"},
		{30*86400 + 3*3600 + 12*60 + 5, "30 天 3 小时 12 分钟 5 秒"},
		{year, "1 年 0 天 0 小时 0 分钟 0 秒"},
		{year + 5*86400 + 7*3600 + 9*60 + 11, "1 年 5 天 7 小时 9 分钟 11 秒"},
		{2*year + 3*86400 + 4*3600 + 5*60 + 6, "2 年 3 天 4 小时 5 分钟 6 秒"},
		{-3661, "1 小时 1 分钟 1 秒"},
	}
	for _, c := range cases {
		if got := FormatRemain(c.sec); got != c.want {
			t.Fatalf("FormatRemain(%d) = %q，想要 %q", c.sec, got, c.want)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	cases := []struct {
		sec  int64
		want string
	}{
		{0, "不到 1 秒"},
		{1, "1 秒"},
		{45, "45 秒"},
		{90, "1 分 30 秒"},
		{3600, "1 小时 0 秒"},
		{3661, "1 小时 1 分 1 秒"},
		{86400, "1 天"},
		{86400 + 3600, "1 天 1 小时 0 分"},
		{86400 + 7200 + 60, "1 天 2 小时 1 分"},
		{30*86400 + 3*3600 + 12*60 + 5, "30 天 3 小时 12 分"},
		{-7200, "2 小时 0 秒"},
	}
	for _, c := range cases {
		if got := HumanDuration(c.sec); got != c.want {
			t.Fatalf("HumanDuration(%d) = %q，想要 %q", c.sec, got, c.want)
		}
	}
}

func TestKeyPEMRoundTrip(t *testing.T) {
	pub, priv, _ := NewKeyPair()
	privPEM, err := MarshalPrivateKeyPEM(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM, err := MarshalPublicKeyPEM(pub)
	if err != nil {
		t.Fatal(err)
	}
	priv2, err := ParsePrivateKeyPEM(privPEM)
	if err != nil || !priv.Equal(priv2) {
		t.Fatalf("私钥 PEM 来回一趟不一致：%v", err)
	}
	pub2, err := ParsePublicKeyPEM(pubPEM)
	if err != nil || !pub.Equal(pub2) {
		t.Fatalf("公钥 PEM 来回一趟不一致：%v", err)
	}
	// 私钥的公有部分和导出的公钥是一对
	if !priv2.Public().(ed25519.PublicKey).Equal(pub2) {
		t.Fatal("私钥和公钥不是一对")
	}
}

func TestMachineCodeEmptyPlaceholder(t *testing.T) {
	// 读不到的序列号用空字符串占位，照样能生成合法机器码
	code := MachineCode("", "", "youraccountbook")
	if !machineRe.MatchString(code) {
		t.Fatalf("空占位也应生成合法机器码：%q", code)
	}
	if code != MachineCode("  ", "", " youraccountbook ") {
		t.Fatalf("空占位与首尾空白应归一化一致：%q", code)
	}
	if code == MachineCode("", "DISK-SN-001", "youraccountbook") {
		t.Fatal("硬盘序列号有效时机器码应与全空不同")
	}
}

// 旧版算法固化的机器码基准值：确保老输入永远得到同一机器码（升级不得改变）。
func TestMachineCodeLegacyGolden(t *testing.T) {
	cases := []struct {
		mainboard, disk, want string
	}{
		{"BBKT65225S001285", "YMA1512JA22023044B", "MB7E-UHFB-2KJ6-RURZ"},
		{"MB123", "DISK456", "SNFL-3L2D-N9KP-W69T"},
		{"To be filled by O.E.M.", "WD-WCC1234567", "WSV2-VEBC-ZEA3-W266"},
		{"", "YMA1512JA22023044B", "6REB-HHHF-B82L-KVRQ"},
		{"MB123", "", "32US-VXUM-T2NM-3S7K"},
		{"", "", "G9JJ-97C5-9BAQ-ZQ7L"},
	}
	for _, c := range cases {
		if got := MachineCode(c.mainboard, c.disk, "youraccountbook"); got != c.want {
			t.Fatalf("MachineCode(%q,%q) = %q，旧版基准值应为 %q", c.mainboard, c.disk, got, c.want)
		}
	}
}
