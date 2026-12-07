package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

// The wall lays the queue out as a wall of its covers, under the song
// playing: dragged, it moves every way and, thrown, glides on; swiped
// across the trackpad, it follows the fingers; a click on a cover plays
// it. Where the wall meets the song above, its covers fade into a frost
// as they go under it.

// The wall's covers, the gaps between them, and how far one is from the
// next.
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

// wallGlide is how the wall glides on once thrown, and to the song
// playing.
var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// wallState is the wall as the pointer and the trackpad move it.
type wallState struct {
	shown ui.Point // where Draggable showed it in the last frame
	// The song the wall last brought into view, 0 until it shows.
	track int64
}

// wallLayout is how the wall lays out its covers in an area: as many
// columns as rows, and the offsets it rests at, within bounds.
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall lays n covers out in an area w×h, keeping the first row top
// down from the area's top, out of the frost, and the last foot up from
// its foot, above the controls. A long queue makes a wall wider than tall,
// and wider than the area, which the pointer then moves along both axes;
// a short one is centered, as wide as it needs.
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols, rows, b}
}

// clamp returns p held within the offsets the wall rests at.
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell returns where the cover of the i-th song is on the wall.
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre returns the offset that brings the i-th song's cover to the
// middle of the area w×h between top and foot, as near as the wall goes.
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows reports whether the i-th song's cover is wholly in the area w×h
// between top and foot, with the wall at off.
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane fills Now Playing with the wall, the song playing over it and
// the controls along its foot.
func (a *app) wallPane(tr *qqmusic.Track, art *artwork, accent s.Color, w, h float32, pointerIn func() bool) {
	// The song starts below the shared row of tabs.
	top := topBar() + npTabsHeight
	songH := min(max(h*0.36, 200), 320)
	// The wall goes on under the foot of the song, into the frost; at
	// rest, its first row is clear of the frost and its last of the
	// controls' blur, which only covers going by pass under.
	const frost, foot = 72, 112
	wallY := top + songH - frost/2
	a.wall(wallY, w, h-wallY, frost, foot, frost)
	// Up into the frost, covers blur more and more and fade into the
	// backdrop, painted again over them, opaque by the frost's top: there
	// it shows what shows above it, so that no edge does.
	a.npRise(ui.Box().Key("wall-frost"), 2).Style(s.Position(s.Absolute), s.Top(wallY), s.Left(0), s.Right(0), s.Height(frost)).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: radixInk, To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// Down under the controls, they blur and fade most of the way, for
	// the controls to read over them.
	a.npRise(ui.Box().Key("wall-foot"), 2).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: radixInk, To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	a.wallSong(tr, art, top, songH)
	a.wallBar(accent)
	a.npRise(reveal(npTabsRow(w, h), pointerIn), 0).Children(func() { a.paneTabs() })
}

// wallSong is the song playing, over the wall: its cover, which breathes
// as Now Playing's does, its name, and the line of its lyrics sung, with
// the next.
func (a *app) wallSong(tr *qqmusic.Track, art *artwork, top, h float32) {
	c := ui.Current()
	pl := a.pl
	ui.Row().Key("wall-song").Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(h), s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		// Not Now Playing's cover, which the pointer tilts and flings: here
		// the wall is what the pointer moves.
		size := h - 48
		fly := ui.Box().Key("wall-cover-morph").Style(s.Width(size), s.Height(size))
		a.npMorph(fly).Children(func() {
			cov := ui.Box().Key(coverKey{tr.ID, 0}).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(func() float32 { return a.npRadius(c, 16, size) }),
				s.Overflow(s.Clip), s.Background(white.Alpha(0.08)), s.Shadow(s.BoxShadow{Y: 24, Blur: 50, Spread: -12, Color: radixInk.Alpha(0.55)}))
			a.npBreathe(cov, func() float32 { a.viewRevision(); return lerp(0.92, 1, b2f(pl.Playing())) })
			cov.Children(func() { artImage(bitmap(art), 0, artIn(cov, bitmap(art))) })
		})
		a.npRise(ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)), 1).Children(func() {
			ui.DynamicOn(func() string { a.viewRevision(); return pl.Radio() }, func(radio string) {
				if radio != "" {
					a.radioChip(radio)
				}
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				a.likeButton(tr, 20, white.Alpha(0.7), mediaSurface)
				a.songMenu(tr, 20, white.Alpha(0.7), mediaSurface).Style(s.Margin(0, -8, 0, 0))
			})
			a.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
			position := a.playbackPosition()
			stanza := ui.NewMemo(func() [2]string {
				a.viewRevision()
				lines, _ := pl.Lyrics()
				cur := lyrics.Index(lines, position.Get())
				var result [2]string
				if cur >= 0 {
					result[0] = lines[cur].Text
				}
				if cur+1 < len(lines) {
					result[1] = lines[cur+1].Text
				}
				return result
			})
			ui.Text(func() string { return stanza.Get()[0] }).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)),
				s.MaxLines(2), s.Margin(14, 0, 0, 0), s.Invisible(func() bool { return stanza.Get()[0] == "" }))
			ui.Text(func() string { return stanza.Get()[1] }).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
		})
	})
}

// wall lays the queue's covers out in an area from y down to the
// window's foot, w×h, its first row top down from the area's top and its
// last foot above its foot, frost the height of the frost over its top.
func (a *app) wall(y, w, h, top, foot, frost float32) {
	c := ui.Current()
	pl, ws := a.pl, &a.wallState
	queue := pl.Queue()
	l := layWall(len(queue), w, h, top, foot)
	playing := func() int {
		a.viewRevision()
		order, at := pl.PlayOrder()
		if at >= 0 && at < len(order) {
			return order[at]
		}
		return -1
	}
	start := l.clamp(ws.shown)
	if tr := pl.Current(); tr != nil && tr.ID != ws.track {
		if at := ui.Untrack(playing); at >= 0 && (ws.track == 0 || !l.shows(at, start, w, h, top, foot)) {
			start = l.centre(at, w, h, top, foot)
		}
		ws.track = tr.ID
	}
	bounds := l.bounds
	bounds.X, bounds.Y = bounds.X-start.X, bounds.Y-start.Y
	offset, shown, pan := ui.NewSignal(ui.Point{}), ui.NewSignal(ui.Point{}), ui.NewSignal(ui.Point{})
	position := func() ui.Point { return addPoint(start, addPoint(shown.Get(), pan.Get())) }
	held, pressed := ui.NewSignal(false), ui.NewSignal(false)
	hover := ui.NewSignal(-1)
	active := a.npRise(ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip)), 2)
	active.OnScroll(func(ev ui.ScrollEvent) bool {
		off := shown.Peek()
		pos := ui.Untrack(position)
		to := l.clamp(ui.Point{X: pos.X - ev.DX, Y: pos.Y - ev.DY})
		shift := subPoint(to, addPoint(start, off))
		bounds.X, bounds.Y = l.bounds.X-start.X-shift.X, l.bounds.Y-start.Y-shift.Y
		offset.Set(off)
		pan.Set(shift)
		return true
	})
	ui.Effect(func() { ws.shown = position() })
	active.Children(func() {
		plane := ui.Box().Key("wall-plane").Style(s.Position(s.Absolute), s.Top(start.Y), s.Left(start.X),
			s.Width(float32(l.cols)*wallPitch), s.Height(float32(l.rows)*wallPitch),
			s.X(func() float32 { return pan.Get().X }), s.Y(func() float32 { return pan.Get().Y })).
			Draggable(offset, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p },
				Animation: wallGlide, Shown: shown, Dragging: held})
		rows := make(map[int]ui.Element)
		pick := func(x, y float32) int {
			above := ui.Untrack(position).Y + y
			if held.Peek() || x < 0 || y < 0 || above <= frost/2 || above >= h-foot {
				return -1
			}
			row := int(y / wallPitch)
			if y-float32(row)*wallPitch >= wallTile {
				return -1
			}
			if el := rows[row]; el.Valid() {
				x -= el.Bounds().X - plane.Bounds().X
			}
			col := int(math.Floor(float64(x / wallPitch)))
			index := row*l.cols + col
			if x >= 0 && col < l.cols && index < len(queue) && x-float32(col)*wallPitch < wallTile {
				return index
			}
			return -1
		}
		plane.OnPointerMove(func(x, y float32) { hover.Set(pick(x, y)) }).
			OnHover(func(in bool) {
				if !in {
					hover.Set(-1)
				}
			}).
			OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 {
					return
				}
				switch ev.Kind {
				case ui.PointerPress:
					hover.Set(pick(ev.X, ev.Y))
					pressed.Set(true)
				case ui.PointerRelease, ui.PointerCancel:
					pressed.Set(false)
				}
			}).
			OnClick(func() {
				i := hover.Peek()
				if i >= 0 && i != playing() && queue[i].Playable() {
					pl.Jump(i)
				}
			}).
			Style(s.Cursor(func() s.CursorShape {
				if hover.Get() >= 0 && !held.Get() {
					return s.CursorPointer
				}
				return s.CursorGrab
			}))
		// Widen the retained range by the sway so a tile can move into
		// view without needing to mount midway through that animation.
		type visibleRows struct{ first, last int }
		now := ui.NewSignal(c.Now())
		var stop func()
		var swayTick func()
		swayTick = func() {
			now.Set(c.Now())
			_, wait := rowSwayTarget(0, now.Peek())
			stop = c.After(wait, swayTick)
		}
		sway := func() bool { a.viewRevision(); return pl.Playing() && !c.Preferences().ReduceMotion }
		ui.Watch(sway, func(on, _ bool) {
			if stop != nil {
				stop()
				stop = nil
			}
			if on {
				swayTick()
			}
		})
		ui.OnCleanup(func() {
			if stop != nil {
				stop()
			}
		})
		plane.Children(func() {
			rowNumbers := func() []int {
				pos := position()
				v := visibleRows{
					max(0, int(math.Floor(float64((-pos.Y+frost*0.1)/wallPitch)))),
					min(l.rows-1, int(math.Floor(float64((h-pos.Y)/wallPitch)))),
				}
				rows := make([]int, 0, max(0, v.last-v.first+1))
				for i := v.first; i <= v.last; i++ {
					rows = append(rows, i)
				}
				return rows
			}
			ui.For(rowNumbers, func(r int) int { return r }, func(r int) {
				left := ui.AnimateTo(func() float32 {
					if !sway() {
						return 0
					}
					target, _ := rowSwayTarget(r, now.Get())
					return target
				}, ui.Animation{Duration: wallSwayHalf, Ease: ui.EaseInOut})
				row := ui.Box().Key(wallRow(r)).Style(s.Position(s.Absolute), s.Top(float32(r)*wallPitch), s.Left(0),
					s.Width(float32(l.cols)*wallPitch), s.Height(wallTile), s.X(left.Get))
				rows[r] = row
				ui.OnCleanup(func() { delete(rows, r) })
				row.Children(func() {
					ui.For(func() []int {
						pos := position()
						c0 := max(0, int(math.Floor(float64((-pos.X-wallSway)/wallPitch))))
						c1 := min(l.cols-1, int(math.Floor(float64((w-pos.X+wallSway)/wallPitch))))
						cols := make([]int, 0, max(0, c1-c0+1))
						for col := c0; col <= c1 && r*l.cols+col < len(queue); col++ {
							cols = append(cols, col)
						}
						return cols
					}, func(col int) int { return col }, func(col int) {
						i := r*l.cols + col
						a.wallTile(&queue[i], i, float32(col)*wallPitch,
							func() bool { return i == playing() }, func() bool { return i == hover.Get() && !held.Get() }, pressed.Get)
					})
				})
			})
		})
	})
}

// wallRow keys a row of the wall.
type wallRow int

// How far the rows sway across, either way, and how long one takes to
// sway from one side to the other.
const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget returns the side row r sways to at now, rows next to each
// other going opposite ways, and when it turns for the other.
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallTile is the cover of the i-th song of the queue, tr, x along its
// row, scaled to lift: the song playing stands out,
// ringed, and the one under the pointer says what it is.
func (a *app) wallTile(tr *qqmusic.Track, i int, x float32, playing, hovered, pressed func() bool) {
	lift := ui.Spring(func() float32 {
		switch {
		case playing():
			return 1.08
		case hovered() && pressed():
			return 0.96
		case hovered():
			return 1.04
		default:
			return 1
		}
	}, ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2})
	tile := ui.Box().Key(i).Style(s.Position(s.Absolute), s.Left(x), s.Top(0), s.Radius(12),
		s.Width(wallTile), s.Height(wallTile), s.Scale(lift.Get),
		s.When(playing, s.Shadow(s.BoxShadow{Y: 14, Blur: 30, Spread: -8, Color: radixInk.Alpha(0.6)}))).
		Label(tr.Name).ContextMenu(a.songItems(tr, 0))
	if !tr.Playable() {
		tile.Style(ui.LiveOpacity(float32(0.4)))
	}
	tile.Children(func() {
		a.cover(tr.Album.PicURL, 240, wallTile, 12)
		ui.Show(hovered, func() {
			ui.Column().Key("caption").Style(fullPlaybackLayer(), s.Radius(12), s.Padding(8), s.Gap(1), s.Justify(s.End),
				s.TextColor(white), ui.GradientFill(ui.LinearGradient{From: radixInk.Alpha(0.78), To: s.Transparent, Angle: 0})).
				PassThrough(true).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
				if names := tr.ArtistNames(); names != "" {
					ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
				}
			})
		})
		ui.Show(playing, func() {
			ui.Box().Style(fullPlaybackLayer(), s.Radius(12), s.BorderWidth(2), s.BorderColor(white.Alpha(0.9))).PassThrough(true)
		})
	})
}

// wallBar is the controls along the foot of the wall: where the song is,
// and the transport between how far it has gone and how far it has left.
func (a *app) wallBar(accent s.Color) {
	pl := a.pl
	position := a.playbackPosition()
	a.npRise(ui.Column().Key("wall-bar"), 3).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, 48, 24, 48), s.Gap(10)).Children(func() {
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(func() string { return clock(position.Get()) }).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(white, white.Alpha(0.42), white, 22, mediaSurface)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(func() string { a.viewRevision(); return "-" + clock(pl.Duration()-position.Get()) }).
					Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }

func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
