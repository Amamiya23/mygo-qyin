package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

const pagePad = 40

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(min float32) int {
	c := ui.Current()
	w := c.Size().Get().Width
	inner := w - sidebarWidth - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(title, sub string) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(34, 0, 14, 0))
}

func (a *app) homePage() {
	c := ui.Current()
	hasShelves := a.songShelves != nil && len(a.songShelves.shelves) > 0
	// Keep the daily card's first-load space until the rest of Home answers.
	loading := len(a.featured) == 0 && len(a.charts) == 0 && (a.homeLoading || !hasShelves)
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets()
	state := a.pageState().scroll
	a.setPageScroll(state)
	scroll := ui.ScrollView().Key("home").TrackScroll(state).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	allowHover := scrollHoverAllowed(scroll, state.Y)
	scroll.Children(func() {
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.heading(hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)))
			})
			if a.profile != nil {
				busy := a.songShelves != nil && a.songShelves.loading
				label := "换一批"
				if busy {
					label = "更新中…"
				}
				a.shelfAction(iconReload, label).Label("更换歌曲推荐").Disabled(busy).
					Style(style.Margin(0, 0, 18, 0)).OnClick(a.loadSongShelves)
			}
		})
		if loading {
			a.homeSkeleton(a.pageShimmer())
			return
		}
		a.dailyCard(now, allowHover)
		a.songShelfSection(0, 1, allowHover)

		if len(a.recPlaylists) > 0 {
			a.section("今日为你推荐")
			ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range a.recPlaylists[:min(len(a.recPlaylists), a.columns(168)*2)] {
					a.playlistCard(&a.recPlaylists[i])
				}
			})
		}

		a.songShelfSection(1, 3, allowHover)

		ui.Row().Style(style.Margin(34, 0, 14, 0), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("精选歌单").Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Grow(1))
			a.squareEntry()
		})
		ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
			for i := range a.featured {
				a.playlistCard(&a.featured[i])
			}
		})
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage() {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets()
	a.setPageScroll(a.pageState().scroll)
	ui.ScrollView().Key("charts").TrackScroll(a.pageState().scroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.heading("排行榜", "每日更新")
		if loading {
			s := a.pageShimmer()
			a.chartCardsSkeleton(s)
			a.section("全部榜单")
			a.playlistCardsSkeleton(s, a.columns(150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(260)))
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
			for i := range official {
				a.chartCard(&official[i])
			}
		})
		if len(a.charts) > 4 {
			a.section("全部榜单")
			rest := a.charts[4:]
			ui.Box().Style(style.Columns(style.Repeat(a.columns(150), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range rest {
					a.playlistCard(&rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(pl *qqmusic.Playlist) {
	a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }).
		OnClick(func() { a.open(route{page: pagePlaylist, id: pl.ID}) })
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
func (a *app) coverCard(name, cover string, playCount float64, sub string, play func()) ui.Element {
	p := a.pal
	hover := ui.NewSignal(false)
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch), style.Justify(style.Start)).
		FocusRing(false).Label(name).OnHover(hover.Set)
	card.Children(func() {
		art := a.liftingCover(hover.Get)
		art.Children(func() {
			a.coverFill(cover, 400, 10)
			if playCount > 0 {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(2, 7), style.Radius(999),
					style.Gap(3), style.Align(style.Center), style.Background(radixInk.Alpha(0.35)), style.TextColor(radixPaper)).Children(func() {
					ui.Icon(iconHeadset).Style(style.Width(10), style.Height(10))
					ui.Text(plays(playCount)).Style(style.FontSize(10.5), style.FontWeight(600))
				})
			}
			a.coverPlayButton(hover.Get, play)
		})
		ui.Text(name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		if sub != "" {
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
		}
	})
	return card
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(url string, px int, radius float32) {
	bmp := ui.NewMemo(func() *ui.Bitmap {
		a.artRevision()
		return bitmap(a.art.get(qqmusic.Sized(url, px), artCover))
	})
	in := ui.AnimateTo(func() float32 { return b2f(bmp.Get() != nil) }, artFade)
	ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(radius), style.Background(func() style.Color { return a.pal.hover.Alpha(1 - in.Get()) })).Children(func() {
		ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(radius), ui.LiveOpacity(in))
	})
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(shown func() bool, play func()) {
	ui.Show(shown, func() {
		button := ui.ButtonBase().Key("play").Style(style.Position(style.Absolute), style.Bottom(10), style.Right(10),
			style.Width(38), style.Height(38), style.Radius(999), style.Align(style.Center), style.Justify(style.Center),
			style.Background(a.pal.accent), style.TextColor(radixPaper),
			style.Shadow(style.BoxShadow{Y: 4, Blur: 12, Color: radixInk.Alpha(0.3)}),
			style.Hover(style.Scale(1.08)), style.Enter(style.Y(6), style.Scale(0.8)), style.Exit(style.Y(6), style.Scale(0.8)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true})).Label("播放").FocusRing(false)
		button.Children(func() { ui.Icon(iconPlay).Style(style.Width(15), style.Height(15), style.Margin(0, 0, 0, 2)) })
		button.OnClick(a.action(play))
	})
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(pl *qqmusic.Playlist) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Gap(14), style.Padding(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(pl.Name)
	card.Style(style.Background(p.hover), style.Hover(style.Background(p.press)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true}))
	card.Children(func() {
		ui.Box().Style(style.Width(84), style.Height(84)).Style(style.Radius(9), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: -2, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Cover(), 200, 9)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
				ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
				ui.Text(pl.UpdateFreq).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
			})
			for i, line := range pl.Preview {
				ui.Row().Style(style.Gap(7)).Children(func() {
					ui.Textf("%d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.Width(10), style.FontFeatures("tnum"), style.TextColor(p.muted))
					ui.RichText(func() {
						ui.Text(line.First).Style(style.FontWeight(500))
						ui.Text("  " + line.Second).Style(style.TextColor(p.muted))
					}).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
			}
		})
	})
	card.OnClick(func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}

func (a *app) playlistPage() {
	id := a.route.id
	if a.isLikedPlaylist(id) {
		a.likedPlaylistPage(id)
		return
	}
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.trackRows(pl.Tracks, true, func() { a.playlistHeader(pl) })
}

func (a *app) playlistHeader(pl *qqmusic.Playlist) {
	p := a.pal
	kind := "歌单"
	if pl.UpdateFreq != "" {
		kind = "榜单 · " + pl.UpdateFreq
	}
	var meta []string
	if pl.Creator.Nickname != "" {
		meta = append(meta, pl.Creator.Nickname)
	}
	meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
	if pl.PlayCount > 0 {
		meta = append(meta, plays(pl.PlayCount)+" 次播放")
	}
	a.collectionHeader(pl, kind, strings.Join(meta, " · "), func() {
		pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
			if a.pl.Shuffle() {
				a.pl.ToggleShuffle()
			}
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		})
		pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
			if !a.pl.Shuffle() {
				a.pl.ToggleShuffle()
			}
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		})
		if mine := a.editable(pl.ID); mine != nil {
			more := iconButton(iconMore, 18, p.muted, "更多")
			more.Menu(func(m *ui.Menu) {
				m.Item("重命名…").OnClick(a.action(func() {
					a.startRename(mine)
				}))
				m.Separator()
				m.Item("删除歌单…").OnClick(a.action(func() {
					a.confirmDelete(mine)
				}))
			})
		} else if saved := a.savedPlaylist(pl.ID); saved != nil {
			more := iconButton(iconMore, 18, p.muted, "更多")
			more.Menu(func(m *ui.Menu) {
				m.Item("取消收藏…").OnClick(a.action(func() {
					a.confirmUnfavorite(saved)
				}))
			})
		}
	})
}

// collectionHeader keeps collection artwork, metadata and actions aligned across content types.
func (a *app) collectionHeader(pl *qqmusic.Playlist, kind, meta string, actions func()) {
	p := a.pal
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Cover(), 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text(kind).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text(pl.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			ui.Text(meta).Style(style.FontSize(13), style.TextColor(p.muted), style.SingleLine(true))
			a.collectionDescription(pl.Description)
			ui.Row().Style(style.Height(36), style.Gap(10), style.Margin(10, 0, 0, 0)).Children(actions)
		})
	})
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(tracks []qqmusic.Track, covers bool, header func(), footer ...func()) {
	a.trackRowsWithState(&a.pageState().tracks, tracks, covers, header, footer...)
}

func (a *app) trackRowsWithState(state *listScrollState, tracks []qqmusic.Track, covers bool, header func(), footer ...func()) {
	a.trackRowsWithKey(a.route, state, tracks, covers, header, footer...)
}

func (a *app) trackRowsWithKey(key any, state *listScrollState, tracks []qqmusic.Track, covers bool, header func(), footer ...func()) {
	c := ui.Current()
	p := a.pal
	cur := a.pl.Current()
	current := -1
	if cur != nil {
		for i, track := range tracks {
			if track.ID == cur.ID {
				current = i
				break
			}
		}
	}
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	wide := c.Size().Get().Width-sidebarWidth > 820 && a.route.page != pageAlbum
	top, bottom := a.insets()
	scroll := state.scrollState()
	a.setPageScroll(scroll)
	items := make([]int, 2+len(tracks)+len(footer))
	for i := range items {
		items[i] = i
	}
	var glide *hoverGlideTarget
	var allowHover func() bool
	headerHeight := ui.NewSignal(state.headerHeight)
	currentRow := ui.NewSignal(ui.Element{})
	list := ui.List(items, func(i int) int { return i }, func(i int, _ ui.ListRow) {
		switch {
		case i == 0:
			heading := ui.Column().Style(style.Padding(pageGap, 0, 0, 0)).Children(header)
			ui.Watch(heading.Size().Get, func(size, _ ui.Size) {
				if size.Height > 0 {
					state.headerHeight = size.Height
					headerHeight.Set(size.Height)
				}
			})
		case i == len(items)-1:
			ui.Box().Style(style.Height(32))
		case i > len(tracks):
			footer[i-len(tracks)-1]()
		default:
			row := a.trackRow(tracks, i-1, pid, current == i-1, covers, wide, glide, allowHover)
			if i-1 == current {
				ui.Watch(row.Size().Get, func(size, _ ui.Size) {
					if size.Height > 0 {
						currentRow.Set(row)
					}
				})
				ui.OnCleanup(func() { currentRow.Set(ui.Element{}) })
			}
		}
	}).EstimatedRowHeight(trackRowHeight).Style(style.Grow(1), style.Padding(top, pagePad-12, bottom, pagePad-12))
	view := list.Element.Key(key).TrackScroll(scroll).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	state.visible = list.Visible
	state.bounds = view.Bounds
	state.scrollTo = list.ScrollTo
	ui.OnCleanup(func() {
		state.visible, state.bounds, state.scrollTo = nil, nil, nil
	})
	allowHover = scrollHoverAllowed(view, scroll.Y)
	glide = hoverGlide(view, quietHoverTint(p), 10, listHoverGlideDuration, top, bottom)
	if current >= 0 {
		a.locateTrackButton(state, current, headerHeight, currentRow, list.ScrollTo)
	}
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(color style.Color) {
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrameRate(60)
		}
	})
}

func (a *app) trackRow(tracks []qqmusic.Track, i int, pid int64, playing, covers, wide bool, glide *hoverGlideTarget, allowHover func() bool) ui.Element {
	tr := &tracks[i]
	p := a.pal
	row := ui.ButtonBase().Style(style.Height(trackRowHeight), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(10), style.Align(style.Center)).
		FocusRing(false).Label(tr.Name).ContextMenu(a.songItems(tr, pid))
	hovered := glide.background(row, p, func() bool { return playing }, allowHover)
	revealed := rowHoverReveal(row, hovered)
	if !tr.Playable() {
		row.Style(ui.LiveOpacity(0.42))
	}
	row.Children(func() {
		ui.Box().Style(style.Width(26), style.Height(20), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			if playing {
				a.nowPlayingBars(p.accent)
				return
			}
			playAlpha := ui.AnimateTo(func() float32 {
				return b2f(revealed() && tr.Playable())
			}, ui.Animation{Duration: rowHoverFadeDuration})
			ui.Textf("%d", i+1).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.faint),
				ui.LiveOpacity(func() float32 { return 1 - playAlpha.Get() })).Hidden(func() bool { return playAlpha.Get() >= 0.99 })
			ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center),
				ui.LiveOpacity(playAlpha)).PassThrough(true).Children(func() {
				ui.Icon(iconPlay).Style(style.Width(13), style.Height(13), style.TextColor(p.text))
			})
		})
		if covers {
			a.cover(tr.Album.PicURL, 96, 38, 6)
		}
		ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
			name := p.text
			if playing {
				name = radixGreen(p.dark, 11)
			}
			spans := []ui.Span{{Text: tr.Name, Style: style.Of(style.FontWeight(500), style.TextColor(name))}}
			if len(tr.Alias) > 0 {
				spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Style: style.TextColor(p.faint)})
			}
			ui.Spans(spans).Style(style.FontSize(14), style.SingleLine(true))
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				if !tr.Playable() {
					ui.Text("VIP").Style(style.FontSize(9), style.FontWeight(800), style.TextColor(p.accent),
						style.Padding(0, 4), style.Radius(3), style.BorderWidth(1), style.BorderColor(p.accent.Alpha(0.6)))
				}
				a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				if tr.Reason != "" {
					ui.Text(tr.Reason).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.accent),
						style.Padding(1, 6), style.Radius(999), style.Background(p.accent.Alpha(0.1)), style.SingleLine(true))
				}
			})
		})
		if wide {
			ui.RichText(func() {
				if tr.Album.ID == 0 {
					ui.Text(tr.Album.Name)
				} else {
					a.link(tr.Album.Name, p.muted, p.text, route{page: pageAlbum, id: tr.Album.ID})
				}
			}).Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
		}
		a.rowLikeButton(tr, 15, p.muted, revealed)
		ui.Text(clock(tr.Length())).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(44), style.TextAlign(style.End))
	})
	row.OnClick(func() {
		if tr.Playable() {
			if playing {
				a.pl.TogglePlay()
			} else {
				a.pl.PlayQueue(tracks, i)
			}
		}
	})
	return row
}

func (a *app) liftingCover(hovered func() bool) ui.Element {
	shade := a.pal.cardShade
	return ui.Box().Style(style.AspectRatio(1), style.Radius(10), style.Shadow(style.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: shade}),
		style.Dynamic(func() style.Attr {
			if hovered() {
				return style.Of(style.Y(-3), style.Shadow(style.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: shade}))
			}
			return style.Attr{}
		}), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Shadow: true}))
}
