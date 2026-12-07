package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func captureUpdatePosts(a *app) <-chan func() {
	posted := make(chan func(), 8)
	a.postFn = func(fn func()) { posted <- fn }
	return posted
}

func runUpdatePost(t *testing.T, posted <-chan func()) {
	t.Helper()
	select {
	case fn := <-posted:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("update worker failed to post a result")
	}
}

// The sidebar offers a release with delayed notes, then downloads it and relaunches on a second click.
func TestUpdateSidebarLifecycle(t *testing.T) {
	a := newTestApp()
	posted := captureUpdatePosts(a)
	tt := ui.NewTester(a.view, 900, 650)
	tt.Frame()
	if _, found := tt.Find("新版本"); found {
		t.Fatal("idle update button is visible")
	}
	finishDownload, finishInstall := make(chan struct{}, 1), make(chan struct{}, 1)
	defer close(finishDownload)
	defer close(finishInstall)
	a.update.state = updateAvailable
	a.update.release = &updateRelease{
		Version: "0.5.3",
		Notes:   "## 改进\n\n- **播放更顺畅**",
		Install: func(_ context.Context, progress func(int64, int64)) error {
			progress(42, 100)
			<-finishDownload
			progress(100, 100)
			<-finishInstall
			return nil
		},
	}
	a.refreshView()
	tt.Frame()
	button := descriptionBox(t, tt, "新版本")
	if tt.FrameRequested() {
		t.Fatal("available update requests continuous frames")
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	// MoveTo and Advance each end with a 16 ms frame.
	tt.Advance(417 * time.Millisecond)
	if _, found := tt.Find("更新说明"); found {
		t.Fatal("notes opened before 450 ms")
	}
	tt.Advance(time.Millisecond)
	card := descriptionBox(t, tt, "更新说明")
	if !tt.HasText("改进\n\n• 播放更顺畅") {
		t.Fatal("release notes did not render as plain text")
	}
	gap := (button.Y + button.H + card.Y) / 2
	if card.Y < button.Y {
		gap = (card.Y + card.H + button.Y) / 2
	}
	tt.MoveTo(ui.Point{X: x, Y: gap})
	tt.Advance(100 * time.Millisecond)
	tt.MoveTo(ui.Point{X: card.X + 18, Y: card.Y + 18})
	tt.Advance(time.Second)
	descriptionBox(t, tt, "更新说明")
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	if _, found := tt.Find("更新说明"); found {
		t.Fatal("Escape did not keep the notes closed")
	}
	tt.MoveTo(ui.Point{X: 850, Y: 420})
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Advance(updateHoverDelay)
	descriptionBox(t, tt, "更新说明")
	if err := tt.Click("新版本"); err != nil {
		t.Fatal(err)
	}
	if a.update.state != updateDownloading {
		t.Fatal("click did not start the download")
	}
	if _, found := tt.Find("更新说明"); found {
		t.Fatal("click did not dismiss the notes")
	}
	runUpdatePost(t, posted)
	tt.Frame()
	if !tt.HasText("42%") || a.update.downloaded != 42 || a.update.total != 100 || !tt.FrameRequested() {
		t.Fatal("download progress was not published or animated")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if tt.FrameRequested() || !tt.HasText("42%") {
		t.Fatal("reduced motion did not keep progress visible without animation")
	}
	finishDownload <- struct{}{}
	runUpdatePost(t, posted)
	tt.Frame()
	descriptionBox(t, tt, "安装中")
	if tt.FrameRequested() {
		t.Fatal("reduced motion did not stop the animation during installation")
	}
	finishInstall <- struct{}{}
	runUpdatePost(t, posted)
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("ready update requests continuous frames")
	}
	relaunch, relaunched := updaterRelaunch, false
	defer func() { updaterRelaunch = relaunch }()
	updaterRelaunch = func() { relaunched = true }
	if err := tt.Click("重启更新"); err != nil {
		t.Fatal(err)
	}
	if !relaunched {
		t.Fatal("ready button did not relaunch")
	}
}

// A failed install keeps its release available for a successful retry.
func TestUpdateRetry(t *testing.T) {
	a := newTestApp()
	posted := captureUpdatePosts(a)
	attempts := 0
	release := &updateRelease{Version: "0.5.3", Install: func(context.Context, func(int64, int64)) error {
		attempts++
		if attempts == 1 {
			return errors.New("download interrupted")
		}
		return nil
	}}
	a.update.state, a.update.release = updateAvailable, release
	tt := ui.NewTester(a.view, 900, 650)
	tt.Frame()
	if err := tt.Click("新版本"); err != nil {
		t.Fatal(err)
	}
	runUpdatePost(t, posted)
	tt.Frame()
	if a.update.state != updateFailed || a.update.release != release || !tt.HasText("更新失败，点击可重试") {
		t.Fatal("failed update lost the release or its feedback")
	}
	if err := tt.Click("重试更新"); err != nil {
		t.Fatal(err)
	}
	runUpdatePost(t, posted)
	if a.update.state != updateReady || attempts != 2 {
		t.Fatal("retry did not install the release")
	}
}

// Manual checks report a disabled build or the latest version as a toast in the main window.
func TestUpdateManualCheckFeedback(t *testing.T) {
	enabled, check := updaterEnabled, updaterCheck
	defer func() { updaterEnabled, updaterCheck = enabled, check }()
	for _, tc := range []struct {
		name, message string
		enabled       bool
	}{
		{"disabled", "当前构建不支持在线更新", false},
		{"up to date", "已是最新版本", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updaterEnabled = func() bool { return tc.enabled }
			called := make(chan struct{}, 1)
			updaterCheck = func(context.Context) (*updateRelease, error) {
				called <- struct{}{}
				return nil, nil
			}
			a := newTestApp()
			posted := captureUpdatePosts(a)
			a.checkForUpdates(true)
			if tc.enabled {
				runUpdatePost(t, posted)
			}
			tt := ui.NewTester(a.view, 900, 650)
			tt.Frame()
			if !tt.HasText(tc.message) || a.update.state != updateIdle || a.settingsWin != nil {
				t.Fatal("manual check did not stay in the main window")
			}
			if tc.enabled != (len(called) == 1) || tc.enabled == a.settings.LastUpdateCheck.IsZero() {
				t.Fatal("manual check or timestamp did not respect updater availability")
			}
		})
	}
}
