package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
)

// startCacheMigration runs before boot restores playback, so no cached files are open.
func (a *app) startCacheMigration() {
	root := *a.settings.PendingCacheDir
	chosen := a.settings
	chosen.CacheDir = root
	source := a.pl.Cache
	go func() {
		target, err := prepareSongCache(chosen)
		cleanup := func() error { return nil }
		if err == nil && source != nil {
			var lastProgress int64
			cleanup, err = source.CopyTo(target, func(done, total int64) {
				if done != 0 && done != total && done-lastProgress < 16<<20 {
					return
				}
				lastProgress = done
				a.post(func() { a.cacheMoveDone, a.cacheMoveTotal = done, total })
			})
		}
		a.post(func() {
			if err == nil {
				err = a.commitCacheDirectory(root, target)
			}
			a.cacheMoving = false
			if err != nil {
				a.cacheDirError = "缓存迁移失败：" + err.Error()
				a.toast = "缓存迁移失败，继续使用原目录"
			} else {
				// Only remove originals after the new location has been saved.
				go func() {
					if err := cleanup(); err != nil {
						a.post(func() {
							a.cacheDirError = "已切换目录，部分原缓存未能删除：" + err.Error()
							a.toast = "已切换缓存目录，部分原缓存未能删除"
						})
					}
				}()
			}
			a.boot()
		})
	}()
}

// commitCacheDirectory saves the completed migration before switching the player.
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

func (a *app) cacheMigrationView() {
	c := ui.Current()
	p := a.pal
	c.Root().Style(s.Background(p.bg))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(40)).Children(func() {
		ui.Column().Style(s.Width(360), s.Gap(16)).Children(func() {
			ui.Text("正在迁移缓存").Style(s.FontSize(22), s.FontWeight(600))
			progress := float32(0)
			if a.cacheMoveTotal > 0 {
				progress = float32(a.cacheMoveDone) / float32(a.cacheMoveTotal)
			}
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(p.hairline)).Children(func() {
				ui.Box().Style(s.Height(6), s.Radius(3), s.Width(s.Percent(progress*100)), s.Background(p.accent))
			})
			ui.Textf("%s / %s", megabytes(a.cacheMoveDone), megabytes(a.cacheMoveTotal)).Style(s.FontSize(13), s.TextColor(p.muted))
		})
	})
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(topBar())).DragWindow()
}
