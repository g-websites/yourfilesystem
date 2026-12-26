package main

// 重复文件识别（按文件夹）。
//
// 判定口径：同一个托管文件夹里、同一层的两个文件，**大小相同且 MD5 相同** = 内容完全重复。
// 为了不把几万个文件全量读一遍盘，哈希只落在「大小撞车」的候选上：
//   1. 先按 size 分组，只有出现两次以上的大小才值得算 MD5（大小不同一定不是同一个文件）；
//   2. 算过的 MD5 存在 files.md5 里，文件没改（大小、修改时间都没变）就一直复用；
//   3. 扫描时顺手做一遍，用户点「重复文件」时再补一遍（老档案、上次没算完的）。
//
// 界面上的用法：文件夹页右上角「重复文件」入口 → 该文件夹的重复分组 → 手动删掉不要的那份。

import (
	"errors"
	"sort"
	"strings"
)

// computeDirMD5 给这个文件夹里「大小撞车」的候选补算 MD5，已经是 MD5 的跳过。
// onProgress 只是给界面报个进度，可以为 nil。
func (a *App) computeDirMD5(dirID int64, onProgress func(done, total int)) error {
	if a.db == nil {
		return errors.New("数据未就绪")
	}
	rows, err := a.db.Query(`SELECT size, COUNT(*) FROM files
		WHERE dir_id = ? AND missing = 0 AND size > 0
		GROUP BY size HAVING COUNT(*) > 1`, dirID)
	if err != nil {
		return err
	}
	type sizeGroup struct {
		size  int64
		count int
	}
	var groups []sizeGroup
	total := 0
	for rows.Next() {
		var g sizeGroup
		if rows.Scan(&g.size, &g.count) == nil {
			groups = append(groups, g)
			total += g.count
		}
	}
	rows.Close()
	if len(groups) == 0 {
		if onProgress != nil {
			onProgress(0, 0)
		}
		return nil
	}

	type cand struct {
		id   int64
		path string
		md5  string
	}
	done := 0
	for _, g := range groups {
		crows, err := a.db.Query(`SELECT id, abs_path, md5 FROM files
			WHERE dir_id = ? AND missing = 0 AND size = ?`, dirID, g.size)
		if err != nil {
			continue
		}
		var list []cand
		for crows.Next() {
			var c cand
			if crows.Scan(&c.id, &c.path, &c.md5) == nil {
				list = append(list, c)
			}
		}
		crows.Close()
		for _, c := range list {
			done++
			if c.md5 == "" {
				if sum, herr := fileMD5(c.path); herr == nil {
					_, _ = a.db.Exec("UPDATE files SET md5 = ? WHERE id = ?", sum, c.id)
				}
			}
			if onProgress != nil {
				onProgress(done, total)
			}
		}
	}
	return nil
}

// countDirDups 快速统计（不算哈希）某个文件夹里的重复组数与多余份数，只用于界面角标。
func (a *App) dirDupStats(dirID int64) (groups int, redundant int) {
	_ = a.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(c - 1), 0) FROM (
		SELECT COUNT(*) AS c FROM files
		WHERE dir_id = ? AND missing = 0 AND md5 <> ''
		GROUP BY md5 HAVING COUNT(*) > 1)`, dirID).Scan(&groups, &redundant)
	return
}

// ListDuplicates 返回某个文件夹的重复文件分组。
// 打开这个页面时，才会给「大小撞车但还没算过 MD5」的文件补算，候选之外的几万个文件一律不碰盘。
func (a *App) ListDuplicates(dirID int64) (*DupResult, error) {
	var name, path string
	if err := a.db.QueryRow("SELECT name, path FROM managed_dirs WHERE id = ?", dirID).Scan(&name, &path); err != nil {
		return nil, errors.New("文件夹档案不存在，请先重新扫描")
	}
	res := &DupResult{DirID: dirID, DirName: name, DirPath: path, Groups: []DupGroup{}}

	a.emit("dups:progress", map[string]interface{}{"dirId": dirID, "done": 0, "total": 0, "phase": "start"})
	_ = a.computeDirMD5(dirID, func(done, total int) {
		if total > 0 && done%20 == 0 {
			a.emit("dups:progress", map[string]interface{}{"dirId": dirID, "done": done, "total": total, "phase": "hash"})
		}
	})

	rows, err := a.db.Query(`SELECT md5, size, COUNT(*) FROM files
		WHERE dir_id = ? AND missing = 0 AND md5 <> ''
		GROUP BY md5 HAVING COUNT(*) > 1
		ORDER BY size * COUNT(*) DESC, COUNT(*) DESC`, dirID)
	if err != nil {
		return nil, err
	}
	type key struct {
		md5   string
		size  int64
		count int
	}
	var keys []key
	for rows.Next() {
		var k key
		if rows.Scan(&k.md5, &k.size, &k.count) == nil {
			keys = append(keys, k)
		}
	}
	rows.Close()

	for _, k := range keys {
		g := DupGroup{MD5: k.md5, Size: k.size, Files: []FileItem{}}
		frows, err := a.db.Query(`SELECT id, name, ext, kind, size, mtime, abs_path, rel_path, source, thumb_status
			FROM files WHERE dir_id = ? AND md5 = ? AND missing = 0
			ORDER BY LENGTH(name), name COLLATE NOCASE`, dirID, k.md5)
		if err != nil {
			continue
		}
		for frows.Next() {
			var f FileItem
			var source string
			if frows.Scan(&f.ID, &f.Name, &f.Ext, &f.Kind, &f.Size, &f.Mtime,
				&f.AbsPath, &f.RelPath, &source, &f.ThumbStatus) != nil {
				continue
			}
			f.Source = source
			f.DirID = dirID
			f.DirName = name
			f.MD5 = k.md5
			f.Dup = true
			f.DupCount = k.count
			f.Categories = []CategoryRef{}
			g.Files = append(g.Files, f)
			if g.Kind == "" {
				g.Kind = f.Kind
			}
		}
		frows.Close()
		if len(g.Files) < 2 {
			continue
		}
		res.Groups = append(res.Groups, g)
		res.TotalFiles += len(g.Files)
		res.Redundant += len(g.Files) - 1
		res.WastedBytes += int64(len(g.Files)-1) * g.Size
	}

	// 分组里让人一眼看到「谁是谁」：先按名字排，组内顺序稳定
	sort.SliceStable(res.Groups, func(i, j int) bool {
		if res.Groups[i].Size != res.Groups[j].Size {
			return res.Groups[i].Size > res.Groups[j].Size
		}
		return strings.ToLower(res.Groups[i].Files[0].Name) < strings.ToLower(res.Groups[j].Files[0].Name)
	})

	a.emit("dups:progress", map[string]interface{}{"dirId": dirID, "done": 1, "total": 1, "phase": "done"})
	return res, nil
}

// markDupFiles 给列表页里这批文件打上「重复」标记（只在同一个文件夹内部比较）。
// 只在 dir 视图用，一次聚合查询，不会逐条回表。
func (a *App) markDupFiles(dirID int64, items []FileItem) {
	if len(items) == 0 || dirID <= 0 {
		return
	}
	rows, err := a.db.Query(`SELECT md5, COUNT(*) FROM files
		WHERE dir_id = ? AND missing = 0 AND md5 <> ''
		GROUP BY md5 HAVING COUNT(*) > 1`, dirID)
	if err != nil {
		return
	}
	counts := map[string]int{}
	for rows.Next() {
		var sum string
		var n int
		if rows.Scan(&sum, &n) == nil {
			counts[sum] = n
		}
	}
	rows.Close()
	if len(counts) == 0 {
		return
	}
	for i := range items {
		if n, ok := counts[items[i].MD5]; ok && items[i].MD5 != "" {
			items[i].Dup = true
			items[i].DupCount = n
		}
	}
}
