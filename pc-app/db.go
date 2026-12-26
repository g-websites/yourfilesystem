package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var schemaStmts = []string{
	`CREATE TABLE IF NOT EXISTS settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS categories (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT NOT NULL COLLATE NOCASE,
		color      TEXT NOT NULL DEFAULT '#4f6bf6',
		parent_id  INTEGER NOT NULL DEFAULT 0,
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL DEFAULT 0,
		UNIQUE(parent_id, name)
	)`,
	`CREATE TABLE IF NOT EXISTS managed_dirs (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		path         TEXT NOT NULL,
		path_key     TEXT NOT NULL UNIQUE,
		name         TEXT NOT NULL,
		kind         TEXT NOT NULL DEFAULT 'linked',
		created_at   INTEGER NOT NULL DEFAULT 0,
		last_scan_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS files (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		source       TEXT NOT NULL DEFAULT 'dir',
		dir_id       INTEGER,
		abs_path     TEXT NOT NULL,
		path_key     TEXT NOT NULL UNIQUE,
		rel_path     TEXT NOT NULL DEFAULT '',
		name         TEXT NOT NULL,
		ext          TEXT NOT NULL DEFAULT '',
		kind         TEXT NOT NULL DEFAULT 'other',
		size         INTEGER NOT NULL DEFAULT 0,
		mtime        INTEGER NOT NULL DEFAULT 0,
		thumb_status TEXT NOT NULL DEFAULT 'pending',
		thumb_mtime  INTEGER NOT NULL DEFAULT 0,
		thumb_used   INTEGER NOT NULL DEFAULT 0,
		thumb_bytes  INTEGER NOT NULL DEFAULT 0,
		missing      INTEGER NOT NULL DEFAULT 0,
		md5          TEXT NOT NULL DEFAULT '',
		created_at   INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_files_dir ON files(dir_id)`,
	`CREATE INDEX IF NOT EXISTS idx_files_kind ON files(kind)`,
	`CREATE INDEX IF NOT EXISTS idx_files_source ON files(source)`,
	`CREATE INDEX IF NOT EXISTS idx_files_mtime ON files(mtime DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_files_thumb ON files(thumb_status)`,
	`CREATE TABLE IF NOT EXISTS file_categories (
		file_id     INTEGER NOT NULL,
		category_id INTEGER NOT NULL,
		created_at  INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (file_id, category_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_fc_category ON file_categories(category_id)`,
	// 垃圾清理：用户自己指定「可以随时清空」的目录，附带一句备注
	`CREATE TABLE IF NOT EXISTS junk_dirs (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		path       TEXT NOT NULL,
		path_key   TEXT NOT NULL UNIQUE,
		note       TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL DEFAULT 0
	)`,
	// 手机 App：配对成功过的设备记录（同一台手机重复配对只更新同一条）
	`CREATE TABLE IF NOT EXISTS mobile_devices (
		id               INTEGER PRIMARY KEY AUTOINCREMENT,
		device_id        TEXT NOT NULL UNIQUE,
		name             TEXT NOT NULL DEFAULT '',
		model            TEXT NOT NULL DEFAULT '',
		os               TEXT NOT NULL DEFAULT '',
		ip               TEXT NOT NULL DEFAULT '',
		pair_count       INTEGER NOT NULL DEFAULT 1,
		first_paired_at  INTEGER NOT NULL DEFAULT 0,
		last_paired_at   INTEGER NOT NULL DEFAULT 0,
		last_seen_at     INTEGER NOT NULL DEFAULT 0,
		token_hash       TEXT NOT NULL DEFAULT '',
		token_expires_at INTEGER NOT NULL DEFAULT 0,
		revoked          INTEGER NOT NULL DEFAULT 0,
		exited           INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS idx_mobile_devices_seen ON mobile_devices(last_seen_at DESC)`,
}

func (a *App) initDB() error {
	dbPath := filepath.Join(a.dataDir, "app.db")
	dsn := "file:" + filepath.ToSlash(dbPath) +
		"?_pragma=busy_timeout(8000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(6)
	db.SetMaxIdleConns(3)
	if err := db.Ping(); err != nil {
		return err
	}
	for _, stmt := range schemaStmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("schema: %w", err)
		}
	}
	if err := migrate(db); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	a.db = db
	// 1.1 及更早版本的上传文件没有「文件夹」归属，界面上会变成找不到的幽灵档案；
	// 这里一次性把它们归到按目录聚合出来的文件夹里。
	if err := a.adoptOrphanFiles(); err != nil {
		log.Printf("adopt orphan files: %v", err)
	}

	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM categories").Scan(&n); err == nil && n == 0 {
		defaults := []struct{ name, color string }{
			{"重要文件", "#f0564a"},
			{"照片视频", "#4f6bf6"},
			{"待整理", "#f0a33a"},
		}
		now := time.Now().Unix()
		for i, d := range defaults {
			_, _ = db.Exec("INSERT INTO categories(name, color, sort_order, created_at) VALUES(?,?,?,?)", d.name, d.color, i, now)
		}
	}
	return nil
}

func hasColumn(db *sql.DB, table, column string) bool {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil && strings.EqualFold(name, column) {
			return true
		}
	}
	return false
}

// migrate 把 1.1 及更早版本的数据结构升级到支持分类树 / 文件夹类型。
func migrate(db *sql.DB) error {
	if !hasColumn(db, "categories", "parent_id") {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		stmts := []string{
			`CREATE TABLE categories_new (
				id         INTEGER PRIMARY KEY AUTOINCREMENT,
				name       TEXT NOT NULL COLLATE NOCASE,
				color      TEXT NOT NULL DEFAULT '#4f6bf6',
				parent_id  INTEGER NOT NULL DEFAULT 0,
				sort_order INTEGER NOT NULL DEFAULT 0,
				created_at INTEGER NOT NULL DEFAULT 0,
				UNIQUE(parent_id, name)
			)`,
			`INSERT INTO categories_new(id, name, color, parent_id, sort_order, created_at)
				SELECT id, name, color, 0, sort_order, created_at FROM categories`,
			`DROP TABLE categories`,
			`ALTER TABLE categories_new RENAME TO categories`,
		}
		for _, s := range stmts {
			if _, err := tx.Exec(s); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	if !hasColumn(db, "managed_dirs", "kind") {
		if _, err := db.Exec("ALTER TABLE managed_dirs ADD COLUMN kind TEXT NOT NULL DEFAULT 'linked'"); err != nil {
			return err
		}
	}
	// 1.8.0：给档案加 MD5，用来判断「同一个文件」。
	// 老库是 ALTER 出来的列，所以索引也在这里建（新库建表时列已经在）。
	if !hasColumn(db, "files", "md5") {
		if _, err := db.Exec("ALTER TABLE files ADD COLUMN md5 TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	if _, err := db.Exec("CREATE INDEX IF NOT EXISTS idx_files_md5 ON files(dir_id, md5)"); err != nil {
		return err
	}
	// 1.14.0：缩略图改成「有上限的缓存」，需要记两样东西——
	// 最后一次被真正取走的时间（淘汰按它排队）和缩略图文件有多大（算总量用）。
	if !hasColumn(db, "files", "thumb_used") {
		if _, err := db.Exec("ALTER TABLE files ADD COLUMN thumb_used INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if !hasColumn(db, "files", "thumb_bytes") {
		if _, err := db.Exec("ALTER TABLE files ADD COLUMN thumb_bytes INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if _, err := db.Exec("CREATE INDEX IF NOT EXISTS idx_files_thumb_lru ON files(thumb_status, thumb_used)"); err != nil {
		return err
	}
	// 1.76.0：手机连接改成持久会话（PC 重启后仍然有效，默认 7 天，可单台修改/断开）。
	if !hasColumn(db, "mobile_devices", "token_hash") {
		if _, err := db.Exec("ALTER TABLE mobile_devices ADD COLUMN token_hash TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	if !hasColumn(db, "mobile_devices", "token_expires_at") {
		if _, err := db.Exec("ALTER TABLE mobile_devices ADD COLUMN token_expires_at INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if !hasColumn(db, "mobile_devices", "revoked") {
		if _, err := db.Exec("ALTER TABLE mobile_devices ADD COLUMN revoked INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	// 1.8.30：手机端心跳（定时轮询 + 启动/退出立即发一次），电脑端据此实时展示在线状态。
	if !hasColumn(db, "mobile_devices", "exited") {
		if _, err := db.Exec("ALTER TABLE mobile_devices ADD COLUMN exited INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if _, err := db.Exec("CREATE INDEX IF NOT EXISTS idx_mobile_devices_token ON mobile_devices(token_hash)"); err != nil {
		return err
	}
	return nil
}

// adoptOrphanFiles 处理 1.1 及更早版本留下的「无主」上传档案：
// 那个版本的上传文件按「年/月」堆在归档根目录里，没有文件夹归属（dir_id 为空），
// 而 1.2 之后界面只按文件夹/分类展示，这些记录就会变成「索引里有、界面上找不到」的幽灵。
// 这里把它们按所在的磁盘目录聚合成一个文件夹档案（如「手机上传 2026-12」），
// 只改档案归属，不移动、不复制、不改名任何磁盘文件；整个过程只执行一次。
func (a *App) adoptOrphanFiles() error {
	if a.db == nil {
		return nil
	}
	var flag string
	_ = a.db.QueryRow("SELECT value FROM settings WHERE key = 'orphans_adopted'").Scan(&flag)
	if flag == "1" {
		return nil
	}

	rows, err := a.db.Query("SELECT id, abs_path FROM files WHERE dir_id IS NULL AND missing = 0 ORDER BY id")
	if err != nil {
		return err
	}
	groups := map[string][]int64{}
	var order []string
	for rows.Next() {
		var id int64
		var p string
		if rows.Scan(&id, &p) != nil {
			continue
		}
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		dir := filepath.Dir(p)
		if _, ok := groups[dir]; !ok {
			order = append(order, dir)
		}
		groups[dir] = append(groups[dir], id)
	}
	rows.Close()

	adopted := 0
	for _, dir := range order {
		key := pathKey(dir)
		var dirID int64
		_ = a.db.QueryRow("SELECT id FROM managed_dirs WHERE path_key = ?", key).Scan(&dirID)
		if dirID == 0 {
			// 已经被某个档案目录覆盖（同路径或父子包含）就直接复用，不再重复建档案
			if r2, ierr := a.db.Query("SELECT id, path_key FROM managed_dirs"); ierr == nil {
				for r2.Next() {
					var id int64
					var k string
					if r2.Scan(&id, &k) == nil && (strings.HasPrefix(key, k+`\`) || strings.HasPrefix(k, key+`\`)) {
						dirID = id
						break
					}
				}
				r2.Close()
			}
		}
		if dirID == 0 {
			if isInside(dir, a.dataDir) || isInside(dir, a.thumbDir) {
				continue
			}
			res, ierr := a.db.Exec("INSERT INTO managed_dirs(path, path_key, name, kind, created_at, last_scan_at) VALUES(?,?,?,?,?,0)",
				dir, key, orphanDirName(dir), "linked", time.Now().Unix())
			if ierr != nil {
				log.Printf("adopt orphan dir %s: %v", dir, ierr)
				continue
			}
			dirID, _ = res.LastInsertId()
		}
		if dirID == 0 {
			continue
		}
		for _, fid := range groups[dir] {
			var abs string
			if a.db.QueryRow("SELECT abs_path FROM files WHERE id = ?", fid).Scan(&abs) != nil {
				continue
			}
			// rel_path 必须改成相对该文件夹的文件名，否则列表的「只看本层」会把它过滤掉
			if _, ierr := a.db.Exec("UPDATE files SET dir_id = ?, rel_path = ? WHERE id = ?",
				dirID, filepath.Base(abs), fid); ierr == nil {
				adopted++
			}
		}
		a.startScan(dirID)
	}

	_ = a.setSetting("orphans_adopted", "1")
	if adopted > 0 {
		log.Printf("adopted %d orphan file(s) into %d folder(s)", adopted, len(order))
		a.emit("dirs:changed", nil)
		a.emit("files:changed", nil)
	}
	return nil
}

// orphanDirName 给历史遗留文件所在的目录起一个能看懂的名字，例如「手机上传 2026-12」。
func orphanDirName(dir string) string {
	month := filepath.Base(dir)
	year := filepath.Base(filepath.Dir(dir))
	if isDigitRun(year, 4) && isDigitRun(month, 2) {
		return "手机上传 " + year + "-" + month
	}
	base := filepath.Base(dir)
	if base == "" || base == "." || base == `\` || base == "/" {
		return "手机上传（历史）"
	}
	return "手机上传 " + base
}

func isDigitRun(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (a *App) listCategories() ([]Category, error) {
	rows, err := a.db.Query(`SELECT c.id, c.name, c.color, c.parent_id, c.sort_order,
		(SELECT COUNT(*) FROM file_categories fc JOIN files f ON f.id = fc.file_id AND f.missing = 0 WHERE fc.category_id = c.id)
		FROM categories c ORDER BY c.parent_id, c.sort_order, c.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.ParentID, &c.Sort, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (a *App) listDirs() ([]ManagedDir, error) {
	rows, err := a.db.Query(`SELECT d.id, d.path, d.name, COALESCE(NULLIF(d.kind,''),'linked'), d.last_scan_at,
		(SELECT COUNT(*) FROM files f WHERE f.dir_id = d.id AND f.missing = 0),
		COALESCE((SELECT SUM(f4.size) FROM files f4 WHERE f4.dir_id = d.id AND f4.missing = 0), 0),
		COALESCE((SELECT COUNT(*) FROM (SELECT f2.md5 FROM files f2
			WHERE f2.dir_id = d.id AND f2.missing = 0 AND f2.md5 <> ''
			GROUP BY f2.md5 HAVING COUNT(*) > 1)), 0),
		COALESCE((SELECT SUM(c - 1) FROM (SELECT COUNT(*) AS c FROM files f3
			WHERE f3.dir_id = d.id AND f3.missing = 0 AND f3.md5 <> ''
			GROUP BY f3.md5 HAVING COUNT(*) > 1)), 0)
		FROM managed_dirs d ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ManagedDir{}
	for rows.Next() {
		var d ManagedDir
		if err := rows.Scan(&d.ID, &d.Path, &d.Name, &d.Kind, &d.LastScanAt, &d.Count, &d.TotalSize, &d.DupGroups, &d.DupFiles); err != nil {
			return nil, err
		}
		if st, err := os.Stat(d.Path); err != nil || !st.IsDir() {
			d.Missing = true
		}
		a.scanMu.Lock()
		d.Scanning = a.scanning[d.ID]
		a.scanMu.Unlock()
		out = append(out, d)
	}
	return out, rows.Err()
}

func (a *App) getDir(id int64) (*ManagedDir, error) {
	var d ManagedDir
	err := a.db.QueryRow(`SELECT d.id, d.path, d.name, COALESCE(NULLIF(d.kind,''),'linked'), d.last_scan_at,
		(SELECT COUNT(*) FROM files f WHERE f.dir_id = d.id AND f.missing = 0),
		COALESCE((SELECT SUM(f4.size) FROM files f4 WHERE f4.dir_id = d.id AND f4.missing = 0), 0),
		COALESCE((SELECT COUNT(*) FROM (SELECT f2.md5 FROM files f2
			WHERE f2.dir_id = d.id AND f2.missing = 0 AND f2.md5 <> ''
			GROUP BY f2.md5 HAVING COUNT(*) > 1)), 0),
		COALESCE((SELECT SUM(c - 1) FROM (SELECT COUNT(*) AS c FROM files f3
			WHERE f3.dir_id = d.id AND f3.missing = 0 AND f3.md5 <> ''
			GROUP BY f3.md5 HAVING COUNT(*) > 1)), 0)
		FROM managed_dirs d WHERE d.id = ?`, id).
		Scan(&d.ID, &d.Path, &d.Name, &d.Kind, &d.LastScanAt, &d.Count, &d.TotalSize, &d.DupGroups, &d.DupFiles)
	if err != nil {
		return nil, err
	}
	a.scanMu.Lock()
	d.Scanning = a.scanning[id]
	a.scanMu.Unlock()
	return &d, nil
}

// ---------- categories ----------

func (a *App) CreateCategory(name string, color string, parentID int64) (*Category, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("分类名称不能为空")
	}
	if len([]rune(name)) > 24 {
		return nil, errors.New("分类名称过长")
	}
	if strings.TrimSpace(color) == "" {
		color = "#4f6bf6"
	}
	if parentID > 0 {
		var parentOfParent int64
		if err := a.db.QueryRow("SELECT parent_id FROM categories WHERE id = ?", parentID).Scan(&parentOfParent); err != nil {
			return nil, errors.New("上级分类不存在")
		}
		// 只允许两级：二级分类下面不能再建分类
		if parentOfParent != 0 {
			return nil, errors.New("最多两级分类，子分类下不能再建分类")
		}
	} else {
		parentID = 0
	}
	var maxSort sql.NullInt64
	_ = a.db.QueryRow("SELECT MAX(sort_order) FROM categories WHERE parent_id = ?", parentID).Scan(&maxSort)
	res, err := a.db.Exec("INSERT INTO categories(name, color, parent_id, sort_order, created_at) VALUES(?,?,?,?,?)",
		name, color, parentID, maxSort.Int64+1, time.Now().Unix())
	if err != nil {
		return nil, errors.New("同一层级下已有同名分类")
	}
	id, _ := res.LastInsertId()
	var c Category
	if err := a.db.QueryRow("SELECT id, name, color, parent_id, sort_order FROM categories WHERE id = ?", id).
		Scan(&c.ID, &c.Name, &c.Color, &c.ParentID, &c.Sort); err != nil {
		return nil, err
	}
	return &c, nil
}

func (a *App) UpdateCategory(id int64, name string, color string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("分类名称不能为空")
	}
	// 颜色已经不参与界面展示了，传空就只改名，别把原来的值冲掉
	if strings.TrimSpace(color) == "" {
		if _, err := a.db.Exec("UPDATE categories SET name = ? WHERE id = ?", name, id); err != nil {
			return errors.New("同一层级下已有同名分类")
		}
		return nil
	}
	if _, err := a.db.Exec("UPDATE categories SET name = ?, color = ? WHERE id = ?", name, color, id); err != nil {
		return errors.New("同一层级下已有同名分类")
	}
	return nil
}

// descendantCategoryIDs 返回某分类自身及全部子孙分类的 ID。
func (a *App) descendantCategoryIDs(id int64) []int64 {
	rows, err := a.db.Query("SELECT id, parent_id FROM categories")
	if err != nil {
		return []int64{id}
	}
	defer rows.Close()
	children := map[int64][]int64{}
	for rows.Next() {
		var cid, pid int64
		if rows.Scan(&cid, &pid) == nil {
			children[pid] = append(children[pid], cid)
		}
	}
	out := []int64{id}
	queue := []int64{id}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, kid := range children[cur] {
			out = append(out, kid)
			queue = append(queue, kid)
		}
	}
	return out
}

func (a *App) DeleteCategory(id int64) error {
	ids := a.descendantCategoryIDs(id)
	ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, v := range ids {
		args[i] = v
	}
	if _, err := a.db.Exec("DELETE FROM file_categories WHERE category_id IN ("+ph+")", args...); err != nil {
		return err
	}
	_, err := a.db.Exec("DELETE FROM categories WHERE id IN ("+ph+")", args...)
	return err
}

func (a *App) AssignCategories(fileIDs []int64, categoryIDs []int64, mode string) error {
	if len(fileIDs) == 0 {
		return nil
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	switch mode {
	case "add":
		stmt, err := tx.Prepare("INSERT OR IGNORE INTO file_categories(file_id, category_id, created_at) VALUES(?,?,?)")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, f := range fileIDs {
			for _, c := range categoryIDs {
				if _, err := stmt.Exec(f, c, now); err != nil {
					return err
				}
			}
		}
	case "remove":
		stmt, err := tx.Prepare("DELETE FROM file_categories WHERE file_id = ? AND category_id = ?")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, f := range fileIDs {
			for _, c := range categoryIDs {
				if _, err := stmt.Exec(f, c); err != nil {
					return err
				}
			}
		}
	case "set":
		stmtDel, err := tx.Prepare("DELETE FROM file_categories WHERE file_id = ?")
		if err != nil {
			return err
		}
		defer stmtDel.Close()
		stmtIns, err := tx.Prepare("INSERT OR IGNORE INTO file_categories(file_id, category_id, created_at) VALUES(?,?,?)")
		if err != nil {
			return err
		}
		defer stmtIns.Close()
		for _, f := range fileIDs {
			if _, err := stmtDel.Exec(f); err != nil {
				return err
			}
			for _, c := range categoryIDs {
				if _, err := stmtIns.Exec(f, c, now); err != nil {
					return err
				}
			}
		}
	case "clear":
		stmt, err := tx.Prepare("DELETE FROM file_categories WHERE file_id = ?")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, f := range fileIDs {
			if _, err := stmt.Exec(f); err != nil {
				return err
			}
		}
	default:
		return errors.New("未知操作")
	}
	return tx.Commit()
}

// ---------- files ----------

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

// cleanSubPath 把界面传来的层级路径规整成 "a/b" 形式：
// 统一用 / 分隔、去掉首尾斜线和空段、挡掉 .. 之类的越界写法。
func cleanSubPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	p = strings.Trim(p, "/")
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	keep := make([]string, 0, len(parts))
	for _, s := range parts {
		if s == "" || s == "." || s == ".." {
			continue
		}
		keep = append(keep, s)
	}
	return strings.Join(keep, "/")
}

// ListSubDirs 列出文件夹里「当前这一层」的子文件夹，供界面一层一层往下钻。
// 直接读磁盘：空文件夹也能看到，不必等里面建档出文件才出现。
func (a *App) ListSubDirs(dirID int64, subPath string) ([]SubDir, error) {
	out := []SubDir{}
	if a.db == nil {
		return out, errors.New("数据未就绪")
	}
	var root string
	if err := a.db.QueryRow("SELECT path FROM managed_dirs WHERE id = ?", dirID).Scan(&root); err != nil {
		return out, errors.New("文件夹不存在")
	}
	sub := cleanSubPath(subPath)
	abs := root
	if sub != "" {
		abs = filepath.Join(root, filepath.FromSlash(sub))
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return out, errors.New("这一层目录读不了，可能已被移动或删除")
	}

	// 每个子文件夹里（含更深层）已经建档多少个文件、总共多大，一次分组查完，不逐条回表
	counts := map[string]int{}
	sums := map[string]int64{}
	var rows *sql.Rows
	var qerr error
	if sub == "" {
		rows, qerr = a.db.Query(`SELECT substr(rel_path,1,instr(rel_path,'/')-1) AS d, COUNT(*), COALESCE(SUM(size),0)
			FROM files WHERE dir_id = ? AND missing = 0 AND instr(rel_path,'/')>0 GROUP BY d`, dirID)
	} else {
		rows, qerr = a.db.Query(`SELECT substr(rest,1,instr(rest,'/')-1) AS d, COUNT(*), COALESCE(SUM(size),0) FROM (
			SELECT substr(rel_path, length(?) + 2) AS rest, size FROM files
			WHERE dir_id = ? AND missing = 0 AND rel_path LIKE ? ESCAPE '\') WHERE instr(rest,'/')>0 GROUP BY d`,
			sub, dirID, escapeLike(sub)+"/%")
	}
	if qerr == nil {
		for rows.Next() {
			var name string
			var n int
			var sz int64
			if rows.Scan(&name, &n, &sz) == nil {
				counts[name] = n
				sums[name] = sz
			}
		}
		rows.Close()
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if shouldSkipDir(name) || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		p := filepath.Join(abs, name)
		if isInside(p, a.dataDir) || isInside(p, a.thumbDir) {
			continue
		}
		rel := name
		if sub != "" {
			rel = sub + "/" + name
		}
		out = append(out, SubDir{Name: name, Rel: rel, Count: counts[name], TotalSize: sums[name]})
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (a *App) ListFiles(q ListQuery) (*ListResult, error) {
	if a.db == nil {
		return nil, errors.New("数据未就绪")
	}
	kw := strings.TrimSpace(q.Keyword)
	where := []string{"f.missing = 0"}
	args := []any{}
	switch q.Scope {
	case "upload":
		where = append(where, "f.source = 'upload'")
	case "category":
		// 选中分类时，子分类里的文件也一并展示
		catIDs := a.descendantCategoryIDs(q.CategoryID)
		ph := strings.TrimSuffix(strings.Repeat("?,", len(catIDs)), ",")
		where = append(where, "EXISTS (SELECT 1 FROM file_categories fc WHERE fc.file_id = f.id AND fc.category_id IN ("+ph+"))")
		for _, cid := range catIDs {
			args = append(args, cid)
		}
	case "dir":
		// 目录档案本身是递归建档的：默认只看当前这一层，
		// 用 SubPath 一层一层往下钻；有关键词时在整个目录树里搜，免得深层文件搜不到。
		sub := cleanSubPath(q.SubPath)
		if kw != "" || sub == "" {
			where = append(where, "f.dir_id = ?")
			args = append(args, q.DirID)
			if kw == "" {
				where = append(where, "instr(f.rel_path, '/') = 0")
			}
		} else {
			// substr 用 SQLite 的 length() 算字符数（不是 Go 的字节数），
			// 否则中文文件名会把偏移算歪，深层文件全被当成这一层。
			where = append(where,
				"f.dir_id = ?",
				`f.rel_path LIKE ? ESCAPE '\'`,
				"instr(substr(f.rel_path, length(?) + 2), '/') = 0")
			args = append(args, q.DirID, escapeLike(sub)+"/%", sub)
		}
	case "uncategorized":
		where = append(where, "NOT EXISTS (SELECT 1 FROM file_categories fc WHERE fc.file_id = f.id)")
	case "missing":
		where = []string{"f.missing = 1"}
	}
	if q.IncludeMissing && q.Scope != "missing" {
		for i, w := range where {
			if w == "f.missing = 0" {
				where = append(where[:i], where[i+1:]...)
				break
			}
		}
	}
	if k := strings.TrimSpace(q.Kind); k != "" && k != "all" {
		where = append(where, "f.kind = ?")
		args = append(args, k)
	}
	if kw != "" {
		where = append(where, `f.name LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(kw)+"%")
	}
	whereSQL := strings.Join(where, " AND ")

	sortSQL := "f.mtime DESC, f.id DESC"
	switch q.Sort {
	case "mtime_asc":
		sortSQL = "f.mtime ASC, f.id ASC"
	case "name_asc":
		sortSQL = "f.name COLLATE NOCASE ASC"
	case "name_desc":
		sortSQL = "f.name COLLATE NOCASE DESC"
	case "size_desc":
		sortSQL = "f.size DESC"
	case "size_asc":
		sortSQL = "f.size ASC"
	case "created_desc":
		sortSQL = "f.created_at DESC, f.id DESC"
	}

	page := q.Page
	if page < 1 {
		page = 1
	}
	size := q.PageSize
	if size < 1 || size > 300 {
		size = 60
	}

	var total int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM files f WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, err
	}

	query := `SELECT f.id, f.name, f.ext, f.kind, f.size, f.mtime, f.created_at, f.abs_path,
		f.rel_path, f.source, COALESCE(f.dir_id,0), COALESCE(d.name,''), f.thumb_status, f.missing, f.md5
		FROM files f LEFT JOIN managed_dirs d ON d.id = f.dir_id
		WHERE ` + whereSQL + ` ORDER BY ` + sortSQL + ` LIMIT ? OFFSET ?`
	rows, err := a.db.Query(query, append(args, size, (page-1)*size)...)
	if err != nil {
		return nil, err
	}
	items := []FileItem{}
	ids := []int64{}
	for rows.Next() {
		var f FileItem
		var missing int
		if err := rows.Scan(&f.ID, &f.Name, &f.Ext, &f.Kind, &f.Size, &f.Mtime, &f.CreatedAt,
			&f.AbsPath, &f.RelPath, &f.Source, &f.DirID, &f.DirName, &f.ThumbStatus, &missing, &f.MD5); err != nil {
			rows.Close()
			return nil, err
		}
		f.Missing = missing == 1
		f.Categories = []CategoryRef{}
		items = append(items, f)
		ids = append(ids, f.ID)
	}
	rows.Close()

	// 同一个文件夹里内容重复的文件，列表上打个「重复」标记（一次聚合查询，不逐条回表）
	if q.Scope == "dir" {
		a.markDupFiles(q.DirID, items)
	}

	if len(ids) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		args2 := make([]any, len(ids))
		for i, id := range ids {
			args2[i] = id
		}
		crows, err := a.db.Query(`SELECT fc.file_id, c.id, c.name, c.color FROM file_categories fc
			JOIN categories c ON c.id = fc.category_id WHERE fc.file_id IN (`+ph+`) ORDER BY c.sort_order, c.id`, args2...)
		if err == nil {
			idx := map[int64]int{}
			for i, f := range items {
				idx[f.ID] = i
			}
			for crows.Next() {
				var fid int64
				var ref CategoryRef
				if crows.Scan(&fid, &ref.ID, &ref.Name, &ref.Color) == nil {
					if i, ok := idx[fid]; ok {
						items[i].Categories = append(items[i].Categories, ref)
					}
				}
			}
			crows.Close()
		}
	}

	// 缩略图按需生成：只有这一页真的被查出来（用户马上要看到）的图片/视频才排队。
	// 从没被翻到过的文件永远不会生成缩略图，接管几万个文件也不会一上来就炸满 CPU。
	if a.thumbCh != nil {
		for i := range items {
			it := &items[i]
			if it.Kind != "image" && it.Kind != "video" {
				continue
			}
			// ready 已经有图；failed 说明解不出来（坏图、不支持的编码），needplugin 说明
			// 这台电脑没装 ffmpeg / mpv、系统解码器也解不了（1.56.0），这两种都不自动重试，
			// 需要时用右键「重新生成缩略图」手动触发（装了插件后点一下就能出来）
			if it.ThumbStatus == "ready" || it.ThumbStatus == "failed" || it.ThumbStatus == "needplugin" {
				continue
			}
			a.enqueueThumb(it.ID)
		}
	}

	return &ListResult{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func (a *App) GetFile(id int64) (*FileItem, error) {
	var f FileItem
	var missing int
	err := a.db.QueryRow(`SELECT f.id, f.name, f.ext, f.kind, f.size, f.mtime, f.created_at, f.abs_path,
		f.rel_path, f.source, COALESCE(f.dir_id,0), COALESCE(d.name,''), f.thumb_status, f.missing
		FROM files f LEFT JOIN managed_dirs d ON d.id = f.dir_id WHERE f.id = ?`, id).
		Scan(&f.ID, &f.Name, &f.Ext, &f.Kind, &f.Size, &f.Mtime, &f.CreatedAt,
			&f.AbsPath, &f.RelPath, &f.Source, &f.DirID, &f.DirName, &f.ThumbStatus, &missing)
	if err != nil {
		return nil, errors.New("文件记录不存在")
	}
	f.Missing = missing == 1
	f.Categories = []CategoryRef{}
	rows, err := a.db.Query(`SELECT c.id, c.name, c.color FROM file_categories fc
		JOIN categories c ON c.id = fc.category_id WHERE fc.file_id = ? ORDER BY c.sort_order, c.id`, id)
	if err == nil {
		for rows.Next() {
			var ref CategoryRef
			if rows.Scan(&ref.ID, &ref.Name, &ref.Color) == nil {
				f.Categories = append(f.Categories, ref)
			}
		}
		rows.Close()
	}
	return &f, nil
}

// DeleteFiles 删除文件。
// deleteFromDisk=true 时是**真删除**：从磁盘上把文件删掉，不只是移除档案记录。
// 无论文件是手机上传来的还是接管目录里的，都一视同仁地删。
// 磁盘删不掉（被别的程序占用、只读等）时**保留档案**并把失败的名字报给界面，
// 避免出现「列表里没了、磁盘上还在」这种自欺欺人的状态。
func (a *App) DeleteFiles(ids []int64, deleteFromDisk bool) error {
	if len(ids) == 0 {
		return nil
	}
	// 先把要删的文件读出来，再开事务只做写。
	// 反过来「事务里先 SELECT 再 DELETE」会在 WAL 下把读快照升级成写事务，
	// 碰上连接池里别的连接刚提交过就会报 database is locked (517)。
	type row struct {
		id   int64
		abs  string
		name string
	}
	wanted := make([]row, 0, len(ids))
	for _, id := range ids {
		var abs, name string
		if err := a.db.QueryRow("SELECT abs_path, name FROM files WHERE id = ?", id).Scan(&abs, &name); err != nil {
			continue
		}
		wanted = append(wanted, row{id: id, abs: abs, name: name})
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var failed []string
	for _, r := range wanted {
		if deleteFromDisk {
			if rerr := os.Remove(r.abs); rerr != nil && !os.IsNotExist(rerr) {
				log.Printf("delete %s: %v", r.abs, rerr)
				failed = append(failed, r.name)
				continue
			}
		}
		_ = os.Remove(filepath.Join(a.thumbDir, fmt.Sprintf("%d.jpg", r.id)))
		if _, err := tx.Exec("DELETE FROM file_categories WHERE file_id = ?", r.id); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM files WHERE id = ?", r.id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.emit("files:changed", nil)
	if len(failed) > 0 {
		return fmt.Errorf("有 %d 个文件没能删掉（可能正被其他程序打开，或没有权限），档案已保留：%s",
			len(failed), strings.Join(failed, "、"))
	}
	return nil
}
