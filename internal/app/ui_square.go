package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

var (
	readSquareTabs        = qqmusic.PlaylistSquareTabs
	readSquareAllTags     = qqmusic.PlaylistAllTags
	readSquareFeed        = qqmusic.PlaylistSquareFeed
	readCategoryBasic     = qqmusic.CategoryBasic
	readCategoryPlaylists = qqmusic.CategoryPlaylists
)

const (
	squareTabRecommendID = -1
	squareTabEditorialID = -2
	squareOfficialCatID  = 3317
	squareFeedSize       = 40
	squareCategorySize   = 60
)

type squareTabKey struct {
	id int64
	ai bool
}

type squareCategoryData struct {
	titleID int64
	items   []qqmusic.Playlist
	seen    map[int64]bool
	fetched int
	total   int
	lastID  string
	pageNum int
	page    paged
}

type squareState struct {
	gen         int
	tabs        []qqmusic.SquareTab
	tabsLoading bool
	tabsErr     string

	groups      []qqmusic.CategoryGroup
	tagsLoading bool
	tagsErr     string
	tagsOpen    bool
	tagsTrigger ui.Element

	activeID   int64
	activeName string
	activeAI   bool
	titleID    int64

	feedHead  []qqmusic.Playlist
	headSeen  map[int64]bool
	feedItems []qqmusic.Playlist
	feedSeen  map[int64]bool
	feedFrom  int
	feedLimit int
	feedPage  paged

	cats         map[squareTabKey]*squareCategoryData
	basics       map[int64]*qqmusic.CategoryInfo
	basicLoading map[int64]bool

	scrolls map[squareTabKey]*ui.ScrollState
}

func (a *app) squareEntry() {
	p := a.pal
	b := ui.ButtonBase().Key("open-square").Style(style.Height(30), style.Padding(0, 6, 0, 10), style.Gap(3), style.Radius(6), style.Align(style.Center)).FocusRing(false).Label("歌单广场")
	styleSquareButton(b, style.Transparent, p.muted, p.hover, p.text, false)
	b.Children(func() {
		ui.Text("歌单广场").Style(style.FontSize(12.5), style.FontWeight(500), style.SingleLine(true))
		ui.Icon(iconForward).Style(style.Width(13), style.Height(13))
	})
	b.OnClick(a.action(func() {
		a.open(route{page: pageSquare})
	}))
}

func (a *app) ensureSquareInit() {
	if a.square.activeID == 0 {
		a.square.activeID = -1
		a.square.titleID = -1
		a.square.activeName = "推荐"
	}
	if a.square.cats == nil {
		a.square.cats = map[squareTabKey]*squareCategoryData{}
	}
	if a.square.basics == nil {
		a.square.basics = map[int64]*qqmusic.CategoryInfo{}
	}
	if a.square.basicLoading == nil {
		a.square.basicLoading = map[int64]bool{}
	}
	if a.square.scrolls == nil {
		a.square.scrolls = map[squareTabKey]*ui.ScrollState{}
	}
}

func (a *app) squareScrollState() *ui.ScrollState {
	a.ensureSquareInit()
	key := squareTabKey{id: a.square.activeID, ai: a.square.activeAI}
	st := a.square.scrolls[key]
	if st == nil {
		st = ui.NewScrollState()
		a.square.scrolls[key] = st
	}
	return st
}

func (a *app) loadSquare() {
	a.ensureSquareInit()
	a.loadSquareTabs()
	a.loadSquareAllTags()
	a.loadSquareCategoryBasic(squareOfficialCatID)
	if a.square.activeID < 0 {
		if !a.square.feedPage.loaded && !a.square.feedPage.loading {
			a.loadMoreSquareFeed()
		}
		return
	}
	a.loadSquareCategoryBasic(a.square.titleID)
	a.ensureSquareCategoryLoaded(squareTabKey{id: a.square.activeID, ai: a.square.activeAI}, a.square.titleID)
}

func (a *app) loadSquareTabs() {
	if len(a.square.tabs) > 0 || a.square.tabsLoading {
		return
	}
	a.square.tabsLoading, a.square.tabsErr = true, ""
	gen := a.square.gen
	fetch := readSquareTabs
	go func() {
		tabs, err := fetch()
		a.post(func() {
			if a.square.gen != gen {
				return
			}
			a.square.tabsLoading = false
			if err != nil {
				a.square.tabsErr = "分类标签加载失败"
				return
			}
			a.square.tabs = tabs
		})
	}()
}

func (a *app) loadSquareAllTags() {
	if len(a.square.groups) > 0 || a.square.tagsLoading {
		return
	}
	a.square.tagsLoading, a.square.tagsErr = true, ""
	gen := a.square.gen
	fetch := readSquareAllTags
	go func() {
		groups, err := fetch()
		a.post(func() {
			if a.square.gen != gen {
				return
			}
			a.square.tagsLoading = false
			if err != nil {
				a.square.tagsErr = "全部分类加载失败"
				return
			}
			a.square.groups = groups
		})
	}()
}

func (a *app) loadMoreSquareFeed() {
	if a.square.feedPage.loading {
		return
	}
	a.square.feedPage.loading, a.square.feedPage.err = true, ""
	gen := a.square.gen
	from := a.square.feedFrom
	includeHead := from == 0
	fetch := readSquareFeed
	go func() {
		page, err := fetch(from, squareFeedSize, includeHead)
		a.post(func() {
			if a.square.gen != gen {
				return
			}
			a.square.feedPage.loading = false
			if err != nil {
				a.square.feedPage.err = "歌单加载失败"
				return
			}
			if a.square.headSeen == nil {
				a.square.headSeen = map[int64]bool{}
			}
			if a.square.feedSeen == nil {
				a.square.feedSeen = map[int64]bool{}
			}
			if includeHead {
				for _, pl := range page.Head {
					if pl.ID > 0 && !a.square.headSeen[pl.ID] {
						a.square.headSeen[pl.ID] = true
						a.square.feedHead = append(a.square.feedHead, pl)
					}
				}
			}
			for _, pl := range page.Items {
				if pl.ID > 0 && !a.square.feedSeen[pl.ID] {
					a.square.feedSeen[pl.ID] = true
					a.square.feedItems = append(a.square.feedItems, pl)
				}
			}
			a.square.feedFrom = from + len(page.Items)
			if page.Limit > 0 {
				a.square.feedLimit = page.Limit
			}
			a.square.feedPage.loaded = true
			a.square.feedPage.more = page.HasMore && len(page.Items) > 0 &&
				(a.square.feedLimit == 0 || a.square.feedFrom < a.square.feedLimit)
		})
	}()
}

func (a *app) selectSquareCategory(catID, titleID int64, name string, ai bool) {
	a.ensureSquareInit()
	a.square.tagsOpen = false
	if catID <= 0 {
		id := catID
		if id == 0 {
			id = squareTabRecommendID
			name = "推荐"
		} else if id == squareTabEditorialID && name == "" {
			name = "编辑精选"
		}
		a.square.activeID, a.square.titleID, a.square.activeName, a.square.activeAI = id, id, name, false
		if !a.square.feedPage.loaded && !a.square.feedPage.loading {
			a.loadMoreSquareFeed()
		}
		return
	}
	if titleID <= 0 {
		titleID = catID
	}
	a.square.activeID = catID
	a.square.titleID = titleID
	a.square.activeName = name
	a.square.activeAI = ai
	a.loadSquareCategoryBasic(titleID)
	a.ensureSquareCategoryLoaded(squareTabKey{id: catID, ai: ai}, titleID)
}

func (a *app) loadSquareCategoryBasic(titleID int64) {
	if titleID <= 0 || a.square.basics[titleID] != nil || a.square.basicLoading[titleID] {
		return
	}
	a.square.basicLoading[titleID] = true
	gen := a.square.gen
	fetch := readCategoryBasic
	go func() {
		info, err := fetch(titleID)
		a.post(func() {
			if a.square.gen != gen {
				return
			}
			delete(a.square.basicLoading, titleID)
			if err != nil {
				return
			}
			a.square.basics[titleID] = &info
		})
	}()
}

func (a *app) ensureSquareCategoryLoaded(key squareTabKey, titleID int64) {
	cat := a.square.cats[key]
	if cat == nil {
		cat = &squareCategoryData{titleID: titleID, seen: map[int64]bool{}}
		a.square.cats[key] = cat
	}
	if !cat.page.loaded && !cat.page.loading {
		a.loadMoreSquareCategory(key)
	}
}

func (a *app) loadMoreSquareCategory(key squareTabKey) {
	cat := a.square.cats[key]
	if cat == nil || cat.page.loading {
		return
	}
	cat.page.loading, cat.page.err = true, ""
	gen := a.square.gen
	titleID := cat.titleID
	if titleID <= 0 {
		titleID = key.id
	}
	pageNum := cat.pageNum
	lastID := cat.lastID
	fetch := readCategoryPlaylists
	go func() {
		page, err := fetch(key.id, titleID, pageNum, lastID, squareCategorySize, key.ai)
		a.post(func() {
			if a.square.gen != gen || a.square.cats[key] != cat {
				return
			}
			cat.page.loading = false
			if err != nil {
				cat.page.err = "歌单加载失败"
				return
			}
			if cat.seen == nil {
				cat.seen = map[int64]bool{}
			}
			added := 0
			for _, pl := range page.Items {
				if pl.ID > 0 && !cat.seen[pl.ID] {
					cat.seen[pl.ID] = true
					cat.items = append(cat.items, pl)
					added++
				}
			}
			cat.fetched += len(page.Items)
			if page.Total > 0 {
				cat.total = page.Total
			}
			cat.page.loaded = true
			if key.ai {
				cat.pageNum = pageNum + 1
				cat.page.more = page.HasMore && added > 0
			} else {
				cat.lastID = page.LastID
				cat.page.more = page.HasMore && added > 0 && (cat.total == 0 || cat.fetched < cat.total)
			}
		})
	}()
}

func (a *app) squareSubTags(titleID int64) []qqmusic.CategoryTag {
	info := a.square.basics[titleID]
	if info == nil || len(info.Children) == 0 {
		return nil
	}
	hasParent := false
	for _, ch := range info.Children {
		if ch.ID == titleID {
			hasParent = true
			break
		}
	}
	if hasParent {
		return info.Children
	}
	out := make([]qqmusic.CategoryTag, 0, len(info.Children)+1)
	out = append(out, qqmusic.CategoryTag{ID: titleID, Name: "全部"})
	out = append(out, info.Children...)
	return out
}

func (a *app) squareActiveTitleLabel() string {
	if info := a.square.basics[a.square.titleID]; info != nil && info.Name != "" {
		return info.Name
	}
	for _, g := range a.square.groups {
		for _, t := range g.Tags {
			if t.ID == a.square.titleID {
				return t.Name
			}
		}
	}
	return a.square.activeName
}

func (a *app) squareDisplayTabs() []qqmusic.SquareTab {
	rec := qqmusic.SquareTab{ID: squareTabRecommendID, Name: "推荐", Type: 1}
	official := qqmusic.SquareTab{ID: squareOfficialCatID, Name: "官方歌单", Type: 3}
	editorial := qqmusic.SquareTab{ID: squareTabEditorialID, Name: "编辑精选", Type: 1}

	var childIDs map[int64]bool
	var childNames map[string]bool
	if info := a.square.basics[squareOfficialCatID]; info != nil && len(info.Children) > 0 {
		childIDs = make(map[int64]bool, len(info.Children))
		childNames = make(map[string]bool, len(info.Children))
		for _, ch := range info.Children {
			if ch.ID != squareOfficialCatID {
				childIDs[ch.ID] = true
				childNames[ch.Name] = true
			}
		}
	}

	var rest []qqmusic.SquareTab
	for _, tab := range a.square.tabs {
		switch {
		case tab.IsRecommend():
			if tab.Name != "" {
				rec.Name = tab.Name
			}
		case tab.ID == squareOfficialCatID:
			official = tab
		case tab.ID == squareTabEditorialID:
		case childIDs[tab.ID] || childNames[tab.Name]:
		default:
			rest = append(rest, tab)
		}
	}
	out := make([]qqmusic.SquareTab, 0, 3+len(rest))
	out = append(out, rec, official, editorial)
	out = append(out, rest...)
	return out
}

func (a *app) squareTabMatches(tab qqmusic.SquareTab) bool {
	if tab.ID == squareTabRecommendID {
		return a.square.activeID == squareTabRecommendID
	}
	if tab.ID == squareTabEditorialID {
		return a.square.activeID == squareTabEditorialID
	}
	return a.square.activeID > 0 && a.square.titleID == tab.ID
}

func (a *app) squarePage() {
	a.ensureSquareInit()
	top, bottom := a.insets()
	s := a.pageShimmer()
	ui.DynamicOn(func() squareTabKey {
		a.viewRevision()
		return squareTabKey{id: a.square.activeID, ai: a.square.activeAI}
	}, func(key squareTabKey) {
		scroll := a.squareScrollState()
		a.setPageScroll(scroll)
		ui.ScrollView().Key(key).TrackScroll(scroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
			a.heading("歌单广场", "")
			a.squareTabBar(s)
			ui.Dynamic(func() {
				a.viewRevision()
				switch {
				case key.id == squareTabEditorialID:
					a.squareEditorialContent(s)
				case key.id <= 0:
					a.squareRecommendContent(s)
				default:
					a.squareCategoryContent(s)
				}
			})
		})
	})
}

func (a *app) squareTabBar(s shimmer) {
	ui.Row().Key("tabs-row").Style(style.Align(style.Start), style.Gap(10), style.Margin(func() style.Edges {
		a.viewRevision()
		if a.square.activeID > 0 && len(a.squareSubTags(a.square.titleID)) > 0 {
			return style.Pad(0, 0, 10, 0)
		}
		return style.Pad(0, 0, 20, 0)
	})).Children(func() {
		ui.Row().Key("tabs").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Wrap(true), style.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				a.viewRevision()
				tabs := a.squareDisplayTabs()
				matchedTab := false
				for _, tab := range tabs {
					selected := a.squareTabMatches(tab)
					if selected {
						matchedTab = true
					}
					a.squareTabPill(tab.Name, selected).Key(tab.ID).OnClick(a.action(func() {
						if tab.ID == squareTabRecommendID || tab.ID == squareTabEditorialID {
							a.selectSquareCategory(tab.ID, tab.ID, tab.Name, false)
						} else {
							a.selectSquareCategory(tab.ID, tab.ID, tab.Name, tab.IsAI())
						}
					}))
				}
				if a.square.tabsLoading && len(a.square.tabs) == 0 {
					for _, w := range []float32{64, 54, 54, 54} {
						s.bone(15).Style(style.Width(w), style.Height(30))
					}
				}
				if a.square.activeID > 0 && !matchedTab {
					label := a.squareActiveTitleLabel()
					if label != "" {
						a.squareTabPill(label, true).Key(a.square.titleID).OnClick(a.action(func() {
							a.selectSquareCategory(a.square.titleID, a.square.titleID, label, a.square.activeAI)
						}))
					}
				}
			})
		})
		a.squareAllTagsButton(s)
	})

	ui.Dynamic(func() {
		a.viewRevision()
		subTags := a.squareSubTags(a.square.titleID)
		if a.square.activeID <= 0 || len(subTags) == 0 {
			return
		}
		ui.Row().Key("sub-tags").Style(style.Wrap(true), style.Gap(6), style.Margin(0, 0, 18, 0)).Children(func() {
			for _, ch := range subTags {
				selected := ch.ID == a.square.activeID
				a.squareSubChip(ch.Name, selected).Key(ch.ID).OnClick(a.action(func() {
					ai := a.square.activeAI || ch.IsAI()
					a.selectSquareCategory(ch.ID, a.square.titleID, ch.Name, ai)
				}))
			}
		})
	})
}

func (a *app) squareTabPill(label string, selected bool) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Style(style.Height(30), style.Padding(0, 13, 0, 13), style.Radius(999), style.Align(style.Center)).
		FocusRing(false).Label(label)
	bg, fg, weight := style.Transparent, p.muted, 500
	if selected {
		bg, fg, weight = radixGreen(p.dark, 3), radixGreen(p.dark, 11), 600
	}
	styleSquareButton(b, bg, fg, p.hover, p.text, selected)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(style.Weight(weight)), style.SingleLine(true))
	})
	return b
}

func (a *app) squareSubChip(label string, selected bool) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Style(style.Height(26), style.Padding(0, 11, 0, 11), style.Radius(999), style.Align(style.Center)).
		FocusRing(false).Label(label)
	bg, fg, weight := style.Transparent, p.muted, 500
	if selected {
		bg, fg, weight = p.hover.Over(p.bg), p.text, 600
	}
	styleSquareButton(b, bg, fg, p.hover, p.text, selected)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Weight(weight)), style.SingleLine(true))
	})
	return b
}

func (a *app) squareAllTagsButton(s shimmer) {
	c := ui.Current()
	p := a.pal
	b := ui.ButtonBase().Key("all-tags-button").Ref(&a.square.tagsTrigger).
		Style(style.Height(30), style.Padding(0, 10, 0, 11), style.NoShrink(true), style.Gap(5), style.Radius(999), style.Align(style.Center)).FocusRing(false).Label("全部分类")
	open := ui.NewSignal(a.square.tagsOpen)
	ui.Watch(open.Get, func(value, _ bool) { a.square.tagsOpen = value })
	bg := func(fallback style.Color) func() style.Color {
		return func() style.Color {
			if open.Get() {
				return p.press.Over(p.bg)
			}
			return fallback
		}
	}
	b.Style(style.BorderWidth(0.5), style.BorderColor(p.hairline), style.Background(bg(style.Transparent)),
		style.TextColor(func() style.Color {
			if open.Get() {
				return p.text
			}
			return p.muted
		}),
		style.Dynamic(func() style.Attr {
			hover := style.Of(style.Background(bg(p.hover)()), style.TextColor(p.text))
			return style.Of(style.Hover(hover), style.FocusVisible(hover))
		}),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}),
	)
	b.Children(func() {
		ui.Icon(iconGrid).Style(style.Width(13), style.Height(13))
		ui.Text("全部分类").Style(style.FontSize(12.5), style.FontWeight(500), style.SingleLine(true))
		ui.Icon(iconDown).Style(style.Width(11), style.Height(11), style.Rotate(func() float32 {
			if open.Get() {
				return 180
			}
			return 0
		}), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Pose: true}))
	})
	b.OnClick(func() {
		show := !open.Peek()
		if show {
			a.loadSquareAllTags()
		}
		open.Set(show)
	})

	pop := popoverColors(p.dark)
	ui.PopoverBase(b, open, func(panel ui.Element) {
		panel.Key("square-tags-popover").Style(style.Width(func() style.Length {
			inner := c.Size().Get().Width - sidebarWidth - 2*pagePad
			return style.Px(min(float32(580), max(340, inner)))
		}), style.MaxHeight(func() style.Length {
			return style.Px(min(float32(430), max(220, c.Size().Get().Height-220)))
		}), style.Radius(14), style.Background(pop.fill), style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{Y: 14, Blur: 36, Spread: -8, Color: p.cardShade}), style.TextColor(p.text)).Label("全部分类列表").
			Focusable().FocusRing(false).AutoFocus()

		ui.Dynamic(func() {
			a.viewRevision()
			if a.square.tagsLoading && len(a.square.groups) == 0 {
				ui.Column().Style(style.Padding(18, 20), style.Gap(12)).Children(func() {
					for i := range 4 {
						ui.Row().Key(i).Style(style.Gap(12), style.Align(style.Center)).Children(func() {
							s.text(12, 1.3).Style(style.Width(36))
							s.bone(13).Style(style.Height(26), style.Grow(1))
						})
					}
				})
				return
			}
			if a.square.tagsErr != "" && len(a.square.groups) == 0 {
				ui.Column().Style(style.Padding(24), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
					ui.Text(a.square.tagsErr).Style(style.FontSize(12.5), style.TextColor(p.muted))
					ui.Button("重试").Key("retry-tags").OnClick(a.action(a.loadSquareAllTags))
				})
				return
			}

			ui.ScrollView().Key("tags-scroll").Style(style.Grow(1), style.Padding(16, 20)).Children(func() {
				for gi, g := range a.square.groups {
					if gi > 0 {
						ui.Box().Style(style.Height(0.5), style.Margin(10, 0), style.Background(p.hairline))
					}
					ui.Row().Key(gi).Style(style.Align(style.Start), style.Gap(12)).Children(func() {
						ui.Text(g.Name).Style(style.Width(44), style.Padding(4, 0), style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted), style.SingleLine(true))
						ui.Row().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Wrap(true), style.Gap(6)).Children(func() {
							for _, tag := range g.Tags {
								selected := a.square.activeID > 0 && (a.square.titleID == tag.ID || a.square.activeID == tag.ID)
								a.squareAllTagChip(tag.Name, selected).Key(tag.ID).OnClick(a.action(func() {
									open.Set(false)
									a.selectSquareCategory(tag.ID, tag.ID, tag.Name, tag.IsAI())
								}))
							}
						})
					})
				}
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: style.End, Offset: 8})
}

func (a *app) squareAllTagChip(label string, selected bool) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Style(style.Height(26), style.Padding(0, 10, 0, 10), style.Radius(999), style.Align(style.Center)).
		FocusRing(false).Label(label)
	bg, fg, weight := style.Transparent, p.text, 450
	if selected {
		bg, fg, weight = radixGreen(p.dark, 3), radixGreen(p.dark, 11), 600
	}
	styleSquareButton(b, bg, fg, p.hover, p.text, selected)
	b.Children(func() {
		ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(style.Weight(weight)), style.SingleLine(true))
	})
	return b
}

func styleSquareButton(b ui.Element, bg, fg, hover, hoverText style.Color, selected bool) {
	b.Style(style.Background(bg), style.TextColor(fg),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true}))
	if !selected {
		b.Style(style.Hover(style.Background(hover), style.TextColor(hoverText)),
			style.FocusVisible(style.Background(hover), style.TextColor(hoverText)))
	}
}

func (a *app) squareEditorialContent(s shimmer) {
	cols := a.columns(168)
	if len(a.square.feedHead) == 0 {
		if a.square.feedPage.loading {
			a.playlistCardsSkeleton(s, cols*2, 168, false)
			return
		}
		if a.square.feedPage.err != "" {
			a.squareError(a.square.feedPage.err, a.loadMoreSquareFeed)
			return
		}
		if a.square.feedPage.loaded {
			a.empty("暂无歌单")
		}
		return
	}

	ui.Box().Key("head-grid").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range a.square.feedHead {
			a.playlistCard(&a.square.feedHead[i])
		}
	})
}

func (a *app) squareRecommendContent(s shimmer) {
	cols := a.columns(168)
	if len(a.square.feedItems) == 0 {
		if a.square.feedPage.loading {
			a.playlistCardsSkeleton(s, cols*2, 168, false)
			return
		}
		if a.square.feedPage.err != "" {
			a.squareError(a.square.feedPage.err, a.loadMoreSquareFeed)
			return
		}
		if a.square.feedPage.loaded {
			a.empty("暂无歌单")
		}
		return
	}

	ui.Box().Key("feed-grid").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range a.square.feedItems {
			a.playlistCard(&a.square.feedItems[i])
		}
	})
	a.pageFoot(&a.square.feedPage, a.loadMoreSquareFeed)
}

func (a *app) squareCategoryContent(s shimmer) {
	key := squareTabKey{id: a.square.activeID, ai: a.square.activeAI}
	cat := a.square.cats[key]
	cols := a.columns(168)
	if cat == nil || (len(cat.items) == 0 && cat.page.loading) {
		a.playlistCardsSkeleton(s, cols*2, 168, false)
		return
	}
	if len(cat.items) == 0 {
		if cat.page.err != "" {
			a.squareError(cat.page.err, func() { a.loadMoreSquareCategory(key) })
			return
		}
		if cat.page.loaded {
			a.empty("暂无歌单")
		}
		return
	}

	ui.Box().Key("cat-grid").Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range cat.items {
			a.playlistCard(&cat.items[i])
		}
	})
	a.pageFoot(&cat.page, func() { a.loadMoreSquareCategory(key) })
}

func (a *app) squareError(msg string, retry func()) {
	ui.Column().Style(style.Padding(64, 0), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
		ui.Text(msg).Style(style.FontSize(13), style.TextColor(a.pal.muted))
		if retry != nil {
			ui.Button("重试").Key("retry").OnClick(a.action(func() {
				retry()
			}))
		}
	})
}
