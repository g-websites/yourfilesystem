package main

// 1.50.0 的手机接口测试：文档预览 /m/doc/<id>。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 造一个装着各种文档的受管目录，返回 name → id。
func setupDocLib(t *testing.T, a *App) (string, map[string]int64) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "文档库")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("笔记.md", "# 周报\n\n- 做完了手机端文档预览\n- 明天继续\n\n| 项目 | 状态 |\n| --- | --- |\n| 预览 | 完成 |\n")
	write("查询.sql", "SELECT id, name FROM files WHERE kind = 'doc' ORDER BY id DESC;\n")
	write("数据.csv", "名称,大小\n海边日落.jpg,54052\n")
	write("旧版.doc", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1 binary")
	if err := os.WriteFile(filepath.Join(root, "手册.pdf"), []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 一份带两张较大"图片"的 docx：base64 之后超过手机端上限，应当只回文字
	// 两份各 3.5 MB 的「图片」：base64 之后超过手机端 6 MB 上限，应当只回文字
	big := strings.Repeat("A", 3500*1000)
	makeZip(t, filepath.Join(root, "带图报告.docx"), map[string]string{
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
 <w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>季度总结</w:t></w:r></w:p>
  <w:p><w:r><w:t>这是正文</w:t></w:r></w:p>
  <w:p><w:r><w:drawing><a:blip r:embed="rId1"/></w:drawing></w:r></w:p>
  <w:p><w:r><w:drawing><a:blip r:embed="rId2"/></w:drawing></w:r></w:p>
 </w:body>
</w:document>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Id="rId1" Type="image" Target="media/image1.png"/>
 <Relationship Id="rId2" Type="image" Target="media/image2.png"/>
</Relationships>`,
		"word/media/image1.png": big,
		"word/media/image2.png": big,
	})
	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,0,0)",
		root, pathKey(root), "文档库", "linked")
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()
	if _, err := a.scanDir(dirID); err != nil {
		t.Fatalf("scanDir: %v", err)
	}
	ids := map[string]int64{}
	rows, err := a.db.Query("SELECT name, id FROM files")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var id int64
		if err := rows.Scan(&name, &id); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	return root, ids
}

func TestMobileDocPreview(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	_, ids := setupDocLib(t, a)

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	get := func(name string) mobileDocResp {
		t.Helper()
		id, ok := ids[name]
		if !ok {
			t.Fatalf("库里没有 %q", name)
		}
		res := mobileReq(t, "GET", base+"/m/doc/"+strconv.FormatInt(id, 10), nil, pair, "")
		if res.StatusCode != 200 {
			t.Fatalf("%s 预览返回 %d", name, res.StatusCode)
		}
		var out mobileDocResp
		mobileJSONBody(t, res, &out)
		return out
	}

	// Markdown：转成 HTML，表格和标题都在
	if d := get("笔记.md"); d.Kind != "html" || !strings.Contains(d.HTML, "周报") || !strings.Contains(d.HTML, "<table") {
		t.Fatalf("md 预览不对：kind=%s html=%s", d.Kind, d.HTML)
	}

	// SQL：纯文本原样给
	if d := get("查询.sql"); d.Kind != "text" || !strings.Contains(d.Text, "SELECT id, name FROM files") {
		t.Fatalf("sql 预览不对：kind=%s text=%q", d.Kind, d.Text)
	}

	// CSV：也按纯文本
	if d := get("数据.csv"); d.Kind != "text" || !strings.Contains(d.Text, "海边日落.jpg") {
		t.Fatalf("csv 预览不对：kind=%s text=%q", d.Kind, d.Text)
	}

	// 带大图的 docx：文字保留、图片被摘掉、并给出提示
	d := get("带图报告.docx")
	if d.Kind != "html" || !strings.Contains(d.HTML, "季度总结") || !strings.Contains(d.HTML, "这是正文") {
		t.Fatalf("docx 预览不对：kind=%s html=%s", d.Kind, d.HTML)
	}
	if strings.Contains(d.HTML, "<img") {
		t.Fatal("图片应当被摘掉，避免手机上撑爆内存")
	}
	if !strings.Contains(d.Note, "图片") {
		t.Fatalf("摘掉图片后应当有提示，实际 note=%q", d.Note)
	}

	// 旧版 .doc：不支持解析，但要明确告诉用户怎么办
	if d := get("旧版.doc"); d.Kind != "none" || !strings.Contains(d.Note, "旧版二进制") {
		t.Fatalf("doc 应当给 none + 说明，实际 kind=%s note=%q", d.Kind, d.Note)
	}

	// PDF：不解析，让手机自己按页渲染
	if d := get("手册.pdf"); d.Kind != "pdf" {
		t.Fatalf("pdf 应当 kind=pdf，实际 %s", d.Kind)
	}

	// 不存在的 id → 404
	res := mobileReq(t, "GET", base+"/m/doc/999999", nil, pair, "")
	if res.StatusCode != 404 {
		t.Fatalf("不存在的 id 应当 404，实际 %d", res.StatusCode)
	}
}