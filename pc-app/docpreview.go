package main

// 文档预览：把常见办公文档解析成可直接显示的 HTML / 纯文本。
//
// 设计取舍：
//   - PDF 交给 WebView2 自带的 PDF 阅读器（iframe 指向 /media/<id>），不额外引三方库；
//   - docx / xlsx / pptx 都是 OOXML（zip + XML），直接用 Go 标准库解析，离线、无需 Office；
//   - txt / md / csv / json 这类纯文本直接读，非 UTF-8 时按 Windows 本地编码（GBK）解码；
//   - 旧版二进制格式（doc / xls / ppt 等）解析成本高、风险大，给出提示并引导用系统程序打开。
//
// 所有解析出来的文字都经过 HTML 转义，只由后端拼出受限标签，前端直接插入。

import (
	"archive/zip"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	docMaxFile     = 80 << 20 // 超过 80 MB 不做内嵌预览
	docMaxMedia    = 24 << 20 // 内嵌图片总预算
	docMaxOneMedia = 6 << 20  // 单张图片上限
	docMaxText     = 2 << 20  // 纯文本最多读 2 MB
	docMaxRows     = 600      // 表格预览行数上限
	docMaxCols     = 40       // 表格预览列数上限
	docMaxSlides   = 200      // 幻灯片页数上限
)

// DocPreview 是详情页文档预览的数据。
type DocPreview struct {
	Kind  string `json:"kind"`  // pdf / html / text / none
	HTML  string `json:"html"`  // kind=html 时的内容
	Text  string `json:"text"`  // kind=text 时的内容
	URL   string `json:"url"`   // kind=pdf 时的原始文件地址
	Ext   string `json:"ext"`   // 小写扩展名
	Note  string `json:"note"`  // 顶部提示（可空）
	Title string `json:"title"` // 显示用标题
}

// GetDocPreview 给详情页取文档预览内容。
func (a *App) GetDocPreview(id int64) (DocPreview, error) {
	var abs, name string
	if err := a.db.QueryRow("SELECT abs_path, name FROM files WHERE id = ?", id).Scan(&abs, &name); err != nil {
		return DocPreview{}, errors.New("文件记录不存在")
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		return DocPreview{}, errors.New("磁盘上的文件已不存在")
	}

	out := DocPreview{Ext: fileExt(name), Title: filepath.Base(name)}
	if st.Size() > docMaxFile {
		out.Kind = "none"
		out.Note = fmt.Sprintf("文件 %s，超过 %s，不做内嵌预览；可直接用系统程序打开。", humanBytes(st.Size()), humanBytes(docMaxFile))
		return out, nil
	}

	switch out.Ext {
	case "pdf":
		out.Kind = "pdf"
		out.URL = "/media/" + strconv.FormatInt(id, 10)
		return out, nil

	case "docx", "docm", "dotx", "dotm":
		h, err := docxToHTML(abs)
		if err != nil {
			out.Kind = "none"
			out.Note = "这个 Word 文档解析失败（可能损坏或加密）：" + err.Error()
			return out, nil
		}
		out.Kind, out.HTML = "html", h
		return out, nil

	case "xlsx", "xlsm", "xltx", "xltm":
		h, err := xlsxToHTML(abs)
		if err != nil {
			out.Kind = "none"
			out.Note = "这个 Excel 表格解析失败（可能损坏或加密）：" + err.Error()
			return out, nil
		}
		out.Kind, out.HTML = "html", h
		return out, nil

	case "pptx", "pptm", "potx", "potm", "ppsx", "ppsm":
		h, err := pptxToHTML(abs)
		if err != nil {
			out.Kind = "none"
			out.Note = "这个演示文稿解析失败（可能损坏或加密）：" + err.Error()
			return out, nil
		}
		out.Kind, out.HTML = "html", h
		return out, nil

	case "doc", "xls", "ppt":
		out.Kind = "none"
		out.Note = "这是 Office 旧版二进制格式（." + out.Ext + "），暂不支持内嵌预览。" +
			"用 Office/WPS 另存为 ." + out.Ext + "x 后即可在详情里直接看；现在可以先点下面的「用系统程序打开」。"
		return out, nil

	case "epub", "pages", "numbers", "key", "xmind", "psd", "ai", "sketch", "fig":
		out.Kind = "none"
		out.Note = "该格式（." + out.Ext + "）暂不支持内嵌预览，可用系统里对应的程序打开。"
		return out, nil

	case "zip", "rar", "7z", "tar", "gz", "bz2":
		out.Kind = "none"
		out.Note = "压缩包不做内嵌预览，点「打开所在文件夹」后解压即可。"
		return out, nil
	}

	// 其余按纯文本处理
	txt, err := readTextPreview(abs)
	if err != nil {
		out.Kind = "none"
		out.Note = "读取内容失败：" + err.Error()
		return out, nil
	}
	if looksBinary(txt) {
		out.Kind = "none"
		out.Note = "该文件看起来不是文本内容，暂不支持内嵌预览。"
		return out, nil
	}
	out.Kind, out.Text = "text", txt
	if out.Ext == "md" || out.Ext == "markdown" {
		out.HTML = markdownToHTML(txt)
		out.Kind = "html"
		out.Text = ""
	}
	return out, nil
}

// ---------- 文本 ----------

func readTextPreview(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, docMaxText+1)
	n, _ := io.ReadFull(f, buf)
	if n <= 0 {
		return "", nil
	}
	truncated := n > docMaxText
	if truncated {
		n = docMaxText
	}
	b := buf[:n]
	var s string
	if isUTF8ish(b) {
		s = string(b)
	} else {
		s = decodeANSI(b)
	}
	if truncated {
		s += "\n\n…（文件较大，只显示前 " + humanBytes(docMaxText) + "）"
	}
	return s, nil
}

func isUTF8ish(b []byte) bool {
	// 允许末尾被截断的多字节序列
	for i := 0; i < len(b); {
		c := b[i]
		if c < 0x80 {
			i++
			continue
		}
		var size int
		switch {
		case c&0xE0 == 0xC0:
			size = 2
		case c&0xF0 == 0xE0:
			size = 3
		case c&0xF8 == 0xF0:
			size = 4
		default:
			return false
		}
		if i+size > len(b) {
			return true
		}
		for j := 1; j < size; j++ {
			if b[i+j]&0xC0 != 0x80 {
				return false
			}
		}
		i += size
	}
	return true
}

func looksBinary(s string) bool {
	if s == "" {
		return false
	}
	bad := 0
	limit := len(s)
	if limit > 4096 {
		limit = 4096
	}
	for i := 0; i < limit; i++ {
		c := s[i]
		if c == 0 {
			return true
		}
		if c < 0x09 || (c > 0x0D && c < 0x20) {
			bad++
		}
	}
	return bad*20 > limit // 超过 5% 控制字符就当二进制
}

// markdownToHTML 做够用的 Markdown 渲染：标题、列表、引用、代码块、表格、粗斜体、行内代码、链接。
func markdownToHTML(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var b strings.Builder
	inCode, inList, inQuote := false, false, false
	var codeBuf []string

	closeList := func() {
		if inList {
			b.WriteString("</ul>")
			inList = false
		}
	}
	closeQuote := func() {
		if inQuote {
			b.WriteString("</blockquote>")
			inQuote = false
		}
	}
	flushCode := func() {
		b.WriteString(`<pre class="md-code"><code>`)
		b.WriteString(html.EscapeString(strings.Join(codeBuf, "\n")))
		b.WriteString("</code></pre>")
		codeBuf = nil
		inCode = false
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)

		if strings.HasPrefix(trim, "```") {
			if inCode {
				flushCode()
				continue
			}
			closeList()
			closeQuote()
			inCode = true
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, line)
			continue
		}

		// 表格：(| a | b |) + (|---|---|)
		if strings.HasPrefix(trim, "|") && i+1 < len(lines) && strings.Contains(lines[i+1], "---") {
			closeList()
			closeQuote()
			header := splitTableRow(trim)
			i++
			var tb strings.Builder
			tb.WriteString(`<table class="md-table"><tr>`)
			for _, c := range header {
				tb.WriteString("<th>" + mdInline(c) + "</th>")
			}
			tb.WriteString("</tr>")
			for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "|") {
				i++
				tb.WriteString("<tr>")
				for _, c := range splitTableRow(strings.TrimSpace(lines[i])) {
					tb.WriteString("<td>" + mdInline(c) + "</td>")
				}
				tb.WriteString("</tr>")
			}
			tb.WriteString("</table>")
			b.WriteString(tb.String())
			continue
		}

		if trim == "" {
			closeList()
			closeQuote()
			continue
		}

		if n := headingLevel(trim); n > 0 {
			closeList()
			closeQuote()
			txt := strings.TrimSpace(strings.TrimLeft(trim, "#"))
			fmt.Fprintf(&b, "<h%d>%s</h%d>", n, mdInline(txt), n)
			continue
		}

		if strings.HasPrefix(trim, "> ") || trim == ">" {
			closeList()
			if !inQuote {
				b.WriteString("<blockquote>")
				inQuote = true
			}
			b.WriteString(mdInline(strings.TrimPrefix(strings.TrimPrefix(trim, ">"), " ")))
			b.WriteString("<br>")
			continue
		}
		closeQuote()

		if strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ") || strings.HasPrefix(trim, "+ ") {
			if !inList {
				b.WriteString("<ul>")
				inList = true
			}
			b.WriteString("<li>" + mdInline(strings.TrimSpace(trim[2:])) + "</li>")
			continue
		}
		if isOrderedItem(trim) {
			if !inList {
				b.WriteString("<ul>")
				inList = true
			}
			b.WriteString("<li>" + mdInline(strings.TrimSpace(trim[strings.Index(trim, ".")+1:])) + "</li>")
			continue
		}
		closeList()

		if trim == "---" || trim == "***" {
			b.WriteString("<hr>")
			continue
		}
		b.WriteString("<p>" + mdInline(trim) + "</p>")
	}
	if inCode {
		flushCode()
	}
	closeList()
	closeQuote()
	return b.String()
}

func headingLevel(s string) int {
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n >= 1 && n <= 6 && n < len(s) && s[n] == ' ' {
		return n
	}
	return 0
}

func isOrderedItem(s string) bool {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(s) && s[i] == '.' && s[i+1] == ' '
}

func splitTableRow(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

// mdInline 处理行内标记，先转义再加标签。
func mdInline(s string) string {
	s = html.EscapeString(s)
	// 行内代码
	for {
		i := strings.Index(s, "`")
		if i < 0 {
			break
		}
		j := strings.Index(s[i+1:], "`")
		if j < 0 {
			break
		}
		code := s[i+1 : i+1+j]
		s = s[:i] + "<code>" + code + "</code>" + s[i+j+2:]
	}
	// 粗体 / 斜体
	s = replacePair(s, "**", "<b>", "</b>")
	s = replacePair(s, "__", "<b>", "</b>")
	s = replacePair(s, "*", "<i>", "</i>")
	s = replacePair(s, "_", "<i>", "</i>")
	// 链接 [text](url)
	for {
		i := strings.Index(s, "[")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "](")
		if j < 0 {
			break
		}
		k := strings.Index(s[i+j:], ")")
		if k < 0 {
			break
		}
		text := s[i+1 : i+j]
		url := s[i+j+2 : i+j+k]
		if !strings.HasPrefix(url, "http") {
			s = s[:i] + text + s[i+j+k+1:]
			continue
		}
		s = s[:i] + `<a href="` + url + `" target="_blank" rel="noreferrer">` + text + `</a>` + s[i+j+k+1:]
	}
	return s
}

func replacePair(s, mark, open, close string) string {
	for {
		i := strings.Index(s, mark)
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+len(mark):], mark)
		if j < 0 {
			return s
		}
		inner := s[i+len(mark) : i+len(mark)+j]
		if inner == "" {
			s = s[:i] + s[i+2*len(mark):]
			continue
		}
		s = s[:i] + open + inner + close + s[i+2*len(mark)+j:]
	}
}

// ---------- docx ----------

type relsFile struct {
	Items []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
		Type   string `xml:"Type,attr"`
	} `xml:"Relationship"`
}

// readRels 读 _rels 里的 rId → 目标路径（相对 base 目录）。
func readRels(z *zip.ReadCloser, relsPath string) map[string]string {
	out := map[string]string{}
	rc, err := z.Open(relsPath)
	if err != nil {
		return out
	}
	defer rc.Close()
	var rf relsFile
	if err := xml.NewDecoder(rc).Decode(&rf); err != nil {
		return out
	}
	for _, it := range rf.Items {
		out[it.ID] = it.Target
	}
	return out
}

func readZipEntry(z *zip.ReadCloser, name string) ([]byte, error) {
	name = strings.TrimPrefix(name, "/")
	rc, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func docxToHTML(path string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()

	docXML, err := readZipEntry(z, "word/document.xml")
	if err != nil {
		return "", errors.New("不是有效的 docx（缺少 word/document.xml）")
	}
	rels := readRels(z, "word/_rels/document.xml.rels")

	media := newMediaCache(z, "word/")
	dec := xml.NewDecoder(strings.NewReader(string(docXML)))

	var (
		b        strings.Builder
		inP      bool
		inRun    bool
		inText   bool
		inTbl    bool
		inCell   bool
		inRow    bool
		pStyle   string
		pAlign   string
		runB     bool
		runI     bool
		runU     bool
		para     strings.Builder
		cellText strings.Builder
		rows     [][]string
		row      []string
		colCount int
		skip     int // >0 时跳过（页眉页脚域代码、删除的修订等）
	)

	writeText := func(s string) {
		if inCell {
			cellText.WriteString(s)
		} else {
			para.WriteString(s)
		}
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return b.String(), nil // 部分损坏时保留已解析内容
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "instrText", "delText", "footnoteReference", "endnoteReference":
				skip++
			case "p":
				inP = true
				para.Reset()
				pStyle, pAlign = "", ""
				runB, runI, runU = false, false, false
				inText = false
			case "pStyle":
				pStyle = attrVal(t, "val")
			case "jc":
				pAlign = attrVal(t, "val")
			case "r":
				inRun = true
				runB, runI, runU = false, false, false
			case "b":
				runB = boolVal(t)
			case "i":
				runI = boolVal(t)
			case "u":
				runU = attrVal(t, "val") != "none"
			case "t":
				if inRun {
					inText = true
				}
			case "tab":
				if inRun {
					writeText("&emsp;")
				}
			case "br", "cr":
				writeText("<br>")
			case "blip":
				if rid := attrVal(t, "embed"); rid != "" {
					if rel, ok := rels[rid]; ok {
						if uri := media.dataURI(rel); uri != "" {
							writeText(`<img class="doc-img" src="` + uri + `" alt="">`)
						}
					}
				}
			case "tbl":
				inTbl = true
				rows = nil
				b.WriteString(`<table class="doc-table">`)
			case "tr":
				inRow = true
				row = nil
			case "tc":
				inCell = true
				cellText.Reset()
			case "tcPr":
			case "gridSpan":
				if v := attrVal(t, "val"); v != "" {
					if n, err := strconv.Atoi(v); err == nil && n > 1 {
						cellText.WriteString(strings.Repeat(" ", 0))
						_ = n
					}
				}
			}
		case xml.CharData:
			if inText && skip == 0 {
				writeText(html.EscapeString(string(t)))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "instrText", "delText", "footnoteReference", "endnoteReference":
				if skip > 0 {
					skip--
				}
			case "t":
				inText = false
			case "r":
				inRun = false
			case "p":
				if inP {
					// 段落结束：在单元格里就攒文字，否则输出
					if inCell {
						if cellText.Len() > 0 {
							cellText.WriteString("<br>")
						}
					} else if !inTbl {
						var head string
						switch {
						case strings.HasPrefix(pStyle, "Heading1"), pStyle == "Title":
							head = "h2"
						case strings.HasPrefix(pStyle, "Heading2"):
							head = "h3"
						case strings.HasPrefix(pStyle, "Heading3"):
							head = "h4"
						case strings.HasPrefix(pStyle, "Heading4"):
							head = "h5"
						}
						content := para.String()
						if content == "" && head == "" {
							b.WriteString(`<p class="doc-empty"></p>`)
						} else if head != "" {
							b.WriteString("<" + head + ">" + content + "</" + head + ">")
						} else {
							align := ""
							if pAlign == "center" {
								align = ` style="text-align:center"`
							} else if pAlign == "right" {
								align = ` style="text-align:right"`
							} else if pAlign == "both" || pAlign == "distribute" {
								align = ` style="text-align:justify"`
							}
							b.WriteString("<p" + align + ">" + content + "</p>")
						}
					}
					inP = false
				}
				_ = runB
				_ = runI
				_ = runU
			case "tc":
				if inCell {
					row = append(row, strings.TrimSuffix(cellText.String(), "<br>"))
					inCell = false
				}
			case "tr":
				if inRow {
					if len(row) > colCount {
						colCount = len(row)
					}
					rows = append(rows, row)
					inRow = false
				}
			case "tbl":
				for _, r := range rows {
					b.WriteString("<tr>")
					for _, c := range r {
						b.WriteString("<td>" + c + "</td>")
					}
					b.WriteString("</tr>")
				}
				b.WriteString("</table>")
				inTbl = false
			}
		}
	}

	// 文档级兜底：如果整个文档只有一个空段落且没有图片，提示可能为空白
	body := b.String()
	if strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(body, "<p class=\"doc-empty\"></p>", ""), "\n", "")) == "" {
		return `<p class="doc-empty">（这个文档没有可显示的文字内容）</p>`, nil
	}
	return body, nil
}

func attrVal(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func boolVal(t xml.StartElement) bool {
	v := attrVal(t, "val")
	if v == "" {
		return true
	}
	return v != "0" && v != "false" && v != "off"
}

// relID 取 r:id（关系 ID）。OOXML 里 id / r:id 同名，必须按命名空间区分，
// 否则会拿到 <p:sldId id="256" r:id="rId2"> 里的数字 256。
func relID(t xml.StartElement) string {
	for _, a := range t.Attr {
		if a.Name.Local == "id" && strings.Contains(a.Name.Space, "relationships") {
			return a.Value
		}
	}
	return ""
}

// mediaCache 把 zip 里的图片转成 data URI，并控制总量。
type mediaCache struct {
	z     *zip.ReadCloser
	base  string
	cache map[string]string
	used  int
}

func newMediaCache(z *zip.ReadCloser, base string) *mediaCache {
	return &mediaCache{z: z, base: base, cache: map[string]string{}}
}

func (m *mediaCache) dataURI(target string) string {
	if v, ok := m.cache[target]; ok {
		return v
	}
	name := target
	if !strings.HasPrefix(name, "/") {
		name = m.base + strings.TrimPrefix(target, "./")
	}
	name = strings.ReplaceAll(name, "\\", "/")
	if v, ok := m.cache[name]; ok {
		return v
	}
	data, err := readZipEntry(m.z, name)
	if err != nil {
		m.cache[target] = ""
		return ""
	}
	if len(data) == 0 || len(data) > docMaxOneMedia || m.used+len(data) > docMaxMedia {
		m.cache[target] = ""
		return ""
	}
	m.used += len(data)
	mime := mimeByExt(filepath.Ext(name))
	uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	m.cache[target] = uri
	m.cache[name] = uri
	return uri
}

func mimeByExt(ext string) string {
	switch strings.ToLower(strings.TrimPrefix(ext, ".")) {
	case "png":
		return "image/png"
	case "jpg", "jpeg", "jpe":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "bmp":
		return "image/bmp"
	case "webp":
		return "image/webp"
	case "svg":
		return "image/svg+xml"
	case "emf", "wmf":
		return "image/bmp"
	case "tif", "tiff":
		return "image/tiff"
	}
	return "application/octet-stream"
}

// ---------- xlsx ----------

func xlsxToHTML(path string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()

	var shared []string
	if data, err := readZipEntry(z, "xl/sharedStrings.xml"); err == nil {
		shared = parseSharedStrings(data)
	}

	// 工作簿里的 sheet 顺序与名称
	type sheetRef struct {
		Name string
		RID  string
	}
	var refs []sheetRef
	if data, err := readZipEntry(z, "xl/workbook.xml"); err == nil {
		dec := xml.NewDecoder(strings.NewReader(string(data)))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sheet" {
				refs = append(refs, sheetRef{Name: attrVal(se, "name"), RID: relID(se)})
			}
		}
	}
	rels := readRels(z, "xl/_rels/workbook.xml.rels")

	var b strings.Builder
	rendered := 0
	for _, ref := range refs {
		target := ""
		if ref.RID != "" {
			target = rels[ref.RID]
		}
		if target == "" {
			continue
		}
		name := "xl/" + strings.TrimPrefix(strings.ReplaceAll(target, "\\", "/"), "/")
		data, err := readZipEntry(z, name)
		if err != nil {
			continue
		}
		table := sheetToHTML(data, shared)
		rendered++
		b.WriteString(`<div class="sheet"><div class="sheet-name">` + html.EscapeString(ref.Name) + `</div>`)
		b.WriteString(table)
		b.WriteString(`</div>`)
		if rendered >= 10 {
			b.WriteString(`<p class="doc-note">（表格较多，只显示前 10 个工作表）</p>`)
			break
		}
	}
	if rendered == 0 {
		return "", errors.New("没读到工作表")
	}
	return b.String(), nil
}

func parseSharedStrings(data []byte) []string {
	var out []string
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var cur strings.Builder
	inSI, inT := false, false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				inSI = true
				cur.Reset()
			case "t":
				if inSI {
					inT = true
				}
			}
		case xml.CharData:
			if inT {
				cur.WriteString(string(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "si":
				if inSI {
					out = append(out, cur.String())
					inSI = false
				}
			}
		}
	}
	return out
}

func sheetToHTML(data []byte, shared []string) string {
	type cell struct {
		col int
		val string
	}
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var (
		b         strings.Builder
		rowNo     int
		cells     []cell
		curCol    int
		curType   string
		inV       bool
		inT       bool
		val       strings.Builder
		inlineTxt strings.Builder
		maxCol    int
	)
	b.WriteString(`<table class="doc-table sheet-table">`)
	flush := func() {
		if len(cells) == 0 {
			return
		}
		sort.Slice(cells, func(i, j int) bool { return cells[i].col < cells[j].col })
		b.WriteString("<tr>")
		last := 0
		for _, c := range cells {
			if c.col > docMaxCols {
				continue
			}
			for last+1 < c.col {
				b.WriteString("<td></td>")
				last++
			}
			b.WriteString("<td>" + html.EscapeString(c.val) + "</td>")
			last = c.col
		}
		b.WriteString("</tr>")
		cells = nil
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				rowNo++
				cells = nil
			case "c":
				ref := attrVal(t, "r")
				curCol = colIndex(ref)
				curType = attrVal(t, "t")
				val.Reset()
				inlineTxt.Reset()
			case "v":
				inV = true
			case "t":
				if curType == "inlineStr" {
					inT = true
				}
			}
		case xml.CharData:
			if inV {
				val.WriteString(string(t))
			}
			if inT {
				inlineTxt.WriteString(string(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				inT = false
			case "c":
				text := ""
				switch curType {
				case "s":
					if idx, err := strconv.Atoi(strings.TrimSpace(val.String())); err == nil && idx >= 0 && idx < len(shared) {
						text = shared[idx]
					}
				case "inlineStr":
					text = inlineTxt.String()
				case "b":
					if val.String() == "1" {
						text = "是"
					} else {
						text = "否"
					}
				default:
					text = val.String()
					// 数字保留原样，去掉无意义的小数尾巴
					if f, err := strconv.ParseFloat(text, 64); err == nil {
						if f == float64(int64(f)) && !strings.ContainsAny(text, "eE") {
							text = strconv.FormatInt(int64(f), 10)
						}
					}
				}
				text = strings.TrimSpace(text)
				if text != "" {
					cells = append(cells, cell{col: curCol, val: text})
					if curCol > maxCol {
						maxCol = curCol
					}
				}
			case "row":
				flush()
				if rowNo >= docMaxRows {
					b.WriteString(`<tr><td class="doc-more">…（只显示前 ` + strconv.Itoa(docMaxRows) + ` 行）</td></tr>`)
					b.WriteString("</table>")
					return b.String()
				}
			}
		}
	}
	flush()
	b.WriteString("</table>")
	return b.String()
}

// colIndex 把 "B12" 这样的单元格地址转成列号（A=1）。
func colIndex(ref string) int {
	n := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			n = n*26 + int(c-'A'+1)
		} else if c >= 'a' && c <= 'z' {
			n = n*26 + int(c-'a'+1)
		} else {
			break
		}
	}
	if n == 0 {
		n = 1
	}
	return n
}

// ---------- pptx ----------

func pptxToHTML(path string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()

	rels := readRels(z, "ppt/_rels/presentation.xml.rels")
	var order []string
	if data, err := readZipEntry(z, "ppt/presentation.xml"); err == nil {
		dec := xml.NewDecoder(strings.NewReader(string(data)))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
				if rid := relID(se); rid != "" {
					order = append(order, rid)
				}
			}
		}
	}
	// 没读到顺序就按文件名排序兜底
	if len(order) == 0 {
		for name := range map[string]bool{} {
			_ = name
		}
		for _, f := range z.File {
			if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
				// 保留 slides/ 这一层，否则下面拼出来的路径会变成 ppt/slideN.xml
				order = append(order, strings.TrimPrefix(f.Name, "ppt/"))
			}
		}
		sort.Slice(order, func(i, j int) bool { return naturalLess(order[i], order[j]) })
	}

	media := newMediaCache(z, "ppt/")
	var b strings.Builder
	shown := 0
	for i, key := range order {
		var slidePath, relPath string
		if strings.HasSuffix(key, ".xml") {
			slidePath = "ppt/" + strings.TrimPrefix(key, "/")
			relPath = "ppt/slides/_rels/" + strings.TrimSuffix(filepath.Base(key), ".xml") + ".xml.rels"
		} else {
			target := strings.ReplaceAll(rels[key], "\\", "/")
			slidePath = "ppt/" + strings.TrimPrefix(target, "/")
			relPath = "ppt/slides/_rels/" + strings.TrimSuffix(filepath.Base(target), ".xml") + ".xml.rels"
		}
		data, err := readZipEntry(z, slidePath)
		if err != nil {
			continue
		}
		srels := readRels(z, relPath)
		texts, imgs := parseSlide(data, srels, media)

		b.WriteString(`<div class="slide"><div class="slide-no">第 ` + strconv.Itoa(i+1) + ` 页</div>`)
		if len(imgs) > 0 {
			b.WriteString(`<div class="slide-imgs">`)
			for _, u := range imgs {
				b.WriteString(`<img class="doc-img" src="` + u + `" alt="">`)
			}
			b.WriteString(`</div>`)
		}
		if len(texts) > 0 {
			b.WriteString(`<div class="slide-text">`)
			for _, line := range texts {
				b.WriteString(`<p>` + html.EscapeString(line) + `</p>`)
			}
			b.WriteString(`</div>`)
		} else if len(imgs) == 0 {
			b.WriteString(`<p class="doc-empty">（这一页没有文字或图片）</p>`)
		}
		b.WriteString(`</div>`)
		shown++
		if shown >= docMaxSlides {
			b.WriteString(`<p class="doc-note">（页数较多，只显示前 ` + strconv.Itoa(docMaxSlides) + ` 页）</p>`)
			break
		}
	}
	if shown == 0 {
		return "", errors.New("没读到幻灯片")
	}
	return b.String(), nil
}

func parseSlide(data []byte, srels map[string]string, media *mediaCache) ([]string, []string) {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var texts, imgs []string
	var cur strings.Builder
	inT := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inT = true
			case "blip":
				if rid := attrVal(t, "embed"); rid != "" {
					if rel, ok := srels[rid]; ok {
						if uri := media.dataURI(rel); uri != "" {
							imgs = append(imgs, uri)
						}
					}
				}
			}
		case xml.CharData:
			if inT {
				cur.WriteString(string(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				s := strings.TrimSpace(cur.String())
				cur.Reset()
				if s != "" {
					texts = append(texts, s)
				}
			}
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		texts = append(texts, s)
	}
	return texts, imgs
}

func naturalLess(a, b string) bool {
	na, nb := trailingNumber(a), trailingNumber(b)
	if na != nb {
		return na < nb
	}
	return a < b
}

func trailingNumber(s string) int {
	i := len(s) - 1
	for i >= 0 && s[i] >= '0' && s[i] <= '9' {
		i--
	}
	if i == len(s)-1 {
		return 0
	}
	n, _ := strconv.Atoi(s[i+1:])
	return n
}
