package main

import (
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"onlyforyou/auth/core"
	"onlyforyou/auth/keys/pubkey"
)

// 生成授权码时带上用户备注 → 自动写进 SQLite 历史记录；备注不进授权码、不影响验签；可按关键字查。
func TestHistoryStoredAndQueried(t *testing.T) {
	a := newTestApp(t)
	machine := core.MachineCode("MB-TEST", "DISK-TEST", "onlyforyou")
	const note = "客户张三 订单A001"
	res, err := a.Generate(GenOptions{SoftwareID: "onlyforyou", Days: 7, Machine: machine, Note: "  " + note + "  "})
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	if res.ID <= 0 || res.Warning != "" || res.Note != note {
		t.Fatalf("生成结果 / 备注不对：%+v", res)
	}
	// 备注不参与签名：带上备注签出来的授权码照样能用内置公钥验过
	pub, _ := pubkey.Key()
	if vr := core.Verify(pub, res.Code, "onlyforyou", machine, time.Now()); !vr.OK {
		t.Fatalf("带备注生成的授权码验不过：%s", vr.Reason)
	}
	// 签名：64 字节 Ed25519 签名，base64 存库
	sig, err := base64.StdEncoding.DecodeString(res.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		t.Fatalf("签名不是 64 字节 base64：%q (%v)", res.Signature, err)
	}

	// 查全部：一条记录，各字段和生成结果一致
	items, err := a.ListHistory("")
	if err != nil || len(items) != 1 {
		t.Fatalf("历史记录应该有 1 条：%d %v", len(items), err)
	}
	it := items[0]
	if it.ID != res.ID || it.SoftwareID != "onlyforyou" || it.SoftwareName != "只为你管理（旧标识）" ||
		it.IssuedAt != res.IssuedAt || it.IssuedText != res.IssuedText ||
		it.Expiry != res.Expiry || it.ExpiryText != res.ExpiryText || it.Permanent ||
		it.Machine != machine || it.Code != res.Code || it.Signature != res.Signature || it.Note != note {
		t.Fatalf("历史记录字段不对：%+v", it)
	}

	// 再签一条：没有备注、永久有效、另一个软件
	time.Sleep(1100 * time.Millisecond) // 签发时间戳精确到秒，睡一下让两条的签发时间能区分
	machine2 := core.MachineCode("MB-TEST", "DISK-TEST", "demo")
	res2, err := a.Generate(GenOptions{SoftwareID: "demo", Permanent: true, Machine: machine2})
	if err != nil {
		t.Fatalf("第二条生成失败：%v", err)
	}
	items, _ = a.ListHistory("")
	if len(items) != 2 {
		t.Fatalf("应该有 2 条历史：%d", len(items))
	}
	if items[0].ID != res2.ID || items[1].ID != res.ID {
		t.Fatalf("历史记录应该按签发时间倒序（最新在前）：%+v", items)
	}
	if !items[0].Permanent || items[0].ExpiryText != "永久有效" || items[0].Note != "" {
		t.Fatalf("永久授权那条记录不对：%+v", items[0])
	}
	if items[0].IssuedAt <= items[1].IssuedAt {
		t.Fatalf("第二条签发时间应该更晚：%d vs %d", items[0].IssuedAt, items[1].IssuedAt)
	}

	// 关键字查询：备注 / 软件名 / 机器码 / 授权码片段 / 签名片段
	cases := []struct {
		kw    string
		want  int
		first int64 // 命中的第一条的 id（want>0 时校验）
	}{
		{"张三", 1, res.ID},
		{"A001", 1, res.ID},
		{"订单", 1, res.ID},
		{"演示软件", 1, res2.ID},
		{"demo", 1, res2.ID},
		{machine, 1, res.ID},
		{res.Code[:14], 1, res.ID},
		{res.Signature[:12], 1, res.ID},
		{"根本查不到的关键字", 0, 0},
		{"%", 0, 0}, // LIKE 通配符按普通字符查，不能把全部记录都匹配出来
		{"_", 0, 0}, // 同上
	}
	for _, c := range cases {
		got, err := a.ListHistory(c.kw)
		if err != nil {
			t.Fatalf("查询 %q 失败：%v", c.kw, err)
		}
		if len(got) != c.want {
			t.Fatalf("查询 %q 应该命中 %d 条，实际 %d 条", c.kw, c.want, len(got))
		}
		if c.want > 0 && got[0].ID != c.first {
			t.Fatalf("查询 %q 命中的记录不对：id=%d，想要 %d", c.kw, got[0].ID, c.first)
		}
	}
	// 关键字前后带空格也能查
	if got, _ := a.ListHistory("  张三  "); len(got) != 1 {
		t.Fatalf("关键字带空格应该也能查：%d", len(got))
	}
}

// 历史记录真的落在 SQLite 文件里：重开（模拟重启软件）还在；表名 / 列名符合约定。
func TestHistoryPersistsInSQLiteFile(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data", "license-history.db")
	t.Setenv("OFY_HISTORY_DB", dbPath)
	a := NewApp()
	machine := core.MachineCode("MB-TEST", "DISK-TEST", "demo")
	res, err := a.Generate(GenOptions{SoftwareID: "demo", Days: 1, Machine: machine, Note: "持久化测试"})
	if err != nil {
		t.Fatalf("生成失败：%v", err)
	}
	if res.ID <= 0 || res.Warning != "" {
		t.Fatalf("没有写进历史记录：%+v", res)
	}
	a.Close()
	if st, err := os.Stat(dbPath); err != nil || st.Size() == 0 {
		t.Fatalf("SQLite 数据库文件没生成：%v", err)
	}

	// 重新打开（相当于重启软件）：历史记录还在
	b := NewApp()
	defer b.Close()
	if b.storeErr != nil {
		t.Fatalf("重新打开历史库失败：%v", b.storeErr)
	}
	items, err := b.ListHistory("")
	if err != nil || len(items) != 1 {
		t.Fatalf("重开后历史记录应该还在：%d %v", len(items), err)
	}
	if items[0].Code != res.Code || items[0].Note != "持久化测试" || items[0].Signature != res.Signature {
		t.Fatalf("重开后读到的内容不对：%+v", items[0])
	}

	// 直接打开 SQLite 核对表结构和列
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatalf("直接打开 SQLite 失败：%v", err)
	}
	defer db.Close()
	var table string
	if err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='license_history'`).Scan(&table); err != nil {
		t.Fatalf("库里没有 license_history 表：%v", err)
	}
	// 表里实际存在的列
	rows, err := db.Query(`SELECT name FROM pragma_table_info('license_history')`)
	if err != nil {
		t.Fatalf("查表结构失败：%v", err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		cols[n] = true
	}
	for _, want := range []string{"id", "software_id", "software_name", "issued_at", "expiry", "machine", "code", "signature", "note"} {
		if !cols[want] {
			t.Fatalf("license_history 表缺少列 %q，现有列：%v", want, cols)
		}
	}
	// 直接按列查这一行，确认「软件标识 软件名称 签发时间 有效期截止时间 机器码 授权码 签名 用户备注」都对得上
	var sid, sname, mach, code, sig, note string
	var issued, expiry int64
	if err := db.QueryRow(`SELECT software_id, software_name, issued_at, expiry, machine, code, signature, note FROM license_history WHERE id = ?`, res.ID).
		Scan(&sid, &sname, &issued, &expiry, &mach, &code, &sig, &note); err != nil {
		t.Fatalf("按列查记录失败：%v", err)
	}
	if sid != "demo" || sname != "演示软件" || issued != res.IssuedAt || expiry != res.Expiry || mach != machine || code != res.Code || sig != res.Signature || note != "持久化测试" {
		t.Fatalf("表里存的字段不对：%s %s %d %d %s %s %s %s", sid, sname, issued, expiry, mach, code, sig, note)
	}
	if !strings.HasPrefix(res.Code, "ZGVt") { // base64("demo|...")
		// 只是顺带确认存的是新版五段授权码
		if _, err := core.ParseLicense(res.Code); err != nil {
			t.Fatalf("存的授权码解析不了：%v", err)
		}
	}
}

// 打开数据库失败时：授权码照样能生成，只是给个警告，不耽误发授权。
func TestGenerateStillWorksWhenHistoryDBUnavailable(t *testing.T) {
	// 把数据库路径指向一个目录（SQLite 没法把目录当文件打开）
	t.Setenv("OFY_HISTORY_DB", t.TempDir())
	a := NewApp()
	defer a.Close()
	machine := core.MachineCode("MB-TEST", "DISK-TEST", "demo")
	res, err := a.Generate(GenOptions{SoftwareID: "demo", Days: 1, Machine: machine})
	if err != nil {
		t.Fatalf("数据库打不开不该影响生成授权码：%v", err)
	}
	if res.Code == "" || res.ID != 0 || !strings.Contains(res.Warning, "历史记录") {
		t.Fatalf("应该生成成功并提示历史记录没存上：%+v", res)
	}
	if _, err := a.ListHistory(""); err == nil {
		t.Fatal("数据库没打开时查历史应该报错")
	}
}
