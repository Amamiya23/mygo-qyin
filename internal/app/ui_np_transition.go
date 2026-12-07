package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// npAtRest reports whether the last frame was all open without a pull,
// or all closed. The covered page can stop building only at rest.
func (a *app) npAtRest(open bool) bool {
	if open {
		return a.npT >= 1 && a.npShift == 0 && !a.npHeld
	}
	return a.npT <= 0
}

const npFromRadius = 8

// npFromRect is where the bar last laid out its cover, or where it would
// before the bar has been built, for a window opened on Now Playing.
func (a *app) npFromRect(w, h float32) ui.Rect {
	if a.npFrom.W > 0 {
		return a.npFrom
	}
	return ui.Rect{X: sidebarWidth + 21, Y: h - (playerBarHeight+48)/2, W: 48, H: 48}
}

// npMorph moves the cover from the bar to its place as the card opens.
func (a *app) npMorph(e ui.Element) ui.Element {
	c := ui.Current()
	size := e.Size()
	return e.Style(
		ui.LiveOpacity(func() float32 { return b2f(size.Get().Width > 0) }),
		style.Origin(0, 0),
		style.Pose(func() style.Transform {
			k := 1 - a.npProgress()
			if c.Preferences().ReduceMotion || k <= 0 || size.Get().Width <= 0 {
				return style.Transform{}
			}
			b := e.LayoutBounds()
			w := c.Size().Get()
			from := a.npFromRect(w.Width, w.Height)
			return style.Transform{
				Scale: lerp(1, from.W/b.W, k), X: (from.X - b.X) * k, Y: (from.Y - b.Y) * k,
				OriginX: style.Frac(0), OriginY: style.Frac(0),
			}
		}),
	)
}

// npBreathe blends the cover's resting scale into its flight.
func (a *app) npBreathe(e ui.Element, scale func() float32) {
	breath := ui.Spring(scale, ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25})
	e.Style(style.Scale(func() float32 { return lerp(1, breath.Get(), a.npProgress()) }))
}

// npRadius keeps the scaled cover's corners round as it meets the bar.
func (a *app) npRadius(c *ui.Context, r, size float32) float32 {
	t := a.npProgress()
	if t >= 1 || c.Preferences().ReduceMotion {
		return r
	}
	w := c.Size().Get()
	k := 1 - t
	s := lerp(1, a.npFromRect(w.Width, w.Height).W/size, k)
	return min(lerp(r, npFromRadius, k)/s, size/2)
}

// npRise brings controls in after the cover, in order.
func (a *app) npRise(e ui.Element, n int) ui.Element {
	c := ui.Current()
	from := 0.3 + 0.07*float32(n)
	progress := ui.NewMemo(func() float32 {
		if c.Preferences().ReduceMotion {
			return 1
		}
		return smoothstep(from, from+0.4, a.npProgress())
	})
	return e.Style(ui.LiveOpacity(progress.Get), style.Y(func() float32 { return 24 * (1 - progress.Get()) }))
}
