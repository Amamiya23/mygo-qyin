package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

const sidebarWidth = 232

func (a *app) view(c *ui.Context) {
	t := *c.Theme()
	a.pal = paletteFor(&t)
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	c.SetTheme(&t)

	if a.cacheMoving {
		a.cacheMigrationView(c)
		return
	}

	a.shortcuts(c)

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	settingsFocused := a.route.page == pageSettings && !a.nowPlaying && a.settingsPane.FocusWithin(c)
	if !c.Focused(a.searchBox) && !settingsFocused && !a.lyricsSizeOpen && !a.lyricsSizeTrigger.Focused(c) && !a.square.tagsOpen && !a.square.tagsTrigger.Focused(c) {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen, npSettled := a.npState(c)
	if npOpen || a.pl.Current() == nil {
		a.queueOpen = false
	}
	if !a.nowPlaying || a.npPane != paneStage {
		a.stageStyleOpen = false
	}
	if !npOpen || a.npPane != paneLyrics {
		a.lyricsSizeOpen = false
	}
	if a.route.page != pageSquare || npOpen {
		a.square.tagsOpen = false
	}
	root.Children(func() {
		page := ui.Row(c).Fill().AlignItems(ui.Stretch)
		page.Children(func() {
			if npOpen && npSettled {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageStates, navScroll),
				// so it shows again as it was.
				return
			}
			side := ui.Column(c).Width(sidebarWidth)
			switch {
			case a.settings.sidebarVibrancy() == mygo.VibrancyNone:
				side.Background(radixGray(p.dark, 3))
			case !c.Vibrancy():
				side.Background(p.sidebar)
			case a.acrylicSidebar(c):
				// Neutral frost quiets the desktop's color without adding a
				// green cast, while leaving the system acrylic visible beneath.
				side.Background(radixGray(p.dark, 2).Alpha(0.5))
			}
			side.Children(func() { a.sidebar(c) })
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			ui.Box(c.Key("main")).Grow(1).Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(a.sidebarColors(c).divider).Children(func() {
				a.content(c)
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop(c)
				a.playerBar(c)
			})
		})
		a.nowPlayingLayer(c, npOpen, npSettled)
	})
	a.loginDialog(c)
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	a.toastViewport(c, npOpen)
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying = false
		a.searchBox.Focus(c)
	})
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, func() { a.nowPlaying = false })
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	a.queueOpen = false
	if r == a.route {
		return
	}
	a.history, a.forward = append(a.history, a.route), nil
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	a.queueOpen = false
	if a.route.page == pageSquare && r.page != pageSquare {
		a.square.tagsOpen = false
	}
	a.route = r
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.load(r)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
		if r.tab == 1 && a.isLikedPlaylist(r.id) {
			a.loadLikedAlbums(false)
		}
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageUser:
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	case pagePurchased:
		a.loadPurchased(r.tab, false)
	case pageSettings:
		a.measureCache()
	case pageSquare:
		a.loadSquare()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
}

func (a *app) sidebar(c *ui.Context) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	side := ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow()
	glide := hoverGlide(c, side, a.sidebarColors(c).hoverFill, 8, 220*time.Millisecond, 0, 0)
	side.Children(func() {
		a.searchField(c)

		nav := ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4)
		allowHover := scrollHoverAllowed(c, nav, a.navScroll.Y)
		nav.Children(func() {
			a.navItem(c, iconHome, "首页", route{page: pageHome}, allowHover, glide)
			a.navItem(c, iconDaily, "每日推荐", route{page: pageDaily}, allowHover, glide)
			a.navItem(c, iconRadio, "电台", route{page: pageFM}, allowHover, glide)
			a.navItem(c, iconCharts, "排行榜", route{page: pageCharts}, allowHover, glide)
			a.navItem(c, iconPurchased, "已购音乐", route{page: pagePurchased, tab: purchasedAlbums}, allowHover, glide)
			if a.searched.query != "" {
				a.navItem(c, iconSearch, "搜索结果", a.searched, allowHover, glide)
			}
			a.myPlaylists(c, "我的歌单", a.mine, true, &a.mineCollapsed, allowHover, glide)
			a.myPlaylists(c, "收藏的歌单", a.saved, false, &a.savedCollapsed, allowHover, glide)
		})
		if glide.active || glide.anchor {
			glide.clip, glide.hasClip = nav.LayoutBounds(), true
		}

		a.sidebarUpdateButton(c)
		a.navItem(c, iconSettings, "设置", route{page: pageSettings}, true, glide)
		a.accountRow(c, glide)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route, allowHover bool, glide *hoverGlideTarget) {
	p := a.pal
	selected := a.route.page == r.page && !a.nowPlaying
	b := ui.ButtonBase(c.Key(label)).Height(34).PaddingX(9).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	glide.row(b, selected, allowHover && b.Hovered())
	fg := a.styleSidebarItem(c, b, selected, allowHover)
	color := fg
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(color)
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(fg)
	})
	if b.Clicked() {
		if r.page == pageSettings {
			a.openSettings()
		} else {
			a.open(r)
		}
	}
}

// styleSidebarItem gives navigation and playlists the same selection cue,
// distinct from hover across solid, Mica and Acrylic surfaces.
func (a *app) styleSidebarItem(c *ui.Context, b ui.Element, selected, allowHover bool) ui.Color {
	p := a.pal
	bg := ui.Transparent
	if selected {
		bg = a.sidebarColors(c).selectedBg
	}
	// Keep the existing inset without drawing a frame around the selection.
	b.Selected(selected).Border(1, ui.Transparent).Background(bg)
	if selected {
		return p.text
	}
	return sidebarForeground(b, p, p.muted.Mix(p.text, 0.22), allowHover)
}

func sidebarForeground(b ui.Element, p palette, resting ui.Color, allowHover bool) ui.Color {
	if b.FocusVisible() || (allowHover && b.Hovered()) {
		resting = p.text
	}
	return b.AnimateColor("fg", resting, ui.Animation{Duration: 120 * time.Millisecond})
}

type sidebarPalette struct {
	hoverFill     ui.Color
	selectedBg    ui.Color
	accountOpenBg ui.Color
	searchBg      ui.Color
	searchHoverBg ui.Color
	searchBorder  ui.Color
	searchFocusBg ui.Color
	divider       ui.Color
}

// sidebarColors returns material-aware neutral overlays for solid, Mica and
// Acrylic sidebars in both light and dark appearances.
func (a *app) sidebarColors(c *ui.Context) sidebarPalette {
	dark := a.pal.dark
	vibrancy := a.settings.sidebarVibrancy()
	solid := vibrancy == mygo.VibrancyNone || !c.Vibrancy()
	acrylic := !solid && runtime.GOOS == "windows" && vibrancy == mygo.VibrancyAcrylic

	if !dark {
		switch {
		case solid:
			return sidebarPalette{
				hoverFill:     radixInk.Alpha(0.05),
				selectedBg:    radixInk.Alpha(0.095),
				accountOpenBg: radixInk.Alpha(0.065),
				searchBg:      radixPaper.Alpha(0.82),
				searchHoverBg: radixPaper.Alpha(0.92),
				searchBorder:  radixInk.Alpha(0.10),
				searchFocusBg: radixPaper,
				divider:       radixInk.Alpha(0.08),
			}
		case acrylic:
			return sidebarPalette{
				hoverFill:     radixInk.Alpha(0.065),
				selectedBg:    radixInk.Alpha(0.11),
				accountOpenBg: radixInk.Alpha(0.075),
				searchBg:      radixInk.Alpha(0.055),
				searchHoverBg: radixInk.Alpha(0.085),
				searchBorder:  radixInk.Alpha(0.11),
				searchFocusBg: radixPaper.Alpha(0.65),
				divider:       radixInk.Alpha(0.07),
			}
		default: // Mica and macOS translucent sidebar
			return sidebarPalette{
				hoverFill:     radixInk.Alpha(0.055),
				selectedBg:    radixInk.Alpha(0.10),
				accountOpenBg: radixInk.Alpha(0.07),
				searchBg:      radixPaper.Alpha(0.74),
				searchHoverBg: radixPaper.Alpha(0.88),
				searchBorder:  radixInk.Alpha(0.10),
				searchFocusBg: radixPaper,
				divider:       radixInk.Alpha(0.07),
			}
		}
	}

	switch {
	case solid:
		return sidebarPalette{
			hoverFill:     radixPaper.Alpha(0.065),
			selectedBg:    radixPaper.Alpha(0.115),
			accountOpenBg: radixPaper.Alpha(0.08),
			searchBg:      radixPaper.Alpha(0.06),
			searchHoverBg: radixPaper.Alpha(0.085),
			searchBorder:  radixPaper.Alpha(0.09),
			searchFocusBg: radixGray(true, 1),
			divider:       radixPaper.Alpha(0.08),
		}
	case acrylic:
		return sidebarPalette{
			hoverFill:     radixPaper.Alpha(0.075),
			selectedBg:    radixPaper.Alpha(0.125),
			accountOpenBg: radixPaper.Alpha(0.09),
			searchBg:      radixPaper.Alpha(0.075),
			searchHoverBg: radixPaper.Alpha(0.10),
			searchBorder:  radixPaper.Alpha(0.10),
			searchFocusBg: radixGray(true, 1).Alpha(0.56),
			divider:       radixPaper.Alpha(0.075),
		}
	default: // Mica and macOS translucent sidebar
		return sidebarPalette{
			hoverFill:     radixPaper.Alpha(0.07),
			selectedBg:    radixPaper.Alpha(0.12),
			accountOpenBg: radixPaper.Alpha(0.085),
			searchBg:      radixPaper.Alpha(0.065),
			searchHoverBg: radixPaper.Alpha(0.09),
			searchBorder:  radixPaper.Alpha(0.09),
			searchFocusBg: radixGray(true, 1).Alpha(0.72),
			divider:       radixPaper.Alpha(0.075),
		}
	}
}

func (a *app) acrylicSidebar(c *ui.Context) bool {
	return runtime.GOOS == "windows" && a.settings.sidebarVibrancy() == mygo.VibrancyAcrylic && c.Vibrancy()
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	top = topBar(c)
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	edge.Opacity(edgeShown(edge, a.underTop))
	if len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(20).Height(topBar(c)).AlignItems(ui.Center).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, "前进").Clicked() {
				a.goForward()
			}
		})
	}
}

func (a *app) content(c *ui.Context) {
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	switch a.route.page {
	case pageHome:
		a.homePage(c)
	case pageDaily:
		a.dailyPage(c)
	case pageCharts:
		a.chartsPage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		a.searchPage(c)
	case pageFM:
		a.fmPage(c)
	case pageArtist:
		a.artistPage(c)
	case pageAlbum:
		a.albumPage(c)
	case pageUser:
		a.userPage(c)
	case pagePodcast:
		a.podcastPage(c)
	case pagePodcasts:
		a.podcastsPage(c)
	case pagePurchased:
		a.purchasedPage(c)
	case pageSettings:
		a.settingsPage(c)
	case pageSongShelf:
		a.songShelfPage(c)
	case pageSquare:
		a.squarePage(c)
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
		}
	})
}

// Loading what the pages show.

var (
	homeFeatured    = qqmusic.FeaturedPlaylists
	homeCharts      = qqmusic.Charts
	homeDaily       = qqmusic.DailySongs
	homeRecommended = qqmusic.RecommendedPlaylists
)

type homeLoad struct {
	gen              int
	at               time.Time
	pending          int
	cataloguePending int
	catalogueOK      bool
}

func (h *homeLoad) answered(a *app, apply func(), err error, catalogue bool) {
	if h.gen != a.homeGen {
		return
	}
	if err == nil {
		apply()
	}
	if catalogue {
		h.cataloguePending--
		h.catalogueOK = h.catalogueOK || err == nil
		if h.cataloguePending == 0 {
			if h.catalogueOK {
				a.homeAt = h.at
			} else if len(a.featured) == 0 && len(a.charts) == 0 {
				a.homeErr = "无法连接 QQ 音乐，请检查网络"
			}
		}
	}
	h.pending--
	a.homeLoading = h.pending > 0
}

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	a.homeGen++
	a.loadSongShelves()
	signedIn := a.profile != nil
	h := &homeLoad{gen: a.homeGen, at: time.Now(), pending: 3, cataloguePending: 2}
	if signedIn {
		h.pending++
	}
	featured, charts, daily, recommended := homeFeatured, homeCharts, homeDaily, homeRecommended
	go func() {
		lists, err := featured(30)
		a.post(func() { h.answered(a, func() { a.featured = lists }, err, true) })
	}()
	go func() {
		lists, err := charts()
		a.post(func() { h.answered(a, func() { a.charts = lists }, err, true) })
	}()
	go func() {
		songs, err := daily()
		a.post(func() { h.answered(a, func() { a.daily = songs }, err, false) })
	}()
	if signedIn {
		go func() {
			lists, err := recommended()
			a.post(func() { h.answered(a, func() { a.recPlaylists = lists }, err, false) })
		}()
	}
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

func firstPlayable(tracks []qqmusic.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}
