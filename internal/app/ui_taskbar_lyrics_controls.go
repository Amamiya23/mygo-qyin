package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"lilt/internal/qqmusic"
)

type taskbarControlsTrack struct {
	id  int64
	mid string
}

// controlsView is a small player above the taskbar cover, independent of the main window.
func (d *taskbarLyrics) controlsView() {
	c := ui.Current()
	ui.Shortcut(0, ui.KeyEscape, d.closeControls)
	themeDark := ui.NewMemo(func() bool {
		d.observeView()
		switch {
		case d.a.settings.TaskbarLyricsMaterial == taskbarMaterialWhite:
			return false
		case c.Vibrancy().Get():
			return c.Theme().Dark
		default:
			return d.dark
		}
	})
	c.Root().Style(s.Background(func() s.Color {
		d.observeView()
		if d.a.settings.TaskbarLyricsMaterial != taskbarMaterialWhite && c.Vibrancy().Get() {
			return s.Transparent
		}
		return radixGray(themeDark.Get(), 2)
	}))

	type controlsLayout struct {
		track taskbarControlsTrack
		open  bool
		dark  bool
	}
	ui.DynamicOn(func() controlsLayout {
		d.observeView()
		tr := d.a.pl.Current()
		if !d.controlsOpen || tr == nil {
			return controlsLayout{}
		}
		return controlsLayout{taskbarControlsTrack{tr.ID, tr.MID}, true, themeDark.Get()}
	}, func(layout controlsLayout) {
		if !layout.open {
			return
		}
		// A new track or a newly opened player starts with no held scrub.
		d.scrub = scrubState{}
		d.controlsBody(c, layout.dark)
	})
}

func (d *taskbarLyrics) controlsBody(c *ui.Context, dark bool) {
	a, pl := d.a, d.a.pl
	theme := *c.Theme()
	theme.Dark = dark
	p := paletteFor(&theme)
	text, muted := radixGray(dark, 12), radixGray(dark, 11)
	position := a.playbackPosition()
	playing := func() bool { d.observeView(); return pl.Playing() }
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(8), s.TextColor(text)).Children(func() {
		ui.Row().Style(s.Height(64), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Key("artwork").Style(s.Width(64), s.Height(64), s.NoShrink(true), s.Radius(7),
				s.Background(radixGray(dark, 4)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				art := ui.NewMemo(func() *ui.Bitmap {
					d.observeView()
					a.artRevision()
					tr := pl.Current()
					if tr == nil {
						return nil
					}
					return bitmap(a.art.get(qqmusic.Sized(tr.Album.PicURL, 120), artCover))
				})
				ui.Show(func() bool { return art.Get() != nil }, func() {
					ui.Image(func() ui.ImageSource { return art.Get() }).Fit(ui.Cover).Style(s.Width(64), s.Height(64), s.Radius(7))
				}, func() {
					ui.Icon(iconNote).Style(s.Width(24), s.Height(24), s.TextColor(muted))
				})
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				title := func() string {
					d.observeView()
					if tr := pl.Current(); tr != nil {
						return tr.Name
					}
					return ""
				}
				artist := func() string {
					d.observeView()
					if tr := pl.Current(); tr != nil {
						return tr.ArtistNames()
					}
					return ""
				}
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.LineHeight(1.15), s.SingleLine(true)).TooltipTruncated()
				ui.Text(artist).Style(s.FontSize(13), s.LineHeight(1.15), s.TextColor(muted), s.SingleLine(true)).TooltipTruncated()
			})
			ui.Row().Style(s.NoShrink(true), s.Gap(8), s.Align(s.Center)).Children(func() {
				iconButton(iconPrev, 18, text, "上一首", playerSurface).Style(s.Width(28), s.Height(28), s.NoShrink(true)).
					OnClick(func() { pl.Prev(); a.redraw() })
				ui.Show(playing, func() {
					playButton(true, 20, text, playerSurface).Style(s.Width(36), s.Height(36), s.NoShrink(true)).
						OnClick(func() { pl.TogglePlay(); a.redraw() })
				}, func() {
					playButton(false, 20, text, playerSurface).Style(s.Width(36), s.Height(36), s.NoShrink(true)).
						OnClick(func() { pl.TogglePlay(); a.redraw() })
				})
				iconButton(iconNext, 18, text, "下一首", playerSurface).Style(s.Width(28), s.Height(28), s.NoShrink(true)).
					OnClick(func() { pl.Next(); a.redraw() })
			})
		})
		ui.Column().Style(s.Gap(0)).Children(func() {
			a.scrubber(&d.scrub, radixGray(dark, 8), p.text.Alpha(0.75), 14, p.accent).Style(s.Width(s.Fill))
			ui.Row().Style(s.Height(14), s.Justify(s.SpaceBetween), s.TextColor(muted)).Children(func() {
				ui.Text(func() string {
					current := position.Get()
					d.observeView()
					if d.scrub.active || d.scrub.held {
						current = secs(d.scrub.v)
					}
					return clock(current)
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"))
				ui.Text(func() string {
					d.observeView()
					return clock(pl.Duration())
				}).Style(s.FontSize(11.5), s.FontFeatures("tnum"))
			})
		})
	})
}
