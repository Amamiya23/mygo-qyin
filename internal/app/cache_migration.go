package app

import (
	"context"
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
	cacheMoveDoneHold         = 1800 * time.Millisecond
	cacheMoveReleaseTimeout   = 2 * time.Second
)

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
	waitPlayback, resumePlayback := a.pl.SuspendForCacheMove()
	a.cacheMoving, a.cacheMovePhase = true, cacheMovePreparing
	go func() {
		waitCtx, cancelWait := context.WithTimeout(context.Background(), cacheMoveReleaseTimeout)
		waitPlayback(waitCtx)
		cancelWait()

		var last time.Time
		move, err := source.MoveToContext(context.Background(), target, func(done, total int64) {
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
			a.cacheMoving = false
			if err != nil {
				a.cacheMovePhase, a.cacheMoveTarget = cacheMoveIdle, ""
				a.cacheDirError = "缓存迁移失败：" + err.Error()
				a.toast = "缓存迁移失败，继续使用原目录"
				resumePlayback()
				return
			}
			if err = a.commitCacheDirectory(root, target); err != nil {
				_ = move.Rollback()
				a.cacheMovePhase, a.cacheMoveTarget = cacheMoveIdle, ""
				a.cacheDirError = "无法保存缓存目录：" + err.Error()
				resumePlayback()
				return
			}
			a.finishCacheMove(epoch)
			resumePlayback()
			go func() {
				if commitErr := move.Commit(); commitErr != nil {
					a.post(func() {
						a.cacheDirError = "已切换目录，部分原缓存未能删除：" + commitErr.Error()
						a.toast = "已切换缓存目录，部分原缓存未能删除"
					})
				}
			}()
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
