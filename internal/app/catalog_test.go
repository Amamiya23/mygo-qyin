package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// searchRequest is a search asked of NetEase.
type searchRequest struct {
	query  string
	kind   qqmusic.SearchType
	offset int
}

// fakeSearch replaces searching NetEase with one that reports what it was
// asked, and finds nothing, which lands nowhere without a window.
func fakeSearch(t *testing.T) chan searchRequest {
	asked := make(chan searchRequest, 8)
	searchResults = func(q string, kind qqmusic.SearchType, _, offset int) (qqmusic.SearchResult, error) {
		asked <- searchRequest{q, kind, offset}
		return qqmusic.SearchResult{}, errors.New("offline")
	}
	t.Cleanup(func() { searchResults = qqmusic.SearchPage })
	return asked
}

func wait[T any](t *testing.T, ch chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(time.Second):
		t.Fatalf("%s wasn't asked for", what)
		panic("unreachable")
	}
}

// Enter searches songs for the query typed; a tab searches it for another
// kind, which the next search keeps, and back leaves the search.
func TestSearchKinds(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("春日影")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := wait(t, asked, "the search"); got != (searchRequest{"春日影", qqmusic.SearchSongs, 0}) {
		t.Fatalf("searched %+v", got)
	}

	if err := tt.Click("歌手"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, asked, "the artists"); got != (searchRequest{"春日影", qqmusic.SearchArtists, 0}) {
		t.Fatalf("searched %+v", got)
	}
	a.search("迷星叫")
	if got := wait(t, asked, "the next search"); got.kind != qqmusic.SearchArtists {
		t.Errorf("the next search looked for kind %d", got.kind)
	}
	if !slices.Equal(a.settings.SearchHistory, []string{"迷星叫", "春日影"}) {
		t.Errorf("history %q", a.settings.SearchHistory)
	}

	tt.Key(0, ui.KeyBack)
	tt.Key(0, ui.KeyBack)
	if a.route.page != pageHome {
		t.Errorf("back went to %+v", a.route)
	}
}

// The tabs over a search's songs switch it to another kind: it crashed,
// the list's state reset as the list built the tabs in its header.
func TestSearchKindFromSongs(t *testing.T) {
	asked := fakeSearch(t)
	a := catalogApp()
	a.open(route{page: pageSearch, query: "MyGO", kind: qqmusic.SearchSongs})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌手"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.kind != qqmusic.SearchArtists {
		t.Fatalf("on %+v", a.route)
	}
	if len(asked) > 0 {
		t.Error("the artists found were searched for again")
	}
}

// A search's next page loads once its foot comes into view, from where the
// last ended, and a search done again loads from its start.
func TestSearchLoadsMore(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	r := route{page: pageSearch, query: "春日影", kind: qqmusic.SearchUsers}
	a.searches[r] = &searchData{
		res:  qqmusic.SearchResult{Users: []qqmusic.User{{UserID: 1, Nickname: "甲"}, {UserID: 2, Nickname: "乙"}}, Total: 5},
		page: paged{loaded: true, more: true},
	}
	a.open(r)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if got := wait(t, asked, "the next page"); got != (searchRequest{"春日影", qqmusic.SearchUsers, 2}) {
		t.Fatalf("asked for %+v", got)
	}

	a.search("春日影")
	if got := wait(t, asked, "the search again"); got.offset != 0 {
		t.Errorf("searched again from %d", got.offset)
	}
}

// A search before, from the empty field's popup, searches again, clicked
// or chosen with the arrows; it was lost when its option was keyed anew.
func TestSearchHistoryChoice(t *testing.T) {
	for _, keys := range []bool{false, true} {
		asked := fakeSearch(t)
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.SearchHistory = []string{"春日影", "迷星叫"}
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		if err := tt.Click("搜索"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if keys {
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
		} else if err := tt.Click("迷星叫"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := wait(t, asked, "the search"); got.query != "迷星叫" || a.query != "迷星叫" {
			t.Fatalf("keys %v: searched %+v, field %q", keys, got, a.query)
		}
		if !slices.Equal(a.settings.SearchHistory, []string{"迷星叫", "春日影"}) {
			t.Errorf("keys %v: history %q", keys, a.settings.SearchHistory)
		}
	}
}

// Search history retains 50 distinct searches and discards the oldest.
func TestSearchHistoryLimit(t *testing.T) {
	a := newTestApp()
	for i := range 51 {
		a.rememberSearch(fmt.Sprintf("history-%02d", i))
	}
	if len(a.settings.SearchHistory) != 50 || a.settings.SearchHistory[0] != "history-50" || a.settings.SearchHistory[49] != "history-01" {
		t.Fatalf("history after 51 searches: %q", a.settings.SearchHistory)
	}
	a.rememberSearch("history-25")
	if len(a.settings.SearchHistory) != 50 || a.settings.SearchHistory[0] != "history-25" || slices.Contains(a.settings.SearchHistory[1:], "history-25") {
		t.Fatalf("history after repeating a search: %q", a.settings.SearchHistory)
	}
}

// A long search history scrolls to older entries, which can still be chosen.
func TestSearchHistoryScroll(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	for i := range searchHistoryLimit {
		a.settings.SearchHistory = append(a.settings.SearchHistory, fmt.Sprintf("history-%02d", i))
	}
	tt := ui.NewTester(a.view, 1200, 1000)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	r, ok := tt.Find("history-00")
	if !ok {
		t.Fatal("no history")
	}
	tt.MoveTo(ui.Point{X: r.X + 20, Y: r.Y + 10})
	tt.Frame()
	tt.Wheel(ui.Point{X: r.X + 20, Y: r.Y + 10}, 0, 2000, false, 0)
	tt.Advance(time.Second)
	tt.Frame()
	if a.historyScroll.Y() <= 0 {
		t.Fatal("history did not scroll in a tall window")
	}
	if err := tt.Click("history-49"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, asked, "the search"); got.query != "history-49" {
		t.Fatalf("searched %+v", got)
	}
}

// Arrow keys bring an older history entry into view before choosing it.
func TestSearchHistoryKeyboardScroll(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	for i := range searchHistoryLimit {
		a.settings.SearchHistory = append(a.settings.SearchHistory, fmt.Sprintf("history-%02d", i))
	}
	tt := ui.NewTester(a.view, 1200, 600)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for range searchHistoryLimit {
		tt.Key(0, ui.KeyDown)
	}
	tt.Frame()
	r, ok := tt.Find("history-49")
	if !ok || r.Y < 0 || r.Y+r.H > 600 {
		t.Fatalf("highlighted history is outside the window: %+v", r)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := wait(t, asked, "the search"); got.query != "history-49" {
		t.Fatalf("searched %+v", got)
	}
}

// Typing asks for suggestions once it pauses, and a suggested album opens
// its page, remembering the query.
func TestSuggestionOpensPage(t *testing.T) {
	asked := make(chan string, 4)
	searchSuggest = func(_ context.Context, q string) (qqmusic.Suggestions, error) {
		asked <- q
		return qqmusic.Suggestions{}, nil
	}
	defer func() { searchSuggest = qqmusic.SearchSuggestContext }()
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Click("搜索")
	tt.Type("迷跡")
	tt.Frame()
	if q := wait(t, asked, "suggestions"); q != "迷跡" {
		t.Fatalf("suggestions for %q", q)
	}
	// As they land, which post drops without a window.
	a.suggestions.loading = false
	a.suggestions.items = suggestionList(qqmusic.Suggestions{
		Albums: []qqmusic.AlbumProfile{{Album: qqmusic.Album{ID: 8, Name: "迷跡波"}, Artists: []qqmusic.Artist{{Name: "MyGO!!!!!"}}}},
		Order:  []string{"albums"},
	})
	a.refreshView()
	tt.Frame()
	if err := tt.Click("专辑：迷跡波"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageAlbum, id: 8}) || !slices.Equal(a.settings.SearchHistory, []string{"迷跡"}) {
		t.Fatalf("opened %+v, history %q", a.route, a.settings.SearchHistory)
	}
}

// Choosing an artist's albums loads them, and clicking an album opens it.
func TestArtistAlbums(t *testing.T) {
	albums := make(chan int, 4)
	albumsBy = func(id int64, _, offset int) ([]qqmusic.AlbumProfile, bool, error) {
		albums <- offset
		return nil, false, errors.New("offline")
	}
	albumDetail = func(int64) (*qqmusic.AlbumProfile, error) { return nil, errors.New("offline") }
	defer func() {
		albumsBy, accountEvents, albumDetail = qqmusic.ArtistAlbums, qqmusic.Events, qqmusic.AlbumDetail
	}()
	a := newTestApp()
	a.settings = defaultSettings()
	d := &artistData{profile: &qqmusic.ArtistProfile{Artist: qqmusic.Artist{ID: 12, Name: "乙"}, AccountID: 99}}
	a.artists[12] = d
	a.open(route{page: pageArtist, id: 12})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("专辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if offset := wait(t, albums, "the albums"); offset != 0 {
		t.Fatalf("albums from %d", offset)
	}
	d.albums = []qqmusic.AlbumProfile{{Album: qqmusic.Album{ID: 8, Name: "迷跡波"}}}
	d.albumsPage = paged{loaded: true}
	a.refreshView()
	tt.Frame()
	if err := tt.Click("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, id: 8}) {
		t.Fatalf("the album opened %+v", a.route)
	}

	if len(albums) > 0 {
		t.Error("the albums were asked for again")
	}
}

// A click on an episode plays the podcast's episodes from it, those with
// audio, and Now Playing shows what it is about in place of lyrics.
func TestPlayEpisode(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	pod := &qqmusic.Podcast{ID: 5, Name: "夜航", DJ: qqmusic.User{UserID: 6, Nickname: "主播"}}
	ep := func(id, audio int64, name string) qqmusic.Program {
		p := qqmusic.Program{ID: id, Name: name, Duration: 600000, Description: name + "的简介"}
		p.MainSong.ID = audio
		return p
	}
	a.podcasts[5] = &podcastData{podcast: pod, programs: []qqmusic.Program{ep(1, 11, "第三期"), ep(2, 0, "第二期"), ep(3, 13, "第一期")}, page: paged{loaded: true}}
	a.open(route{page: pagePodcast, id: 5})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("第一期"); err != nil {
		t.Fatal(err)
	}
	cur := a.pl.Current()
	if cur == nil || cur.ID != 13 || cur.ProgramID != 3 || cur.PodcastID != 5 || len(a.pl.Queue()) != 2 {
		t.Fatalf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
	a.pl.SetLyrics(nil)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.nowPlaying || a.npPane != paneProgram || !tt.HasText("第一期的简介") {
		t.Fatalf("Now Playing open %v on pane %d", a.nowPlaying, a.npPane)
	}
}

// An episode's host in Now Playing opens its podcast's page, closing Now
// Playing, though that is the page it covers: it did nothing, as the page
// was open.
func TestEpisodeOpensPodcast(t *testing.T) {
	a := catalogApp()
	a.open(route{page: pagePodcast, id: 5})
	d := a.podcasts[5]
	a.playProgram(d, 0)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneProgram
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	// The host, as Now Playing credits them, not the podcast's.
	r, ok := tt.Find(d.podcast.DJ.Nickname)
	if !ok {
		t.Fatal("no host")
	}
	tt.ClickAt(ui.Point{X: r.X + 4, Y: r.Y + r.H/2})
	tt.Frame()
	if a.nowPlaying || a.route != (route{page: pagePodcast, id: 5}) {
		t.Fatalf("Now Playing open %v over %+v", a.nowPlaying, a.route)
	}
}

// A podcast's card in the tab opens its page; the button on its cover plays
// its newest episode instead, and leaves the tab open.
func TestPodcastCard(t *testing.T) {
	a := catalogApp()
	a.open(route{page: pagePodcasts})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("夜航电台")
	if !ok {
		t.Fatal("no card")
	}
	// The button shows under the pointer, in the corner of the square
	// cover.
	x, y := r.X+r.W-29, r.Y+r.W-29
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Advance(time.Second)
	tt.Frame()
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ProgramID != 40 || a.route.page != pagePodcasts {
		t.Fatalf("playing %+v on %+v", cur, a.route)
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.W/2})
	tt.Frame()
	if a.route != (route{page: pagePodcast, id: 5}) {
		t.Fatalf("opened %+v", a.route)
	}
}

// A page of popular podcasts lists only those not listed yet, and the next
// starts past all of it. NetEase's pages overlap: the tab listed podcasts
// twice, two cards under one key sharing their state.
func TestHotPodcastsOverlap(t *testing.T) {
	pods := func(ids ...int64) []qqmusic.Podcast {
		var out []qqmusic.Podcast
		for _, id := range ids {
			out = append(out, qqmusic.Podcast{ID: id})
		}
		return out
	}
	var tab podcastTab
	tab.addHot(pods(1, 2, 3))
	tab.addHot(pods(4, 2, 5))
	var ids []int64
	for _, p := range tab.hot {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []int64{1, 2, 3, 4, 5}) || tab.hotAt != 6 {
		t.Fatalf("listed %v, next from %d", ids, tab.hotAt)
	}
}

// A song row's album opens its page, not playing the song as the row's
// click would.
func TestAlbumLinkInRow(t *testing.T) {
	albumDetail = func(int64) (*qqmusic.AlbumProfile, error) { return nil, errors.New("offline") }
	defer func() { albumDetail = qqmusic.AlbumDetail }()
	a := newTestApp()
	a.settings = defaultSettings()
	song := qqmusic.Track{ID: 2, Name: "起风了", Artists: []qqmusic.Artist{{ID: 13, Name: "丙"}}, Album: qqmusic.Album{ID: 8, Name: "迷跡波"}, Duration: 200000}
	a.artists[13] = &artistData{profile: &qqmusic.ArtistProfile{Artist: qqmusic.Artist{ID: 13, Name: "丙"}, Songs: []qqmusic.Track{song}}}
	a.open(route{page: pageArtist, id: 13})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// Its name, at the start of the column it fills.
	r, ok := tt.Find("迷跡波")
	if !ok {
		t.Fatal("no album")
	}
	tt.ClickAt(ui.Point{X: r.X + 8, Y: r.Y + r.H/2})
	tt.Frame()
	if a.route != (route{page: pageAlbum, id: 8}) || a.pl.Current() != nil {
		t.Fatalf("opened %+v, playing %+v", a.route, a.pl.Current())
	}
}

// catalogApp is an app with an artist, album, user and podcast loaded, and
// searches for each kind, to look at.
func catalogApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	day := time.Date(2026, 10, 1, 20, 0, 0, 0, time.Local).UnixMilli()
	band := qqmusic.Artist{ID: 7, Name: "MyGO!!!!!"}
	al := qqmusic.Album{ID: 8, Name: "迷跡波"}
	var songs []qqmusic.Track
	for i, name := range []string{"春日影", "迷星叫", "壱雫空", "碧天伴走", "音一会", "栞"} {
		songs = append(songs, qqmusic.Track{ID: int64(i + 1), Name: name, Artists: []qqmusic.Artist{band}, Album: al, Duration: int64(210000 + 16000*i)})
	}
	var albums []qqmusic.AlbumProfile
	for i, name := range []string{"迷跡波", "跡暖空", "壱雫空", "音一会", "迷星叫", "焚音打"} {
		albums = append(albums, qqmusic.AlbumProfile{Album: qqmusic.Album{ID: int64(20 + i), Name: name}, Artists: []qqmusic.Artist{band}, PublishTime: day})
	}
	a.artists[7] = &artistData{
		profile: &qqmusic.ArtistProfile{Artist: band, Alias: []string{"マイゴ"}, MusicSize: 38, AlbumSize: 9, BriefDesc: "迷いながらでも、前へ。", AccountID: 70, Songs: songs},
		albums:  albums, albumsPage: paged{loaded: true},
		events: []qqmusic.Event{
			{ID: 1, Time: day, User: qqmusic.User{Nickname: "MyGO!!!!!"}, Content: qqmusic.EventContent{Msg: "新专辑《迷跡波》上线了！", Album: &albums[0]}},
			{ID: 2, Time: day - 86400000, User: qqmusic.User{Nickname: "MyGO!!!!!"}, Content: qqmusic.EventContent{Msg: "谢谢大家来看演出", Forwarded: "听歌的人：现场太好了"}},
		},
		eventsPage: paged{loaded: true},
	}
	a.albums[8] = &albumData{album: &qqmusic.AlbumProfile{Album: al, Artists: []qqmusic.Artist{band}, PublishTime: day, Description: "MyGO!!!!! 的第一张专辑。", Songs: songs}}
	user := qqmusic.User{UserID: 9, Nickname: "听歌的人", Signature: "在音乐里，寻找同路的人。", Follows: 12, Followeds: 24}
	a.users[9] = &userData{user: &user, playlists: []qqmusic.Playlist{{ID: 30, Name: "通勤路上", TrackCount: 40}, {ID: 31, Name: "睡前", TrackCount: 12}}}
	pod := &qqmusic.Podcast{ID: 5, Name: "夜航电台", Category: "情感", DJ: user, ProgramCount: 120, SubCount: 34000, Description: "每晚陪你说说话。"}
	var programs []qqmusic.Program
	for i := range 4 {
		p := qqmusic.Program{ID: int64(40 + i), Name: fmt.Sprintf("第 %d 期：晚安", 120-i), Duration: 1800000, CreateTime: day - int64(i)*7*86400000}
		p.MainSong.ID = int64(50 + i)
		programs = append(programs, p)
	}
	a.podcasts[5] = &podcastData{podcast: pod, programs: programs, page: paged{loaded: true}}
	var hot []qqmusic.Podcast
	for i, name := range []string{"深夜书店", "城市漫游", "慢慢说", "周末早餐", "通勤十分钟", "老唱片"} {
		hot = append(hot, qqmusic.Podcast{ID: int64(60 + i), Name: name, DJ: qqmusic.User{Nickname: "主播"}, RcmdText: "陪你度过每个夜晚", PlayCount: float64(1e6 * (i + 1))})
	}
	subbed := *pod
	subbed.LastProgram = programs[0].Name
	a.podcastTab = &podcastTab{subs: []qqmusic.Podcast{subbed}, picks: hot[:3], hot: hot, hotPage: paged{loaded: true}}
	for _, res := range []struct {
		kind qqmusic.SearchType
		res  qqmusic.SearchResult
	}{
		{qqmusic.SearchSongs, qqmusic.SearchResult{Songs: songs, Total: 38}},
		{qqmusic.SearchArtists, qqmusic.SearchResult{Artists: []qqmusic.ArtistProfile{*a.artists[7].profile, {Artist: qqmusic.Artist{ID: 10, Name: "Ave Mujica"}}}, Total: 2}},
		{qqmusic.SearchAlbums, qqmusic.SearchResult{Albums: albums, Total: 6}},
		{qqmusic.SearchUsers, qqmusic.SearchResult{Users: []qqmusic.User{user, {UserID: 10, Nickname: "夏日来信"}}, Total: 2}},
		{qqmusic.SearchPodcasts, qqmusic.SearchResult{Podcasts: []qqmusic.Podcast{*pod}, Total: 1}},
	} {
		a.searches[route{page: pageSearch, query: "MyGO", kind: res.kind}] = &searchData{res: res.res, page: paged{loaded: true}}
	}
	return a
}

// catalogScenes are the pages of catalogApp.
var catalogScenes = []struct {
	name string
	r    route
	tab  int
}{
	{"search-songs", route{page: pageSearch, query: "MyGO", kind: qqmusic.SearchSongs}, 0},
	{"search-artists", route{page: pageSearch, query: "MyGO", kind: qqmusic.SearchArtists}, 0},
	{"search-albums", route{page: pageSearch, query: "MyGO", kind: qqmusic.SearchAlbums}, 0},
	{"search-users", route{page: pageSearch, query: "MyGO", kind: qqmusic.SearchUsers}, 0},
	{"search-podcasts", route{page: pageSearch, query: "MyGO", kind: qqmusic.SearchPodcasts}, 0},
	{"artist", route{page: pageArtist, id: 7}, artistHot},
	{"artist-albums", route{page: pageArtist, id: 7}, artistAlbums},
	{"artist-events", route{page: pageArtist, id: 7}, artistEvents},
	{"album", route{page: pageAlbum, id: 8}, 0},
	{"user", route{page: pageUser, id: 9}, 0},
	{"podcast", route{page: pagePodcast, id: 5}, 0},
	{"podcasts", route{page: pagePodcasts}, 0},
}

// With NM_FRAMES set, saves the pages of searches, artists, albums, users
// and podcasts in the light and the dark.
func TestCatalogFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, s := range catalogScenes {
		for _, dark := range []bool{false, true} {
			a := catalogApp()
			a.artistTab = s.tab
			a.open(s.r)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetDark(dark)
			tt.Advance(time.Second)
			tt.Frame()
			name := s.name
			if dark {
				name += "-dark"
			}
			f, _ := os.Create(filepath.Join(dir, "catalog-"+name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}

// The pages of searches, artists, albums, users and podcasts ask for no
// frames once shown.
func TestCatalogFrameBudget(t *testing.T) {
	for _, s := range catalogScenes {
		a := catalogApp()
		a.artistTab = s.tab
		a.open(s.r)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Errorf("%s asks for frames while idle", s.name)
		}
	}
}

// Each artist's name opens their page: from Now Playing, which closes, and
// from a song's row, which doesn't play the song as the row's click would.
func TestArtistNameOpensTheirPage(t *testing.T) {
	artistDetail = func(int64) (*qqmusic.ArtistProfile, error) { return nil, errors.New("offline") }
	defer func() { artistDetail = qqmusic.ArtistDetail }()
	a := newTestApp()
	a.settings = defaultSettings()
	duet := qqmusic.Track{ID: 1, Name: "广寒宫", Artists: []qqmusic.Artist{{ID: 11, Name: "甲"}, {ID: 12, Name: "乙"}}, Duration: 200000}
	a.pl.Cue([]qqmusic.Track{duet})
	a.pl.SetLyrics(nil)
	a.artists[12] = &artistData{profile: &qqmusic.ArtistProfile{
		Artist: qqmusic.Artist{ID: 12, Name: "乙"},
		Songs:  []qqmusic.Track{{ID: 2, Name: "起风了", Artists: []qqmusic.Artist{{ID: 13, Name: "丙"}}, Duration: 200000}},
	}}
	tt := ui.NewTester(a.view, 1200, 800)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	// The second of two artists credited.
	if err := tt.Click("乙"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.nowPlaying || a.route != (route{page: pageArtist, id: 12}) {
		t.Fatalf("after the click: Now Playing open %v, page %+v", a.nowPlaying, a.route)
	}

	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("丙"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageArtist, id: 13}) {
		t.Fatalf("a row's artist opened %+v", a.route)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != duet.ID {
		t.Errorf("a click on a row's artist played %+v", cur)
	}

	// Back goes to the artist before.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.id != 12 {
		t.Errorf("back went to %+v", a.route)
	}
}

// 最新 lists an artist's newest songs, asked of NetEase once, and a click
// on one plays the list shown.
func TestArtistSongsByLatest(t *testing.T) {
	asked := make(chan int64, 4)
	artistLatestSongs = func(id int64, _ int) ([]qqmusic.Track, error) { asked <- id; return nil, errors.New("offline") }
	defer func() { artistLatestSongs = qqmusic.ArtistLatestSongs }()
	a := newTestApp()
	a.settings = defaultSettings()
	song := func(id int64, name string) qqmusic.Track {
		return qqmusic.Track{ID: id, Name: name, Artists: []qqmusic.Artist{{ID: 12, Name: "乙"}}, Duration: 200000}
	}
	d := &artistData{profile: &qqmusic.ArtistProfile{Artist: qqmusic.Artist{ID: 12, Name: "乙"}, Songs: []qqmusic.Track{song(1, "老歌")}}}
	a.artists[12] = d
	a.open(route{page: pageArtist, id: 12})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("最新"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case id := <-asked:
		if id != 12 {
			t.Fatalf("asked for the songs of %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("the newest songs weren't asked for")
	}
	// As the answer lands, which post drops without a window.
	d.latest, d.latestLoading = []qqmusic.Track{song(2, "新歌"), song(3, "更新的歌")}, false
	a.refreshView()
	tt.Frame()
	if err := tt.Click("新歌"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != 2 || len(a.pl.Queue()) != 2 {
		t.Fatalf("playing %+v of %d", cur, len(a.pl.Queue()))
	}

	// Back and forth, the songs loaded stay.
	tt.Click("热门")
	tt.Frame()
	tt.Click("最新")
	tt.Frame()
	if len(asked) > 0 {
		t.Error("the newest songs were asked for again")
	}
}

// The count on the comments' tab holds the last song's while the next
// one's loads, for it to roll from one to the other, and goes once the
// next song turns out to have none.
func TestCommentCountHoldsWhileLoading(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.comments = commentState{track: 2, loaded: true, total: 128}
	a.refreshView()
	tt.Frame()
	a.pl.Next()
	a.comments = commentState{track: 3, loading: true}
	a.refreshView()
	tt.Frame()
	if _, ok := tt.Find("评论 128"); !ok {
		t.Fatal("the count went as the next song's loads")
	}
	a.comments.loading, a.comments.loaded, a.comments.total = false, true, 96
	a.refreshView()
	tt.Frame()
	if _, ok := tt.Find("评论 96"); !ok {
		t.Error("the count did not change once loaded")
	}
	a.pl.Next()
	a.comments = commentState{track: 1, loaded: true}
	a.refreshView()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("评论"); !ok {
		t.Error("a song without comments shows a count")
	}
}

// Now Playing shows an episode's comments, the episode's and not its
// audio's, under a tab of their own beside what it is about, which stays
// chosen as the frames go.
func TestEpisodeComments(t *testing.T) {
	asked := make(chan string, 4)
	threadComments = func(thread string, offset, limit int) (*qqmusic.Comments, error) {
		asked <- thread
		return &qqmusic.Comments{}, nil
	}
	defer func() { threadComments = qqmusic.ThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]qqmusic.Track{{ID: 13, Name: "第一期", ProgramID: 3, PodcastID: 5, Duration: 600000}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if thread := wait(t, asked, "the comments"); thread != "A_DJ_1_3" {
		t.Fatalf("asked for the comments of %s", thread)
	}
	if a.npPane != paneProgram {
		t.Fatalf("opened on pane %d", a.npPane)
	}
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.npPane != paneComments {
		t.Errorf("on pane %d", a.npPane)
	}
}
