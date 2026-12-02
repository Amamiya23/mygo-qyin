package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"

	"github.com/egoist/mygo/ui"
)

// The song list glides between rows and suppresses the capsule and heart while the wheel moves.
func TestQuietHoverTrackList(t *testing.T) {
	a := newTestApp()
	tracks := make([]qqmusic.Track, 32)
	for i := range tracks {
		tracks[i] = qqmusic.Track{ID: int64(i + 1), Name: fmt.Sprintf("Track %d", i)}
	}
	state := &listScrollState{}
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) {
		builds++
		a.pal = paletteFor(c.Theme())
		a.trackRowsWithState(c, state, tracks, false, func(*ui.Context) {})
	}, 800, 420)
	r, ok := tt.Find(tracks[2].Name)
	if !ok {
		t.Fatal("test track is missing")
	}
	x, y := r.X+20, r.Y+r.H/2
	heart := func() bool { _, ok := tt.Find("喜欢"); return ok }
	other, ok := tt.Find(tracks[1].Name)
	if !ok {
		t.Fatal("adjacent test track is missing")
	}
	rest := tt.Image()
	if _, ok := tt.Find("3"); !ok {
		t.Fatal("test track did not show its rank at rest")
	}
	tt.Move(other.X+20, other.Y+other.H/2)
	tt.Advance(300 * time.Millisecond)
	tt.Move(x, y)
	afterMove := builds
	assertHoverGlides(t, tt, rest, other, r)
	if builds != afterMove {
		t.Fatal("track capsule animation rebuilt the view")
	}
	if !heart() {
		t.Fatal("hover did not reveal the heart")
	}
	if _, ok := tt.Find("3"); ok {
		t.Fatal("hover did not replace the track rank with its play affordance")
	}
	tt.Wheel(x, y, 0, 180)
	for range 6 {
		tt.Advance(time.Second / 60)
		if state.scroll.Y > 0 && heart() {
			t.Fatal("heart appeared while the wheel was moving")
		}
	}
	if state.scroll.Y == 0 {
		t.Fatal("wheel did not scroll the list")
	}
	tt.Advance(time.Second)
	if !heart() {
		t.Fatal("hover did not return under the stationary pointer")
	}

	tt.Scroll(x, y, 0, 58)
	tt.Move(x+1, y)
	if heart() {
		t.Fatal("one DIP of pointer motion ended suppression early")
	}
	tt.Move(x+5, y)
	if !heart() {
		t.Fatal("intentional pointer motion did not restore hover")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Scroll(x, y, 0, 58)
	tt.Advance(130 * time.Millisecond)
	assertHoverHidden(t, tt, rest, r)
	tt.Advance(time.Second)
	tt.Move(2, 2)
	tt.Advance(300 * time.Millisecond)
	assertHoverHidden(t, tt, rest, r)
	if tt.FramePending() {
		t.Fatal("settled track capsule kept requesting frames")
	}
}

// Queue hover glides behind rows, fades while scrolling, and snaps with Reduce Motion.
func TestQuietHoverQueueGlide(t *testing.T) {
	a := newTestApp()
	tracks := make([]qqmusic.Track, 24)
	for i := range tracks {
		tracks[i] = qqmusic.Track{ID: int64(i + 1), Name: fmt.Sprintf("Queue %d", i)}
	}
	a.pl.Cue(tracks)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(radixSage(true, 1)).Children(func() { a.queuePane(c) })
	}, 520, 360)
	tt.Advance(time.Second)
	first, okFirst := tt.Find(tracks[4].Name)
	second, okSecond := tt.Find(tracks[3].Name)
	if !okFirst || !okSecond {
		t.Fatal("test queue rows are missing")
	}
	rest := tt.Image()
	tt.Move(first.X+20, first.Y+first.H/2)
	tt.Advance(300 * time.Millisecond)
	x, y := second.X+20, second.Y+second.H/2
	tt.Move(x, y)
	assertHoverGlides(t, tt, rest, first, second)
	tt.Scroll(x, y, 0, 60)
	tt.Advance(130 * time.Millisecond)
	assertHoverHidden(t, tt, rest, second)
	tt.Advance(time.Second)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Move(2, 2)
	assertHoverHidden(t, tt, rest, second)
	tt.Move(x, y)
	px, py := hoverSample(second)
	if tt.Image().RGBAAt(px, py) == rest.RGBAAt(px, py) || tt.FramePending() {
		t.Fatal("Reduce Motion did not show a settled capsule on the first frame")
	}
}

// Lyrics stay dim as they pass the pointer, brighten without filling the line, and still seek when clicked.
func TestQuietHoverLyrics(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]qqmusic.Track{{ID: 7, Duration: 400000}})
	lines := make([]lyrics.Line, 24)
	for i := range lines {
		lines[i] = lyrics.Line{At: time.Duration(i) * 10 * time.Second, Text: fmt.Sprintf("Lyric line %02d", i)}
	}
	a.pl.SetLyrics(lines)
	bg := radixSage(true, 1)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(bg).Children(func() { a.lyricsPane(c, a.pl.Current(), 420) })
	}, 540, 420)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)
	tt.Scroll(40, 200, 0, 280)
	var r ui.Rect
	var line lyrics.Line
	for _, candidate := range lines {
		if bounds, ok := tt.Find(candidate.Text); ok && bounds.Y > 80 && bounds.Y+bounds.H < 340 {
			r, line = bounds, candidate
			break
		}
	}
	if line.Text == "" || a.lyricScroll.Y <= 0 {
		t.Fatal("lyrics did not scroll into view")
	}
	x, y := r.X+20, r.Y+r.H/2
	tt.Scroll(x, y, 0, 5)
	still, ok := tt.Find(line.Text)
	if !ok {
		t.Fatal("test lyric left the viewport")
	}
	dim := tt.Image()
	tt.Advance(time.Second)
	bright := tt.Image()
	ink := image.Rect(int(still.X)+11, int(still.Y), int(still.X)+220, int(still.Y+still.H))
	if quietHoverInk(bright, ink) <= quietHoverInk(dim, ink) {
		t.Fatal("lyric ink did not brighten after scrolling settled")
	}
	edgeX, edgeY := int(still.X+still.W-24), int(still.Y+still.H/2)
	if bright.RGBAAt(edgeX, edgeY) != bright.RGBAAt(2, edgeY) {
		t.Fatal("lyric hover filled the space after the text")
	}
	tt.Press(x, still.Y+still.H/2)
	tt.Advance(400 * time.Millisecond)
	pressed := tt.Image()
	if got, before := quietHoverInk(pressed, ink), quietHoverInk(bright, ink); got <= before {
		t.Fatalf("lyric ink did not brighten on press: %d vs %d (%v)", got, before, still)
	}
	if pressed.RGBAAt(edgeX, edgeY) != bright.RGBAAt(edgeX, edgeY) {
		t.Fatal("press filled the space after the lyric text")
	}
	tt.Release(x, still.Y+still.H/2)
	if got := a.pl.Position(); got != line.At {
		t.Fatalf("lyric click sought to %v, want %v", got, line.At)
	}
}

// The sidebar capsule moves between items and fades on leave over solid, mica and acrylic.
func TestQuietHoverSidebarGlide(t *testing.T) {
	for _, material := range []string{"solid", "mica", "acrylic"} {
		t.Run(material, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.SidebarMaterial = material
			a.route.page = pageHome
			tt := ui.NewTester(func(c *ui.Context) {
				a.pal = paletteFor(c.Theme())
				bg := a.pal.sidebar
				switch material {
				case "solid":
					bg = radixGray(a.pal.dark, 3)
				case "mica":
					bg = ui.Hex("#202020")
				}
				ui.Column(c).Fill().Background(bg).Children(func() { a.sidebar(c) })
			}, 240, 480)
			tt.SetDark(true)
			tt.SetVibrancy(material != "solid")
			tt.Frame()
			home, ok := tt.Find("首页")
			if !ok {
				t.Fatal("home sidebar item missing")
			}
			daily, ok := tt.Find("每日推荐")
			if !ok {
				t.Fatal("daily sidebar item missing")
			}
			radio, ok := tt.Find("电台")
			if !ok {
				t.Fatal("radio sidebar item missing")
			}
			rest := tt.Image()
			homeEdgeX, homeEdgeY := int(home.X+4), int(home.Y+home.H/2)
			dailyEdgeX, dailyEdgeY := int(daily.X+4), int(daily.Y+daily.H/2)
			radioEdgeX, radioEdgeY := int(radio.X+4), int(radio.Y+radio.H/2)
			bg := rest.RGBAAt(dailyEdgeX, dailyEdgeY)
			if rest.RGBAAt(homeEdgeX, homeEdgeY) == bg {
				t.Fatalf("selected sidebar item did not stand out from background (%s)", material)
			}

			tt.Move(daily.X+30, daily.Y+daily.H/2)
			tt.Advance(300 * time.Millisecond)
			onDaily := tt.Image()
			if onDaily.RGBAAt(dailyEdgeX, dailyEdgeY) == bg {
				t.Fatalf("glide capsule did not appear on hovered sidebar item (%s)", material)
			}
			if onDaily.RGBAAt(radioEdgeX, radioEdgeY) != bg {
				t.Fatalf("glide capsule unexpectedly lit another sidebar item (%s)", material)
			}

			tt.Move(radio.X+30, radio.Y+radio.H/2)
			assertHoverGlides(t, tt, rest, daily, radio)

			tt.Move(2, 2)
			tt.Advance(300 * time.Millisecond)
			left := tt.Image()
			if left.RGBAAt(radioEdgeX, radioEdgeY) != bg {
				t.Fatalf("glide capsule did not fade out after leaving sidebar items (%s)", material)
			}
			if tt.FramePending() {
				t.Fatalf("settled sidebar glide kept requesting frames (%s)", material)
			}
		})
	}
}

func hoverSample(r ui.Rect) (int, int) { return int(r.X + 5), int(r.Y + r.H/2) }

func assertHoverHidden(t *testing.T, tt *ui.Tester, rest *image.RGBA, r ui.Rect) {
	t.Helper()
	x, y := hoverSample(r)
	if got, want := tt.Image().RGBAAt(x, y), rest.RGBAAt(x, y); got != want {
		t.Fatalf("capsule remained visible at (%d, %d): %v, want %v", x, y, got, want)
	}
}

func assertHoverGlides(t *testing.T, tt *ui.Tester, rest *image.RGBA, from, to ui.Rect) {
	t.Helper()
	x, y := hoverSample(from)
	if tt.Image().RGBAAt(x, y) == rest.RGBAAt(x, y) {
		t.Fatalf("capsule did not start on the previous row at (%d, %d), moving from %v to %v", x, y, from, to)
	}
	tt.Advance(40 * time.Millisecond)
	gapY := int((min(from.Y+from.H, to.Y+to.H) + max(from.Y, to.Y)) / 2)
	gapX := int(from.X + from.W/2)
	if tt.Image().RGBAAt(gapX, gapY) == rest.RGBAAt(gapX, gapY) {
		t.Fatalf("capsule did not pass between rows at (%d, %d), moving from %v to %v", gapX, gapY, from, to)
	}
	tt.Advance(400 * time.Millisecond)
	assertHoverHidden(t, tt, rest, from)
	x, y = hoverSample(to)
	if tt.Image().RGBAAt(x, y) == rest.RGBAAt(x, y) || tt.FramePending() {
		t.Fatal("capsule did not settle on the new row")
	}
}

func quietHoverInk(im *image.RGBA, r image.Rectangle) int {
	sum := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			px := im.RGBAAt(x, y)
			sum += int(px.R) + int(px.G) + int(px.B)
		}
	}
	return sum
}
