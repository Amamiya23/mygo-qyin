package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// These load a podcast and its episodes from NetEase, and subscribe to it,
// and the podcasts the tab picks and the most popular; tests replace them.
var (
	podcastDetail    = qqmusic.PodcastDetail
	podcastPrograms  = qqmusic.PodcastPrograms
	subscribePodcast = qqmusic.SubscribePodcast

	recommendedPodcasts = qqmusic.RecommendedPodcasts
	hotPodcasts         = qqmusic.HotPodcasts
)

// programsPage is how many of a podcast's episodes load at a time.
const programsPage = 30

// podcastData is what the app has of a podcast: what it is, and its
// episodes, the newest first, as far as they have loaded.
type podcastData struct {
	podcast     *qqmusic.Podcast
	loading     bool
	err         string
	programs    []qqmusic.Program
	page        paged
	subscribing bool // a subscription or its end is on its way
	thenPlay    bool // its card's play button waits for it to load
}

func (a *app) loadPodcast(id int64) {
	d := a.podcasts[id]
	if d == nil {
		d = &podcastData{}
		a.podcasts[id] = d
	}
	if !d.page.loaded {
		a.loadPrograms(id)
	}
	if d.podcast != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		pod, err := podcastDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err, d.thenPlay = "播客加载失败", false
				return
			}
			d.podcast = pod
			a.playLoaded(d)
		})
	}()
}

// loadPrograms loads the next page of a podcast's episodes.
func (a *app) loadPrograms(id int64) {
	d := a.podcasts[id]
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := len(d.programs)
	go func() {
		programs, more, err := podcastPrograms(id, programsPage, offset)
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err, d.thenPlay = "节目加载失败", false
				return
			}
			d.programs = append(d.programs, programs...)
			d.page.loaded, d.page.more = true, more && len(programs) > 0
			// Which the listener likes, for their hearts.
			ids := make([]int64, len(programs))
			for i := range programs {
				ids[i] = programs[i].ID
			}
			a.askProgramLikes(ids)
			a.playLoaded(d)
		})
	}()
}

// playProgram plays the episodes loaded, from the one at i: those with
// audio to play.
func (a *app) playProgram(d *podcastData, i int) {
	var queue []qqmusic.Track
	at := 0
	for j := range d.programs {
		if d.programs[j].MainSong.ID == 0 {
			continue
		}
		if j <= i {
			at = len(queue)
		}
		queue = append(queue, d.programs[j].Track(d.podcast))
	}
	if len(queue) > 0 {
		a.pl.PlayQueue(queue, at)
	}
}

// playPodcast plays a podcast's episodes from the newest, from its card,
// once it and they have loaded.
func (a *app) playPodcast(id int64) {
	a.loadPodcast(id)
	d := a.podcasts[id]
	d.thenPlay = true
	a.playLoaded(d)
}

// playLoaded plays a podcast its card asked to play, once it can.
func (a *app) playLoaded(d *podcastData) {
	if d.thenPlay && d.podcast != nil && d.page.loaded {
		d.thenPlay = false
		a.playProgram(d, 0)
	}
}

// toggleSubscribe subscribes the listener to a podcast, or unsubscribes
// them, at once, going back if NetEase refuses. Signed out, it asks the
// listener to sign in.
func (a *app) toggleSubscribe(d *podcastData) {
	if d.podcast == nil || d.subscribing {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	pod := d.podcast
	tab := a.podcastTab
	sub := !pod.Subed
	pod.Subed, d.subscribing = sub, true
	if sub {
		pod.SubCount++
	} else {
		pod.SubCount--
	}
	go func() {
		err := subscribePodcast(pod.ID, sub)
		a.post(func() {
			d.subscribing = false
			switch {
			case err != nil:
				pod.Subed = !sub
				if sub {
					pod.SubCount--
				} else {
					pod.SubCount++
				}
				a.toast = "操作失败，请稍后再试"
			case sub:
				tab.subscribed(pod)
				a.toast = "已订阅"
			default:
				tab.unsubscribed(pod.ID)
				a.toast = "已取消订阅"
			}
		})
	}()
}

func (a *app) podcastPage() {
	p := a.pal
	id := a.route.id
	d := a.podcasts[id]
	if d.podcast == nil {
		if !d.loading {
			a.centered(d.err, func() { a.loadPodcast(id) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	pod := d.podcast
	cur := a.pl.Current()
	a.scrollPageRows(func(allowHover func() bool, glide *hoverGlideTarget) {
		ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 8, 0)).Children(func() {
			ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
				a.coverFill(pod.PicURL, 600, 14)
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				kind := "播客"
				if pod.Category != "" {
					kind += " · " + pod.Category
				}
				ui.Text(kind).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text(pod.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				ui.RichText(func() {
					if pod.DJ.UserID != 0 {
						a.link(pod.DJ.Nickname, p.muted, p.text, route{page: pageUser, id: pod.DJ.UserID})
						ui.Text(" · ")
					}
					ui.Textf("%d 期 · %s 人订阅", pod.ProgramCount, count(int(pod.SubCount)))
				}).Style(style.FontSize(13), style.TextColor(p.muted))
				if desc := strings.TrimSpace(pod.Description); desc != "" {
					ui.Text(strings.ReplaceAll(desc, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
				}
				ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
					pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
						a.playProgram(d, 0)
					})
					icon, label := iconPlus, "订阅"
					if pod.Subed {
						icon, label = iconCheck, "已订阅"
					}
					pillButton(icon, label, p.hover.Over(p.bg), p.text).OnClick(func() {
						a.toggleSubscribe(d)
					})
				})
			})
		})
		a.section("节目")
		for i := range d.programs {
			a.programRow(d, i, cur, allowHover, glide)
		}
		a.pageFoot(&d.page, func() { a.loadPrograms(id) })
		if d.page.loaded && len(d.programs) == 0 {
			a.empty("暂无节目")
		}
	})
}

// programRow is an episode in its podcast's list, which a click plays.
func (a *app) programRow(d *podcastData, i int, cur *qqmusic.Track, allowHover func() bool, glide *hoverGlideTarget) {
	p := a.pal
	pr := &d.programs[i]
	playing := cur != nil && cur.ProgramID == pr.ID
	row := ui.ButtonBase().Style(style.Height(60), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(8), style.Align(style.Center)).FocusRing(false).
		Label(pr.Name).Disabled(pr.MainSong.ID == 0)
	hovered := glide.background(row, p, func() bool { return playing }, allowHover)
	revealed := rowHoverReveal(row, hovered)
	row.Children(func() {
		cover := pr.CoverURL
		if cover == "" {
			cover = d.podcast.PicURL
		}
		a.cover(cover, 96, 40, 6)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			title := ui.Text(pr.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.SingleLine(true))
			if playing {
				title.Style(style.TextColor(radixGreen(p.dark, 11)))
			}
			ui.Text(time.UnixMilli(pr.CreateTime).Format("2006-01-02")).Style(style.FontSize(12), style.TextColor(p.muted))
		})
		slot := ui.Box().Style(style.Width(16), style.Height(14)).Style(style.Align(style.Center), style.Justify(style.Center))
		playAlpha := ui.AnimateTo(func() float32 { return b2f(!playing && revealed() && pr.MainSong.ID != 0) },
			ui.Animation{Duration: rowHoverFadeDuration})
		slot.Children(func() {
			if playing {
				a.nowPlayingBars(p.accent)
			} else {
				ui.Icon(iconPlay).Style(style.Width(16), style.Height(14), style.TextColor(p.text), ui.LiveOpacity(playAlpha))
			}
		})
		tr := pr.Track(d.podcast)
		a.rowLikeButton(&tr, 15, p.muted, revealed)
		ui.Text(clock(time.Duration(pr.Duration)*time.Millisecond)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(p.muted))
	})
	row.OnClick(func() {
		if playing {
			a.pl.TogglePlay()
		} else {
			a.playProgram(d, i)
		}
	})
}

// podcastRow is a podcast in a list, opening its page.
func (a *app) podcastRow(pod *qqmusic.Podcast, allowHover func() bool, glide *hoverGlideTarget) {
	p := a.pal
	row := ui.ButtonBase().Style(style.Padding(10, 12), style.Gap(14), style.Radius(10), style.Align(style.Center)).FocusRing(false).Label(pod.Name)
	hovered := glide.background(row, p, func() bool { return false }, allowHover)
	metaColor := func() style.Color {
		if hovered() {
			return p.muted.Mix(p.text, 0.22)
		}
		return p.muted
	}
	row.Children(func() {
		a.cover(pod.PicURL, 160, 64, 8)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(pod.Name).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
			meta := []string{fmt.Sprintf("%d 期", pod.ProgramCount)}
			if pod.DJ.Nickname != "" {
				meta = append([]string{pod.DJ.Nickname}, meta...)
			}
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12.5), style.TextColor(metaColor), style.SingleLine(true))
			if pod.Description != "" {
				ui.Text(pod.Description).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
			}
		})
	})
	row.OnClick(func() {
		a.open(route{page: pagePodcast, id: pod.ID})
	})
}

// programPane is what the episode playing is about, in Now Playing, in
// place of a song's lyrics.
func (a *app) programPane(tr *qqmusic.Track) {
	ui.ScrollView().Key(tr.ProgramID).Style(style.Grow(1), style.Padding(4, 12, 48, 0)).Children(func() {
		desc := strings.TrimSpace(tr.Description)
		if desc == "" {
			desc = "这期节目没有简介"
		}
		ui.Text(desc).Style(style.FontSize(15), style.LineHeight(1.7), style.TextColor(white.Alpha(0.75)))
	})
}

// podcastTab is what the podcasts tab lists: the podcasts the listener
// subscribes to, NetEase's picks, and the most popular, as far as they have
// loaded.
type podcastTab struct {
	subs    []qqmusic.Podcast // the latest subscribed first
	picks   []qqmusic.Podcast
	hot     []qqmusic.Podcast
	hotPage paged
	hotAt   int // how far into NetEase's list the next page starts
	loading bool
	err     string
}

func (a *app) loadPodcastTab() {
	t := a.podcastTab
	if t.hotPage.loaded || t.loading {
		return
	}
	t.loading, t.err = true, ""
	signedIn := a.profile != nil
	go func() {
		var subs []qqmusic.Podcast
		if signedIn {
			subs, _ = subscribedPodcasts()
		}
		picks, err1 := recommendedPodcasts()
		hot, more, err2 := hotPodcasts(programsPage, 0)
		a.post(func() {
			t.loading = false
			if err1 != nil && err2 != nil {
				t.err = "无法连接 QQ 音乐，请检查网络"
				return
			}
			t.subs, t.picks = subs, picks
			t.addHot(hot)
			t.hotPage = paged{loaded: true, more: more && len(hot) > 0}
			if err2 != nil {
				t.hotPage.err = "热门播客加载失败"
			}
		})
	}()
}

// loadHotPodcasts loads the next page of the most popular podcasts.
func (a *app) loadHotPodcasts() {
	t := a.podcastTab
	if t.hotPage.loading {
		return
	}
	t.hotPage.loading, t.hotPage.err = true, ""
	offset := t.hotAt
	go func() {
		hot, more, err := hotPodcasts(programsPage, offset)
		a.post(func() {
			t.hotPage.loading = false
			if err != nil {
				t.hotPage.err = "热门播客加载失败"
				return
			}
			t.addHot(hot)
			t.hotPage.more = more && len(hot) > 0
		})
	}()
}

// addHot lists a page of the most popular podcasts after those listed,
// but those already listed: NetEase's pages overlap, a podcast often
// coming again a page or two later.
func (t *podcastTab) addHot(page []qqmusic.Podcast) {
	t.hotAt += len(page)
	for _, pod := range page {
		if !slices.ContainsFunc(t.hot, func(p qqmusic.Podcast) bool { return p.ID == pod.ID }) {
			t.hot = append(t.hot, pod)
		}
	}
}

// subscribed lists a podcast the listener just subscribed to first, once
// the tab has loaded what they subscribe to.
func (t *podcastTab) subscribed(pod *qqmusic.Podcast) {
	if !t.hotPage.loaded {
		return
	}
	t.unsubscribed(pod.ID)
	t.subs = append([]qqmusic.Podcast{*pod}, t.subs...)
}

// unsubscribed takes a podcast out of the listener's subscriptions.
func (t *podcastTab) unsubscribed(id int64) {
	t.subs = slices.DeleteFunc(t.subs, func(p qqmusic.Podcast) bool { return p.ID == id })
}

func (a *app) podcastsPage() {
	t := a.podcastTab
	if !t.hotPage.loaded && !t.loading {
		a.centered(t.err, a.loadPodcastTab)
		return
	}
	top, bottom := a.insets()
	a.setPageScroll(a.pageState().scroll)
	ui.ScrollView().Key("podcasts").TrackScroll(a.pageState().scroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		a.heading("播客", "")
		cols := a.columns(150)
		if !t.hotPage.loaded {
			s := a.pageShimmer()
			a.section("精选播客").Style(style.Margin(0, 0, 14, 0))
			a.playlistCardsSkeleton(s, cols, 150, true)
			a.section("热门播客")
			a.playlistCardsSkeleton(s, cols*2, 150, true)
			return
		}
		// The first list starts right under the heading.
		first := true
		list := func(title string, pods []qqmusic.Podcast) {
			if len(pods) == 0 {
				return
			}
			if s := a.section(title); first {
				s.Style(style.Margin(0, 0, 14, 0))
			}
			first = false
			ui.Box().Key(title).Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range pods {
					a.podcastCard(&pods[i])
				}
			})
		}
		list("我的订阅", t.subs)
		list("精选播客", t.picks)
		list("热门播客", t.hot)
		a.pageFoot(&t.hotPage, a.loadHotPodcasts)
	})
}

// podcastCard is a podcast's cover over its name and, for those the
// listener subscribes to, its newest episode; for the others, why to
// listen.
func (a *app) podcastCard(pod *qqmusic.Podcast) {
	sub := pod.LastProgram
	if sub == "" {
		sub = pod.RcmdText
	}
	if sub == "" {
		sub = pod.DJ.Nickname
	}
	id := pod.ID
	a.coverCard(pod.Name, pod.PicURL, pod.PlayCount, sub, func() { a.playPodcast(id) }).
		OnClick(func() { a.open(route{page: pagePodcast, id: id}) })
}
