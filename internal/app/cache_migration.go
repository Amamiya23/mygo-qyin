package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"lilt/internal/player"
)

type cacheMovePhase uint8

const (
	cacheMoveIdle cacheMovePhase = iota
	cacheMovePreparing
	cacheMoveCopying
	cacheMoveDone
)

var (
	cacheMoveDoneHold      = 2000 * time.Millisecond
	cacheCleanupRetryDelay = 250 * time.Millisecond
	activeCachePath        = func(a *app) string {
		if a == nil || a.pl == nil {
			return ""
		}
		return a.pl.ActiveCachePath()
	}
)

type deferredCacheCleanup struct {
	sourceDir string
	cleanup   func() error
}

func (a *app) startPendingCacheMigration() {
	if a.settings.PendingCacheDir != nil {
		a.changeCacheDirectory(*a.settings.PendingCacheDir)
	}
}

func sameCacheDirectory(a, b string) bool {
	x, _ := filepath.Abs(a)
	y, _ := filepath.Abs(b)
	if x == y || runtime.GOOS == "windows" && strings.EqualFold(x, y) {
		return true
	}
	xi, xe := os.Stat(x)
	yi, ye := os.Stat(y)
	return xe == nil && ye == nil && os.SameFile(xi, yi)
}

func (a *app) startCacheMove(root string, target *player.Cache) {
	if a.cacheMoveTimer != nil {
		a.cacheMoveTimer.Stop()
		a.cacheMoveTimer = nil
	}
	a.cacheMoveEpoch++
	epoch := a.cacheMoveEpoch
	a.cacheMoveTarget, a.cacheMoveDone, a.cacheMoveTotal = target.Directory(), 0, 0
	a.cacheDirError = ""
	source := a.pl.Cache
	if source == nil || sameCacheDirectory(source.Directory(), target.Directory()) {
		if err := a.commitCacheDirectory(root, target); err != nil {
			a.cacheMovePhase = cacheMoveIdle
			a.cacheDirError = "无法保存缓存目录：" + err.Error()
			return
		}
		a.finishCacheMove(epoch)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cacheMoving, a.cacheMovePhase, a.cacheMoveCancel = true, cacheMovePreparing, cancel
	go func() {
		var last time.Time
		cleanup, err := source.CopyToContext(ctx, target, func(done, total int64) {
			if done != 0 && done != total && time.Since(last) < 45*time.Millisecond {
				return
			}
			last = time.Now()
			a.post(func() {
				if epoch == a.cacheMoveEpoch && a.cacheMoving {
					a.cacheMovePhase, a.cacheMoveDone, a.cacheMoveTotal = cacheMoveCopying, done, total
				}
			})
		})
		a.post(func() {
			if epoch != a.cacheMoveEpoch {
				return
			}
			a.cacheMoveCancel, a.cacheMoving = nil, false
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			if errors.Is(err, context.Canceled) {
				a.cacheMovePhase, a.cacheMoveTarget = cacheMoveIdle, ""
				return
			}
			if err != nil {
				a.cacheMovePhase, a.cacheMoveTarget = cacheMoveIdle, ""
				a.cacheDirError = "缓存迁移失败：" + err.Error()
				a.toast = "缓存迁移失败，继续使用原目录"
				return
			}
			if err = a.commitCacheDirectory(root, target); err != nil {
				a.cacheMovePhase, a.cacheMoveTarget = cacheMoveIdle, ""
				a.cacheDirError = "无法保存缓存目录：" + err.Error()
				return
			}
			a.finishCacheMove(epoch)
			a.runCacheCleanup(deferredCacheCleanup{source.Directory(), cleanup})
		})
	}()
}

func (a *app) finishCacheMove(epoch uint64) {
	a.cacheMovePhase, a.cacheMoveDone = cacheMoveDone, a.cacheMoveTotal
	a.cacheMoveTimer = time.AfterFunc(cacheMoveDoneHold, func() {
		a.post(func() {
			if epoch == a.cacheMoveEpoch {
				a.cacheMovePhase = cacheMoveIdle
				a.cacheMoveTarget = ""
				a.cacheMoveTimer = nil
			}
		})
	})
}

func (a *app) cancelCacheMigration() {
	if a.cacheMoveCancel != nil {
		a.cacheMoveCancel()
	}
}

func pathWithin(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = filepath.Clean(path)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = filepath.Clean(dir)
	}
	if runtime.GOOS == "windows" {
		absPath = strings.ToLower(absPath)
		absDir = strings.ToLower(absDir)
	}
	rel, err := filepath.Rel(absDir, absPath)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func (a *app) runCacheCleanup(item deferredCacheCleanup) {
	go func() {
		if err := item.cleanup(); err != nil {
			a.post(func() {
				if active := activeCachePath(a); pathWithin(active, item.sourceDir) {
					a.lastActiveCachePath = active
					a.deferredCacheCleanups = append(a.deferredCacheCleanups, item)
					return
				}
				a.cacheDirError = "已切换目录，部分原缓存未能删除：" + err.Error()
				a.toast = "已切换缓存目录，部分原缓存未能删除"
			})
		}
	}()
}

func (a *app) retryCacheCleanupsOnPlaybackChange() {
	path := activeCachePath(a)
	if path == a.lastActiveCachePath {
		return
	}
	a.lastActiveCachePath = path
	if len(a.deferredCacheCleanups) == 0 {
		return
	}
	retry := func() {
		a.post(func() {
			pending := a.deferredCacheCleanups
			a.deferredCacheCleanups = nil
			for _, item := range pending {
				a.runCacheCleanup(item)
			}
		})
	}
	if cacheCleanupRetryDelay <= 0 {
		retry()
		return
	}
	time.AfterFunc(cacheCleanupRetryDelay, retry)
}

// commitCacheDirectory persists the new location before switching either cache user.
func (a *app) commitCacheDirectory(root string, cache *player.Cache) error {
	next := a.settings
	next.CacheDir, next.PendingCacheDir = root, nil
	if err := next.save(); err != nil {
		return err
	}
	a.settings, a.pl.Cache = next, cache
	if a.art != nil {
		a.art.disk = cache
	}
	a.cacheDirError, a.cacheUsed = "", -1
	a.applyCacheLimit()
	return nil
}
