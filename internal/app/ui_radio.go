package app

import (
	"math/rand/v2"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", and the heart mode of the liked songs, as "heart".

const heartRadio = "heart"

var fmModes = []struct{ mode, label string }{
	{qqmusic.FMDefault, "推荐"},
}

func fmRadio(mode string) string { return "fm:" + mode }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "电台 · " + m.label
		}
	}
	return "电台"
}

func playable(tracks []qqmusic.Track) []qqmusic.Track {
	var out []qqmusic.Track
	for _, t := range tracks {
		if t.Playable() {
			out = append(out, t)
		}
	}
	return out
}

// likedPlaylist returns the ID of the listener's liked songs, or 0.
func (a *app) likedPlaylist() int64 {
	for _, pl := range a.mine {
		if pl.SpecialType == 5 {
			return pl.ID
		}
	}
	return 0
}

// radioFeed returns what gives the radio name more tracks: it loads them
// on a goroutine, and gives them to got on the main thread, none if it
// cannot.
func (a *app) radioFeed(name string) func(got func([]qqmusic.Track)) {
	return func(got func([]qqmusic.Track)) {
		var fetch func() ([]qqmusic.Track, error)
		switch {
		case strings.HasPrefix(name, "fm:"):
			mode := strings.TrimPrefix(name, "fm:")
			fetch = func() ([]qqmusic.Track, error) { return qqmusic.PersonalFM(mode) }
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			q, pid := a.pl.Queue(), a.likedPlaylist()
			if len(q) == 0 || pid == 0 {
				got(nil)
				return
			}
			start, last := q[0].ID, q[len(q)-1].ID
			fetch = func() ([]qqmusic.Track, error) { return qqmusic.HeartMode(last, start, pid) }
		default:
			got(nil)
			return
		}
		go func() {
			// The FM gives a song or three at a time, some of them VIP
			// songs the listener may not play: ask again for those.
			var tracks []qqmusic.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := fetch()
				if err != nil {
					break
				}
				tracks = playable(more)
			}
			a.post(func() { got(tracks) })
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	if a.profile == nil {
		a.openLogin()
		return
	}
	name := fmRadio(fmModes[a.fmMode].mode)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	feed := a.radioFeed(name)
	feed(func(tracks []qqmusic.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.toast = "电台 暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	if name != heartRadio {
		label = "电台"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id := tr.ID
	a.pl.Next()
	go qqmusic.FMTrash(id)
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid == 0 {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.nowPlaying = true
		return
	}
	var seed *qqmusic.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.ID] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[pid]
	a.radioStarting = heartRadio
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = qqmusic.PlaylistDetail(pid)
			}
			if liked != nil {
				if ok := playable(liked.Tracks); len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []qqmusic.Track
		var err error
		if seed != nil {
			more, err = qqmusic.HeartMode(seed.ID, seed.ID, pid)
		}
		a.post(func() {
			if a.radioStarting != heartRadio {
				return
			}
			a.radioStarting = ""
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			more = playable(more)
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().ID == seed.ID {
				a.pl.RadioFrom(heartRadio, more, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]qqmusic.Track{*seed}, more...), a.radioFeed(heartRadio))
		})
	}()
}

// fmPage is the personal FM: what it plays, large, over its cover's
// colors, with the FM's own controls.
func (a *app) fmPage() {
	top, bottom := a.insets()
	scroll := a.pageState().scroll
	a.setPageScroll(scroll)
	ui.ScrollView().Key("fm").TrackScroll(scroll).Style(style.Grow(1), style.Padding(func() style.Edges {
		top, bottom := a.insets()
		return style.Pad(top+pageGap, pagePad, bottom+48, pagePad)
	})).ScrollbarInsets(style.Pad(top, 0, bottom, 0)).Children(func() {
		ui.Row().Style(style.Align(style.End)).Children(func() {
			ui.Box().Style(style.Grow(1)).Children(func() { a.heading("电台", "无尽推荐") })
			ui.Box().Style(style.Margin(0, 0, 22, 0)).Children(func() {
				labels := make([]string, len(fmModes))
				for i, mode := range fmModes {
					labels[i] = mode.label
				}
				ui.DynamicOn(func() int {
					a.viewRevision()
					for i, mode := range fmModes {
						if a.pl.Radio() == fmRadio(mode.mode) {
							return i
						}
					}
					return a.fmMode
				}, func(mode int) {
					segmented(&mode, a.action(func() {
						a.fmMode = mode
						if strings.HasPrefix(a.pl.Radio(), "fm:") {
							a.playFM()
						}
					}), labels...)
				})
			})
		})
		a.fmCard()
	})
}

// fmCard shows the song the FM plays, or how to start it.
func (a *app) fmCard() {
	pl := a.pl
	track := ui.NewMemo(func() *qqmusic.Track {
		a.viewRevision()
		if strings.HasPrefix(pl.Radio(), "fm:") {
			return pl.Current()
		}
		return nil
	})
	bmp := ui.NewMemo(func() *ui.Bitmap {
		a.artRevision()
		if tr := track.Get(); tr != nil {
			return backdrop(a.art.get(qqmusic.Sized(tr.Album.PicURL, 600), artBackdrop))
		}
		return nil
	})
	fade := ui.AnimateTo(func() float32 { return b2f(bmp.Get() != nil) }, artFade)
	full := style.Of(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	ui.Box().Key("fm-card").Style(style.Height(320), style.Radius(24), style.Background(radixSage(true, 3)), style.TextColor(white),
		style.Dynamic(func() style.Attr {
			a.viewRevision()
			return style.Shadow(style.BoxShadow{Y: 18, Blur: 44, Spread: -16, Color: a.pal.cardShade})
		})).Children(func() {
		ui.Box().Style(full, style.Radius(24), ui.GradientFill(ui.LinearGradient{
			Angle: 135, Oklab: true, From: radixGreen(true, 6), To: radixSage(true, 2),
		}))
		ui.Show(func() bool { return bmp.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return bmp.Get() }).Fit(ui.Cover).Style(full, style.Radius(24), ui.LiveOpacity(fade.Get))
		})
		ui.Box().Style(full, style.Radius(24), ui.GradientFill(ui.LinearGradient{
			Angle: 90, Stops: []ui.GradientStop{{Color: radixInk.Alpha(0.35), At: 0}, {Color: radixInk.Alpha(0.1), At: 1}},
		}))
		ui.Row().Style(full, style.Padding(36, 40), style.Gap(40), style.Align(style.Center)).Children(func() {
			a.fmCovers(track)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(iconRadio).Style(style.Width(14), style.Height(14), style.TextColor(white.Alpha(0.75)))
					ui.Text(func() string {
						a.viewRevision()
						if name := pl.Radio(); strings.HasPrefix(name, "fm:") {
							return radioLabel(name)
						}
						return radioLabel(fmRadio(fmModes[a.fmMode].mode))
					}).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white.Alpha(0.75)))
				})
				ui.DynamicOn(track.Get, func(tr *qqmusic.Track) {
					if tr == nil {
						a.fmStartButton()
					} else {
						a.fmTrackDetails(tr)
					}
				})
			})
		})
	})
}

func (a *app) fmStartButton() {
	ui.Text("听见更多好音乐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
	ui.Text("根据你的口味，一首接一首，不停推荐").Style(style.FontSize(13.5), style.TextColor(white.Alpha(0.75)))
	ui.Row().Style(style.Margin(18, 0, 0, 0)).Children(func() {
		ui.DynamicOn(func() bool {
			a.viewRevision()
			return strings.HasPrefix(a.radioStarting, "fm:")
		}, func(starting bool) {
			label := "开始收听"
			if starting {
				label = "正在调频…"
			}
			pillButton(iconPlay, label, white, radixSage(false, 12)).OnClick(a.action(a.playFM))
		})
	})
}

func (a *app) fmTrackDetails(tr *qqmusic.Track) {
	pl := a.pl
	ui.Text(tr.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
	ui.Show(func() bool { a.viewRevision(); return pl.Loading() }, func() {
		ui.Text("正在缓冲…").Style(style.FontSize(14), style.TextColor(white.Alpha(0.7)), style.SingleLine(true))
	}, func() {
		ui.Show(func() bool { a.viewRevision(); return pl.Err() != "" }, func() {
			ui.Text(func() string { a.viewRevision(); return pl.Err() }).Style(style.FontSize(14), style.TextColor(white), style.SingleLine(true))
		}, func() {
			a.artistLinks(tr, white.Alpha(0.7), white, true).Style(style.FontSize(14), style.SingleLine(true))
		})
	})
	ui.Row().Style(style.Gap(14), style.Align(style.Center), style.Margin(20, 0, 0, -8)).Children(func() {
		a.likeButton(tr, 20, white.Alpha(0.8))
		ui.ButtonBase().Key("play").Style(style.Width(56), style.Height(56), style.Align(style.Center), style.Justify(style.Center),
			style.Radius(999), style.Background(white), style.TextColor(radixSage(false, 12)),
			style.Hover(style.Scale(1.05)), style.Pressed(style.Scale(0.92)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).
			Label("播放/暂停").Children(func() {
			playPauseState(func() bool { a.viewRevision(); return pl.Playing() }, 22)
		}).OnClick(a.action(pl.TogglePlay))
		iconButton(iconNext, 20, white.Alpha(0.8), "下一首").OnClick(a.action(pl.Next))
	})
}

// fmCovers stacks the cover playing over the next one's, which peeks out
// behind it, tilted, as the FM's own player shows them.
func (a *app) fmCovers(track *ui.Memo[*qqmusic.Track]) {
	const size = 232
	ui.Box().Style(style.Width(size+36), style.Height(size), style.NoShrink(true)).Children(func() {
		ui.DynamicOn(func() string {
			a.viewRevision()
			if track.Get() != nil {
				order, at := a.pl.PlayOrder()
				if at >= 0 && at+1 < len(order) {
					queue, index := a.pl.Queue(), order[at+1]
					if index >= 0 && index < len(queue) {
						return queue[index].Album.PicURL
					}
				}
			}
			return ""
		}, func(url string) {
			if url != "" {
				ui.Box().Style(style.Position(style.Absolute), style.Top(16), style.Left(36), style.Width(size-32), style.Height(size-32),
					style.Radius(14), style.Opacity(0.55), style.Background(white.Alpha(0.12)),
					style.Shadow(style.BoxShadow{Y: 10, Blur: 24, Spread: -8, Color: radixInk.Alpha(0.4)}),
					style.Pose(style.Transform{Rotate: 6, X: 14})).
					Children(func() { a.coverFill(url, 400, 14) })
			}
		})
		scale := func() float32 {
			a.viewRevision()
			if track.Get() != nil && !a.pl.Playing() {
				return 0.94
			}
			return 1
		}
		ui.Box().Key("front").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(size), style.Height(size),
			style.Radius(16), style.Background(white.Alpha(0.12)), style.Align(style.Center), style.Justify(style.Center),
			style.Shadow(style.BoxShadow{Y: 20, Blur: 44, Spread: -10, Color: radixInk.Alpha(0.55)}),
			style.Scale(scale), ui.Animate(&ui.Transition{
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}},
				Pose:      true,
			})).Children(func() {
			ui.DynamicOn(track.Get, func(tr *qqmusic.Track) {
				if tr == nil {
					ui.Icon(iconRadio).Style(style.Width(64), style.Height(64), style.TextColor(white.Alpha(0.85)))
					return
				}
				ui.Box().Key(tr.ID).Style(style.Width(style.Fill), style.Height(style.Fill),
					style.Enter(style.Scale(0.92)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).
					Children(func() { a.coverFill(tr.Album.PicURL, 600, 16) })
			})
		})
	})
}

// heartCard starts heart mode: songs like those the listener likes.
func (a *app) heartCard(p palette) {
	on := func() bool { a.viewRevision(); return a.pl.Radio() == heartRadio }
	ui.Row().Style(style.Padding(22, 26), style.Gap(20), style.Radius(18), style.Align(style.Center), style.Background(p.hover)).Children(func() {
		ui.Box().Style(style.Width(56), style.Height(56), style.Radius(16), style.Align(style.Center),
			style.Justify(style.Center), style.NoShrink(true), ui.GradientFill(ui.LinearGradient{
				Angle: 135, Oklab: true, From: radixGreen(false, 9), To: radixGreen(false, 10),
			}), style.TextColor(white)).Children(func() { ui.Icon(iconHeartFill).Style(style.Width(26), style.Height(26)) })
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text("从你喜欢的音乐出发").Style(style.FontSize(15), style.FontWeight(700))
			ui.Text("根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").Style(style.FontSize(12.5), style.TextColor(p.muted))
		})
		ui.Show(on, func() {
			pillButton(iconX, "退出心动模式", p.press.Over(p.bg), p.text).OnClick(a.action(a.exitRadio))
		})
		ui.DynamicOn(func() string {
			a.viewRevision()
			switch {
			case a.profile == nil:
				return "登录后开启"
			case on():
				return "正在播放"
			case a.radioStarting == heartRadio:
				return "正在开启…"
			default:
				return "开启心动模式"
			}
		}, func(label string) {
			pillButton(iconHeartFill, label, p.accent, p.onAccent).OnClick(a.action(a.startHeartMode))
		})
	})
}
