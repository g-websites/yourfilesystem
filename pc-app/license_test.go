package main

import (
	"crypto/ed25519"
	"database/sql"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"onlyforyou/licensing"
)

// testLicenseKey 给测试 App 注入一把临时密钥对：验签用注入的公钥，签发用返回的私钥，
// 让测试不依赖生产私钥文件。
func testLicenseKey(t *testing.T, a *App) ed25519.PrivateKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("生成测试密钥失败：%v", err)
	}
	a.testLicenseKey = pub
	return priv
}

func newLicenseTestApp(t *testing.T) *App {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "license-test.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败：%v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`); err != nil {
		t.Fatalf("建 settings 表失败：%v", err)
	}
	return &App{db: db}
}

func TestLicenseVerifyAndPersist(t *testing.T) {
	a := newLicenseTestApp(t)
	priv := testLicenseKey(t, a)
	machine, hw, err := a.licenseMachine()
	if err != nil {
		t.Skipf("本机读不到硬件序列号，跳过（%v）", err)
	}
	t.Logf("yourfilesystem 机器码=%s 主板=%s 硬盘=%s", machine, hw.Mainboard, hw.Disk)
	if err := licensing.ValidateMachine(machine); err != nil {
		t.Fatalf("生成的机器码格式不对：%q（%v）", machine, err)
	}
	// 同一份硬件再算一次必须一样（缓存 / 算法稳定）
	if again, _, err2 := a.licenseMachine(); err2 != nil || again != machine {
		t.Fatalf("机器码不稳定：%q vs %q（err=%v）", again, machine, err2)
	}

	now := time.Now()
	issued := now.Unix() - 120
	expiry := now.Unix() + 30*24*3600
	code, err := licensing.MakeLicense(priv, licenseSoftwareID, issued, expiry, machine)
	if err != nil {
		t.Fatalf("生成测试授权码失败：%v", err)
	}

	// 还没验证时：未授权，但也能看到软件标识与机器码
	before := a.GetLicenseInfo()
	if before.Authorized || before.Machine != machine || before.SoftwareID != "yourfilesystem" || before.Reason == "" {
		t.Fatalf("未授权状态不对：%+v", before)
	}

	// 粘贴时带空白 / 换行也能验证通过
	okRes := a.VerifyLicense("  " + code + "\n")
	if !okRes.Authorized || okRes.Reason != "" {
		t.Fatalf("有效授权码验证没通过：%+v", okRes)
	}
	if okRes.SoftwareID != "yourfilesystem" || okRes.SoftwareName != "只为你管理" || okRes.Machine != machine {
		t.Fatalf("授权信息字段不对：%+v", okRes)
	}
	if okRes.IssuedAt != issued || okRes.IssuedText == "" || okRes.Expiry != expiry || okRes.ExpiryText == "" {
		t.Fatalf("签发 / 截止时间不对：%+v", okRes)
	}
	if okRes.Permanent || !strings.Contains(okRes.RemainText, "天") || okRes.RemainSeconds <= 0 {
		t.Fatalf("剩余时间不对：%+v", okRes)
	}

	// 验证通过后已保存，重启（重新读）也还是已授权
	got := a.GetLicenseInfo()
	if !got.Authorized || got.Machine != machine || got.Expiry != expiry || got.RemainText == "" {
		t.Fatalf("验证通过后没有保存 / 读回不对：%+v", got)
	}
	if saved := a.getSetting(licenseSettingKey, ""); saved != code {
		t.Fatalf("设置表里保存的授权码不对")
	}

	// 别的软件标识（onlyforyou）的授权码不能用
	otherCode, err := licensing.MakeLicense(priv, "onlyforyou", issued, expiry, machine)
	if err != nil {
		t.Fatalf("生成 other 授权码失败：%v", err)
	}
	if r := a.VerifyLicense(otherCode); r.Authorized || r.Reason == "" {
		t.Fatalf("别的软件标识的授权码不应该通过：%+v", r)
	}

	// 改掉签名末尾应验签失败
	tampered := code[:len(code)-6] + "AAAA=="
	if r := a.VerifyLicense(tampered); r.Authorized || r.Reason == "" {
		t.Fatalf("篡改过的授权码不应该通过：%+v", r)
	}

	// 空授权码
	if r := a.VerifyLicense("   "); r.Authorized || !strings.Contains(r.Reason, "粘贴") {
		t.Fatalf("空授权码提示不对：%+v", r)
	}

	// 过期授权码：验证不通过
	expiredCode, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix()-10*24*3600, now.Unix()-3600, machine)
	if err != nil {
		t.Fatalf("生成过期授权码失败：%v", err)
	}
	if r := a.VerifyLicense(expiredCode); r.Authorized || !strings.Contains(r.Reason, "过期") {
		t.Fatalf("过期授权码应该提示已过期：%+v", r)
	}

	// 已保存的授权码后来过期了：GetLicenseInfo 应识别为未授权且标记 Expired
	if err := a.setSetting(licenseSettingKey, expiredCode); err != nil {
		t.Fatalf("写设置失败：%v", err)
	}
	st := a.GetLicenseInfo()
	if st.Authorized || !st.Expired || !strings.Contains(st.Reason, "过期") || !strings.Contains(st.RemainText, "已过期") {
		t.Fatalf("过期状态识别不对：%+v", st)
	}

	// 永久授权：剩余时间显示「永久有效」
	permCode, err := licensing.MakeLicense(priv, licenseSoftwareID, issued, licensing.PermanentExpiry, machine)
	if err != nil {
		t.Fatalf("生成永久授权码失败：%v", err)
	}
	pr := a.VerifyLicense(permCode)
	if !pr.Authorized || !pr.Permanent || pr.RemainText != "永久有效" {
		t.Fatalf("永久授权验证不对：%+v", pr)
	}
}

func TestLicensePopupLimitTimeLimitAndReset(t *testing.T) {
	a := newLicenseTestApp(t)
	priv := testLicenseKey(t, a)
	machine, _, err := a.licenseMachine()
	if err != nil {
		t.Skipf("本机读不到硬件序列号，跳过（%v）", err)
	}
	now := time.Now()

	// 1) 未授权：开始计时、计数从 0 开始
	st := a.GetLicenseInfo()
	if st.Authorized || st.PopupCount != 0 || st.Locked || st.LockRemainSeconds <= 0 || st.UnauthSeconds > 2 {
		t.Fatalf("初始未授权状态不对：%+v", st)
	}
	if a.licenseUnauthSince() <= 0 {
		t.Fatalf("未授权开始时间没有保存")
	}

	// 2) 自动弹窗 30 次还不锁，第 31 次（超过 30 次）锁定
	for i := 1; i <= licensePopupLimit; i++ {
		r := a.RecordLicensePopup()
		if r.PopupCount != i || r.Locked {
			t.Fatalf("第 %d 次弹窗不应锁定：%+v", i, r)
		}
	}
	locked := a.RecordLicensePopup()
	if locked.PopupCount != 31 || !locked.Locked {
		t.Fatalf("超过 30 次应锁定：%+v", locked)
	}
	// 重新读取（相当于重启程序）仍然锁定，计数不丢
	if again := a.GetLicenseInfo(); !again.Locked || again.PopupCount != 31 {
		t.Fatalf("重启后应保持锁定与计数：%+v", again)
	}
	// 输错授权码不能解锁，也不能清计数
	if bad := a.VerifyLicense("not-a-license"); bad.Authorized || !bad.Locked || bad.PopupCount != 31 {
		t.Fatalf("验证失败不应解锁：%+v", bad)
	}

	// 3) 授权成功：弹窗计数和未授权计时一起清零
	validCode, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix()-60, now.Unix()+24*3600, machine)
	if err != nil {
		t.Fatal(err)
	}
	ok := a.VerifyLicense(validCode)
	if !ok.Authorized || ok.Locked || ok.PopupCount != 0 || ok.UnauthSeconds != 0 || ok.LockRemainSeconds != 0 {
		t.Fatalf("授权成功后应解锁并清零：%+v", ok)
	}
	if a.licensePopupCount() != 0 || a.licenseUnauthSince() != 0 {
		t.Fatalf("授权成功后计数/计时未落库清零：count=%d since=%d", a.licensePopupCount(), a.licenseUnauthSince())
	}

	// 4) 下一次授权过期：重新从 0 计数；过期已超过 10 分钟 → 仅凭时间也锁定
	expiredLong, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix()-30*60, now.Unix()-11*60, machine)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setSetting(licenseSettingKey, expiredLong); err != nil {
		t.Fatal(err)
	}
	st = a.GetLicenseInfo()
	if st.Authorized || !st.Expired || !st.Locked || st.PopupCount != 0 || st.UnauthSeconds < 10*60 {
		t.Fatalf("过期超过 10 分钟应因时间锁定且计数从 0 开始：%+v", st)
	}

	// 5) 重新授权后再次过期：计时从过期时刻重新开始，未满 10 分钟不锁，计数从 0 重新累计
	validCode2, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix(), now.Unix()+3600, machine)
	if err != nil {
		t.Fatal(err)
	}
	if r := a.VerifyLicense(validCode2); !r.Authorized || r.Locked || r.PopupCount != 0 {
		t.Fatalf("重新授权失败：%+v", r)
	}
	expiredFresh, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix()-10*60, now.Unix()-2*60, machine)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setSetting(licenseSettingKey, expiredFresh); err != nil {
		t.Fatal(err)
	}
	st = a.GetLicenseInfo()
	if st.Authorized || !st.Expired || st.Locked || st.PopupCount != 0 || st.UnauthSeconds < 115 || st.UnauthSeconds > 125 {
		t.Fatalf("刚过期 2 分钟不应锁定、耗时约 120 秒：%+v", st)
	}
	if st.LockRemainSeconds < 470 || st.LockRemainSeconds > 490 {
		t.Fatalf("距 10 分钟锁定应还剩约 480 秒：%+v", st)
	}
	if r := a.RecordLicensePopup(); r.PopupCount != 1 || r.Locked {
		t.Fatalf("新过期周期弹窗次数应从 1 重新开始：%+v", r)
	}

	// 6) 未授权时间满 10 分钟（即使弹窗次数只有 1 次）也锁定；未授权计时跨重启保留
	if err := a.setSetting(licenseSettingKey, ""); err != nil {
		t.Fatal(err)
	}
	if err := a.setSetting(licenseUnauthSinceKey, strconv.FormatInt(now.Unix()-601, 10)); err != nil {
		t.Fatal(err)
	}
	st = a.GetLicenseInfo()
	if !st.Locked || st.UnauthSeconds < 600 || st.PopupCount != 1 {
		t.Fatalf("未授权满 10 分钟应锁定：%+v", st)
	}
}

func TestUnauthorizedBlocksMobileAndUploadServices(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	a.testSkipLicenseGate = false
	priv := testLicenseKey(t, a)

	folder, err := a.CreateFolder(t.TempDir(), "手机相册")
	if err != nil {
		t.Fatal(err)
	}

	// 1) 未授权：禁止开启手机 App 连接
	info, err := a.StartMobileAPI()
	if err == nil || !strings.Contains(err.Error(), "未授权") || !strings.Contains(err.Error(), "手机 App 连接") {
		t.Fatalf("未授权时开启手机 App 连接应被拒绝：info=%+v err=%v", info, err)
	}
	if info.Running || a.GetMobileAPIInfo().Running {
		t.Fatalf("未授权时手机 App 连接不应处于运行状态")
	}
	if a.getSetting(settingMobileEnabled, "") == "1" {
		t.Fatalf("未授权被拒时不应记住开启状态")
	}
	// 直接走启动自动恢复也会被拦：StartMobileAPI 内部同样校验
	if a.mobileAutoStart() {
		t.Fatalf("未授权时不应自动开启手机连接")
	}

	// 2) 未授权：禁止开启扫码上传服务
	if _, err := a.StartUploadForDir(folder.ID); err == nil || !strings.Contains(err.Error(), "未授权") || !strings.Contains(err.Error(), "扫码上传") {
		t.Fatalf("未授权时开启扫码上传服务应被拒绝：%v", err)
	}
	if a.up != nil || a.GetUploadSession().Running {
		t.Fatalf("未授权时扫码上传服务不应启动")
	}

	// 3) 授权后允许开启
	machine, _, herr := a.licenseMachine()
	if herr != nil {
		t.Skipf("本机读不到硬件序列号，跳过后续授权放行验证（%v）", herr)
	}
	now := time.Now()
	code, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix()-60, now.Unix()+3600, machine)
	if err != nil {
		t.Fatal(err)
	}
	if r := a.VerifyLicense(code); !r.Authorized {
		t.Fatalf("授权失败：%+v", r)
	}
	info, err = a.StartMobileAPI()
	if err != nil || !info.Running {
		t.Fatalf("授权后应允许开启手机 App 连接：info=%+v err=%v", info, err)
	}
	_, _ = a.StopMobileAPI()
	s, err := a.StartUploadForDir(folder.ID)
	if err != nil || !s.Running {
		t.Fatalf("授权后应允许开启扫码上传服务：session=%+v err=%v", s, err)
	}
	_, _ = a.StopUpload()

	// 4) 授权过期后又禁止开启
	expired, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix()-2*3600, now.Unix()-60, machine)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.setSetting(licenseSettingKey, expired); err != nil {
		t.Fatal(err)
	}
	if _, err := a.StartMobileAPI(); err == nil || !strings.Contains(err.Error(), "过期") {
		t.Fatalf("授权过期后应禁止开启手机 App 连接：%v", err)
	}
	if a.GetMobileAPIInfo().Running {
		t.Fatalf("授权过期后手机 App 连接不应运行")
	}
	if _, err := a.StartUploadForDir(folder.ID); err == nil || !strings.Contains(err.Error(), "过期") {
		t.Fatalf("授权过期后应禁止开启扫码上传服务：%v", err)
	}
	if a.up != nil {
		t.Fatalf("授权过期后扫码上传服务不应启动")
	}
}

func TestLicenseVerifyEmptyDBStillReportsAuthorized(t *testing.T) {
	// 数据库不可用：验证仍然能过，但要带 Warning（不写库）
	a := &App{}
	priv := testLicenseKey(t, a)
	machine, _, err := a.licenseMachine()
	if err != nil {
		t.Skipf("本机读不到硬件序列号，跳过（%v）", err)
	}
	now := time.Now()
	code, err := licensing.MakeLicense(priv, licenseSoftwareID, now.Unix(), now.Unix()+3600, machine)
	if err != nil {
		t.Fatal(err)
	}
	r := a.VerifyLicense(code)
	if !r.Authorized || r.Warning == "" {
		t.Fatalf("无数据库时应验证通过并提示无法保存：%+v", r)
	}
}
