package app

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

func normalizeReleaseNotice(notice string) string {
	return strings.TrimSpace(strings.ReplaceAll(notice, "\r\n", "\n"))
}

func (a *app) albumMetaRow(al *qqmusic.AlbumProfile) {
	c := ui.Current()
	p := a.pal
	var meta string
	if al.PublishTime > 0 {
		meta = time.UnixMilli(al.PublishTime).Format("2006-01-02") + " · "
	}
	meta += fmt.Sprintf("%d 首", len(al.Songs))
	if len(al.Artists) > 0 {
		meta = " · " + meta
	}
	notice := normalizeReleaseNotice(al.Company)
	row := ui.Row().Key("meta-row").Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center))
	if notice != "" {
		row.Style(style.MinHeight(22))
	}
	size := row.Size()
	row.Children(func() {
		// Only replace the row's content when the notice starts or stops fitting.
		ui.DynamicOn(func() bool {
			width := size.Get().Width
			if notice == "" || strings.Contains(notice, "\n") {
				return false
			}
			font := style.Of(style.Font(c.Theme().Font), style.FontSize(13))
			return width > 0 && ui.ShapeText(al.ArtistNames()+meta+" · "+notice, font, 0).Width <= width-2
		}, func(inline bool) {
			ui.RichText(func() {
				for i, artist := range al.Artists {
					if i > 0 {
						ui.Text(", ")
					}
					a.link(artist.Name, p.muted, p.text, route{page: pageArtist, id: artist.ID})
				}
				if inline {
					ui.Text(meta + " · " + notice)
				} else {
					ui.Text(meta)
				}
			}).Style(style.Shrink(1), style.MinWidth(0), style.FontSize(13), style.TextColor(p.muted))
			if notice != "" && !inline {
				a.releaseInfoButton(notice)
			}
		})
	})
}

func (a *app) releaseInfoButton(notice string) {
	c := ui.Current()
	switch runtime.GOOS {
	case "windows", "darwin", "linux":
	default:
		return
	}
	notice = normalizeReleaseNotice(notice)
	if notice == "" {
		return
	}
	p := a.pal
	b := ui.ButtonBase().Key("release-info").Label("发行信息")
	open := readingPopover(b, nil, readingHoverDelay, false, func(panel ui.Element) {
		const textSize, leading, gutter, chrome = 13, 1.6, 12, 34
		font := func() style.Attr {
			return style.Of(style.Font(c.Theme().Font), style.FontSize(textSize), style.LineHeight(leading))
		}
		measure := ui.NewMemo(func() ui.Size {
			maxWidth := min(float32(480), max(64, c.Size().Get().Width-32))
			text := ui.ShapeText(notice, font(), maxWidth-chrome)
			return ui.Size{
				Width:  min(maxWidth, max(64, float32(math.Ceil(float64(text.Width)))+chrome+2)),
				Height: float32(math.Ceil(float64(text.Height))),
			}
		})
		a.styleReadingPopover(panel, func() float32 { return measure.Get().Width }).Label("发行信息详情")
		ui.ScrollView().Key("release-info-scroll").Style(style.Height(func() style.Length {
			height := min(measure.Get().Height, max(textSize*leading, min(float32(320), c.Size().Get().Height*0.45)-32))
			return style.Px(height)
		}), style.Padding(0, gutter, 0, 0)).Focusable().Label("发行信息内容").Children(func() {
			ui.Text(notice).Style(font(), style.TextColor(p.text)).Selectable()
		})
	})
	b.OnClick(func() { open.Set(true) }).
		Style(style.Width(22), style.Height(22), style.Radius(999), style.Align(style.Center), style.Justify(style.Center),
			style.Background(func() style.Color {
				if open.Get() {
					return p.hover
				}
				return style.Transparent
			}),
			style.TextColor(func() style.Color {
				if open.Get() {
					return p.text
				}
				return p.faint.Alpha(0.75)
			}),
			style.Hover(style.Background(p.hover), style.TextColor(p.text)),
			style.FocusVisible(style.Background(p.hover), style.TextColor(p.text)),
			style.Pressed(style.Background(p.press), style.TextColor(p.text), style.Scale(0.92)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Pose: true}),
		).Children(func() { ui.Icon(iconInfo).Style(style.Width(14), style.Height(14)) })
}
