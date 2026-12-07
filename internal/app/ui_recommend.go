package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

var readSongShelves = qqmusic.RecommendedSongShelves

// The request and its old shelves share an identity until the listener changes.
type songShelfData struct {
	shelves []qqmusic.SongShelf
	loading bool
	err     string
	silent  bool
}

func (a *app) loadSongShelves() {
	a.loadSongShelvesRefresh(false)
}

func (a *app) loadSongShelvesRefresh(silent bool) {
	if a.profile == nil || a.songShelves != nil && a.songShelves.loading {
		return
	}
	if a.songShelves == nil {
		a.songShelves = &songShelfData{}
	}
	d := a.songShelves
	d.loading, d.err = true, ""
	d.silent = silent
	fetch := readSongShelves
	go func() {
		shelves, err := fetch()
		a.post(func() { a.songShelvesAnswered(d, shelves, err) })
	}()
}

func (a *app) songShelvesAnswered(d *songShelfData, shelves []qqmusic.SongShelf, err error) {
	if a.songShelves != d {
		return
	}
	d.loading = false
	if err != nil {
		if !d.silent || len(d.shelves) == 0 {
			d.err = "歌曲推荐加载失败"
		}
		return
	}
	d.shelves, d.err = shelves, ""
	if a.pl != nil && a.pl.Cache != nil {
		a.homeCache.shelvesAt = time.Now()
		a.persistHome()
	}
	a.shelfPagers = nil
}

// Account changes discard personal snapshots, including those in Back and Forward.
func (a *app) clearSongShelves() {
	a.songShelves = nil
	a.shelfPagers = nil
	if a.route.page == pageSongShelf {
		a.route = route{page: pageHome}
	}
	isShelf := func(r route) bool { return r.page == pageSongShelf }
	a.history = slices.DeleteFunc(a.history, isShelf)
	a.forward = slices.DeleteFunc(a.forward, isShelf)
	for r := range a.pageStates {
		if isShelf(r) {
			delete(a.pageStates, r)
		}
	}
}

func songShelfColumns(w float32) int {
	return min(3, max(1, int((w-sidebarWidth-2*pagePad+16)/240)))
}

func (a *app) shelfAction(icon *ui.SVG, label string) ui.Element {
	highlight := style.Of(style.Background(a.pal.hover), style.TextColor(a.pal.text))
	b := ui.ButtonBase().Style(style.Height(32), style.Padding(0, 8), style.Gap(5), style.Radius(6), style.Align(style.Center),
		style.TextColor(a.pal.muted), style.Hover(highlight), style.FocusVisible(highlight)).Label(label)
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(label).Style(style.FontSize(12), style.SingleLine(true))
	})
	return b
}

func (a *app) songShelfSection(start, end int, allowHover func() bool) {
	if a.profile == nil {
		if start != 0 {
			return
		}
		ui.Row().Style(style.Margin(28, 0, 0, 0), style.Align(style.Center)).Children(func() {
			ui.Text("歌曲推荐").Style(style.FontSize(19), style.FontWeight(700), style.Grow(1))
			a.shelfAction(iconUser, "登录查看推荐").OnClick(a.openLogin)
		})
		return
	}
	d := a.songShelves
	if d == nil {
		return
	}
	if len(d.shelves) == 0 && d.loading {
		if start == 0 {
			a.songShelfSkeleton(a.pageShimmer())
		}
		return
	}
	for i := start; i < min(end, len(d.shelves)); i++ {
		shelf := &d.shelves[i]
		if len(shelf.Tracks) == 0 {
			continue
		}
		a.songShelf(shelf, allowHover)
	}
	if start == 0 && (d.err != "" || len(d.shelves) == 0) {
		ui.Row().Key("status").Style(style.Margin(24, 0, 0, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
			message := d.err
			if message == "" {
				message = "暂无歌曲推荐"
			}
			ui.Text(message).Style(style.FontSize(12), style.TextColor(a.pal.muted))
			a.shelfAction(iconReload, "重试").Label("重试歌曲推荐").Disabled(d.loading).OnClick(a.loadSongShelves)
		})
	}
}

func (a *app) songShelf(shelf *qqmusic.SongShelf, allowHover func() bool) {
	c := ui.Current()
	ui.DynamicOn(func() int {
		return songShelfColumns(c.Size().Get().Width)
	}, func(columns int) {
		a.songShelfGrid(shelf, columns, allowHover)
	})
}

func (a *app) songShelfGrid(shelf *qqmusic.SongShelf, columns int, allowHover func() bool) {
	c := ui.Current()
	if a.shelfPagers == nil {
		a.shelfPagers = map[*qqmusic.SongShelf]*songShelfPager{}
	}
	pager := a.shelfPagers[shelf]
	if pager == nil {
		pager = &songShelfPager{}
		a.shelfPagers[shelf] = pager
	}
	pager.layout(len(shelf.Tracks), columns*2)
	page := ui.NewSignal(pager.page)
	start := func() int {
		page.Get()
		return pager.start()
	}
	section := ui.Column().Style(style.Margin(28, 0, 0, 0), style.Gap(10))
	section.OnScroll(func(ev ui.ScrollEvent) bool {
		used := pager.scroll(ev, c.Now())
		page.Set(pager.page)
		return used
	})
	move := func(direction int, keyboard bool) {
		if !pager.move(direction) {
			return
		}
		at := pager.page
		page.Set(at)
		if keyboard || at == 0 || at == pager.pages()-1 {
			next := pager.previous
			if at == 0 || direction > 0 && at < pager.pages()-1 {
				next = pager.next
			}
			c.Post(func() { next.Focus() })
		}
	}
	if pager.pages() > 1 {
		section.OnShortcut(0, ui.KeyLeft, func() { move(-1, true) }).
			OnShortcut(0, ui.KeyRight, func() { move(1, true) })
	}
	section.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			songShelfTitle(shelf.Title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3),
				style.MaxLines(2), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			if pager.pages() > 1 {
				a.shelfPageButton(iconBack, "上一组歌曲："+shelf.Title, "上一组", func() bool { return page.Get() == 0 }).
					Ref(&pager.previous).OnClick(func() { move(-1, false) })
				a.shelfPageButton(iconForward, "下一组歌曲："+shelf.Title, "下一组", func() bool { return page.Get() == pager.pages()-1 }).
					Ref(&pager.next).OnClick(func() { move(1, false) })
			}
		})
		ui.Box().Key("viewport").Style(style.Overflow(style.Clip)).Children(func() {
			at := ui.AnimateTo(func() float32 { return float32(start()) }, ui.Animation{Duration: 200 * time.Millisecond})
			lag := func() float32 { return min(1, max(-1, (float32(start())-at.Get())/float32(pager.size))) }
			ui.Box().Key("songs").Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(16), style.GapY(4),
				style.X(func() float32 { return lag() * 20 }), ui.LiveOpacity(func() float32 {
					v := lag()
					return 1 - 0.22*max(v, -v)
				})).Children(func() {
				ui.DynamicOn(start, func(first int) {
					for i := first; i < min(first+pager.size, len(shelf.Tracks)); i++ {
						a.songShelfRow(shelf, i, func() bool { return allowHover() && lag() == 0 })
					}
				})
			})
		})
	})
}

func (a *app) shelfPageButton(icon *ui.SVG, label, tooltip string, disabled func() bool) ui.Element {
	p := a.pal
	highlight := style.Background(p.hover)
	b := ui.ButtonBase().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999), style.TextColor(p.muted), style.Disabled(style.TextColor(radixSage(p.dark, 8))),
		style.Hover(highlight), style.FocusVisible(highlight), style.Pressed(style.Scale(0.9)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Pose: true})).
		Label(label).Tooltip(tooltip).Disabled(disabled)
	b.Children(func() { ui.Icon(icon).Style(style.Width(16), style.Height(16)) })
	return b
}

// Narrow corner quotes avoid the full-width opening quote's leading blank.
// Keep the original title in the model and accessibility label.
func songShelfTitle(title string) ui.Element {
	if rest, ok := strings.CutPrefix(title, "「"); ok {
		return ui.Text("｢" + strings.Replace(rest, "」", "｣", 1)).Label(title)
	}
	return ui.Text(title)
}

func shelfHasPlayable(shelf *qqmusic.SongShelf) bool {
	return len(shelf.Tracks) > 0 && shelf.Tracks[firstPlayable(shelf.Tracks)].Playable()
}

func (a *app) playSongShelf(shelf *qqmusic.SongShelf) {
	if !shelfHasPlayable(shelf) {
		return
	}
	if a.pl.Shuffle() {
		a.pl.ToggleShuffle()
	}
	a.pl.PlayQueue(shelf.Tracks, firstPlayable(shelf.Tracks))
}

func (a *app) playShelfSong(shelf *qqmusic.SongShelf, i int) {
	tr := &shelf.Tracks[i]
	if !tr.Playable() {
		return
	}
	if cur := a.pl.Current(); cur != nil && cur.ID == tr.ID {
		a.pl.TogglePlay()
		return
	}
	a.pl.PlayQueue(shelf.Tracks, i)
}

func (a *app) songShelfRow(shelf *qqmusic.SongShelf, i int, allowHover func() bool) {
	p := a.pal
	tr := &shelf.Tracks[i]
	cur := a.pl.Current()
	current := cur != nil && cur.ID == tr.ID
	row := ui.Row().Style(style.Height(76), style.Padding(6), style.Gap(3), style.Radius(8), style.Align(style.Center)).ContextMenu(a.songItems(tr, 0))
	hovered := (*hoverGlideTarget)(nil).background(row, p, func() bool { return current }, allowHover)
	row.Children(func() {
		b := ui.ButtonBase().Key("song").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(10), style.Align(style.Center)).Label(tr.Name).
			Disabled(!tr.Playable()).OnClick(func() { a.playShelfSong(shelf, i) })
		revealed := rowHoverReveal(b, hovered)
		if !tr.Playable() {
			b.Style(ui.LiveOpacity(0.42))
		}
		b.Children(func() {
			coverSlot := ui.Box().Style(style.Width(48), style.Height(48)).Style(style.Radius(6))
			overlayAlpha := ui.AnimateTo(func() float32 { return b2f(current || (revealed() && tr.Playable())) },
				ui.Animation{Duration: rowHoverFadeDuration})
			coverSlot.Children(func() {
				a.coverFill(tr.Album.PicURL, 120, 6)
				ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Background(radixBlack(5)), ui.LiveOpacity(overlayAlpha)).PassThrough(true).Children(func() {
					if current && a.pl.Playing() {
						a.nowPlayingBars(radixPaper)
					} else {
						ui.Icon(iconPlay).Style(style.Width(15), style.Height(15)).Style(style.TextColor(radixPaper))
					}
				})
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				name := p.text
				if current {
					name = radixGreen(p.dark, 11)
				}
				ui.Text(tr.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(name), style.SingleLine(true))
				ui.Text(tr.ArtistNames()).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
			})
		})
		a.rowLikeButton(tr, 14, p.muted, revealed)
	})
}

func (a *app) songShelfPage() {
	shelf := a.route.shelf
	if shelf == nil || a.profile == nil {
		a.centered("暂无歌曲推荐", nil)
		return
	}
	a.trackRows(shelf.Tracks, true, func() {
		ui.Column().Style(style.Padding(0, 12, 26, 12), style.Gap(8)).Children(func() {
			songShelfTitle(shelf.Title).Style(style.FontSize(28), style.FontWeight(700), style.LetterSpacing(-0.6), style.MaxLines(3), style.LineHeight(1.25))
			ui.Textf("%d 首歌曲", len(shelf.Tracks)).Style(style.FontSize(13), style.TextColor(a.pal.muted))
			pillButton(iconPlay, "播放全部", a.pal.accent, a.pal.onAccent).
				Style(style.AlignSelf(style.Start), style.Margin(8, 0, 0, 0)).Label("播放全部：" + shelf.Title).Disabled(!shelfHasPlayable(shelf)).
				OnClick(func() { a.playSongShelf(shelf) })
		})
	})
}

func (a *app) songShelfSkeleton(s shimmer) {
	columns := songShelfColumns(ui.Current().Size().Peek().Width)
	ui.Column().Style(style.Margin(28, 0, 0, 0), style.Gap(10)).Children(func() {
		s.text(19, 1.4).Style(style.Width(style.Percent(40)))
		ui.Box().Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(16), style.GapY(4)).Children(func() {
			for i := range columns * 2 {
				ui.Row().Key(i).Style(style.Height(76), style.Padding(6), style.Gap(10), style.Align(style.Center)).Children(func() {
					s.bone(6).Style(style.Width(48), style.Height(48))
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
						s.text(13.5, 1.3).Style(style.Width(style.Percent(boneWidth(i))))
						s.text(12, 1.3).Style(style.Width(style.Percent(45)))
					})
				})
			}
		})
	})
}
