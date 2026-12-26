package main

// 手机 App 的局域网接口测试：目录/文件列表、鉴权、下载字节、上传（含子目录与去重）。

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"io"
	"strconv"
)

// startTestMobileAPI 起一个真实监听的接口服务，返回 baseURL。
func startTestMobileAPI(t *testing.T, a *App) (string, func()) {
	t.Helper()
	info, err := a.StartMobileAPI()
	if err != nil {
		t.Fatalf("StartMobileAPI: %v", err)
	}
	base := "http://127.0.0.1:" + strconv.Itoa(info.Port)
	return base, func() { _, _ = a.StopMobileAPI() }
}

func mobileReq(t *testing.T, method, url string, body io.Reader, pair string, ctype string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if pair != "" {
		req.Header.Set("X-Ofy-Pair", pair)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestMobileAPI(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	// 造一个受管目录：根目录两个文件 + 一个子目录
	root := filepath.Join(t.TempDir(), "资料库")
	if err := os.MkdirAll(filepath.Join(root, "照片"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "说明.txt"), []byte("hello mobile"), 0o644); err != nil {
		t.Fatal(err)
	}
	makeJPEG(t, filepath.Join(root, "封面.jpg"), 40, 30)
	if err := os.WriteFile(filepath.Join(root, "照片", "a.txt"), []byte("in sub"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,0,0)",
		root, pathKey(root), "资料库", "linked")
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()
	if _, err := a.scanDir(dirID); err != nil {
		t.Fatalf("scanDir: %v", err)
	}

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	// 1) 探活不要配对码
	resp := mobileReq(t, "GET", base+"/m/ping", nil, "", "")
	if resp.StatusCode != 200 {
		t.Fatalf("ping: %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 2) 配对码不对必须 401
	resp = mobileReq(t, "GET", base+"/m/dirs", nil, "wrong", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("错误配对码应当 401，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 3) 目录列表
	resp = mobileReq(t, "GET", base+"/m/dirs", nil, pair, "")
	var dirsResp struct {
		Dirs []mobDir `json:"dirs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dirsResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(dirsResp.Dirs) != 1 || dirsResp.Dirs[0].Name != "资料库" {
		t.Fatalf("目录列表不对：%+v", dirsResp.Dirs)
	}

	// 4) 根层文件：只有本层两个，深层的不混进来
	resp = mobileReq(t, "GET", base+"/m/files?dirId="+strconv.FormatInt(dirID, 10), nil, pair, "")
	var filesResp struct {
		Items []mobFile `json:"items"`
		Total int       `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&filesResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if filesResp.Total != 2 {
		t.Fatalf("根层应当 2 个文件，实际 %d（%+v）", filesResp.Total, filesResp.Items)
	}

	// 5) 子目录
	resp = mobileReq(t, "GET", base+"/m/subdirs?dirId="+strconv.FormatInt(dirID, 10), nil, pair, "")
	var subsResp struct {
		Subs []SubDir `json:"subs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&subsResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(subsResp.Subs) != 1 || subsResp.Subs[0].Name != "照片" {
		t.Fatalf("子目录不对：%+v", subsResp.Subs)
	}

	// 6) 钻到子目录里只看到那一层的文件
	resp = mobileReq(t, "GET", base+"/m/files?dirId="+strconv.FormatInt(dirID, 10)+"&sub="+urlQuery("照片"), nil, pair, "")
	if err := json.NewDecoder(resp.Body).Decode(&filesResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if filesResp.Total != 1 || filesResp.Items[0].Name != "a.txt" {
		t.Fatalf("子目录列表不对：%+v", filesResp.Items)
	}

	// 7) 下载：字节要和磁盘一致
	resp = mobileReq(t, "GET", base+"/m/files?dirId="+strconv.FormatInt(dirID, 10), nil, pair, "")
	_ = json.NewDecoder(resp.Body).Decode(&filesResp)
	resp.Body.Close()
	var jpgID int64
	for _, it := range filesResp.Items {
		if it.Name == "封面.jpg" {
			jpgID = it.ID
		}
	}
	if jpgID == 0 {
		t.Fatal("没找到封面.jpg 的 id")
	}
	resp = mobileReq(t, "GET", base+"/m/download/"+strconv.FormatInt(jpgID, 10), nil, pair, "")
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	want, _ := os.ReadFile(filepath.Join(root, "封面.jpg"))
	if resp.StatusCode != 200 || !bytes.Equal(got, want) {
		t.Fatalf("下载内容不一致：status=%d got=%d want=%d", resp.StatusCode, len(got), len(want))
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("下载响应缺少 attachment：%q", cd)
	}

	// 8) 上传到根目录
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "手机拍的.txt")
	_, _ = fw.Write([]byte("uploaded from android"))
	mw.Close()
	resp = mobileReq(t, "POST", base+"/m/upload?dirId="+strconv.FormatInt(dirID, 10), &buf, pair, mw.FormDataContentType())
	var upResp struct {
		Count   int      `json:"count"`
		Saved   []string `json:"saved"`
		Skipped []map[string]string
	}
	if err := json.NewDecoder(resp.Body).Decode(&upResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if upResp.Count != 1 {
		t.Fatalf("上传应当存 1 个，实际 %+v", upResp)
	}
	if _, err := os.Stat(filepath.Join(root, "手机拍的.txt")); err != nil {
		t.Fatalf("上传的文件没落盘：%v", err)
	}

	// 9) 同一份内容再传一次 → 跳过，不存第二份
	buf.Reset()
	mw = multipart.NewWriter(&buf)
	fw, _ = mw.CreateFormFile("file", "另一个名字.txt")
	_, _ = fw.Write([]byte("uploaded from android"))
	mw.Close()
	resp = mobileReq(t, "POST", base+"/m/upload?dirId="+strconv.FormatInt(dirID, 10), &buf, pair, mw.FormDataContentType())
	if err := json.NewDecoder(resp.Body).Decode(&upResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if upResp.Count != 0 || len(upResp.Skipped) != 1 {
		t.Fatalf("重复内容应当跳过：%+v", upResp)
	}

	// 10) 上传到子目录：落盘位置和档案里的 rel_path 都要带层级
	buf.Reset()
	mw = multipart.NewWriter(&buf)
	fw, _ = mw.CreateFormFile("file", "sub.txt")
	_, _ = fw.Write([]byte("into sub folder"))
	mw.Close()
	resp = mobileReq(t, "POST", base+"/m/upload?dirId="+strconv.FormatInt(dirID, 10)+"&sub="+urlQuery("照片"), &buf, pair, mw.FormDataContentType())
	if err := json.NewDecoder(resp.Body).Decode(&upResp); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if upResp.Count != 1 {
		t.Fatalf("上传到子目录失败：%+v", upResp)
	}
	if _, err := os.Stat(filepath.Join(root, "照片", "sub.txt")); err != nil {
		t.Fatalf("子目录里没落盘：%v", err)
	}
	var rel string
	if err := a.db.QueryRow("SELECT rel_path FROM files WHERE name = 'sub.txt'").Scan(&rel); err != nil {
		t.Fatal(err)
	}
	if rel != "照片/sub.txt" {
		t.Fatalf("rel_path 应当是 照片/sub.txt，实际 %q", rel)
	}

	// 11) 路径穿越必须挡住
	resp = mobileReq(t, "POST", base+"/m/upload?dirId="+strconv.FormatInt(dirID, 10)+"&sub="+urlQuery("../逃出去"), strings.NewReader(""), pair, "multipart/form-data; boundary=x")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("路径穿越应当 400，实际 %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func urlQuery(s string) string { return url.QueryEscape(s) }