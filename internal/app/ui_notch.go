package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

// notch is the quick player around the camera housing at the top of the
// screen: black like the housing, it grows out of it as music plays (the
// cover on the left, the music's levels on the right) and opens into the
// player under the pointer. On a display without a notch it hangs from the
// top of the screen all the same.
type notch struct {
	a   *app
	win *mygo.Window

	w0, h0     float32 // the housing's size
	real       bool    // the display has one: else the notch hides until wanted
	winW, winH float32
	screenX    float32 // the window's left on the screen
	screenY    float32

	open       bool // the pointer is over it: it shows the player
	hello      bool // it shows itself, turned off, with a way to keep it
	enteredAt  time.Time
	lastInside time.Time
	passing    bool   // clicks pass through to what is under the window
	watched    bool   // the pointer's moves poll
	unwatch    func() // stops them polling, nil while they don't
	active     bool   // the app is active, when they go unseen over the menu bar
	polling    bool   // a poll is due

	viewRevision externalLyricsRevision
	scrub        scrubState
}

func (n *notch) refreshView() { n.viewRevision.refresh() }

func (n *notch) observeView() {
	n.viewRevision.signal().Get()
	n.a.viewRevision()
}

const (
	notchOpenW   = 468
	notchIdleW   = 330
	notchHelloW  = 340
	notchLyricsW = 360
	notchOpenH   = 178
)

func newNotch(a *app) *notch {
	n := &notch{a: a}
	n.measure()
	n.winW, n.winH = notchOpenW+60, n.h0+notchOpenH+30
	n.place()
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         mygo.App.Name() + "迷你播放器",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		X:             int(n.screenX),
		Y:             int(n.screenY),
		Width:         int(n.winW),
		Height:        int(n.winH),
		Content:       ui.View(n.view),
	})
	// Escape and the like close a panel: this one stays, until the app quits.
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	raiseAboveMenuBar(n.win.NativeHandle())
	n.win.SetIgnoreMouseEvents(true)
	n.passing = true
	if a.settings.Notch {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	}
	mygo.Screen.OnDisplaysChanged(func() {
		n.measure()
		n.place()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	})
	// The pointer's moves wake the notch: it polls only while one may
	// soon open or close it, and costs nothing at rest.
	n.active = true
	mygo.App.OnDidBecomeActive(func() { n.active = true; n.poll() })
	mygo.App.OnDidResignActive(func() { n.active = false })
	n.watch()
	n.poll()
	return n
}

// watch follows the pointer's moves while the notch shows, turned on or
// greeting. Otherwise it lets them be: each, anywhere on the screen, would
// wake the app for nothing.
func (n *notch) watch() {
	on := n.a.settings.Notch || n.hello
	switch {
	case on && n.unwatch == nil:
		n.unwatch, n.watched = watchPointer(n.poll)
	case !on && n.unwatch != nil:
		n.unwatch()
		n.unwatch, n.watched = nil, false
	}
}

// measure finds the housing of the display with the menu bar.
func (n *notch) measure() {
	n.w0, n.h0, n.real = 200, 32, false
	if w, h, ok := notchSize(); ok {
		n.w0, n.h0, n.real = float32(w), float32(h), true
	} else if h := menuBarHeight(); h > 0 {
		// A notch of its own, as high as the menu bar it hangs over.
		n.h0 = float32(h)
	}
	if n.win != nil {
		n.refreshView()
	}
}

// place centers the window at the top of the display with the menu bar,
// where the pointer finds it.
func (n *notch) place() {
	d := mygo.Screen.PrimaryDisplay()
	n.screenX = float32(d.Bounds.X) + (float32(d.Bounds.Width)-n.winW)/2
	n.screenY = float32(d.Bounds.Y)
}

// setEnabled shows the notch player, or hides it for good, as the
// settings say.
func (n *notch) setEnabled(on bool) {
	n.refreshView()
	if n.win == nil {
		return // as in tests
	}
	if on == n.win.IsVisible() {
		n.watch()
		return
	}
	if on {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
		n.watch()
		n.poll()
		return
	}
	n.open, n.hello = false, false
	n.refreshView()
	n.win.Hide()
	n.watch()
}

// greet shows the notch once, as the first song plays, to a listener who
// never turned it on: it grows out of the housing, or the top of a screen
// without one, with the song and a way to keep it, and goes back in.
func (n *notch) greet() {
	s := &n.a.settings
	if runtime.GOOS != "darwin" || s.Notch || s.NotchGreeted {
		return
	}
	s.NotchGreeted = true
	s.save()
	n.hello = true
	n.refreshView()
	if n.win == nil {
		return // as in tests
	}
	n.win.ShowInactive()
	pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	n.watch()
	n.poll()
	n.byeSoon(7 * time.Second)
}

// byeSoon ends the greeting after d, unless the pointer is on it then.
func (n *notch) byeSoon(d time.Duration) {
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			switch {
			case !n.hello:
			case n.open || !n.passing:
				n.byeSoon(2 * time.Second)
			default:
				n.bye()
			}
		})
	})
}

// bye ends the greeting: the notch goes back into the housing and, still
// turned off, hides there.
func (n *notch) bye() {
	n.hello = false
	n.refreshView()
	if n.a.settings.Notch {
		return
	}
	n.open = false
	n.passing = true
	n.win.SetIgnoreMouseEvents(true)
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if !n.hello && !n.a.settings.Notch {
				n.win.Hide()
				n.watch()
			}
		})
	})
}

// keep turns the notch player on, from its greeting.
func (n *notch) keep() {
	n.hello = false
	n.a.settings.Notch = true
	n.a.settings.save()
	n.setEnabled(true)
}

// target returns the size the shape goes to.
func (n *notch) target() (w, h float32) {
	tr := n.a.pl.Current()
	s := n.a.settings
	switch {
	case n.open && tr == nil:
		return notchIdleW, n.h0 + 72
	case n.open:
		return notchOpenW, n.h0 + notchOpenH
	case n.hello && tr != nil:
		return notchHelloW, n.h0 + 58
	case !n.real && !s.NotchVirtual:
		// Over a menu bar without a notch, it would hide the menus and
		// icons there: nothing shows until the pointer asks for it.
		return 0, 0
	case tr != nil && s.NotchActivity && s.Notch:
		if !n.real {
			return max(notchLyricsW, n.w0+2*max(0, n.h0-12)+20), n.h0
		}
		// Wings just wide enough for the cover and the levels, so they
		// hide no more of the menu bar than they must.
		return n.w0 + 2*max(0, n.h0-12) + 20, n.h0
	default:
		return n.w0, n.h0
	}
}

// cursorPoint is where the pointer is on the screen.
var cursorPoint = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// poll follows the pointer, which the window cannot always see: it lets
// clicks through where it draws nothing, and opens while over it.
func (n *notch) poll() {
	if !n.a.settings.Notch && !n.hello {
		return
	}
	pt := cursorPoint()
	w, h := n.target()
	x := n.screenX + (n.winW-w)/2
	px, py := float32(pt.X), float32(pt.Y)
	slack := float32(6)
	inside := px >= x-slack && px <= x+w+slack && py >= n.screenY-slack && py <= n.screenY+h+slack
	if !n.real && !n.a.settings.NotchVirtual && !n.open && !n.hello {
		// Without a notch, the pointer pressed against the top edge of
		// the screen, about its middle, opens it.
		cx := n.screenX + n.winW/2
		inside = px >= cx-n.w0/2 && px <= cx+n.w0/2 && py <= n.screenY+1
	}
	now := time.Now()
	changed := false
	if inside {
		if n.lastInside.IsZero() || now.Sub(n.lastInside) > 100*time.Millisecond {
			n.enteredAt = now
		}
		n.lastInside = now
		// A pointer passing by to the menu bar does not open it: one that
		// rests there does. While it greets it stays as it is, the pointer
		// on its button.
		if !n.open && !n.hello && now.Sub(n.enteredAt) >= 300*time.Millisecond {
			n.open, changed = true, true
		}
	} else if n.open && now.Sub(n.lastInside) > 300*time.Millisecond {
		n.open, changed = false, true
	}
	pass := !inside
	if changed {
		n.refreshView()
	}
	if n.win == nil {
		n.passing = pass
		return // as in tests
	}
	if pass != n.passing {
		n.passing = pass
		n.win.SetIgnoreMouseEvents(pass)
	}
	n.pollAgain(inside)
}

// pollAgain polls again soon while the pointer is over the notch or it is
// open, for the times it rests and leaves; and, more slowly, while the app
// is active, when the pointer's moves outside its windows go unseen, or
// when they are never seen. Otherwise the next move polls.
func (n *notch) pollAgain(inside bool) {
	var d time.Duration
	switch {
	case inside || n.open:
		d = 33 * time.Millisecond
	case n.active || !n.watched:
		d = 100 * time.Millisecond
	}
	if d == 0 || n.polling {
		return
	}
	n.polling = true
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			n.polling = false
			n.poll()
		})
	})
}

// shape returns the outline of the housing grown to w×h: straight sides
// that flare into the top edge, and a rounded foot.
func shape(cx, w, h, flare, foot float32) *ui.Path {
	const k = 0.5523 // a quarter circle's control points
	l, r := cx-w/2, cx+w/2
	p := &ui.Path{}
	p.MoveTo(l-flare, 0)
	p.CubeTo(l-flare+flare*k, 0, l, flare-flare*k, l, flare)
	p.LineTo(l, h-foot)
	p.CubeTo(l, h-foot+foot*k, l+foot-foot*k, h, l+foot, h)
	p.LineTo(r-foot, h)
	p.CubeTo(r-foot+foot*k, h, r, h-foot+foot*k, r, h-foot)
	p.LineTo(r, flare)
	p.CubeTo(r, flare-flare*k, r+flare-flare*k, 0, r+flare, 0)
	p.Close()
	return p
}

func (n *notch) view() {
	c := ui.Current()
	c.Root().Style(style.Background(style.Transparent))
	revision := n.viewRevision.signal()
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.28}}
	tw, th := n.target()
	width, height := ui.NewAnimated(tw, spring), ui.NewAnimated(th, spring)
	open, hello := ui.NewAnimated(b2f(n.open), spring), ui.NewAnimated(b2f(n.hello), spring)
	type notchTarget struct {
		width, height float32
		open, hello   bool
	}
	ui.Watch(func() notchTarget {
		n.observeView()
		w, h := n.target()
		return notchTarget{w, h, n.open, n.hello}
	}, func(v, _ notchTarget) {
		animation := spring
		if !v.open {
			animation.Spring.Bounce = 0.12
		}
		width.Animate(v.width, animation)
		height.Animate(v.height, animation)
		open.Animate(b2f(v.open), animation)
		hello.Animate(b2f(v.hello), animation)
	})
	w := func() float32 { return max(0, width.Get()) }
	h := func() float32 { return max(0, height.Get()) }
	foot := func() float32 { return 10 + 18*open.Get() }
	cx := func() float32 { revision.Get(); return n.winW / 2 }
	housingHeight := func() float32 { revision.Get(); return n.h0 }
	var shapeWidth, shapeHeight, shapeFoot, shapeFlare, shapeCenter float32
	stage := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
		if shapeWidth >= 1 && shapeHeight >= 1 {
			p.FillPath(shape(r.X+shapeCenter, shapeWidth, shapeHeight, shapeFlare, shapeFoot), radixInk)
		}
	})
	ui.Effect(func() {
		shapeWidth, shapeHeight, shapeCenter = w(), h(), cx()
		shapeFoot, shapeFlare = foot(), 6+8*open.Get()
		stage.Repaint()
	})
	center := func(wanted float32) func() float32 { return func() float32 { return (w() - wanted) / 2 } }
	stage.Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(func() float32 { return cx() - w()/2 }),
			style.Overflow(style.Clip), style.TextColor(white), style.Width(w), style.Height(h),
			style.Dynamic(func() style.Attr { r := foot(); return style.Radius(0, 0, r, r) })).Children(func() {
			ui.DynamicOn(func() *qqmusic.Track {
				n.observeView()
				return n.a.pl.Current()
			}, func(tr *qqmusic.Track) {
				shown := func() float32 { return 1 - open.Get() }
				if tr == nil {
					ui.Show(func() bool { return open.Get() >= 0.02 }, func() { n.idle(open.Get, center(notchIdleW), housingHeight) })
					return
				}
				ui.Show(func() bool {
					n.observeView()
					return shown() >= 0.02 && (n.a.settings.NotchActivity || !n.a.settings.Notch)
				}, func() { n.compact(tr, shown, housingHeight) })
				showHello := func() float32 { return hello.Get() * shown() }
				ui.Show(func() bool { return showHello() >= 0.02 }, func() { n.helloRow(showHello, center(notchHelloW), housingHeight) })
				ui.Show(func() bool { return open.Get() > 0.02 }, func() { n.expanded(tr, open.Get, center(notchOpenW), housingHeight) })
			})
		})
	})
}

// compact leaves real camera housings clear. Virtual notches show the
// current lyric between the cover and the levels.
func (n *notch) compact(tr *qqmusic.Track, shown, housingHeight func() float32) {
	revision := n.viewRevision.signal()
	iconSize := func() float32 { return max(0, housingHeight()-12) }
	ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0),
		style.Height(housingHeight), style.Padding(0, 7, 0, 7), style.Gap(10), style.Align(style.Center), style.Opacity(shown)).Children(func() {
		background := ui.Box().Style(style.Width(iconSize), style.Height(iconSize), style.NoShrink(true))
		n.artwork(background, tr, 96, func() float32 { return iconSize() * 0.28 })
		ui.Show(func() bool {
			revision.Get()
			return !n.real && !n.hello
		}, func() {
			n.lyric(tr, style.Center).Style(style.Grow(1))
		}, func() { ui.Spacer() })
		ui.Box().Style(style.Width(iconSize), style.Height(iconSize), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			n.levels(tr, 16, func() float32 { return iconSize() * 0.7 }, 4)
		})
	})
}

func (n *notch) artwork(box ui.Element, tr *qqmusic.Track, pixels int, radius func() float32) {
	revision := n.viewRevision.signal()
	image := ui.NewMemo(func() *ui.Bitmap {
		revision.Get()
		n.a.artRevision()
		return bitmap(n.a.art.get(qqmusic.Sized(tr.Album.PicURL, pixels), artCover))
	})
	visibility := ui.AnimateTo(func() float32 { return b2f(image.Get() != nil) }, ui.Animation{Duration: 200 * time.Millisecond})
	box.Style(style.Radius(radius), style.Background(white.Alpha(0.12))).Children(func() {
		ui.Show(func() bool { return image.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return image.Get() }).Fit(ui.Cover).
				Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(radius), style.Opacity(visibility.Get))
		})
	})
}

// levels draws the music's levels in the cover's color.
func (n *notch) levels(tr *qqmusic.Track, w float32, height func() float32, count int) {
	a := n.a
	var bars barState
	color := radixPaper
	el := ui.Box().Style(style.Width(w), style.Height(height)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		bars.step(p.Now(), lv, live)
		drawBars(p, r, &bars, count, color, 2.5)
		if live || bars.group(0, player.Bands) > 0.01 {
			p.RepaintNext()
		}
	})
	revision := n.viewRevision.signal()
	ui.Effect(func() {
		revision.Get()
		a.artRevision()
		color = radixPaper
		if art := a.art.get(qqmusic.Sized(tr.Album.PicURL, 96), artTint); art != nil && !art.failed {
			color = art.tint.Mix(white, 0.35)
		}
		el.Repaint()
	})
}

func (n *notch) expanded(tr *qqmusic.Track, open, left, housingHeight func() float32) {
	a, pl := n.a, n.a.pl
	position := a.playbackPosition()
	ui.Column().Style(style.Position(style.Absolute), style.Top(func() float32 { return housingHeight() + 6 }),
		style.Left(left), style.Width(notchOpenW), style.Padding(8, 22, 16, 22), style.Gap(12),
		style.Opacity(func() float32 { return max(0, open()*1.4-0.4) }), style.Y(func() float32 { return (1 - open()) * -10 })).Children(func() {
		ui.Row().Style(style.Gap(14), style.Align(style.Center)).Children(func() {
			cov := ui.ButtonBase().Key("cover").Style(style.Width(60), style.Height(60), style.Hover(style.Scale(1.05)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true})).FocusRing(false).Label("打开正在播放")
			n.artwork(cov, tr, 200, func() float32 { return 12 })
			cov.OnClick(func() {
				a.nowPlaying = true
				a.showMain()
				a.redraw()
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(15), style.FontWeight(700), style.SingleLine(true))
				ui.Show(func() bool { n.observeView(); return !pl.Playing() }, func() {
					a.artistLinks(tr, white.Alpha(0.55), white).Style(style.FontSize(12.5), style.SingleLine(true))
				}, func() {
					ui.Show(func() bool { n.observeView(); return pl.Loading() }, func() {
						ui.Text("正在缓冲…").Style(style.FontSize(12.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
					}, func() {
						n.lyric(tr, style.Start).Style(style.Width(style.Fill))
					})
				})
			})
			a.likeButton(tr, 17, white.Alpha(0.6))
			n.levels(tr, 26, func() float32 { return 22 }, 5)
		})
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Text(func() string { return clock(position.Get()) }).Style(style.FontSize(10.5), style.FontFeatures("tnum"),
				style.TextColor(white.Alpha(0.5)), style.Width(30))
			a.scrubber(&n.scrub, white.Alpha(0.18), white.Alpha(0.9), 14, style.Color{}).Style(style.Grow(1))
			ui.Text(func() string {
				n.observeView()
				return "-" + clock(pl.Duration()-position.Get())
			}).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.5)), style.Width(34), style.TextAlign(style.End))
		})
		ui.Box().Style(style.Margin(-6, 0, 0, 0)).Children(func() { a.transport(white, white.Alpha(0.4), white, 20) })
	})
}

// helloRow says, under the housing, what the notch is, while it greets.
func (n *notch) helloRow(shown, left, housingHeight func() float32) {
	revision := n.viewRevision.signal()
	ui.Row().Style(style.Position(style.Absolute), style.Top(func() float32 { return housingHeight() + 2 }), style.Left(left),
		style.Width(notchHelloW), style.Padding(6, 14, 14, 20), style.Gap(12), style.Align(style.Center),
		style.Opacity(func() float32 { return max(0, shown()*1.4-0.4) }), style.Y(func() float32 { return (1 - shown()) * -8 })).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(func() string {
				revision.Get()
				if n.real {
					return "刘海里也能控制播放"
				}
				return "屏幕顶部也能控制播放"
			}).Style(style.FontSize(13.5), style.FontWeight(700), style.SingleLine(true))
			ui.Text(func() string {
				revision.Get()
				if n.real {
					return "指针停在这里，即可暂停、切歌"
				}
				return "指针移到顶部中央，即可暂停、切歌"
			}).Style(style.FontSize(11.5), style.TextColor(white.Alpha(0.55)), style.SingleLine(true))
		})
		ui.ButtonBase().Key("keep").Style(style.Padding(6, 14), style.Radius(999), style.Background(func() style.Color {
			revision.Get()
			return n.a.pal.accent
		})).FocusRing(false).Label("开启刘海播放器").
			Children(func() { ui.Text("开启").Style(style.FontSize(12.5), style.FontWeight(600)) }).OnClick(n.keep)
	})
}

// idle is the notch with nothing to play: it opens on a way to the app.
func (n *notch) idle(open, left, housingHeight func() float32) {
	revision := n.viewRevision.signal()
	ui.Row().Style(style.Position(style.Absolute), style.Top(func() float32 { return housingHeight() + 4 }),
		style.Left(left), style.Width(notchIdleW), style.Padding(10, 20, 14, 20), style.Gap(12), style.Align(style.Center),
		style.Opacity(func() float32 { return max(0, open()*1.4-0.4) })).Children(func() {
		ui.Box().Style(style.Width(36), style.Height(36), style.Radius(10), style.Background(func() style.Color { revision.Get(); return n.a.pal.accent }),
			style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Icon(iconNote).Style(style.Width(18), style.Height(18), style.TextColor(white))
		})
		ui.Column().Style(style.Grow(1), style.Gap(2)).Children(func() {
			ui.Text(mygo.App.Name()).Style(style.FontSize(14), style.FontWeight(700))
			ui.Text("未在播放").Style(style.FontSize(12), style.TextColor(white.Alpha(0.5)))
		})
		ui.ButtonBase().Key("open").Style(style.Padding(6, 14), style.Radius(999), style.Background(white.Alpha(0.14))).
			FocusRing(false).Children(func() { ui.Text("打开").Style(style.FontSize(12.5), style.FontWeight(600)) }).
			OnClick(n.a.showMain)
	})
}

// syncWindows redraws both windows when what plays changed in one of
// them, so the other shows it too.
func (a *app) syncWindows() {
	pl := a.pl
	var id int64
	if tr := pl.Current(); tr != nil {
		id = tr.ID
	}
	sig := playerSig{id, pl.Playing(), pl.Loading(), pl.Shuffle(), pl.Repeat(), a.volume, a.nowPlaying, pl.Err()}
	if sig != a.sig {
		a.sig = sig
		a.redraw()
		if sig.playing && !sig.loading && a.notch != nil {
			a.notch.greet()
		}
	}
}

type playerSig struct {
	track      int64
	playing    bool
	loading    bool
	shuffle    bool
	repeat     player.RepeatMode
	volume     float64
	nowPlaying bool
	err        string
}
