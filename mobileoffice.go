package main

// 手机端文档预览：/m/doc/<id>
//
// 解析完全复用桌面端 GetDocPreview：docx / xlsx / pptx 都是 OOXML（zip + XML），
// 用标准库解成 HTML；md 转 HTML；txt / sql / csv / json / 代码这类直接给纯文本；
// PDF 不解析，交给手机自己按页渲染（/m/download 或 /m/media 取原文件）。
//
// 手机内存比桌面紧，所以内嵌图片的 base64 一大就把 <img> 摘掉、只给文字，
// 免得一份带十张照片的 Word 把 WebView 撑爆。

import (
	"net/http"
	"regexp"
	"strings"
)

// 超过这个体积就不带内嵌图片（6 MB 的 base64 大概相当于 4.5 MB 原图）
const mobileDocMaxHTML = 6 << 20

type mobileDocResp struct {
	Kind  string `json:"kind"`  // html / text / pdf / none
	Title string `json:"title"` // 显示用标题
	Ext   string `json:"ext"`   // 小写扩展名
	Note  string `json:"note"`  // 顶部提示（可空）
	HTML  string `json:"html"`  // kind=html
	Text  string `json:"text"`  // kind=text
	Size  int64  `json:"size"`
}

var mobileDocImgTag = regexp.MustCompile(`(?is)<img[^>]*>`)

func (a *App) mobileDoc(w http.ResponseWriter, r *http.Request) {
	id, err := a.mobileLastID(r.URL.Path)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件 id 不对"})
		return
	}
	var size int64
	if err := a.db.QueryRow("SELECT size FROM files WHERE id = ?", id).Scan(&size); err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "文件记录不存在"})
		return
	}
	p, err := a.GetDocPreview(id)
	if err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	out := mobileDocResp{
		Kind:  p.Kind,
		Title: p.Title,
		Ext:   p.Ext,
		Note:  p.Note,
		HTML:  p.HTML,
		Text:  p.Text,
		Size:  size,
	}
	if p.Kind == "html" && len(out.HTML) > mobileDocMaxHTML {
		out.HTML = mobileDocImgTag.ReplaceAllString(out.HTML, "")
		hint := "文档里的图片较大，手机上省略了图片，文字是完整的。"
		if strings.TrimSpace(out.Note) == "" {
			out.Note = hint
		} else {
			out.Note = strings.TrimSpace(out.Note) + " " + hint
		}
	}
	mobileJSON(w, http.StatusOK, out)
}