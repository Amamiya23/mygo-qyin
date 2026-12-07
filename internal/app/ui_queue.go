package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// queueButton opens the queue above the player without leaving the current page.
func (a *app) queueButton() {
	c := ui.Current()
	p := a.pal
	open := ui.NewSignal(a.queueOpen)
	ui.Watch(func() bool { a.viewRevision(); return a.queueOpen }, func(on, _ bool) { open.Set(on) })
	ui.Watch(open.Get, func(on, _ bool) { a.queueOpen = on })
	b := iconButton(iconQueue, 16, p.muted, "播放列表", playerSurface).
		Disabled(func() bool { a.viewRevision(); return a.pl.Current() == nil })
	b.OnClick(func() { open.Set(!open.Peek()) })
	pop := popoverColors(p.dark)
	size := c.Size()
	ui.PopoverBase(b, open, func(panel ui.Element) {
		a.queuePopup, a.queuePopupAt = nil, -1
		const inset = 16
		panel.Key("queue-popover").Style(s.Dynamic(func() s.Attr {
			a.viewRevision()
			box := size.Get()
			height := min(float32(len(a.pl.Queue())*60+68), 460, box.Height-topBarFor(c)-playerBarHeight-24)
			return s.Of(s.Width(min(320, box.Width-32)), s.Height(max(68, height)))
		}), s.Padding(8, 0), s.Radius(14), s.Background(pop.fill), s.TextColor(p.text), s.BorderWidth(0.5), s.BorderColor(pop.edge),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: radixInk.Alpha(0.2)})).Label("播放列表")
		panel.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		ui.Row().Style(s.Height(40), s.Padding(0, inset+10), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text("播放列表").Style(s.FontSize(15), s.FontWeight(700))
			ui.Text(func() string { a.viewRevision(); return strconv.Itoa(len(a.pl.Queue())) }).
				Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(p.muted))
		})
		a.queueTracks(&a.queuePopup, &a.queuePopupAt, p).Style(s.Padding(4, inset, 8, inset)).ScrollbarInsets(s.Pad(4, 0, 8, 0))
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: (playerBarHeight-32)/2 + 8})
}
