package main

// 数据目录（1.40.0 起）：
//   - 默认就放在**软件所在目录**（绿色便携）：app.db、thumbs、webview、app.log、plugins
//     全都挨着 exe，整个文件夹拷到 U 盘也带着数据走；
//   - exe 所在目录不能写（比如装在 Program Files 里）时，退回老位置
//     %APPDATA%\OnlyForYouManage；
//   - 老版本默认就在 %APPDATA%\OnlyForYouManage，升级后第一次启动会把那里的数据
//     整份搬到 exe 旁边（复制 → 校验条数 → 旧目录改名留底），别让人以为数据丢了；
//   - 用户自己改过目录的（数据目录里有 location.txt），按 location.txt 走，不再搬。

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const locationFileName = "location.txt"

// legacyMoveNote 记录"老数据搬到便携目录"的结果，启动后写进日志给排查看。
var legacyMoveNote string

// exeDirPath 是程序自身所在目录（便携数据的默认落点）。
func exeDirPath() string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return ""
	}
	return filepath.Dir(exe)
}

// dirWritable 试写一个临时文件，判断这个目录能不能落数据。
func dirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".ofy-wtest-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// legacyDataDir 是老版本的默认数据目录：%APPDATA%\OnlyForYouManage
//（ONLYFORYOU_LEGACY_ROOT 仅供隔离测试用）
func legacyDataDir() string {
	if v := strings.TrimSpace(os.Getenv("ONLYFORYOU_LEGACY_ROOT")); v != "" {
		return filepath.Clean(v)
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base, _ = os.UserHomeDir()
	}
	return filepath.Join(base, "OnlyForYouManage")
}

// defaultDataRoot 是默认的「启动根」：优先软件所在目录，写不了才退回 %APPDATA%。
func defaultDataRoot() string {
	if dir := exeDirPath(); dir != "" && dirWritable(dir) {
		return dir
	}
	return legacyDataDir()
}

func locationFilePath() string {
	return filepath.Join(defaultDataRoot(), locationFileName)
}

// moveLegacyData 把老数据目录整份复制到新目录，校验通过后把旧目录改名留底。
// 返回是否真的搬了。
func moveLegacyData(legacy, target string) (bool, error) {
	if legacy == "" || target == "" || samePath(legacy, target) {
		return false, nil
	}
	srcDB := filepath.Join(legacy, "app.db")
	if !fileExists(srcDB) {
		return false, nil // 老位置本来就没数据，没什么可搬的
	}
	if fileExists(filepath.Join(target, "app.db")) {
		return false, nil // 新位置已经有库了，绝不覆盖
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return false, fmt.Errorf("创建数据目录失败：%v", err)
	}
	srcCount, err := countFilesInDB(srcDB)
	if err != nil {
		return false, fmt.Errorf("老数据目录的数据库打不开：%v", err)
	}

	var copied int64
	cleanup := func() {
		// 只删刚复制出来的那几样，绝不碰 target 里原有的程序文件
		for _, name := range []string{"app.db", "app.db-wal", "app.db-shm", "app.log", locationFileName} {
			_ = os.Remove(filepath.Join(target, name))
		}
		_ = os.RemoveAll(filepath.Join(target, "thumbs"))
	}
	for _, name := range []string{"app.db", "app.db-wal", "app.db-shm", "app.log", locationFileName} {
		p := filepath.Join(legacy, name)
		if !fileExists(p) {
			continue
		}
		n, cerr := copyFile(p, filepath.Join(target, name))
		if cerr != nil {
			cleanup()
			return false, fmt.Errorf("复制 %s 失败：%v", name, cerr)
		}
		copied += n
	}
	for _, name := range []string{"thumbs"} {
		src := filepath.Join(legacy, name)
		if st, serr := os.Stat(src); serr == nil && st.IsDir() {
			n, cerr := copyTree(src, filepath.Join(target, name))
			if cerr != nil {
				cleanup()
				return false, fmt.Errorf("复制 %s 失败：%v", name, cerr)
			}
			copied += n
		}
	}
	// 插件只补缺：便携目录里本来就随包带了一份 mpv，别白复制一百多 MB 覆盖自己
	if st, serr := os.Stat(filepath.Join(legacy, "plugins")); serr == nil && st.IsDir() {
		n, _ := copyMissingTree(filepath.Join(legacy, "plugins"), filepath.Join(target, "plugins"))
		copied += n
	}

	newCount, cerr := countFilesInDB(filepath.Join(target, "app.db"))
	if cerr != nil {
		cleanup()
		return false, fmt.Errorf("搬到新位置的数据库打不开：%v", cerr)
	}
	if newCount != srcCount {
		cleanup()
		return false, fmt.Errorf("校验没通过：老库 %d 条档案，新库 %d 条", srcCount, newCount)
	}

	// 旧目录改名留底，不删——万一用户想找回，文件名还在
	backup := legacy + ".moved-" + time.Now().Format("20060102-150405")
	if rerr := os.Rename(legacy, backup); rerr != nil {
		legacyMoveNote = fmt.Sprintf("老数据已复制到 %s（%d 条，%.1f MB），但旧目录改名留底失败：%v", target, newCount, float64(copied)/1048576, rerr)
	} else {
		legacyMoveNote = fmt.Sprintf("老数据已搬到 %s（%d 条，%.1f MB），旧目录留底为 %s", target, newCount, float64(copied)/1048576, backup)
	}
	return true, nil
}

// adoptLegacyData 在开库之前跑：便携目录还是空的、老 %APPDATA% 里有数据，就搬过来。
func adoptLegacyData() {
	if strings.TrimSpace(os.Getenv("ONLYFORYOU_DATA_ROOT")) != "" ||
		strings.TrimSpace(os.Getenv("ONLYFORYOU_DATA_DIR")) != "" {
		return // 演示 / 调试用的隔离目录，不碰真实数据
	}
	target := defaultDataRoot()
	legacy := legacyDataDir()
	if samePath(target, legacy) {
		return // 还是老位置（exe 目录写不了），不用搬
	}
	if fileExists(filepath.Join(target, locationFileName)) {
		return // 用户已经在便携目录里设置过数据位置
	}
	if _, err := moveLegacyData(legacy, target); err != nil {
		legacyMoveNote = "老数据搬家失败，这次仍用老目录：" + err.Error()
	}
}

// copyMissingTree 只补目标里没有的文件（插件随包那份不动）。
func copyMissingTree(src, dst string) (int64, error) {
	var total int64
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, p)
		if rerr != nil {
			return rerr
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if fileExists(target) {
			return nil
		}
		n, cerr := copyFile(p, target)
		total += n
		return cerr
	})
	return total, err
}

// resolveDataDir 决定这次启动用哪个数据目录。
// 返回：实际数据目录、启动根、需要提示给用户的警告。
// 优先级：ONLYFORYOU_DATA_DIR（调试）> 启动根里的 location.txt > 启动根。
// 启动根默认是**软件所在目录**（写不了才退回 %APPDATA%\OnlyForYouManage），
// 可用 ONLYFORYOU_DATA_ROOT 覆盖（便携/演示用）。
func resolveDataDir() (string, string, string) {
	root := defaultDataRoot()
	if v := strings.TrimSpace(os.Getenv("ONLYFORYOU_DATA_ROOT")); v != "" {
		root = filepath.Clean(v)
	}
	if custom := strings.TrimSpace(os.Getenv("ONLYFORYOU_DATA_DIR")); custom != "" {
		return filepath.Clean(custom), root, ""
	}
	raw, err := os.ReadFile(filepath.Join(root, locationFileName))
	if err != nil {
		return root, root, ""
	}
	saved := strings.TrimSpace(string(raw))
	if saved == "" {
		return root, root, ""
	}
	saved = filepath.Clean(saved)
	if st, serr := os.Stat(saved); serr == nil && st.IsDir() {
		return saved, root, ""
	}
	// 指到一个用不了的目录（移动硬盘没插、目录被删）：退回默认位置，但要告诉用户
	return root, root, "上次设置的数据目录已经不可用（" + saved + "），本次使用默认位置：" + root
}

// locationPath 是「启动根」里的指针文件，迁移后写它记下新位置。
func (a *App) locationPath() string {
	root := a.dataRoot
	if root == "" {
		root = defaultDataRoot()
	}
	return filepath.Join(root, locationFileName)
}

// writeLocation 原子写入数据目录指针。
func (a *App) writeLocation(dir string) error {
	if err := os.MkdirAll(filepath.Dir(a.locationPath()), 0o755); err != nil {
		return err
	}
	tmp := a.locationPath() + ".tmp"
	if err := os.WriteFile(tmp, []byte(dir), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, a.locationPath()); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type MigrateResult struct {
	Dir       string `json:"dir"`
	Count     int    `json:"count"`
	Bytes     int64  `json:"bytes"`
	OldDir    string `json:"oldDir"`
	NeedRestart bool `json:"needRestart"`
}

// ChooseDataDir 弹出「选择文件夹」对话框，只返回路径，不落盘、不迁移。
func (a *App) ChooseDataDir() (string, error) {
	if a.ctx == nil {
		return "", errors.New("应用尚未就绪")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "选择数据存放目录（建议用一个空目录）",
		DefaultDirectory:     a.defaultBrowseDir(),
		CanCreateDirectories: true,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(dir), nil
}

// MigrateDataDir 把当前数据目录整体复制到 target，校验后切换过去。
func (a *App) MigrateDataDir(target string) (*MigrateResult, error) {
	a.migrateMu.Lock()
	defer a.migrateMu.Unlock()

	if a.db == nil {
		return nil, errors.New("应用尚未就绪")
	}
	src := filepath.Clean(a.dataDir)
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, errors.New("没有选择目录")
	}
	if !filepath.IsAbs(target) {
		return nil, errors.New("请选择一个完整的绝对路径")
	}
	target = filepath.Clean(target)
	if samePath(src, target) {
		return nil, errors.New("新目录和当前数据目录是同一个")
	}
	if isInside(target, src) || isInside(src, target) {
		return nil, errors.New("新目录不能和当前数据目录互相包含，请换一个独立的空目录")
	}
	// 默认数据目录就是程序所在目录，所以「选回程序目录本身」是合法的；
	// 但不允许塞进它的子目录里。
	if isInside(target, a.exeDir()) && !samePath(target, a.exeDir()) {
		return nil, errors.New("不能把数据放在程序安装目录的子目录里")
	}
	// 不能放进任何一个已被接管的文件夹里，否则数据文件会被当成用户文件扫进索引
	rows, err := a.db.Query("SELECT path FROM managed_dirs")
	if err == nil {
		var dirs []string
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil && p != "" {
				dirs = append(dirs, p)
			}
		}
		rows.Close()
		for _, d := range dirs {
			if isInside(target, d) || samePath(target, d) {
				return nil, errors.New("这个目录（或它的上层）正在被接管管理，数据不能放在里面")
			}
		}
	}
	if st, serr := os.Stat(target); serr == nil {
		if !st.IsDir() {
			return nil, errors.New("选中的不是一个文件夹")
		}
		entries, derr := os.ReadDir(target)
		if derr != nil {
			return nil, fmt.Errorf("无法读取目标目录：%v", derr)
		}
		// 程序目录本身（默认便携位置）里当然有 exe 和 plugins，不能按"必须空目录"拦掉
		if !samePath(target, a.exeDir()) {
			for _, e := range entries {
				// 严格要求空目录，避免覆盖用户文件
				return nil, fmt.Errorf("这个文件夹不是空的（已有「%s」），为了安全请选一个空目录", e.Name())
			}
		}
	} else if !os.IsNotExist(serr) {
		return nil, fmt.Errorf("无法访问目标目录：%v", serr)
	}

	// 1) 先把 WAL 合并回主库，并停掉后台写库的活儿（缩略图 worker、上传服务）
	if err := a.quiesceForMigrate(); err != nil {
		return nil, err
	}

	// 2) 复制
	if err := os.MkdirAll(target, 0o755); err != nil {
		return nil, fmt.Errorf("创建目标目录失败：%v", err)
	}
	var copied int64
	cleanup := func() {
		// 失败就把刚复制的东西删掉，别在新位置留半份数据
		_ = os.RemoveAll(filepath.Join(target, "thumbs"))
		_ = os.RemoveAll(filepath.Join(target, "plugins"))
		_ = os.Remove(filepath.Join(target, "app.db"))
		_ = os.Remove(filepath.Join(target, "app.db-wal"))
		_ = os.Remove(filepath.Join(target, "app.db-shm"))
		_ = os.Remove(filepath.Join(target, "app.log"))
	}
	// 主库 + 边角文件
	for _, name := range []string{"app.db", "app.db-wal", "app.db-shm", "app.log"} {
		p := filepath.Join(src, name)
		if _, serr := os.Stat(p); serr != nil {
			continue
		}
		n, err := copyFile(p, filepath.Join(target, name))
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("复制 %s 失败：%v", name, err)
		}
		copied += n
	}
	// 缩略图缓存（有了上限，最多 400 MB）
	thumbSrc := filepath.Join(src, "thumbs")
	if st, serr := os.Stat(thumbSrc); serr == nil && st.IsDir() {
		n, err := copyTree(thumbSrc, filepath.Join(target, "thumbs"))
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("复制缩略图失败：%v", err)
		}
		copied += n
	}
	// 插件（mpv / ffmpeg）也放在数据目录里，换目录时一起搬，免得换完之后
	// 播放器和封面功能突然"没了"。体积大，所以单独记一条日志。
	pluginSrc := filepath.Join(src, "plugins")
	if st, serr := os.Stat(pluginSrc); serr == nil && st.IsDir() {
		n, err := copyTree(pluginSrc, filepath.Join(target, "plugins"))
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("复制插件失败：%v", err)
		}
		copied += n
		log.Printf("data dir migrate: 插件一起搬过去了（%.1f MB）", float64(n)/1048576)
	}
	// webview 是浏览器缓存，不复制；重启后会自己重建

	// 3) 校验：新库能打开、档案条数对得上
	srcCount := a.countFiles()
	newCount, cerr := countFilesInDB(filepath.Join(target, "app.db"))
	if cerr != nil {
		cleanup()
		return nil, fmt.Errorf("新目录里的数据库打不开：%v", cerr)
	}
	if newCount != srcCount {
		cleanup()
		return nil, fmt.Errorf("校验没通过：原库 %d 条档案，新库 %d 条", srcCount, newCount)
	}

	// 4) 写指针，重启后生效
	if err := a.writeLocation(target); err != nil {
		cleanup()
		return nil, fmt.Errorf("记录新目录失败：%v", err)
	}
	log.Printf("data dir migrated: %s -> %s (%d files, %.1f MB)", src, target, srcCount, float64(copied)/1048576)
	return &MigrateResult{
		Dir:         target,
		Count:       newCount,
		Bytes:       copied,
		OldDir:      src,
		NeedRestart: true,
	}, nil
}

// quiesceForMigrate 停掉后台写库的任务，并把 WAL 合并回主库。
func (a *App) quiesceForMigrate() error {
	a.stopOnce.Do(func() {
		if a.stopCh != nil {
			close(a.stopCh)
		}
	})
	if a.db != nil {
		if _, err := a.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			log.Printf("wal checkpoint: %v", err)
		}
	}
	// 上传服务也停掉，迁移期间不应该再有写入
	a.StopUpload()
	return nil
}

func (a *App) countFiles() int {
	var n int
	if a.db != nil {
		_ = a.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&n)
	}
	return n
}

func countFilesInDB(path string) (int, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, errors.New("没找到 app.db")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=busy_timeout(3000)")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM files").Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// RestartApp 重新拉起一个自己，然后退出当前进程（新进程会读新的 location.txt）。
func (a *App) RestartApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("重启失败，请手动关掉再打开：%v", err)
	}
	go func() {
		time.Sleep(800 * time.Millisecond)
		if a.ctx != nil {
			runtime.Quit(a.ctx)
		}
	}()
	return nil
}

func copyFile(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	tmp := dst + ".copying"
	out, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if err != nil {
		out.Close()
		os.Remove(tmp)
		return 0, err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmp)
		return n, err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return n, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return n, err
	}
	return n, nil
}

func copyTree(src, dst string) (int64, error) {
	var total int64
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(src, p)
		if rerr != nil {
			return rerr
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		n, cerr := copyFile(p, target)
		total += n
		return cerr
	})
	return total, err
}
