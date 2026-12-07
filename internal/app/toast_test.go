package app

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

func toastBounds(t *testing.T, tt *ui.Tester, title string) ui.Rect {
	t.Helper()
	msg, ok := tt.AccessByRole(ui.RoleStatus, title)
	if !ok {
		t.Fatalf("toast %q missing", title)
	}
	return msg.Bounds
}

// Toasts on regular pages sit centered above the player bar so playback
// controls stay unobstructed, and switch immediately when Now Playing opens.
func TestToastAvoidsPlayerBarAndTransition(t *testing.T) {
	const playNext = "已设为下一首播放"
	const added = "已添加到歌单"
	const wide, narrow, height = 1240, 880, 800

	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageDaily}
	a.daily = []qqmusic.Track{
		{ID: 1, Name: "当前歌曲", Duration: 200000},
		{ID: 2, Name: "推荐歌曲", Duration: 200000},
	}
	a.pl.Cue(a.daily[:1])
	a.pl.SetLyrics(nil)
	out := audio.NewPlayer(&silence{})
	defer out.Close()
	a.pl.PlaybackFade = func() bool { return false }
	a.pl.Attach(out)

	tt := ui.NewTester(a.view, float32(wide), float32(height))
	if err := tt.RightClick("推荐歌曲"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("下一首播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)

	order, at := a.pl.PlayOrder()
	if len(order) != 2 || at != 0 || a.pl.Queue()[order[1]].ID != 2 {
		t.Fatalf("play next did not queue the recommendation: queue %v, order %v at %d", a.pl.Queue(), order, at)
	}

	checkMainPlacement := func(title string, w float32) ui.Rect {
		t.Helper()
		b := toastBounds(t, tt, title)
		center := (w + sidebarWidth) / 2
		if math.Abs(float64(b.X+b.W/2-center)) > 1.5 {
			t.Errorf("toast %q bounds %v; want centered in main pane around x=%.1f", title, b, center)
		}
		if b.Y+b.H > height-playerBarHeight {
			t.Errorf("toast %q bounds %v overlaps player bar top %.1f", title, b, float32(height-playerBarHeight))
		}
		return b
	}

	checkMainPlacement(playNext, wide)

	tt.Resize(narrow, height)
	checkMainPlacement(playNext, narrow)

	a.toast = added
	a.refreshView()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	latest := checkMainPlacement(added, narrow)
	if older := toastBounds(t, tt, playNext); older.Y+older.H >= latest.Y {
		t.Errorf("older toast %v overlaps newer toast %v", older, latest)
	}

	// Playback controls remain clickable and draggable while toasts show.
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() {
		t.Fatal("player could not be paused while toasts were showing")
	}
	slider, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("progress bar missing")
	}
	y := slider.Y + slider.H/2
	tt.Press(ui.Point{X: slider.X + slider.W*0.25, Y: y}, 0)
	tt.MoveTo(ui.Point{X: slider.X + slider.W*0.6, Y: y})
	tt.Release(ui.Point{X: slider.X + slider.W*0.6, Y: y})
	if pos := a.pl.Position(); pos < 110*time.Second || pos > 130*time.Second {
		t.Errorf("dragging the progress bar with a toast showing seeked to %v, want about 2m", pos)
	}

	// Opening Now Playing starts moving the toast toward the window center
	// immediately, without waiting for Now Playing's transition to settle.
	a.nowPlaying, a.npPane = true, paneQueue
	a.refreshView()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	mid := toastBounds(t, tt, added)
	if mid.X+mid.W/2 >= (narrow+sidebarWidth)/2-50 {
		t.Errorf("toast %v stayed at main-pane offset during Now Playing transition", mid)
	}
	tt.Advance(200 * time.Millisecond)
	settled := toastBounds(t, tt, added)
	if math.Abs(float64(settled.X+settled.W/2-narrow/2)) > 1.5 {
		t.Errorf("toast %v did not center in Now Playing; want %.1f", settled, float32(narrow)/2)
	}
	if settled.Y+settled.H <= height-playerBarHeight {
		t.Errorf("queue pane toast %v stayed raised above hidden player bar", settled)
	}

	// Move pointer away and let the toast expire normally.
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Advance(5 * time.Second)
	if _, ok := tt.AccessByRole(ui.RoleStatus, added); ok {
		t.Error("toast did not expire after moving to Now Playing")
	}
}

// Toasts on Now Playing's stage and wall panes stay clear of their bottom
// progress bar and transport controls, and do not shift horizontally when
// cover artwork finishes loading.
func TestToastAvoidsStageAndWallBars(t *testing.T) {
	const message = "已设为下一首播放"

	for _, tc := range []struct {
		name string
		pane int
	}{
		{"stage", paneStage},
		{"wall", paneWall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt, _ := playingApp()
			tr := a.pl.Current()
			a.comments = commentState{track: tr.ID, loaded: true}
			a.nowPlaying, a.npPane = true, tc.pane
			a.refreshView()
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Advance(time.Second)

			if err := tt.Click("更多"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("下一首播放"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(250 * time.Millisecond)

			checkClear := func() ui.Rect {
				t.Helper()
				got := toastBounds(t, tt, message)
				bar, okBar := tt.Find("播放进度")
				play, okPlay := tt.Find("播放/暂停")
				if !okBar || !okPlay {
					t.Fatalf("controls missing: bar=%v play=%v", okBar, okPlay)
				}
				if got.Y+got.H > bar.Y {
					t.Errorf("toast %v overlaps progress bar %v", got, bar)
				}
				if got.Y+got.H > play.Y {
					t.Errorf("toast %v overlaps play button %v", got, play)
				}
				return got
			}

			before := checkClear()

			// Loading cover art should not cause the toast to jump horizontally.
			tr.Album.PicURL = "https://example.test/toast-cover.png"
			a.art.art[qqmusic.Sized(tr.Album.PicURL, 600)] = &artwork{bmp: solidBitmap(white), tint: white, ready: artBackdrop}
			tt.Frame()
			after := checkClear()
			if math.Abs(float64(after.X-before.X)) > 1 {
				t.Errorf("toast shifted horizontally from %.1f to %.1f when cover loaded", before.X, after.X)
			}

			tt.Resize(880, 580)
			checkClear()

			// Switching to queue returns the toast to the bottom of the window.
			a.npPane = paneQueue
			a.refreshView()
			tt.Frame()
			q := toastBounds(t, tt, message)
			if q.Y+q.H <= after.Y+after.H && q.Y+q.H < 500 {
				t.Errorf("queue pane did not return toast near window bottom: %v", q)
			}
		})
	}
}

// Long toast messages stay inside the window bounds without overflowing.
func TestLongToastStaysWithinWindow(t *testing.T) {
	const width, height = 880, 600
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.refreshView()
	tt.Resize(width, height)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)

	longMsg := "已接上你上次听的《" + strings.Repeat("很长的歌名", 20) + "》，按空格键继续"
	a.toast = longMsg
	a.refreshView()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	b := toastBounds(t, tt, longMsg)
	if b.X < 0 || b.X+b.W > width {
		t.Errorf("long toast %v overflows window width %d", b, width)
	}
	bar, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("progress bar missing")
	}
	if b.Y+b.H > bar.Y {
		t.Errorf("long toast %v overlaps progress bar %v", b, bar)
	}
}
