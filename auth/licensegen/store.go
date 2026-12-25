package main

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // 纯 Go 的 SQLite 驱动，不需要 CGO / gcc

	"onlyforyou/auth/core"
)

// HistoryItem 一条历史授权码记录（对应 license_history 表的一行）。
// 表结构：软件标识 software_id、软件名称 software_name、签发时间 issued_at、
// 有效期截止时间 expiry、机器码 machine、授权码 code、签名 signature、用户备注 note。
type HistoryItem struct {
	ID           int64  `json:"id"`
	SoftwareID   string `json:"softwareId"`
	SoftwareName string `json:"softwareName"`
	IssuedAt     int64  `json:"issuedAt"`
	IssuedText   string `json:"issuedText"` // 签发时间（本地时间文本）
	Expiry       int64  `json:"expiry"`
	ExpiryText   string `json:"expiryText"` // 有效期截止时间（本地时间文本；永久为「永久有效」）
	Permanent    bool   `json:"permanent"`
	Machine      string `json:"machine"`
	Code         string `json:"code"`      // 授权码 base64
	Signature    string `json:"signature"` // 签名（Ed25519 64 字节，base64 存储）
	Note         string `json:"note"`      // 用户备注：只作记录，和授权码生成无关
}

const historySchema = `
CREATE TABLE IF NOT EXISTS license_history (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	software_id   TEXT    NOT NULL,
	software_name TEXT    NOT NULL,
	issued_at     INTEGER NOT NULL,
	expiry        INTEGER NOT NULL,
	machine       TEXT    NOT NULL,
	code          TEXT    NOT NULL,
	signature     TEXT    NOT NULL DEFAULT '',
	note          TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_license_history_issued ON license_history(issued_at DESC, id DESC);
`

// Store 历史记录数据库（SQLite 文件）。
type Store struct {
	db   *sql.DB
	path string
}

// OpenStore 打开（没有就创建）SQLite 数据库文件，并建好 license_history 表。
func OpenStore(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("历史记录数据库路径为空")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据库目录失败：%w", err)
		}
	}
	// WAL 模式 + busy_timeout，读写不互相堵
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite 单文件，固定一个连接，省得并发写锁打架
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(historySchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化历史记录表失败：%w", err)
	}
	return &Store{db: db, path: path}, nil
}

// Path 数据库文件路径。
func (s *Store) Path() string { return s.path }

// Close 关闭数据库连接。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Add 插入一条历史授权码记录，返回自增 id。
func (s *Store) Add(it HistoryItem) (int64, error) {
	if s == nil || s.db == nil {
		return 0, errors.New("历史记录数据库没打开")
	}
	res, err := s.db.Exec(
		`INSERT INTO license_history (software_id, software_name, issued_at, expiry, machine, code, signature, note)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		it.SoftwareID, it.SoftwareName, it.IssuedAt, it.Expiry, it.Machine, it.Code, it.Signature, it.Note,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// escapeLike 把 LIKE 通配符转义掉，按用户输入的字面意思查。
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// List 查历史记录，按签发时间倒序（最新在最前）。
// keyword 为空返回全部；不为空则模糊匹配 软件标识 / 软件名称 / 机器码 / 授权码 / 签名 / 用户备注。
// limit <= 0 时默认最多返回 500 条。
func (s *Store) List(keyword string, limit int) ([]HistoryItem, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("历史记录数据库没打开")
	}
	if limit <= 0 {
		limit = 500
	}
	kw := strings.TrimSpace(keyword)
	const cols = `id, software_id, software_name, issued_at, expiry, machine, code, signature, note`
	var rows *sql.Rows
	var err error
	if kw == "" {
		rows, err = s.db.Query(`SELECT `+cols+` FROM license_history ORDER BY issued_at DESC, id DESC LIMIT ?`, limit)
	} else {
		like := "%" + escapeLike(kw) + "%"
		rows, err = s.db.Query(
			`SELECT `+cols+` FROM license_history
			 WHERE software_id LIKE ? ESCAPE '\' OR software_name LIKE ? ESCAPE '\' OR machine LIKE ? ESCAPE '\'
			    OR code LIKE ? ESCAPE '\' OR signature LIKE ? ESCAPE '\' OR note LIKE ? ESCAPE '\'
			 ORDER BY issued_at DESC, id DESC LIMIT ?`,
			like, like, like, like, like, like, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]HistoryItem, 0, 16)
	for rows.Next() {
		var it HistoryItem
		if err := rows.Scan(&it.ID, &it.SoftwareID, &it.SoftwareName, &it.IssuedAt, &it.Expiry, &it.Machine, &it.Code, &it.Signature, &it.Note); err != nil {
			return nil, err
		}
		it.IssuedText = core.FormatTS(it.IssuedAt)
		it.ExpiryText = core.ExpiryText(it.Expiry)
		it.Permanent = core.IsPermanent(it.Expiry)
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// signatureOfCode 从授权码里解出签名（64 字节），转成 base64 存库。
func signatureOfCode(code string) string {
	lic, err := core.ParseLicense(code)
	if err != nil || len(lic.Signature) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(lic.Signature)
}

// defaultHistoryPath 历史记录数据库文件位置：环境变量 OFY_HISTORY_DB 优先，
// 否则放在 exe 同目录的 license-history.db。
func defaultHistoryPath() string {
	if p := strings.TrimSpace(os.Getenv("OFY_HISTORY_DB")); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "license-history.db")
	}
	return "license-history.db"
}
