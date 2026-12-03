package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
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
	fill, edge, text, muted, shadow ui.Color
	action, actionHover             ui.Color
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
func (a *app) toastViewport(c *ui.Context, npOpen bool) {
	left, bottom := a.toastInsets(npOpen, c.Theme().Space(6))
	placeToastViewport(c, npOpen, left, bottom)
}

func placeToastViewport(c *ui.Context, npOpen bool, left, bottom float32) {
	t := c.Theme()
	st := toastStyleFor(t, npOpen)
	w, _ := c.Size()
	maxWidth := max(0, w-left-t.Space(12))

	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Left(left).Bottom(bottom).AlignItems(ui.Center).Gap(t.Space(2))
		for _, ts := range toasts {
			p := ui.ToastBase(c, ts)
			radius, padY := float32(999), float32(9)
			if ts.Description != "" {
				radius, padY = 12, 10
			}
			box := p.Root.Row().AlignItems(ui.Center).Gap(12).
				Padding(padY, 16).Radius(radius).MaxWidth(maxWidth).
				Material(glass.Blur{Radius: st.blur}).
				Background(st.fill).Border(0.5, st.edge).TextColor(st.text).
				Shadow(0, 8, 24, -4, st.shadow).
				Transition(ui.ElementTransition{
					Animation: &toastFade,
					Enter:     &ui.Motion{Y: 6},
					Exit:      &ui.Motion{},
				})
			box.Children(func() {
				if ts.Description == "" {
					ui.Text(c, ts.Title).FontSize(13).FontWeight(500)
				} else {
					ui.Column(c).Shrink(1).Gap(2).Children(func() {
						ui.Text(c, ts.Title).FontSize(13).FontWeight(600)
						ui.Text(c, ts.Description).FontSize(12).TextColor(st.muted)
					})
				}
				if ts.Action == "" {
					return
				}
				b := p.ActionButton().Padding(4, 10).Radius(999).
					TextColor(st.action).FontSize(12.5).FontWeight(600)
				if b.Hovered() {
					b.Background(st.actionHover)
				}
				b.Children(func() { ui.Text(c, ts.Action) })
			})
		}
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
