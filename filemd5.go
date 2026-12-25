package main

// MD5 去重：判断「是不是同一个文件」。
//
// 规则（和用户确认过的语义）：
//   - 同一个文件夹里，MD5 相同 = 同一个文件，不允许重复保存；
//   - 同名但 MD5 不同 = 不同文件，保存时自动加 (1) (2) 后缀，不覆盖、不丢内容。
//
// 为了不让大文件多读一遍盘，上传时是「边写边算」；对目录里还没算过 MD5 的老档案，
// 只在「大小相同」的候选上现场算一次（MD5 相同必然大小相同，所以候选通常只有 0~1 个）。

import (
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
)

// fileMD5 算磁盘文件的 MD5。
func fileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// dupError 表示「这个文件夹里已经有内容一模一样的文件」。
// 上传流程把它当正常结果处理（不报 500），手机端显示「已存在，已跳过」。
type dupError struct {
	ID   int64  // 已有档案的 id
	Name string // 已有档案的名字（可能带 (1) 后缀，跟原文件名不同）
}

func (e *dupError) Error() string {
	return "这个文件夹里已经有内容完全相同的文件了（" + e.Name + "）"
}

// findSameContent 在指定文件夹里找内容相同的档案，返回它的 id 和名字（找不到返回 0, ""）。
// 先查已经算过 MD5 的；再对「大小相同但还没算 MD5」的档案现场算一次，
// 这样接管进来的老文件也能拦住重复上传。
func (a *App) findSameContent(dirID int64, sum string, size int64) (int64, string) {
	type cand struct {
		id   int64
		path string
		name string
	}
	collect := func(query string, args ...interface{}) []cand {
		rows, err := a.db.Query(query, args...)
		if err != nil {
			return nil
		}
		defer rows.Close()
		var list []cand
		for rows.Next() {
			var c cand
			if rows.Scan(&c.id, &c.path, &c.name) == nil {
				list = append(list, c)
			}
		}
		return list
	}

	// 1) 已有 MD5 的档案，直接比
	for _, c := range collect(`SELECT id, abs_path, name FROM files
		WHERE dir_id = ? AND md5 = ? AND md5 <> '' AND missing = 0`, dirID, sum) {
		if st, err := os.Stat(c.path); err == nil && !st.IsDir() {
			return c.id, c.name
		}
	}

	// 2) 只对「大小相同、还没算 MD5」的档案现场算（重复文件大小必然相同）
	for _, c := range collect(`SELECT id, abs_path, name FROM files
		WHERE dir_id = ? AND md5 = '' AND missing = 0 AND size = ?`, dirID, size) {
		st, err := os.Stat(c.path)
		if err != nil || st.IsDir() || st.Size() != size {
			continue
		}
		got, err := fileMD5(c.path)
		if err != nil {
			continue
		}
		_, _ = a.db.Exec("UPDATE files SET md5 = ? WHERE id = ?", got, c.id)
		if got == sum {
			return c.id, c.name
		}
	}
	return 0, ""
}
