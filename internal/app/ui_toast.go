package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Bottom heights reserved above Now Playing's full-width control bars so
// toasts sit clear of both their progress scrubbers and transport buttons.
const (
	stageBarHeight = 96
	wallBarHeight  = 92
)

var toastFade = ui.Animation{Duration: 200 * time.Millisecond}

type toastStyle struct {
	fill, edge, text, muted, shadow s.Color
	action, actionHover             s.Color
	blur                            float32
}

func toastStyleFor(t *ui.Theme, npOpen bool) toastStyle {
	if npOpen {
		fg := radixSage(true, 12)
		return toastStyle{
			fill:        radixSage(true, 2).Alpha(0.84),
			edge:        radixWhite(3),
			text:        fg,
			muted:       radixSage(true, 11),
			shadow:      radixBlack(6),
			action:      t.Accent.Mix(fg, 0.3),
			actionHover: radixWhite(2),
			blur:        16,
		}
	}
	if t.Dark {
		fg := radixSage(true, 12)
		return toastStyle{
			fill:        radixSage(true, 2).Alpha(0.90),
			edge:        radixSage(true, 6),
			text:        fg,
			muted:       radixSage(true, 11),
			shadow:      radixBlack(6),
			action:      t.Accent.Mix(fg, 0.25),
			actionHover: radixSage(true, 4),
			blur:        14,
		}
	}
	return toastStyle{
		fill:        radixSage(false, 1).Alpha(0.92),
		edge:        radixSage(false, 6),
		text:        radixSage(false, 12),
		muted:       radixSage(false, 11),
		shadow:      radixInk.Alpha(0.14),
		action:      t.Accent,
		actionHover: radixSage(false, 3),
		blur:        14,
	}
}

// toastViewport places and styles the app's toasts using MyGo's
// ToastViewportBase so they stay clear of playback bars across pages without
// patching the framework or jumping during Now Playing transitions.
func (a *app) toastViewport() {
	c := ui.Current()
	open := func() bool { shown, _ := a.npState(); return shown }
	placeToastViewport(open, func() (float32, float32) {
		a.viewRevision()
		return a.toastInsets(open(), c.Theme().Space(6))
	})
}

func placeToastViewport(npOpen func() bool, insets func() (float32, float32)) {
	c := ui.Current()
	look := ui.NewMemo(func() toastStyle { return toastStyleFor(c.Theme(), npOpen()) })
	ui.ToastViewportBase(func(viewport ui.Element) {
		viewport.Style(s.Position(s.Absolute), s.Right(0), s.Align(s.Center), s.Gap(func() float32 { return c.Theme().Space(2) }),
			s.Left(func() float32 { left, _ := insets(); return left }),
			s.Bottom(func() float32 { _, bottom := insets(); return bottom }))
	}, func(ts ui.ToastParts) {
		radius, padY := float32(999), float32(9)
		if ts.Description != "" {
			radius, padY = 12, 10
		}
		ts.Root.Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(padY, 16), s.Radius(radius),
			s.MaxWidth(func() s.Length {
				left, _ := insets()
				return s.Px(max(0, c.Size().Get().Width-left-c.Theme().Space(12)))
			}),
			s.Background(func() s.Color { return look.Get().fill }), s.BorderWidth(0.5),
			s.BorderColor(func() s.Color { return look.Get().edge }), s.TextColor(func() s.Color { return look.Get().text }),
			s.Shadow(func() s.BoxShadow { return s.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: look.Get().shadow} }),
			s.Enter(s.Y(6), s.Opacity(0)), s.Exit(s.Opacity(0)),
			ui.Animate(&ui.Transition{Animation: toastFade, Position: true, Size: true, Colors: true, Shadow: true, Pose: true, Opacity: true}),
		).MaterialFunc(func() ui.Material { return glass.Blur{Radius: look.Get().blur} }).Children(func() {
			if ts.Description == "" {
				ui.Text(ts.Title).Style(s.FontSize(13), s.FontWeight(500))
			} else {
				ui.Column().Style(s.Shrink(1), s.Gap(2)).Children(func() {
					ui.Text(ts.Title).Style(s.FontSize(13), s.FontWeight(600))
					ui.Text(ts.Description).Style(s.FontSize(12), s.TextColor(func() s.Color { return look.Get().muted }))
				})
			}
			if ts.Action != "" {
				ts.ActionButton().Style(s.Padding(4, 10), s.Radius(999), s.FontSize(12.5), s.FontWeight(600),
					s.TextColor(func() s.Color { return look.Get().action }),
					s.Dynamic(func() s.Attr { return s.Hover(s.Background(look.Get().actionHover)) }),
				).Children(func() { ui.Text(ts.Action) })
			}
		})
	})
}

// toastInsets returns the left and bottom safe-area insets for the toast stack
// based on the explicit view state rather than build order.
func (a *app) toastInsets(npOpen bool, defaultBottom float32) (left, bottom float32) {
	if !npOpen {
		return sidebarWidth, playerBarHeight + pageGap
	}
	switch a.npPane {
	case paneStage:
		return 0, stageBarHeight + pageGap
	case paneWall:
		return 0, wallBarHeight + pageGap
	default:
		return 0, defaultBottom
	}
}
