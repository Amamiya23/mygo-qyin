package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// userDetail and userPlaylists load a user and their playlists from
// NetEase, and followedArtists and subscribedPodcasts what the listener
// follows; tests replace them.
var (
	userDetail           = qqmusic.UserDetail
	userPlaylists        = qqmusic.UserPlaylists
	followedArtists      = qqmusic.FollowedArtists
	subscribedPodcasts   = qqmusic.SubscribedPodcasts
	userMembership       = qqmusic.UserMembership
	userMembershipExpiry = qqmusic.UserMembershipExpiry
	userMembershipDates  = qqmusic.UserMembershipDates
)

// userData is what the app has of a user: who they are, and the playlists
// they made that anyone may see. Of the listener's own page, it has the
// artists they follow and the podcasts they subscribe to too, which
// NetEase shows no one else.
type userData struct {
	user      *qqmusic.User
	playlists []qqmusic.Playlist
	loading   int // how many of the two are on their way
	err       string

	artists       []qqmusic.ArtistProfile
	podcasts      []qqmusic.Podcast
	artistsShown  bool // whether artists has loaded once
	podcastsShown bool
	subsLoading   int
	membership    qqmusic.Membership
	memberLoading bool
	memberErr     bool
	memberExpiry  string
	expiryLoading bool
	expiryErr     bool
	greenExpiry   string
	superExpiry   string
}

func (a *app) loadUser(id int64) {
	d := a.users[id]
	if d == nil {
		d = &userData{}
		a.users[id] = d
	}
	if a.profile != nil && a.profile.UserID == id {
		a.loadSubscriptions(d)
		a.loadMembership(id, d)
	}
	if d.user != nil || d.loading > 0 {
		return
	}
	d.loading, d.err = 2, ""
	go func() {
		u, err := userDetail(id)
		a.post(func() {
			d.loading--
			if err != nil {
				d.err = "用户加载失败"
				return
			}
			d.user = u
		})
	}()
	go func() {
		made, _, err := userPlaylists(id)
		a.post(func() {
			d.loading--
			if err == nil {
				d.playlists = publicPlaylists(made, id)
			}
		})
	}()
}

func (a *app) loadMembership(id int64, d *userData) {
	if d.memberLoading {
		return
	}
	d.memberLoading, d.memberErr = true, false
	fetch := userMembership
	go func() {
		level, err := fetch()
		a.post(func() { a.acceptMembership(id, d, level, err) })
	}()
}

func (a *app) acceptMembership(id int64, d *userData, level qqmusic.Membership, err error) {
	if a.profile == nil || a.profile.UserID != id || a.users[id] != d {
		return
	}
	d.memberLoading, d.memberErr = false, err != nil
	if err != nil {
		a.loadMembershipDates(id, d)
	}
	if err == nil {
		if d.membership != level {
			d.memberExpiry = ""
		}
		d.membership = level
		d.expiryErr = false
		if level == qqmusic.MembershipGreen || level == qqmusic.MembershipSuper {
			a.loadMembershipExpiry(id, d, level)
		}
	}
}

func (a *app) loadMembershipDates(id int64, d *userData) {
	if d.expiryLoading {
		return
	}
	d.expiryLoading, d.expiryErr = true, false
	fetch := userMembershipDates
	go func() {
		green, super, err := fetch()
		a.post(func() {
			if a.profile == nil || a.profile.UserID != id || a.users[id] != d {
				return
			}
			d.expiryLoading, d.expiryErr = false, err != nil
			if !d.memberErr && (d.membership == qqmusic.MembershipGreen || d.membership == qqmusic.MembershipSuper) {
				a.loadMembershipExpiry(id, d, d.membership)
				return
			}
			if err == nil {
				d.greenExpiry, d.superExpiry = green, super
			}
		})
	}()
}

func (a *app) loadMembershipExpiry(id int64, d *userData, level qqmusic.Membership) {
	if d.expiryLoading {
		return
	}
	d.expiryLoading, d.expiryErr = true, false
	fetch := userMembershipExpiry
	go func() {
		expiry, err := fetch(level)
		a.post(func() { a.acceptMembershipExpiry(id, d, level, expiry, err) })
	}()
}

func (a *app) acceptMembershipExpiry(id int64, d *userData, level qqmusic.Membership, expiry string, err error) {
	if a.profile == nil || a.profile.UserID != id || a.users[id] != d {
		return
	}
	d.expiryLoading = false
	if d.memberErr {
		a.loadMembershipDates(id, d)
		return
	}
	if d.membership != level {
		if d.membership == qqmusic.MembershipGreen || d.membership == qqmusic.MembershipSuper {
			a.loadMembershipExpiry(id, d, d.membership)
		}
		return
	}
	d.expiryErr = err != nil
	if err == nil {
		d.memberExpiry = expiry
	}
}

func (a *app) membershipBadge(id int64, d *userData) {
	p := a.pal
	label, ink, background := "会员状态未知", p.muted, radixSage(p.dark, 3)
	switch d.membership {
	case qqmusic.MembershipSuper:
		label, ink, background = "超级会员", radixAmber(p.dark, 11), radixAmber(p.dark, 3)
	case qqmusic.MembershipGreen:
		label, ink, background = "绿钻会员", radixGreen(p.dark, 11), radixGreen(p.dark, 3)
	case qqmusic.MembershipFree:
		label = "免费账号"
	}
	if d.memberErr {
		label, ink, background = "会员状态暂不可用", p.muted, radixSage(p.dark, 3)
	} else if d.memberLoading && d.membership == "" {
		label = "正在查询会员状态"
	}
	ui.Row().Style(style.Shrink(1), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Box().Style(style.Padding(3, 8), style.Radius(4), style.Background(background)).Children(func() {
			ui.Text(label).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(ink), style.SingleLine(true))
		})
		if !d.memberErr && !d.expiryErr && d.memberExpiry != "" {
			ui.Text(d.memberExpiry+" 到期").Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
		}
		if d.memberErr {
			ui.ButtonBase().Label("重试会员状态").Style(style.Padding(4, 6)).Children(func() {
				ui.Text("重试").Style(style.FontSize(12), style.TextColor(p.accent))
			}).OnClick(a.action(func() {
				a.loadMembership(id, d)
			}))
		}
		if d.memberErr && !d.expiryErr {
			if d.greenExpiry != "" {
				ui.Text("绿钻有效期至 "+d.greenExpiry).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
			}
			if d.superExpiry != "" {
				ui.Text("超级会员有效期至 "+d.superExpiry).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
			}
		}
		if !d.memberErr && d.expiryErr {
			ui.ButtonBase().Label("重试到期时间").Style(style.Padding(4, 6)).Children(func() {
				ui.Text("到期时间获取失败，重试").Style(style.FontSize(12), style.TextColor(p.accent))
			}).OnClick(a.action(func() {
				a.loadMembershipExpiry(id, d, d.membership)
			}))
		}
	})
}

// loadSubscriptions loads the artists the listener follows and the
// podcasts they subscribe to, each time their page shows: they follow and
// subscribe on other pages, and these keep up. What they had shows while
// the lists are on their way.
func (a *app) loadSubscriptions(d *userData) {
	if d.subsLoading > 0 {
		return
	}
	d.subsLoading = 2
	go func() {
		ars, err := followedArtists()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.artists, d.artistsShown = ars, true
			}
		})
	}()
	go func() {
		pods, err := subscribedPodcasts()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.podcasts, d.podcastsShown = pods, true
			}
		})
	}()
}

// publicPlaylists are the playlists of lists a user made that anyone may
// see: their own, as made lists those they saved too, but not their
// private ones.
func publicPlaylists(lists []qqmusic.Playlist, uid int64) []qqmusic.Playlist {
	var out []qqmusic.Playlist
	for _, pl := range lists {
		if pl.Creator.UserID == uid && pl.Privacy != 10 {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) userPage() {
	p := a.pal
	id := a.route.id
	d := a.users[id]
	if d.user == nil {
		if d.loading == 0 {
			a.centered(d.err, func() { a.loadUser(id) })
			return
		}
		s := a.pageShimmer()
		a.scrollPage(func() {
			a.playlistHeaderSkeleton(s)
			a.playlistCardsSkeleton(s, a.columns(168), 168, false)
		})
		return
	}
	u := d.user
	own := a.profile != nil && a.profile.UserID == id
	a.scrollPageRows(func(allowHover func() bool, glide *hoverGlideTarget) {
		ui.Row().Style(style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(artistPhotoSize), style.Height(artistPhotoSize)).Style(style.Radius(artistPhotoSize/2), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
				a.coverFill(u.AvatarURL, 600, artistPhotoSize/2)
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Start), style.Gap(8)).Children(func() {
				ui.Text(u.Nickname).Style(style.MinWidth(0), style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				if own {
					a.membershipBadge(id, d)
				}
				if u.Signature != "" {
					ui.Text(u.Signature).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45))
				}
			})
		})
		a.section("创建的歌单")
		switch {
		case d.loading > 0:
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168), 168, false)
		case len(d.playlists) == 0:
			a.empty("暂无公开歌单")
		default:
			ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range d.playlists {
					a.playlistCard(&d.playlists[i])
				}
			})
		}
		if own && d.podcastsShown {
			a.section("订阅的播客")
			if len(d.podcasts) == 0 {
				a.empty("还没有订阅播客")
			}
			columns := a.columns(340)
			var podcastGlide *hoverGlideTarget
			if columns == 1 {
				podcastGlide = glide
			}
			ui.Box().Style(style.Columns(style.Repeat(columns, style.Fr(1))), style.GapX(8), style.GapY(4), style.Margin(0, -12)).Children(func() {
				for i := range d.podcasts {
					a.podcastRow(&d.podcasts[i], allowHover, podcastGlide)
				}
			})
		}
		if own && d.artistsShown {
			a.section("关注的歌手")
			if len(d.artists) == 0 {
				a.empty("还没有关注歌手")
			}
			ui.Box().Style(style.Columns(style.Repeat(a.columns(132), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range d.artists {
					a.artistCard(&d.artists[i])
				}
			})
		}
	})
}

// userRow is a user in a list, opening their page.
func (a *app) userRow(u *qqmusic.User, allowHover func() bool, glide *hoverGlideTarget) {
	p := a.pal
	row := ui.ButtonBase().Style(style.Padding(10, 12), style.Gap(14), style.Radius(10), style.Align(style.Center)).FocusRing(false).Label(u.Nickname)
	hovered := glide.background(row, p, func() bool { return false }, allowHover)
	metaColor := func() style.Color {
		if hovered() {
			return p.muted.Mix(p.text, 0.22)
		}
		return p.muted
	}
	row.Children(func() {
		a.cover(u.AvatarURL, 120, 48, 24)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(u.Nickname).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
			if u.Signature != "" {
				ui.Text(u.Signature).Style(style.FontSize(12.5), style.TextColor(metaColor), style.SingleLine(true))
			}
		})
	})
	row.OnClick(func() {
		a.open(route{page: pageUser, id: u.UserID})
	})
}
