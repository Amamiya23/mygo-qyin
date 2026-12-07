package app

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

// likes are the songs and episodes the listener likes, which hearts show
// filled.

// These like or unlike a song or an episode with NetEase, and ask which
// episodes the listener likes; tests replace them.
var (
	likeSong        = qqmusic.Like
	likeProgram     = qqmusic.LikeProgram
	programsLiked   = qqmusic.ProgramsLiked
	readLikedAlbums = qqmusic.LikedAlbums
	readAlbumLiked  = qqmusic.AlbumLiked
	likeAlbum       = qqmusic.LikeAlbum
)

const likedAlbumsLimit = 30

type likedAlbumData struct {
	albums []qqmusic.AlbumProfile
	page   paged
}

// Each collection keeps its own place when switching tabs or returning from a detail page.
type likedScrollState struct {
	songs  listScrollState
	albums listScrollState
}

func (a *app) isLikedPlaylist(id int64) bool {
	return id > 0 && a.likedPlaylist() == id
}

func (a *app) loadLikedAlbums(again bool) {
	if a.profile == nil || a.likedAlbums != nil && !again {
		return
	}
	d := &likedAlbumData{}
	a.likedAlbums = d
	a.moreLikedAlbums(d)
}

func (a *app) moreLikedAlbums(d *likedAlbumData) {
	if a.profile == nil || d.page.loading {
		return
	}
	uid, offset := a.profile.UserID, len(d.albums)
	d.page.loading, d.page.err = true, ""
	go func() {
		albums, more, err := readLikedAlbums(likedAlbumsLimit, offset)
		a.post(func() {
			if a.profile == nil || a.profile.UserID != uid || a.likedAlbums != d {
				return
			}
			d.page.loading = false
			if err != nil {
				d.page.err = "收藏专辑加载失败"
				return
			}
			d.albums = append(d.albums, albums...)
			d.page.loaded, d.page.more = true, more && len(albums) > 0
		})
	}()
}

func (a *app) likedPlaylistPage(id int64) {
	pl := a.playlists[id]
	content := route{page: pagePlaylist, id: id}
	header := func() {
		a.likedCollectionHeader(id)
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Margin(0, 0, 18, 0)).Children(func() {
			tab := a.route.tab
			segmentedWithPosition(&tab, func() {
				r := a.route
				r.tab = tab
				a.show(r)
			}, a.collectionTabs, "单曲", "专辑")
		})
	}
	if a.route.tab == 1 {
		d := a.likedAlbums
		if d == nil {
			a.loadLikedAlbums(false)
			d = a.likedAlbums
		}
		a.listPageWithKey(content, &a.likedScroll.albums, func() {
			header()
			if d == nil {
				return
			}
			a.albumGrid(d.albums)
			if !d.page.loaded && d.page.loading {
				a.playlistCardsSkeleton(a.pageShimmer(), a.columns(156), 156, false)
				return
			}
			a.pageFoot(&d.page, func() { a.moreLikedAlbums(d) })
			if d.page.loaded && len(d.albums) == 0 {
				a.empty("暂无收藏专辑")
			}
		})
		return
	}
	if pl == nil {
		if a.loadingPl[id] {
			a.listPageWithKey(content, &a.likedScroll.songs, func() {
				a.trackSkeletonRows(a.pageShimmer(), true, header)
			})
		} else {
			a.listPageWithKey(content, &a.likedScroll.songs, func() {
				header()
				a.centered(a.plErr[id], func() { a.loadPlaylist(id, false) })
			})
		}
		return
	}
	a.trackRowsWithKey(content, &a.likedScroll.songs, pl.Tracks, true, header)
}

func (a *app) likedCollectionHeader(id int64) {
	p := a.pal
	pl := a.playlists[id]
	loaded := pl != nil
	if pl == nil {
		for i := range a.mine {
			if a.mine[i].ID == id {
				pl = &a.mine[i]
				break
			}
		}
	}
	if pl == nil {
		pl = &qqmusic.Playlist{ID: id, Name: "我喜欢"}
	}
	count := pl.TrackCount
	if loaded {
		count = len(pl.Tracks)
	}
	meta := fmt.Sprintf("%d 首单曲", count)
	if a.route.tab == 1 {
		meta = "正在加载专辑"
		if d := a.likedAlbums; d != nil {
			switch {
			case d.page.loaded:
				more := ""
				if d.page.more {
					more = "+"
				}
				meta = fmt.Sprintf("%d%s 张专辑", len(d.albums), more)
			case d.page.err != "":
				meta = "专辑暂不可用"
			}
		}
	}
	a.collectionHeader(pl, "收藏", meta, func() {
		if a.route.tab == 1 {
			d := a.likedAlbums
			pillButton(iconReload, "刷新", p.hover.Over(p.bg), p.text).
				Label("刷新收藏专辑").Disabled(d == nil || d.page.loading).
				OnClick(func() { a.loadLikedAlbums(true) })
			return
		}
		pillButton(iconPlay, "播放", p.accent, p.onAccent).Disabled(!loaded || len(pl.Tracks) == 0).
			OnClick(func() {
				if a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			})
		pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Disabled(!loaded || len(pl.Tracks) == 0).
			OnClick(func() {
				if !a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			})
	})
}

func (a *app) loadAlbumLike(d *albumData) {
	if a.profile == nil || d.album == nil || d.album.MID == "" || d.likeUID == a.profile.UserID && (d.likeLoading || d.likeKnown) {
		return
	}
	uid, mid := a.profile.UserID, d.album.MID
	d.likeUID, d.likeKnown, d.likeLoading = uid, false, true
	go func() {
		liked, err := readAlbumLiked(mid)
		a.post(func() { a.albumLikeStatusAnswered(uid, d, liked, err) })
	}()
}

func (a *app) albumLikeStatusAnswered(uid int64, d *albumData, liked bool, err error) {
	if a.profile == nil || a.profile.UserID != uid || d.likeUID != uid {
		return
	}
	d.likeLoading = false
	if err == nil {
		d.liked, d.likeKnown = liked, true
	}
}

func (a *app) albumLikeButton(al *qqmusic.AlbumProfile) {
	d := a.albums[al.ID]
	if d == nil || al.MID == "" {
		return
	}
	if a.profile != nil && (d.likeUID != a.profile.UserID || !d.likeKnown) {
		label := "重试专辑收藏状态"
		if d.likeLoading {
			label = "正在读取专辑收藏状态"
		}
		iconButton(iconReload, 20, a.pal.muted, label).Disabled(d.likeLoading).
			OnClick(func() { a.loadAlbumLike(d) })
		return
	}
	icon, label, color := iconHeart, "收藏专辑", a.pal.muted
	if a.profile != nil && d.likeUID == a.profile.UserID && d.likeKnown && d.liked {
		icon, label, color = iconHeartFill, "取消收藏专辑", radixRed(a.pal.dark, 9)
	}
	iconButton(icon, 20, color, label).Disabled(d.likeLoading).
		OnClick(func() { a.toggleAlbumLike(d) })
}

func (a *app) toggleAlbumLike(d *albumData) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	if d.album == nil || d.album.MID == "" || d.likeLoading {
		return
	}
	if d.likeUID != a.profile.UserID || !d.likeKnown {
		a.loadAlbumLike(d)
		return
	}
	uid, mid := a.profile.UserID, d.album.MID
	liked := !(d.likeUID == uid && d.likeKnown && d.liked)
	d.likeUID, d.likeLoading = uid, true
	go func() {
		err := likeAlbum(mid, liked)
		a.post(func() { a.albumLikeAnswered(uid, d, liked, err) })
	}()
}

func (a *app) albumLikeAnswered(uid int64, d *albumData, liked bool, err error) {
	if a.profile == nil || a.profile.UserID != uid || d.likeUID != uid {
		return
	}
	d.likeLoading = false
	if err != nil {
		a.toast = "专辑收藏操作失败，请稍后再试"
		return
	}
	d.liked, d.likeKnown = liked, true
	// Re-read the collection next time; its ordering belongs to QQ Music.
	a.likedAlbums = nil
	if a.route.page == pagePlaylist && a.route.tab == 1 && a.isLikedPlaylist(a.route.id) {
		a.loadLikedAlbums(false)
	}
}

var readLikedIDs = qqmusic.LikedIDs

// loadLiked loads the listener's liked songs.
func (a *app) loadLiked(uid int64) {
	fetch := readLikedIDs
	var cache *player.Cache
	if a.pl != nil {
		cache = a.pl.Cache
	}
	go func() {
		if cache != nil {
			if ids, at, ok := cache.LookupLikedIDs(uid); ok {
				a.post(func() {
					if a.profile != nil && a.profile.UserID == uid && a.liked == nil {
						a.liked = make(map[int64]bool, len(ids))
						for _, id := range ids {
							a.liked[id] = true
						}
					}
				})
				if !at.IsZero() && time.Since(at) < 10*time.Minute {
					return
				}
			}
		}
		ids, err := fetch(uid)
		a.post(func() {
			if err != nil || a.profile == nil || a.profile.UserID != uid {
				return
			}
			a.liked = make(map[int64]bool, len(ids))
			for _, id := range ids {
				a.liked[id] = true
			}
			if cache != nil {
				snapshot := append([]int64(nil), ids...)
				a.homeWriter.submit(func() { cache.KeepLikedIDs(uid, snapshot) })
			}
		})
	}()
}

// toggleLike likes a song or an episode, or unlikes it, at once in the app
// and then with NetEase, which may refuse: the heart goes back then. Signed
// out, it asks the listener to sign in.
func (a *app) toggleLike(tr *qqmusic.Track) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	if tr.ProgramID != 0 {
		a.toggleProgramLike(tr.ProgramID)
		return
	}
	if a.liked == nil {
		a.liked = map[int64]bool{}
	}
	if a.likeGen == nil {
		a.likeGen = map[int64]int{}
	}
	uid := a.profile.UserID
	id, like := tr.ID, !a.liked[tr.ID]
	gen := a.likeGen[id] + 1
	a.likeGen[id] = gen
	a.setLiked(id, like)
	go func() {
		err := likeSong(id, like)
		a.post(func() {
			if a.profile == nil || a.profile.UserID != uid || a.likeGen[id] != gen {
				return
			}
			if err != nil {
				a.setLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
				return
			}
			if a.pl != nil && a.pl.Cache != nil {
				cache := a.pl.Cache
				ids := make([]int64, 0, len(a.liked))
				for id, liked := range a.liked {
					if liked {
						ids = append(ids, id)
					}
				}
				a.homeWriter.submit(func() { cache.KeepLikedIDs(uid, ids) })
			}
			// The liked songs' playlist changed: load it anew when shown.
			for _, pl := range a.mine {
				if pl.SpecialType == 5 {
					a.invalidatePlaylist(pl.ID)
					if a.route.page == pagePlaylist && a.route.id == pl.ID {
						a.loadPlaylist(pl.ID, false)
					}
				}
			}
		})
	}()
}

func (a *app) toggleProgramLike(id int64) {
	if a.programLikeGen == nil {
		a.programLikeGen = map[int64]int{}
	}
	uid := a.profile.UserID
	like := !a.likedPrograms[id]
	gen := a.programLikeGen[id] + 1
	a.programLikeGen[id] = gen
	a.setProgramLiked(id, like)
	go func() {
		err := likeProgram(id, like)
		a.post(func() {
			if a.profile == nil || a.profile.UserID != uid || a.programLikeGen[id] != gen {
				return
			}
			if err != nil {
				a.setProgramLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// isLiked reports whether the listener likes tr, a song or an episode.
func (a *app) isLiked(tr *qqmusic.Track) bool {
	if tr.ProgramID != 0 {
		return a.likedPrograms[tr.ProgramID]
	}
	return a.liked[tr.ID]
}

// likeCurrent likes the song or episode playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	a.toggleLike(tr)
	switch {
	case a.profile == nil:
		return // asked to sign in
	case !a.isLiked(tr):
		a.toast = "已取消喜欢"
	case tr.ProgramID != 0:
		a.toast = "已喜欢这期节目"
	default:
		a.toast = "已添加到我喜欢的音乐"
	}
}

func (a *app) setLiked(id int64, like bool) {
	if like {
		if a.liked == nil {
			a.liked = map[int64]bool{}
		}
		a.liked[id] = true
	} else {
		delete(a.liked, id)
	}
}

// setProgramLiked says the listener likes an episode, or doesn't, over
// what NetEase may still answer of it.
func (a *app) setProgramLiked(id int64, like bool) {
	if a.likedPrograms == nil {
		a.likedPrograms = map[int64]bool{}
	}
	a.likedPrograms[id] = like
	delete(a.askedPrograms, id)
}

// askProgramLikes asks NetEase whether the listener likes the episodes
// ids, those not asked about yet: NetEase lists no episodes they like.
// An episode it doesn't answer of shows not liked, and isn't asked again.
func (a *app) askProgramLikes(ids []int64) {
	if a.profile == nil {
		return
	}
	var ask []int64
	for _, id := range ids {
		if _, known := a.likedPrograms[id]; !known && !a.askedPrograms[id] {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return
	}
	if a.askedPrograms == nil {
		a.askedPrograms = map[int64]bool{}
	}
	for _, id := range ask {
		a.askedPrograms[id] = true
	}
	uid := a.profile.UserID
	go func() {
		liked, _ := programsLiked(ask)
		a.post(func() { a.programLikesAnswered(uid, ask, liked) })
	}()
}

// programLikesAnswered takes NetEase's answer of whether uid likes the
// episodes asked about.
func (a *app) programLikesAnswered(uid int64, asked []int64, liked map[int64]bool) {
	if a.profile == nil || a.profile.UserID != uid {
		return
	}
	for _, id := range asked {
		// A heart clicked meanwhile knows better.
		if a.askedPrograms[id] {
			a.setProgramLiked(id, liked[id])
		}
	}
}

// rowLikeButton keeps the liked heart visible and fades in the others on dwell.
func (a *app) rowLikeButton(tr *qqmusic.Track, size float32, color s.Color, revealed func() bool) {
	visible := func() bool {
		a.viewRevision()
		return a.isLiked(tr) || revealed()
	}
	alpha := ui.AnimateTo(func() float32 { return b2f(visible()) }, ui.Animation{Duration: rowHoverFadeDuration})
	ui.Box().Style(s.Width(32), s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(s.Align(s.Center), s.Justify(s.Center), ui.LiveOpacity(alpha)).
			Hidden(func() bool { return alpha.Get() <= 0.01 && !visible() }).
			IgnoreInput(func() bool { return !visible() }).Children(func() {
			a.likeButton(tr, size, color)
		})
	})
}

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little.
func (a *app) likeButton(tr *qqmusic.Track, size float32, color s.Color, surface ...buttonSurface) ui.Element {
	c := ui.Current()
	if tr.ProgramID != 0 {
		a.askProgramLikes([]int64{tr.ProgramID})
	}
	liked := func() bool {
		a.viewRevision()
		return a.isLiked(tr)
	}
	likedColor := radixRed(a.pal.dark, 9)
	if len(surface) > 0 && surface[0] == mediaSurface {
		likedColor = white
	}
	scale := ui.NewAnimated(1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	var burst time.Time
	wrap := ui.Box().Style(s.Align(s.Center), s.Justify(s.Center))
	wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !burst.IsZero() && drawBurst(p, r, size, p.Now().Sub(burst), likedColor.Alpha(1)) {
			p.RepaintNext()
		}
	})
	wrap.Children(func() {
		label := func() string {
			if liked() {
				return "取消喜欢"
			}
			return "喜欢"
		}
		button := roundButton(size, color, label(), surface...).Label(label).Style(s.Scale(scale.Get))
		button.Children(func() {
			ui.Icon(func() *ui.SVG {
				if liked() {
					return iconHeartFill
				}
				return iconHeart
			}).Style(s.Width(size), s.Height(size), s.TextColor(func() s.Color {
				if liked() {
					return likedColor
				}
				return color
			}))
		})
		button.OnClick(a.action(func() {
			if a.profile != nil {
				if a.isLiked(tr) {
					scale.Jump(0.8)
				} else {
					scale.Jump(0.2)
					burst = c.Now()
					wrap.Repaint()
				}
				scale.Set(1)
			}
			a.toggleLike(tr)
		}))
	})
	return wrap
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []s.Color{
	radixRed(false, 9), radixOrange9, radixAmber(false, 9),
	radixPurple9, radixCyan9, radixPink9,
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent s.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}
