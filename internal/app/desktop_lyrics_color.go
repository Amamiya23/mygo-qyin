package app

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type parsedDesktopLyricsColor struct {
	raw   string
	color style.Color
}

var desktopLyricsColorCache atomic.Pointer[parsedDesktopLyricsColor]

// Radix dark step 12 provides soft, readable tints over the desktop.
var desktopLyricsColors = []struct {
	name string
	hex  string
}{
	{"月白", "#ffffff"}, // Radix white overlay endpoint.
	{"薄荷", radixGreenDark[11]},
	{"雾蓝", radixBlueDark12},
	{"淡紫", radixIrisDark12},
	{"暖杏", radixAmberDark[11]},
	{"浅粉", radixPinkDark12},
}

var desktopLyricsColorWheel = ui.ConicGradient{Stops: []ui.GradientStop{
	{Color: radixRed(false, 9), At: 0},
	{Color: radixOrange9, At: 0.125},
	{Color: radixAmber(false, 9), At: 0.25},
	{Color: radixGreen(false, 9), At: 0.375},
	{Color: radixCyan9, At: 0.5},
	{Color: radixBlue9, At: 0.625},
	{Color: radixPurple9, At: 0.75},
	{Color: radixPink9, At: 0.875},
	{Color: radixRed(false, 9), At: 1},
}}

func (s settings) desktopLyricsColor() style.Color {
	if cached := desktopLyricsColorCache.Load(); cached != nil && cached.raw == s.DesktopLyricsColor {
		return cached.color
	}
	color := radixPaper
	value := strings.TrimPrefix(strings.TrimSpace(s.DesktopLyricsColor), "#")
	if len(value) == 6 || len(value) == 8 {
		if parsed, err := style.ParseHex(value); err == nil {
			color = parsed
		}
	}
	desktopLyricsColorCache.Store(&parsedDesktopLyricsColor{raw: s.DesktopLyricsColor, color: color})
	return color
}

func (a *app) setDesktopLyricsColor(color style.Color) {
	value := fmt.Sprintf("#%02x%02x%02x", color.R, color.G, color.B)
	if color.A != 255 {
		value += fmt.Sprintf("%02x", color.A)
	}
	if color == radixPaper {
		value = ""
	}
	a.settings.DesktopLyricsColor = value
	a.settings.save()
	a.redraw()
}

// White keeps its original dim-to-bright treatment; other colors fade from
// white to the selected color as each word is sung. Opacity belongs to the whole layer.
func desktopLyricWordColor(color style.Color, progress float32) style.Color {
	if color == radixPaper {
		brightness := desktopLyricsRestAlpha + (desktopLyricsSungAlpha-desktopLyricsRestAlpha)*progress
		return color.Alpha(brightness)
	}
	return radixPaper.Mix(color, progress).Alpha(desktopLyricsSungAlpha)
}

func (a *app) desktopLyricsColorControl() {
	c := ui.Current()
	color := ui.NewSignal(a.settings.desktopLyricsColor())
	ui.Watch(func() style.Color {
		a.viewRevision()
		return a.settings.desktopLyricsColor()
	}, func(value, _ style.Color) { color.Set(value) })
	ui.Watch(color.Get, func(value, _ style.Color) {
		if value != a.settings.desktopLyricsColor() {
			a.setDesktopLyricsColor(value)
		}
	})
	palette := func() palette { return paletteFor(c.Theme()) }
	hairline := func() style.Color { return palette().hairline }
	hover := func() style.Color { return radixGray(palette().dark, 3) }
	border := func() style.Color { return radixGray(palette().dark, 8) }
	swatch := func(key, label, tip string, checked func() bool) ui.Element {
		return ui.ButtonBase().Key(key).Style(style.Width(28), style.Height(28), style.Align(style.Center), style.Justify(style.Center),
			style.Radius(14), style.Dynamic(func() style.Attr {
				bg := style.Background(hover())
				return style.Of(style.Hover(bg), style.FocusVisible(bg),
					style.Checked(style.BorderWidth(1), style.BorderColor(border())))
			})).Label(label).Tooltip(tip).Checked(checked)
	}
	ui.Row().Key("desktop-lyrics-colors").Style(style.Align(style.Center), style.Gap(4), style.NoShrink(true)).Children(func() {
		for _, preset := range desktopLyricsColors {
			value := style.Hex(preset.hex)
			swatch(preset.name, "桌面歌词颜色："+preset.name, preset.name, func() bool { return color.Get() == value }).
				Children(func() {
					ui.Box().Style(style.Width(18), style.Height(18), style.Radius(9), style.Background(value), style.BorderWidth(1), style.BorderColor(hairline))
				}).OnClick(func() { color.Set(value) })
		}
		ui.Box().Style(style.Width(1), style.Height(18), style.Background(hairline), style.Margin(0, 5, 0, 5))
		open := ui.NewSignal(false)
		custom := func() bool {
			value := color.Get()
			for _, preset := range desktopLyricsColors {
				if value == style.Hex(preset.hex) {
					return false
				}
			}
			return true
		}
		button := swatch("custom", "自定义桌面歌词颜色", "自定义颜色", custom).Role(ui.RoleColorWell).
			Expanded(open).OnClick(func() { open.Set(!open.Peek()) }).Value(func() string {
			value := color.Get()
			return fmt.Sprintf("#%02x%02x%02x%02x", value.R, value.G, value.B, value.A)
		}).Children(func() {
			ui.Box().Style(style.Width(18), style.Height(18), style.Radius(9), ui.GradientFill(desktopLyricsColorWheel), style.BorderWidth(1), style.BorderColor(hairline))
		})
		ui.Popover(button, open, func(panel ui.Element) {
			panel.Key("custom-picker").Style(style.Padding(12), style.Background(func() style.Color { return palette().bg }),
				style.BorderWidth(1), style.BorderColor(hairline), style.Shadow(style.BoxShadow{Y: 6, Blur: 20, Color: radixBlack(4)}))
			ui.ColorPicker(color)
		})
	})
}
