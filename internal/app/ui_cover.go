package app

import (
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"lilt/internal/qqmusic"
)

// The cover of Now Playing is a thing to touch. It tilts toward the
// pointer in depth, a glare following the pointer over it as light over a
// card held up. Dragged or swiped across, it swings as it goes, and flung
// far enough it flies off: to the left for the next song, to the right
// for the one before, and the new cover comes in from the other side. A
// fling too weak springs back. Another song played by the buttons, the
// keys or the queue slides in the same way, the cover before sliding off.
// Asked for less motion, it neither tilts nor swings, and a song coming
// fades in over the one going.

// coverState is the cover as the pointer and the trackpad move it.
type coverState struct {
	off   ui.Point // where Draggable rests it, from its place
	gen   int      // counts the flings, each cover after one a new element
	flung int      // 1 flying off for the next song, -1 for the one before
	enter float32  // where the next cover comes in from, 0 for none
	// A trackpad's swipe: how far it has gone, when it last moved, and
	// whether it was decided, the momentum after it swallowed.
	swipe   float32
	decided bool
	// The song the cover shows and where it is in the play order.
	track int64
	at    int
}

type coverKey struct {
	id  int64
	gen int
}

// glareSource paints the glare as the shadow of a point, grown by Core
// and blurred by Sigma, would be: the blur of a square Core from Center
// each way. It rounds the cover's corners itself, where a clip would be
// rasterized anew each frame the cover tilts in depth.
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

// erf approximates the error function, within 0.0002.
func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

// spread is how much of a line of length 2*Core around 0, blurred, is at d.
func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

// coverSwing is how the cover goes to rest, or off.
var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

// coverSlide is how a cover slides in, or off, as the song changes.
var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest is how long a swipe is still before it is let go, for a
// trackpad that sends no momentum after it.
const swipeRest = 140 * time.Millisecond

// npCoverSlot keeps the covers in one place while the songs change.
func (a *app) npCoverSlot(track func() *qqmusic.Track, size float32) {
	cs := &a.npCoverState
	var direction float32
	slot := a.npMorph(ui.Box().Key("cover-morph").Style(s.Width(size), s.Height(size), s.AlignSelf(s.Start)))
	slot.ChildExit(s.Dynamic(func() s.Attr {
		return s.Of(s.X(-direction), s.Scale(0.92), s.Opacity(0))
	})).Children(func() {
		ui.DynamicOn(track, func(tr *qqmusic.Track) {
			if tr == nil {
				return
			}
			order, index := a.pl.PlayOrder()
			direction = 0
			enter := cs.enter
			if cs.track != 0 && tr.ID != cs.track {
				direction = float32(stepDir(cs.at, index, len(order))) * size * 0.5
				if enter == 0 {
					enter = direction
				}
			}
			cs.track, cs.at, cs.enter = tr.ID, index, 0
			a.npCover(tr, size, enter)
		})
	})
}

// npCover shows the cover of tr, size across, which the pointer tilts,
// drags and flings.
func (a *app) npCover(tr *qqmusic.Track, size, enter float32) {
	c := ui.Current()
	cs, pl := &a.npCoverState, a.pl
	far := size * 1.5
	offset := ui.NewSignal(ui.Point{})
	shown := ui.NewSignal(ui.Point{})
	held := ui.NewSignal(false)
	wrap := ui.Box().Key(coverKey{tr.ID, cs.gen}).Style(s.Width(size), s.Height(size), s.AlignSelf(s.Start)).
		Label("专辑封面")
	slide := ui.Animate(&ui.Transition{Animation: coverSlide})
	fade := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}})
	wrap.Style(s.Exit(s.Opacity(0)), s.Dynamic(func() s.Attr {
		if c.Preferences().ReduceMotion {
			return fade
		}
		return slide
	}))
	if enter != 0 {
		wrap.Style(s.Enter(s.X(enter), s.Scale(0.92), s.Opacity(0)))
	}
	fling := func(dir int) ui.Point {
		cs.flung = dir
		cs.off = ui.Point{X: -float32(dir) * far}
		return cs.off
	}
	wrap.Draggable(offset, ui.DraggableOptions{
		Axis:     s.Horizontal,
		Shown:    shown,
		Dragging: held,
		Snap: func(p ui.Point) ui.Point {
			switch {
			case p.X < -size*0.4:
				return fling(1)
			case p.X > size*0.4:
				return fling(-1)
			default:
				return ui.Point{}
			}
		},
		Animation: coverSwing,
		OnSettle: func(at ui.Point) {
			if cs.flung == 0 || math.Abs(float64(at.X)) < float64(far*0.97) {
				return
			}
			dir := cs.flung
			cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
			if dir > 0 {
				pl.Next()
			} else {
				pl.Prev()
			}
			if pl.Current() == tr {
				cs.enter = 0
				offset.Set(ui.Point{})
			}
		},
	})
	var cancelSwipe func()
	finishSwipe := func() {
		switch {
		case cs.swipe < -size*0.3:
			offset.Set(fling(1))
		case cs.swipe > size*0.3:
			offset.Set(fling(-1))
		default:
			offset.Set(ui.Point{})
		}
		cs.swipe, cs.decided = 0, true
	}
	wrap.OnScroll(func(ev ui.ScrollEvent) bool {
		if !ev.Precise || cs.flung != 0 {
			return false
		}
		if ev.Momentum {
			if cs.swipe != 0 {
				finishSwipe()
			}
			return cs.decided
		}
		if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
			return false
		}
		cs.decided = false
		cs.swipe -= ev.DX
		offset.Set(ui.Point{X: rubber(cs.swipe, size)})
		if cancelSwipe != nil {
			cancelSwipe()
		}
		cancelSwipe = c.After(swipeRest, func() {
			if cs.swipe != 0 {
				finishSwipe()
			}
		})
		return true
	})
	ui.OnCleanup(func() {
		if cancelSwipe != nil {
			cancelSwipe()
		}
		cs.swipe, cs.flung = 0, 0
	})

	inside := ui.NewSignal(false)
	point := ui.NewSignal(ui.Point{})
	wrap.OnHover(inside.Set).OnPointerMove(func(x, y float32) { point.Set(ui.Point{X: x, Y: y}) })
	over := func() bool { return inside.Get() && a.npProgress() >= 1 }
	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	ry := ui.AnimateTo(func() float32 {
		if c.Preferences().ReduceMotion {
			return 0
		}
		swing := clamp1(shown.Get().X/size) * 16
		if over() && !held.Get() {
			swing += clamp1(point.Get().X/size*2-1) * 7
		}
		return swing
	}, tilt)
	rx := ui.AnimateTo(func() float32 {
		if !c.Preferences().ReduceMotion && over() && !held.Get() {
			return -clamp1(point.Get().Y/size*2-1) * 7
		}
		return 0
	}, tilt)
	shine := ui.AnimateTo(func() float32 { return b2f(over()) }, ui.Animation{Duration: 300 * time.Millisecond, NonMotion: true})
	gx := ui.AnimateTo(func() float32 { return point.Get().X }, tilt)
	gy := ui.AnimateTo(func() float32 { return point.Get().Y }, tilt)
	wrap.Style(s.Cursor(s.CursorGrab), ui.LiveOpacity(func() float32 {
		return 1 - 0.85*min(float32(math.Abs(float64(shown.Get().X)))/far, 1)
	}))
	wrap.Children(func() {
		radius := ui.NewMemo(func() float32 { return a.npRadius(c, 16, size) })
		box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius.Get),
			s.Shadow(s.BoxShadow{Y: 30, Blur: 60, Spread: -12, Color: radixInk.Alpha(0.55)}),
			s.Dynamic(func() s.Attr {
				x, y := rx.Get(), ry.Get()
				if math.Abs(float64(x))+math.Abs(float64(y)) <= 0.05 {
					return s.Attr{}
				}
				return s.Of(s.RotateX(x), s.RotateY(y), s.Perspective(900))
			}))
		a.npBreathe(box, func() float32 {
			a.viewRevision()
			scale := lerp(0.88, 1, b2f(pl.Playing()))
			if over() {
				scale *= 1.02
			}
			return scale
		})
		box.Children(func() {
			ui.Box().Style(fullPlaybackLayer(), s.Radius(radius.Get), s.Overflow(s.Clip), s.Background(white.Alpha(0.08))).
				Children(func() {
					ui.DynamicOn(func() *artwork {
						a.artRevision()
						return a.art.get(qqmusic.Sized(tr.Album.PicURL, 600), artBackdrop)
					}, func(art *artwork) {
						bmp := bitmap(art)
						artImage(bmp, 0, artIn(box, bmp))
					})
				})
			light := ui.Box().Style(fullPlaybackLayer()).PassThrough(true)
			ui.Effect(func() { radius.Get(); gx.Get(); gy.Get(); shine.Get(); light.Repaint() })
			light.Draw(func(p *ui.Painter, r ui.Rect) {
				if alpha := shine.Peek(); alpha > 0.01 {
					glareShader().Draw(p, r, shader.Options{Radius: radius.Peek(), Uniforms: map[string]any{
						"Center": [2]float32{gx.Peek(), gy.Peek()}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * alpha,
					}})
				}
			})
		})
	})
}

// stepDir tells which way the play order went from from to to, of n
// songs: 1 on, -1 back, around its end as Next and Prev go.
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber holds a swipe's travel back past where it would fling, as a
// drag past an edge.
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
