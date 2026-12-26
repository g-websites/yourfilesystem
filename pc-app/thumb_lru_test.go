package main

// 缩略图缓存（有上限的 LRU）：
//   - 超过条数/体积上限时，删「最久没被看过」的那些，库里状态退回 none；
//   - 被淘汰的再被请求时，自动重新排队生成，不会一直 404；
//   - 真正取走缩略图会刷新「最后访问时间」。

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// seedThumb 造一条「缩略图已生成」的档案，并写一个假缩略图文件。
func seedThumb(t *testing.T, a *App, name string, used int64, size int64) int64 {
	t.Helper()
	src := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(src, []byte("orig"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := a.db.Exec(`INSERT INTO files(name, ext, kind, size, mtime, abs_path, path_key, source,
		thumb_status, thumb_mtime, thumb_used, thumb_bytes, created_at, missing)
		VALUES(?, 'jpg', 'image', 4, ?, ?, ?, 'dir', 'ready', ?, ?, ?, ?, 0)`,
		name, time.Now().Unix(), src, pathKey(src), time.Now().Unix(), used, size, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if err := os.WriteFile(filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg"), make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestThumbCacheEvictsLeastRecentlyUsed(t *testing.T) {
	oldItems, oldBytes, oldGrace := thumbCacheMaxItems, thumbCacheMaxBytes, thumbKeepRecentSec
	thumbCacheMaxItems, thumbCacheMaxBytes, thumbKeepRecentSec = 3, 400<<20, 0
	defer func() { thumbCacheMaxItems, thumbCacheMaxBytes, thumbKeepRecentSec = oldItems, oldBytes, oldGrace }()

	a := newTestApp(t)
	defer a.db.Close()

	now := time.Now().Unix()
	// 5 张，访问时间依次递增：id1 最久没被看过
	ids := []int64{
		seedThumb(t, a, "1.jpg", now-500, 10),
		seedThumb(t, a, "2.jpg", now-400, 10),
		seedThumb(t, a, "3.jpg", now-300, 10),
		seedThumb(t, a, "4.jpg", now-200, 10),
		seedThumb(t, a, "5.jpg", now-100, 10),
	}

	removed := a.sweepThumbs()
	if removed < 3 {
		t.Fatalf("5 张超过上限 3，应该淘汰至少 3 张，实际 %d", removed)
	}

	// 最新的两张必须还在，最旧的两张必须没了
	check := func(id int64, wantReady bool) {
		var status string
		if err := a.db.QueryRow("SELECT thumb_status FROM files WHERE id = ?", id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		_, statErr := os.Stat(filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg"))
		if wantReady {
			if status != "ready" || statErr != nil {
				t.Fatalf("id=%d 应该保留（status=%s err=%v）", id, status, statErr)
			}
		} else {
			if status != "none" || statErr == nil {
				t.Fatalf("id=%d 应该被淘汰（status=%s err=%v）", id, status, statErr)
			}
		}
	}
	check(ids[0], false)
	check(ids[1], false)
	check(ids[4], true)

	// 淘汰后总量必须回到上限以内
	var count int64
	a.db.QueryRow("SELECT COUNT(*) FROM files WHERE thumb_status = 'ready' AND thumb_bytes > 0").Scan(&count)
	if count > int64(thumbCacheMaxItems) {
		t.Fatalf("淘汰后仍然超限：%d", count)
	}
}

func TestThumbCacheRespectsByteLimit(t *testing.T) {
	oldItems, oldBytes, oldGrace := thumbCacheMaxItems, thumbCacheMaxBytes, thumbKeepRecentSec
	thumbCacheMaxItems, thumbCacheMaxBytes, thumbKeepRecentSec = 1000, 30, 0
	defer func() { thumbCacheMaxItems, thumbCacheMaxBytes, thumbKeepRecentSec = oldItems, oldBytes, oldGrace }()

	a := newTestApp(t)
	defer a.db.Close()
	now := time.Now().Unix()
	for i := 0; i < 6; i++ {
		seedThumb(t, a, strconv.Itoa(i)+".jpg", now-int64(100-i), 10)
	}
	if a.sweepThumbs() == 0 {
		t.Fatal("总量 60 字节超过上限 30，应该淘汰")
	}
	var sum int64
	a.db.QueryRow("SELECT COALESCE(SUM(thumb_bytes),0) FROM files WHERE thumb_status='ready'").Scan(&sum)
	if sum > 30 {
		t.Fatalf("淘汰后体积仍超限：%d", sum)
	}
}

func TestServeThumbTouchesLastUsed(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	id := seedThumb(t, a, "touch.jpg", 0, 8)

	w := httptest.NewRecorder()
	a.serveThumb(w, httptest.NewRequest("GET", "/thumb/"+strconv.FormatInt(id, 10), nil))
	if w.Code != 200 {
		t.Fatalf("正常缩略图应返回 200，实际 %d", w.Code)
	}
	var used int64
	if err := a.db.QueryRow("SELECT thumb_used FROM files WHERE id = ?", id).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used == 0 {
		t.Fatal("取过缩略图后应该记下最后访问时间")
	}
}

func TestServeThumbRequeuesEvicted(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	// 库里还是 ready，但文件被淘汰删掉了
	id := seedThumb(t, a, "gone.jpg", time.Now().Unix(), 8)
	if err := os.Remove(filepath.Join(a.thumbDir, strconv.FormatInt(id, 10)+".jpg")); err != nil {
		t.Fatal(err)
	}
	a.thumbCh = make(chan int64, 4)

	w := httptest.NewRecorder()
	a.serveThumb(w, httptest.NewRequest("GET", "/thumb/"+strconv.FormatInt(id, 10), nil))
	if w.Code != 404 {
		t.Fatalf("文件不在应返回 404，实际 %d", w.Code)
	}
	var status string
	a.db.QueryRow("SELECT thumb_status FROM files WHERE id = ?", id).Scan(&status)
	if status != "none" {
		t.Fatalf("应该退回 none 等待重新生成，实际 %s", status)
	}
	if len(a.thumbCh) != 1 {
		t.Fatal("应该重新排一次队，等下次翻到时再生成")
	}
}

func TestBackfillLegacyThumbs(t *testing.T) {
	a := newTestApp(t)
	defer a.db.Close()
	id := seedThumb(t, a, "legacy.jpg", 0, 12)
	// 模拟老库：文件在，但两列都是 0
	if _, err := a.db.Exec("UPDATE files SET thumb_bytes = 0, thumb_used = 0 WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}

	a.backfillThumbCache()

	var bytes, used int64
	a.db.QueryRow("SELECT thumb_bytes, thumb_used FROM files WHERE id = ?", id).Scan(&bytes, &used)
	if bytes == 0 || used == 0 {
		t.Fatalf("老缩略图应该补上体积与时间，实际 bytes=%d used=%d", bytes, used)
	}
}
