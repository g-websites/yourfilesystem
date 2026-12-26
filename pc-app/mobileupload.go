package main

// 手机 App 的分片续传上传。
//
// 为什么要单独一套：一个 1 GB 的视频在手机上传到一半切后台/掉 Wi-Fi，
// 普通 multipart 只能从头再来一遍。这里改成「先问传到哪了，再从那个字节继续」：
//
//	POST /m/up/init    {dirId,sub,name,size,token} → {uploadId,offset}
//	PUT  /m/up/chunk   ?uploadId=&offset=  （body 是这一段原始字节）→ {offset}
//	POST /m/up/done    ?uploadId=          → {ok,name} 或 {ok,skipped}（内容重复）
//	DELETE /m/up/abort ?uploadId=
//
// uploadId 是按「文件夹 + 层级 + 文件名 + 大小 + 客户端 token」算出来的，所以
// 手机重试、甚至关掉 App 再打开，只要这几个值一样，init 就会读回已落盘的那段字节，
// 直接从断点继续——服务端不需要在内存里维护会话，程序重启也不丢进度。

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	mobileChunkMax  = 32 << 20 // 单次分片上限 32 MB
	mobileUploadMax = 8 << 30  // 单文件上限，和扫码上传一致
	mobileUploadTTL = 7 * 24 * time.Hour
)

type mobUploadMeta struct {
	DirID   int64  `json:"dirId"`
	Sub     string `json:"sub"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Token   string `json:"token"`
	Created int64  `json:"created"`
}

type mobUploadInitReq struct {
	DirID int64  `json:"dirId"`
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Token string `json:"token"`
}

func (a *App) mobUploadDir() (string, error) {
	dir := filepath.Join(a.dataDir, "tmp", "mobile-uploads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New("建不了临时目录：" + err.Error())
	}
	return dir, nil
}

func mobUploadKey(m mobUploadMeta) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d\x00%s\x00%s\x00%d\x00%s", m.DirID, m.Sub, m.Name, m.Size, m.Token)
	return hex.EncodeToString(h.Sum(nil))[:24]
}

func (a *App) mobUploadPaths(key string) (part, meta string, err error) {
	dir, err := a.mobUploadDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(dir, key+".part"), filepath.Join(dir, key+".json"), nil
}

// sweepMobUploads 顺手清掉放了太久没动静的残片，避免越堆越多。
func (a *App) sweepMobUploads(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-mobileUploadTTL)
	for _, e := range ents {
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
}

func (a *App) mobileUploadInit(w http.ResponseWriter, r *http.Request) {
	var req mobUploadInitReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "参数读不出来"})
		return
	}
	if req.DirID <= 0 {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 dirId"})
		return
	}
	if req.Size <= 0 {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件大小不对"})
		return
	}
	if req.Size > mobileUploadMax {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "单个文件超过 8 GB，电脑端不收"})
		return
	}
	sub, err := cleanMobileSub(req.Sub)
	if err != nil {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var root string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", req.DirID).Scan(&root); err != nil || root == "" {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "目标文件夹不存在"})
		return
	}
	target := root
	if sub != "" {
		target = filepath.Join(root, filepath.FromSlash(sub))
	}
	if !isInside(target, root) {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "目录层级不合法"})
		return
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "目标目录建不了：" + err.Error()})
		return
	}

	meta := mobUploadMeta{
		DirID: req.DirID, Sub: sub, Name: filepath.Base(req.Name),
		Size: req.Size, Token: req.Token, Created: time.Now().Unix(),
	}
	if meta.Name == "" || meta.Name == "." || meta.Name == string(filepath.Separator) {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "文件名不对"})
		return
	}
	key := mobUploadKey(meta)
	part, metaPath, err := a.mobUploadPaths(key)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	a.sweepMobUploads(filepath.Dir(part))

	var offset int64
	if st, err := os.Stat(part); err == nil {
		offset = st.Size()
		// 残片比声明的还大，说明不是同一个文件，从头来
		if offset > meta.Size {
			_ = os.Remove(part)
			offset = 0
		}
	}
	if b, err := json.Marshal(meta); err == nil {
		_ = os.WriteFile(metaPath, b, 0o644)
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"uploadId": key,
		"offset":   offset,
		"size":     meta.Size,
		"chunk":    mobileChunkMax,
	})
}

func (a *App) mobileUploadChunk(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("uploadId")
	offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if key == "" {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 uploadId"})
		return
	}
	part, metaPath, err := a.mobUploadPaths(key)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "这次上传已经过期，请重新开始"})
		return
	}
	var meta mobUploadMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "上传信息坏了，请重新开始"})
		return
	}

	var cur int64
	if st, err := os.Stat(part); err == nil {
		cur = st.Size()
	}
	if offset != cur {
		// 手机记的进度和服务端对不上（重试、并发）：把真实进度告诉它，让它自己对齐
		mobileJSON(w, http.StatusConflict, map[string]interface{}{"offset": cur, "error": "进度对不上，按 offset 继续"})
		return
	}
	if offset >= meta.Size {
		mobileJSON(w, http.StatusOK, map[string]interface{}{"offset": offset})
		return
	}

	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "写不了临时文件：" + err.Error()})
		return
	}
	limit := int64(mobileChunkMax)
	if remain := meta.Size - offset; remain < limit {
		limit = remain
	}
	written, copyErr := io.Copy(f, io.LimitReader(r.Body, limit))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		if copyErr == nil {
			copyErr = closeErr
		}
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "接收中断：" + copyErr.Error()})
		return
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{"offset": offset + written, "size": meta.Size})
}

func (a *App) mobileUploadDone(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("uploadId")
	if key == "" {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 uploadId"})
		return
	}
	part, metaPath, err := a.mobUploadPaths(key)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "这次上传已经过期，请重新开始"})
		return
	}
	var meta mobUploadMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "上传信息坏了，请重新开始"})
		return
	}
	st, err := os.Stat(part)
	if err != nil {
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "没有找到上传的临时文件"})
		return
	}
	if st.Size() != meta.Size {
		mobileJSON(w, http.StatusConflict, map[string]interface{}{
			"offset": st.Size(), "size": meta.Size,
			"error": "还没传完，继续传剩下的",
		})
		return
	}

	// 整份文件算 MD5：和扫码上传同一套去重口径
	f, err := os.Open(part)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "读不了临时文件"})
		return
	}
	sum := md5.New()
	_, copyErr := io.Copy(sum, f)
	_ = f.Close()
	if copyErr != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "算指纹失败：" + copyErr.Error()})
		return
	}
	digest := hex.EncodeToString(sum.Sum(nil))

	var root string
	_ = a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", meta.DirID).Scan(&root)
	target := root
	if meta.Sub != "" {
		target = filepath.Join(root, filepath.FromSlash(meta.Sub))
	}
	if root == "" || !isInside(target, root) {
		_ = os.Remove(part)
		_ = os.Remove(metaPath)
		mobileJSON(w, http.StatusNotFound, map[string]string{"error": "目标文件夹不存在了"})
		return
	}

	if dupID, dupName := a.findSameContent(meta.DirID, digest, meta.Size); dupID > 0 {
		_ = os.Remove(part)
		_ = os.Remove(metaPath)
		mobileJSON(w, http.StatusOK, map[string]interface{}{
			"ok": true, "skipped": true, "count": 0,
			"name": dupName, "reason": "这个文件夹里已经有内容一样的文件了",
		})
		return
	}

	final := uniquePath(target, meta.Name)
	if err := os.Rename(part, final); err != nil {
		// 跨盘或占用时退回复制
		if err2 := copyFileTo(part, final); err2 != nil {
			mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存失败：" + err.Error()})
			return
		}
		_ = os.Remove(part)
	}
	_ = os.Remove(metaPath)

	item, err := a.registerUploadedFile(meta.DirID, final, meta.Sub, "upload", meta.Size, time.Now().Unix(), digest)
	if err != nil {
		mobileJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	log.Printf("mobile upload done: %s (%d bytes, %s)", filepath.Base(final), meta.Size, key)
	mobileJSON(w, http.StatusOK, map[string]interface{}{
		"ok": true, "count": 1, "name": item.Name, "id": item.ID, "size": item.Size,
	})
}

func (a *App) mobileUploadAbort(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("uploadId")
	if key == "" {
		mobileJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少 uploadId"})
		return
	}
	part, metaPath, err := a.mobUploadPaths(key)
	if err == nil {
		_ = os.Remove(part)
		_ = os.Remove(metaPath)
	}
	mobileJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

// copyFileTo 是同盘 Rename 失败时的兜底（跨卷、被占用）。
func copyFileTo(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}
