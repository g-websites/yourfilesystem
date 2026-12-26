package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const upsertFileSQL = `
INSERT INTO files (source, dir_id, abs_path, path_key, rel_path, name, ext, kind, size, mtime,
	thumb_status, created_at, missing)
VALUES ('dir', ?, ?, ?, ?, ?, ?, ?, ?, ?,
	CASE WHEN ? IN ('image','video') THEN 'pending' ELSE 'none' END, ?, 0)
ON CONFLICT(path_key) DO UPDATE SET
	dir_id       = excluded.dir_id,
	abs_path     = excluded.abs_path,
	rel_path     = excluded.rel_path,
	name         = excluded.name,
	ext          = excluded.ext,
	kind         = excluded.kind,
	size         = excluded.size,
	mtime        = excluded.mtime,
	missing      = 0,
	md5          = CASE WHEN files.size <> excluded.size OR files.mtime <> excluded.mtime
		THEN '' ELSE files.md5 END,
	thumb_status = CASE
		WHEN files.mtime <> excluded.mtime OR files.size <> excluded.size
			THEN CASE WHEN excluded.kind IN ('image','video') THEN 'pending' ELSE 'none' END
		ELSE files.thumb_status END
`

var skipDirNames = map[string]bool{
	"$recycle.bin":              true,
	"system volume information": true,
	"recycler":                  true,
	"node_modules":              false, // 保留 node_modules 内的文件
	"__pycache__":               false,
}

func shouldSkipDir(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
		return true
	}
	return skipDirNames[lower]
}

func shouldSkipFile(name string) bool {
	if strings.HasPrefix(name, "~$") || strings.HasPrefix(name, ".") {
		return true
	}
	lower := strings.ToLower(name)
	switch lower {
	case "desktop.ini", "thumbs.db", ".ds_store":
		return true
	}
	return false
}

// startScan 在后台扫描一个目录（用户点「重新扫描」、接管目录、或上传后手动刷新时调用）。
// 注意：启动程序时不会自动调用它 —— 见 app.startup 里的说明。
func (a *App) startScan(dirID int64) {
	a.scanMu.Lock()
	if a.scanning[dirID] {
		a.scanMu.Unlock()
		return
	}
	a.scanning[dirID] = true
	a.scanMu.Unlock()

	a.emit("scan:start", map[string]interface{}{"dirId": dirID})

	go func() {
		// 顺序很重要：先把「扫描中」摘掉，再发 scan:done。
		// 否则界面收到完成事件后立刻拉一次 bootstrap，可能读到的还是 scanning=true，
		// 就会出现「明明扫完了，文件夹上一直挂着正在建档」。
		// 另外扫描里万一 panic，也必须清状态并把错误告诉界面，不能永远卡住。
		var (
			n   int
			err error
		)
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("扫描异常：%v", r)
				}
			}()
			n, err = a.scanDir(dirID)
		}()

		a.scanMu.Lock()
		delete(a.scanning, dirID)
		a.scanMu.Unlock()

		payload := map[string]interface{}{"dirId": dirID, "count": n}
		if err != nil {
			payload["error"] = err.Error()
			log.Printf("scan dir %d: %v", dirID, err)
		}
		a.emit("scan:done", payload)
	}()
}

func (a *App) scanDir(dirID int64) (int, error) {
	var root string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", dirID).Scan(&root); err != nil {
		return 0, errors.New("档案目录不存在")
	}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return 0, errors.New("目录不可访问，可能已被移动或删除")
	}
	// 扫描前把目录内记录标记为失效，扫描成功的文件会重新置为有效；
	// 标记与写入在同一事务内，扫描失败回滚时不会误伤已有档案。
	tx, err := a.db.Begin()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec("UPDATE files SET missing = 1 WHERE dir_id = ? AND source = 'dir'", dirID); err != nil {
		tx.Rollback()
		return 0, err
	}
	stmt, err := tx.Prepare(upsertFileSQL)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	now := time.Now().Unix()
	count := 0
	dirCount := 0
	lastEmit := time.Now()

	// 递归建档：子文件夹里的文件也全部进来，rel_path 记「相对根目录」的层级路径
	// （统一用 / 分隔），界面据此一层一层往下钻。
	// 单个子目录没权限、读不了，就跳过它，不能因为一个坏目录让整棵树建档失败。
	werr := filepath.WalkDir(root, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			if shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			// 符号链接/目录联接不跟，避免兜圈子和重复建档
			if d.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			// 应用自己的资料目录（库文件、缩略图缓存）不建档，否则会把自己的活干到自己身上
			if isInside(p, a.dataDir) || isInside(p, a.thumbDir) {
				return filepath.SkipDir
			}
			dirCount++
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		name := d.Name()
		if shouldSkipFile(name) {
			return nil
		}
		// 数据目录就在软件所在目录里，接管这个目录时别把 app.db / 日志 / 缩略图
		// 当成用户文件索引进来（否则自己扫自己，越扫越大）
		if isInside(p, a.dataDir) {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			rel = name
		}
		rel = filepath.ToSlash(rel)
		kind := kindOf(name)
		if _, err := stmt.Exec(dirID, p, pathKey(p), rel, name, fileExt(name), kind,
			info.Size(), info.ModTime().Unix(), kind, now); err != nil {
			log.Printf("upsert %s: %v", p, err)
			return nil
		}
		count++
		if count%250 == 0 && time.Since(lastEmit) > 250*time.Millisecond {
			lastEmit = time.Now()
			a.emit("scan:progress", map[string]interface{}{"dirId": dirID, "count": count, "current": rel})
		}
		return nil
	})
	if werr != nil && count == 0 {
		// 根目录本身就读不了（被拔掉的移动硬盘、权限问题）才整体报错
		stmt.Close()
		tx.Rollback()
		return 0, errors.New("目录不可读取，可能已被移动或删除")
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		return count, err
	}
	// 扫描后仍标记为失效的记录（磁盘上已经删掉的文件）直接清掉。
	a.dropMissing(dirID)

	_, _ = a.db.Exec("UPDATE managed_dirs SET last_scan_at = ? WHERE id = ?", time.Now().Unix(), dirID)
	a.emit("scan:progress", map[string]interface{}{"dirId": dirID, "count": count, "dirs": dirCount, "current": ""})
	// 建档时不生成缩略图：几万个文件一次性排队会把 CPU 吃满，
	// 改成等用户真的打开这个文件夹、列表查出来之后再按需生成（见 ListFiles）。
	// 重复文件同理：只给「大小撞车」的候选算 MD5（见 dups.go），大小唯一的文件绝不读盘。
	_ = a.computeDirMD5(dirID, nil)
	a.emit("dups:changed", map[string]interface{}{"dirId": dirID})
	a.emit("files:changed", nil)
	return count, nil
}

// dropMissing 清理某个目录下已失效（磁盘上已不存在）的档案记录。
func (a *App) dropMissing(dirID int64) {
	rows, err := a.db.Query("SELECT id FROM files WHERE dir_id = ? AND missing = 1", dirID)
	if err != nil {
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		_ = os.Remove(filepath.Join(a.thumbDir, fmt.Sprintf("%d.jpg", id)))
	}
	for start := 0; start < len(ids); start += 400 {
		end := start + 400
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		ph := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		_, _ = a.db.Exec("DELETE FROM file_categories WHERE file_id IN ("+ph+")", args...)
		_, _ = a.db.Exec("DELETE FROM files WHERE id IN ("+ph+")", args...)
	}
}

// GetScanState 供界面轮询某个目录是否仍在扫描。
func (a *App) GetScanState(dirID int64) (bool, error) {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	return a.scanning[dirID], nil
}
