package app

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

const trackRowHeight = 54

// listScrollState keeps the list's row anchor and its animated offset together
// when a page is hidden or the listener switches between collection tabs.
type listScrollState struct {
	ui.ListState
	scroll   ui.ScrollState
	locating int64
	target   float32
}

func (a *app) locateTrackButton(c *ui.Context, state *listScrollState, current *qqmusic.Track, currentIndex int, currentTop, scrollY float32, measured bool) {
	// Visible asks for another build when layout changes the visible rows.
	// Geometry below also excludes rows covered by the floating page bars.
	state.Visible()
	bounds := state.Bounds(c)
	if current == nil || !measured || bounds.H == 0 {
		state.locating = 0
		return
	}
	top, bottom := a.insets(c)
	viewTop, viewBottom := bounds.Y+top, bounds.Y+bounds.H-bottom
	target := scrollY + currentTop - (viewTop+viewBottom-trackRowHeight)/2
	if state.locating != 0 {
		if state.locating != current.ID || !state.scroll.Scrolling() {
			state.locating = 0
		} else if delta := target - state.target; delta < -1 || delta > 1 {
			// Unvisited rows initially use estimated heights. As the glide
			// measures them, keep its destination on the actual song.
			state.target = target
			state.scroll.ScrollTo(0, target, ui.Smooth)
		}
	}
	if currentTop+trackRowHeight > viewTop && currentTop < viewBottom {
		return
	}

	p := a.pal
	up := currentTop+trackRowHeight <= viewTop
	tip := "定位当前歌曲"
	if up {
		tip = "定位上方的当前歌曲"
	} else if currentTop >= viewBottom {
		tip = "定位下方的当前歌曲"
	}
	motion := ui.Animation{Duration: 140 * time.Millisecond}
	in := &ui.Motion{Y: 6, Scale: 0.92}

	shadow := radixInk.Alpha(0.10)
	bg := radixSage(false, 1).Alpha(0.86)
	border := radixSage(false, 6).Alpha(0.85)
	if p.dark {
		shadow = radixBlack(5)
		bg = radixSage(true, 2).Alpha(0.86)
		border = radixSage(true, 6).Alpha(0.85)
	}

	b := ui.ButtonBase(c.Key("locate-track")).Absolute().Right(20).Bottom(bottom+20).
		Size(36, 36).Radius(999).Center().FocusRing(false).
		Label("定位当前歌曲").Tooltip(tip).
		TextColor(radixGreen(p.dark, 11)).
		Material(glass.Blur{Radius: 14}).
		Shadow(0, 4, 14, -2, shadow).
		Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: in, Exit: in})
	if b.Pressed() {
		if p.dark {
			bg = radixGreen(true, 4).Alpha(0.94)
		} else {
			bg = radixGreen(false, 3).Alpha(0.94)
		}
		border = radixGreen(p.dark, 7).Alpha(0.85)
	} else if b.Hovered() || b.FocusVisible() {
		if p.dark {
			bg = radixGreen(true, 3).Alpha(0.90)
		} else {
			bg = radixGreen(false, 2).Alpha(0.94)
		}
		border = radixGreen(p.dark, 6).Alpha(0.85)
	}
	fill := b.AnimateColor("bg", bg, motion)
	b.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, fill, r.H/2) })
	b.Border(1, b.AnimateColor("border", border, motion))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.94
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconLocate).Size(16, 16) })
	if b.Clicked() {
		if c.Preferences().ReduceMotion {
			// No glide will measure the intervening rows: ask the virtual
			// list to measure and place the destination directly.
			state.ScrollTo(currentIndex+1, ui.Center)
			state.locating = 0
			return
		}
		state.locating, state.target = current.ID, target
		state.scroll.ScrollTo(0, target, ui.Smooth)
	}
}
