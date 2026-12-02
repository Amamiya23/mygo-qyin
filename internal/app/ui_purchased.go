package app

import (
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

const (
	purchasedAlbums = iota
	purchasedSongs
	purchasedLimit      = 30
	purchasedRefreshTTL = 5 * time.Minute
)

// These read the current account's purchases; tests replace them.
var (
	readPurchasedSongs  = qqmusic.PurchasedSongs
	readPurchasedAlbums = qqmusic.PurchasedAlbums
)

type purchasedData struct {
	songs      []qqmusic.Track
	albums     []qqmusic.AlbumProfile
	nextOffset int
	page       paged
	syncedAt   time.Time
	stale      bool
	refreshing bool
}

type purchasedCacheWrite struct {
	cache   *player.Cache
	uid     int64
	tab     int
	encoded []byte
	songs   []qqmusic.Track
	albums  []qqmusic.AlbumProfile
	more    bool
}

// One worker per tab writes purchased cache snapshots in order, replacing any
// queued snapshot with the latest one so an older page cannot overwrite a newer one.
type purchasedCacheWriter struct {
	mu      sync.Mutex
	pending *purchasedCacheWrite
	done    chan struct{}
}

var writePurchasedCache = defaultWritePurchasedCache

func defaultWritePurchasedCache(job purchasedCacheWrite) {
	switch {
	case len(job.encoded) > 0 && job.tab == purchasedSongs:
		job.cache.KeepPurchasedSongsData(job.uid, job.encoded)
	case len(job.encoded) > 0:
		job.cache.KeepPurchasedAlbumsData(job.uid, job.encoded)
	case job.tab == purchasedSongs:
		job.cache.KeepPurchasedSongs(job.uid, job.songs, job.more)
	default:
		job.cache.KeepPurchasedAlbums(job.uid, job.albums, job.more)
	}
}

func (w *purchasedCacheWriter) submit(job purchasedCacheWrite) {
	w.mu.Lock()
	w.pending = &job
	if w.done == nil {
		w.done = make(chan struct{})
		go w.run()
	}
	w.mu.Unlock()
}

func (w *purchasedCacheWriter) wait() {
	for {
		w.mu.Lock()
		done := w.done
		w.mu.Unlock()
		if done == nil {
			return
		}
		<-done
	}
}

func (w *purchasedCacheWriter) run() {
	for {
		w.mu.Lock()
		job := w.pending
		if job == nil {
			close(w.done)
			w.done = nil
			w.mu.Unlock()
			return
		}
		w.pending = nil
		w.mu.Unlock()
		writePurchasedCache(*job)
	}
}

func (a *app) keepPurchasedCache(job purchasedCacheWrite) {
	if job.cache == nil || job.uid <= 0 || job.tab < 0 || job.tab >= len(a.purchasedWrites) {
		return
	}
	a.purchasedWrites[job.tab].submit(job)
}

func dedupePurchasedAlbums(dst, src []qqmusic.AlbumProfile) []qqmusic.AlbumProfile {
	seenID := make(map[int64]struct{}, len(dst)+len(src))
	seenMID := make(map[string]struct{}, len(dst)+len(src))
	out := make([]qqmusic.AlbumProfile, 0, len(dst)+len(src))
	add := func(al qqmusic.AlbumProfile) {
		if al.ID > 0 {
			if _, ok := seenID[al.ID]; ok {
				return
			}
			seenID[al.ID] = struct{}{}
		} else if al.MID != "" {
			if _, ok := seenMID[al.MID]; ok {
				return
			}
			seenMID[al.MID] = struct{}{}
		}
		out = append(out, al)
	}
	for _, al := range dst {
		add(al)
	}
	for _, al := range src {
		add(al)
	}
	return out
}

func dedupePurchasedSongs(dst, src []qqmusic.Track) []qqmusic.Track {
	seenID := make(map[int64]struct{}, len(dst)+len(src))
	seenMID := make(map[string]struct{}, len(dst)+len(src))
	out := make([]qqmusic.Track, 0, len(dst)+len(src))
	add := func(tr qqmusic.Track) {
		if tr.ID > 0 {
			if _, ok := seenID[tr.ID]; ok {
				return
			}
			seenID[tr.ID] = struct{}{}
		} else if tr.MID != "" {
			if _, ok := seenMID[tr.MID]; ok {
				return
			}
			seenMID[tr.MID] = struct{}{}
		}
		out = append(out, tr)
	}
	for _, tr := range dst {
		add(tr)
	}
	for _, tr := range src {
		add(tr)
	}
	return out
}

func (a *app) loadPurchased(tab int, again bool) {
	if a.profile == nil {
		return
	}
	if d := a.purchased[tab]; d != nil && !again {
		if d.stale && !d.refreshing {
			a.refreshPurchased(tab, d)
		}
		return
	}
	d := &purchasedData{}
	a.purchased[tab] = d
	if !again && a.pl != nil && a.pl.Cache != nil {
		a.loadPurchasedWithCache(tab, d)
		return
	}
	a.morePurchased(tab, d)
}

func (a *app) loadPurchasedWithCache(tab int, d *purchasedData) {
	uid, cache, epoch := a.profile.UserID, a.pl.Cache, a.purchasedEpoch
	d.page.loading = true
	go func() {
		if tab == purchasedSongs {
			if songs, more, cachedAt, ok := cache.LookupPurchasedSongs(uid); ok {
				songs = dedupePurchasedSongs(nil, songs)
				qqmusic.RememberTracks(songs)
				a.post(func() {
					if a.profile == nil || a.profile.UserID != uid || a.purchasedEpoch != epoch || a.purchased[tab] != d {
						return
					}
					d.page.loading = false
					d.songs = songs
					d.nextOffset = len(songs)
					d.page.loaded, d.page.more, d.page.err = true, more, ""
					d.syncedAt = cachedAt
					if time.Since(cachedAt) >= purchasedRefreshTTL {
						d.stale = true
						a.refreshPurchased(tab, d)
					}
				})
				return
			}
		} else {
			if albums, more, cachedAt, ok := cache.LookupPurchasedAlbums(uid); ok {
				albums = dedupePurchasedAlbums(nil, albums)
				qqmusic.RememberAlbums(albums)
				a.post(func() {
					if a.profile == nil || a.profile.UserID != uid || a.purchasedEpoch != epoch || a.purchased[tab] != d {
						return
					}
					d.page.loading = false
					d.albums = albums
					d.nextOffset = len(albums)
					d.page.loaded, d.page.more, d.page.err = true, more, ""
					d.syncedAt = cachedAt
					if time.Since(cachedAt) >= purchasedRefreshTTL {
						d.stale = true
						a.refreshPurchased(tab, d)
					}
				})
				return
			}
		}
		var songs []qqmusic.Track
		var albums []qqmusic.AlbumProfile
		var rawCount int
		var more bool
		var err error
		var encoded []byte
		if tab == purchasedSongs {
			songs, more, err = readPurchasedSongs(purchasedLimit, 0)
			if err == nil {
				rawCount = len(songs)
				songs = dedupePurchasedSongs(nil, songs)
				encoded, _ = player.MarshalPurchasedSongs(songs, more && rawCount > 0)
			}
		} else {
			albums, more, err = readPurchasedAlbums(purchasedLimit, 0)
			if err == nil {
				rawCount = len(albums)
				albums = dedupePurchasedAlbums(nil, albums)
				encoded, _ = player.MarshalPurchasedAlbums(albums, more && rawCount > 0)
			}
		}
		a.post(func() {
			if a.profile == nil || a.profile.UserID != uid || a.purchasedEpoch != epoch || a.purchased[tab] != d {
				return
			}
			d.page.loading = false
			if err != nil {
				d.page.err = "已购音乐加载失败"
				return
			}
			d.songs = songs
			d.albums = albums
			d.nextOffset = rawCount
			d.page.loaded, d.page.more = true, more && rawCount > 0
			d.syncedAt = time.Now()
			d.stale = false
			if len(encoded) > 0 {
				a.keepPurchasedCache(purchasedCacheWrite{cache: cache, uid: uid, tab: tab, encoded: encoded})
			}
		})
	}()
}

func (a *app) refreshPurchased(tab int, d *purchasedData) {
	if a.profile == nil || d.refreshing || d.page.loading {
		return
	}
	d.refreshing = true
	uid, epoch := a.profile.UserID, a.purchasedEpoch
	var cache *player.Cache
	if a.pl != nil {
		cache = a.pl.Cache
	}
	go func() {
		var songs []qqmusic.Track
		var albums []qqmusic.AlbumProfile
		var rawCount int
		var more bool
		var err error
		var encoded []byte
		if tab == purchasedSongs {
			songs, more, err = readPurchasedSongs(purchasedLimit, 0)
			if err == nil {
				rawCount = len(songs)
				songs = dedupePurchasedSongs(nil, songs)
				if cache != nil {
					encoded, _ = player.MarshalPurchasedSongs(songs, more && rawCount > 0)
				}
			}
		} else {
			albums, more, err = readPurchasedAlbums(purchasedLimit, 0)
			if err == nil {
				rawCount = len(albums)
				albums = dedupePurchasedAlbums(nil, albums)
				if cache != nil {
					encoded, _ = player.MarshalPurchasedAlbums(albums, more && rawCount > 0)
				}
			}
		}
		a.post(func() {
			d.refreshing = false
			if a.profile == nil || a.profile.UserID != uid || a.purchasedEpoch != epoch || a.purchased[tab] != d || err != nil {
				return
			}
			d.songs = songs
			d.albums = albums
			d.nextOffset = rawCount
			d.page.loaded, d.page.more, d.page.err = true, more && rawCount > 0, ""
			d.syncedAt = time.Now()
			d.stale = false
			if cache != nil && len(encoded) > 0 {
				a.keepPurchasedCache(purchasedCacheWrite{cache: cache, uid: uid, tab: tab, encoded: encoded})
			}
		})
	}()
}

func (a *app) morePurchased(tab int, d *purchasedData) {
	if a.profile == nil || d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	uid, epoch := a.profile.UserID, a.purchasedEpoch
	var cache *player.Cache
	if a.pl != nil {
		cache = a.pl.Cache
	}
	offset := max(d.nextOffset, len(d.songs)+len(d.albums))
	go func() {
		var songs []qqmusic.Track
		var albums []qqmusic.AlbumProfile
		var rawCount int
		var more bool
		var err error
		if tab == purchasedSongs {
			songs, more, err = readPurchasedSongs(purchasedLimit, offset)
			rawCount = len(songs)
		} else {
			albums, more, err = readPurchasedAlbums(purchasedLimit, offset)
			rawCount = len(albums)
		}
		a.post(func() {
			if a.profile == nil || a.profile.UserID != uid || a.purchasedEpoch != epoch || a.purchased[tab] != d {
				d.page.loading = false
				return
			}
			d.page.loading = false
			if err != nil {
				d.page.err = "已购音乐加载失败"
				return
			}
			d.songs = dedupePurchasedSongs(d.songs, songs)
			d.albums = dedupePurchasedAlbums(d.albums, albums)
			d.nextOffset = offset + rawCount
			d.page.loaded, d.page.more = true, more && rawCount > 0
			d.syncedAt = time.Now()
			d.stale = false
			if cache != nil {
				if tab == purchasedSongs {
					a.keepPurchasedCache(purchasedCacheWrite{cache: cache, uid: uid, tab: tab, songs: slices.Clone(d.songs), more: d.page.more})
				} else {
					a.keepPurchasedCache(purchasedCacheWrite{cache: cache, uid: uid, tab: tab, albums: slices.Clone(d.albums), more: d.page.more})
				}
			}
		})
	}()
}

func (a *app) purchasedPage(c *ui.Context) {
	if a.profile == nil {
		top, bottom := a.insets(c)
		ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
			ui.Text(c, "登录后查看已购音乐").FontSize(13).TextColor(a.pal.muted)
			if ui.Button(c, "登录 QQ 音乐").Clicked() {
				a.openLogin()
			}
		})
		return
	}
	tab := a.route.tab
	d := a.purchased[tab]
	content := route{page: pagePurchased}
	header := func(c *ui.Context) { a.purchasedHeader(c, d) }
	foot := func(c *ui.Context) {
		a.pageFoot(c, &d.page, func() { a.morePurchased(tab, d) })
		if d.page.loaded && len(d.songs)+len(d.albums) == 0 {
			label := "暂无已购单曲"
			if tab == purchasedAlbums {
				label = "暂无已购专辑"
			}
			a.empty(c, label)
		}
	}
	if tab == purchasedSongs {
		if !d.page.loaded && d.page.loading {
			a.listPageWithKey(c, content, &a.purchasedScroll[purchasedSongs].ListState, func() {
				a.underTop, a.underBottom = false, true
				a.trackSkeletonRows(c, a.pageShimmer(c), true, header)
			})
			return
		}
		a.trackRowsWithKey(c, content, &a.purchasedScroll[purchasedSongs], d.songs, true, header, foot)
		return
	}
	a.listPageWithKey(c, content, &a.purchasedScroll[tab].ListState, func() {
		header(c)
		a.albumGrid(c, d.albums)
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false)
			return
		}
		foot(c)
	})
}

func (a *app) purchasedHeader(c *ui.Context, d *purchasedData) {
	a.heading(c, "已购音乐", "")
	ui.Row(c).AlignItems(ui.Center).Gap(12).Margin(0, 0, 18, 0).Children(func() {
		tab := a.route.tab
		if segmented(c.Key("purchased-kind"), &tab, "专辑", "单曲") {
			r := a.route
			r.tab = tab
			a.show(r)
		}
		ui.Box(c).Grow(1)
		if len(d.songs) > 0 {
			pillButton(c.Key("play-purchased"), iconPlay, "播放", a.pal.accent, a.pal.onAccent).OnClick(func() {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.pl.PlayQueue(d.songs, firstPlayable(d.songs))
			})
		}
		iconButton(c.Key("refresh-purchased"), iconReload, 17, a.pal.muted, "刷新已购音乐").Disabled(d.page.loading).
			OnClick(func() { a.loadPurchased(a.route.tab, true) })
	})
}
