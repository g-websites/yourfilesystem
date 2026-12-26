package main

// 文件操作：文档预览页（/preview/<id>）与重命名。
//
// 预览页单独做成一个完整 HTML 页面，由前端用 iframe 嵌进预览窗口：
//   - 样式自成一体（白纸排版、900px 居中），不和主界面的 CSS 打架；
//   - 带 CSP，只允许内联样式和 data: 图片，不执行任何脚本；
//   - PDF 直接把原始字节按 application/pdf 发出去，交给 WebView2 内置阅读器；
//   - docx / xlsx / pptx / 文本复用 docpreview.go 的解析结果。

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ---------- /preview/<id> ----------

func (a *App) servePreview(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.URL.Path, "/preview/")
	raw = strings.TrimSuffix(raw, "/")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var abs, name string
	if err := a.db.QueryRow("SELECT abs_path, name FROM files WHERE id = ?", id).Scan(&abs, &name); err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writePreviewPage(w, name, "none", "", "打不开这个文件", "磁盘上的文件读取失败，可能已被移动或删除。")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		writePreviewPage(w, name, "none", "", "打不开这个文件", "这不是一个可以预览的文件。")
		return
	}

	// PDF 直接给浏览器内置阅读器（支持 Range，翻大文件不用整份读进内存）
	if fileExt(name) == "pdf" {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(name))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=300")
		http.ServeContent(w, r, name, st.ModTime(), f)
		return
	}

	pv, err := a.GetDocPreview(id)
	if err != nil {
		writePreviewPage(w, name, "none", "", "预览失败", html.EscapeString(err.Error()))
		return
	}
	switch pv.Kind {
	case "html":
		writePreviewPage(w, name, "html", pv.HTML, "", html.EscapeString(pv.Note))
	case "text":
		writePreviewPage(w, name, "text", pv.Text, "", html.EscapeString(pv.Note))
	default:
		writePreviewPage(w, name, "none", "", escapeOr(pv.Ext, "这个文件")+" 暂时不能在这里预览",
			html.EscapeString(escapeOr(pv.Note, "文件已经建档在磁盘上，可以用对应软件打开。")))
	}
}

func escapeOr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// writePreviewPage 拼一张自包含的预览页。title 是文件名，note 是顶部提示（已转义）。
func writePreviewPage(w http.ResponseWriter, name, mode, body, title, note string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:")
	w.Header().Set("Cache-Control", "private, max-age=120")

	if title == "" {
		title = name
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>`)
	b.WriteString(html.EscapeString(name))
	b.WriteString(`</title><style>`)
	b.WriteString(previewPageCSS(mode))
	b.WriteString(`</style></head><body class="m-`)
	b.WriteString(mode)
	b.WriteString(`">`)
	if note != "" {
		b.WriteString(`<div class="pv-note">` + note + `</div>`)
	}
	switch mode {
	case "html":
		b.WriteString(`<div class="wrap">` + body + `</div>`)
	case "text":
		b.WriteString(`<div class="wrap"><pre>` + html.EscapeString(body) + `</pre></div>`)
	default:
		b.WriteString(`<div class="msg"><div class="msg-icon">📄</div><div class="msg-title">` +
			html.EscapeString(title) + `</div><div class="msg-detail">` + note + `</div></div>`)
	}
	b.WriteString(`</body></html>`)
	_, _ = w.Write([]byte(b.String()))
}

func previewPageCSS(mode string) string {
	base := `*{box-sizing:border-box}
html,body{margin:0;padding:0;background:#f3f5f9;color:#232a36;
 font-family:"Microsoft YaHei","PingFang SC","Segoe UI",system-ui,sans-serif;font-size:14px;line-height:1.8}
.wrap{max-width:920px;margin:0 auto;padding:30px 40px 64px;background:#fff;min-height:100vh;
 box-shadow:0 0 0 1px rgba(20,30,60,.06)}
h1,h2,h3,h4,h5,h6{margin:1.1em 0 .5em;line-height:1.4;font-weight:700;color:#1a2233}
h1{font-size:24px}h2{font-size:21px}h3{font-size:18px}h4{font-size:16px}h5,h6{font-size:14.5px}
p{margin:.55em 0}
strong,b{font-weight:700}
table{border-collapse:collapse;margin:.9em 0;font-size:13px;max-width:100%}
td,th{border:1px solid #d8dee9;padding:6px 9px;vertical-align:top;text-align:left}
th{background:#f3f6fb;font-weight:600}
img{max-width:100%;height:auto;display:block;margin:.6em 0;border-radius:4px}
pre{margin:0;white-space:pre-wrap;word-break:break-word;
 font-family:"Cascadia Mono",Consolas,monospace;font-size:12.5px;line-height:1.75}
.pv-note{position:sticky;top:0;z-index:5;background:#fff8eb;border-bottom:1px solid #f5e0b7;
 color:#8a5a10;font-size:12.5px;padding:8px 40px}
.msg{display:flex;flex-direction:column;align-items:center;justify-content:center;min-height:80vh;
 text-align:center;gap:12px;color:#5b6678}
.msg-icon{font-size:54px}
.msg-title{font-size:17px;font-weight:700;color:#26303f}
.msg-detail{font-size:13px;color:#6b7688;line-height:1.9;max-width:540px}
`
	if mode == "html" {
		base += `.slide{background:#fff;border-radius:10px;box-shadow:0 2px 14px rgba(20,30,60,.08);
 margin:18px 0;padding:26px 30px;position:relative;min-height:200px}
.slide-no{position:absolute;right:14px;bottom:10px;font-size:11.5px;color:#a8b1c0}
.slide h2{margin-top:0}
.sheet{margin:0 0 26px}
.sheet-name{display:inline-block;font-size:12px;color:#4b5668;background:#eef2fa;
 border:1px solid #dde4f2;border-radius:6px;padding:2px 9px;margin:0 0 8px}
`
	}
	return base
}

// ---------- 重命名 ----------

// RenameFile 就地重命名磁盘上的文件，并同步档案。
// 只允许在文件所在目录内改名，不允许带路径；重名会直接报错，不自动加后缀。
func (a *App) RenameFile(id int64, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("文件名不能为空")
	}
	if len([]rune(newName)) > 180 {
		return errors.New("文件名太长了（最多 180 个字符）")
	}
	if strings.ContainsAny(newName, `/\:*?"<>|`) {
		return errors.New(`文件名不能包含 \ / : * ? " < > | 这些字符`)
	}
	for _, r := range newName {
		if r < 32 {
			return errors.New("文件名不能包含换行或制表符")
		}
	}
	if newName == "." || newName == ".." {
		return errors.New("这个文件名不可用")
	}

	var abs, oldName string
	if err := a.db.QueryRow("SELECT abs_path, name FROM files WHERE id = ?", id).Scan(&abs, &oldName); err != nil {
		return errors.New("文件档案不存在")
	}
	if newName == oldName {
		return nil
	}
	dir := filepath.Dir(abs)
	target := filepath.Join(dir, newName)
	if strings.EqualFold(target, abs) {
		return nil
	}
	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("这个文件夹里已经有「%s」了，换个名字试试", newName)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("检查新文件名失败：%v", err)
	}
	if _, err := os.Lstat(abs); err != nil {
		return errors.New("磁盘上找不到这个文件，可能已被移动或删除；可以先「重新扫描」文件夹")
	}
	if err := os.Rename(abs, target); err != nil {
		return fmt.Errorf("重命名失败：%v", err)
	}

	// 档案同步：路径、文件名、扩展名、类型、大小、修改时间；图片/视频重新生成缩略图
	size := int64(0)
	mtime := int64(0)
	if st, err := os.Stat(target); err == nil {
		size = st.Size()
		mtime = st.ModTime().Unix()
	}
	rel := ""
	var dirID int64
	if err := a.db.QueryRow("SELECT COALESCE(dir_id, 0) FROM files WHERE id = ?", id).Scan(&dirID); err == nil && dirID > 0 {
		var root string
		if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", dirID).Scan(&root); err == nil {
			if r, err := filepath.Rel(root, target); err == nil {
				// 层级路径统一用 / 分隔，和扫描建档时保持一致
				rel = filepath.ToSlash(r)
			}
		}
	}
	ext := fileExt(newName)
	kind := kindOf(newName)
	if _, err := a.db.Exec(`UPDATE files SET abs_path = ?, path_key = ?, name = ?, ext = ?, kind = ?,
		size = ?, mtime = ?, rel_path = ?, thumb_status = 'pending', thumb_mtime = 0, thumb_bytes = 0, thumb_used = 0, missing = 0
		WHERE id = ?`, target, pathKey(target), newName, ext, kind, size, mtime, rel, id); err != nil {
		// 改名已经成功，档案没写进去：把文件改回去，保证「界面显示 = 磁盘内容」
		_ = os.Rename(target, abs)
		return fmt.Errorf("档案更新失败，已把文件名改回去：%v", err)
	}
	if kind == "image" || kind == "video" {
		a.enqueueThumb(id)
	}
	a.emit("files:changed", nil)
	return nil
}
