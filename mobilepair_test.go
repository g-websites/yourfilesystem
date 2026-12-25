package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func isSixDigits(s string) bool {
	if len(s) != 6 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func TestMobilePairCodeSixDigitsAndRefresh(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	// 1) 配对码是 6 位纯数字；没配对前反复读都是同一个
	old := a.pairCode()
	if !isSixDigits(old) {
		t.Fatalf("配对码不是 6 位数字：%q", old)
	}
	if again := a.pairCode(); again != old {
		t.Fatalf("没配对时配对码不应变化：%q -> %q", old, again)
	}

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	if info := a.GetMobileAPIInfo(); info.Pair != old || !info.Running {
		t.Fatalf("接口返回的配对码/状态不对：%+v", info)
	}

	// 2) 6 位数字但不对的配对码：401，配对码不刷新
	n, _ := strconv.Atoi(old)
	wrong := fmt.Sprintf("%06d", (n+1)%1000000)
	resp := mobileReq(t, "POST", base+"/m/pair", nil, wrong, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("错误配对码配对应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	if a.pairCode() != old {
		t.Fatalf("配对失败不应刷新配对码")
	}

	// 3) 正确配对码：200 + 返回会话令牌；配对码立刻刷新，新旧不同且仍是 6 位数字
	resp = mobileReq(t, "POST", base+"/m/pair", strings.NewReader(`{"pair":"`+old+`"}`), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("配对应当成功，实际 %d", resp.StatusCode)
	}
	var paired struct {
		OK    bool   `json:"ok"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&paired); err != nil {
		t.Fatalf("解析配对响应失败：%v", err)
	}
	resp.Body.Close()
	if !paired.OK || len(paired.Token) < 16 {
		t.Fatalf("配对响应不对（缺 token）：%+v", paired)
	}
	refreshed := a.GetMobileAPIInfo().Pair
	if !isSixDigits(refreshed) || refreshed == old {
		t.Fatalf("配对成功后配对码没有刷新：旧 %q 新 %q", old, refreshed)
	}

	// 4) 旧配对码作废：再访问直接 401
	resp = mobileReq(t, "GET", base+"/m/dirs", nil, old, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("刷新前的旧配对码应当失效，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 5) 手机用配对拿到的令牌访问：Header 和 query 两种方式都认
	req, _ := http.NewRequest("GET", base+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("令牌（Header）访问应成功，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = mobileReq(t, "GET", base+"/m/dirs?token="+url.QueryEscape(paired.Token), nil, "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("令牌（query）访问应成功，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 6) 无效令牌：401
	resp = mobileReq(t, "GET", base+"/m/dirs?token=not-a-real-token", nil, "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("无效令牌应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 7) 新配对码可以再配一台设备：又换一个新码，且第一台设备的令牌仍然有效
	resp = mobileReq(t, "POST", base+"/m/pair", strings.NewReader(`{"deviceId":"dev-second","name":"第二台手机"}`), refreshed, "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("用新配对码再配对应当成功，实际 %d", resp.StatusCode)
	}
	var paired2 struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&paired2); err != nil {
		t.Fatalf("解析第二次配对响应失败：%v", err)
	}
	resp.Body.Close()
	if paired2.Token == "" || paired2.Token == paired.Token {
		t.Fatalf("第二次配对应当发新的令牌：%q / %q", paired.Token, paired2.Token)
	}
	if third := a.pairCode(); !isSixDigits(third) || third == refreshed {
		t.Fatalf("第二次配对后配对码没有刷新：%q -> %q", refreshed, third)
	}
	req, _ = http.NewRequest("GET", base+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("第二台设备配对后第一台的令牌不应失效，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestMobileDevicesRecorded(t *testing.T) {
	a := newTestApp(t)
	defer func() { _ = a.db.Close() }()
	base, stop := startTestMobileAPI(t, a)
	stopped := false
	defer func() {
		if !stopped {
			stop()
		}
	}()

	if got := a.GetMobileAPIInfo().Devices; len(got) != 0 {
		t.Fatalf("刚开启时不应有设备记录：%+v", got)
	}

	// 1) 配对失败不记录设备
	resp := mobileReq(t, "POST", base+"/m/pair", strings.NewReader(`{"pair":"000001","deviceId":"dev-bad","name":"坏码手机"}`), "", "application/json")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("错误配对码应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	if got := a.GetMobileAPIInfo().Devices; len(got) != 0 {
		t.Fatalf("配对失败不应写入设备记录：%+v", got)
	}

	// 2) 手机上报设备信息并配对成功 → 记录出现、标为在线
	body := `{"pair":"` + a.pairCode() + `","deviceId":"dev-aaa","name":"小明的手机","model":"Pixel 7","os":"Android 14"}`
	resp = mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("配对应当成功，实际 %d", resp.StatusCode)
	}
	var paired struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&paired)
	resp.Body.Close()

	info := a.GetMobileAPIInfo()
	if len(info.Devices) != 1 {
		t.Fatalf("配对成功后应有 1 条设备记录：%+v", info.Devices)
	}
	d := info.Devices[0]
	if d.Name != "小明的手机" || d.Model != "Pixel 7" || d.OS != "Android 14" || d.IP != "127.0.0.1" {
		t.Fatalf("设备信息不对：%+v", d)
	}
	if d.PairCount != 1 || !d.Online || d.Expired || d.Revoked || d.FirstPairedAt <= 0 || d.LastPairedAt <= 0 || d.LastSeenAt <= 0 {
		t.Fatalf("设备时间/在线状态不对：%+v", d)
	}
	// 默认有效期 7 天
	wantExp := d.LastPairedAt + int64(mobileDefaultSessionTTL/time.Second)
	if d.ExpiresAt != wantExp {
		t.Fatalf("默认有效期应为 7 天：expiresAt=%d want=%d", d.ExpiresAt, wantExp)
	}
	firstPairedAt := d.FirstPairedAt

	// 3) 同一台手机再次配对（换了设备名/型号）：仍只有一条记录，次数累加、名称与型号更新
	body2 := `{"pair":"` + a.pairCode() + `","deviceId":"dev-aaa","name":"小明的新手机","model":"Pixel 7 Pro","os":"Android 15"}`
	resp = mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body2), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("第二次配对应当成功，实际 %d", resp.StatusCode)
	}
	var pairedAgain struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&pairedAgain)
	resp.Body.Close()
	if pairedAgain.Token == "" || pairedAgain.Token == paired.Token {
		t.Fatalf("同一台手机重新配对应当换新令牌")
	}
	info = a.GetMobileAPIInfo()
	if len(info.Devices) != 1 {
		t.Fatalf("同一 deviceId 不应新增记录：%+v", info.Devices)
	}
	d = info.Devices[0]
	if d.Name != "小明的新手机" || d.Model != "Pixel 7 Pro" || d.OS != "Android 15" || d.PairCount != 2 {
		t.Fatalf("重复配对没有更新记录：%+v", d)
	}
	if d.FirstPairedAt != firstPairedAt || d.LastPairedAt < firstPairedAt {
		t.Fatalf("首次配对时间应保持不变：%+v", d)
	}
	if !d.Online {
		t.Fatalf("刚配对的设备应在线")
	}

	// 4) 第二台设备：新增一条，且最近活跃的排前面，两台都在线
	body3 := `{"pair":"` + a.pairCode() + `","deviceId":"dev-bbb","name":"小平板","model":"Tab S9","os":"Android 14"}`
	resp = mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body3), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("第二台设备配对应当成功，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	info = a.GetMobileAPIInfo()
	if len(info.Devices) != 2 {
		t.Fatalf("应有两台设备记录：%+v", info.Devices)
	}
	if info.Devices[0].Name != "小平板" || info.Devices[1].Name != "小明的新手机" {
		t.Fatalf("设备记录应按最近活跃倒序：%+v", info.Devices)
	}
	if !info.Devices[0].Online || !info.Devices[1].Online {
		t.Fatalf("两台设备都应有有效令牌（在线）：%+v", info.Devices)
	}

	// 5) 带令牌访问会刷新最近活跃时间（持久会话按数据库校验）
	if _, err := a.db.Exec("UPDATE mobile_devices SET last_seen_at=1 WHERE name=?", "小明的新手机"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", base+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", pairedAgain.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("令牌访问应成功，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	info = a.GetMobileAPIInfo()
	var touched *MobileDevice
	for i := range info.Devices {
		if info.Devices[i].Name == "小明的新手机" {
			touched = &info.Devices[i]
		}
	}
	if len(info.Devices) != 2 || touched == nil {
		t.Fatalf("活跃请求后设备记录不对：%+v", info.Devices)
	}
	if touched.LastSeenAt <= 1 {
		t.Fatalf("带令牌访问没有刷新最近活跃时间：%+v", *touched)
	}

	// 6) 关闭连接后记录仍保留，但全部标为已断开
	stop()
	stopped = true
	info = a.GetMobileAPIInfo()
	if len(info.Devices) != 2 {
		t.Fatalf("关闭连接不应删除记录：%+v", info.Devices)
	}
	for _, dev := range info.Devices {
		if dev.Online {
			t.Fatalf("关闭连接后不应还有在线设备：%+v", dev)
		}
	}

	// 7) 重启电脑端（重新打开同一个数据库）：历史记录还在
	_ = a.db.Close()
	b := NewApp(assets)
	b.dataDir = a.dataDir
	b.dataRoot = filepath.Join(t.TempDir(), "startup-root")
	b.thumbDir = filepath.Join(b.dataDir, "thumbs")
	if err := b.initDB(); err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	persisted := b.GetMobileAPIInfo().Devices
	if len(persisted) != 2 {
		t.Fatalf("重启后设备记录应保留：%+v", persisted)
	}
	names := map[string]bool{}
	for _, dev := range persisted {
		names[dev.Name] = true
		if dev.Online {
			t.Fatalf("重启后没有有效会话，应标为已断开：%+v", dev)
		}
	}
	if !names["小明的新手机"] || !names["小平板"] {
		t.Fatalf("重启后设备记录应保留两台：%+v", persisted)
	}
}

func TestMobilePersistentSessionAutoStartExpiryDisconnect(t *testing.T) {
	// ---------- 1) 开启服务会记住状态，程序退出（只关端口）后仍记忆为开启 ----------
	a := newTestApp(t)
	if a.mobileAutoStart() {
		t.Fatalf("新库默认不应自动开启手机连接")
	}
	base, _ := startTestMobileAPI(t, a)
	if !a.mobileAutoStart() || a.getSetting(settingMobileEnabled, "") != "1" {
		t.Fatalf("开启手机连接后应记住开启状态")
	}

	// 配对一台设备：token 持久化，默认 7 天
	now := time.Now().Unix()
	body := `{"pair":"` + a.pairCode() + `","deviceId":"dev-persist","name":"小明的手机","model":"Pixel 7","os":"Android 14"}`
	resp := mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("配对应当成功，实际 %d", resp.StatusCode)
	}
	var paired struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&paired)
	resp.Body.Close()
	if paired.Token == "" {
		t.Fatal("配对没有返回令牌")
	}
	info := a.GetMobileAPIInfo()
	if len(info.Devices) != 1 {
		t.Fatalf("应有 1 台设备：%+v", info.Devices)
	}
	dev := info.Devices[0]
	if dev.ExpiresAt < now+7*86400-10 || dev.ExpiresAt > now+7*86400+10 {
		t.Fatalf("默认有效期应为 7 天：%+v", dev)
	}
	// 数据库里不存明文令牌，只存哈希
	var stored string
	_ = a.db.QueryRow("SELECT token_hash FROM mobile_devices WHERE id=?", dev.ID).Scan(&stored)
	if stored == paired.Token || stored != hashMobileToken(paired.Token) {
		t.Fatalf("数据库应只保存令牌哈希，实际 %q", stored)
	}

	// 模拟 PC 程序退出：只关服务端口，不吊销会话、不改开启状态
	a.stopMobileAPI()
	if info := a.GetMobileAPIInfo(); info.Running {
		t.Fatalf("退出后服务应已停止")
	}
	if !a.mobileAutoStart() || a.getSetting(settingMobileEnabled, "") != "1" {
		t.Fatalf("程序退出不应清掉「上次开启」记录")
	}
	if devs := a.listMobileDevices(); len(devs) != 1 || devs[0].Online || devs[0].Revoked || devs[0].Expired {
		t.Fatalf("服务关闭时设备记录应保留且不算在线：%+v", devs)
	}
	_ = a.db.Close()

	// ---------- 2) 重新打开同一个数据库：自动恢复开启，手机令牌仍然有效 ----------
	b := NewApp(assets)
	b.dataDir = a.dataDir
	b.dataRoot = filepath.Join(t.TempDir(), "startup-root")
	b.thumbDir = filepath.Join(b.dataDir, "thumbs")
	b.testSkipLicenseGate = true
	if err := b.initDB(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.db.Close() }()
	if !b.mobileAutoStart() {
		t.Fatalf("重新打开程序后应自动开启手机连接")
	}
	info2, err := b.StartMobileAPI()
	if err != nil {
		t.Fatalf("重启后开启服务失败：%v", err)
	}
	base2 := "http://127.0.0.1:" + strconv.Itoa(info2.Port)

	// 重启前发出去的令牌，重启后照样能用
	req, _ := http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("重启后旧令牌应继续有效，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	info2 = b.GetMobileAPIInfo()
	if len(info2.Devices) != 1 || !info2.Devices[0].Online || info2.Devices[0].ExpiresAt != dev.ExpiresAt {
		t.Fatalf("重启后设备应保持已连接且有效期不变：%+v", info2.Devices)
	}
	id := info2.Devices[0].ID

	// ---------- 3) 过期后 401；PC 改有效期到将来可恢复，不用重新配对 ----------
	if _, err := b.db.Exec("UPDATE mobile_devices SET token_expires_at=? WHERE id=?", time.Now().Unix()-10, id); err != nil {
		t.Fatal(err)
	}
	req, _ = http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("过期令牌应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	dead := b.GetMobileAPIInfo().Devices[0]
	if !dead.Expired || dead.Online || dead.Revoked {
		t.Fatalf("过期设备应显示已过期：%+v", dead)
	}
	// 改成过去时间应被拒绝
	if _, err := b.SetMobileDeviceExpiry(id, time.Now().Unix()-5); err == nil {
		t.Fatalf("把有效期设到过去应当报错")
	}
	newExp := time.Now().Unix() + 3600
	updated, err := b.SetMobileDeviceExpiry(id, newExp)
	if err != nil {
		t.Fatalf("修改有效期失败：%v", err)
	}
	if updated.Devices[0].ExpiresAt != newExp || !updated.Devices[0].Online || updated.Devices[0].Expired {
		t.Fatalf("修改有效期后应立即恢复连接：%+v", updated.Devices[0])
	}
	req, _ = http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("恢复有效期后令牌应重新可用，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	if _, err := b.SetMobileDeviceExpiry(999999, newExp); err == nil {
		t.Fatalf("不存在的设备应报错")
	}

	// ---------- 4) 单台断开：只影响这一台，另外一台不受影响 ----------
	body2 := `{"pair":"` + b.pairCode() + `","deviceId":"dev-other","name":"客厅平板","model":"Tab S9","os":"Android 14"}`
	resp = mobileReq(t, "POST", base2+"/m/pair", strings.NewReader(body2), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("第二台设备配对失败：%d", resp.StatusCode)
	}
	var paired2 struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&paired2)
	resp.Body.Close()

	afterKick, err := b.DisconnectMobileDevice(id)
	if err != nil {
		t.Fatalf("单台断开失败：%v", err)
	}
	for _, d := range afterKick.Devices {
		if d.ID == id {
			if !d.Revoked || d.Online || d.Expired {
				t.Fatalf("被断开的设备应标为已断开：%+v", d)
			}
		} else if d.ID == 0 || !d.Online {
			t.Fatalf("另一台设备不应被连带断开：%+v", d)
		}
	}
	// 被断开的设备令牌 401；另一台仍可访问
	req, _ = http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("被断开的设备令牌应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	req, _ = http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired2.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("另一台设备应正常访问，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 被断开的手机用新配对码重新配对：恢复连接、重新给 7 天有效期、旧令牌继续作废
	body3 := `{"pair":"` + b.pairCode() + `","deviceId":"dev-persist","name":"小明的手机","model":"Pixel 7 Pro","os":"Android 15"}`
	resp = mobileReq(t, "POST", base2+"/m/pair", strings.NewReader(body3), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("重新配对失败：%d", resp.StatusCode)
	}
	var paired3 struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&paired3)
	resp.Body.Close()
	info3 := b.GetMobileAPIInfo()
	for _, d := range info3.Devices {
		if d.ID == id {
			if d.Revoked || !d.Online || d.Expired || d.PairCount != 2 || d.Model != "Pixel 7 Pro" {
				t.Fatalf("重新配对后设备状态不对：%+v", d)
			}
			if d.ExpiresAt < time.Now().Unix()+7*86400-10 {
				t.Fatalf("重新配对有效期应重置为 7 天：%+v", d)
			}
		}
	}
	req, _ = http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired3.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("重新配对的新令牌应可用，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	req, _ = http.NewRequest("GET", base2+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("重新配对后旧令牌应作废，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// ---------- 5) 用户手动点「关闭连接」：记住关闭，下次启动不自动开；令牌仍保留 ----------
	if _, err := b.StopMobileAPI(); err != nil {
		t.Fatalf("StopMobileAPI: %v", err)
	}
	if b.mobileAutoStart() || b.getSetting(settingMobileEnabled, "") != "0" {
		t.Fatalf("手动关闭连接后应记住关闭状态")
	}
	// 再次手动开启：之前未过期的设备令牌仍可直接用
	info4, err := b.StartMobileAPI()
	if err != nil {
		t.Fatalf("重新开启服务失败：%v", err)
	}
	if !b.mobileAutoStart() {
		t.Fatalf("重新开启后应恢复自动开启状态")
	}
	base4 := "http://127.0.0.1:" + strconv.Itoa(info4.Port)
	req, _ = http.NewRequest("GET", base4+"/m/dirs", nil)
	req.Header.Set("X-Ofy-Token", paired3.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("关闭再开启服务后未过期令牌应仍有效，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	b.stopMobileAPI()
}

func mustDo(t *testing.T, req *http.Request) *http.Response {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败：%v", err)
	}
	return resp
}

func TestMobileSessionInfoAndLogout(t *testing.T) {
	a := newTestApp(t)
	defer func() { _ = a.db.Close() }()
	base, stop := startTestMobileAPI(t, a)
	defer stop()

	// 1) 只带配对码、没有会话令牌：拿不到会话信息
	resp := mobileReq(t, "GET", base+"/m/session", nil, a.pairCode(), "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("没有会话令牌时 /m/session 应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 2) 配对成功：拿到令牌与有效期
	before := time.Now().Unix()
	body := `{"pair":"` + a.pairCode() + `","deviceId":"dev-session","name":"小明的手机","model":"Pixel 7","os":"Android 14"}`
	resp = mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("配对应当成功，实际 %d", resp.StatusCode)
	}
	var paired struct {
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expiresAt"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&paired); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if paired.Token == "" || paired.ExpiresAt <= before {
		t.Fatalf("配对响应缺少令牌或有效期异常：%+v", paired)
	}

	// 3) /m/session：连接时间 = 本次配对时间，有效期截止 = 配对响应，带电脑端当前时间
	req, _ := http.NewRequest("GET", base+"/m/session", nil)
	req.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/m/session 应当成功，实际 %d", resp.StatusCode)
	}
	var sess struct {
		OK         bool         `json:"ok"`
		PairedAt   int64        `json:"pairedAt"`
		ExpiresAt  int64        `json:"expiresAt"`
		ServerTime int64        `json:"serverTime"`
		Device     MobileDevice `json:"device"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sess); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !sess.OK || sess.Device.ID == 0 || sess.Device.Name != "小明的手机" {
		t.Fatalf("会话信息不完整：%+v", sess)
	}
	if sess.PairedAt < before || sess.PairedAt > time.Now().Unix()+1 {
		t.Fatalf("连接时间不对：%d（配对前 %d）", sess.PairedAt, before)
	}
	if sess.ExpiresAt != paired.ExpiresAt {
		t.Fatalf("有效期截止应与配对响应一致：%d != %d", sess.ExpiresAt, paired.ExpiresAt)
	}
	if sess.ExpiresAt-sess.PairedAt != int64(mobileDefaultSessionTTL/time.Second) {
		t.Fatalf("默认有效期应为 7 天，实际差 %d 秒", sess.ExpiresAt-sess.PairedAt)
	}
	if sess.ServerTime < before || sess.ServerTime > time.Now().Unix()+1 {
		t.Fatalf("电脑端时间不对：%d", sess.ServerTime)
	}

	// 4) 断开连接只接受 POST
	req2, _ := http.NewRequest("GET", base+"/m/logout", nil)
	req2.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req2)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /m/logout 应当 405，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 5) POST /m/logout：令牌立即作废，电脑端设备记录标为已断开
	req3, _ := http.NewRequest("POST", base+"/m/logout", strings.NewReader("{}"))
	req3.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req3)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /m/logout 应当成功，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	req4, _ := http.NewRequest("GET", base+"/m/session", nil)
	req4.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req4)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("断开后旧令牌访问 /m/session 应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	req5, _ := http.NewRequest("GET", base+"/m/dirs", nil)
	req5.Header.Set("X-Ofy-Token", paired.Token)
	resp = mustDo(t, req5)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("断开后旧令牌访问 /m/dirs 应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	devs := a.GetMobileAPIInfo().Devices
	if len(devs) != 1 || !devs[0].Revoked || devs[0].Online {
		t.Fatalf("电脑端设备记录应标为已断开：%+v", devs)
	}
}

func TestMobileHeartbeatOnlineStatus(t *testing.T) {
	a := newTestApp(t)
	defer func() { _ = a.db.Close() }()
	base, stop := startTestMobileAPI(t, a)
	defer stop()

	// 1) 配对成功即视为刚发过心跳：设备在线
	body := `{"pair":"` + a.pairCode() + `","deviceId":"dev-hb","name":"心跳测试机","model":"Pixel 8","os":"Android 15"}`
	resp := mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body), "", "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("配对应当成功，实际 %d", resp.StatusCode)
	}
	var paired struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&paired)
	resp.Body.Close()
	hbReq := func(method, rawURL, tok, payload string) *http.Response {
		t.Helper()
		var rd io.Reader
		if payload != "" {
			rd = strings.NewReader(payload)
		}
		req, err := http.NewRequest(method, rawURL, rd)
		if err != nil {
			t.Fatal(err)
		}
		if tok != "" {
			req.Header.Set("X-Ofy-Token", tok)
		}
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		return mustDo(t, req)
	}
	dev := a.GetMobileAPIInfo().Devices[0]
	id := dev.ID
	if !dev.Online || dev.Exited {
		t.Fatalf("刚配对的设备应在线：%+v", dev)
	}

	// 2) 心跳只接受 POST；只带配对码没有令牌不行
	resp = hbReq("GET", base+"/m/heartbeat", paired.Token, "")
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /m/heartbeat 应当 405，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = hbReq("POST", base+"/m/heartbeat?pair="+a.pairCode(), "", `{"event":"poll"}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("没有会话令牌的心跳应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 3) 超过 45 秒没有心跳 → 显示离线，且电脑端不能断开离线设备
	var lastSeen int64
	_ = a.db.QueryRow("SELECT last_seen_at FROM mobile_devices WHERE id=?", id).Scan(&lastSeen)
	if _, err := a.db.Exec("UPDATE mobile_devices SET last_seen_at=? WHERE id=?", time.Now().Unix()-int64(mobileHeartbeatWindow/time.Second)-5, id); err != nil {
		t.Fatal(err)
	}
	dev = a.GetMobileAPIInfo().Devices[0]
	if dev.Online || dev.Revoked || dev.Expired {
		t.Fatalf("心跳超时后应显示离线：%+v", dev)
	}
	if _, err := a.DisconnectMobileDevice(id); err == nil || !strings.Contains(err.Error(), "只有在线状态") {
		t.Fatalf("离线设备不应允许断开，err=%v", err)
	}
	if d, _ := a.mobileDeviceByID(id); d.Revoked {
		t.Fatalf("拒绝断开后设备不应被标记已断开：%+v", d)
	}

	// 4) 定时轮询心跳：刷新最近活跃，设备回到在线
	resp = hbReq("POST", base+"/m/heartbeat", paired.Token, `{"event":"poll"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("轮询心跳应当成功，实际 %d", resp.StatusCode)
	}
	var hb struct {
		OK     bool  `json:"ok"`
		Online bool  `json:"online"`
		Now    int64 `json:"now"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&hb)
	resp.Body.Close()
	if !hb.OK || !hb.Online || hb.Now <= 0 {
		t.Fatalf("心跳响应不对：%+v", hb)
	}
	dev = a.GetMobileAPIInfo().Devices[0]
	if !dev.Online || dev.Exited || dev.LastSeenAt < lastSeen {
		t.Fatalf("心跳后应恢复在线：%+v", dev)
	}

	// 5) 退出心跳：立刻标记离线，离线时电脑端不允许断开
	resp = hbReq("POST", base+"/m/heartbeat", paired.Token, `{"event":"exit"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("退出心跳应当成功，实际 %d", resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&hb)
	resp.Body.Close()
	if !hb.OK || hb.Online {
		t.Fatalf("退出心跳应返回离线：%+v", hb)
	}
	dev = a.GetMobileAPIInfo().Devices[0]
	if dev.Online || !dev.Exited || dev.Revoked {
		t.Fatalf("退出心跳后应立即显示离线：%+v", dev)
	}
	if _, err := a.DisconnectMobileDevice(id); err == nil || !strings.Contains(err.Error(), "只有在线状态") {
		t.Fatalf("离线（已退出）设备不应允许断开，err=%v", err)
	}

	// 6) 再次启动心跳：清除退出标记回到在线；在线时才允许电脑端断开
	resp = hbReq("POST", base+"/m/heartbeat", paired.Token, `{"event":"start"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("启动心跳应当成功，实际 %d", resp.StatusCode)
	}
	_ = json.NewDecoder(resp.Body).Decode(&hb)
	resp.Body.Close()
	if !hb.Online {
		t.Fatalf("启动心跳应返回在线：%+v", hb)
	}
	dev = a.GetMobileAPIInfo().Devices[0]
	if !dev.Online || dev.Exited {
		t.Fatalf("启动心跳后应恢复在线：%+v", dev)
	}
	after, err := a.DisconnectMobileDevice(id)
	if err != nil {
		t.Fatalf("在线设备应当允许断开：%v", err)
	}
	if after.Devices[0].Online || !after.Devices[0].Revoked {
		t.Fatalf("断开后应标为已断开：%+v", after.Devices[0])
	}

	// 7) 已断开的令牌再发心跳：401
	resp = hbReq("POST", base+"/m/heartbeat", paired.Token, `{"event":"poll"}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("断开后心跳应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestMobileDeleteDevice(t *testing.T) {
	a := newTestApp(t)
	defer func() { _ = a.db.Close() }()
	base, stop := startTestMobileAPI(t, a)
	defer stop()

	pair := func(deviceID, name string) string {
		t.Helper()
		body := `{"pair":"` + a.pairCode() + `","deviceId":"` + deviceID + `","name":"` + name + `","model":"Pixel 8","os":"Android 15"}`
		resp := mobileReq(t, "POST", base+"/m/pair", strings.NewReader(body), "", "application/json")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("配对应当成功，实际 %d", resp.StatusCode)
		}
		var out struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if out.Token == "" {
			t.Fatal("配对成功但没有返回令牌")
		}
		return out.Token
	}
	authedReq := func(method, rawURL, token, payload string) *http.Response {
		t.Helper()
		var rd io.Reader
		if payload != "" {
			rd = strings.NewReader(payload)
		}
		req, err := http.NewRequest(method, rawURL, rd)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Ofy-Token", token)
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// 1) 配对一台设备：记录出现且在线
	token1 := pair("dev-del-1", "待删除手机")
	info := a.GetMobileAPIInfo()
	if len(info.Devices) != 1 {
		t.Fatalf("应有 1 条设备记录，实际 %d", len(info.Devices))
	}
	first := info.Devices[0]
	if !first.Online || first.Name != "待删除手机" || first.PairCount != 1 {
		t.Fatalf("配对后设备记录不对：%+v", first)
	}

	// 2) 删除在线设备：记录立即消失，数据库行也删掉
	after, err := a.DeleteMobileDevice(first.ID)
	if err != nil {
		t.Fatalf("删除设备应当成功：%v", err)
	}
	if len(after.Devices) != 0 {
		t.Fatalf("删除后设备列表应为空：%+v", after.Devices)
	}
	if list := a.listMobileDevices(); len(list) != 0 {
		t.Fatalf("删除后 listMobileDevices 应为空：%+v", list)
	}
	var n int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM mobile_devices WHERE id=?", first.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("数据库里应已删除该设备记录，count=%d err=%v", n, err)
	}

	// 3) 再删同一个 / 非法 ID：报设备不存在
	if _, err := a.DeleteMobileDevice(first.ID); err == nil || !strings.Contains(err.Error(), "设备不存在") {
		t.Fatalf("重复删除应提示设备不存在，err=%v", err)
	}
	if _, err := a.DeleteMobileDevice(0); err == nil || !strings.Contains(err.Error(), "设备不存在") {
		t.Fatalf("非法 ID 应提示设备不存在，err=%v", err)
	}

	// 4) 删除后旧令牌立即失效：/m/session 和心跳都 401
	resp := authedReq("GET", base+"/m/session", token1, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("删除后旧令牌访问 /m/session 应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = authedReq("POST", base+"/m/heartbeat", token1, `{"event":"poll"}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("删除后旧令牌心跳应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 5) 下次重新配对同 deviceId：作为新记录重新出现（连接次数从 1 开始）
	token2 := pair("dev-del-1", "重新连接的手机")
	info = a.GetMobileAPIInfo()
	if len(info.Devices) != 1 {
		t.Fatalf("重新配对后应重新出现 1 条记录，实际 %d", len(info.Devices))
	}
	second := info.Devices[0]
	if second.Name != "重新连接的手机" || second.PairCount != 1 || !second.Online || second.Revoked {
		t.Fatalf("重新配对后应为全新记录（连接次数 1、在线）：%+v", second)
	}
	if second.ID == first.ID {
		t.Fatalf("删除后重新配对应生成新记录 ID，不应复用旧 ID %d", first.ID)
	}

	// 6) 已断开的设备也允许删除（任何状态都可删）
	if _, err := a.DisconnectMobileDevice(second.ID); err != nil {
		t.Fatalf("断开新设备应当成功：%v", err)
	}
	after, err = a.DeleteMobileDevice(second.ID)
	if err != nil {
		t.Fatalf("删除已断开设备应当成功：%v", err)
	}
	if len(after.Devices) != 0 || len(a.listMobileDevices()) != 0 {
		t.Fatalf("删除已断开设备后列表应为空：%+v", after.Devices)
	}
	// 被删设备的令牌同样失效
	resp = authedReq("GET", base+"/m/session", token2, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("删除已断开设备的令牌应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
}
