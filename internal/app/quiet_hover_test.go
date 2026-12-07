package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"

	s "github.com/egoist/mygo/style"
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
	tt := ui.NewTester(func() {
		c := ui.Current()
		builds++
		a.pal = paletteFor(c.Theme())
		a.trackRowsWithState(state, tracks, false, func() {})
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
	tt.MoveTo(ui.Point{X: other.X + 20, Y: other.Y + other.H/2})
	tt.Advance(80 * time.Millisecond)
	tt.MoveTo(ui.Point{X: x, Y: y})
	afterMove := builds
	assertHoverGlideStarted(t, tt, rest, other, r)
	if builds != afterMove {
		t.Fatal("track capsule animation rebuilt the view before dwell")
	}
	tt.Advance(400 * time.Millisecond)
	if !heart() {
		t.Fatal("hover did not reveal the heart")
	}
	if _, ok := tt.Find("3"); ok {
		t.Fatal("hover did not replace the track rank with its play affordance")
	}
	tt.Wheel(ui.Point{X: x, Y: y}, 0, 180, false, 0)
	tt.Advance(rowHoverFadeDuration + 20*time.Millisecond)
	if state.scroll.Y() == 0 {
		t.Fatal("wheel did not scroll the list")
	}
	if heart() {
		t.Fatal("heart stayed visible while the wheel was moving")
	}
	tt.Advance(time.Second)
	if !heart() {
		t.Fatal("hover did not return under the stationary pointer")
	}

	tt.Scroll(ui.Point{X: x, Y: y}, 0, 58)
	tt.Advance(rowHoverFadeDuration + 10*time.Millisecond)
	tt.MoveTo(ui.Point{X: x + 1, Y: y})
	if heart() {
		t.Fatal("one DIP of pointer motion ended suppression early")
	}
	tt.MoveTo(ui.Point{X: x + 5, Y: y})
	tt.Advance(rowHoverRevealDelay + 10*time.Millisecond)
	if !heart() {
		t.Fatal("intentional pointer motion did not restore hover")
	}
	tt.Advance(300 * time.Millisecond)
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 58)
	tt.Advance(130 * time.Millisecond)
	assertHoverHidden(t, tt, rest, r)
	tt.Advance(time.Second)
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(300 * time.Millisecond)
	assertHoverHidden(t, tt, rest, r)
	if tt.FrameRequested() {
		t.Fatal("settled track capsule kept requesting frames")
	}
}

// A fast pointer sweep moves the capsule without showing any row actions.
func TestQuietHoverFastSweep(t *testing.T) {
	_, tt := quietHoverTrackTester()
	rest := tt.Image()
	var previous ui.Rect
	for i := range 5 {
		r, ok := tt.Find(fmt.Sprintf("Dwell track %d", i+1))
		if !ok {
			t.Fatal("test track is missing")
		}
		tt.MoveTo(ui.Point{X: r.X + 20, Y: r.Y + r.H/2})
		if i == 1 {
			assertHoverGlideStarted(t, tt, rest, previous, r)
		} else {
			tt.Advance(40 * time.Millisecond)
		}
		// Check all previously passed rows as well as the current row.
		for j := range 5 {
			if _, ok := tt.Find(fmt.Sprint(j + 1)); !ok {
				t.Fatalf("track %d lost its number during the sweep", j+1)
			}
		}
		if _, ok := tt.Find("喜欢"); ok {
			t.Fatal("an unliked heart appeared during the sweep")
		}
		previous = r
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(rowHoverRevealDelay + rowHoverFadeDuration)
	if _, ok := tt.Find("喜欢"); ok || tt.FrameRequested() {
		t.Fatal("a passed row woke up after the pointer left")
	}
}

// A dwell continues across a row, crossfades its actions, then settles after leaving.
func TestQuietHoverDwell(t *testing.T) {
	_, tt := quietHoverTrackTester()
	r, ok := tt.Find("Dwell track 2")
	if !ok {
		t.Fatal("test track is missing")
	}
	rest := tt.Image()
	y := r.Y + r.H/2
	tt.MoveTo(ui.Point{X: r.X + 20, Y: y})
	tt.Advance(40 * time.Millisecond)
	tt.MoveTo(ui.Point{X: r.X + 40, Y: y})
	// A pointer move and each Advance finish a Tester frame.
	tt.Advance(5 * time.Millisecond)
	if _, ok := tt.Find("喜欢"); ok {
		t.Fatal("heart appeared before dwell elapsed")
	}
	tt.Advance(60 * time.Millisecond)
	if _, ok := tt.Find("喜欢"); !ok {
		t.Fatal("horizontal movement restarted the dwell")
	}
	if _, ok := tt.Find("2"); !ok || !tt.FrameRequested() {
		t.Fatal("the number disappeared before the crossfade finished")
	}
	tt.Advance(rowHoverFadeDuration)
	if _, ok := tt.Find("2"); ok {
		t.Fatal("the number was still visible after the fade")
	}
	im := tt.Image()
	slot := image.Rect(int(r.X+12), int(y-8), int(r.X+38), int(y+8))
	bg := im.RGBAAt(slot.Min.X, slot.Min.Y)
	if quietHoverInk(im, slot) == slot.Dx()*slot.Dy()*(int(bg.R)+int(bg.G)+int(bg.B)) {
		t.Fatal("the play icon did not paint in the track number slot")
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(40 * time.Millisecond)
	if !tt.FrameRequested() {
		t.Fatal("leaving the row did not animate the fade-out")
	}
	tt.Advance(rowHoverFadeDuration)
	if _, ok := tt.Find("喜欢"); ok {
		t.Fatal("the unliked heart stayed visible after the fade")
	}
	if _, ok := tt.Find("2"); !ok || tt.FrameRequested() {
		t.Fatal("the number and animation did not settle after leaving the row")
	}
	assertHoverHidden(t, tt, rest, r)
}

// A row click starts playback even when the pointer has just entered it.
func TestQuietHoverClickBeforeDwell(t *testing.T) {
	a, tt := quietHoverTrackTester()
	r, ok := tt.Find("Dwell track 2")
	if !ok {
		t.Fatal("test track is missing")
	}
	x, y := r.X+20, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.ClickAt(ui.Point{X: x, Y: y})
	if tr := a.pl.Current(); tr == nil || tr.ID != 2 || !a.pl.Playing() {
		t.Fatalf("click before dwell did not start the requested track: %v", tr)
	}
}

func quietHoverTrackTester() (*app, *ui.Tester) {
	a := newTestApp()
	tracks := make([]qqmusic.Track, 5)
	for i := range tracks {
		tracks[i] = qqmusic.Track{ID: int64(i + 1), Name: fmt.Sprintf("Dwell track %d", i+1)}
	}
	state := &listScrollState{}
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		a.trackRowsWithState(state, tracks, false, func() {})
	}, 800, 420)
	return a, tt
}

// Queue cover veils wait for a dwell and fade back to the cover after leaving.
func TestQuietHoverQueueOverlayDwell(t *testing.T) {
	a := newTestApp()
	tracks := make([]qqmusic.Track, 6)
	for i := range tracks {
		tracks[i] = qqmusic.Track{ID: int64(i + 1), Name: fmt.Sprintf("Queue dwell %d", i)}
	}
	a.pl.Cue(tracks)
	var list *ui.ScrollState
	lastAt := -1
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		// An opaque placeholder lets us sample the veil independently of the capsule.
		a.pal.hover = radixSage(false, 6)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.queueTracks(&list, &lastAt, a.pal) })
	}, 520, 420)
	rest := tt.Image()
	var row ui.Rect
	for _, tr := range tracks[1:5] {
		r, ok := tt.Find(tr.Name)
		if !ok {
			t.Fatal("test queue track is missing")
		}
		tt.MoveTo(ui.Point{X: r.X + 65, Y: r.Y + r.H/2})
		tt.Advance(40 * time.Millisecond)
		x, y := int(r.X+16), int(r.Y+14)
		if tt.Image().RGBAAt(x, y) != rest.RGBAAt(x, y) {
			t.Fatal("cover veil flashed during the sweep")
		}
		row = r
	}
	x, y := int(row.X+16), int(row.Y+14)
	clear := rest.RGBAAt(x, y)
	tt.Advance(rowHoverRevealDelay)
	fading := tt.Image().RGBAAt(x, y)
	tt.Advance(rowHoverFadeDuration)
	veiled := tt.Image().RGBAAt(x, y)
	if fading.R >= clear.R || veiled.R >= fading.R {
		t.Fatalf("cover veil did not fade in: %v → %v → %v", clear, fading, veiled)
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(40 * time.Millisecond)
	fading = tt.Image().RGBAAt(x, y)
	if fading.R <= veiled.R || fading.R >= clear.R {
		t.Fatal("cover veil did not fade out")
	}
	tt.Advance(300 * time.Millisecond)
	if got := tt.Image().RGBAAt(x, y); got != clear || tt.FrameRequested() {
		t.Fatalf("cover veil did not clear and settle: got %v, want %v, frame pending %v", got, clear, tt.FrameRequested())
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
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(radixSage(true, 1))).Children(func() { a.queuePane() })
	}, 520, 360)
	tt.Advance(time.Second)
	first, okFirst := tt.Find(tracks[4].Name)
	second, okSecond := tt.Find(tracks[3].Name)
	if !okFirst || !okSecond {
		t.Fatal("test queue rows are missing")
	}
	rest := tt.Image()
	tt.MoveTo(ui.Point{X: first.X + 20, Y: first.Y + first.H/2})
	tt.Advance(300 * time.Millisecond)
	x, y := second.X+20, second.Y+second.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	assertHoverGlides(t, tt, rest, first, second)
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 60)
	tt.Advance(130 * time.Millisecond)
	assertHoverHidden(t, tt, rest, second)
	tt.Advance(time.Second)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	assertHoverHidden(t, tt, rest, second)
	tt.Advance(250 * time.Millisecond)
	tt.MoveTo(ui.Point{X: x, Y: y})
	px, py := hoverSample(second)
	if tt.Image().RGBAAt(px, py) == rest.RGBAAt(px, py) || tt.FrameRequested() {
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
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() { a.lyricsPane(a.pl.Current(), 420) })
	}, 540, 420)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Advance(time.Second)
	tt.Scroll(ui.Point{X: 40, Y: 200}, 0, 280)
	var r ui.Rect
	var line lyrics.Line
	for _, candidate := range lines {
		if bounds, ok := tt.Find(candidate.Text); ok && bounds.Y > 80 && bounds.Y+bounds.H < 340 {
			r, line = bounds, candidate
			break
		}
	}
	if line.Text == "" || a.lyricScroll.Y() <= 0 {
		t.Fatal("lyrics did not scroll into view")
	}
	x, y := r.X+20, r.Y+r.H/2
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 5)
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
	if bright.RGBAAt(edgeX, edgeY) != dim.RGBAAt(edgeX, edgeY) {
		t.Fatal("lyric hover filled the space after the text")
	}
	tt.Press(ui.Point{X: x, Y: still.Y + still.H/2}, 0)
	tt.Advance(400 * time.Millisecond)
	pressed := tt.Image()
	if got, before := quietHoverInk(pressed, ink), quietHoverInk(bright, ink); got <= before {
		t.Fatalf("lyric ink did not brighten on press: %d vs %d (%v)", got, before, still)
	}
	if pressed.RGBAAt(edgeX, edgeY) != bright.RGBAAt(edgeX, edgeY) {
		t.Fatal("press filled the space after the lyric text")
	}
	tt.Release(ui.Point{X: x, Y: still.Y + still.H/2})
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
			tt := ui.NewTester(func() {
				c := ui.Current()
				a.pal = paletteFor(c.Theme())
				bg := a.pal.sidebar
				switch material {
				case "solid":
					bg = radixGray(a.pal.dark, 3)
				case "mica":
					bg = s.Hex("#202020")
				}
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg)).Children(func() { a.sidebar() })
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

			tt.MoveTo(ui.Point{X: daily.X + 30, Y: daily.Y + daily.H/2})
			tt.Advance(300 * time.Millisecond)
			onDaily := tt.Image()
			if onDaily.RGBAAt(dailyEdgeX, dailyEdgeY) == bg {
				t.Fatalf("glide capsule did not appear on hovered sidebar item (%s)", material)
			}
			if onDaily.RGBAAt(radioEdgeX, radioEdgeY) != bg {
				t.Fatalf("glide capsule unexpectedly lit another sidebar item (%s)", material)
			}

			tt.MoveTo(ui.Point{X: radio.X + 30, Y: radio.Y + radio.H/2})
			// A separate row fill used to flash ahead of the sliding capsule.
			assertHoverHidden(t, tt, rest, radio)
			assertHoverGlides(t, tt, rest, daily, radio)

			tt.MoveTo(ui.Point{X: 2, Y: 2})
			tt.Advance(300 * time.Millisecond)
			left := tt.Image()
			if left.RGBAAt(radioEdgeX, radioEdgeY) != bg {
				t.Fatalf("glide capsule did not fade out after leaving sidebar items (%s)", material)
			}
			if tt.FrameRequested() {
				t.Fatalf("settled sidebar glide kept requesting frames (%s)", material)
			}

			settings, hasSettings := tt.Find("设置")
			account, hasAccount := tt.Find("账户")
			if !hasSettings || !hasAccount {
				t.Fatal("sidebar footer controls are missing")
			}
			tt.MoveTo(ui.Point{X: settings.X + 30, Y: settings.Y + settings.H/2})
			tt.Advance(300 * time.Millisecond)
			tt.MoveTo(ui.Point{X: account.X + 30, Y: account.Y + account.H/2})
			assertHoverHidden(t, tt, rest, account)
			assertHoverGlides(t, tt, rest, settings, account)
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
	assertHoverGlideStarted(t, tt, rest, from, to)
	tt.Advance(400 * time.Millisecond)
	assertHoverHidden(t, tt, rest, from)
	x, y := hoverSample(to)
	if tt.Image().RGBAAt(x, y) == rest.RGBAAt(x, y) || tt.FrameRequested() {
		t.Fatal("capsule did not settle on the new row")
	}
}

func assertHoverGlideStarted(t *testing.T, tt *ui.Tester, rest *image.RGBA, from, to ui.Rect) {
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
