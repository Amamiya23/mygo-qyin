package app

import (
	"github.com/egoist/mygo/plugins/glass"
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
		Style(style.Padding(0, 9)).Label("歌词字号").Tooltip("歌词字号")
	npToolButton(b, open.Get)
	b.Children(func() { ui.Text("Aa").Style(style.FontSize(13), style.FontWeight(600), style.LetterSpacing(-0.2)) })
	b.OnClick(func() { open.Set(!open.Peek()) })
	ui.PopoverBase(b, open, func(panel ui.Element) {
		value := ui.NewSignal(a.settings.lyricsFontSize())
		panel.Key("lyrics-size-popover").Style(style.Enter(style.Y(-6), style.Scale(0.96), style.Opacity(0)), npPopoverMotion())
		ui.Column().Style(style.Width(252), style.Padding(16, 16, 12, 16), style.Gap(12), npGlassSurfaceAttrs(),
			style.Exit(style.Y(-4), style.Scale(0.97), style.Opacity(0)), npPopoverMotion()).
			Material(glass.Blur{Radius: 28}).Children(func() {
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Text("歌词字号").Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(white.Alpha(0.92)), style.Grow(1))
				ui.Textf("%.0f", value).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"),
					style.TextColor(white.Alpha(0.78)), style.Background(white.Alpha(0.09)), style.Padding(2, 8), style.Radius(999))
			})
			ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
				ui.Text("A").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(white.Alpha(0.42)))
				a.lyricsSizeSlider(value)
				ui.Text("A").Style(style.FontSize(16), style.FontWeight(600), style.TextColor(white.Alpha(0.76)))
			})
			ui.Box().Style(style.Height(0.5), style.Background(white.Alpha(0.08)))
			reset := ui.ButtonBase().Key("reset").Style(style.Padding(5, 9), style.Margin(0, 0, 0, -9),
				style.AlignSelf(style.Start), style.Radius(8)).FocusRing(false).Label("恢复默认字号")
			buttonFeedback(reset, white.Alpha(0.68), white, white.Alpha(0.09), white.Alpha(0.15), 0.96, false)
			reset.Children(func() { ui.Text("恢复默认").Style(style.FontSize(12), style.FontWeight(500)) })
			reset.OnClick(func() {
				value.Set(lyricsFontSizeDefault)
				a.settings.LyricsFontSize = lyricsFontSizeDefault
				a.lyricsSizeChanged(true)
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 10})
}

func (a *app) lyricsSizeSlider(value *ui.Signal[float64]) {
	const knob, track = float32(15), float32(4)
	s := ui.SliderBase(value, lyricsFontSizeMin, lyricsFontSizeMax, ui.SliderOptions{Step: 1}).Key("size").
		Style(style.Grow(1), style.Height(28), style.Padding(0, knob/2), style.Cursor(style.CursorPointer)).FocusRing(false).AutoFocus().Label("调整歌词字号")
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
		fill := white.Alpha(0.86)
		if hover.Peek() || pressed.Peek() {
			fill = white
		}
		left, width := r.X+knob/2, r.W-knob
		x, y := left+width*fraction, r.Y+r.H/2
		p.Fill(ui.Rect{X: left, Y: y - track/2, W: width, H: track}, white.Alpha(0.16), track/2)
		defFrac := float32((lyricsFontSizeDefault - lyricsFontSizeMin) / (lyricsFontSizeMax - lyricsFontSizeMin))
		defX := left + width*defFrac
		p.Fill(ui.Rect{X: defX - 1.5, Y: y - 1.5, W: 3, H: 3}, white.Alpha(0.35), 1.5)
		p.Fill(ui.Rect{X: left, Y: y - track/2, W: x - left, H: track}, fill, track/2)
		if hover.Peek() || pressed.Peek() || s.FocusVisible() {
			halo := knob + 6
			p.Fill(ui.Rect{X: x - halo/2, Y: y - halo/2, W: halo, H: halo}, white.Alpha(0.16), halo/2)
		}
		p.Fill(ui.Rect{X: x - knob/2, Y: y - knob/2, W: knob, H: knob}, white, knob/2)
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
