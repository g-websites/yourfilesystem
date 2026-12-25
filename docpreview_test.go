package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makeZip 用给定条目造一个最小 OOXML 文件。
func makeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDocxToHTML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.docx")
	makeZip(t, path, map[string]string{
		"word/document.xml": `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
 <w:body>
  <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>一级标题</w:t></w:r></w:p>
  <w:p><w:r><w:t>普通</w:t></w:r><w:r><w:rPr><w:b/></w:rPr><w:t>加粗</w:t></w:r><w:r><w:t>结尾</w:t></w:r></w:p>
  <w:p><w:r><w:drawing><a:blip r:embed="rId9"/></w:drawing></w:r></w:p>
  <w:tbl>
   <w:tr><w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc></w:tr>
   <w:tr><w:tc><w:p><w:r><w:t>A2</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>B2</w:t></w:r></w:p></w:tc></w:tr>
  </w:tbl>
  <w:p/>
 </w:body>
</w:document>`,
		"word/_rels/document.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Id="rId9" Type="image" Target="media/image1.png"/>
</Relationships>`,
	})

	h, err := docxToHTML(path)
	if err != nil {
		t.Fatalf("docxToHTML: %v", err)
	}
	for _, want := range []string{"<h2>一级标题</h2>", "普通加粗结尾", `class="doc-table"`, "<td>A1</td>", "<td>B2</td>"} {
		if !strings.Contains(h, want) {
			t.Fatalf("HTML 缺少 %q：\n%s", want, h)
		}
	}
}

func TestXlsxToHTML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "b.xlsx")
	makeZip(t, path, map[string]string{
		"xl/workbook.xml": `<?xml version="1.0"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
 <sheets><sheet name="销售表" sheetId="1" r:id="rId1"/></sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Id="rId1" Type="worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`,
		"xl/sharedStrings.xml": `<?xml version="1.0"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
 <si><t>产品</t></si><si><t>数量</t></si><si><t>苹果</t></si>
</sst>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
 <sheetData>
  <row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>
  <row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2"><v>42</v></c></row>
 </sheetData>
</worksheet>`,
	})

	h, err := xlsxToHTML(path)
	if err != nil {
		t.Fatalf("xlsxToHTML: %v", err)
	}
	for _, want := range []string{"销售表", "<td>产品</td>", "<td>数量</td>", "<td>苹果</td>", "<td>42</td>"} {
		if !strings.Contains(h, want) {
			t.Fatalf("HTML 缺少 %q：\n%s", want, h)
		}
	}
}

func TestPptxToHTML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.pptx")
	makeZip(t, path, map[string]string{
		"ppt/presentation.xml": `<?xml version="1.0"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
 xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
 <p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
 <Relationship Id="rId2" Type="slide" Target="slides/slide1.xml"/>
</Relationships>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0"?>
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
 xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
 <p:cSld><p:spTree><p:sp><p:txBody>
  <a:p><a:r><a:t>季度总结</a:t></a:r></a:p>
  <a:p><a:r><a:t>营收增长 18%</a:t></a:r></a:p>
 </p:txBody></p:sp></p:spTree></p:cSld>
</p:sld>`,
	})

	h, err := pptxToHTML(path)
	if err != nil {
		t.Fatalf("pptxToHTML: %v", err)
	}
	for _, want := range []string{"第 1 页", "季度总结", "营收增长 18%"} {
		if !strings.Contains(h, want) {
			t.Fatalf("HTML 缺少 %q：\n%s", want, h)
		}
	}
}

func TestMarkdownToHTML(t *testing.T) {
	h := markdownToHTML("# 标题\n\n- 一\n- 二\n\n**粗体** 与 `code`\n\n| a | b |\n|---|---|\n| 1 | 2 |")
	for _, want := range []string{"<h1>标题</h1>", "<li>一</li>", "<b>粗体</b>", "<code>code</code>", "<th>a</th>", "<td>1</td>"} {
		if !strings.Contains(h, want) {
			t.Fatalf("Markdown 渲染缺少 %q：\n%s", want, h)
		}
	}
	if strings.Contains(h, "<script") {
		t.Fatal("不应输出脚本标签")
	}
}

func TestDocPreviewDispatch(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	dir := t.TempDir()
	// PDF：交给内嵌阅读器，只回 URL
	pdf := filepath.Join(dir, "x.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.4 test"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 纯文本
	txt := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(txt, []byte("hello 世界"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 旧版 doc
	doc := filepath.Join(dir, "old.doc")
	if err := os.WriteFile(doc, []byte{0xd0, 0xcf, 0x11, 0xe0}, 0o644); err != nil {
		t.Fatal(err)
	}

	insert := func(p string) int64 {
		res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, created_at)
			VALUES(?,?,?,?,?,?,?,?,?)`, filepath.Base(p), fileExt(p), kindOf(p), 10, 1, p, pathKey(p), "dir", 1)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		return id
	}

	pv, err := a.GetDocPreview(insert(pdf))
	if err != nil || pv.Kind != "pdf" || !strings.HasPrefix(pv.URL, "/media/") {
		t.Fatalf("pdf 预览不对: %+v err=%v", pv, err)
	}

	pv, err = a.GetDocPreview(insert(txt))
	if err != nil || pv.Kind != "text" || !strings.Contains(pv.Text, "hello 世界") {
		t.Fatalf("文本预览不对: %+v err=%v", pv, err)
	}

	pv, err = a.GetDocPreview(insert(doc))
	if err != nil || pv.Kind != "none" || !strings.Contains(pv.Note, "旧版") {
		t.Fatalf("旧版 doc 应给出提示: %+v err=%v", pv, err)
	}
}
