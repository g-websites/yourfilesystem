package main

// 手机端的分类管理：两级分类（分类 → 子分类），文件和分类是多对多的。
//
//	GET  /m/cats          列出全部分类（顺带算好「含子分类」的文件数）
//	POST /m/cat/create    {name,parentId,color}
//	POST /m/cat/rename    {id,name,color}
//	POST /m/cat/delete    {id}
//	POST /m/cat/assign    {fileIds,catIds,mode}  mode=add/remove/set/clear
//
// 分类本身的最大两级、重名、长度等规则都复用电脑端已有的校验，手机端不另立一套。

import (
	"encoding/json"
	"io"
	"net/http"
)

type mobCat struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	ParentID int64  `json:"parentId"`
	Direct   int    `json:"direct"` // 这个分类自己挂了多少文件
	Count    int    `json:"count"`  // 含子分类一共多少文件
}

func (a *App) mobileCats(w http.ResponseWriter, r *http.Request) {
	cats, err := a.listCategories()
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	out := make([]mobCat, 0, len(cats))
	byID := make(map[int64]*mobCat, len(cats))
	for _, c := range cats {
		out = append(out, mobCat{
			ID: c.ID, Name: c.Name, Color: c.Color, ParentID: c.ParentID,
			Direct: c.Count, Count: c.Count,
		})
	}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}
	// 一级分类的数字要含子分类，手机上看到的「12 个文件」才对得上点进去的结果
	for i := range out {
		if out[i].ParentID == 0 {
			continue
		}
		if p := byID[out[i].ParentID]; p != nil {
			p.Count += out[i].Count
		}
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{"cats": out})
}

func decodeMobJSON(r *http.Request, v interface{}) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func (a *App) mobileCatCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "要用 POST"})
		return
	}
	var req struct {
		Name     string `json:"name"`
		ParentID int64  `json:"parentId"`
		Color    string `json:"color"`
	}
	if err := decodeMobJSON(r, &req); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "参数读不出来"})
		return
	}
	cat, err := a.CreateCategory(req.Name, req.Color, req.ParentID)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.emit("categories:changed", nil)
	mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "cat": cat})
}

func (a *App) mobileCatRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "要用 POST"})
		return
	}
	var req struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := decodeMobJSON(r, &req); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "参数读不出来"})
		return
	}
	if err := a.UpdateCategory(req.ID, req.Name, req.Color); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.emit("categories:changed", nil)
	mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) mobileCatDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "要用 POST"})
		return
	}
	var req struct {
		ID int64 `json:"id"`
	}
	if err := decodeMobJSON(r, &req); err != nil || req.ID <= 0 {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少分类 id"})
		return
	}
	if err := a.DeleteCategory(req.ID); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.emit("categories:changed", nil)
	mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func (a *App) mobileCatAssign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		mobileJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "要用 POST"})
		return
	}
	var req struct {
		FileIDs []int64 `json:"fileIds"`
		CatIDs  []int64 `json:"catIds"`
		Mode    string  `json:"mode"`
	}
	if err := decodeMobJSON(r, &req); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "参数读不出来"})
		return
	}
	if len(req.FileIDs) == 0 {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "没有选中文件"})
		return
	}
	mode := req.Mode
	if mode == "" {
		mode = "add"
	}
	switch mode {
	case "add", "remove", "set", "clear":
	default:
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "mode 只能是 add/remove/set/clear"})
		return
	}
	if mode != "clear" && len(req.CatIDs) == 0 {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "没有选中分类"})
		return
	}
	if err := a.AssignCategories(req.FileIDs, req.CatIDs, mode); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.emit("files:changed", nil)
	a.emit("categories:changed", nil)
	mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "files": len(req.FileIDs), "mode": mode})
}
