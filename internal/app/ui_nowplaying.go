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
					a.nowPlayingBody(track, pane, accent, w, h)
				}
			})
		})
		a.npHeader(pane, size, pointerIn)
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

func (a *app) nowPlayingBody(track func() *qqmusic.Track, selectedPane func() int, accent func() mygostyle.Color, w, h float32) {
	pl := a.pl

	coverSize := max(48, npCoverSize(w, h))
	side := max(coverSize, 280)
	padX := npSideX(w)
	position := a.playbackPosition()
	ui.Row().Style(mygostyle.Grow(1), mygostyle.Padding(0, padX, 0, padX), mygostyle.Gap(72), mygostyle.Align(mygostyle.Stretch)).Children(func() {
		var anchor ui.Element
		left := ui.Column().Style(mygostyle.Width(side), mygostyle.Justify(mygostyle.Center), mygostyle.Padding(0, 0, 32, 0), mygostyle.Gap(0))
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
		paneSize := pane.Size()
		pane.Children(func() {
			spriteTop := ui.NewSignal(float32(16))
			coverCenter := ui.NewSignal(max(float32(120), (h-topBar())*0.36))
			ui.Show(func() bool {
				k := selectedPane()
				return k != paneLyrics && k != paneCaptions
			}, func() {
				ui.Box().Style(mygostyle.Height(spriteTop.Get))
			})
			// The pane aligns with the cover after their first layout.
			layout := ui.OnFrame(func(ui.Frame) bool {
				if pane.LayoutBounds().H <= 0 || leftSize.Peek().Height <= 0 {
					return false
				}
				rawTop := anchor.LayoutBounds().Y - pane.LayoutBounds().Y
				top := max(rawTop, 16)
				a.npPaneTop = top
				spriteTop.Set(top)
				coverCenter.Set(max(float32(80), rawTop+coverSize*0.5))
				return false
			})
			ui.Effect(func() { leftSize.Get(); paneSize.Get(); spriteTop.Get(); layout.Start() })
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
						a.lyricsPaneIn(parts.track, w, h, coverCenter.Get, spriteTop.Get)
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
	b := ui.ButtonBase().Style(mygostyle.Width(34), mygostyle.Height(30), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(999)).FocusRing(false).Label("收起播放页").Tooltip("收起播放页")
	mediaFeedback(b, white.Alpha(0.68))
	b.Children(func() { ui.Icon(iconDown).Style(mygostyle.Width(18), mygostyle.Height(18)) })
	return b
}

// npHeader is the single-row unified top bar over Now Playing: collapse button
// on the left, frameless editorial tabs centered across the window, and the
// active pane's tool button on the right, clearing platform window buttons.
func (a *app) npHeader(selectedPane func() int, size ui.Reader[ui.Size], pointerIn func() bool) {
	c := ui.Current()
	header := a.npRise(ui.Box().Key("np-header").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0),
		mygostyle.Height(func() mygostyle.Length { return mygostyle.Px(topBarFor(c)) })).DragWindow(), 0)
	header.Children(func() {
		reveal(ui.Box().Style(fullPlaybackLayer()), pointerIn).Children(func() {
			ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0),
				mygostyle.Left(func() mygostyle.Length { return mygostyle.Px(max(float32(16), c.TitleBar().Get().Left+12)) }),
				mygostyle.Align(mygostyle.Center)).Children(func() {
				npCollapseButton().OnClick(func() {
					a.nowPlaying = false
					a.refreshView()
				})
			})
			ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0),
				mygostyle.Left(0), mygostyle.Right(0), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center)).
				PassThrough(true).Children(func() {
				ui.Row().Key("tabs").Style(mygostyle.Align(mygostyle.Center), mygostyle.Dynamic(func() mygostyle.Attr {
					if size.Get().Width < 960 {
						return mygostyle.Gap(14)
					}
					return mygostyle.Gap(22)
				})).Children(a.paneTabs)
			})
			ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0),
				mygostyle.Right(func() mygostyle.Length { return mygostyle.Px(max(float32(16), c.TitleBar().Get().Right+12)) }),
				mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Show(func() bool { return selectedPane() == paneLyrics }, a.lyricsSizeButton)
				ui.Show(func() bool { return selectedPane() == paneStage }, a.stageStyleButton)
			})
		})
	})
}

// npToolButton styles contextual top-bar tool triggers (Aa, 律动效果) to match
// the frameless editorial top bar: weightless at rest, revealing a soft
// translucent wash only on hover, press, or while open.
func npToolButton(b ui.Element, open func() bool) ui.Element {
	hover, pressed := ui.NewSignal(false), ui.NewSignal(false)
	b.OnHover(hover.Set).OnPress(pressed.Set)
	bg := func() mygostyle.Color {
		switch {
		case open() || pressed.Get():
			return white.Alpha(0.14)
		case hover.Get() || b.FocusVisible():
			return white.Alpha(0.09)
		default:
			return mygostyle.Transparent
		}
	}
	fg := func() mygostyle.Color {
		if open() || pressed.Get() || hover.Get() || b.FocusVisible() {
			return white
		}
		return white.Alpha(0.65)
	}
	return b.Style(mygostyle.Height(30), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
		mygostyle.NoShrink(true), mygostyle.Background(bg), mygostyle.TextColor(fg),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true})).FocusRing(false)
}

func npPopoverMotion() mygostyle.Attr {
	return ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 170 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 120 * time.Millisecond,
		Pose:         true,
		Opacity:      true,
	})
}

func npGlassSurfaceAttrs() mygostyle.Attr {
	return mygostyle.Of(
		mygostyle.Radius(14),
		mygostyle.Background(radixInk.Alpha(0.78)),
		mygostyle.BorderWidth(0.5),
		mygostyle.BorderColor(white.Alpha(0.16)),
		mygostyle.Shadow(mygostyle.BoxShadow{Y: 14, Blur: 36, Spread: -6, Color: radixBlack(8)}),
		mygostyle.TextColor(white),
	)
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
	selected := func() bool { a.viewRevision(); return a.npPane == i }
	hover := ui.NewSignal(false)
	b := ui.ButtonBase().Key(i).Style(mygostyle.Height(30), mygostyle.Padding(0, 4), mygostyle.Align(mygostyle.Center),
		mygostyle.Justify(mygostyle.Center)).FocusRing(false).Label(func() string {
		if i == paneComments {
			a.viewRevision()
			return a.commentsTab()
		}
		return label
	})
	b.OnHover(hover.Set)
	fg := func() mygostyle.Color {
		switch {
		case selected():
			return white
		case hover.Get() || b.FocusVisible():
			return white.Alpha(0.84)
		default:
			return white.Alpha(0.46)
		}
	}
	weight := func() mygostyle.Weight {
		if selected() {
			return mygostyle.Weight(600)
		}
		return mygostyle.Weight(500)
	}
	textMotion := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond}, Colors: true})
	indOpacity := ui.AnimateTo(func() float32 { return b2f(selected()) }, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
	indScale := ui.AnimateTo(func() float32 { return 0.4 + 0.6*b2f(selected()) }, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
	b.Children(func() {
		if i != paneComments {
			ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(weight), mygostyle.SingleLine(true), mygostyle.TextColor(fg), textMotion)
		} else {
			ui.Text("评论").Style(mygostyle.FontSize(13), mygostyle.FontWeight(weight), mygostyle.SingleLine(true), mygostyle.TextColor(fg), textMotion)
			countFG := func() mygostyle.Color {
				switch {
				case selected():
					return white.Alpha(0.65)
				case hover.Get() || b.FocusVisible():
					return white.Alpha(0.55)
				default:
					return white.Alpha(0.35)
				}
			}
			// Keep the count outside the tab's layout box so loading or changing
			// comment counts never shift the centered tabs.
			ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(mygostyle.Percent(100)),
				mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Width(120), mygostyle.Justify(mygostyle.Start),
				mygostyle.Align(mygostyle.Center), mygostyle.Padding(0, 0, 0, 4)).
				PassThrough(true).Children(func() {
				rollCount(&a.tabCount, func() int { a.viewRevision(); return a.commentCount() }, countFG)
			})
		}
		ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
			mygostyle.Justify(mygostyle.Center)).PassThrough(true).Children(func() {
			ui.Box().Style(mygostyle.Width(16), mygostyle.Height(2), mygostyle.Radius(1), mygostyle.Background(white.Alpha(0.92)),
				mygostyle.Shadow(mygostyle.BoxShadow{Blur: 8, Color: white.Alpha(0.45)}),
				mygostyle.ScaleX(indScale.Get), ui.LiveOpacity(indOpacity))
		})
	})
	b.OnClick(func() {
		a.choosePane(i)
	})
}

func (a *app) lyricsPane(tr *qqmusic.Track, h float32) {
	a.lyricsPaneIn(tr, 0, h, nil, nil)
}

func (a *app) lyricsPaneIn(tr *qqmusic.Track, w, h float32, anchorY, coverTop func() float32) {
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
			topPad := func() float32 {
				if coverTop != nil {
					return max(float32(64), coverTop()+4)
				}
				return 36
			}
			frame := ui.Box().Style(mygostyle.Grow(1), mygostyle.MinHeight(0))
			frame.Children(func() {
				var scroll ui.Element
				ui.Column().Style(fullPlaybackLayer()).Children(func() {
					scroll = quietUnder(a.lyricScrollerIn(tr, h, "lyrics", topPad), dim)
					if w > 0 {
						fadeAlpha := func() float32 { return 1 - (1-quietFaded)*dim.Get() }
						ui.Box().Key("lyrics-fade-top").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0),
							mygostyle.Height(64), ui.LiveOpacity(fadeAlpha)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
							a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 1 - smoothstep(0.05, 0.95, t) })
						})
						ui.Box().Key("lyrics-fade-bottom").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.Right(0),
							mygostyle.Height(76), ui.LiveOpacity(fadeAlpha)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
							a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return smoothstep(0.05, 0.95, t) })
						})
					}
				})
				a.timedLines(scroll, lines, func() linesStyle {
					a.viewRevision()
					font := a.lyricsFamily(c)
					size := float32(a.settings.lyricsFontSize())
					return linesStyle{font: font, size: size, translationSize: 17 * size / lyricsFontSizeDefault, weight: 800, lineHeight: 1.25}
				}, nil, func() bool { return dim.Get() > 0.01 }, nil, anchorY)
			})
		}
		a.quietCard(dim, comment, max(80, h*0.24))
	})
}

func firstLine(lines []lyrics.Line) *lyrics.Line {
	if len(lines) > 0 {
		return &lines[0]
	}
	return nil
}

func (a *app) lyricScroller(tr *qqmusic.Track, h float32, key string) ui.Element {
	return a.lyricScrollerIn(tr, h, key, func() float32 { return 36 })
}

func (a *app) lyricScrollerIn(tr *qqmusic.Track, h float32, key string, topPad func() float32) ui.Element {
	if a.lyricScroll == nil || a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		a.lyricScroll, a.lyricBrowse = ui.NewScrollState(), false
	}
	return ui.ScrollView().Key(key).Style(mygostyle.Grow(1), mygostyle.Dynamic(func() mygostyle.Attr {
		return mygostyle.Padding(topPad(), 8, h*0.55, 0)
	})).TrackScroll(a.lyricScroll)
}

type linesStyle struct {
	font                  string
	size, translationSize float32
	weight                int
	lineHeight            float32
}

// lyricLineOpacity differentiates sung context (dimmer) from upcoming lyrics
// while keeping the active line at full brightness.
func lyricLineOpacity(i, cur int) float32 {
	if cur < 0 {
		return 0.34
	}
	d := i - cur
	switch {
	case d == 0:
		return 1
	case d == -1:
		return 0.22
	case d == -2:
		return 0.16
	case d < -2:
		return 0.12
	case d == 1:
		return 0.40
	case d == 2:
		return 0.30
	case d == 3:
		return 0.23
	default:
		return 0.18
	}
}

// timedLines keeps rows mounted while the current line and its word colors
// advance. Its timer sleeps across instrumental gaps and stops when paused.
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, appearance func() linesStyle, blank func(int, time.Duration) bool, quiet func() bool, foot func(), anchorY func() float32) {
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
		ui.Column().Style(mygostyle.Gap(4)).Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase().Key(i).Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Align(mygostyle.Start),
					mygostyle.Dynamic(func() mygostyle.Attr {
						st := layout.Get()
						return mygostyle.Of(mygostyle.Padding(max(6, st.size*0.25), 0), mygostyle.Gap(max(3, st.size*0.14)))
					})).FocusRing(false).Label(l.Text)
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
						return 0.76
					default:
						return lyricLineOpacity(i, current.Get())
					}
				}, ui.Animation{Duration: 380 * time.Millisecond, NonMotion: true})
				scale := ui.Spring(func() float32 { return 0.93 + 0.07*b2f(on()) },
					ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.08})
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
		anchor := box.H * 0.36
		if anchorY != nil {
			if y := anchorY(); y > 0 {
				anchor = y
			}
		}
		rowCenter := row.Y - box.Y + place.Y() + row.H*0.5
		return min(max(0, rowCenter-anchor), place.MaxY()), true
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
		size   ui.Size
		style  linesStyle
		anchor float32
	}
	ui.Watch(func() geometry {
		var ay float32
		if anchorY != nil {
			ay = anchorY()
		}
		return geometry{scrollSize.Get(), layout.Get(), ay}
	}, func(g, _ geometry) {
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
