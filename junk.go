package main

// 垃圾清理：用户自己指定几个「可以随时清空」的目录（缓存、临时导出、下载残片之类），
// 先扫描看占了多少空间，再一次清空。清理只删目录**里面的东西**，目录本身留着。

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// JunkDir 一条待清理目录。Size/Files/Dirs/Err 是扫描结果（没扫过 Size = -1）。
type JunkDir struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Note      string `json:"note"`
	CreatedAt int64  `json:"createdAt"`
	Size      int64  `json:"size"`
	Files     int64  `json:"files"`
	Dirs      int64  `json:"dirs"`
	Err       string `json:"err"`
	Missing   bool   `json:"missing"`
}

// junkGuard 清理前的安全校验：这几类目录绝对不能加进来、更不能删。
// 返回空字符串表示通过，否则是要给用户看的原因。
func (a *App) junkGuard(dir string) string {
	dir = filepath.Clean(dir)
	if dir == "" || dir == "." {
		return "目录路径是空的"
	}
	// 盘根（D:\ 这种）：一按就废掉整块盘
	if filepath.VolumeName(dir)+`\` == dir || filepath.Dir(dir) == dir {
		return "不能清理整个磁盘根目录"
	}
	// 应用自己的资料目录（数据库、缩略图），删了等于把软件废了
	if isInside(dir, a.dataDir) {
		return "不能清理应用自己的资料目录"
	}
	if a.thumbDir != "" && isInside(dir, a.thumbDir) {
		return "不能清理应用自己的缩略图目录"
	}
	// 受管文件夹：那是用户的资料库，清理会删掉建档的文件
	var id int64
	var name, mpath string
	rows, err := a.db.Query("SELECT id, name, path FROM managed_dirs")
	if err == nil {
		for rows.Next() {
			if rows.Scan(&id, &name, &mpath) != nil {
				continue
			}
			if isInside(dir, mpath) {
				rows.Close()
				return "这个目录在受管文件夹「" + name + "」里面，清理会删掉你建档的文件"
			}
			if isInside(mpath, dir) {
				rows.Close()
				return "受管文件夹「" + name + "」在这个目录里面，清理会连它一起删掉"
			}
		}
		rows.Close()
	}
	return ""
}

// ListJunkDirs 列出来（不扫描，Size 都是 -1，等用户点「扫描」）
func (a *App) ListJunkDirs() ([]JunkDir, error) {
	rows, err := a.db.Query("SELECT id, path, note, created_at FROM junk_dirs ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]JunkDir, 0, 8)
	for rows.Next() {
		d := JunkDir{Size: -1}
		if err := rows.Scan(&d.ID, &d.Path, &d.Note, &d.CreatedAt); err != nil {
			return nil, err
		}
		if st, err := os.Stat(d.Path); err != nil || !st.IsDir() {
			d.Missing = true
		}
		out = append(out, d)
	}
	return out, nil
}

// AddJunkDir 弹目录选择框加一条。备注留空，加完让用户自己写。
func (a *App) AddJunkDir() (*JunkDir, error) {
	if a.ctx == nil {
		return nil, errors.New("应用尚未就绪")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "选择要定期清理的目录",
		DefaultDirectory:     a.defaultBrowseDir(),
		CanCreateDirectories: false,
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(dir) == "" {
		return nil, nil // 用户取消了
	}
	return a.addJunkDirPath(dir)
}

// addJunkDirPath 把校验过的目录写进库；测试和「拖动添加」也走这里。
func (a *App) addJunkDirPath(dir string) (*JunkDir, error) {
	dir = filepath.Clean(dir)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, errors.New("这个目录不存在或不是文件夹")
	}
	if why := a.junkGuard(dir); why != "" {
		return nil, errors.New(why)
	}
	key := pathKey(dir)
	var dup int64
	_ = a.db.QueryRow("SELECT id FROM junk_dirs WHERE path_key = ?", key).Scan(&dup)
	if dup > 0 {
		return nil, errors.New("这个目录已经加过了")
	}
	res, err := a.db.Exec("INSERT INTO junk_dirs(path, path_key, note, created_at) VALUES(?,?,?,?)",
		dir, key, "", time.Now().Unix())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &JunkDir{ID: id, Path: dir, Note: "", Size: -1}, nil
}

// SetJunkDirNote 改备注（可以留空）。
func (a *App) SetJunkDirNote(id int64, note string) error {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 60 {
		note = string([]rune(note)[:60])
	}
	res, err := a.db.Exec("UPDATE junk_dirs SET note = ? WHERE id = ?", note, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("这条记录已经不在了")
	}
	return nil
}

// RemoveJunkDir 只是从列表里移掉，磁盘上的东西一个都不动。
func (a *App) RemoveJunkDir(id int64) error {
	_, err := a.db.Exec("DELETE FROM junk_dirs WHERE id = ?", id)
	return err
}

// JunkProgress 扫描 / 清理进度，前端拿它在页面顶部画进度条。
// Done/Total 按「目录个数」走，Bytes/Files 是累计量，Name 是当前正在处理的那个目录。
type JunkProgress struct {
	Action string `json:"action"` // scan / clean
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Files  int64  `json:"files"`
}

func (a *App) emitJunkProgress(p JunkProgress) {
	a.emit("junk:progress", p)
}

// ScanJunkDirs 把每条目录都算一遍：大小、文件数、子目录数。
// 只统计「目录里面的东西」，目录本身不算；符号链接不跟进去（免得绕进别处或算重复）。
// 每处理一个目录、以及每个目录里的大项都发一次进度，前端据此推进度条。
func (a *App) ScanJunkDirs() ([]JunkDir, error) {
	list, err := a.ListJunkDirs()
	if err != nil {
		return nil, err
	}
	total := len(list)
	a.emitJunkProgress(JunkProgress{Action: "scan", Total: total})
	for i := range list {
		name := filepath.Base(list[i].Path)
		idx := i
		a.emitJunkProgress(JunkProgress{Action: "scan", Done: i, Total: total, Name: name})
		a.scanOneJunk(&list[i], func(d *JunkDir) {
			a.emitJunkProgress(JunkProgress{Action: "scan", Done: idx, Total: total, Name: name, Bytes: d.Size, Files: d.Files})
		})
		a.emitJunkProgress(JunkProgress{Action: "scan", Done: i + 1, Total: total, Name: name, Bytes: list[i].Size, Files: list[i].Files})
	}
	// 占得最多的排最上面，一眼看到该先清哪个
	sortJunkDirs(list)
	a.emitJunkProgress(JunkProgress{Action: "scan", Done: total, Total: total})
	return list, nil
}

// scanOneJunk 算一个目录。tick 每处理完一个顶层项就调一次（可以是 nil），
// 让界面能显示「已读多少」，大目录不会看着像卡死。
func (a *App) scanOneJunk(d *JunkDir, tick func(*JunkDir)) {
	if tick == nil {
		tick = func(*JunkDir) {}
	}
	d.Size, d.Files, d.Dirs, d.Err, d.Missing = 0, 0, 0, "", false
	if st, err := os.Stat(d.Path); err != nil || !st.IsDir() {
		d.Size = -1
		d.Missing = true
		d.Err = "目录不在了"
		return
	}
	entries, err := os.ReadDir(d.Path)
	if err != nil {
		d.Size = -1
		d.Err = "读不了这个目录：" + err.Error()
		return
	}
	for _, e := range entries {
		p := filepath.Join(d.Path, e.Name())
		if e.IsDir() {
			d.Dirs++
			_ = filepath.WalkDir(p, func(path string, de fs.DirEntry, err error) error {
				if err != nil {
					return nil // 没权限的子项跳过，不打断整次扫描
				}
				if de.IsDir() {
					if path != p {
						d.Dirs++
					}
					return nil
				}
				if de.Type()&fs.ModeSymlink != 0 {
					return nil
				}
				if info, ierr := de.Info(); ierr == nil {
					d.Size += info.Size()
					d.Files++
				}
				return nil
			})
			tick(d)
			continue
		}
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		if info, ierr := e.Info(); ierr == nil {
			d.Size += info.Size()
			d.Files++
		}
		tick(d)
	}
	tick(d)
}

// JunkCleanResult 清理结果：清掉了多少、有多少被占用删不掉。
type JunkCleanResult struct {
	Freed      int64  `json:"freed"`
	Files      int64  `json:"files"`
	Dirs       int64  `json:"dirs"`
	Failed     int64  `json:"failed"`
	FailedName string `json:"failedName"`
}

// CleanJunkDirs 清空指定目录（ids 里放一个就是单目录清理，放全部就是一键清理）。
// 只删目录里面的东西，目录本身保留；删不掉的（被占用、没权限）如实报数量。
func (a *App) CleanJunkDirs(ids []int64) (*JunkCleanResult, error) {
	if len(ids) == 0 {
		return nil, errors.New("没有选中要清理的目录")
	}
	res := &JunkCleanResult{}
	total := len(ids)
	a.emitJunkProgress(JunkProgress{Action: "clean", Total: total})
	for i, id := range ids {
		var dir string
		if err := a.db.QueryRow("SELECT path FROM junk_dirs WHERE id = ?", id).Scan(&dir); err != nil {
			a.emitJunkProgress(JunkProgress{Action: "clean", Done: i + 1, Total: total, Bytes: res.Freed, Files: res.Files})
			continue
		}
		if why := a.junkGuard(dir); why != "" {
			return res, errors.New(why)
		}
		name := filepath.Base(dir)
		a.emitJunkProgress(JunkProgress{Action: "clean", Done: i, Total: total, Name: name, Bytes: res.Freed, Files: res.Files})
		entries, err := os.ReadDir(dir)
		if err != nil {
			if _, serr := os.Stat(dir); serr != nil {
				// 目录不在了，跳过
				a.emitJunkProgress(JunkProgress{Action: "clean", Done: i + 1, Total: total, Name: name, Bytes: res.Freed, Files: res.Files})
				continue
			}
			res.Failed++
			res.FailedName = name
			a.emitJunkProgress(JunkProgress{Action: "clean", Done: i + 1, Total: total, Name: name, Bytes: res.Freed, Files: res.Files})
			continue
		}
		a.clearJunkEntries(dir, entries, res, func() {
			// 目录里每删掉一项就报一次，删大目录时进度条不会停在那儿不动
			a.emitJunkProgress(JunkProgress{Action: "clean", Done: i, Total: total, Name: name, Bytes: res.Freed, Files: res.Files})
		})
		// 清完这个目录里就不该再有建档的文件了：标成缺失，列表里不会留幽灵
		_ = a.markFilesMissingUnder(dir)
		a.emitJunkProgress(JunkProgress{Action: "clean", Done: i + 1, Total: total, Name: name, Bytes: res.Freed, Files: res.Files})
	}
	a.emit("files:changed", nil)
	return res, nil
}

// clearJunkEntries 逐个删目录里的东西，统计真正释放的字节数。tick 可以为 nil。
func (a *App) clearJunkEntries(dir string, entries []os.DirEntry, res *JunkCleanResult, tick func()) {
	if tick == nil {
		tick = func() {}
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		size, files, dirs := measureJunkPath(p, e)
		if err := os.RemoveAll(p); err != nil {
			res.Failed++
			if res.FailedName == "" {
				res.FailedName = e.Name()
			}
			tick()
			continue
		}
		res.Freed += size
		res.Files += files
		res.Dirs += dirs
		tick()
	}
}

// measureJunkPath 删之前先量一下，好告诉用户「清出了多少」。
func measureJunkPath(p string, e os.DirEntry) (size, files, dirs int64) {
	if !e.IsDir() {
		if info, err := e.Info(); err == nil && !info.IsDir() {
			return info.Size(), 1, 0
		}
		return 0, 1, 0
	}
	dirs = 1
	_ = filepath.WalkDir(p, func(path string, de fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if de.IsDir() {
			if path != p {
				dirs++
			}
			return nil
		}
		if de.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if info, ierr := de.Info(); ierr == nil {
			size += info.Size()
			files++
		}
		return nil
	})
	return size, files, dirs
}

// markFilesMissingUnder 把落在被清空目录里的档案标成「缺失」，免得文件列表里还挂着。
func (a *App) markFilesMissingUnder(dir string) error {
	prefix := escapeLike(pathKey(dir) + `\`)
	_, err := a.db.Exec("UPDATE files SET missing = 1 WHERE path_key LIKE ? ESCAPE '\\'", prefix+"%")
	return err
}

// sortJunkDirs 按占用从大到小排，最大的垃圾排最上面（未扫描的沉底）
func sortJunkDirs(list []JunkDir) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Size > list[j].Size })
}
