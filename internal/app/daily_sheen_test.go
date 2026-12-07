package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// A departing sheen advances while fading, resumes without a jump, and stops requesting frames.
func TestDailySheenMotion(t *testing.T) {
	dailySheenShader()
	var s dailySheenState
	now := time.Unix(100, 0)
	if !s.step(now, true, false) {
		t.Fatal("hover did not start sheen")
	}
	s.step(now.Add(150*time.Millisecond), true, false)
	pos, alpha := s.pos, s.alpha
	s.step(now.Add(180*time.Millisecond), false, false)
	s.step(now.Add(240*time.Millisecond), false, false)
	if s.pos <= pos || s.alpha <= 0 || s.alpha >= alpha {
		t.Fatalf("leave snapped or reversed: %+v", s)
	}
	pos, alpha = s.pos, s.alpha
	s.step(now.Add(250*time.Millisecond), true, false)
	if s.pos <= pos || s.alpha != alpha {
		t.Fatalf("re-entry jumped: %+v", s)
	}
	if s.step(now.Add(time.Second), true, false) || s.active {
		t.Fatal("completed sheen did not become idle")
	}
	s.step(now.Add(2*time.Second), false, false)
	if s.step(now.Add(3*time.Second), true, true) || s.active {
		t.Fatal("reduced motion started sheen")
	}
}

// A sheen that is not resumed finishes its fade and becomes idle.
func TestDailySheenFadeStops(t *testing.T) {
	var s dailySheenState
	now := time.Unix(100, 0)
	s.step(now, true, false)
	s.step(now.Add(120*time.Millisecond), true, false)
	s.step(now.Add(150*time.Millisecond), false, false)
	if s.step(now.Add(410*time.Millisecond), false, false) || s.active || s.alpha != 0 {
		t.Fatal("faded sheen remained active")
	}
}

// Hovering the daily card and leaving mid-sweep dissolves the sheen smoothly and settles to zero idle frames.
func TestDailyCardHoverSheenUIFrameBudget(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	makeGrad := func(c1, c2 color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, backdropBlurSize, backdropBlurSize))
		for y := range backdropBlurSize {
			for x := range backdropBlurSize {
				k := 0.5*float64(x)/float64(backdropBlurSize-1) + 0.5*float64(y)/float64(backdropBlurSize-1)
				img.SetRGBA(x, y, color.RGBA{
					R: uint8(float64(c1.R)*(1-k) + float64(c2.R)*k),
					G: uint8(float64(c1.G)*(1-k) + float64(c2.G)*k),
					B: uint8(float64(c1.B)*(1-k) + float64(c2.B)*k),
					A: 255,
				})
			}
		}
		return img
	}
	tracks := []qqmusic.Track{
		{ID: 101, Name: "晴天", Artists: []qqmusic.Artist{{Name: "周杰伦"}}, Album: qqmusic.Album{Name: "叶惠美", PicURL: "https://y.gtimg.cn/music/photo_new/T002R500x500M000sheen0.jpg"}},
		{ID: 102, Name: "春日影", Artists: []qqmusic.Artist{{Name: "MyGO!!!!!"}}, Album: qqmusic.Album{Name: "迷星叫", PicURL: "https://y.gtimg.cn/music/photo_new/T002R500x500M000sheen1.jpg"}},
		{ID: 103, Name: "夏夜", Artists: []qqmusic.Artist{{Name: "落日飞车"}}, Album: qqmusic.Album{Name: "JINJI KIKKO", PicURL: "https://y.gtimg.cn/music/photo_new/T002R500x500M000sheen2.jpg"}},
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &qqmusic.Profile{UserID: 1, Nickname: "听众"}
	a.daily = tracks
	a.featured = []qqmusic.Playlist{{ID: 1, Name: "精选歌单"}}
	a.charts = []qqmusic.Playlist{{ID: 2, Name: "飙升榜"}}
	cover0 := makeGrad(color.RGBA{36, 118, 168, 255}, color.RGBA{222, 110, 86, 255})
	cover1 := makeGrad(color.RGBA{196, 82, 134, 255}, color.RGBA{92, 64, 158, 255})
	cover2 := makeGrad(color.RGBA{228, 168, 72, 255}, color.RGBA{56, 138, 108, 255})
	a.art.add(qqmusic.Sized(tracks[0].Album.PicURL, 600), &artwork{bmp: ui.NewBitmap(cover0), backdrop: ui.NewBitmap(cover0), tint: style.RGB(44, 132, 186), ready: artBackdrop})
	a.art.add(qqmusic.Sized(tracks[0].Album.PicURL, 400), &artwork{bmp: ui.NewBitmap(cover0)})
	a.art.add(qqmusic.Sized(tracks[0].Album.PicURL, 120), &artwork{bmp: ui.NewBitmap(cover0)})
	a.art.add(qqmusic.Sized(tracks[1].Album.PicURL, 240), &artwork{bmp: ui.NewBitmap(cover1), tint: style.RGB(196, 82, 134), ready: artTint})
	a.art.add(qqmusic.Sized(tracks[2].Album.PicURL, 240), &artwork{bmp: ui.NewBitmap(cover2), tint: style.RGB(228, 168, 72), ready: artTint})

	tt := ui.NewTester(a.view, 1380, 800)
	tt.SetDark(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	save := func(name string) {
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// Find the play button inside the home daily card (sidebar also has a "每日推荐" nav item).
	playRect, ok := tt.Find("播放")
	if !ok {
		t.Fatal("daily card play button not found")
	}
	save("daily-sheen-idle.png")

	// Hover the card surface above the play button and advance into mid-sweep.
	tt.MoveTo(ui.Point{X: playRect.X + 40, Y: playRect.Y - 50})
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	mid := a.dailyBackdrop.sheen
	if !mid.active || mid.pos <= 0.2 || mid.alpha < 0.9 {
		t.Fatalf("sheen did not animate on hover: %+v", mid)
	}
	save("daily-sheen-mid.png")

	// Leave mid-sweep: sheen keeps moving forward while fading smoothly instead of snapping to zero.
	tt.MoveTo(ui.Point{X: 10, Y: 10})
	tt.Advance(90 * time.Millisecond)
	tt.Frame()
	leaving := a.dailyBackdrop.sheen
	if !leaving.active || leaving.pos <= mid.pos || leaving.alpha <= 0 || leaving.alpha >= mid.alpha {
		t.Fatalf("leaving mid-sweep snapped or reversed: mid=%+v leaving=%+v", mid, leaving)
	}
	save("daily-sheen-leave.png")

	// After settling, no sheen or card idle frames remain requested.
	tt.Advance(3 * time.Second)
	tt.Frame()
	tt.Advance(time.Second)
	if a.dailyBackdrop.sheen.active || tt.FrameRequested() {
		t.Fatalf("daily card kept requesting frames after early leave settled: sheen=%+v", a.dailyBackdrop.sheen)
	}
}
