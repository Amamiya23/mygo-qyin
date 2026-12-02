package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

const scrollHoverQuiet = 160 * time.Millisecond
const listHoverGlideDuration = 175 * time.Millisecond
const rowHoverRevealDelay = 120 * time.Millisecond
const rowHoverFadeDuration = 120 * time.Millisecond

func rowHoverReveal(c *ui.Context, row ui.Element, hovered bool) bool {
	st := ui.Local(row, "hover-dwell", func() struct{ entered time.Time } {
		return struct{ entered time.Time }{}
	})
	if !hovered {
		st.entered = time.Time{}
	}
	if row.FocusVisible() {
		return true
	}
	if !hovered {
		return false
	}
	now := c.Now()
	if st.entered.IsZero() {
		st.entered = now
	}
	if wait := rowHoverRevealDelay - now.Sub(st.entered); wait > 0 {
		c.After(wait)
		return false
	}
	return true
}

type scrollHoverState struct {
	lastY        float32
	hasY         bool
	quietUntil   time.Time
	frozen       bool
	freezeX      float32
	freezeY      float32
	hasFreezePos bool
}

// scrollHoverAllowed keeps stationary pointers from lighting up passing rows.
// Call it after TrackScroll and before building the rows.
func scrollHoverAllowed(c *ui.Context, container ui.Element, scrollY float32) bool {
	st := ui.Local(container, "scroll-quiet", func() scrollHoverState { return scrollHoverState{} })
	dy := scrollY - st.lastY
	moving := st.hasY && (dy > 0.5 || dy < -0.5)
	st.lastY, st.hasY = scrollY, true
	if !moving && !st.frozen {
		return true
	}

	now := c.Now()
	if !moving && !now.Before(st.quietUntil) {
		st.frozen = false
		return true
	}
	x, y, over := container.PointerPosition()
	if moving {
		st.frozen = true
		st.freezeX, st.freezeY, st.hasFreezePos = x, y, over
		st.quietUntil = now.Add(scrollHoverQuiet)
	} else if over {
		dx, dy := x-st.freezeX, y-st.freezeY
		if !st.hasFreezePos || dx*dx+dy*dy > 2.5*2.5 {
			st.frozen = false
			return true
		}
	}
	if over {
		c.After(st.quietUntil.Sub(now))
	}
	return false
}

func quietRowBackground(row ui.Element, p palette, playing, hovered bool) ui.Color {
	engaged := row.Pressed() || row.FocusVisible()
	bg := ui.Transparent
	switch {
	case playing && engaged:
		bg = radixGreen(p.dark, 5)
	case playing && hovered:
		bg = radixGreen(p.dark, 4)
	case playing:
		bg = radixGreen(p.dark, 3)
	case engaged:
		bg = p.hover
	case hovered:
		bg = quietHoverTint(p)
	}
	return row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})
}

func quietHoverTint(p palette) ui.Color {
	if p.hover.A > 0 && p.hover.A < 255 {
		return p.hover.Alpha(0.65)
	}
	return p.hover.Alpha(0.52)
}

type hoverGlideTarget struct {
	active, anchor bool
	rect, clip     ui.Rect
	hasClip        bool
}

func (t *hoverGlideTarget) row(row ui.Element, highlighted, hovered bool) {
	if !hovered && (t.active || t.anchor || !row.FocusVisible()) {
		return
	}
	if r := row.LayoutBounds(); r.W > 0 && r.H > 0 {
		*t = hoverGlideTarget{active: !highlighted, anchor: highlighted, rect: r}
	}
}

// background keeps each row's own selection and engaged feedback. A nil
// target lets a grid item keep its individual hover instead.
func (t *hoverGlideTarget) background(row ui.Element, p palette, playing, hovered bool) {
	if t != nil {
		t.row(row, playing, hovered)
		hovered = false
	}
	row.Background(quietRowBackground(row, p, playing, hovered))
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

// hoverGlide gives this build its own target. Virtual list rows write it
// during layout, so Draw reads it at paint time along with ordinary rows'
// targets. Only the animation state survives the next build.
func hoverGlide(c *ui.Context, container ui.Element, fill ui.Color, radius float32, duration time.Duration, top, bottom float32) *hoverGlideTarget {
	st := ui.Local(container, "hover-glide", func() hoverGlideState { return hoverGlideState{} })
	target := &hoverGlideTarget{}
	bounds := container.LayoutBounds()
	reduceMotion := c.Preferences().ReduceMotion
	container.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		dt := min(0.25, max(0, now.Sub(st.lastPaint).Seconds()))
		if st.lastPaint.IsZero() {
			dt = 0
		}
		st.lastPaint = now

		moveDt := dt
		if target.active || target.anchor {
			rect := target.rect
			rect.X -= bounds.X
			rect.Y -= bounds.Y
			if !st.shown || target.anchor || reduceMotion || math.Abs(float64(rect.Y-st.pos.Y)) > 4.5*float64(rect.H) {
				st.pos, st.from, st.to = rect, rect, rect
			} else if rect != st.to {
				st.from, st.to, st.elapsed = st.pos, rect, 0
				moveDt = 0
			}
			st.shown = true
			st.clip, st.hasClip = target.clip, target.hasClip
			st.clip.X -= bounds.X
			st.clip.Y -= bounds.Y
		}

		wantAlpha := float32(0)
		if target.active {
			wantAlpha = 1
		}
		fadeDt := dt
		if wantAlpha != st.goal {
			st.goal = wantAlpha
			fadeDt = min(dt, 1.0/120)
		}
		if target.anchor || reduceMotion {
			st.alpha = wantAlpha
		} else {
			st.alpha = wantAlpha + (st.alpha-wantAlpha)*float32(math.Exp(-45*fadeDt))
		}
		if math.Abs(float64(st.alpha-wantAlpha)) <= 0.005 {
			st.alpha = wantAlpha
		}
		if st.alpha == 0 && !target.active {
			st.shown = target.anchor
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
			p.AnimationFrame()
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
