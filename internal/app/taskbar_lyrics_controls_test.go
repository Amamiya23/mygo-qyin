package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"lilt/internal/qqmusic"
)

func taskbarControlsFixture() (*app, *taskbarLyrics) {
	a, d := taskbarLyricsViewFixture()
	a.taskbarLyrics = d
	a.settings.setProgressEffect(progressStandard)
	tracks := []qqmusic.Track{
		{ID: 7, Name: "我们一起听音乐", Artists: []qqmusic.Artist{{Name: "Amamiya"}}, Duration: 200000},
		{ID: 8, Name: "下一首", Duration: 200000},
		{ID: 9, Name: "上一首", Duration: 200000},
	}
	for i := range tracks {
		tracks[i].Album.PicURL = "taskbar-controls-cover"
	}
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	a.pl.Seek(40 * time.Second)
	art := &artwork{bmp: solidBitmap(radixCyan9)}
	for _, size := range []int{96, 120} {
		a.art.art[qqmusic.Sized(tracks[0].Album.PicURL, size)] = art
	}
	return a, d
}

// Clicking either cover surface toggles song controls, and Escape dismisses them without opening the main player.
func TestTaskbarLyricsControlsCoverToggle(t *testing.T) {
	for _, surface := range []string{"lyrics-host", "cover-island"} {
		t.Run(surface, func(t *testing.T) {
			a, d := taskbarControlsFixture()
			view, width, height := d.view, 280, 42
			if surface == "cover-island" {
				view, width, height = d.coverView, 34, 34
			}
			tt := ui.NewTester(view, float32(width), float32(height))
			tt.Frame()
			if err := tt.Click("歌曲控制"); err != nil {
				t.Fatal(err)
			}
			if !d.controlsOpen {
				t.Fatal("clicking the cover did not open song controls")
			}
			d.scrub = scrubState{v: 120, held: true, active: true}
			if err := tt.Click("歌曲控制"); err != nil {
				t.Fatal(err)
			}
			if d.controlsOpen || d.scrub.held || d.scrub.active {
				t.Fatal("clicking the cover again kept controls or an unfinished seek open")
			}
			if err := tt.Click("歌曲控制"); err != nil {
				t.Fatal(err)
			}
			panel := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
			panel.Frame()
			panel.Key(0, ui.KeyEscape)
			if d.controlsOpen || a.nowPlaying || a.pl.Playing() || a.pl.Position() != 40*time.Second {
				t.Fatal("Escape did not dismiss locally or cover interaction changed playback")
			}
		})
	}
}

// Taskbar playback controls pause and resume the same audio player independently of the main window.
func TestTaskbarLyricsControlsPlayback(t *testing.T) {
	a, d := taskbarControlsFixture()
	d.controlsOpen = true
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	tt := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
	tt.Frame()
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() || a.nowPlaying || !d.controlsOpen {
		t.Fatal("pause did not act on the shared player while keeping local controls open")
	}
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	if !a.pl.Playing() || a.nowPlaying || a.pl.Current().ID != 7 {
		t.Fatal("resume changed the track or failed to resume the shared player")
	}
}

// Previous and next buttons choose the corresponding queue tracks rather than navigating the main app.
func TestTaskbarLyricsControlsQueue(t *testing.T) {
	a, d := taskbarControlsFixture()
	d.controlsOpen = true
	tt := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
	tt.Frame()
	for _, action := range []struct {
		label string
		id    int64
	}{{"下一首", 8}, {"上一首", 7}, {"上一首", 9}} {
		if err := tt.Click(action.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.pl.Current().ID != action.id || a.nowPlaying || !d.controlsOpen {
			t.Fatalf("%s chose track %d, want %d, or left the local controls", action.label, a.pl.Current().ID, action.id)
		}
	}
}

// Dragging the taskbar progress bar must seek only on release and preserve a paused player.
func TestTaskbarLyricsControlsSeekOnRelease(t *testing.T) {
	a, d := taskbarControlsFixture()
	d.controlsOpen = true
	tt := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
	tt.Frame()
	bar, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("cannot target taskbar playback progress")
	}
	y := bar.Y + bar.H/2
	at := func(f float32) float32 { return bar.X + bar.W*f }
	tt.Press(ui.Point{X: at(0.25), Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: at(1) + 30, Y: y + 30})
	tt.Frame()
	if a.pl.Position() != 40*time.Second || a.pl.Current().ID != 7 {
		t.Fatal("dragging committed a seek or advanced the queue before release")
	}
	tt.MoveTo(ui.Point{X: at(0.6), Y: y - 20})
	tt.Release(ui.Point{X: at(0.6), Y: y - 20})
	tt.Frame()
	tt.Frame()
	// Slider coordinates are float32, so a 60% pointer position rounds by a few microseconds.
	if position := a.pl.Position(); position < 120*time.Second-time.Millisecond || position > 120*time.Second+time.Millisecond || a.pl.Playing() || a.pl.Current().ID != 7 {
		t.Fatalf("release did not seek the paused current track: position=%s playing=%t id=%d", a.pl.Position(), a.pl.Playing(), a.pl.Current().ID)
	}
}

// Changing song identity during a taskbar drag must discard its old seek value before the pointer is released.
func TestTaskbarLyricsControlsTrackChangeCancelsSeek(t *testing.T) {
	for _, identity := range []string{"id", "mid"} {
		t.Run(identity, func(t *testing.T) {
			a, d := taskbarControlsFixture()
			d.controlsOpen = true
			tt := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
			tt.Frame()
			bar, ok := tt.Find("播放进度")
			if !ok {
				t.Fatal("cannot target taskbar playback progress")
			}
			y := bar.Y + bar.H/2
			tt.Press(ui.Point{X: bar.X + bar.W*0.2, Y: y}, 0)
			tt.MoveTo(ui.Point{X: bar.X + bar.W*0.8, Y: y})
			tt.Frame()
			if !d.scrub.held || !d.scrub.active {
				t.Fatal("fixture did not start a progress drag")
			}
			track := *a.pl.Current()
			if identity == "id" {
				track.ID++
			} else {
				track.MID = "another-song-mid"
			}
			a.pl.Cue([]qqmusic.Track{track})
			a.pl.Seek(15 * time.Second)
			a.redraw()
			tt.Frame()
			tt.Release(ui.Point{X: bar.X + bar.W*0.8, Y: y})
			tt.Frame()
			if d.scrub.held || d.scrub.active || a.pl.Position() != 15*time.Second {
				t.Fatalf("old drag sought into the new song: held=%t active=%t position=%s", d.scrub.held, d.scrub.active, a.pl.Position())
			}
		})
	}
}

// Hiding, destroying or disabling taskbar lyrics must dismiss its controls and discard unfinished scrubbing.
func TestTaskbarLyricsControlsOwnerDismissal(t *testing.T) {
	for _, action := range []string{"hide", "no-space", "cover-close", "destroy", "disable"} {
		t.Run(action, func(t *testing.T) {
			a, d := taskbarControlsFixture()
			d.controlsOpen = true
			d.scrub = scrubState{v: 120, held: true, active: true}
			switch action {
			case "hide":
				d.hide()
			case "no-space":
				d.updatePlacement(taskbarLyricsPlacement{})
			case "cover-close":
				d.destroyCoverWindow()
			case "destroy":
				d.destroy()
			case "disable":
				if !supportsTaskbarLyrics() {
					t.Skip("taskbar settings are Windows-only")
				}
				a.setTaskbarLyricsEnabled(false)
			}
			if d.controlsOpen || d.scrub.held || d.scrub.active || a.pl.Position() != 40*time.Second {
				t.Fatalf("%s left song controls open or committed the discarded seek", action)
			}
		})
	}
}

// Export light and dark taskbar controls, including transparent material content, for visual inspection.
func TestTaskbarLyricsControlsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to inspect taskbar song controls")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct {
		name     string
		dark     bool
		vibrancy bool
		material string
	}{{"light", false, false, ""}, {"dark", true, false, ""}, {"acrylic-light", false, true, ""}, {"acrylic-dark", true, true, ""}, {"white-light", false, false, taskbarMaterialWhite}, {"white-dark", true, true, taskbarMaterialWhite}} {
		t.Run(mode.name, func(t *testing.T) {
			a, d := taskbarControlsFixture()
			a.settings.TaskbarLyricsMaterial = mode.material
			d.controlsOpen, d.dark = true, mode.dark
			if mode.vibrancy {
				d.dark = !mode.dark // Exercise differing app and taskbar appearances.
			}
			a.pl.Seek(72 * time.Second)
			tt := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
			tt.SetDark(mode.dark)
			tt.SetVibrancy(mode.vibrancy)
			tt.MoveTo(ui.Point{X: -10, Y: -10})
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, "taskbar-controls-"+mode.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			closeErr := f.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("save controls frame: %v / %v", err, closeErr)
			}
		})
	}
}

// Taskbar controls only attach tooltips to song title and artist text when they overflow.
func TestTaskbarLyricsControlsTooltipOnlyOnOverflow(t *testing.T) {
	a, d := taskbarControlsFixture()
	d.controlsOpen = true

	shortTrack := qqmusic.Track{
		ID:       101,
		Name:     "至少还有你",
		Artists:  []qqmusic.Artist{{Name: "林忆莲"}},
		Duration: 274000,
	}
	longTrack := qqmusic.Track{
		ID:       102,
		Name:     `陪你度过漫长岁月 ("陪安东尼度过漫长岁月"电影主题曲)`,
		Artists:  []qqmusic.Artist{{Name: "陈奕迅"}, {Name: "王菲"}, {Name: "林忆莲"}, {Name: "张学友"}, {Name: "周杰伦"}},
		Duration: 242000,
	}

	hasTooltipPopup := func(tt *ui.Tester) bool {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTooltip {
				return true
			}
		}
		return false
	}

	hoverAndCheck := func(tt *ui.Tester, target string, wantTooltip bool) {
		t.Helper()
		r, ok := tt.Find(target)
		if !ok {
			t.Fatalf("cannot find %q", target)
		}
		info, ok := tt.AccessNamed(target)
		if !ok {
			t.Fatalf("cannot access %q", target)
		}
		if info.Name != target {
			t.Fatalf("truncation changed the accessible text to %q", info.Name)
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Advance(time.Second)
		tt.Frame()
		if got := hasTooltipPopup(tt); got != wantTooltip {
			t.Fatalf("hovering %q tooltip visible = %v, want %v", target, got, wantTooltip)
		}
		tt.MoveTo(ui.Point{X: -10, Y: -10})
		tt.Frame()
	}

	a.pl.Cue([]qqmusic.Track{shortTrack})
	tt := ui.NewTester(d.controlsView, float32(taskbarControlsWidth), float32(taskbarControlsHeight))
	tt.Frame()
	tt.Frame()
	hoverAndCheck(tt, shortTrack.Name, false)
	hoverAndCheck(tt, shortTrack.ArtistNames(), false)

	a.pl.Cue([]qqmusic.Track{longTrack})
	a.redraw()
	tt.Frame()
	tt.Frame()
	hoverAndCheck(tt, longTrack.Name, true)
	hoverAndCheck(tt, longTrack.ArtistNames(), true)
}
