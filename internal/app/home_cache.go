package app

import (
	"slices"
	"sync"
	"time"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

type homeCacheState struct {
	hydrated                                              bool
	featuredAt, chartsAt, dailyAt, playlistsAt, shelvesAt time.Time
}

// homeCacheWriter executes snapshots in the order the UI published them.
type homeCacheWriter struct {
	mu      sync.Mutex
	jobs    []func()
	running bool
}

func (w *homeCacheWriter) submit(job func()) {
	w.mu.Lock()
	w.jobs = append(w.jobs, job)
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()
	go func() {
		for {
			w.mu.Lock()
			if len(w.jobs) == 0 {
				w.running = false
				w.mu.Unlock()
				return
			}
			job := w.jobs[0]
			w.jobs[0] = nil
			w.jobs = w.jobs[1:]
			w.mu.Unlock()
			job()
		}
	}()
}

func (a *app) persistHome() {
	if a.pl == nil || a.pl.Cache == nil {
		return
	}
	cache, state := a.pl.Cache, a.homeCache
	uid := int64(0)
	if a.profile != nil {
		uid = a.profile.UserID
	}
	catalog := player.CachedHomeCatalog{Featured: slices.Clone(a.featured), FeaturedAt: state.featuredAt, ChartsAt: state.chartsAt}
	for _, chart := range a.charts {
		catalog.Charts = append(catalog.Charts, player.CachedChart{Playlist: chart, Preview: slices.Clone(chart.Preview)})
	}
	feed := player.CachedHomeFeed{Daily: slices.Clone(a.daily), DailyAt: state.dailyAt, RecPlaylists: slices.Clone(a.recPlaylists), RecPlaylistsAt: state.playlistsAt, SongShelvesAt: state.shelvesAt}
	if a.songShelves != nil {
		feed.SongShelves = slices.Clone(a.songShelves.shelves)
	}
	a.homeWriter.submit(func() { cache.KeepHomeCatalog(catalog); cache.KeepHomeFeed(uid, feed) })
}

func homeFresh(n int, at, now time.Time, ttl time.Duration, daily bool) bool {
	return n > 0 && !at.IsZero() && (ttl == 0 || now.Sub(at) < ttl) && (!daily || !dailyRenewed(at, now))
}

func (a *app) loadCachedHome() {
	a.homeGen++
	gen := a.homeGen
	a.homeLoading, a.homeErr = true, ""
	if a.homeCache.hydrated {
		a.fetchStaleHome(gen)
		return
	}
	cache, uid := a.pl.Cache, int64(0)
	if a.profile != nil {
		uid = a.profile.UserID
	}
	go func() {
		catalog, _ := cache.LookupHomeCatalog()
		feed, _ := cache.LookupHomeFeed(uid)
		qqmusic.RememberTracks(feed.Daily)
		for _, shelf := range feed.SongShelves {
			qqmusic.RememberTracks(shelf.Tracks)
		}
		a.post(func() {
			if gen != a.homeGen {
				return
			}
			a.featured = catalog.Featured
			a.charts = nil
			for _, c := range catalog.Charts {
				chart := c.Playlist
				chart.Preview = c.Preview
				a.charts = append(a.charts, chart)
			}
			a.daily, a.recPlaylists = feed.Daily, feed.RecPlaylists
			if len(feed.SongShelves) > 0 {
				a.songShelves = &songShelfData{shelves: feed.SongShelves}
			}
			a.homeCache = homeCacheState{hydrated: true, featuredAt: catalog.FeaturedAt, chartsAt: catalog.ChartsAt, dailyAt: feed.DailyAt, playlistsAt: feed.RecPlaylistsAt, shelvesAt: feed.SongShelvesAt}
			a.homeAt = feed.DailyAt
			if a.homeAt.IsZero() {
				a.homeAt = catalog.FeaturedAt
			}
			if a.homeAt.IsZero() {
				a.homeAt = catalog.ChartsAt
			}
			a.fetchStaleHome(gen)
		})
	}()
}

func (a *app) fetchStaleHome(gen int) {
	now, st := time.Now(), a.homeCache
	featured := !homeFresh(len(a.featured), st.featuredAt, now, 2*time.Hour, false)
	charts := !homeFresh(len(a.charts), st.chartsAt, now, 4*time.Hour, true)
	daily := !homeFresh(len(a.daily), st.dailyAt, now, 0, true)
	recommended := a.profile != nil && !homeFresh(len(a.recPlaylists), st.playlistsAt, now, 2*time.Hour, true)
	shelves := a.profile != nil && (a.songShelves == nil || !homeFresh(len(a.songShelves.shelves), st.shelvesAt, now, 2*time.Hour, true))
	pending := 0
	for _, need := range []bool{featured, charts, daily, recommended} {
		if need {
			pending++
		}
	}
	a.homeLoading = pending > 0
	answer := func(err error, apply func()) {
		if gen != a.homeGen {
			return
		}
		if err == nil {
			apply()
			if a.homeAt.IsZero() {
				a.homeAt = time.Now()
			}
			a.persistHome()
		}
		pending--
		a.homeLoading = pending > 0
		if pending == 0 && len(a.featured) == 0 && len(a.charts) == 0 {
			a.homeErr = "无法连接 QQ 音乐，请检查网络"
		}
	}
	if featured {
		fetch := homeFeatured
		go func() {
			v, err := fetch(30)
			a.post(func() { answer(err, func() { a.featured = v; a.homeCache.featuredAt = time.Now() }) })
		}()
	}
	if charts {
		fetch := homeCharts
		go func() {
			v, err := fetch()
			a.post(func() { answer(err, func() { a.charts = v; a.homeCache.chartsAt = time.Now() }) })
		}()
	}
	if daily {
		fetch := homeDaily
		go func() {
			v, err := fetch()
			a.post(func() {
				answer(err, func() { a.daily = v; a.homeCache.dailyAt = time.Now(); a.homeAt = a.homeCache.dailyAt })
			})
		}()
	}
	if recommended {
		fetch := homeRecommended
		go func() {
			v, err := fetch()
			a.post(func() { answer(err, func() { a.recPlaylists = v; a.homeCache.playlistsAt = time.Now() }) })
		}()
	}
	if shelves {
		a.loadSongShelvesRefresh(true)
	}
}
