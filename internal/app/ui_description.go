package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	readingHoverDelay = 500 * time.Millisecond
	readingHoverGrace = 180 * time.Millisecond
)

// collectionDescription keeps the header compact while a hover card makes the full prose readable.
func (a *app) collectionDescription(description string) {
	c := ui.Current()
	description = normalizeReleaseNotice(description)
	if description == "" {
		return
	}
	p := a.pal
	preview := strings.ReplaceAll(description, "\n", " ")
	const previewSize, previewLeading = 12.5, 1.45
	anchor := ui.Text(preview).Key("description").
		Style(style.FontSize(previewSize), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(previewLeading), style.Margin(2, 0, 0, 0)).
		Label("简介").Description(description).Focusable().DimDisabled(false)
	size := anchor.Size()
	overflow := ui.NewMemo(func() bool {
		width := size.Get().Width
		if width <= 0 {
			return false
		}
		font := style.Of(style.Font(c.Theme().Font), style.FontSize(previewSize), style.LineHeight(previewLeading))
		return ui.ShapeText(preview, font, width).Height > 2*previewSize*previewLeading+0.5
	})
	anchor.Disabled(func() bool { return !overflow.Get() })
	readingPopover(anchor, overflow.Get, readingHoverDelay, true, func(panel ui.Element) {
		const textSize, leading, gutter = 13, 1.6, 12
		width := func() float32 { return min(float32(480), max(64, c.Size().Get().Width-32)) }
		a.styleReadingPopover(panel, width).Label("完整简介")
		ui.ScrollView().Key("description-scroll").Style(style.Height(func() style.Length {
			font := style.Of(style.Font(c.Theme().Font), style.FontSize(textSize), style.LineHeight(leading))
			height := ui.ShapeText(description, font, width()-32).Height
			return style.Px(min(height, max(textSize*leading, min(float32(320), c.Size().Get().Height*0.45)-32)))
		}), style.Padding(0, gutter, 0, 0)).Focusable().Label("简介内容").Children(func() {
			ui.Text(description).Style(style.FontSize(textSize), style.TextColor(p.text), style.LineHeight(leading)).Selectable()
		})
	})
}

// readingPopover opens after a deliberate hover and lets the pointer cross
// the gap without closing the panel. The timer belongs to the anchor.
func readingPopover(anchor ui.Element, eligible func() bool, delay time.Duration, focusOpens bool, content func(ui.Element)) *ui.Signal[bool] {
	c := ui.Current()
	open := ui.NewSignal(false)
	var allowed, anchorHover, anchorFocus, panelHover, panelFocus, dismissed bool
	var openTimer, closeTimer func()
	cancel := func(timer *func()) {
		if *timer != nil {
			(*timer)()
			*timer = nil
		}
	}
	update := func() {
		if !anchorHover && !anchorFocus {
			dismissed = false
		}
		if !allowed {
			cancel(&openTimer)
			cancel(&closeTimer)
			open.Set(false)
			return
		}
		switch {
		case !dismissed && !open.Peek() && focusOpens && anchorFocus:
			cancel(&openTimer)
			open.Set(true)
		case !dismissed && !open.Peek() && anchorHover:
			if openTimer == nil {
				openTimer = c.After(delay, func() {
					openTimer = nil
					open.Set(true)
				})
			}
		default:
			cancel(&openTimer)
		}
		if open.Peek() && !anchorHover && !anchorFocus && !panelHover && !panelFocus {
			if closeTimer == nil {
				closeTimer = c.After(readingHoverGrace, func() {
					closeTimer = nil
					open.Set(false)
				})
			}
		} else {
			cancel(&closeTimer)
		}
	}
	if eligible == nil {
		allowed = true
	} else {
		ui.Watch(eligible, func(value, _ bool) { allowed = value; update() })
	}
	anchor.OnHover(func(in bool) { anchorHover = in; update() })
	ui.Watch(anchor.FocusVisible, func(value, _ bool) { anchorFocus = value; update() })
	ui.Watch(open.Get, func(value, prev bool) {
		if !value && prev {
			dismissed = anchorHover || anchorFocus
			panelHover, panelFocus = false, false
		}
		update()
	})
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.OnHover(func(in bool) { panelHover = in; update() })
		ui.Watch(panel.FocusWithin, func(value, _ bool) { panelFocus = value; update() })
		content(panel)
	}, ui.Placement{Offset: 8})
	ui.OnCleanup(func() { cancel(&openTimer); cancel(&closeTimer) })
	return open
}

func (a *app) styleReadingPopover(panel ui.Element, width func() float32) ui.Element {
	p := a.pal
	return panel.Style(style.Width(func() style.Length { return style.Px(width()) }),
		style.Padding(16, 4, 16, 16), style.Radius(12), style.Background(radixSage(p.dark, 2)),
		style.BorderWidth(1), style.BorderColor(p.hairline), style.Shadow(style.BoxShadow{Y: 8, Blur: 28, Spread: -6, Color: p.cardShade}))
}
