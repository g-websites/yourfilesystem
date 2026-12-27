package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/png"
)

const thumbMaxEdge = 720

// 缩略图是「缓存」，不是「数据」：它随时能从原文件重新做出来，所以必须有上限。
// 超过上限就按「最久没被看过」淘汰——删掉文件、库里状态退回 none，
// 下次翻到这一页再重新生成（图片几十毫秒，视频走 ffmpeg 一般一秒内）。
// 这样接管几十万个文件也不会把硬盘慢慢堆满，占用稳定停在上限附近。
const (
	thumbSweepEvery    = 20          // 每新生成这么多张，检查一次
	thumbSweepInterval = time.Minute // 挂着不操作时也每分钟收一次
)

// 上限做成变量只是为了让测试能调小、让长期现场可以用环境变量临时收紧；平时不要改。
var (
	thumbCacheMaxItems       = 5000      // 最多留 5000 张
	thumbCacheMaxBytes int64 = 400 << 20 // 或者总量到 400 MB，先撞哪个按哪个
	thumbKeepRecentSec       = 300       // 最近这么多秒内被看过的，即使超限也不删
)

func (a *App) startThumbWorkers(n int) {
	a.thumbCh = make(chan int64, 20000)
	a.readyCh = make(chan int64, 20000)
	a.stopCh = make(chan struct{})
	for i := 0; i < n; i++ {
		a.workers.Add(1)
		go a.thumbWorker()
	}
	a.workers.Add(1)
	go a.readyBatcher()
	a.workers.Add(1)
	go a.thumbJanitor()
}

// enqueueThumb 把一个文件排进缩略图队列（幂等：同一个 id 在队列里时不会重复排队）。
// 现在的策略是「按需生成」：只有列表真的查出来、要显示给用户的文件才进队列，
// 接管几万个文件的目录也不会一上来就把 CPU 吃满。
func (a *App) enqueueThumb(id int64) {
	if a.thumbCh == nil {
		return
	}
	a.thumbMu.Lock()
	if a.thumbQueued == nil {
		a.thumbQueued = map[int64]bool{}
	}
	if a.thumbQueued[id] {
		a.thumbMu.Unlock()
		return
	}
	a.thumbQueued[id] = true
	a.thumbMu.Unlock()
	select {
	case a.thumbCh <- id:
	default:
		// 队列满了（2 万），这次先放弃，等下次列表刷新再排
		a.thumbMu.Lock()
		delete(a.thumbQueued, id)
		a.thumbMu.Unlock()
	}
}

func (a *App) doneThumb(id int64) {
	a.thumbMu.Lock()
	delete(a.thumbQueued, id)
	a.thumbMu.Unlock()
}

func (a *App) thumbWorker() {
	defer a.workers.Done()
	for {
		select {
		case <-a.stopCh:
			return
		case id := <-a.thumbCh:
			a.processThumb(id)
			a.doneThumb(id)
		}
	}
}

func (a *App) setThumb(id int64, status string, mtime int64) {
	_, _ = a.db.Exec("UPDATE files SET thumb_status = ?, thumb_mtime = ?, thumb_bytes = 0 WHERE id = ?", status, mtime, id)
}

// markThumbReady 记下生成结果、缩略图体积，并把「最近被看过」刷成现在。
func (a *App) markThumbReady(id, mtime, bytes int64) {
	_, _ = a.db.Exec("UPDATE files SET thumb_status = 'ready', thumb_mtime = ?, thumb_bytes = ?, thumb_used = ? WHERE id = ?",
		mtime, bytes, time.Now().Unix(), id)
}

// touchThumb 记「这张缩略图刚被前端真正取走」。
// 列表每次刷新都会重新请求一遍，写库没必要那么密：同一张 2 分钟内只记一次。
func (a *App) touchThumb(id int64) {
	now := time.Now().Unix()
	a.thumbMu.Lock()
	if a.thumbSeen == nil {
		a.thumbSeen = map[int64]int64{}
	}
	if last, ok := a.thumbSeen[id]; ok && now-last < 120 {
		a.thumbMu.Unlock()
		return
	}
	if len(a.thumbSeen) > 4000 {
		a.thumbSeen = map[int64]int64{} // 纯内存小表，别让它无限长
	}
	a.thumbSeen[id] = now
	a.thumbMu.Unlock()
	_, _ = a.db.Exec("UPDATE files SET thumb_used = ? WHERE id = ?", now, id)
}

func (a *App) processThumb(id int64) {
	if a.db == nil {
		return
	}
	var abs, kind string
	var mtime, size int64
	if err := a.db.QueryRow("SELECT abs_path, kind, mtime, size FROM files WHERE id = ?", id).Scan(&abs, &kind, &mtime, &size); err != nil {
		return
	}
	if kind != "image" && kind != "video" {
		a.setThumb(id, "none", mtime)
		return
	}
	if _, err := os.Stat(abs); err != nil {
		a.setThumb(id, "failed", mtime)
		return
	}
	out := filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg")
	var terr error
	switch kind {
	case "image":
		terr = makeImageThumb(abs, out)
		if terr != nil && a.findFFmpeg() != "" {
			_ = os.Remove(out)
			if err2 := a.makeFFmpegImageThumb(abs, out); err2 == nil {
				terr = nil
			}
		}
	case "video":
		terr = a.makeVideoThumb(abs, out)
	}
	if terr != nil {
		log.Printf("thumb %d (%s): %v", id, abs, terr)
		if errors.Is(terr, errThumbNeedPlugin) {
			// 没插件、系统也解不了：记成 needplugin，前端会在视频详情里提醒装插件
			a.setThumb(id, "needplugin", mtime)
			return
		}
		a.setThumb(id, "failed", mtime)
		return
	}
	st, serr := os.Stat(out)
	if serr != nil || st.Size() == 0 {
		a.setThumb(id, "failed", mtime)
		return
	}
	a.markThumbReady(id, mtime, st.Size())
	a.noteThumbGenerated()
	select {
	case a.readyCh <- id:
	default:
	}
}

// noteThumbGenerated 累计新生成的张数，到一定数量触发一次缓存清理（异步，不挡 worker）。
func (a *App) noteThumbGenerated() {
	a.sweepMu.Lock()
	a.thumbGen++
	n := a.thumbGen
	if n >= thumbSweepEvery {
		a.thumbGen = 0
	}
	a.sweepMu.Unlock()
	if n >= thumbSweepEvery {
		go a.sweepThumbs()
	}
}

// sweepThumbs 把缩略图缓存收回到上限以内，返回删掉了几张。
func (a *App) sweepThumbs() int {
	if a.db == nil {
		return 0
	}
	a.sweepMu.Lock()
	defer a.sweepMu.Unlock()

	var count, bytes int64
	if err := a.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(thumb_bytes),0)
		FROM files WHERE thumb_status = 'ready'`).Scan(&count, &bytes); err != nil {
		return 0
	}
	limitItems := int64(thumbCacheMaxItems)
	if count <= limitItems && bytes <= thumbCacheMaxBytes {
		return 0
	}
	drop := count - limitItems
	if over := bytes - thumbCacheMaxBytes; over > 0 {
		avg := bytes / count
		if avg < 1 {
			avg = 1
		}
		if n := over/avg + 1; n > drop {
			drop = n
		}
	}
	if drop <= 0 {
		return 0
	}
	drop += drop/10 + 1 // 多删一成，免得刚生成几张又立刻撞线

	// 只动「最近一分钟没被看过」的：正在屏幕上这一两屏永远不删，
	// 否则会变成「删掉→立刻重新生成→再删掉」的无谓抖动。
	// 极端情况（一分钟内翻过上万个文件）会临时超出上限，停手一分钟后自动收回。
	cut := time.Now().Unix() - int64(thumbKeepRecentSec)
	rows, err := a.db.Query(`SELECT id FROM files WHERE thumb_status = 'ready' AND thumb_used <= ?
		ORDER BY thumb_used ASC, id ASC LIMIT ?`, cut, drop)
	if err != nil {
		return 0
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()

	removed := 0
	for _, id := range ids {
		_ = os.Remove(filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg"))
		if _, err := a.db.Exec("UPDATE files SET thumb_status = 'none', thumb_bytes = 0, thumb_used = 0 WHERE id = ?", id); err == nil {
			removed++
		}
	}
	if removed > 0 {
		log.Printf("thumb cache: trimmed %d (was %d items / %.1f MB)", removed, count, float64(bytes)/1048576)
		a.emit("thumbs:swept", removed)
	}
	return removed
}

// backfillThumbCache 给 1.13 及更早版本生成的缩略图补上体积和「最后访问时间」。
// 老库里这两列都是 0，不补的话一升级就会全被当成「最久没看过」优先删掉。
func (a *App) backfillThumbCache() {
	if a.db == nil {
		return
	}
	var flag string
	_ = a.db.QueryRow("SELECT value FROM settings WHERE key = 'thumb_lru_backfilled'").Scan(&flag)
	if flag == "1" {
		return
	}
	rows, err := a.db.Query(`SELECT id FROM files
		WHERE thumb_status = 'ready' AND (thumb_bytes = 0 OR thumb_used = 0)`)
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
		_, _ = a.db.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES('thumb_lru_backfilled','1')")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		return
	}
	fixed := 0
	for _, id := range ids {
		p := filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg")
		st, serr := os.Stat(p)
		if serr != nil {
			// 文件已经不在，状态对不上，退回 none 让它重新排队
			_, _ = tx.Exec("UPDATE files SET thumb_status = 'none', thumb_bytes = 0, thumb_used = 0 WHERE id = ?", id)
			continue
		}
		// 缩略图文件的修改时间最接近「当初生成它的时间」，拿它当访问时间最公平
		_, _ = tx.Exec("UPDATE files SET thumb_bytes = ?, thumb_used = ? WHERE id = ?",
			st.Size(), st.ModTime().Unix(), id)
		fixed++
	}
	_, _ = tx.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES('thumb_lru_backfilled','1')")
	_ = tx.Commit()
	log.Printf("thumb cache: backfilled %d legacy thumbs", fixed)
}

// cleanOrphanThumbs 删掉「磁盘上还留着、库里已经不是 ready」的缩略图文件。
func (a *App) cleanOrphanThumbs() {
	entries, err := os.ReadDir(a.thumbDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-10 * time.Minute)
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".jpg") {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil || info.ModTime().After(cutoff) {
			continue // 刚写出来的先别动
		}
		id, perr := strconv.ParseInt(strings.TrimSuffix(e.Name(), ".jpg"), 10, 64)
		if perr != nil {
			continue
		}
		var status string
		if err := a.db.QueryRow("SELECT thumb_status FROM files WHERE id = ?", id).Scan(&status); err != nil {
			_ = os.Remove(filepath.Join(a.thumbDir, e.Name()))
			removed++
			continue
		}
		if status != "ready" {
			_ = os.Remove(filepath.Join(a.thumbDir, e.Name()))
			removed++
		}
	}
	if removed > 0 {
		log.Printf("thumb cache: cleaned %d orphan files", removed)
	}
}

// thumbJanitor 开机补历史数据并收一次缓存，之后每 10 分钟看一次。
func (a *App) thumbJanitor() {
	defer a.workers.Done()
	a.backfillThumbCache()
	a.sweepThumbs()
	a.cleanOrphanThumbs()
	t := time.NewTicker(thumbSweepInterval)
	defer t.Stop()
	for {
		select {
		case <-a.stopCh:
			return
		case <-t.C:
			a.sweepThumbs()
			a.cleanOrphanThumbs()
		}
	}
}

func (a *App) readyBatcher() {
	defer a.workers.Done()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	batch := make([]int64, 0, 32)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		ids := make([]int64, len(batch))
		copy(ids, batch)
		batch = batch[:0]
		a.emit("thumbs:ready", ids)
	}
	for {
		select {
		case <-a.stopCh:
			flush()
			return
		case id := <-a.readyCh:
			batch = append(batch, id)
			if len(batch) >= 64 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func fitImage(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	if w <= maxEdge && h <= maxEdge {
		return src
	}
	scale := float64(maxEdge) / float64(max(w, h))
	nw, nh := int(float64(w)*scale+0.5), int(float64(h)*scale+0.5)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func makeImageThumb(srcPath, dstPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return errors.New("无效图片")
	}
	if int64(cfg.Width)*int64(cfg.Height) > 160_000_000 {
		return errors.New("图片像素过大")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	thumb := fitImage(img, thumbMaxEdge)
	if o := jpegOrientation(srcPath); o > 1 {
		thumb = applyOrientation(thumb, o)
	}
	return writeJPEG(thumb, dstPath, 84)
}

func writeJPEG(img image.Image, dstPath string, quality int) error {
	tmp := dstPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := jpeg.Options{Quality: quality}
	if err := jpeg.Encode(f, img, &enc); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dstPath)
}

// makeFFmpegImageThumb 用 ffmpeg 给图片生成缩略图（HEIC/TIFF 等 Go 标准库解不了的格式）。
// 复用图片预览的转码逻辑，HEIC 分块图走 -s 缩放，避免 -vf 与 Tile Grid 冲突。
func (a *App) makeFFmpegImageThumb(srcPath, dstPath string) error {
	body, err := a.transcodeImageJPEGAt(srcPath, thumbMaxEdge, "4")
	if err != nil {
		return err
	}
	tmp := dstPath + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dstPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// retryFailedHeicThumbsOnce 修复 HEIC 分块图缩放后，把之前解不了而记为 failed 的照片重新排队一次。
// 用 settings 里的标记保证只做一次，避免每次启动都把真正的坏图反复排进队列。
func (a *App) retryFailedHeicThumbsOnce() {
	if a.db == nil {
		return
	}
	const key = "heic_thumb_retry_v1"
	var flag string
	_ = a.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&flag)
	if flag == "1" {
		return
	}
	res, err := a.db.Exec(`UPDATE files SET thumb_status = 'pending', thumb_bytes = 0, thumb_used = 0
		WHERE kind = 'image' AND thumb_status IN ('failed', 'needplugin')
		  AND (lower(name) LIKE '%.heic' OR lower(name) LIKE '%.heif')`)
	if err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			log.Printf("heic thumbs: 重新排队 %d 张之前失败的 HEIC 缩略图", n)
		}
	}
	_, _ = a.db.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES(?, '1')", key)
}

func (a *App) makeFFmpegThumb(srcPath, dstPath, seek string) error {
	ff := a.findFFmpeg()
	if ff == "" {
		return errors.New("未找到 ffmpeg，无法为视频生成缩略图")
	}
	attempt := func(ss string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		args := []string{"-hide_banner", "-loglevel", "error", "-y"}
		if ss != "" {
			args = append(args, "-ss", ss)
		}
		args = append(args, "-i", srcPath, "-frames:v", "1",
			"-vf", fmt.Sprintf("scale=%d:-2", thumbMaxEdge), "-q:v", "4", dstPath)
		cmd := exec.CommandContext(ctx, ff, args...)
		hideWindow(cmd)
		var stderr []byte
		if b, err := cmd.CombinedOutput(); err != nil {
			stderr = b
			_ = os.Remove(dstPath)
			if len(stderr) > 0 {
				return fmt.Errorf("%v: %s", err, string(stderr))
			}
			return err
		}
		return nil
	}
	if seek != "" {
		if err := attempt(seek); err == nil {
			if st, serr := os.Stat(dstPath); serr == nil && st.Size() > 0 {
				return nil
			}
		}
		_ = os.Remove(dstPath)
	}
	if err := attempt(""); err != nil {
		return err
	}
	if st, err := os.Stat(dstPath); err != nil || st.Size() == 0 {
		return errors.New("未能生成视频封面")
	}
	return nil
}

// 视频封面三条腿的顺序（1.56.0）：
//
//	① 装了 ffmpeg → 用 ffmpeg（两个插件都装了也优先它：能指定时间点、能缩放、兼容性最好）
//	② 没 ffmpeg 但装了 mpv → 用 mpv 的 encoding 模式抽一帧
//	③ 两个都没有 → 用 Windows 自带的 Media Foundation 源读取器（系统解码器）
//	④ 连系统解码器也解不了 → 提醒用户装插件（不再默默显示一个类型图标）
//
// errThumbNeedPlugin 就是第 ④ 步的信号：processThumb 看到它会把状态记成 needplugin，
// 前端据此在视频详情里给一句说明 + 「安装插件」按钮。
var errThumbNeedPlugin = errors.New("视频封面需要 ffmpeg 或 mpv 插件：这台电脑没装这两个插件，系统自带的解码器也解不了这个格式")

// makeVideoThumb 按上面的顺序给视频做封面，成功返回 nil。
func (a *App) makeVideoThumb(srcPath, dstPath string) error {
	var attempts []string

	ffmpeg := a.findFFmpeg()
	mpv := a.findMpv()

	if ffmpeg != "" {
		err := a.makeFFmpegThumb(srcPath, dstPath, "1")
		if err == nil {
			return nil
		}
		attempts = append(attempts, "ffmpeg: "+err.Error())
		_ = os.Remove(dstPath)
	}

	if mpv != "" {
		err := makeMpvThumb(mpv, srcPath, dstPath, 1)
		if err == nil {
			return nil
		}
		attempts = append(attempts, "mpv: "+err.Error())
		_ = os.Remove(dstPath)
	}

	err := makeMFThumb(srcPath, dstPath)
	if err == nil {
		return nil
	}
	attempts = append(attempts, "系统解码器: "+err.Error())
	_ = os.Remove(dstPath)

	// 两个插件都没装，系统也解不了 —— 这才是「该装插件了」的场景。
	// 插件装着但还是失败，说明是文件本身的问题（损坏、截断），别误导用户去装插件。
	if ffmpeg == "" && mpv == "" {
		return fmt.Errorf("%w（%s）", errThumbNeedPlugin, strings.Join(attempts, "；"))
	}
	return fmt.Errorf("视频封面生成失败（%s）", strings.Join(attempts, "；"))
}

// makeMpvThumb 用 mpv 的 encoding 模式把某一秒的一帧写成 jpg。
// 参数用等号形式，避免 mpv 把路径当选项值解析出错。
func makeMpvThumb(mpvPath, srcPath, dstPath string, seekSec int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	args := []string{
		"--no-config",
		"--really-quiet",
		"--no-audio",
		"--no-sub",
		"--no-osc",
		"--no-input-default-bindings",
		"--start=" + strconv.Itoa(seekSec),
		"--frames=1",
		"--of=image2",
		"--ovc=mjpeg",
		"--ovcopts=q=3",
		"--vf=scale=" + strconv.Itoa(thumbMaxEdge) + ":-2",
		"--o=" + dstPath,
		srcPath,
	}
	cmd := exec.CommandContext(ctx, mpvPath, args...)
	hideWindow(cmd)
	var stderr []byte
	out, err := cmd.CombinedOutput()
	if err != nil {
		stderr = out
		_ = os.Remove(dstPath)
		if len(stderr) > 0 {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(stderr)))
		}
		return err
	}
	st, serr := os.Stat(dstPath)
	if serr != nil || st.Size() == 0 {
		return errors.New("mpv 没有输出封面文件")
	}
	return nil
}

func (a *App) findFFmpeg() string {
	a.ffMu.Lock()
	cached := a.ffPath
	a.ffMu.Unlock()
	// 缓存有效就直接用（插件装好后 resetPluginCaches 会把它清掉，立刻换成新的）
	if cached != "" {
		if st, err := os.Stat(cached); err == nil && !st.IsDir() {
			return cached
		}
		a.ffMu.Lock()
		a.ffPath = ""
		a.ffMu.Unlock()
	}

	// 1.57.0 起的顺序（见 toolCandidates）：插件目录 → 设置/环境变量（FFMPEG_HOME、FFMPEG_EXE）
	// → PATH → 常见安装位置；每一档都要跑一次 -version 读出真实版本号才算可用。
	p := a.resolveTool(pluginFFmpeg)
	a.ffMu.Lock()
	a.ffPath = p
	a.ffMu.Unlock()
	return p
}

// RebuildThumbs 重新生成缩略图；ids 为空则重建选中范围外最近 200 个失败项。
func (a *App) RebuildThumbs(ids []int64) error {
	queue := ids
	if len(queue) == 0 {
		rows, err := a.db.Query(`SELECT id FROM files WHERE missing = 0 AND thumb_status <> 'none'
			AND kind IN ('image','video') AND thumb_status IN ('failed','pending','needplugin') LIMIT 200`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if rows.Scan(&id) == nil {
				queue = append(queue, id)
			}
		}
		rows.Close()
	}
	for _, id := range queue {
		_ = os.Remove(filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg"))
		_, _ = a.db.Exec("UPDATE files SET thumb_status = 'pending', thumb_bytes = 0, thumb_used = 0 WHERE id = ?", id)
		a.enqueueThumb(id)
	}
	return nil
}
