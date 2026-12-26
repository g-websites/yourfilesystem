package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// dotx/dotm/docm 是 Word 的「模板 / 启用宏」版本，内部结构跟 docx 完全一样（zip + word/document.xml）。
// 以前只认 docx，这类文件会掉进「按纯文本读」分支 → 判成二进制 → 详情页显示「暂不支持预览」。
func TestOfficeTemplateFormatsPreview(t *testing.T) {
	docXML := `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
 <w:body><w:p><w:r><w:t>模板里的正文</w:t></w:r></w:p></w:body>
</w:document>`

	a := newTestApp(t)
	defer a.db.Close()

	for _, name := range []string{"我的模板.dotx", "我的模板.dotm", "带宏文档.docm"} {
		path := filepath.Join(t.TempDir(), name)
		makeZip(t, path, map[string]string{"word/document.xml": docXML})
		if kind := kindOf(name); kind != "doc" {
			t.Fatalf("%s 应归为文档类，实际 %q", name, kind)
		}
		res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, thumb_status, created_at, missing)
			VALUES(?,?,?,?,?,?,?,?,?,?,0)`,
			name, fileExt(name), kindOf(name), 1234, time.Now().Unix(), path, pathKey(path), "dir", "none", time.Now().Unix())
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()

		p, err := a.GetDocPreview(id)
		if err != nil {
			t.Fatalf("%s 预览: %v", name, err)
		}
		if p.Kind != "html" {
			t.Fatalf("%s 应解析成 html 预览，实际 kind=%q note=%q", name, p.Kind, p.Note)
		}
		if !strings.Contains(p.HTML, "模板里的正文") {
			t.Fatalf("%s 预览内容里没找到正文，得到 %q", name, p.HTML)
		}
	}
}
