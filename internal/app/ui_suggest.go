package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	query   string // what they are for
	items   []suggestion
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
	cancel  context.CancelFunc
	gen     uint64 // survives dismissal so an old reply cannot match a later identical query
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	gen, fetch := s.gen, searchSuggest
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := fetch(ctx, q)
		a.post(func() {
			a.finishSuggestions(gen, q, res, err)
		})
	})
}

func (a *app) finishSuggestions(gen uint64, q string, res qqmusic.Suggestions, err error) {
	s := &a.suggestions
	if gen != s.gen || q != s.query {
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.timer, s.cancel, s.loading, s.failed = nil, nil, false, err != nil
	s.items = suggestionList(res)
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.cancel != nil {
		s.cancel()
	}
	*s = suggestState{gen: s.gen + 1}
}

// suggestionList is the first ten suggestions, the kinds in the order
// QQ Music ranks them.
func suggestionList(res qqmusic.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Songs {
		key := suggestionKey("song", t.ID, t.MID)
		if key == "" {
			continue
		}
		byKind["songs"] = append(byKind["songs"], suggestion{key, t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: qqmusic.SearchSongs}})
	}
	for _, ar := range res.Artists {
		if ar.ID <= 0 {
			continue
		}
		byKind["artists"] = append(byKind["artists"], suggestion{suggestionKey("artist", ar.ID, ar.MID), ar.Name, "", "歌手",
			route{page: pageArtist, id: ar.ID}})
	}
	for _, al := range res.Albums {
		if al.ID <= 0 {
			continue
		}
		byKind["albums"] = append(byKind["albums"], suggestion{suggestionKey("album", al.ID, al.MID), al.Name, al.ArtistNames(), "专辑",
			route{page: pageAlbum, id: al.ID}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Creator.Nickname, "歌单",
			route{page: pagePlaylist, id: pl.ID}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "songs", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

func suggestionKey(kind string, id int64, mid string) string {
	if mid != "" {
		return kind + ":mid:" + mid
	}
	if id > 0 {
		return fmt.Sprint(kind, ":id:", id)
	}
	return ""
}

// searchField is the search field atop the sidebar, which suggests what
// its query may be after as it is typed, and, empty, lists the searches
// before.
func (a *app) searchField(c *ui.Context) {
	p := a.pal
	sp := a.sidebarColors(c)
	field := ui.Row(c.Key("search-field")).Height(32).PaddingX(10).Gap(7).Radius(9).AlignItems(ui.Center).Margin(0, 0, 14, 0)
	focused := c.Focused(a.searchBox)
	hovered := field.Hovered()
	bg, border := sp.searchBg, sp.searchBorder
	iconColor := p.faint
	if focused {
		bg, border = sp.searchFocusBg, p.accent.Alpha(0.55)
		iconColor = p.text
		field.Shadow(0, 0, 0, 3, p.accent.Alpha(0.18))
	} else if hovered {
		bg = sp.searchHoverBg
		iconColor = p.muted
	} else if strings.TrimSpace(a.query) != "" {
		iconColor = p.muted
	}
	motion := ui.Animation{Duration: 120 * time.Millisecond}
	field.Background(field.AnimateColor("bg", bg, motion)).Border(1, field.AnimateColor("border", border, motion))
	field.Children(func() {
		ui.Icon(c, iconSearch).Size(14, 14).TextColor(field.AnimateColor("icon", iconColor, motion))
		cb := ui.ComboboxBase(c.Key("search"), &a.query)
		in := cb.Input.Bind(&a.searchBox).Grow(1).MinWidth(0).
			Placeholder("搜索").FontSize(13).Label("搜索")
		q := strings.TrimSpace(a.query)
		s := &a.suggestions
		switch {
		case in.Focused() && cb.Open() && q != "":
			a.suggest(q)
		case s.query != "":
			a.dismissSuggestions()
		}
		// Empty, it lists the searches before, if any.
		if q == "" && len(a.settings.SearchHistory) == 0 {
			cb.SetOpen(false)
		}
		cb.Popup(func(panel ui.Element) {
			panel.AttachTo(field, ui.AnchorBottomStart, ui.AnchorTopStart).
				Width(field.Bounds().W).Padding(6).Margin(8, 0, 0, 0).Radius(12).
				Background(p.bg).Border(1, p.hairline).
				Shadow(0, 8, 24, -4, radixInk.Alpha(0.2))
			option := func(key, label string) ui.Element {
				row := cb.Item(key).MinHeight(36).Padding(6, 10).Gap(10).Radius(7).AlignItems(ui.Center).Label(label)
				if row.Highlighted() {
					row.Background(p.hover)
				}
				return row
			}
			if q == "" {
				panel.Label("搜索历史")
				ui.Row(c).Padding(2, 4, 2, 10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "搜索历史").FontSize(12).TextColor(p.muted).Grow(1)
					iconButton(c.Key("clear"), iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
				})
				_, windowHeight := c.Size()
				const popupChromeHeight = 80 // header, padding, and space around the popup
				const historyMaxHeight = 8 * 36
				height := min(float32(len(a.settings.SearchHistory))*36, historyMaxHeight, max(float32(36), windowHeight-field.Bounds().Y-field.Bounds().H-popupChromeHeight))
				scroll := ui.Scroll(c.Key("search-history")).Height(height).Padding(0, 12, 0, 0).TrackScroll(&a.historyScroll)
				if !scroll.Hovered() {
					scroll.DrawOver(func(painter *ui.Painter, r ui.Rect) {
						painter.Scrollbar(ui.Scrollbar{Box: r, View: r.H, Content: r.H + a.historyScroll.MaxY, Offset: a.historyScroll.Y}, ui.ScrollbarState{})
					})
				}
				scroll.Children(func() {
					for _, h := range a.settings.SearchHistory {
						option("history:"+h, h).Children(func() {
							ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
							ui.Text(c, h).FontSize(13).SingleLine().Shrink(1).MinWidth(0)
						})
					}
				})
				return
			}
			panel.Label("搜索建议")
			// The query first, which Enter searches as typed.
			option("query", "搜索“"+q+"”").Children(func() {
				ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted)
				ui.Text(c, "搜索“"+q+"”").FontSize(13).FontWeight(500).SingleLine().Shrink(1).MinWidth(0)
			})
			if s.query == q {
				for _, sg := range s.items {
					option(sg.key, sg.kind+"："+sg.name).Children(func() {
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, sg.name).FontSize(13).SingleLine()
							if sg.detail != "" {
								ui.Text(c, sg.detail).FontSize(11.5).TextColor(p.muted).SingleLine()
							}
						})
						ui.Text(c, sg.kind).FontSize(11.5).TextColor(p.faint)
					})
				}
			}
		})
		if key, ok := cb.Chosen(); ok {
			cb.SetOpen(false)
			a.choose(key, q)
		} else if in.Submitted() && q != "" {
			cb.SetOpen(false)
			a.search(q)
		}
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}
