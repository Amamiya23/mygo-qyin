package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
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
func (a *app) searchField() {
	c := ui.Current()
	if a.searchDraft == nil {
		a.searchDraft = ui.NewSignal(a.query)
	}
	if a.historyScroll == nil {
		a.historyScroll = ui.NewScrollState()
	}
	p, sp := a.pal, a.sidebarColors(c)
	field := ui.Row().Key("search-field").Style(
		style.Height(32), style.Padding(0, 10), style.Gap(7), style.Radius(9), style.Align(style.Center), style.Margin(0, 0, 14, 0),
		style.Background(sp.searchBg), style.BorderWidth(1), style.BorderColor(sp.searchBorder),
		style.Hover(style.Background(sp.searchHoverBg)),
		style.FocusWithin(style.Background(sp.searchFocusBg), style.BorderColor(p.accent.Alpha(0.55)),
			style.Shadow(style.BoxShadow{Spread: 3, Color: p.accent.Alpha(0.18)})),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond}, Colors: true, Shadow: true}))
	field.Children(func() {
		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14), style.TextColor(func() style.Color {
			if field.FocusWithin() {
				return p.text
			}
			if strings.TrimSpace(a.searchDraft.Get()) != "" {
				return p.muted
			}
			return p.faint
		}))
		cb := ui.ComboboxBase(a.searchDraft)
		input := cb.Input.Placeholder("搜索").OnChange(func() { a.query = a.searchDraft.Peek() })
		input.OnSubmit(a.action(func() {
			cb.Close()
			a.search(a.query)
		}))
		input.Key("search").Ref(&a.searchBox).Label("搜索").Style(style.Grow(1), style.MinWidth(0), style.FontSize(13))
		ui.Watch(func() string {
			if cb.Open() && a.searchBox.Focused() {
				return strings.TrimSpace(a.searchDraft.Get())
			}
			return ""
		}, func(q, _ string) {
			if q != "" {
				a.suggest(q)
			} else if a.suggestions.query != "" {
				a.dismissSuggestions()
			}
		})
		cb.Popup(func(panel ui.Element) {
			panel.Style(style.Width(func() style.Length { return style.Px(field.Size().Get().Width) }),
				style.Padding(6), style.Radius(12), style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
				style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: radixInk.Alpha(0.2)}))
			ui.Dynamic(func() {
				a.viewRevision()
				q := strings.TrimSpace(a.searchDraft.Get())
				option := func(key, label string) ui.Element {
					return cb.Item(key).Style(style.MinHeight(36), style.Padding(6, 10), style.Gap(10),
						style.Radius(7), style.Align(style.Center), style.Checked(style.Background(p.hover))).Label(label).
						OnClick(a.action(func() {
							a.choose(key, q)
							a.searchDraft.Set(a.query)
						}))
				}
				if q == "" {
					panel.Label("搜索历史")
					if len(a.settings.SearchHistory) == 0 {
						return
					}
					ui.Row().Style(style.Padding(2, 4, 2, 10), style.Align(style.Center)).Children(func() {
						ui.Text("搜索历史").Style(style.FontSize(12), style.TextColor(p.muted), style.Grow(1))
						iconButton(iconTrash, 14, p.muted, "清空搜索历史").KeepFocus().OnClick(a.action(a.clearSearchHistory))
					})
					height := min(float32(len(a.settings.SearchHistory))*36, 8*36, max(36, c.Size().Get().Height-field.Bounds().Y-field.Bounds().H-80))
					ui.ScrollView().Key("search-history").Style(style.Height(height), style.Padding(0, 12, 0, 0)).
						TrackScroll(a.historyScroll).Children(func() {
						for _, h := range a.settings.SearchHistory {
							option("history:"+h, h).Children(func() {
								ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
								ui.Text(h).Style(style.FontSize(13), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
							})
						}
					})
					return
				}
				panel.Label("搜索建议")
				option("query", "搜索“"+q+"”").Children(func() {
					ui.Icon(iconSearch).Style(style.Width(13), style.Height(13), style.TextColor(p.muted))
					ui.Text("搜索“"+q+"”").Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				})
				if a.suggestions.query == q {
					for _, sg := range a.suggestions.items {
						option(sg.key, sg.kind+"："+sg.name).Children(func() {
							ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
								ui.Text(sg.name).Style(style.FontSize(13), style.SingleLine(true))
								if sg.detail != "" {
									ui.Text(sg.detail).Style(style.FontSize(11.5), style.TextColor(p.muted), style.SingleLine(true))
								}
							})
							ui.Text(sg.kind).Style(style.FontSize(11.5), style.TextColor(p.faint))
						})
					}
				}
			})
		}, ui.Placement{Side: ui.SideBottom, Align: style.Start, Offset: 8})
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
