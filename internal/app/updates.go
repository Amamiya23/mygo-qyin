package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"
)

type updateRelease struct {
	Version string
	Notes   string
	Date    time.Time
	Install func(context.Context, func(downloaded, total int64)) error
}

var (
	updaterEnabled = mygo.Updater.Enabled
	updaterCheck   = func(ctx context.Context) (*updateRelease, error) {
		release, err := mygo.Updater.Check(ctx)
		if err != nil || release == nil {
			return nil, err
		}
		return &updateRelease{release.Version, release.Notes, release.Date, release.Install}, nil
	}
	updaterRelaunch = func() { mygo.App.Relaunch() }
)

type updateState uint8

const (
	updateIdle updateState = iota
	updateAvailable
	updateDownloading
	updateInstalling
	updateReady
	updateFailed
)

type appUpdate struct {
	state             updateState
	release           *updateRelease
	downloaded, total int64
	progress          float32

	timer         *time.Timer
	checking      bool
	manual        bool
	settingsToast string
}

func (a *app) startUpdateChecks() {
	const initialDelay = 10 * time.Second
	a.update.timer = time.AfterFunc(initialDelay, func() {
		mygo.RunOnMain(func() {
			if !a.quitting {
				a.update.timer.Reset(time.Hour)
				a.checkForUpdates(false)
			}
		})
	})
	off := mygo.Power.OnResume(func() {
		if !a.quitting {
			a.update.timer.Reset(initialDelay)
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.update.timer.Stop()
		off()
	})
}

func (a *app) checkForUpdates(manual bool) {
	u := &a.update
	if a.quitting || (!manual && !a.settings.autoCheckUpdates()) {
		return
	}
	switch u.state {
	case updateReady:
		if manual {
			a.showUpdateMain()
			a.updateToast("新版本已就绪，点击侧边栏重启更新")
		}
		return
	case updateDownloading, updateInstalling:
		if manual {
			a.showUpdateMain()
		}
		return
	}
	if !updaterEnabled() {
		if manual {
			a.updateToast("当前构建不支持在线更新")
		}
		return
	}
	u.manual = u.manual || manual
	if u.checking {
		return
	}
	u.checking = true
	check := updaterCheck
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		release, err := check(ctx)
		a.postUpdate(func() {
			manual := u.manual
			u.checking, u.manual = false, false
			if u.state == updateDownloading || u.state == updateInstalling || u.state == updateReady {
				return
			}
			if err != nil {
				if manual {
					a.updateToast("检查更新失败")
				}
				return
			}
			a.settings.LastUpdateCheck = time.Now()
			a.settings.save()
			if release == nil {
				u.state, u.release = updateIdle, nil
				if manual {
					a.updateToast("已是最新版本")
				}
			} else {
				if u.state != updateFailed || u.release.Version != release.Version {
					u.state = updateAvailable
				}
				u.release = release
				if manual && (a.settingsWin == nil || !a.settingsWin.IsFocused()) {
					a.showUpdateMain()
				}
			}
			if a.settingsWin != nil {
				a.settingsWin.Invalidate()
			}
		})
	}()
}

func (a *app) activateUpdate() {
	u := &a.update
	switch u.state {
	case updateReady:
		updaterRelaunch()
	case updateAvailable, updateFailed:
		u.state, u.downloaded, u.total, u.progress = updateDownloading, 0, 0, 0
		if a.settingsWin != nil {
			a.settingsWin.Invalidate()
		}
		install := u.release.Install
		go func() {
			lastPaint := time.Time{}
			lastState := updateDownloading
			err := install(context.Background(), func(downloaded, total int64) {
				state, progress := updateDownloading, float32(0)
				if total > 0 {
					progress = clamp01(float32(downloaded) / float32(total))
					if downloaded >= total {
						state = updateInstalling
					}
				}
				// MyGo can fall back from a delta to the full archive. Publish
				// phase changes immediately, including the return to downloading.
				now := time.Now()
				if state == lastState && now.Sub(lastPaint) < 50*time.Millisecond {
					return
				}
				lastPaint, lastState = now, state
				a.postUpdate(func() {
					u.state, u.downloaded, u.total, u.progress = state, downloaded, total, progress
				})
			})
			a.postUpdate(func() {
				u.state = updateReady
				if err != nil {
					u.state = updateFailed
					a.toast = "更新失败，点击可重试"
				}
				if a.settingsWin != nil {
					a.settingsWin.Invalidate()
				}
			})
		}()
	}
}

func (a *app) postUpdate(fn func()) {
	apply := a.action(fn)
	if a.postFn != nil {
		a.postFn(apply)
	} else if a.win != nil {
		a.win.Update(func() {
			if !a.quitting {
				apply()
			}
		})
	}
}

func (a *app) showUpdateMain() {
	if a.win != nil && (!a.win.IsVisible() || a.win.IsMinimized()) {
		a.showMain()
	}
}

func (a *app) updateToast(message string) {
	if a.settingsWin != nil && a.settingsWin.IsFocused() {
		a.update.settingsToast = message
		a.refreshView()
		return
	}
	a.showUpdateMain()
	a.toast = message
	a.refreshView()
}
