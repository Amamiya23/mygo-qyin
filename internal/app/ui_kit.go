package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        style.Color // the content's background
	sidebar   style.Color // under the sidebar where no material shows
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	onAccent  style.Color
	cardShade style.Color
	glass     bool // marks the playing row in frosted white rather than green, over a cover's backdrop
}

func paletteFor(t *ui.Theme) palette {
	shade := radixBlack(3)
	if t.Dark {
		shade = radixBlack(7)
	}
	return palette{
		dark:      t.Dark,
		bg:        radixSage(t.Dark, 1),
		sidebar:   radixSage(t.Dark, 2),
		text:      radixSage(t.Dark, 12),
		muted:     radixSage(t.Dark, 11),
		faint:     radixSage(t.Dark, 11),
		hairline:  radixSage(t.Dark, 6),
		hover:     radixSage(t.Dark, 3),
		press:     radixSage(t.Dark, 5),
		accent:    radixGreen(t.Dark, 9),
		onAccent:  radixPaper,
		cardShade: shade,
	}
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(icon *ui.SVG, size float32, color style.Color, label string, surface ...buttonSurface) ui.Element {
	b := roundButton(size, color, label, surface...)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(playing bool, size float32, color style.Color, surface ...buttonSurface) ui.Element {
	return playButtonFor(func() bool { return playing }, size, color, surface...)
}

func playButtonFor(playing func() bool, size float32, color style.Color, surface ...buttonSurface) ui.Element {
	b := roundButton(size, color, "播放/暂停", surface...)
	b.Children(func() { playPauseState(playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(_ ui.Element, playing bool, size float32) {
	playPauseState(func() bool { return playing }, size)
}

func playPauseState(playing func() bool, size float32) {
	v := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		for i, icon := range []*ui.SVG{iconPlay, iconPause} {
			shown := func() float32 {
				value := min(max(v.Get(), 0), 1)
				if i == 0 {
					return 1 - value
				}
				return value
			}
			ui.Icon(icon).Style(style.Position(style.Absolute), style.Top(0), style.Left(0),
				style.Width(size), style.Height(size), ui.LiveOpacity(shown),
				style.Scale(func() float32 { return 0.4 + 0.6*shown() }))
		}
	})
}

// buttonSurface keeps media controls legible over artwork, independently
// of the appearance of the pages underneath them.
type buttonSurface uint8

const (
	mediaSurface buttonSurface = iota + 1
	playerSurface
	playerSelectedSurface
)

// mediaFeedback gives controls a translucent hover and press over artwork.
// Brightening alpha preserves the hue of liked hearts and active modes.
func mediaFeedback(b ui.Element, color style.Color) ui.Element {
	return buttonFeedback(b, color, color.Alpha(1), radixWhite(2), radixWhite(3), 0.94, false)
}

// playerFeedback layers neutral gray over the frosted bar so its underlying
// tint stays visible. Playback state colors stay on their icons.
func playerFeedback(b ui.Element, color style.Color, surface buttonSurface) ui.Element {
	c := ui.Current()
	dark := c.Theme().Dark
	hoverFill, pressFill := radixInk.Alpha(0.07), radixInk.Alpha(0.11)
	if dark {
		hoverFill, pressFill = radixWhite(2), radixWhite(3)
	}
	strong := color.Alpha(1)
	if strong == radixSage(dark, 11) {
		strong = radixSage(dark, 12)
	}
	return buttonFeedback(b, color, strong, hoverFill, pressFill, 0.97, surface == playerSelectedSurface)
}

func buttonFeedback(b ui.Element, color, strong, hoverFill, pressFill style.Color, scale float32, selected bool) ui.Element {
	hover := style.Of(style.Background(hoverFill), style.TextColor(strong))
	resting := style.Of(style.Background(style.Transparent), style.TextColor(color))
	if selected {
		resting = hover
	}
	return b.Style(resting,
		style.Hover(hover), style.FocusVisible(hover),
		style.Pressed(style.Background(pressFill), style.TextColor(strong), style.Scale(scale)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true, Pose: true}))
}

// roundButton is the button of iconButton, without its icon.
func roundButton(size float32, color style.Color, label string, surface ...buttonSurface) ui.Element {
	c := ui.Current()
	b := ui.ButtonBase().Style(style.Width(size+16), style.Height(size+16)).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.TextColor(color)).Label(label)
	if len(surface) > 0 {
		switch surface[0] {
		case mediaSurface:
			return mediaFeedback(b, color)
		case playerSurface, playerSelectedSurface:
			b.Style(style.Width(max(32, size+16)), style.Height(max(32, size+16))).Tooltip(label)
			return playerFeedback(b, color, surface[0])
		}
	}
	return b.Style(style.Background(style.Transparent),
		style.Dynamic(func() style.Attr { return style.Hover(style.Background(radixSage(c.Theme().Dark, 3))) }),
		style.Pressed(style.Scale(0.88)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}))
}

// pillButton is a rounded button with an icon and a label.
func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	dark := ui.Current().Theme().Dark
	hover := bg.Mix(radixSage(dark, 5), 0.2)
	if bg == radixGreen(dark, 9) {
		hover = radixGreen(dark, 10)
	}
	b := ui.ButtonBase().Style(style.Height(36), style.Padding(0, 18, 0, 18), style.Gap(8), style.Radius(999), style.Align(style.Center),
		style.TextColor(fg), style.Background(bg), style.Hover(style.Background(hover)), style.Pressed(style.Scale(0.96)),
		ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}))
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	p := a.pal
	bmp := ui.NewMemo(func() *ui.Bitmap {
		a.artRevision()
		return bitmap(a.art.get(qqmusic.Sized(url, px), artCover))
	})
	in := ui.AnimateTo(func() float32 {
		if bmp.Get() == nil {
			return 0
		}
		return 1
	}, artFade)
	box := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius),
		style.Align(style.Center), style.Justify(style.Center),
		style.Background(func() style.Color { return p.hover.Alpha(1 - in.Get()) }))
	box.Children(func() {
		ui.Icon(iconNote).Style(style.Width(size*0.3), style.Height(size*0.3), style.TextColor(p.faint),
			ui.LiveOpacity(func() float32 { return 1 - in.Get() }))
		ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Radius(radius), ui.LiveOpacity(in))
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(_ ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return 0
	}
	return 1
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	if in < 1 {
		img.Style(ui.LiveOpacity(in))
	}
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

var segmentMotion = ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}}

// segmented places equal-width controls over a sliding selection capsule.
func segmented(selected *int, changed func(), labels ...string) {
	segmentedWithPosition(selected, changed, nil, labels...)
}

func segmentedWithPosition(selected *int, changed func(), position *ui.Animated, labels ...string) {
	t := ui.Current().Theme()
	const height, inset, radius = 28, 2, 6
	width := float32(0)
	for _, l := range labels {
		width = max(width, ui.ShapeText(l, style.FontSize(13), 0).Width+26)
	}
	track, capsule, divider := radixSage(t.Dark, 3), radixSage(t.Dark, 1), radixSage(t.Dark, 6)
	if t.Dark {
		capsule = radixSage(true, 5)
	}
	choice := ui.NewSignal(*selected)
	parts := ui.SegmentedBase(choice)
	if position == nil {
		position = ui.AnimateTo(func() float32 { return float32(choice.Get()) }, segmentMotion)
	}
	n := len(labels)
	dark := t.Dark
	parts.Group.Style(style.Height(height), style.Padding(inset), style.Radius(radius), style.Background(track)).Draw(func(p *ui.Painter, r ui.Rect) {
		at := position.Peek()
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - at; d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			p.Shadow(pill, radius-1, 0, 0.5, 1, 0, radixBlack(4))
			p.Shadow(pill, radius-1, 0, 1, 3, 0, radixBlack(1))
		}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for i, l := range labels {
			seg := parts.Segment().Style(style.Width(width), style.Height(height-2*inset),
				style.Align(style.Center), style.Justify(style.Center), style.Radius(radius-1),
				style.Dynamic(func() style.Attr {
					if choice.Get() != i {
						return style.Pressed(style.Background(divider))
					}
					return style.Attr{}
				}))
			seg.Children(func() {
				ui.Text(l).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
		}
	})
	ui.Effect(func() {
		position.Get()
		parts.Group.Repaint()
	})
	ui.Watch(choice.Get, func(value, _ int) {
		if value != *selected {
			*selected = value
			changed()
		}
	})
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(pg *paged, next func()) {
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		ui.Dynamic(func() {
			a.viewRevision()
			switch {
			case pg.loading:
				ui.Text("正在加载…").Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			case pg.err != "":
				ui.Text(pg.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
				ui.Button("重试").Key("retry").OnClick(a.action(next))
			}
		})
	})
	visible := foot.InView(ui.InViewOptions{})
	ui.Watch(visible.Get, func(in, _ bool) {
		if in && pg.more && !pg.loading && pg.err == "" {
			next()
			a.refreshView()
		}
	})
}
