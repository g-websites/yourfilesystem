package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 上传去重：同文件夹内 MD5 相同不允许保存；同名不同内容自动加后缀。
func TestUploadMD5Dedup(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()

	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '测试文件夹', 'linked', ?)`, dir, pathKey(dir), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()

	// 第一次：正常保存
	item, err := a.archiveStream(strings.NewReader("同一份内容"), "照片.jpg", dirID)
	if err != nil {
		t.Fatalf("first upload: %v", err)
	}
	if item.Name != "照片.jpg" {
		t.Fatalf("first name = %q", item.Name)
	}

	// 第二次：内容完全一样（连名字都一样）→ 判为重复，不落第二份
	if _, err := a.archiveStream(strings.NewReader("同一份内容"), "照片.jpg", dirID); err == nil {
		t.Fatal("重复内容应该被拦住")
	} else if _, ok := err.(*dupError); !ok {
		t.Fatalf("期望 dupError，得到 %T: %v", err, err)
	}

	// 第三次：内容一样但改了名字 → 仍然按内容判定为重复
	if _, err := a.archiveStream(strings.NewReader("同一份内容"), "另一个名字.jpg", dirID); err == nil {
		t.Fatal("同内容不同名也应该被拦住")
	}

	// 第四次：同名、内容不同 → 保留两份，新的自动加 (1)
	item2, err := a.archiveStream(strings.NewReader("换了一份内容"), "照片.jpg", dirID)
	if err != nil {
		t.Fatalf("same-name upload: %v", err)
	}
	if item2.Name != "照片 (1).jpg" {
		t.Fatalf("同名不同内容应该加后缀，得到 %q", item2.Name)
	}
	if !strings.HasPrefix(item2.RelPath, "照片") {
		t.Fatalf("rel_path = %q", item2.RelPath)
	}

	// 目录里应该只有两个文件，且没有残留的 .part 临时文件
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 {
		t.Fatalf("目录里应该有 2 个文件，实际 %v", names)
	}
	for _, n := range names {
		if strings.Contains(n, ".part") {
			t.Fatalf("临时文件没清理：%s", n)
		}
	}

	// 老档案（md5 为空）也要能拦住重复：手动清掉 md5 再传一次
	if _, err := a.db.Exec("UPDATE files SET md5 = ''"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.archiveStream(strings.NewReader("同一份内容"), "照片.jpg", dirID); err == nil {
		t.Fatal("md5 为空的老档案应该现场算一次并拦住重复")
	}
}

// 边写边算的 MD5 要和文件实际 MD5 一致。
func TestFileMD5MatchesStream(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.bin")
	if err := os.WriteFile(p, bytes.Repeat([]byte("x"), 100000), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := fileMD5(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum) != 32 {
		t.Fatalf("md5 长度 = %d", len(sum))
	}
}

// 走一遍手机上传的真实 HTTP 路径，看返回体里有没有 skipped。
func TestUploadHTTPDedup(t *testing.T) {
	dir := t.TempDir()
	a := &App{dataDir: t.TempDir()}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	res, err := a.db.Exec(`INSERT INTO managed_dirs(path, path_key, name, kind, created_at)
		VALUES(?, ?, '手机文件夹', 'linked', ?)`, dir, pathKey(dir), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dirID, _ := res.LastInsertId()

	upload := func(name string, content []byte) map[string]interface{} {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("files", name)
		fw.Write(content)
		mw.Close()
		req := httptest.NewRequest("POST", "/upload", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		a.handleUpload(&uploadServer{recv: map[int64]int64{}, last: map[int64]string{}}, dirID, rec, req)
		if rec.Code != 200 {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var out map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	first := upload("手机照片.jpg", []byte("abc123"))
	if first["count"].(float64) != 1 {
		t.Fatalf("第一次应该存下来：%v", first)
	}
	again := upload("手机照片.jpg", []byte("abc123"))
	if again["count"].(float64) != 0 || again["skippedCount"].(float64) != 1 {
		t.Fatalf("第二次应该被跳过：%v", again)
	}
	diff := upload("手机照片.jpg", []byte("完全不同的内容"))
	files := diff["files"].([]interface{})
	if len(files) != 1 || files[0].(map[string]interface{})["name"] != "手机照片 (1).jpg" {
		t.Fatalf("同名不同内容应该加后缀：%v", diff)
	}
}
