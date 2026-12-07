package app

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	v float64
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
	level  barState
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func (a *app) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color) ui.Element {
	c := ui.Current()
	pl := a.pl
	value := ui.NewSignal(pl.Position().Seconds())
	dragging, hover := ui.NewSignal(false), ui.NewSignal(false)
	s := ui.SliderBase(value, 0, func() float64 {
		a.viewRevision()
		return max(1, pl.Duration().Seconds())
	}).Style(style.Height(height), style.Cursor(style.CursorPointer)).FocusRing(false).Label("播放进度")
	seek := func() { pl.Seek(secs(min(value.Peek(), max(0, pl.Duration().Seconds()-1)))) }
	s.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				st.active, st.held = true, true
				dragging.Set(true)
			}
		case ui.PointerRelease:
			if dragging.Peek() {
				st.active, st.held = false, false
				dragging.Set(false)
				seek()
			}
		case ui.PointerCancel:
			st.active, st.held = false, false
			dragging.Set(false)
			st.v = pl.Position().Seconds()
			value.Set(st.v)
		}
	})
	s.OnChange(func() {
		st.v = value.Peek()
		if !dragging.Peek() {
			seek()
		}
	}).OnHover(hover.Set)
	ui.OnCleanup(func() { st.active, st.held = false, false })
	effect := ui.NewMemo(func() string {
		a.viewRevision()
		return a.settings.progressEffect()
	})
	hot := func() bool { return hover.Get() || dragging.Get() || s.FocusVisible() }
	thickness := ui.AnimateTo(func() float32 { return 4 + 2*b2f(hot()) }, ui.Snappy)
	headSize := ui.AnimateTo(func() float32 {
		if hot() {
			return 1
		}
		return 2.0 / 3 * b2f(effect.Get() == progressSquiggly)
	}, ui.Snappy)
	wave := ui.NewAnimated(0, ui.Animation{})
	ui.Watch(func() bool {
		a.viewRevision()
		return effect.Get() == progressSquiggly && pl.Playing() && !pl.Loading() && !c.Preferences().ReduceMotion
	}, func(playing, _ bool) {
		if playing {
			wave.Animate(1, ui.Animation{Duration: 800 * time.Millisecond, Delay: 60 * time.Millisecond})
		} else {
			wave.Animate(0, ui.Animation{Duration: 550 * time.Millisecond})
		}
	})
	smokeLevel := ui.AnimateTo(func() float32 {
		a.viewRevision()
		return b2f(smoke.A > 0 && effect.Get() == progressSmoke && pl.Playing() && !pl.Loading() && !dragging.Get())
	}, ui.Animation{Duration: 600 * time.Millisecond})
	position := a.playbackPosition()
	type playhead struct {
		seconds  float64
		dragging bool
	}
	ui.Watch(func() playhead {
		position.Get()
		a.viewRevision()
		return playhead{pl.Position().Seconds(), dragging.Get()}
	}, func(head, _ playhead) {
		if !head.dragging {
			value.Set(head.seconds)
		}
	})
	ui.Effect(func() {
		a.viewRevision()
		value.Get()
		effect.Get()
		thickness.Get()
		headSize.Get()
		wave.Get()
		smokeLevel.Get()
		s.Repaint()
	})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		dur := pl.Duration().Seconds()
		at := value.Peek()
		if !dragging.Peek() {
			at = pl.Position().Seconds()
		}
		thick, knob := thickness.Peek(), headSize.Peek()
		waveHeight, smoking := wave.Peek(), smokeLevel.Peek()
		wavy := effect.Peek() == progressSquiggly
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		if wavy {
			drawSquiggly(p, r, head, thick, waveHeight, track, fill)
		} else {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			// What has downloaded, a shade lighter.
			if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
				p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
			}
			played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
			if smoking > 0.01 {
				// A streak of light, brightest at the head.
				p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
					From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
				lv, live := pl.Levels()
				st.level.step(p.Now(), lv, live)
				bass := st.level.group(0, 6)
				drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
				// The glow of the head, swelling with the bass, and its core.
				glow := 9 + 8*bass
				p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
				core := thick * (1 + 0.25*bass)
				p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smoking), core/2)
			} else {
				p.Fill(played, fill, thick/2)
			}
		}
		if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, radixInk.Alpha(0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case wavy && waveHeight > 0.01 && frac > 0:
			p.RepaintAfter(time.Second / 30)
		case smoking > 0.01 && (pl.Playing() || smoking < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.RepaintAfter(time.Second / 30)
		case pl.Playing() && !st.active && dur > 0 && !c.Preferences().ReduceMotion:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color style.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// tickTimes redraws the view as the next second of the track begins, for
// the times shown.
func (a *app) playbackPosition() *ui.Signal[time.Duration] {
	c := ui.Current()
	position := ui.NewSignal(a.pl.Position())
	var cancel func()
	var tick func()
	tick = func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		pos := a.pl.Position()
		position.Set(pos)
		if a.pl.Playing() && a.pl.Ready() {
			delay := time.Second - pos%time.Second + 10*time.Millisecond
			cancel = c.After(delay, tick)
		}
	}
	ui.Effect(func() { a.viewRevision(); tick() })
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return position
}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. The wheel over the speaker turns it up and down
// without opening it.
func (a *app) volumeButton(color style.Color) {
	open := ui.NewSignal(a.volumeOpen)
	ui.Watch(open.Get, func(now, _ bool) { a.volumeOpen = now })
	b := roundButton(16, color, "音量", playerSurface)
	b.Children(func() {
		ui.Icon(func() *ui.SVG { a.viewRevision(); return volumeIcon(a.volume) }).
			Style(style.Width(16), style.Height(16))
	})
	b.OnClick(func() { open.Set(!open.Peek()) }).OnScroll(a.scrollVolume)
	pop := popoverColors(a.pal.dark)
	const arrow = 7
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panel.Style(style.Width(52), style.Padding(11, 0, 12, 0), style.Radius(12),
			style.Background(pop.fill), style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: radixInk.Alpha(0.2)}),
			style.Align(style.Center), style.Gap(8)).Label("音量")
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			// The arrow pointing at the speaker, its sides edged as the
			// panel is, over the panel's border.
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, pop.edge)
		})
		ui.Text(func() string { a.viewRevision(); return strconv.Itoa(int(a.volume*100+0.5)) + "%" }).
			Style(style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(a.pal.muted))
		a.nativeVolumeSlider(pop)
	}, ui.Placement{Side: ui.SideTop, Align: style.Center, Offset: arrow + 3})
}

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob style.Color
}

func popoverColors(dark bool) popover {
	return popover{fill: radixSage(dark, 2), edge: radixSage(dark, 6), track: radixSage(dark, 5), knob: radixPaper}
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider(pop popover) {
	const knob, track = 20, 4
	value := a.volumeValue()
	s := ui.SliderBase(value, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).Key("volume").
		Style(style.Width(knob+8), style.Height(124), style.Padding(knob/2, 0, knob/2, 0)).
		AutoFocus().FocusRing(false).Label("音量")
	pressed := ui.NewSignal(false)
	s.OnChange(func() { a.setVolume(value.Peek()) }).OnScroll(a.scrollVolume).OnPress(pressed.Set)
	ui.Effect(func() { value.Get(); pressed.Get(); s.Repaint() })
	accent := a.pal.accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*float32(value.Peek())
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, radixInk.Alpha(0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, radixInk.Alpha(0.12))
		fill := pop.knob
		if pressed.Peek() {
			fill = fill.Mix(radixInk, 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, radixInk.Alpha(0.08), 0.5, knob/2)
	})
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(ev ui.ScrollEvent) bool {
	if ev.DY == 0 {
		return false
	}
	delta := -float64(ev.DY) / 400
	if !ev.Precise {
		// Wheel distances reflect the platform and system scroll settings;
		// use a small volume step rather than a fraction of that distance.
		delta = math.Copysign(0.05, delta)
	}
	a.setVolume(min(1, max(0, a.volume+delta)))
	return true
}

func (a *app) setVolume(value float64) {
	a.volume = value
	a.pl.SetVolume(value)
	a.refreshView()
}

func (a *app) volumeValue() *ui.Signal[float64] {
	v := ui.NewSignal(a.volume)
	ui.Watch(func() float64 { a.viewRevision(); return a.volume }, func(volume, _ float64) { v.Set(volume) })
	return v
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

// muteButton is the speaker, which mutes and unmutes.
func (a *app) muteButton(color style.Color, surface ...buttonSurface) {
	b := roundButton(16, color, "静音", surface...)
	b.Children(func() {
		ui.Icon(func() *ui.SVG {
			a.viewRevision()
			if a.volume == 0 {
				return iconMute
			}
			return iconVolume
		}).Style(style.Width(16), style.Height(16))
	})
	b.OnClick(func() {
		if a.volume > 0 {
			a.mutedFrom = a.volume
			a.setVolume(0)
		} else {
			a.setVolume(max(a.mutedFrom, 0.5))
		}
	})
}

// volumeSlider is a slim slider with the speaker before it, which mutes.
func (a *app) volumeSlider(color, track style.Color, width float32, surface ...buttonSurface) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		a.muteButton(color, surface...)
		value := a.volumeValue()
		s := ui.SliderBase(value, 0, 1).Key("volume").Style(style.Width(width), style.Height(16), style.Cursor(style.CursorPointer)).FocusRing(false).Label("音量")
		hover, pressed := ui.NewSignal(false), ui.NewSignal(false)
		s.OnChange(func() { a.setVolume(value.Peek()) }).OnHover(hover.Set).OnPress(pressed.Set)
		motion := ui.Animation{Duration: 140 * time.Millisecond}
		hot := ui.AnimateTo(func() float32 { return b2f(hover.Get() || pressed.Get() || s.FocusVisible()) }, motion)
		ui.Effect(func() { value.Get(); hot.Get(); s.Repaint() })
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			knob, v := hot.Peek(), float32(value.Peek())
			thick, fill := 4+knob, color.Mix(color.Alpha(1), knob)
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}, fill, thick/2)
			if knob > 0.01 {
				k := 10 * knob
				x := r.X + r.W*v
				p.Fill(ui.Rect{X: x - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
			}
		})
	})
}

// transport is the row of controls: shuffle, previous, play, next, repeat.
func (a *app) transport(color, dim, on style.Color, size float32, surface ...buttonSurface) {
	pl := a.pl
	showDot := len(surface) > 0 && surface[0] == mediaSurface
	ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		mode := func(label string, icon func() *ui.SVG, active func() bool, click func()) {
			iconSize := size * 0.62
			b := roundButton(iconSize, dim, label, surface...).OnClick(click)
			b.Children(func() {
				ui.Icon(icon).Style(style.Width(iconSize), style.Height(iconSize), style.Dynamic(func() style.Attr {
					if active() {
						return style.TextColor(on)
					}
					return style.Attr{}
				}))
			})
			if showDot {
				drawActiveDot(b, active, on, size)
			}
		}
		mode("随机播放", func() *ui.SVG { a.viewRevision(); return iconShuffle }, func() bool {
			a.viewRevision()
			return pl.Shuffle()
		}, pl.ToggleShuffle)
		iconButton(iconPrev, size*0.85, color, "上一首", surface...).OnClick(pl.Prev)
		play := roundButton(size*1.25, color, "播放/暂停", surface...).OnClick(pl.TogglePlay)
		play.Children(func() {
			playPauseState(func() bool { a.viewRevision(); return pl.Playing() }, size*1.25)
		})
		iconButton(iconNext, size*0.85, color, "下一首", surface...).OnClick(pl.Next)
		mode("循环", func() *ui.SVG {
			a.viewRevision()
			if pl.Repeat() == player.RepeatOne {
				return iconRepeat1
			}
			return iconRepeat
		}, func() bool { a.viewRevision(); return pl.Repeat() != player.RepeatOff }, pl.CycleRepeat)
	})
}

// drawActiveDot marks an active media mode button with a small dot beneath its
// icon so the state stays legible over low-saturation or monochrome backdrops.
func drawActiveDot(b ui.Element, active func() bool, color style.Color, size float32) {
	fade := ui.AnimateTo(func() float32 { return b2f(active()) }, ui.Animation{Duration: 160 * time.Millisecond, NonMotion: true})
	ui.Effect(func() { fade.Get(); b.Repaint() })
	dot := min(float32(4), max(float32(3), size*0.14))
	b.DrawOver(func(p *ui.Painter, r ui.Rect) {
		shown := fade.Peek()
		if shown <= 0.01 {
			return
		}
		rad := dot * 0.5 * (0.5 + 0.5*shown)
		cx := r.X + r.W/2
		cy := r.Y + r.H - dot*0.5 - 1.5
		p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, color.Alpha(shown), rad)
	})
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.
func (a *app) playerBar() {
	p := a.pal
	pl := a.pl
	position := a.playbackPosition()
	ui.Effect(func() {
		a.viewRevision()
		tr := pl.Current()
		if a.picked.id != 0 && (tr == nil || tr.ID != a.picked.id || pl.Playing()) {
			a.picked = pickedUp{}
		}
	})
	// Over the foot of the page: while content is under it, its edge frosts
	// it, with a hairline along the top.
	edge := ui.Box().Key("bottom-edge").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight)).
		Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
	edge.Style(ui.LiveOpacity(edgeShown(a.bottomEdge)))
	// The controls keep the middle, between sides that share what is left:
	// narrower, the middle gives up to 140 DIPs, and what plays keeps room
	// for its cover, some of its title and its heart.
	controls := float32(2*32 + 4) // queue and the speaker
	if supportsDesktopLyrics() {
		controls += 32 + 4
	}
	ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight), style.Padding(0, 20, 0, 20), style.Gap(20), style.Align(style.Center)).Children(func() {
		// What plays.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(150)).Children(func() {
			ui.DynamicOn(func() *qqmusic.Track { a.viewRevision(); return pl.Current() }, func(tr *qqmusic.Track) {
				if tr == nil {
					ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
						ui.Box().Style(style.Width(48), style.Height(48), style.Radius(8), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(p.faint))
						})
						ui.Text("未在播放").Style(style.FontSize(13), style.TextColor(p.muted))
					})
					return
				}
				info := ui.ButtonBase().Key("info").Style(style.Gap(12), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).FocusRing(false).Label("打开正在播放")
				hover := ui.NewSignal(false)
				info.OnHover(hover.Set)
				reveal := ui.AnimateTo(func() float32 { return b2f(hover.Get() || info.FocusVisible()) }, ui.Animation{Duration: 160 * time.Millisecond})
				var cover ui.Element
				info.Children(func() {
					cover = ui.Box().Style(style.Width(48), style.Height(48), style.NoShrink(true),
						style.Y(func() float32 { return -reveal.Get() }),
						style.Invisible(func() bool { return a.npProgress() > 0 && !a.npStill }))
					cover.Children(func() {
						a.cover(tr.Album.PicURL, 120, 48, npFromRadius).Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.cardShade}))
						ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), ui.LiveOpacity(reveal), style.Background(radixBlack(5)), style.TextColor(radixPaper)).PassThrough(true).
							Children(func() {
								ui.Icon(iconDown).Style(style.Width(18), style.Height(18), style.Rotate(180), style.Y(func() float32 { return 3 * (1 - reveal.Get()) }))
							})
					})
					ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
						ui.Text(tr.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true))
						subtitle := ui.NewMemo(func() string {
							a.viewRevision()
							switch {
							case a.picked.id == tr.ID:
								return a.picked.heard
							case pl.Loading():
								return "正在缓冲…"
							default:
								return pl.Err()
							}
						})
						ui.DynamicOn(func() bool { return subtitle.Get() == "" }, func(artists bool) {
							if artists {
								a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12), style.SingleLine(true))
								return
							}
							ui.Text(subtitle).Style(style.FontSize(12), style.SingleLine(true), style.TextColor(func() style.Color {
								a.viewRevision()
								if pl.Err() != "" {
									return p.accent
								}
								return p.muted
							}))
						})
					})
				})
				info.OnClick(func() {
					a.npFrom = cover.LayoutBounds()
					a.nowPlaying = true
					a.refreshView()
				})
				a.likeButton(tr, 16, p.muted, playerSurface).Style(style.Margin(0, 0, 0, 4), style.NoShrink(true))
			})
		})

		// Controls over the progress.
		ui.Column().Style(style.Width(440), style.Shrink(1), style.MinWidth(300), style.Gap(0), style.Align(style.Stretch)).Children(func() {
			a.transport(p.text, p.muted, p.accent, 18, playerSurface)
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(-4, 0, 0, 0)).Children(func() {
				ui.Text(func() string { return clock(position.Get()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34), style.TextAlign(style.End))
				a.scrubber(&a.barScrub, p.press, p.text.Alpha(0.75), 14, p.accent).Style(style.Grow(1))
				ui.Text(func() string { a.viewRevision(); return clock(pl.Duration()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34))
			})
		})

		// Queue, volume and the switch for the selected external lyrics mode.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(controls), style.Justify(style.End), style.Align(style.Center), style.Gap(4)).Children(func() {
			a.queueButton()
			a.volumeButton(p.text.Alpha(0.75))
			if supportsDesktopLyrics() {
				ui.DynamicOn(func() [3]bool {
					a.viewRevision()
					return [3]bool{a.settings.lyricsMode() == lyricsTaskbar, a.settings.lyricsEnabled(), a.settings.DesktopLyricsLocked}
				}, func([3]bool) { a.externalLyricsPlayerButton(p) })
			}
		})
	})
}

// Centered lyric lines identify the floating caption window. Open corners
// leave it free to move; closing the same frame marks its fixed position.
const desktopLyricsGlyph = `<path d="M7 10h10M9 14h6"/>`

var (
	iconDesktopLyrics       = strokeIcon(desktopLyricsGlyph + `<path d="M8 4H6a3 3 0 0 0-3 3v2M16 4h2a3 3 0 0 1 3 3v2M21 15v2a3 3 0 0 1-3 3h-2M8 20H6a3 3 0 0 1-3-3v-2"/>`)
	iconDesktopLyricsLocked = strokeIcon(desktopLyricsGlyph + `<rect x="3" y="4" width="18" height="16" rx="3"/>`)
	iconTaskbarLyrics       = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 14h18M7 17h10"/>`)
)

func (a *app) externalLyricsPlayerButton(p palette) {
	mode := a.settings.lyricsMode()
	label, icon := "桌面歌词", iconDesktopLyrics
	if mode == lyricsTaskbar {
		label, icon = "任务栏歌词", iconTaskbarLyrics
	}
	color, hint := p.muted, "开启"+label
	if a.settings.lyricsEnabled() {
		color, hint = p.accent, "关闭"+label
		if mode == lyricsDesktop {
			hint += " · 右键锁定"
			if a.settings.DesktopLyricsLocked {
				hint, icon = "关闭桌面歌词 · 右键解锁", iconDesktopLyricsLocked
			}
		}
	}
	button := iconButton(icon, 18, color, label, playerSurface).Style(style.Width(32), style.Height(32)).Tooltip(hint)
	button.OnClick(func() { a.setLyricsEnabled(!a.settings.lyricsEnabled()) })
	button.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerRelease && ev.Button == 1 && mode == lyricsDesktop && a.settings.DesktopLyrics {
			a.setDesktopLyricsLocked(!a.settings.DesktopLyricsLocked)
		}
	})
}
