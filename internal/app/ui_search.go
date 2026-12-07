package app

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// searchResults and searchSuggest search QQ Music; tests replace them.
var (
	searchResults     = qqmusic.SearchPage
	searchResultsFrom = qqmusic.SearchPageSource
	searchSuggest     = qqmusic.SearchSuggestContext
	// mineDetail loads a playlist of the listener's for searchMine.
	mineDetail = qqmusic.PlaylistDetail
)

// searchMine is the kind of search that looks through the songs of the
// listener's own playlists, those the sidebar lists as 我的歌单, rather than
// asking QQ Music.
const searchMine qqmusic.SearchType = -1

// searchLimit is how many results load at a time.
const searchLimit = 20

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        qqmusic.SearchType
	label, unit string
}{
	{qqmusic.SearchSongs, "单曲", "首单曲"},
	{qqmusic.SearchArtists, "歌手", "位歌手"},
	{qqmusic.SearchAlbums, "专辑", "张专辑"},
	{searchMine, "我的歌单", "首歌曲"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res  qqmusic.SearchResult
	page paged
}

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == 0 {
		kind = qqmusic.SearchSongs
	}
	a.searchFor(route{page: pageSearch, query: q, kind: kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.nowPlaying = false
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if d := a.searches[r]; d != nil && !again {
		// A failed first page is not a cached result. Reopening it retries,
		// while loaded pages (including failed pagination) and active loads stay.
		// The listener's playlists may have changed since, so their songs are
		// looked through again.
		if d.page.loading || r.kind != searchMine && (d.page.loaded || d.page.err == "") {
			return
		}
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	if r.kind == searchMine {
		a.searchMine(r, d)
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := d.res.NextOffset
	if offset <= 0 {
		offset = d.res.Len()
	}
	source, fetch, fetchFrom := d.res.Source, searchResults, searchResultsFrom
	go func() {
		var res qqmusic.SearchResult
		var err error
		if source == qqmusic.SearchAuto {
			res, err = fetch(r.query, r.kind, searchLimit, offset)
		} else {
			res, err = fetchFrom(r.query, r.kind, searchLimit, offset, source)
		}
		a.post(func() {
			d.finishPage(res, err)
		})
	}()
}

func (d *searchData) finishPage(res qqmusic.SearchResult, err error) {
	d.page.loading = false
	if err != nil {
		d.page.err = searchErrorMessage(err)
		return
	}
	d.res.Append(res)
	offset := d.res.NextOffset
	if offset <= 0 {
		offset = d.res.Len()
	}
	// Follow the upstream page boundary when unusable entries were filtered.
	// A server can still claim more while sending none.
	d.page.loaded, d.page.more = true, res.Len() > 0 && offset < d.res.Total
}

// searchMine finds the songs of the listener's playlists that match r's
// query, loading first those playlists not loaded yet. Those that fail to
// load leave an error under the songs found in the rest, to retry.
func (a *app) searchMine(r route, d *searchData) {
	if a.profile == nil {
		d.page = paged{loaded: true}
		return
	}
	var missing []int64
	for _, pl := range a.mine {
		if a.playlists[pl.ID] == nil {
			missing = append(missing, pl.ID)
		}
	}
	finish := func(extra map[int64]*qqmusic.Playlist, failed int) {
		lists := make([]*qqmusic.Playlist, 0, len(a.mine))
		for _, pl := range a.mine {
			if p := a.playlists[pl.ID]; p != nil {
				lists = append(lists, p)
			} else if p := extra[pl.ID]; p != nil {
				lists = append(lists, p)
			}
		}
		songs := mineMatches(lists, r.query)
		d.res = qqmusic.SearchResult{Songs: songs, Total: len(songs)}
		d.page = paged{loaded: true}
		if failed > 0 {
			d.page.err = fmt.Sprintf("%d 个歌单加载失败", failed)
		}
	}
	if len(missing) == 0 {
		finish(nil, 0)
		return
	}
	d.page.loading, d.page.err = true, ""
	fetch := mineDetail
	cache := a.pl.Cache
	go func() {
		loaded := make([]*qqmusic.Playlist, len(missing))
		// A few at a time, so a long list of playlists doesn't flood QQ Music.
		slots := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for i, id := range missing {
			wg.Add(1)
			slots <- struct{}{}
			go func() {
				defer func() { <-slots; wg.Done() }()
				if cache != nil {
					if cachedPl, _, ok := cache.LookupPlaylist(id); ok {
						qqmusic.RememberTracks(cachedPl.Tracks)
						loaded[i] = cachedPl
						return
					}
				}
				if pl, err := fetch(id); err == nil {
					if cache != nil && pl != nil {
						cache.KeepPlaylist(pl)
					}
					loaded[i] = pl
				}
			}()
		}
		wg.Wait()
		a.post(func() {
			failed := 0
			extra := make(map[int64]*qqmusic.Playlist, len(missing))
			for i, pl := range loaded {
				if pl == nil {
					failed++
					continue
				}
				extra[missing[i]] = pl
				if a.playlists[missing[i]] == nil && len(a.playlists) < maxCachedPlaylists {
					a.putPlaylist(pl)
				}
			}
			finish(extra, failed)
		})
	}()
}

// mineMatches are the songs of lists with every word of q in their name,
// alias, artists or album, in the order the lists show them, each once.
func mineMatches(lists []*qqmusic.Playlist, q string) []qqmusic.Track {
	words := strings.Fields(strings.ToLower(q))
	seen := map[int64]bool{}
	var songs []qqmusic.Track
	var b strings.Builder
	for _, pl := range lists {
		for _, t := range pl.Tracks {
			if seen[t.ID] {
				continue
			}
			b.Reset()
			b.WriteString(t.Name)
			for _, s := range t.Alias {
				b.WriteString("\n" + s)
			}
			for _, ar := range t.Artists {
				b.WriteString("\n" + ar.Name)
			}
			b.WriteString("\n" + t.Album.Name)
			text := strings.ToLower(b.String())
			match := len(words) > 0
			for _, w := range words {
				if !strings.Contains(text, w) {
					match = false
					break
				}
			}
			if match {
				seen[t.ID] = true
				songs = append(songs, t)
			}
		}
	}
	return songs
}

func searchErrorMessage(err error) string {
	var cooldown *qqmusic.SearchCooldownError
	var protocol *qqmusic.ProtocolError
	var filtered *qqmusic.SearchFilterError
	var networkError net.Error
	switch {
	case errors.As(err, &cooldown):
		return "搜索暂时不可用，请稍后重试"
	case errors.As(err, &protocol) && protocol.Code == 2001:
		return "QQ 音乐拒绝搜索（2001），请确认登录后重试"
	case errors.As(err, &filtered):
		return fmt.Sprintf("QQ 音乐过滤了搜索结果（%d），请稍后重试", filtered.Filter)
	case errors.As(err, &networkError) && networkError.Timeout():
		return "搜索超时，请检查网络后重试"
	default:
		return "搜索失败，请稍后再试"
	}
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 50

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
}

func (a *app) searchPage() {
	r := a.route
	d := a.searches[r]
	header := func() { a.searchHeader(d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == qqmusic.SearchSongs || r.kind == searchMine {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		}
		a.trackRows(d.res.Songs, true, header, func() {
			a.pageFoot(&d.page, more)
			a.searchEmpty(d)
		})
		return
	}
	a.scrollPageRows(func(allowHover func() bool, glide *hoverGlideTarget) {
		header()
		res := &d.res
		switch r.kind {
		case qqmusic.SearchArtists:
			ui.Box().Style(style.Columns(style.Repeat(a.columns(132), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range res.Artists {
					a.artistCard(&res.Artists[i])
				}
			})
		case qqmusic.SearchAlbums:
			a.albumGrid(res.Albums)
		case qqmusic.SearchUsers:
			for i := range res.Users {
				a.userRow(&res.Users[i], allowHover, glide)
			}
		case qqmusic.SearchPodcasts:
			for i := range res.Podcasts {
				a.podcastRow(&res.Podcasts[i], allowHover, glide)
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
			return
		}
		a.pageFoot(&d.page, more)
		a.searchEmpty(d)
	})
}

func (a *app) searchEmpty(d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		if a.route.kind == searchMine && a.profile == nil {
			a.empty("登录后即可搜索我的歌单")
			return
		}
		a.empty("没有找到相关结果")
	}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(d *searchData) {
	r := a.route
	sub := "搜索"
	at := 0
	for i, k := range searchKinds {
		if k.kind == r.kind {
			at = i
			if d.page.loaded {
				sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
	}
	a.heading("“"+r.query+"”", sub)
	ui.Row().Style(style.Margin(0, 0, 18, 0)).Children(func() {
		labels := make([]string, len(searchKinds))
		for i, k := range searchKinds {
			labels[i] = k.label
		}
		segmented(&at, func() {
			r.kind = searchKinds[at].kind
			a.show(r)
		}, labels...)
	})
}

// artistCard is an artist's round photo over their name, opening their page.
func (a *app) artistCard(ar *qqmusic.ArtistProfile) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(ar.Name)
	hovered := ui.NewSignal(false)
	card.OnHover(hovered.Set)
	card.Children(func() {
		photo := ar.Avatar
		if photo == "" {
			photo = ar.PicURL
		}
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(999), style.Shadow(func() style.BoxShadow {
			if hovered.Get() {
				return style.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: p.cardShade}
			}
			return style.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: p.cardShade}
		}))
		art.Children(func() { a.coverFill(photo, 400, 999) })
		ui.Text(ar.Name).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.AlignSelf(style.Center))
	})
	card.OnClick(func() {
		a.open(route{page: pageArtist, id: ar.ID})
	})
}
