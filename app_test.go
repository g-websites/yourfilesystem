package main

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func makeJPEG(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x % 255), uint8(y % 255), 160, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	a := NewApp(assets)
	a.dataDir = t.TempDir()
	a.dataRoot = filepath.Join(t.TempDir(), "startup-root")
	a.thumbDir = filepath.Join(a.dataDir, "thumbs")
	if err := os.MkdirAll(a.thumbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.initDB(); err != nil {
		t.Fatal(err)
	}
	a.testSkipLicenseGate = true
	return a
}

func TestCoreFlow(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	lib := filepath.Join(t.TempDir(), "我的资料")
	if err := os.MkdirAll(filepath.Join(lib, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	jpgBytes := makeJPEG(t, filepath.Join(lib, "照片A.jpg"), 1600, 1200)
	makeJPEG(t, filepath.Join(lib, "子目录", "照片B.jpg"), 800, 600)
	pngFile, _ := os.Create(filepath.Join(lib, "截图.png"))
	png.Encode(pngFile, image.NewRGBA(image.Rect(0, 0, 300, 200)))
	pngFile.Close()
	os.WriteFile(filepath.Join(lib, "说明.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(lib, ".DS_Store"), []byte("x"), 0o644)

	if _, err := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, created_at) VALUES(?,?,?,?)",
		lib, pathKey(lib), "我的资料", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	n, err := a.scanDir(1)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	// 递归建档：根层 3 个 + 子目录里的照片B（.DS_Store 跳过）
	if n != 4 {
		t.Fatalf("scan count = %d, want 4", n)
	}

	res, err := a.ListFiles(ListQuery{Scope: "all", Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 4 {
		t.Fatalf("total = %d, want 4", res.Total)
	}
	if res.Items[0].DirName != "我的资料" {
		t.Fatalf("unexpected item: %+v", res.Items[0])
	}
	var subPicRel string
	for _, it := range res.Items {
		if it.Name == "照片B.jpg" {
			subPicRel = it.RelPath
		}
	}
	if subPicRel != "子目录/照片B.jpg" {
		t.Fatalf("子目录文件的 rel_path = %q, want %q", subPicRel, "子目录/照片B.jpg")
	}

	// 一层一层看：根层只看根层文件，子目录用 subPath 进去看
	rootRes, err := a.ListFiles(ListQuery{Scope: "dir", DirID: 1, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if rootRes.Total != 3 {
		t.Fatalf("根层文件数 = %d, want 3", rootRes.Total)
	}
	subRes, err := a.ListFiles(ListQuery{Scope: "dir", DirID: 1, SubPath: "子目录", Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if subRes.Total != 1 || subRes.Items[0].Name != "照片B.jpg" {
		t.Fatalf("子目录内应有 1 个文件（照片B），实际 %d 个", subRes.Total)
	}
	// 关键词搜索要跨层（在整棵目录树里搜）
	kwRes, err := a.ListFiles(ListQuery{Scope: "dir", DirID: 1, Keyword: "照片B", Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if kwRes.Total != 1 {
		t.Fatalf("跨层搜索命中 = %d, want 1", kwRes.Total)
	}
	subs, err := a.ListSubDirs(1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 || subs[0].Name != "子目录" || subs[0].Count != 1 || subs[0].TotalSize <= 0 {
		t.Fatalf("子文件夹列表异常: %+v", subs)
	}

	// 图片缩略图
	var imgID int64
	for _, it := range res.Items {
		if it.Name == "照片A.jpg" {
			imgID = it.ID
		}
	}
	if imgID == 0 {
		t.Fatal("未找到照片A")
	}
	a.processThumb(imgID)
	thumbFile := filepath.Join(a.thumbDir, strconv.FormatInt(imgID, 10)+".jpg")
	if st, err := os.Stat(thumbFile); err != nil || st.Size() == 0 {
		t.Fatalf("缩略图未生成: %v", err)
	}
	var status string
	if err := a.db.QueryRow("SELECT thumb_status FROM files WHERE id = ?", imgID).Scan(&status); err != nil || status != "ready" {
		t.Fatalf("thumb status = %s err=%v", status, err)
	}

	// 视频缩略图（有 ffmpeg 时）
	if ff := a.findFFmpeg(); ff != "" {
		videoPath := filepath.Join(lib, "片段.mp4")
		cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi",
			"-i", "testsrc=duration=1:size=320x240:rate=10", videoPath)
		hideWindow(cmd)
		if err := cmd.Run(); err == nil {
			if _, err := a.scanDir(1); err != nil {
				t.Fatal(err)
			}
			var vid int64
			a.db.QueryRow("SELECT id FROM files WHERE name = '片段.mp4'").Scan(&vid)
			if vid > 0 {
				a.processThumb(vid)
				var vs string
				a.db.QueryRow("SELECT thumb_status FROM files WHERE id = ?", vid).Scan(&vs)
				if vs != "ready" {
					t.Logf("视频缩略图状态 = %s（不阻断测试）", vs)
				} else if st, err := os.Stat(filepath.Join(a.thumbDir, strconv.FormatInt(vid, 10)+".jpg")); err != nil || st.Size() == 0 {
					t.Logf("视频缩略图文件异常: %v", err)
				}
			}
		}
	}

	// 分类与子分类
	cat, err := a.CreateCategory("测试分类", "#f0564a", 0)
	if err != nil {
		t.Fatal(err)
	}
	child, err := a.CreateCategory("子分类", "#1aa06d", cat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.CreateCategory("子分类", "#1aa06d", cat.ID); err == nil {
		t.Fatal("同一层级下重名分类应被拒绝")
	}
	if err := a.AssignCategories([]int64{imgID}, []int64{child.ID}, "add"); err != nil {
		t.Fatal(err)
	}
	// 父分类的列表要包含子分类里的文件
	cres, err := a.ListFiles(ListQuery{Scope: "category", CategoryID: cat.ID, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if cres.Total != 1 {
		t.Fatalf("父分类内文件数 = %d, want 1", cres.Total)
	}
	got, _ := a.GetFile(imgID)
	if len(got.Categories) != 1 || got.Categories[0].Name != "子分类" {
		t.Fatalf("分类绑定异常: %+v", got.Categories)
	}
	if err := a.AssignCategories([]int64{imgID}, []int64{child.ID}, "remove"); err != nil {
		t.Fatal(err)
	}
	if err := a.AssignCategories([]int64{imgID}, []int64{child.ID}, "set"); err != nil {
		t.Fatal(err)
	}
	// 删除父分类时，子分类一并删除
	if err := a.DeleteCategory(cat.ID); err != nil {
		t.Fatal(err)
	}
	var leftCats int
	a.db.QueryRow("SELECT COUNT(*) FROM categories WHERE id IN (?,?)", cat.ID, child.ID).Scan(&leftCats)
	if leftCats != 0 {
		t.Fatalf("删除分类后仍残留 %d 条子分类", leftCats)
	}

	// 新建文件夹 + 手机上传直接落到该文件夹
	root := t.TempDir()
	folder, err := a.CreateFolder(root, "手机相册")
	if err != nil {
		t.Fatal(err)
	}
	if folder.Kind != "created" || folder.Path != filepath.Join(root, "手机相册") {
		t.Fatalf("新建文件夹异常: %+v", folder)
	}

	// 新建文件夹可以自选位置（父目录由用户挑）
	pickParent := filepath.Join(t.TempDir(), "自选位置")
	if err := os.MkdirAll(pickParent, 0o755); err != nil {
		t.Fatal(err)
	}
	picked, err := a.CreateFolder(pickParent, "旅行 2026")
	if err != nil {
		t.Fatalf("自选位置新建失败: %v", err)
	}
	if picked.Path != filepath.Join(pickParent, "旅行 2026") {
		t.Fatalf("自选位置路径 = %s, want %s", picked.Path, filepath.Join(pickParent, "旅行 2026"))
	}
	if st, err := os.Stat(picked.Path); err != nil || !st.IsDir() {
		t.Fatal("自选位置的文件夹没有真正建出来")
	}
	if _, err := a.CreateFolder(filepath.Join(pickParent, "不存在"), "x"); err == nil {
		t.Fatal("父目录不存在时应报错")
	}
	item, err := a.archiveStream(bytes.NewReader(jpgBytes), "手机照片.jpg", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(item.AbsPath) != folder.Path {
		t.Fatalf("上传落点 = %s, want %s", filepath.Dir(item.AbsPath), folder.Path)
	}
	if item.Source != "upload" || item.Kind != "image" || item.DirID != folder.ID {
		t.Fatalf("归档记录异常: %+v", item)
	}
	if _, err := os.Stat(item.AbsPath); err != nil {
		t.Fatal("归档文件未落盘")
	}
	// 同一个文件夹里再来一份内容完全相同的：判为重复，不再存第二份
	if _, err := a.archiveStream(bytes.NewReader(jpgBytes), "手机照片.jpg", folder.ID); err == nil {
		t.Fatal("内容相同的文件应该被判定为重复")
	}
	ures, err := a.ListFiles(ListQuery{Scope: "dir", DirID: folder.ID, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if ures.Total != 1 {
		t.Fatalf("文件夹内文件数 = %d, want 1", ures.Total)
	}
	if err := a.RescanDir(folder.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)

	// 移除记录不删磁盘文件
	before := item.AbsPath
	if err := a.DeleteFiles([]int64{item.ID}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(before); err != nil {
		t.Fatal("移除档案时误删了磁盘文件")
	}

	// 手机上传的文件（不在任何"根目录"下）勾选删除磁盘文件时，要真的删掉
	extra, err := a.archiveStream(bytes.NewReader(append(append([]byte{}, jpgBytes...), 0x0a)), "要删掉的.jpg", folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteFiles([]int64{extra.ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(extra.AbsPath); !os.IsNotExist(err) {
		t.Fatalf("勾选删除磁盘文件后上传文件仍存在: %v", err)
	}
	// 接管目录里的原文件，删除时同样从磁盘真删（保留 说明.txt 给后面的扫描用例）
	var libFileID int64
	if err := a.db.QueryRow("SELECT id FROM files WHERE dir_id = 1 AND source = 'dir' AND name <> '说明.txt' LIMIT 1").Scan(&libFileID); err != nil {
		t.Fatal(err)
	}
	var libPath string
	_ = a.db.QueryRow("SELECT abs_path FROM files WHERE id = ?", libFileID).Scan(&libPath)
	if err := a.DeleteFiles([]int64{libFileID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(libPath); !os.IsNotExist(err) {
		t.Fatalf("删除后磁盘上的原文件还在: %v", err)
	}

	// 目录里的文件消失后，档案记录随之清理
	os.Remove(filepath.Join(lib, "说明.txt"))
	if _, err := a.scanDir(1); err != nil {
		t.Fatal(err)
	}
	var left int
	a.db.QueryRow("SELECT COUNT(*) FROM files WHERE name = '说明.txt'").Scan(&left)
	if left != 0 {
		t.Fatalf("已删除的文件档案未清理，剩余 %d 条", left)
	}
	res2, _ := a.ListFiles(ListQuery{Scope: "dir", DirID: 1, Page: 1, PageSize: 50})
	var alive int
	a.db.QueryRow("SELECT COUNT(*) FROM files WHERE dir_id = 1 AND missing = 0").Scan(&alive)
	if res2.Total != alive {
		t.Fatalf("列表数量 %d 与有效记录 %d 不一致", res2.Total, alive)
	}
}

func TestMigrateLegacyDB(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	legacy := []string{
		`CREATE TABLE categories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE COLLATE NOCASE,
			color TEXT NOT NULL DEFAULT '#4f6bf6',
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE managed_dirs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			path TEXT NOT NULL, path_key TEXT NOT NULL UNIQUE, name TEXT NOT NULL,
			created_at INTEGER NOT NULL DEFAULT 0, last_scan_at INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO categories(name, color, sort_order, created_at) VALUES('老分类', '#f0564a', 0, 1)`,
		`INSERT INTO categories(name, color, sort_order, created_at) VALUES('老分类2', '#1aa06d', 1, 1)`,
		`INSERT INTO managed_dirs(path, path_key, name, created_at, last_scan_at) VALUES('D:\audios', 'd:\audios', 'audios', 1, 0)`,
	}
	for _, s := range legacy {
		if _, err := raw.Exec(s); err != nil {
			t.Fatalf("legacy schema: %v", err)
		}
	}
	raw.Close()

	a := NewApp(assets)
	a.dataDir = dir
	a.thumbDir = filepath.Join(dir, "thumbs")
	if err := a.initDB(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	defer a.db.Close()
	if !hasColumn(a.db, "categories", "parent_id") {
		t.Fatal("categories 缺少 parent_id")
	}
	if !hasColumn(a.db, "managed_dirs", "kind") {
		t.Fatal("managed_dirs 缺少 kind")
	}
	cats, err := a.listCategories()
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[0].Name != "老分类" || cats[0].ParentID != 0 {
		t.Fatalf("迁移后分类异常: %+v", cats)
	}
	dirs, err := a.listDirs()
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 || dirs[0].Kind != "linked" {
		t.Fatalf("迁移后目录异常: %+v", dirs)
	}
	// 迁移后仍可建子分类
	child, err := a.CreateCategory("新子类", "#4f6bf6", cats[0].ID)
	if err != nil || child.ParentID != cats[0].ID {
		t.Fatalf("迁移后无法建子分类: %v %+v", err, child)
	}
}

// v1.2.3：1.1 时代的上传文件没有文件夹归属，会变成「索引里有、界面上找不到」的幽灵档案。
func TestAdoptOrphanUploads(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()

	// 造一条 1.1 风格的遗留记录：文件按年/月堆在旧归档目录，dir_id 为空
	root := t.TempDir()
	old := filepath.Join(root, "files", "2026", "12")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(old, "旅行清单.txt")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if _, err := a.db.Exec(`INSERT INTO files(source, dir_id, abs_path, path_key, rel_path, name, ext, kind, size, mtime,
		thumb_status, created_at, missing) VALUES('upload', NULL, ?, ?, '2026/12/旅行清单.txt', '旅行清单.txt', '.txt', 'doc', 5, ?, 'none', ?, 0)`,
		p, pathKey(p), now, now); err != nil {
		t.Fatal(err)
	}
	_, _ = a.db.Exec("DELETE FROM settings WHERE key = 'orphans_adopted'")

	if err := a.adoptOrphanFiles(); err != nil {
		t.Fatal(err)
	}
	dirs, err := a.listDirs()
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 {
		t.Fatalf("遗留文件应被归入一个可见文件夹，实际 %d 个: %+v", len(dirs), dirs)
	}
	if dirs[0].Kind != "linked" || !strings.Contains(dirs[0].Name, "2026-12") {
		t.Fatalf("文件夹名/类型不对: %+v", dirs[0])
	}
	res, err := a.ListFiles(ListQuery{Scope: "dir", DirID: dirs[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 1 || res.Items[0].Name != "旅行清单.txt" {
		t.Fatalf("归位后应能在文件夹里看到它，实际: %+v", res)
	}
	if res.Items[0].Source != "upload" {
		t.Fatalf("来源应保持 upload，才能真删磁盘文件: %+v", res.Items[0])
	}

	// 只做一次：再跑一遍不重复建文件夹
	if err := a.adoptOrphanFiles(); err != nil {
		t.Fatal(err)
	}
	if dirs2, _ := a.listDirs(); len(dirs2) != 1 {
		t.Fatalf("重复执行不应新增文件夹，实际 %d 个", len(dirs2))
	}

	// 删除档案时（source=upload）磁盘文件随之删除
	if err := a.DeleteFiles([]int64{res.Items[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("手机上传的遗留文件真删后磁盘文件应消失")
	}
}

func TestUploadHTTPServer(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	root := t.TempDir()
	folder, err := a.CreateFolder(root, "手机相册")
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.ensureUploadServer()
	if err != nil {
		t.Fatalf("server: %v", err)
	}
	defer a.stopUpload()
	token := s.tokenFor(a, folder.ID)

	jpg := makeJPEG(t, filepath.Join(t.TempDir(), "src.jpg"), 320, 240)
	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	fw, _ := mw.CreateFormFile("file", "海边.jpg")
	fw.Write(jpg)
	mw.Close()
	resp, err := http.Post(s.base+"/u/"+token+"/upload", mw.FormDataContentType(), body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("upload status = %d", resp.StatusCode)
	}
	listing, err := a.ListFiles(ListQuery{Scope: "dir", DirID: folder.ID, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if listing.Total != 1 || listing.Items[0].Name != "海边.jpg" {
		t.Fatalf("上传后文件夹内容异常: %+v", listing.Items)
	}
	if filepath.Dir(listing.Items[0].AbsPath) != folder.Path {
		t.Fatalf("上传落点 = %s, want %s", listing.Items[0].AbsPath, folder.Path)
	}
	if st := a.sessionFor(folder.ID).Received; st != 1 {
		t.Fatalf("接收计数 = %d, want 1", st)
	}

	page, err := http.Get(s.base + "/u/" + token)
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if !strings.Contains(string(html), "手机相册") || !strings.Contains(string(html), appVersion) {
		t.Fatalf("手机页面缺少目标文件夹或版本号")
	}

	bad, err := http.Get(s.base + "/u/deadbeef")
	if err == nil {
		bad.Body.Close()
		if bad.StatusCode != 404 {
			t.Fatalf("未知 token 应返回 404，实际 %d", bad.StatusCode)
		}
	}
}
func TestRevealCommandLine(t *testing.T) {
	// 打开"所在文件夹"：给 explorer 一条带引号的完整目录路径
	cases := map[string]string{
		`C:\Users\me\Documents`:               `explorer.exe "C:\Users\me\Documents"`,
		`C:\Users\me\My Files`:                `explorer.exe "C:\Users\me\My Files"`,
		`C:\Users\me\Documents\只为你管理\2026\12`: `explorer.exe "C:\Users\me\Documents\只为你管理\2026\12"`,
	}
	for in, want := range cases {
		if got := dirCommandLine(in); got != want {
			t.Fatalf("dirCommandLine(%q) = %q, want %q", in, got, want)
		}
	}
	// 路径里混进引号时必须剔除，否则命令行会被提前闭合
	if got := dirCommandLine(`C:\a"b\c`); strings.Count(got, `"`) != 2 {
		t.Fatalf("引号未清理: %q", got)
	}
}

func TestPlayVideoUsesBundledMpv(t *testing.T) {
	// 1.51.0 起构建不再随包复制 mpv，dist 里没有就跳过（和 TestPluginDetectsMpvInPluginsDir 同口径）
	if _, err := os.Stat(filepath.Join("dist", "plugins", "mpv", "mpv.exe")); err != nil {
		t.Skip("dist 里没有 mpv，跳过")
	}
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = `D:\project2026\filesystem\dist`

	video := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(video, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, "clip.mp4", "mp4", "video", 4, time.Now().Unix(), video, pathKey(video), "dir", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()

	if got := a.findMpv(); got == "" {
		t.Fatalf("应能在程序目录的 mpv 子目录里找到 mpv，实际没找到")
	}
	by, err := a.PlayVideo(id)
	if err != nil {
		t.Fatalf("用内置播放器播放失败: %v", err)
	}
	if by != "mpv" {
		t.Fatalf("有 mpv 时应该用 mpv，实际 %q", by)
	}
	if _, err := a.PlayVideo(999999); err == nil {
		t.Fatalf("不存在的文件应报错")
	}

	// 找不到 mpv 时，PlayVideo 不再拦着让用户装插件，而是转给系统播放器
	a2 := newTestApp(t)
	defer a2.db.Close()
	a2.exeDirOverride = t.TempDir()
	if p := a2.findMpv(); p != "" {
		t.Fatalf("空目录里不该找到 mpv，得到 %s", p)
	}
}

// 没有 mpv 插件时：直接交给系统默认播放器，不再报「请先装插件」。
func TestPlayVideoFallsBackToSystemPlayer(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	a.exeDirOverride = t.TempDir() // 插件目录为空
	if p := a.findMpv(); p != "" {
		t.Skip("这台电脑装了 mpv，测不到降级路径：" + p)
	}

	// 换掉真实的 shell 打开，免得单测真的弹出播放器窗口
	var opened string
	oldOpen := openPathFn
	defer func() { openPathFn = oldOpen }()
	openPathFn = func(p string) error { opened = p; return nil }

	video := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(video, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, "clip.mp4", "mp4", "video", 4, time.Now().Unix(), video, pathKey(video), "dir", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()

	by, err := a.PlayVideo(id)
	if err != nil {
		t.Fatalf("没有 mpv 时不该失败，应该转给系统播放器：%v", err)
	}
	if by != "system" {
		t.Fatalf("没有 mpv 时应该报 system，实际 %q", by)
	}
	if opened != video {
		t.Fatalf("应该把原文件交给系统播放器，实际打开了 %q", opened)
	}
	// 系统播放器不是我们起的子进程，不能记成 playerCmd ——
	// 否则 StopVideo / 切下一个文件时会去杀别人家的进程
	a.playerMu.Lock()
	cmd := a.playerCmd
	a.playerMu.Unlock()
	if cmd != nil {
		t.Fatal("走系统播放器时不该记录 playerCmd")
	}

	// 连系统都打不开（没有关联程序）时，要给一句能操作的话，而不是静默失败
	openPathFn = func(string) error { return errors.New("没有关联程序") }
	if _, err := a.PlayVideo(id); err == nil {
		t.Fatal("系统也打不开时应该报错")
	}
}
