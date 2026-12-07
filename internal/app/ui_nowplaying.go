package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

var white = radixPaper

var npSpring = ui.SpringOptions{Duration: 340 * time.Millisecond}

type nowPlayingState struct {
	progress, shift *ui.Signal[float32]
	held            *ui.Signal[bool]
}

func (a *app) npReadState() *nowPlayingState {
	if a.npView == nil {
		a.npView = &nowPlayingState{ui.NewSignal(a.npT), ui.NewSignal(a.npShift), ui.NewSignal(a.npHeld)}
	}
	return a.npView
}

func (a *app) npProgress() float32 { return a.npReadState().progress.Get() }

// npState reports the open target and whether the transition has settled.
func (a *app) npState() (open, settled bool) {
	a.viewRevision()
	open = a.nowPlaying && a.pl.Current() != nil
	np := a.npReadState()
	p, shift, held := np.progress.Get(), np.shift.Get(), np.held.Get()
	if open {
		return true, p >= 1 && shift == 0 && !held
	}
	return false, p <= 0
}

// nowPlayingLayer grows Now Playing out of the bar's cover and shrinks it
// back there, keeping the whole card over both the page and the sidebar.
// A pull follows the pointer, closing when let go far or fast enough.
func (a *app) nowPlayingLayer() {
	c := ui.Current()
	np := a.npReadState()
	progress := ui.NewAnimated(b2f(a.nowPlaying && a.pl.Current() != nil), ui.Animation{Spring: npSpring})
	shift := ui.NewAnimated(np.shift.Peek(), ui.Animation{Spring: npSpring})
	windowSize := c.Size()
	open := func() bool {
		a.viewRevision()
		return a.nowPlaying && a.pl.Current() != nil
	}
	var closeVelocity float32
	type opening struct{ open, still bool }
	ui.Watch(func() opening {
		return opening{open(), c.Preferences().ReduceMotion}
	}, func(state, _ opening) {
		on := state.open
		a.npStill = state.still
		anim := ui.Animation{Spring: npSpring}
		if a.npStill {
			anim = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}
		} else if !on {
			anim.Spring.Velocity = closeVelocity
		}
		progress.Animate(b2f(on), anim)
		if a.npOpen != on {
			a.npOpen = on
			if !on {
				a.lyricsSizeOpen = false
				a.stageStyleOpen = false
			}
			if a.win != nil {
				buttons := mygo.ThemeSystem
				if on {
					buttons = mygo.ThemeDark
				}
				a.win.SetWindowButtonsTheme(buttons)
			}
		}
	})
	ui.Watch(func() ui.Point {
		return ui.Point{X: clamp01(progress.Get()), Y: shift.Get()}
	}, func(value, _ ui.Point) {
		a.npT, a.npShift = value.X, value.Y
		np.progress.Set(a.npT)
		np.shift.Set(a.npShift)
	})
	ui.Show(func() bool {
		a.viewRevision()
		return a.pl.Current() != nil && (open() || np.progress.Get() > 0)
	}, func() {
		layer := ui.Box().Key("now-playing-layer").Style(fullPlaybackLayer(), ui.LiveOpacity(func() float32 {
			if c.Preferences().ReduceMotion {
				return np.progress.Get()
			}
			return 1
		})).IgnoreInput(func() bool { return !open() })
		var startY, lastY, velocity float32
		var lastAt time.Time
		layer.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 {
				return
			}
			h := max(1, windowSize.Peek().Height)
			switch ev.Kind {
			case ui.PointerPress:
				startY, lastY, lastAt, velocity = ev.Window.Y, ev.Window.Y, c.Now(), 0
				a.npHeld = true
				np.held.Set(true)
			case ui.PointerMove:
				if !a.npHeld {
					return
				}
				now := c.Now()
				if dt := now.Sub(lastAt).Seconds(); dt > 0 && ev.Window.Y != lastY {
					velocity = (ev.Window.Y - lastY) / float32(dt)
					lastY, lastAt = ev.Window.Y, now
				}
				a.npPull = ev.Window.Y - startY
				if !a.npStill {
					shift.Jump(ui.Rubberband(a.npPull, 0, h, h))
				}
			case ui.PointerRelease, ui.PointerCancel:
				if ev.Kind == ui.PointerRelease && open() &&
					(a.npPull > h*0.2 || a.npPull > 24 && c.Now().Sub(lastAt) < 100*time.Millisecond && velocity > 700) {
					closeVelocity = -max(velocity, 0) / h
					a.nowPlaying = false
					a.refreshView()
				}
				a.npHeld, a.npPull = false, 0
				np.held.Set(false)
				shift.Set(0)
			}
		})
		ui.OnCleanup(func() {
			a.npHeld, a.npPull = false, 0
			np.held.Set(false)
			shift.Jump(0)
			closeVelocity = 0
			if a.backdropCache.style != backdropFog {
				a.backdropCache.canvas, a.backdropCache.before = nil, nil
			}
			a.queueList, a.queueAt, a.wallState.track = nil, -1, 0
		})
		inset := func() (ui.Rect, ui.Size) {
			size := windowSize.Get()
			if c.Preferences().ReduceMotion {
				return ui.Rect{W: size.Width, H: size.Height}, size
			}
			k := 1 - np.progress.Get()
			from := a.npFromRect(size.Width, size.Height)
			return ui.Rect{
				X: from.X * k, Y: from.Y * k,
				W: lerp(size.Width, from.W, k), H: lerp(size.Height, from.H, k),
			}, size
		}
		layer.Children(func() {
			ui.Box().Key("card").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Dynamic(func() mygostyle.Attr {
				r, size := inset()
				y := np.shift.Get()
				return mygostyle.Of(mygostyle.Left(r.X), mygostyle.Top(r.Y), mygostyle.Width(r.W), mygostyle.Height(r.H),
					mygostyle.Overflow(mygostyle.Clip), mygostyle.Radius(npFromRadius*(1-np.progress.Get())+28*clamp01(y/120)),
					mygostyle.Origin(0.5, 0), mygostyle.Y(y), mygostyle.Scale(1-0.12*clamp01(y/max(size.Height, 1))))
			})).Children(func() {
				ui.Box().Key("canvas").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Dynamic(func() mygostyle.Attr {
					r, size := inset()
					return mygostyle.Of(mygostyle.Left(-r.X), mygostyle.Top(-r.Y), mygostyle.Width(size.Width), mygostyle.Height(size.Height))
				})).Children(a.nowPlayingView)
			})
		})
	})
}

func fullPlaybackLayer() mygostyle.Attr {
	return mygostyle.Of(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0))
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	c := ui.Current()
	hover := ui.NewSignal(false)
	pointerIn := func() bool {
		a.viewRevision()
		return hover.Get() || a.stageStyleOpen || a.lyricsSizeOpen || a.lyricsSizeTrigger.Focused()
	}
	root := ui.Box().Key("now-playing").Style(fullPlaybackLayer(), mygostyle.TextColor(white),
		mygostyle.Background(func() mygostyle.Color {
			bg := radixSage(true, 1)
			if c.Preferences().ReduceMotion {
				return bg
			}
			return bg.Alpha(smoothstep(0, 0.35, a.npProgress()))
		})).OnHover(hover.Set)
	size := c.Size()
	type composition struct {
		track *qqmusic.Track
		art   *artwork
		pane  int
	}
	content := ui.NewMemo(func() composition {
		a.viewRevision()
		a.artRevision()
		tr := a.pl.Current()
		if tr == nil {
			return composition{}
		}
		return composition{tr, a.art.get(qqmusic.Sized(tr.Album.PicURL, 600), artBackdrop), a.paneForTrack(tr)}
	})
	track := func() *qqmusic.Track { return content.Get().track }
	pane := func() int { return content.Get().pane }
	ui.Watch(pane, func(value, _ int) {
		a.npPane = value
		if value != paneQueue {
			a.queueList, a.queueAt = nil, -1
		}
		if value != paneWall {
			a.wallState.track = 0
		}
	})
	ui.Watch(track, func(tr, _ *qqmusic.Track) {
		if tr != nil {
			a.commentsFor(tr)
		}
	})
	background := ui.NewMemo(func() *artwork {
		parts := content.Get()
		if parts.art == nil && parts.track != nil && parts.track.Album.PicURL != "" {
			return a.npArt
		}
		return parts.art
	})
	ui.Watch(background.Get, func(art, _ *artwork) { a.npArt = art })
	tint := func() mygostyle.Color {
		if art := background.Get(); art != nil && !art.failed {
			return art.tint
		}
		return radixSage(true, 9)
	}
	accent := func() mygostyle.Color { return tint().Mix(white, 0.45) }
	root.Children(func() {
		// The shaded cover fills the window beneath all the controls.
		ui.Box().Key("bloom").Style(fullPlaybackLayer(),
			ui.LiveOpacity(func() float32 {
				if c.Preferences().ReduceMotion {
					return 1
				}
				return smoothstep(0.05, 0.55, a.npProgress())
			}),
			mygostyle.Dynamic(func() mygostyle.Attr {
				box := size.Get()
				from := a.npFromRect(box.Width, box.Height)
				return mygostyle.Origin((from.X+24)/max(box.Width, 1), (from.Y+24)/max(box.Height, 1))
			}),
			mygostyle.Scale(func() float32 {
				if c.Preferences().ReduceMotion {
					return 1
				}
				return 1 + 0.3*(1-a.npProgress())
			})).PassThrough(true).Children(func() {
			ui.DynamicOn(background.Get, func(art *artwork) { a.backdrop(art, ui.Untrack(tint)) })
		})
		ui.Column().Style(fullPlaybackLayer(), mygostyle.Padding(topBar(), 0, 0, 0)).Children(func() {
			type layout struct {
				mode int
				size ui.Size
			}
			ui.DynamicOn(func() layout {
				mode := pane()
				if mode != paneStage && mode != paneWall {
					mode = paneLyrics
				}
				return layout{mode, size.Get()}
			}, func(body layout) {
				w, h := body.size.Width, body.size.Height
				switch body.mode {
				case paneStage:
					a.npRise(reveal(npTabsRow(w, h), pointerIn), 0).Children(func() {
						a.paneTabs()
						a.stageStyleButton()
					})
					ui.DynamicOn(content.Get, func(parts composition) {
						if parts.track != nil {
							color := ui.Untrack(accent)
							a.stage(parts.track, color)
							a.stageBar(parts.track, parts.art, color)
						}
					})
				case paneWall:
					ui.DynamicOn(content.Get, func(parts composition) {
						if parts.track != nil {
							a.wallPane(parts.track, parts.art, ui.Untrack(accent), w, h, pointerIn)
						}
					})
				default:
					a.nowPlayingBody(track, pane, accent, w, h, pointerIn)
				}
			})
		})
		// This control stays above the background and the pane.
		ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0),
			mygostyle.Height(topBar()), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).DragWindow().Children(func() {
			a.npRise(reveal(npCollapseButton(), pointerIn), 0).OnClick(func() {
				a.nowPlaying = false
				a.refreshView()
			})
		})
	})
}

func (a *app) paneForTrack(tr *qqmusic.Track) int {
	pane := a.npPane
	if tr.ProgramID == 0 {
		if pane == paneProgram || pane == paneCaptions {
			return a.lyricsPaneChosen()
		}
		return pane
	}
	switch pane {
	case paneWall:
		return paneQueue
	case paneLyrics, paneStage:
		if a.captionsOn() {
			return paneCaptions
		}
		return paneProgram
	case paneCaptions:
		if !a.captionsShown() {
			return paneProgram
		}
	}
	return pane
}

func (a *app) nowPlayingBody(track func() *qqmusic.Track, selectedPane func() int, accent func() mygostyle.Color, w, h float32, pointerIn func() bool) {
	pl := a.pl

	coverSize := max(48, npCoverSize(w, h))
	side := max(coverSize, 280)
	padX := npSideX(w)
	a.npRise(reveal(npTabsRow(w, h), pointerIn), 0).Children(func() {
		a.paneTabs()
		ui.Show(func() bool { return selectedPane() == paneLyrics }, a.lyricsSizeButton)
	})
	position := a.playbackPosition()
	ui.Row().Style(mygostyle.Grow(1), mygostyle.Padding(0, padX, 44, padX), mygostyle.Gap(72), mygostyle.Align(mygostyle.Stretch)).Children(func() {
		var anchor ui.Element
		left := ui.Column().Style(mygostyle.Width(side), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(0))
		left.Children(func() {
			anchor = ui.Box().Key("cover-top").Style(mygostyle.Height(0))
			a.npCoverSlot(track, coverSize)

			ui.DynamicOn(track, func(tr *qqmusic.Track) {
				if tr == nil {
					return
				}
				a.npRise(ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Margin(36, 0, 18, 0)), 1).Children(func() {
					ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(4)).Children(func() {
						ui.DynamicOn(func() string { a.viewRevision(); return pl.Radio() }, func(radio string) {
							if radio != "" {
								a.radioChip(radio)
							}
						})
						ui.Text(tr.Name).Style(mygostyle.FontSize(22), mygostyle.FontWeight(700), mygostyle.LetterSpacing(-0.3), mygostyle.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.6), white, true).Style(mygostyle.FontSize(15), mygostyle.SingleLine(true))
					})
					a.likeButton(tr, 22, white.Alpha(0.7), mediaSurface)
					a.songMenu(tr, 22, white.Alpha(0.7), mediaSurface).Style(mygostyle.Margin(0, -8, 0, 0))
				})
			})
			ui.DynamicOn(accent, func(color mygostyle.Color) {
				a.npRise(a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, color.Mix(white, 0.35)), 2)
			})
			a.npRise(ui.Row().Style(mygostyle.Height(16), mygostyle.Align(mygostyle.Center)), 2).Children(func() {
				ui.Text(func() string { return clock(position.Get()) }).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
				ui.Spacer()
				ui.DynamicOn(func() *qqmusic.Stream { a.viewRevision(); return pl.Stream() }, qualityBadge)
				ui.Spacer()
				ui.Text(func() string {
					a.viewRevision()
					pos := position.Get()
					if pl.Loading() {
						return "正在缓冲…"
					}
					return "-" + clock(pl.Duration()-pos)
				}).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
			})
			a.npRise(ui.Box().Style(mygostyle.Margin(14, 0, 18, 0)), 3).Children(func() {
				a.transport(white, white.Alpha(0.42), white, 28, mediaSurface)
			})
			a.npRise(ui.Row().Style(mygostyle.Justify(mygostyle.Center)), 4).Children(func() {
				a.volumeSlider(white.Alpha(0.7), white.Alpha(0.18), 180, mediaSurface)
			})
		})

		pane := a.npRise(ui.Column().Key("pane").Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0)), 2)
		leftSize := left.Size()
		pane.Children(func() {
			spriteTop := ui.NewSignal(float32(npTabsHeight + 8))
			ui.Box().Style(mygostyle.Height(spriteTop.Get))
			// The pane aligns with the cover after their first layout.
			layout := ui.OnFrame(func(ui.Frame) bool {
				top := max(anchor.LayoutBounds().Y-pane.LayoutBounds().Y, npTabsHeight+8)
				a.npPaneTop = top
				spriteTop.Set(top)
				return false
			})
			ui.Effect(func() { leftSize.Get(); spriteTop.Get(); layout.Start() })
			type paneContent struct {
				track *qqmusic.Track
				kind  int
			}
			ui.DynamicOn(func() paneContent {
				kind := selectedPane()
				if kind == paneQueue {
					return paneContent{kind: kind}
				}
				return paneContent{track(), kind}
			}, func(parts paneContent) {
				switch parts.kind {
				case paneQueue:
					a.queuePane()
				case paneLyrics:
					if parts.track != nil {
						a.lyricsPane(parts.track, h)
					}
				case paneComments:
					a.commentsPane(parts.track)
				case paneProgram:
					a.programPane(parts.track)
				case paneCaptions:
					a.captionsPane(parts.track, h)
				}
			})
		})
	})
}

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npCoverSize leaves room for the controls and the strip above the cover.
func npCoverSize(w, h float32) float32 {
	return min(float32(math.Min(float64(w)*0.36, 440)), h-436)
}

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle,
// rather than the pane taking all the width the cover leaves.
func npSideX(w float32) float32 {
	return max(72, (w-npMaxWidth)/2)
}

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

// npCollapseButton uses translucent media controls over the cover's dark
// backdrop, independently of the appearance of the pages underneath it.
func npCollapseButton() ui.Element {
	b := ui.ButtonBase().Style(mygostyle.Width(40), mygostyle.Height(32), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(10)).Label("收起播放页").Tooltip("收起播放页")
	mediaFeedback(b, radixWhite(10))
	b.Children(func() { ui.Icon(iconDown).Style(mygostyle.Width(20), mygostyle.Height(20)) })
	return b
}

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, above the right-hand content. Anchoring their start keeps them
// still as the comments' count changes or the stage's style button appears.
func npTabsRow(w, h float32) ui.Element {
	left := npSideX(w) + max(npCoverSize(w, h), 280) + 72
	gap := float32(6)
	if w < 1000 {
		gap = 4
	}
	return ui.Row().Key("tabs").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(topBar()), mygostyle.Left(left), mygostyle.Right(npSideX(w)), mygostyle.Height(npTabsHeight), mygostyle.Gap(gap), mygostyle.Align(mygostyle.Center))
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown func() bool) ui.Element {
	fade := ui.AnimateTo(func() float32 { return b2f(shown()) }, ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true})
	return e.Style(ui.LiveOpacity(fade))
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); tr != nil && tr.ProgramID != 0 {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "播放列表"}, npTab{paneComments, "评论"})
	}
	return []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneQueue, "播放列表"}, {paneWall, "选歌"}, {paneComments, "评论"}}
}

func (a *app) paneTabs() {
	ui.For(func() []npTab { a.viewRevision(); return a.npTabs() }, func(t npTab) int { return t.pane }, func(t npTab) {
		a.paneTab(t.pane, t.label)
	})
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane = i
	if i != paneLyrics {
		a.lyricsSizeOpen = false
	}
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
	a.refreshView()
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(name string) {
	icon, exit := iconRadio, "退出电台"
	if name == heartRadio {
		icon, exit = iconHeartFill, "退出心动模式"
	}
	chip := ui.ButtonBase().Key("radio-chip").Style(mygostyle.Gap(5), mygostyle.Padding(3, 6, 3, 8), mygostyle.Margin(0, 0, 4, -8), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.AlignSelf(mygostyle.Start)).FocusRing(false).Label(exit).Tooltip(exit)
	motion := ui.Animation{Duration: 140 * time.Millisecond}
	mediaFeedback(chip, white.Alpha(0.6))
	hover := ui.NewSignal(false)
	chip.OnHover(hover.Set)
	cross := ui.AnimateTo(func() float32 { return 0.5 + 0.5*b2f(hover.Get() || chip.FocusVisible()) }, motion)
	chip.Children(func() {
		ui.Icon(icon).Style(mygostyle.Width(12), mygostyle.Height(12))
		ui.Text(radioLabel(name)).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(700), mygostyle.LetterSpacing(0.3))
		ui.Icon(iconX).Style(mygostyle.Width(11), mygostyle.Height(11), ui.LiveOpacity(cross))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

// qualityBadge marks a lossless stream subtly so it blends with the cover backdrop.
func qualityBadge(st *qqmusic.Stream) {
	if st == nil || !qqmusic.Lossless(st.Level) {
		return
	}
	label := "无损"
	if st.Level == "hires" {
		label = "Hi-Res"
	}
	ui.Text(label).Style(mygostyle.FontSize(9.5), mygostyle.FontWeight(600), mygostyle.LetterSpacing(0.6), mygostyle.TextColor(white.Alpha(0.62)), mygostyle.Padding(1, 7), mygostyle.Radius(999), mygostyle.Background(white.Alpha(0.08)))
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(tr *qqmusic.Track, art *artwork, accent mygostyle.Color) {
	c := ui.Current()
	pl := a.pl
	position := a.playbackPosition()
	ui.Column().Style(mygostyle.Padding(0, 48, 28, 48), mygostyle.Gap(10)).Children(func() {
		a.npRise(a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35)), 2)
		ui.Row().Style(mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				if bmp := bitmap(art); bmp != nil {
					cov := a.npMorph(ui.Box().Key(tr.ID).Style(mygostyle.Width(44), mygostyle.Height(44),
						mygostyle.Radius(func() float32 { return a.npRadius(c, 8, 44) }), mygostyle.Overflow(mygostyle.Clip)))
					in := artIn(cov, bmp)
					cov.Children(func() { artImage(bmp, 0, in) })
				}
				a.npRise(ui.Row().Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)), 3).Children(func() {
					ui.Column().Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
						ui.Text(tr.Name).Style(mygostyle.FontSize(14), mygostyle.FontWeight(700), mygostyle.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.55), white).Style(mygostyle.FontSize(12), mygostyle.SingleLine(true))
					})
					a.likeButton(tr, 17, white.Alpha(0.6), mediaSurface)
					a.songMenu(tr, 17, white.Alpha(0.6), mediaSurface).Style(mygostyle.Margin(0, 0, 0, -10))
				})
			})
			a.npRise(ui.Row(), 3).Children(func() { a.transport(white, white.Alpha(0.42), white, 22, mediaSurface) })
			a.npRise(ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End)), 4).Children(func() {
				ui.Text(func() string { a.viewRevision(); return clock(position.Get()) + " / " + clock(pl.Duration()) }).
					Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	c := ui.Current()
	s := c.Size()
	selected := func() bool { a.viewRevision(); return a.npPane == i }
	b := ui.ButtonBase().Key(i).Style(
		mygostyle.Dynamic(func() mygostyle.Attr {
			if s.Get().Width < 1000 {
				return mygostyle.Padding(6, 6)
			}
			return mygostyle.Padding(6, 14)
		}), mygostyle.Radius(999)).FocusRing(false).Label(func() string {
		if i == paneComments {
			a.viewRevision()
			return a.commentsTab()
		}
		return label
	})
	b.Style(mygostyle.Background(func() mygostyle.Color {
		if selected() {
			return radixWhite(3)
		}
		return mygostyle.Transparent
	}), mygostyle.Dynamic(func() mygostyle.Attr {
		color := radixWhite(2)
		if selected() {
			color = radixWhite(4)
		}
		hover := mygostyle.Background(color)
		return mygostyle.Of(mygostyle.Hover(hover), mygostyle.FocusVisible(hover))
	}),
		mygostyle.Pressed(mygostyle.Background(radixWhite(5))),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true}))
	fg := func() mygostyle.Color {
		if selected() || b.FocusVisible() {
			return white
		}
		return white.Alpha(0.55)
	}
	b.Children(func() {
		if i != paneComments {
			ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
			return
		}
		// The count rolls as it changes, from one song's to the next.
		ui.Text("评论").Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
		rollCount(&a.tabCount, func() int { a.viewRevision(); return a.commentCount() }, fg)
	})
	b.OnClick(func() {
		a.choosePane(i)
	})
}

func (a *app) lyricsPane(tr *qqmusic.Track, h float32) {
	type lyricsContent struct {
		first  *lyrics.Line
		count  int
		loaded bool
	}
	ui.DynamicOn(func() lyricsContent {
		a.viewRevision()
		lines, loaded := a.pl.Lyrics()
		return lyricsContent{firstLine(lines), len(lines), loaded}
	}, func(content lyricsContent) {
		lines, _ := a.pl.Lyrics()
		dim, comment := a.quietPlayback(tr, lines, content.loaded)
		if len(lines) == 0 {
			col := quietUnder(ui.Column().Style(mygostyle.Grow(1)), dim)
			col.Children(func() {
				if !content.loaded {
					lyricsSkeleton(npShimmer())
					return
				}
				col.Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
				ui.Text("纯音乐，请欣赏").Style(mygostyle.FontSize(24), mygostyle.FontWeight(700), mygostyle.TextColor(white.Alpha(0.4)))
			})
		} else {
			c := ui.Current()
			scroll := quietUnder(a.lyricScroller(tr, h, "lyrics"), dim)
			a.timedLines(scroll, lines, func() linesStyle {
				a.viewRevision()
				font := a.lyricsFamily(c)
				size := float32(a.settings.lyricsFontSize())
				return linesStyle{font: font, size: size, translationSize: 17 * size / lyricsFontSizeDefault, weight: 800, lineHeight: 1.25}
			}, nil, func() bool { return dim.Get() > 0.01 }, nil)
		}
		a.quietCard(dim, comment, h*0.18)
	})
}

func firstLine(lines []lyrics.Line) *lyrics.Line {
	if len(lines) > 0 {
		return &lines[0]
	}
	return nil
}

func (a *app) lyricScroller(tr *qqmusic.Track, h float32, key string) ui.Element {
	if a.lyricScroll == nil || a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricBrowse = ui.NewScrollState(), false
	}
	return ui.ScrollView().Key(key).Style(mygostyle.Grow(1), mygostyle.Padding(0, 8, h*0.5, 0)).TrackScroll(a.lyricScroll)
}

type linesStyle struct {
	font                  string
	size, translationSize float32
	weight                int
	lineHeight            float32
}

// timedLines keeps rows mounted while the current line and its word colors
// advance. Its timer sleeps across instrumental gaps and stops when paused.
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, appearance func() linesStyle, blank func(int, time.Duration) bool, quiet func() bool, foot func()) {
	c := ui.Current()
	place := a.lyricScroll
	pl := a.pl
	windowHidden := c.WindowHidden()
	pos := ui.NewSignal(pl.Position())
	current := ui.NewMemo(func() int {
		i := lyrics.Index(lines, pos.Get())
		if blank != nil && blank(i, pos.Get()) {
			return -1
		}
		return i
	})
	var cancel func()
	var tick func()
	tick = func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		at := pl.Position()
		pos.Set(at)
		if !pl.Playing() || windowHidden.Peek() {
			return
		}
		i := lyrics.Index(lines, at)
		var wait time.Duration
		if i+1 < len(lines) {
			wait = max(time.Millisecond, lines[i+1].At-at)
		}
		if i >= 0 && lines[i].End > at && blank != nil {
			d := lines[i].End - at
			if wait == 0 || d < wait {
				wait = d
			}
		}
		if i >= 0 && lines[i].Timed {
			next := desktopLyricWake(desktopLyricContent{index: i, line: lines[i]}, at)
			if next > 0 && (wait == 0 || next < wait) {
				wait = next
			}
		}
		if wait > 0 {
			cancel = c.After(wait, tick)
		}
	}
	ui.Effect(func() { a.viewRevision(); windowHidden.Get(); tick() })
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})

	browse := ui.NewSignal(a.lyricBrowse)
	setBrowse := func(on bool) {
		a.lyricBrowse = on
		browse.Set(on)
	}
	scroll.OnScroll(func(event ui.ScrollEvent) bool {
		if event.DY != 0 && place.MaxY() > 0 {
			setBrowse(true)
		}
		return false
	})
	hoverAllowed := scrollHoverAllowed(scroll, place.Y)
	rows := make([]ui.Element, len(lines))
	layout := ui.NewMemo(appearance)
	scroll.Children(func() {
		ui.Column().Style(mygostyle.Gap(6)).Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase().Key(i).Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Align(mygostyle.Start),
					mygostyle.Padding(10, 12), mygostyle.Radius(12), mygostyle.Gap(6)).FocusRing(false).Label(l.Text)
				rows[i] = line
				on := func() bool { return i == current.Get() }
				hover, pressed := ui.NewSignal(false), ui.NewSignal(false)
				line.OnHover(hover.Set).OnPress(pressed.Set)
				fade := ui.AnimateTo(func() float32 {
					switch {
					case on():
						return 1
					case pressed.Get():
						return 0.88
					case line.FocusVisible() || (hover.Get() && hoverAllowed()):
						return 0.72
					default:
						return 0.28
					}
				}, ui.Animation{Duration: 380 * time.Millisecond, NonMotion: true})
				scale := ui.Spring(func() float32 { return 0.94 + 0.06*b2f(on()) },
					ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1})
				line.Style(mygostyle.Origin(0, 0.5), mygostyle.Scale(scale.Get), ui.LiveOpacity(fade))
				line.Children(func() {
					format := mygostyle.Dynamic(func() mygostyle.Attr {
						st := layout.Get()
						return mygostyle.Of(mygostyle.Font(st.font), mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)),
							mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4))
					})
					if l.Timed && len(l.Words) > 0 {
						ui.RichText(func() {
							for wi, wd := range l.Words {
								ui.Text(wd.Text).Key(wi).Style(mygostyle.TextColor(func() mygostyle.Color {
									if on() {
										return white.Alpha(0.38 + 0.62*wd.Progress(pos.Get()))
									}
									return white
								}))
							}
						}).Style(format)
					} else {
						ui.Text(l.Text).Style(format, mygostyle.TextColor(white))
					}
					if l.Translation != "" {
						ui.Text(l.Translation).Style(mygostyle.Dynamic(func() mygostyle.Attr {
							st := layout.Get()
							return mygostyle.Of(mygostyle.Font(st.font), mygostyle.FontSize(st.translationSize))
						}), mygostyle.FontWeight(600), mygostyle.TextColor(white.Alpha(0.7)))
					}
				})
				line.OnClick(func() {
					setBrowse(false)
					a.lyricAt = -2
					pl.Seek(l.At)
					a.refreshView()
				})
			}
		})
		if foot != nil {
			foot()
		}
	})

	target := func(i int) (float32, bool) {
		if i < 0 {
			return 0, true
		}
		box, row := scroll.LayoutBounds(), rows[i].LayoutBounds()
		if box.H <= 0 || row.H <= 0 {
			return 0, false
		}
		return min(max(0, row.Y-box.Y+place.Y()-box.H*0.3), place.MaxY()), true
	}
	// Wait for the mounted rows to be laid out before following one.
	up := ui.NewSignal(false)
	relayout := true
	follow := ui.OnFrame(func(ui.Frame) bool {
		if relayout {
			relayout = false
			return true
		}
		i := current.Peek()
		y, ok := target(i)
		if !ok {
			return scroll.Valid() && !windowHidden.Peek()
		}
		up.Set(y < place.Y())
		if !browse.Peek() && (a.lyricAt != i || a.lyricResume) {
			a.lyricResume = false
			a.lyricAt = i
			place.ScrollTo(0, y, ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond}})
		}
		return false
	})
	scrollSize := scroll.Size()
	ui.Effect(func() {
		current.Get()
		place.Y()
		browse.Get()
		a.viewRevision()
		if !windowHidden.Get() {
			follow.Start()
		}
	})
	type geometry struct {
		size  ui.Size
		style linesStyle
	}
	ui.Watch(func() geometry { return geometry{scrollSize.Get(), layout.Get()} }, func(g, _ geometry) {
		a.lyricSize, a.lyricFont = g.style.size, g.style.font
		a.lyricAt = -2
		relayout = true
		follow.Start()
	})
	ui.Show(func() bool { return browse.Get() && (quiet == nil || !quiet()) }, func() {
		lyricsFollowButton(up.Get).OnClick(func() {
			setBrowse(false)
			a.lyricAt = -2
			follow.Start()
		})
	})
}

// lyricsFollowButton floats at the foot of the lyrics when the listener
// scrolls ahead. Its arrow points to the current lyric.
func lyricsFollowButton(up func() bool) ui.Element {
	label := func() string {
		if up() {
			return "回到上方的当前歌词"
		}
		return "回到下方的当前歌词"
	}
	var b ui.Element
	in := mygostyle.Of(mygostyle.Y(10), mygostyle.Scale(0.96), mygostyle.Opacity(0))
	ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(8), mygostyle.Bottom(24),
		mygostyle.Justify(mygostyle.Center), mygostyle.Enter(in), mygostyle.Exit(in), ui.Animate(&ui.Transition{Animation: ui.Snappy})).PassThrough(true).
		Children(func() {
			b = ui.ButtonBase().Style(mygostyle.Height(40), mygostyle.Padding(0, 20), mygostyle.Gap(8), mygostyle.Radius(999),
				mygostyle.Align(mygostyle.Center), mygostyle.TextColor(white), mygostyle.BorderWidth(1), mygostyle.BorderColor(white.Alpha(0.28)),
				mygostyle.Shadow(mygostyle.BoxShadow{Y: 8, Blur: 24, Spread: -6, Color: radixBlack(7)})).FocusRing(false).
				Label(label).Tooltip(label).Material(glass.Blur{Radius: 20})
			hover, pressed := ui.NewSignal(false), ui.NewSignal(false)
			b.OnHover(hover.Set).OnPress(pressed.Set)
			fill := ui.AnimateColorTo(func() mygostyle.Color {
				if pressed.Get() {
					return white.Alpha(0.36)
				}
				if hover.Get() || b.FocusVisible() {
					return white.Alpha(0.3)
				}
				return white.Alpha(0.22)
			}, ui.Animation{Duration: 140 * time.Millisecond})
			ui.Effect(func() { fill.Get(); b.Repaint() })
			b.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(r, fill.Peek(), r.H/2) })
			b.Children(func() {
				turn := ui.AnimateTo(func() float32 { return b2f(up()) * 180 }, ui.Snappy)
				ui.Icon(iconArrowDown).Style(mygostyle.Width(16), mygostyle.Height(16), mygostyle.Rotate(turn.Get))
				ui.Text("回到当前").Style(mygostyle.FontSize(15), mygostyle.FontWeight(700), mygostyle.SingleLine(true))
			})
		})
	return b
}

// queuePane lists the whole queue in play order.
func (a *app) queuePane() {
	a.queueTracks(&a.queueList, &a.queueAt, palette{
		dark: true, glass: true, text: white, muted: white.Alpha(0.55), faint: white.Alpha(0.4), hover: white.Alpha(0.08),
	}).Style(mygostyle.Padding(8, 0, 40, 0))
}

type playingQueueRow struct {
	index int
	track *qqmusic.Track
}

// queueTracks shares the queue between the page and its floating panel.
func (a *app) queueTracks(scroll **ui.ScrollState, lastAt *int, p palette) ui.Element {
	pl := a.pl
	if *scroll == nil {
		*scroll = ui.NewScrollState()
	}
	items := func() []playingQueueRow {
		a.viewRevision()
		queue := pl.Queue()
		order, _ := pl.PlayOrder()
		rows := make([]playingQueueRow, 0, len(order))
		for _, i := range order {
			if i >= 0 && i < len(queue) {
				rows = append(rows, playingQueueRow{i, &queue[i]})
			}
		}
		return rows
	}
	var glide *hoverGlideTarget
	allowHover := func() bool { return true }
	list := ui.List(items, func(row playingQueueRow) int { return row.index }, func(item playingQueueRow, _ ui.ListRow) {
		i, tr := item.index, item.track
		playing := func() bool {
			a.viewRevision()
			order, at := pl.PlayOrder()
			return at >= 0 && at < len(order) && order[at] == i
		}
		row := ui.ButtonBase().Key(i).Style(mygostyle.Height(58), mygostyle.Padding(0, 10),
			mygostyle.Gap(14), mygostyle.Radius(12), mygostyle.Align(mygostyle.Center)).FocusRing(false).
			Label(tr.Name).ContextMenu(a.queueSongItems(tr, i))
		hover := glide.background(row, p, playing, allowHover)
		reveal := rowHoverReveal(row, hover)
		if !tr.Playable() {
			row.Style(ui.LiveOpacity(float32(0.4)))
		}
		row.Children(func() {
			ui.Box().Style(mygostyle.Width(42), mygostyle.Height(42), mygostyle.NoShrink(true)).Children(func() {
				a.cover(tr.Album.PicURL, 96, 42, 7)
				if tr.Playable() {
					show := ui.AnimateTo(func() float32 { return b2f(reveal()) }, ui.Animation{Duration: rowHoverFadeDuration})
					if p.glass {
						ui.Show(playing, func() {
							ui.Box().Style(fullPlaybackLayer(), mygostyle.Radius(7), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
								mygostyle.Background(radixBlack(5)), ui.LiveOpacity(func() float32 { return 1 - show.Get() })).PassThrough(true).Children(func() {
								a.nowPlayingBars(white)
							})
						})
					}
					ui.Box().Style(fullPlaybackLayer(), mygostyle.Radius(7), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
						mygostyle.Background(radixBlack(5)), ui.LiveOpacity(show)).PassThrough(true).Children(func() {
						ui.Icon(func() *ui.SVG {
							if playing() && pl.Playing() {
								return iconPause
							}
							return iconPlay
						}).Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.TextColor(white))
					})
				}
			})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(3)).Children(func() {
				ui.Text(tr.Name).Style(mygostyle.FontSize(14),
					mygostyle.FontWeight(func() mygostyle.Weight {
						if p.glass && playing() {
							return mygostyle.Weight(700)
						}
						return mygostyle.Weight(600)
					}),
					mygostyle.SingleLine(true),
					mygostyle.TextColor(func() mygostyle.Color {
						if playing() {
							if p.glass {
								return p.text
							}
							return radixGreen(p.dark, 11)
						}
						return p.text
					}))
				a.artistLinks(tr, p.muted, p.text).Style(mygostyle.FontSize(12.5), mygostyle.SingleLine(true))
			})
			ui.Text(clock(tr.Length())).Style(mygostyle.FontSize(12), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(p.faint))
		})
		row.OnClick(func() {
			if tr.Playable() {
				if playing() {
					pl.TogglePlay()
				} else {
					pl.Jump(i)
				}
			}
		})
	}).RowHeight(58)
	view := list.Element.Key("queue").TrackScroll(*scroll).Style(mygostyle.Grow(1), mygostyle.MinHeight(0),
		mygostyle.TextColor(p.text), mygostyle.Gap(2))
	allowHover = scrollHoverAllowed(view, (*scroll).Y)
	glide = hoverGlide(view, quietHoverTint(p), 12, listHoverGlideDuration, 0, 0)
	ui.Effect(func() {
		a.viewRevision()
		_, at := pl.PlayOrder()
		if at >= 0 && at != *lastAt {
			align := mygostyle.Alignment(0)
			if *lastAt < 0 {
				align = mygostyle.Start
			}
			list.ScrollTo(at, align)
			*lastAt = at
		}
	})
	return view
}
