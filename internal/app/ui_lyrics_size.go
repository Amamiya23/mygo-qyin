package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	lyricsFontSizeDefault = 30
	lyricsFontSizeMin     = 18
	lyricsFontSizeMax     = 60
)

func (s settings) lyricsFontSize() float64 {
	if s.LyricsFontSize <= 0 {
		return lyricsFontSizeDefault
	}
	return min(lyricsFontSizeMax, max(lyricsFontSizeMin, s.LyricsFontSize))
}

// lyricsSizeButton keeps reading preferences beside the lyrics, with the song
// itself as the preview and no separate confirmation step.
func (a *app) lyricsSizeButton() {
	open := ui.NewSignal(a.lyricsSizeOpen)
	ui.Watch(func() bool {
		a.viewRevision()
		return a.nowPlaying && a.lyricsSizeOpen
	}, func(show, _ bool) { open.Set(show) })
	ui.Watch(open.Get, func(now, _ bool) {
		a.lyricsSizeOpen = now
		if !now && a.lyricsSizeDirty {
			a.lyricsSizeChanged(true)
		}
		a.refreshView()
	})
	ui.OnCleanup(func() {
		if a.lyricsSizeDirty {
			a.lyricsSizeDirty = false
			a.settings.save()
		}
	})
	b := ui.ButtonBase().Key("lyrics-size-button").Ref(&a.lyricsSizeTrigger).
		Style(style.Width(36), style.Height(npTabsHeight), style.NoShrink(true), style.Align(style.Center),
			style.Justify(style.Center), style.Radius(999)).Label("歌词字号").Tooltip("歌词字号")
	mediaFeedback(b, radixWhite(8))
	b.Style(style.When(open.Get, style.Background(radixWhite(3)), style.TextColor(radixPaper)))
	b.Children(func() { ui.Text("Aa").Style(style.FontSize(15), style.FontWeight(600)) })
	b.OnClick(func() { open.Set(!open.Peek()) })
	ui.PopoverBase(b, open, func(panel ui.Element) {
		value := ui.NewSignal(a.settings.lyricsFontSize())
		panel.Key("lyrics-size-popover").Style(style.Width(240), style.Padding(16), style.Gap(12), style.Radius(12),
			style.Background(radixSage(true, 2)), style.BorderWidth(0.5), style.BorderColor(radixSage(true, 6)),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: radixBlack(6)}), style.TextColor(radixSage(true, 12)))
		ui.Row().Style(style.Align(style.Center)).Children(func() {
			ui.Text("歌词字号").Style(style.FontSize(13), style.FontWeight(600), style.Grow(1))
			ui.Textf("%.0f", value).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(radixSage(true, 11)))
		})
		a.lyricsSizeSlider(value)
		reset := ui.ButtonBase().Key("reset").Style(style.Padding(5, 8), style.Margin(0, -8, -5, 0),
			style.AlignSelf(style.Start), style.Radius(6)).Label("恢复默认字号")
		mediaFeedback(reset, radixSage(true, 11))
		reset.Children(func() { ui.Text("恢复默认").Style(style.FontSize(12)) })
		reset.OnClick(func() {
			value.Set(lyricsFontSizeDefault)
			a.settings.LyricsFontSize = lyricsFontSizeDefault
			a.lyricsSizeChanged(true)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 8})
}

func (a *app) lyricsSizeSlider(value *ui.Signal[float64]) {
	const knob, track = float32(16), float32(4)
	s := ui.SliderBase(value, lyricsFontSizeMin, lyricsFontSizeMax, ui.SliderOptions{Step: 1}).Key("size").
		Style(style.Height(28), style.Padding(0, knob/2), style.Cursor(style.CursorPointer)).AutoFocus().Label("调整歌词字号")
	pressed, hover := ui.NewSignal(false), ui.NewSignal(false)
	s.OnHover(hover.Set).OnPress(func(down bool) {
		pressed.Set(down)
		if !down && a.lyricsSizeDirty {
			a.lyricsSizeChanged(true)
		}
	}).OnChange(func() {
		a.settings.LyricsFontSize = value.Peek()
		a.lyricsSizeChanged(!pressed.Peek())
	})
	ui.Effect(func() { value.Get(); pressed.Get(); hover.Get(); s.Repaint() })
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		fraction := float32((value.Peek() - lyricsFontSizeMin) / (lyricsFontSizeMax - lyricsFontSizeMin))
		fill := radixGreen(true, 9)
		if hover.Peek() || pressed.Peek() {
			fill = radixGreen(true, 10)
		}
		left, width := r.X+knob/2, r.W-knob
		x, y := left+width*fraction, r.Y+r.H/2
		p.Fill(ui.Rect{X: left, Y: y - track/2, W: width, H: track}, radixSage(true, 6), track/2)
		p.Fill(ui.Rect{X: left, Y: y - track/2, W: x - left, H: track}, fill, track/2)
		p.Fill(ui.Rect{X: x - knob/2, Y: y - knob/2, W: knob, H: knob}, radixPaper, knob/2)
	})
}

func (a *app) lyricsSizeChanged(save bool) {
	a.lyricAt = -2
	if save {
		a.lyricsSizeDirty = false
		a.settings.save()
	} else {
		a.lyricsSizeDirty = true
	}
	a.refreshView()
}
