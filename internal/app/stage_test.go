package app

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

func TestStageToastAboveProgress(t *testing.T) {
	a, tt, _ := playingApp()
	tr := a.pl.Current()
	a.comments = commentState{track: tr.ID, loaded: true}
	a.nowPlaying, a.npPane = true, paneStage
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("下一首播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(250 * time.Millisecond)

	const message = "已设为下一首播放"
	check := func() {
		t.Helper()
		toast, shown := tt.AccessByRole(ui.RoleStatus, message)
		title, titled := tt.Find(tr.Name)
		bar, playable := tt.Find("播放进度")
		if !shown || !titled || !playable {
			t.Fatalf("toast, title or progress bar missing: %v %v %v", shown, titled, playable)
		}
		got := toast.Bounds
		// The normal track is four DIPs high and centered in its hit area.
		gap := bar.Y + (bar.H-4)/2 - (got.Y + got.H)
		if math.Abs(float64(got.X-title.X)) > 1 || math.Abs(float64(gap-12)) > 1 {
			t.Errorf("toast %v is not aligned to title %v and 12 DIPs above track %v", got, title, bar)
		}
	}
	check() // While the cover is missing.

	tr.Album.PicURL = "https://example.test/stage-toast-cover.png"
	a.art.art[qqmusic.Sized(tr.Album.PicURL, 600)] = &artwork{bmp: solidBitmap(white), tint: white, ready: artBackdrop}
	tt.Frame()
	check() // The title shifts when the cover is shown.
	tt.SetSize(880, 580)
	check()

	a.npPane = paneQueue
	tt.Frame()
	if toast, ok := tt.AccessByRole(ui.RoleStatus, message); !ok ||
		math.Abs(float64(toast.Bounds.X+toast.Bounds.W/2-440)) > 1 ||
		math.Abs(float64(toast.Bounds.Y+toast.Bounds.H-556)) > 1 {
		t.Errorf("queue view did not return the toast to the bottom center: %v", toast.Bounds)
	}
}

// Choosing a style from the stage's menu sets its lyrics in it, and
// choosing 流光 goes back to the classic.
func TestStageStyleMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.pl.Seek(2 * time.Second)
	tt.Frame()
	tt.Advance(time.Second) // the tabs enter after the cover
	for _, c := range []struct{ item, want string }{{"云阶", "partita"}, {"倾诉", "tilt"}, {"流光", ""}} {
		if err := tt.Click("律动效果"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(c.item); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settings.StageStyle != c.want {
			t.Errorf("chose %s: style %q, want %q", c.item, a.settings.StageStyle, c.want)
		}
		if a.stageStyleOpen {
			t.Fatal("choosing a style left the menu open")
		}
		if err := tt.Click("律动效果"); err != nil {
			t.Fatal(err)
		}
		selected, ok := tt.AccessByRole(ui.RoleMenuItemRadio, c.item)
		if !ok || !selected.Checked {
			t.Fatal("reopening the menu lost its selected style")
		}
		tt.Key(0, ui.KeyEscape)
	}
}

// 火花 in the stage's menu turns the sparks on, and again off, whatever
// the style.
func TestStageSparksMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = "tilt"
	tt.Frame()
	tt.Advance(time.Second)
	for _, want := range []bool{true, false} {
		if err := tt.Click("律动效果"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("火花"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settings.StageSparks != want || a.settings.StageStyle != "tilt" {
			t.Errorf("sparks %v in %q, want %v in tilt", a.settings.StageSparks, a.settings.StageStyle, want)
		}
		if a.stageStyleOpen {
			t.Fatal("toggling sparks left the menu open")
		}
	}
}

// Choosing menu items with Space and Enter changes the effect without triggering the player's Space shortcut.
func TestStageStyleMenuKeyboard(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	tt.Frame()
	tt.Advance(time.Second)
	playing := a.pl.Playing()
	if err := tt.Click("律动效果"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.settings.StageStyle != "partita" || a.stageStyleOpen || a.pl.Playing() != playing || !a.nowPlaying {
		t.Fatalf("Space did not choose the style locally: style=%q open=%v playing=%v", a.settings.StageStyle, a.stageStyleOpen, a.pl.Playing())
	}
	if !tt.Focused("律动效果") {
		t.Fatal("choosing a style did not restore focus to its trigger")
	}
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.settings.StageSparks || a.settings.StageStyle != "partita" || a.stageStyleOpen || a.pl.Playing() != playing {
		t.Fatal("keyboard spark selection changed the style or playback")
	}
}

// Escape, a second trigger press and an outside press dismiss only the effect menu, preserving the stage and playback.
func TestStageStyleMenuDismissal(t *testing.T) {
	for _, dismiss := range []string{"escape", "trigger", "outside"} {
		t.Run(dismiss, func(t *testing.T) {
			a, tt, _ := playingApp()
			a.nowPlaying, a.npPane = true, paneStage
			a.settings.StageStyle, a.settings.StageSparks = "tilt", true
			tt.Frame()
			tt.Advance(time.Second)
			playing := a.pl.Playing()
			if err := tt.Click("律动效果"); err != nil {
				t.Fatal(err)
			}
			if !a.stageStyleOpen {
				t.Fatal("the effect menu did not open")
			}
			switch dismiss {
			case "escape":
				tt.Key(0, ui.KeyEscape)
			case "trigger":
				if err := tt.Click("律动效果"); err != nil {
					t.Fatal(err)
				}
			case "outside":
				tt.ClickAt(10, 400)
			}
			tt.Frame()
			if a.stageStyleOpen || !a.nowPlaying || a.npPane != paneStage || a.pl.Playing() != playing || a.settings.StageStyle != "tilt" || !a.settings.StageSparks {
				t.Fatal("dismissing the effect menu changed the stage, effects or playback")
			}
		})
	}
}

func words(texts ...string) []lyrics.Word {
	out := make([]lyrics.Word, len(texts))
	for i, s := range texts {
		out[i] = lyrics.Word{Text: s, Start: time.Duration(i) * time.Second, End: time.Duration(i+1) * time.Second}
	}
	return out
}

// A line breaks at its spaces and punctuation, punctuation staying with
// the word before it and a contraction whole, and a long run of
// characters in pieces.
func TestStageUnits(t *testing.T) {
	for _, c := range []struct {
		words []lyrics.Word
		want  [][2]int
	}{
		{words("从", "不 ", "主", "动 ", "示", "弱"), [][2]int{{0, 2}, {2, 4}, {4, 6}}},
		{words("Hello", ", ", "It", "’", "s ", "me"), [][2]int{{0, 2}, {2, 5}, {5, 6}}},
		{words("I ", "never ", "show"), [][2]int{{0, 1}, {1, 2}, {2, 3}}},
		{words("曾", "经", "的", "那", "些", "发", "生", "过"), [][2]int{{0, 4}, {4, 8}}},
	} {
		got := stageUnits(c.words)
		if len(got) != len(c.want) {
			t.Errorf("%v: units %v, want %v", c.words, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%v: units %v, want %v", c.words, got, c.want)
				break
			}
		}
	}
}

// 倾诉 splits a line into parts that follow one another, none empty, and
// rather after punctuation than nearest the middle.
func TestTiltSplitsAtPunctuation(t *testing.T) {
	ws := words("夜", "空", "中", "最", "亮", "的", "星，", "能", "否", "听", "清")
	units := stageUnits(ws)
	for n := 1; n <= min(4, len(units)); n++ {
		parts := splitParts(ws, units, n)
		if len(parts) != n || parts[0].from != 0 || parts[n-1].to != len(ws) {
			t.Fatalf("%d parts: %+v", n, parts)
		}
		for i := 1; i < n; i++ {
			if parts[i].from != parts[i-1].to || parts[i].from >= parts[i].to {
				t.Fatalf("%d parts: %+v", n, parts)
			}
		}
	}
	if parts := splitParts(ws, units, 2); parts[0].to != 7 {
		t.Errorf("split at %d, not after 星，", parts[0].to)
	}
}

// NM_FRAMES saves the effect menu in both appearances, with selected effects, sparks, hover and a narrow window.
func TestStageStyleMenuFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	for _, scene := range []struct {
		name, style, hover    string
		w, h                  int
		dark, sparks, crowded bool
	}{
		{name: "light", w: 1200, h: 800},
		{name: "light-hover", w: 1200, h: 800, style: "partita", hover: "倾诉"},
		{name: "dark-hover", w: 1200, h: 800, style: "partita", hover: "倾诉", dark: true},
		{name: "sparks-on", w: 1200, h: 800, style: "tilt", hover: "火花", dark: true, sparks: true},
		{name: "narrow-light", w: 860, h: 560, hover: "云阶"},
		{name: "narrow-dark", w: 860, h: 560, style: "tilt", hover: "火花", dark: true, sparks: true},
		{name: "narrow-tall", w: 880, h: 800, dark: true, crowded: true},
	} {
		t.Run(scene.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.StageStyle, a.settings.StageSparks = scene.style, scene.sparks
			tr := qqmusic.Track{ID: 1, Name: "宝船", Artists: []qqmusic.Artist{{Name: "DOUDOU"}}, Duration: 200000}
			a.pl.Cue([]qqmusic.Track{tr})
			a.pl.SetLyrics(lyrics.Build("[00:00.00]一二三四五六", "", ""))
			a.pl.Hold(2 * time.Second)
			if scene.crowded {
				a.comments = commentState{track: tr.ID, loaded: true, total: 12345678}
			}
			a.nowPlaying, a.npPane = true, paneStage
			tt := ui.NewTester(a.view, scene.w, scene.h)
			tt.SetDark(scene.dark)
			tt.Move(float32(scene.w)/2, float32(scene.h)/2)
			tt.Advance(time.Second)
			tt.Frame()
			if err := tt.Click("律动效果"); err != nil {
				t.Fatal(err)
			}
			if scene.hover != "" {
				r, ok := tt.Find(scene.hover)
				if !ok {
					t.Fatal("cannot target the hovered effect")
				}
				tt.Move(r.X+r.W/2, r.Y+r.H/2)
			}
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, "stage-menu-"+scene.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
