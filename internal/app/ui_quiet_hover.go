package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const scrollHoverQuiet = 160 * time.Millisecond
const listHoverGlideDuration = 175 * time.Millisecond
const rowHoverRevealDelay = 120 * time.Millisecond
const rowHoverFadeDuration = 120 * time.Millisecond

func rowHoverReveal(row ui.Element, hovered func() bool) func() bool {
	c := ui.Current()
	dwell := ui.NewSignal(false)
	var cancel func()
	ui.Watch(hovered, func(in, _ bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		dwell.Set(false)
		if in {
			cancel = c.After(rowHoverRevealDelay, func() { dwell.Set(true) })
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return func() bool { return row.FocusVisible() || dwell.Get() }
}

// scrollHoverAllowed keeps stationary pointers from lighting up passing rows.
func scrollHoverAllowed(container ui.Element, scrollY func() float32) func() bool {
	c := ui.Current()
	allowed := ui.NewSignal(true)
	var last, frozen ui.Point
	var cancel func()
	ui.Watch(scrollY, func(y, previous float32) {
		if math.Abs(float64(y-previous)) <= 0.5 {
			return
		}
		frozen = last
		allowed.Set(false)
		if cancel != nil {
			cancel()
		}
		cancel = c.After(scrollHoverQuiet, func() { allowed.Set(true) })
	})
	container.OnPointerMove(func(x, y float32) {
		last = ui.Point{X: x, Y: y}
		dx, dy := x-frozen.X, y-frozen.Y
		if dx*dx+dy*dy > 6.25 {
			allowed.Set(true)
		}
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return allowed.Get
}

func quietHoverTint(p palette) s.Color {
	if p.hover.A > 0 && p.hover.A < 255 {
		return p.hover.Alpha(0.65)
	}
	return p.hover.Alpha(0.52)
}

type hoverGlideTarget struct {
	current *ui.Signal[hoverGlideRow]
	clip    ui.Element
}

type hoverGlideRow struct {
	row, clip ui.Element
	active    bool
}

// within lets rows in a scroll view share the capsule with rows outside it.
func (t hoverGlideTarget) within(clip ui.Element) *hoverGlideTarget {
	t.clip = clip
	return &t
}

func (t *hoverGlideTarget) bind(row ui.Element, highlighted, allowHover func() bool) func() bool {
	inside := ui.NewSignal(false)
	row.OnHover(inside.Set)
	hovered := func() bool { return inside.Get() && allowHover() }
	if t != nil {
		type hoverState struct{ over, highlighted bool }
		ui.Watch(func() hoverState {
			over := hovered() || row.FocusVisible()
			return hoverState{over, over && highlighted()}
		}, func(state, _ hoverState) {
			if state.over {
				t.current.Set(hoverGlideRow{row: row, clip: t.clip, active: !state.highlighted})
			} else if t.current.Peek().row == row {
				t.current.Set(hoverGlideRow{})
			}
		})
		ui.OnCleanup(func() {
			if t.current.Peek().row == row {
				t.current.Set(hoverGlideRow{})
			}
		})
	}
	return hovered
}

// currentRowFill is the playing row's background at rest (0), under the pointer (1) and pressed (2).
func currentRowFill(p palette, level int) s.Color {
	if p.glass {
		return white.Alpha([...]float32{0.12, 0.16, 0.2}[level])
	}
	return radixGreen(p.dark, 3+level)
}

// background gives the current and pressed row its own color. The glide
// provides the hover fill when present.
func (t *hoverGlideTarget) background(row ui.Element, p palette, playing, allowHover func() bool) func() bool {
	c := ui.Current()
	hovered := t.bind(row, playing, allowHover)
	pressed := ui.NewSignal(false)
	row.OnPress(pressed.Set)
	transition := ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}})
	instant := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: -1}})
	row.Style(s.Background(func() s.Color {
		on, engaged := playing(), pressed.Get() || row.FocusVisible()
		switch {
		case on && engaged:
			return currentRowFill(p, 2)
		case on && hovered():
			return currentRowFill(p, 1)
		case on:
			return currentRowFill(p, 0)
		case engaged:
			return p.hover
		case t == nil && hovered():
			return quietHoverTint(p)
		default:
			return s.Transparent
		}
	}), s.Dynamic(func() s.Attr {
		if c.Preferences().ReduceMotion {
			return instant
		}
		return transition
	}))
	return hovered
}

type hoverGlideState struct {
	shown         bool
	from, pos, to ui.Rect
	elapsed       float64
	alpha, goal   float32
	clip          ui.Rect
	hasClip       bool
	lastPaint     time.Time
}

// hoverGlide draws one highlight that follows the current hover target.
func hoverGlide(container ui.Element, fill s.Color, radius float32, duration time.Duration, top, bottom float32) *hoverGlideTarget {
	c := ui.Current()
	st := &hoverGlideState{}
	target := &hoverGlideTarget{current: ui.NewSignal(hoverGlideRow{})}
	ui.Effect(func() {
		target.current.Get()
		container.Repaint()
	})
	container.Draw(func(p *ui.Painter, r ui.Rect) {
		current := target.current.Peek()
		row, active := current.row, current.active
		anchor := !active && row.Valid()
		bounds := container.LayoutBounds()
		reduceMotion := c.Preferences().ReduceMotion
		now := p.Now()
		dt := min(0.25, max(0, now.Sub(st.lastPaint).Seconds()))
		if st.lastPaint.IsZero() {
			dt = 0
		}
		st.lastPaint = now

		moveDt := dt
		if active || anchor {
			rect := row.LayoutBounds()
			rect.X -= bounds.X
			rect.Y -= bounds.Y
			if !st.shown || anchor || reduceMotion || math.Abs(float64(rect.Y-st.pos.Y)) > 4.5*float64(rect.H) {
				st.pos, st.from, st.to = rect, rect, rect
			} else if rect != st.to {
				st.from, st.to, st.elapsed = st.pos, rect, 0
				moveDt = 0
			}
			st.shown = true
			st.clip, st.hasClip = current.clip.LayoutBounds(), current.clip.Valid()
			st.clip.X -= bounds.X
			st.clip.Y -= bounds.Y
		}

		wantAlpha := float32(0)
		if active {
			wantAlpha = 1
		}
		fadeDt := dt
		if wantAlpha != st.goal {
			st.goal = wantAlpha
			fadeDt = min(dt, 1.0/120)
		}
		if anchor || reduceMotion {
			st.alpha = wantAlpha
		} else {
			st.alpha = wantAlpha + (st.alpha-wantAlpha)*float32(math.Exp(-45*fadeDt))
		}
		if math.Abs(float64(st.alpha-wantAlpha)) <= 0.005 {
			st.alpha = wantAlpha
		}
		if st.alpha == 0 && !active {
			st.shown = anchor
			return
		}

		// The critically damped step response reaches 99% at the
		// configured duration. Start each change at the painted position.
		if st.pos != st.to {
			st.elapsed += moveDt
			t := 6.64 * st.elapsed / duration.Seconds()
			remaining := float32((1 + t) * math.Exp(-t))
			st.pos = ui.Rect{
				X: glideCoordinate(st.from.X, st.to.X, remaining),
				Y: glideCoordinate(st.from.Y, st.to.Y, remaining),
				W: glideCoordinate(st.from.W, st.to.W, remaining),
				H: glideCoordinate(st.from.H, st.to.H, remaining),
			}
		}
		if st.alpha != wantAlpha || st.pos != st.to {
			p.RepaintNext()
		}
		pill := st.pos
		pill.X += r.X
		pill.Y += r.Y
		clip := ui.Rect{X: r.X, Y: r.Y + top, W: r.W, H: r.H - top - bottom}
		if st.hasClip {
			x, y := max(clip.X, r.X+st.clip.X), max(clip.Y, r.Y+st.clip.Y)
			right := min(clip.X+clip.W, r.X+st.clip.X+st.clip.W)
			bottom := min(clip.Y+clip.H, r.Y+st.clip.Y+st.clip.H)
			clip = ui.Rect{X: x, Y: y, W: right - x, H: bottom - y}
		}
		if st.alpha > 0 && clip.W > 0 && clip.H > 0 {
			p.Clip(clip, 0, func() { p.Fill(pill, fill.Alpha(st.alpha), radius) })
		}
	})
	return target
}

func glideCoordinate(from, to, remaining float32) float32 {
	delta := (from - to) * remaining
	if delta >= -0.25 && delta <= 0.25 {
		return to
	}
	return to + delta
}
