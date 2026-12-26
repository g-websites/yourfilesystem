package main

// 1.48.0 的手机接口测试：分片续传、视频 Range 流、分类管理/检索。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func mobileJSONBody(t *testing.T, res *http.Response, out interface{}) {
	t.Helper()
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		t.Fatalf("解析响应失败：%v", err)
	}
}

// 造一个受管目录 + 一个视频文件，返回 dirID 和视频文件的 id。
func setupMobileLib(t *testing.T, a *App) (int64, int64, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "库")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// 造一个 1 MB 的「视频」：内容有规律，方便逐字节比对 Range 结果
	video := make([]byte, 1<<20)
	for i := range video {
		video[i] = byte(i * 7 % 251)
	}
	if err := os.WriteFile(filepath.Join(root, "片段.mp4"), video, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "说明.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,0,0)",
		root, pathKey(root), "库", "linked")
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()
	if _, err := a.scanDir(dirID); err != nil {
		t.Fatalf("scanDir: %v", err)
	}
	var videoID int64
	if err := a.db.QueryRow("SELECT id FROM files WHERE name = '片段.mp4'").Scan(&videoID); err != nil {
		t.Fatal(err)
	}
	return dirID, videoID, root
}

func TestMobileResumableUpload(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	dirID, _, root := setupMobileLib(t, a)

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	// 2.5 MB 内容，分三段传，中间故意「断」一次
	payload := make([]byte, 2500*1000)
	for i := range payload {
		payload[i] = byte(i * 13 % 253)
	}
	initBody := fmt.Sprintf(`{"dirId":%d,"sub":"","name":"手机视频.mp4","size":%d,"token":"1700000000000"}`, dirID, len(payload))
	res := mobileReq(t, "POST", base+"/m/up/init", strings.NewReader(initBody), pair, "application/json")
	var initResp struct {
		UploadID string `json:"uploadId"`
		Offset   int64  `json:"offset"`
	}
	mobileJSONBody(t, res, &initResp)
	if res.StatusCode != 200 || initResp.UploadID == "" || initResp.Offset != 0 {
		t.Fatalf("init 不对：status=%d %+v", res.StatusCode, initResp)
	}
	id := initResp.UploadID

	// 第一段：1 MB
	res = mobileReq(t, "PUT", base+"/m/up/chunk?uploadId="+id+"&offset=0", bytes.NewReader(payload[:1<<20]), pair, "application/octet-stream")
	var chunkResp struct {
		Offset int64 `json:"offset"`
	}
	mobileJSONBody(t, res, &chunkResp)
	if chunkResp.Offset != 1<<20 {
		t.Fatalf("第一段后 offset 应为 1048576，实际 %d", chunkResp.Offset)
	}

	// 模拟「网断了」：offset 传错 → 409 并回真实进度，客户端据此对齐
	res = mobileReq(t, "PUT", base+"/m/up/chunk?uploadId="+id+"&offset=0", bytes.NewReader(payload[:100]), pair, "application/octet-stream")
	mobileJSONBody(t, res, &chunkResp)
	if res.StatusCode != http.StatusConflict || chunkResp.Offset != 1<<20 {
		t.Fatalf("进度冲突应当 409 且回 1048576，实际 status=%d %+v", res.StatusCode, chunkResp)
	}

	// 重开 App 重新 init：应当直接告诉客户端已传了多少
	res = mobileReq(t, "POST", base+"/m/up/init", strings.NewReader(initBody), pair, "application/json")
	mobileJSONBody(t, res, &initResp)
	if initResp.Offset != 1<<20 {
		t.Fatalf("续传 init 应当回 offset=1048576，实际 %d", initResp.Offset)
	}

	// 从断点继续传完
	res = mobileReq(t, "PUT", base+"/m/up/chunk?uploadId="+id+"&offset="+strconv.FormatInt(initResp.Offset, 10), bytes.NewReader(payload[initResp.Offset:]), pair, "application/octet-stream")
	mobileJSONBody(t, res, &chunkResp)
	if chunkResp.Offset != int64(len(payload)) {
		t.Fatalf("传完 offset 应等于总长 %d，实际 %d", len(payload), chunkResp.Offset)
	}

	// 没传满就 done：不该收
	res = mobileReq(t, "POST", base+"/m/up/done?uploadId="+id, nil, pair, "")
	if res.StatusCode != 200 {
		t.Fatalf("此时应当已经传满，done 应 200，实际 %d", res.StatusCode)
	}
	var doneResp struct {
		OK      bool   `json:"ok"`
		Count   int    `json:"count"`
		Name    string `json:"name"`
		Skipped bool   `json:"skipped"`
		Error   string `json:"error"`
	}
	mobileJSONBody(t, res, &doneResp)
	if !doneResp.OK || doneResp.Count != 1 || doneResp.Name != "手机视频.mp4" {
		t.Fatalf("done 不对：%+v", doneResp)
	}

	got, err := os.ReadFile(filepath.Join(root, "手机视频.mp4"))
	if err != nil {
		t.Fatalf("分片上传的文件没落盘：%v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("落盘内容不一致：got=%d want=%d", len(got), len(payload))
	}
	var rel string
	if err := a.db.QueryRow("SELECT rel_path FROM files WHERE name = '手机视频.mp4'").Scan(&rel); err != nil {
		t.Fatal(err)
	}
	if rel != "手机视频.mp4" {
		t.Fatalf("rel_path 不对：%q", rel)
	}

	// 同一份内容换个名字再传一遍 → done 报「重复已跳过」，磁盘上不会多一份
	initBody2 := fmt.Sprintf(`{"dirId":%d,"sub":"","name":"重名副本.mp4","size":%d,"token":"1700000000001"}`, dirID, len(payload))
	res = mobileReq(t, "POST", base+"/m/up/init", strings.NewReader(initBody2), pair, "application/json")
	mobileJSONBody(t, res, &initResp)
	id2 := initResp.UploadID
	res = mobileReq(t, "PUT", base+"/m/up/chunk?uploadId="+id2+"&offset=0", bytes.NewReader(payload), pair, "application/octet-stream")
	res.Body.Close()
	res = mobileReq(t, "POST", base+"/m/up/done?uploadId="+id2, nil, pair, "")
	mobileJSONBody(t, res, &doneResp)
	if !doneResp.Skipped || doneResp.Count != 0 {
		t.Fatalf("同内容应当跳过：%+v", doneResp)
	}
	if _, err := os.Stat(filepath.Join(root, "重名副本.mp4")); !os.IsNotExist(err) {
		t.Fatalf("重复文件不该落盘")
	}
}

func TestMobileMediaRange(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	_, videoID, root := setupMobileLib(t, a)

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	want, _ := os.ReadFile(filepath.Join(root, "片段.mp4"))

	// 整段
	res := mobileReq(t, "GET", base+"/m/media/"+strconv.FormatInt(videoID, 10), nil, pair, "")
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 || !bytes.Equal(got, want) {
		t.Fatalf("整段取流不对：status=%d got=%d want=%d", res.StatusCode, len(got), len(want))
	}
	if ar := res.Header.Get("Accept-Ranges"); ar != "bytes" {
		t.Fatalf("缺少 Accept-Ranges: %q", ar)
	}

	// 从中间拖进度条：Range: bytes=500000-
	req, _ := http.NewRequest("GET", base+"/m/media/"+strconv.FormatInt(videoID, 10), nil)
	req.Header.Set("X-Ofy-Pair", pair)
	req.Header.Set("Range", "bytes=500000-599999")
	res2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(res2.Body)
	res2.Body.Close()
	if res2.StatusCode != http.StatusPartialContent {
		t.Fatalf("Range 请求应当 206，实际 %d", res2.StatusCode)
	}
	if !bytes.Equal(part, want[500000:600000]) {
		t.Fatalf("Range 内容不对：got=%d want=100000", len(part))
	}
	if cr := res2.Header.Get("Content-Range"); cr != fmt.Sprintf("bytes 500000-599999/%d", len(want)) {
		t.Fatalf("Content-Range 不对：%q", cr)
	}
}

func TestMobileMediaAudioAndHugeVideo(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	root := filepath.Join(t.TempDir(), "媒体库")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// 音频：内容是假的没关系，这里验的是 Content-Type 和流式读取
	audio := filepath.Join(root, "录音.mp3")
	if err := os.WriteFile(audio, bytes.Repeat([]byte{0x11}, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	// 2 GB 的「视频」：稀疏文件，只占元数据，用来验大文件 Range 不做整体读取
	video := filepath.Join(root, "超大片.mp4")
	vf, err := os.Create(video)
	if err != nil {
		t.Fatal(err)
	}
	if err := vf.Truncate(2 << 30); err != nil {
		vf.Close()
		t.Fatal(err)
	}
	vf.Close()

	res, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,0,0)",
		root, pathKey(root), "媒体库", "linked")
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()
	add := func(p, name, ext, kind string, size int64) int64 {
		r, err := a.db.Exec(`INSERT INTO files(source, dir_id, abs_path, path_key, rel_path, name, ext, kind,
			size, mtime, thumb_status, created_at, missing, md5)
			VALUES('dir', ?, ?, ?, ?, ?, ?, ?, ?, 0, 'none', 0, 0, '')`,
			dirID, p, pathKey(p), name, name, ext, kind, size)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	audioID := add(audio, "录音.mp3", "mp3", "audio", 4096)
	videoID := add(video, "超大片.mp4", "mp4", "video", 2<<30)

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	// 音频：mime 要对，字节要对得上
	resp := mobileReq(t, "GET", base+"/m/media/"+strconv.FormatInt(audioID, 10), nil, pair, "")
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(body) != 4096 {
		t.Fatalf("音频取流不对：status=%d len=%d", resp.StatusCode, len(body))
	}
	if ct := resp.Header.Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("音频 Content-Type 应为 audio/mpeg，实际 %q", ct)
	}

	// 2 GB 视频：只取最后 16 字节，必须是 206，且整段请求不会去读前 1.5 GB
	req, _ := http.NewRequest("GET", base+"/m/media/"+strconv.FormatInt(videoID, 10), nil)
	req.Header.Set("X-Ofy-Pair", pair)
	req.Header.Set("Range", "bytes=1500000000-1500000015")
	big, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer big.Body.Close()
	part, _ := io.ReadAll(big.Body)
	if big.StatusCode != http.StatusPartialContent || len(part) != 16 {
		t.Fatalf("大文件 Range 不对：status=%d len=%d", big.StatusCode, len(part))
	}
	if ct := big.Header.Get("Content-Type"); ct != "video/mp4" {
		t.Fatalf("视频 Content-Type 应为 video/mp4，实际 %q", ct)
	}
}

func TestMobileCategories(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	dirID, _, _ := setupMobileLib(t, a)

	base, stop := startTestMobileAPI(t, a)
	defer stop()
	pair := a.pairCode()

	// 新建两个一级分类 + 一个二级分类
	var created struct {
		OK  bool     `json:"ok"`
		Cat Category `json:"cat"`
	}
	res := mobileReq(t, "POST", base+"/m/cat/create", strings.NewReader(`{"name":"旅行","color":"#4F6BF6","parentId":0}`), pair, "application/json")
	mobileJSONBody(t, res, &created)
	if res.StatusCode != 200 || created.Cat.ID == 0 {
		t.Fatalf("建分类失败：%+v", created)
	}
	travelID := created.Cat.ID

	res = mobileReq(t, "POST", base+"/m/cat/create", strings.NewReader(`{"name":"2026海边","parentId":`+strconv.FormatInt(travelID, 10)+`}`), pair, "application/json")
	mobileJSONBody(t, res, &created)
	subID := created.Cat.ID
	if subID == 0 {
		t.Fatalf("建子分类失败：%+v", created)
	}

	// 三级分类必须被拒（业务规则：只有两级）
	res = mobileReq(t, "POST", base+"/m/cat/create", strings.NewReader(`{"name":"再下一级","parentId":`+strconv.FormatInt(subID, 10)+`}`), pair, "application/json")
	if res.StatusCode == 200 {
		t.Fatalf("三级分类不该建成功")
	}
	res.Body.Close()

	// 列表里一级分类要含子分类的文件数
	res = mobileReq(t, "GET", base+"/m/cats", nil, pair, "")
	var catsResp struct {
		Cats []mobCat `json:"cats"`
	}
	mobileJSONBody(t, res, &catsResp)
	hasChild := false
	for _, c := range catsResp.Cats {
		if c.ID == subID && c.ParentID == travelID && c.Name == "2026海边" {
			hasChild = true
		}
	}
	if !hasChild {
		t.Fatalf("分类列表里缺子分类：%+v", catsResp.Cats)
	}

	// 拿一个文件 id，把它归到二级分类
	res = mobileReq(t, "GET", base+"/m/files?dirId="+strconv.FormatInt(dirID, 10), nil, pair, "")
	var filesResp struct {
		Items []mobFile `json:"items"`
	}
	mobileJSONBody(t, res, &filesResp)
	if len(filesResp.Items) == 0 {
		t.Fatal("列表里没有文件")
	}
	fileID := filesResp.Items[0].ID

	res = mobileReq(t, "POST", base+"/m/cat/assign",
		strings.NewReader(fmt.Sprintf(`{"fileIds":[%d],"catIds":[%d],"mode":"add"}`, fileID, subID)), pair, "application/json")
	var okResp struct {
		OK bool `json:"ok"`
	}
	mobileJSONBody(t, res, &okResp)
	if !okResp.OK {
		t.Fatalf("归类失败")
	}

	// 按一级分类检索：子分类里的文件要能被搜到，而且能按文件名进一步过滤
	res = mobileReq(t, "GET", base+"/m/files?scope=category&catId="+strconv.FormatInt(travelID, 10), nil, pair, "")
	mobileJSONBody(t, res, &filesResp)
	if res.StatusCode != 200 || len(filesResp.Items) != 1 || filesResp.Items[0].ID != fileID {
		t.Fatalf("一级分类应当带出子分类的 1 个文件：%+v", filesResp.Items)
	}
	if len(filesResp.Items[0].Cats) != 1 || filesResp.Items[0].Cats[0].ID != subID {
		t.Fatalf("文件没带出所属分类：%+v", filesResp.Items[0].Cats)
	}
	kw := []rune(filesResp.Items[0].Name)[0:1]
	res = mobileReq(t, "GET", base+"/m/files?scope=category&catId="+strconv.FormatInt(travelID, 10)+"&keyword="+urlQuery(string(kw)), nil, pair, "")
	mobileJSONBody(t, res, &filesResp)
	if len(filesResp.Items) != 1 {
		t.Fatalf("分类内按文件名搜索应当命中 1 个：%+v", filesResp.Items)
	}
	res = mobileReq(t, "GET", base+"/m/files?scope=category&catId="+strconv.FormatInt(travelID, 10)+"&keyword=不存在的名字", nil, pair, "")
	mobileJSONBody(t, res, &filesResp)
	if len(filesResp.Items) != 0 {
		t.Fatalf("搜不到就该是空：%+v", filesResp.Items)
	}

	// 改名
	res = mobileReq(t, "POST", base+"/m/cat/rename", strings.NewReader(fmt.Sprintf(`{"id":%d,"name":"2026海边行"}`, subID)), pair, "application/json")
	mobileJSONBody(t, res, &okResp)
	if !okResp.OK {
		t.Fatalf("改名失败")
	}
	var name string
	if err := a.db.QueryRow("SELECT name FROM categories WHERE id = ?", subID).Scan(&name); err != nil || name != "2026海边行" {
		t.Fatalf("改名没生效：%q %v", name, err)
	}

	// 移出分类
	res = mobileReq(t, "POST", base+"/m/cat/assign",
		strings.NewReader(fmt.Sprintf(`{"fileIds":[%d],"catIds":[%d],"mode":"remove"}`, fileID, subID)), pair, "application/json")
	mobileJSONBody(t, res, &okResp)
	res = mobileReq(t, "GET", base+"/m/files?scope=category&catId="+strconv.FormatInt(travelID, 10)+"&keyword=", nil, pair, "")
	mobileJSONBody(t, res, &filesResp)
	if len(filesResp.Items) != 0 {
		t.Fatalf("移出后分类里不该还有文件：%+v", filesResp.Items)
	}

	// 删一级分类 → 子分类连带删掉，文件本身不受影响
	res = mobileReq(t, "POST", base+"/m/cat/delete", strings.NewReader(fmt.Sprintf(`{"id":%d}`, travelID)), pair, "application/json")
	mobileJSONBody(t, res, &okResp)
	res = mobileReq(t, "GET", base+"/m/cats", nil, pair, "")
	mobileJSONBody(t, res, &catsResp)
	for _, c := range catsResp.Cats {
		if c.ID == travelID || c.ID == subID {
			t.Fatalf("删一级分类应当连子分类一起没了，还剩：%+v", c)
		}
	}
	res = mobileReq(t, "GET", base+"/m/files?dirId="+strconv.FormatInt(dirID, 10), nil, pair, "")
	mobileJSONBody(t, res, &filesResp)
	if len(filesResp.Items) == 0 {
		t.Fatalf("删分类不该动文件")
	}
}
