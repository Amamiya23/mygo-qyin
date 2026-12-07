package app

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

// dailyArt is the cover of the day's songs: their first cover, blurred,
// with the date set large over it.
func (a *app) dailyArt(now time.Time, size float32) {
	var art *artwork
	if len(a.daily) > 0 {
		art = a.art.get(qqmusic.Sized(a.daily[0].Album.PicURL, 600), artBackdrop)
	}
	radius := size * 0.07
	box := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(radius), style.Background(radixSage(true, 6)), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}))
	in := artIn(box, backdrop(art))
	box.Children(func() {
		artImage(backdrop(art), radius, in)
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: radixInk.Alpha(0), At: 0.35},
			{Color: radixInk.Alpha(0.4), At: 1},
		}}))
		ui.Column().Style(style.Position(style.Absolute), style.Left(size*0.09), style.Bottom(size*0.08), style.TextColor(white)).Children(func() {
			ui.Textf("%d", now.Day()).Style(style.FontSize(size*0.44), style.FontWeight(300), style.LetterSpacing(-size*0.02), style.FontFeatures("tnum"), style.LineHeight(1))
			ui.Textf("%d月 · %s", now.Month(), weekday(now)).Style(style.FontSize(max(11, size*0.075)), style.FontWeight(600), style.TextColor(white.Alpha(0.85)))
		})
	})
}

// dailyCard leads the home page: the day's songs, glowing in a multi-cover
// mesh aura glass backdrop with the day's date set faint behind them. The
// first cover is a sleeve with its record peeking out, the next two behind
// it; on wide pages the first picks are listed between. Under the pointer
// the covers fan and the record slides out, turning; while the day's songs
// play it turns on, and grooves ripple out from it across the card.
func (a *app) dailyCard(now time.Time, allowHover func() bool) {
	c := ui.Current()
	songs := a.daily
	if len(songs) == 0 {
		return
	}
	// The catalog mounts a new layout when the window size changes.
	w := c.Size().Peek().Width
	inner := w - sidebarWidth - 2*pagePad
	still := c.Preferences().ReduceMotion

	card := ui.ButtonBase().Key("daily").Style(style.Height(dailyHeight), style.Radius(dailyRadius), style.TextColor(white)).FocusRing(false).Label("每日推荐")
	pointer := ui.NewSignal(false)
	card.OnHover(pointer.Set)
	hovered := func() bool { return pointer.Get() && allowHover() }
	ours, playing := a.dailyPlaying()

	art := ui.NewMemo(func() [3]*artwork {
		a.artRevision()
		var result [3]*artwork
		result[0] = a.art.get(qqmusic.Sized(songs[0].Album.PicURL, 600), artBackdrop)
		for i := 1; i < min(3, len(songs)); i++ {
			result[i] = a.art.get(qqmusic.Sized(songs[i].Album.PicURL, 240), artTint)
		}
		return result
	})
	aura := ui.NewMemo(func() [4]style.Color {
		item := art.Get()
		base, c0, c1, c2 := dailyAuraColors(item[0], item[1], item[2])
		return [4]style.Color{base, c0, c1, c2}
	})
	fade := ui.Animation{Duration: 500 * time.Millisecond}
	var colors [4]*ui.AnimatedColor
	for i := range colors {
		colors[i] = ui.AnimateColorTo(func() style.Color { return aura.Get()[i] }, fade)
	}
	lift := ui.AnimateTo(func() float32 { return b2f(hovered()) }, ui.Snappy)
	card.Style(style.Background(colors[0].Get), style.Shadow(func() style.BoxShadow {
		v := lift.Get()
		return style.BoxShadow{Y: 14 + 8*v, Blur: 34 + 12*v, Spread: -14, Color: a.pal.cardShade}
	}))
	lit := ui.AnimateTo(func() float32 {
		switch {
		case playing:
			return 1
		case ours:
			return 0.55
		case hovered():
			return 0.35
		}
		return 0
	}, ui.Animation{Duration: 420 * time.Millisecond})

	// The record: tucked in, out a little under the pointer, out while it
	// plays.
	out := ui.AnimateTo(func() float32 {
		if ours {
			return 1
		}
		return 0.6 * b2f(hovered())
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.25}})
	showStack, showPicks, showDay := inner >= 620, inner >= 1040, inner >= 900

	card.Children(func() {
		background := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			in := pointer.Peek() && allowHover()
			turn := 0.0
			if !still {
				if playing {
					turn = 1
				} else if in {
					turn = 0.12
				}
			}
			spin := &a.dailySpin
			if spin.step(p.Now(), turn) {
				p.AnimationFrameRate(dailyRate)
			}
			// Where the record turns: at the right, in its sleeve's stack.
			cx := r.X + r.W - dailyPadX - 120
			if showStack {
				cx = r.X + r.W - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + recordOut(out.Peek())
			}
			a.drawDailyBackdrop(p, r, now, still, playing, in, backdrop(art.Peek()[0]),
				colors[0].Peek(), colors[1].Peek(), colors[2].Peek(), colors[3].Peek(), cx, float32(spin.angle), lit.Peek(), showDay)
		})
		ui.Effect(func() {
			hovered()
			out.Get()
			lit.Get()
			art.Get()
			for _, color := range colors {
				color.Get()
			}
			background.Repaint()
		})
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, dailyPadX), style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Textf("%d月%d日 %s · %s", now.Month(), now.Day(), weekday(now), a.dailyNote()).Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(white.Alpha(0.68)), style.MaxLines(1))
				ui.Text("每日推荐").Style(style.FontSize(32), style.FontWeight(800), style.LetterSpacing(-0.8), style.LineHeight(1.15))
				ui.Text(dailyArtists(songs)).Style(style.FontSize(13), style.TextColor(white.Alpha(0.82)), style.MaxLines(1))
				ui.Row().Style(style.Gap(10), style.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(songs, ours, playing)
					if a.profile == nil {
						pillButton(iconUser, "登录", white.Alpha(0.16), white).OnClick(a.action(func() {
							a.openLogin()
						}))
					}
				})
			})
			if showPicks {
				a.dailyPicks(songs, allowHover)
			}
			if showStack {
				a.dailyStack(songs, func() bool { return hovered() && !still }, out)
			}
		})
	})
	card.OnClick(func() {
		a.open(route{page: pageDaily})
	})
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailyHeight = 212
	dailyRadius = 24
	dailyPadX   = 32
	stackWidth  = 300
	sleeveLeft  = 64 // where the first cover's sleeve is in the stack
	sleeveSize  = 156
	recordSize  = 146
)

// dailyRate is how many frames a second the daily card draws what moves
// on it, its record turning and the bars on its play button: every frame
// of a 120 Hz display, it redrew the whole card 120 times a second, for
// motion that looks as smooth at half of that; at a quarter, the record's
// label steps.
const dailyRate = 60

// recordOut is how far right of its sleeve's middle the record's is, as
// far out as out.
func recordOut(out float32) float32 { return 30 + 46*out }

// dailyPlaying reports whether the day's songs are what plays, and whether
// they play now rather than paused.
func (a *app) dailyPlaying() (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if cur == nil || len(q) != len(a.daily) || len(q) == 0 || q[0].ID != a.daily[0].ID || q[len(q)-1].ID != a.daily[len(q)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyTintHSV extracts a vivid hue and saturation from art, falling back when
// the cover is missing, failed, or near-neutral.
func dailyTintHSV(art *artwork, fallbackH, fallbackS float64) (h, s float64) {
	if art != nil && !art.failed {
		th, ts, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
		if ts > 0.15 {
			return th, ts
		}
	}
	return fallbackH, fallbackS
}

func clampF(v, lo, hi float64) float64 {
	return min(hi, max(lo, v))
}

// dailyAuraColors derives the card's base and three accent colors from up to
// three recommended covers, using Radix Green/Sage as the neutral fallback.
func dailyAuraColors(art0, art1, art2 *artwork) (base, c0, c1, c2 style.Color) {
	const defaultH, defaultS = 152.0, 0.58
	h0, s0 := dailyTintHSV(art0, defaultH, defaultS)
	h1, s1 := dailyTintHSV(art1, math.Mod(h0+38, 360), s0*0.86)
	h2, s2 := dailyTintHSV(art2, math.Mod(h0+332, 360), s0*0.76)

	base = hsvColor(h0, clampF(s0*0.76, 0.34, 0.58), 0.17)
	c0 = hsvColor(h0, clampF(s0*1.20, 0.56, 0.84), 0.68)
	c1 = hsvColor(h1, clampF(s1*1.12, 0.50, 0.78), 0.62)
	c2 = hsvColor(h2, clampF(s2*0.95, 0.42, 0.72), 0.76)
	return base, c0, c1, c2
}

const dailyAuraSource = `package main

var Time float
var Lit float
var RecordX float
var Base vec4
var C0 vec4
var C1 vec4
var C2 vec4
` + backdropDither + backdropGrain + `

func coverSample(uv vec2, dstSize vec2, srcSize vec2) vec3 {
	scale := max(dstSize.x/srcSize.x, dstSize.y/srcSize.y) * 1.08
	p := (uv - vec2(0.5)) * dstSize / scale + srcSize * 0.5
	return image0Sample(clamp(p, vec2(0.5), srcSize - vec2(0.5))).rgb
}

func blob(uv vec2, center vec2, radius vec2) float {
	d := (uv - center) / radius
	return exp(-dot(d, d))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	t := Time

	c := mix(Base.rgb, C0.rgb*0.42, 0.45*smoothstep(0.1, 0.9, uv.x))
	imgSize := image0Size()
	if imgSize.x > 0 {
		warp := 0.035 * vec2(sin(3.2*uv.y + 0.25*t), cos(2.8*uv.x - 0.21*t))
		cover := coverSample(uv + warp, size, imgSize)
		luma := dot(cover, vec3(0.2126, 0.7152, 0.0722))
		tone := 0.36 * luma * (1.4 - 0.4*luma)
		c = Base.rgb + vec3(tone) + 0.48*(cover - vec3(luma))
	}

	b0 := C0.rgb * (0.62 + 0.18*Lit) * blob(uv, vec2(RecordX + 0.04*sin(0.32*t), 0.50 + 0.08*cos(0.27*t)), vec2(0.34, 0.58))
	b1 := C1.rgb * (0.50 + 0.12*Lit) * blob(uv, vec2(0.45 + 0.08*cos(0.23*t+1.3), 0.22 + 0.06*sin(0.31*t+0.7)), vec2(0.36, 0.48))
	b2 := C2.rgb * (0.44 + 0.14*Lit) * blob(uv, vec2(RecordX - 0.12 + 0.06*sin(0.28*t+2.6), 0.84 + 0.05*cos(0.24*t+1.9)), vec2(0.30, 0.44))
	one := vec3(1)
	c = one - (one-c)*(one-b0)*(one-b1)*(one-b2)

	// Keep the left text zone serene without a flat dark block.
	leftTint := Base.rgb*0.88 + C0.rgb*0.12
	c = mix(c, leftTint, 0.44*smoothstep(0.46, 0.0, uv.x))

	// Subtle curved top glass highlight.
	rim := smoothstep(0.16, 0.0, uv.y) * (0.045 + 0.04*smoothstep(0.2, 0.85, uv.x))
	c += vec3(rim)

	pixel := floor(dst.xy)
	n := dither(pixel) + 1.6*grain(pixel)
	return vec4(clamp(c + vec3(n / 255.0), vec3(0), vec3(1)), 1.0)
}
`

var dailyAuraShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(dailyAuraSource) })

type dailyBackdropKey struct {
	w, h   int
	art    *ui.Bitmap
	base   style.Color
	c0     style.Color
	c1     style.Color
	c2     style.Color
	cxPx   int
	litQ   int
	driftQ int
}

// dailyBackdropCache caches the daily card's rendered shader canvas so idle frames
// cost only a cached bitmap blit.
type dailyBackdropCache struct {
	canvas *ui.Canvas
	key    dailyBackdropKey
	drift  float64
	speed  float64
	last   time.Time
	at     time.Time
	sheen  dailySheenState
}

// dailySheenState survives view rebuilds and lets a departing highlight fade in place.
type dailySheenState struct {
	pos, alpha, from   float64
	last, changed      time.Time
	active, wasHovered bool
}

func (s *dailySheenState) step(now time.Time, hovered, still bool) bool {
	if still {
		*s = dailySheenState{}
		return false
	}
	if !s.last.IsZero() && s.active {
		speed := 1.0 / 0.78
		if !s.wasHovered {
			speed *= 0.58
		}
		s.pos += max(0, now.Sub(s.last).Seconds()) * speed
	}
	if hovered != s.wasHovered {
		if hovered && (!s.active || s.pos >= 0.8) {
			s.pos, s.alpha, s.active = 0, 0, true
		}
		s.from, s.changed = s.alpha, now
	}
	s.wasHovered, s.last = hovered, now
	if !s.active {
		s.last = time.Time{}
		return false
	}
	duration, target := 0.24, 0.0
	if hovered {
		duration, target = 0.09, 1
	}
	t := min(1, max(0, now.Sub(s.changed).Seconds()/duration))
	t = t * t * (3 - 2*t)
	s.alpha = s.from + (target-s.from)*t
	if s.pos >= 1 || (!hovered && t >= 1) {
		s.pos, s.alpha, s.active, s.last = 0, 0, false, time.Time{}
		return false
	}
	return true
}

const dailySheenSource = `package main
var Position float
var Opacity float
func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	unit := size.y / 212.0
	margin := 135.0 * unit
	travel := Position * (0.55 + Position*(1.35 - 0.9*Position))
	center := mix(-margin, size.x+size.y*0.42+margin, travel)
	d := pos.x + 0.42*pos.y - center
	wideW := 66.0 * unit
	narrowW := 18.0 * unit
	wide := exp(-(d/wideW)*(d/wideW))
	narrow := exp(-((d-8.0*unit)/narrowW)*((d-8.0*unit)/narrowW))
	edge := smoothstep(0.0, 0.06, Position) * smoothstep(1.0, 0.88, Position)
	a := Opacity * edge * (0.062*wide + 0.072*narrow) * (1.0-0.28*pos.y/size.y)
	return vec4(a, a, a, a)
}`

var dailySheenShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(dailySheenSource) })

func (bd *dailyBackdropCache) stepDrift(now time.Time, active bool) bool {
	dt := now.Sub(bd.last).Seconds()
	if bd.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 30
	}
	bd.last = now
	to := 0.0
	if active {
		to = 1
	}
	bd.speed += (to - bd.speed) * min(1, 2.5*dt)
	if math.Abs(to-bd.speed) < 0.005 {
		bd.speed = to
	}
	bd.drift += bd.speed * dt
	return bd.speed > 0
}

// drawDailyBackdrop paints the aura glass shader canvas and vinyl ripples inside r,
// requesting animation frames only while motion is active.
func (a *app) drawDailyBackdrop(p *ui.Painter, r ui.Rect, now time.Time, still, playing, hovered bool, blurred *ui.Bitmap, base, c0, c1, c2 style.Color, cx, angle, lit float32, showDay bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	bd := &a.dailyBackdrop
	sheening := bd.sheen.step(p.Now(), hovered, still)
	scale := p.Scale()
	cw := max(1, int(math.Ceil(float64(r.W*scale))))
	ch := max(1, int(math.Ceil(float64(r.H*scale))))

	moving := false
	animate := p.Accelerated() && !still && (playing || hovered)
	if !p.Accelerated() || still {
		bd.speed, bd.last = 0, time.Time{}
	} else {
		moving = bd.stepDrift(p.Now(), animate)
	}

	recordX := clamp01((cx - r.X) / r.W)
	key := dailyBackdropKey{
		w: cw, h: ch, art: blurred,
		base: base, c0: c0, c1: c1, c2: c2,
		cxPx:   int(math.Round(float64((cx - r.X) * scale))),
		litQ:   int(math.Round(float64(lit * 100))),
		driftQ: int(math.Round(bd.drift * 30)),
	}
	if bd.canvas != nil {
		if w, h := bd.canvas.Size(); w != cw || h != ch {
			bd.canvas = nil
		}
	}
	pNow := p.Now()
	due := !moving || bd.at.IsZero() || pNow.Sub(bd.at) >= backdropFrame-2*time.Millisecond
	if bd.canvas == nil || (bd.key != key && due) {
		if bd.canvas == nil {
			bd.canvas = ui.NewCanvas(cw, ch)
		}
		bd.key, bd.at = key, pNow
		bd.canvas.Draw(p, func(cp *ui.Painter) {
			box := ui.Rect{W: float32(cw), H: float32(ch)}
			dailyAuraShader().Draw(cp, box, shader.Options{
				Uniforms: map[string]any{
					"Time": float32(bd.drift), "Lit": lit, "RecordX": recordX,
					"Base": base, "C0": c0, "C1": c1, "C2": c2,
				},
				Images: [4]*ui.Bitmap{blurred},
			})
		})
	}

	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.Image(bd.canvas.Bitmap(), r, ui.FillBox)
		drawDailyRipples(p, r, cx, cy, angle, c2.Mix(white, 0.55), 0.045)
		if showDay {
			day := ui.Span{Text: fmt.Sprint(now.Day()), Style: style.Of(style.FontSize(224), style.FontWeight(800), style.LetterSpacing(-12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.048)))}
			p.RichText(r.X+dailyPadX+292, r.Y+r.H*0.23, 0, day)
		}
		if sheening {
			dailySheenShader().Draw(p, r, shader.Options{Uniforms: map[string]any{"Position": float32(bd.sheen.pos), "Opacity": float32(bd.sheen.alpha)}})
		}
	})
	p.Border(r, white.Alpha(0.13), 1, dailyRadius)
	if moving {
		p.RepaintAfter(backdropFrame)
	}
	if sheening {
		p.RepaintNext()
	}
}

func drawDailyRipples(p *ui.Painter, r ui.Rect, cx, cy, angle float32, tint style.Color, baseAlpha float32) {
	const gap = 18
	off := float32(math.Round(float64(angle/360*gap*p.Scale()))) / p.Scale()
	for rr := float32(recordSize/2+6) + off; rr < r.W; rr += gap {
		a := baseAlpha * (1 - (rr-recordSize/2)/(r.H*1.6))
		if a <= 0.004 {
			break
		}
		a *= min(1, (rr-recordSize/2-6)/gap)
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, tint.Alpha(a), 1, rr)
	}
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// spinState turns the daily card's record: its angle, in degrees, and how
// fast it turns, as a part of a turntable's speed, which eases up and
// glides to a stop.
type spinState struct {
	angle, speed float64
	last         time.Time
}

// step turns the record on to now, its speed easing to to, and reports
// whether it still turns.
func (s *spinState) step(now time.Time, to float64) bool {
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	s.last = now
	s.speed += (to - s.speed) * min(1, 2.2*dt)
	if math.Abs(to-s.speed) < 0.002 {
		s.speed = to
	}
	// 33⅓ turns a minute.
	s.angle = math.Mod(s.angle+s.speed*dt*200, 360)
	return s.speed > 0
}

// dailyArtists names the first few singers of songs, and how many songs.
func dailyArtists(songs []qqmusic.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("今日 %d 首", len(songs))
	}
	return fmt.Sprintf("%s 等 %d 首", strings.Join(names, "、"), len(songs))
}

// dailyPlayButton plays the day's songs; while they play it says so, its
// bars dancing, and pauses them; paused, it goes on.
func (a *app) dailyPlayButton(songs []qqmusic.Track, ours, playing bool) {
	ink := radixSage(false, 12)
	b := ui.ButtonBase().Style(style.Height(38), style.Padding(0, 20, 0, 20), style.Gap(8), style.Radius(999), style.Align(style.Center), style.TextColor(ink), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -6, Color: radixInk.Alpha(0.35)}))
	hover := ui.NewSignal(false)
	b.OnHover(hover.Set).Style(style.Background(white), style.Hover(style.Background(radixSage(false, 3))),
		style.Pressed(style.Scale(0.95)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Colors: true, Pose: true}))
	label := func() string {
		switch {
		case playing && hover.Get():
			return "暂停播放"
		case playing:
			return "正在播放"
		case ours:
			return "继续播放"
		}
		return "播放"
	}
	b.Label(label)
	b.Children(func() {
		ui.DynamicOn(func() bool { return playing && !hover.Get() }, func(bars bool) {
			if bars {
				accent := a.pal.accent
				ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
					lv, live := a.pl.Levels()
					a.dailyBars.step(p.Now(), lv, live)
					drawBars(p, r, &a.dailyBars, 4, accent, 2.5)
					if live || a.dailyBars.group(0, player.Bands) > 0.01 {
						p.AnimationFrameRate(dailyRate)
					}
				})
			} else {
				icon := iconPlay
				if playing {
					icon = iconPause
				}
				ui.Icon(icon).Style(style.Width(14), style.Height(14))
			}
		})
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(650), style.SingleLine(true))
	})
	b.OnClick(func() {
		if ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
	})
}

// dailyPicks lists the day's first songs. The current song pauses or resumes;
// another starts the day's queue from that song.
func (a *app) dailyPicks(songs []qqmusic.Track, allowHover func() bool) {
	cur := a.pl.Current()
	p := palette{dark: true, hover: white.Alpha(0.08)}
	picks := ui.Column().Key("picks").Style(style.Width(236), style.NoShrink(true), style.Gap(2))
	glide := hoverGlide(picks, quietHoverTint(p), 12, listHoverGlideDuration, 0, 0)
	picks.Children(func() {
		for i := range min(3, len(songs)) {
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(style.Direction(style.Horizontal), style.Gap(12), style.Padding(7, 12), style.Radius(12), style.Align(style.Center)).FocusRing(false).Label(tr.Name).
				ContextMenu(a.songItems(tr, 0))
			current := cur != nil && cur.ID == tr.ID
			hovered := glide.background(row, p, func() bool { return current }, allowHover)
			revealed := rowHoverReveal(row, hovered)
			row.Children(func() {
				slot := ui.Box().Style(style.Width(18), style.Height(18)).Style(style.Align(style.Center), style.Justify(style.Center))
				playAlpha := ui.AnimateTo(func() float32 { return b2f(!current && revealed() && tr.Playable()) }, ui.Animation{Duration: rowHoverFadeDuration})
				slot.Children(func() {
					if current {
						a.nowPlayingBars(white)
						return
					}
					ui.Textf("%02d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.46)),
						ui.LiveOpacity(func() float32 { return 1 - playAlpha.Get() }))
					ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center),
						ui.LiveOpacity(playAlpha)).PassThrough(true).Children(func() {
						ui.Icon(iconPlay).Style(style.Width(13), style.Height(13), style.TextColor(white))
					})
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.MaxLines(1))
					a.artistLinks(tr, white.Alpha(0.64), white).Style(style.FontSize(11.5), style.MaxLines(1))
				})
			})
			row.OnClick(func() {
				if current {
					a.pl.TogglePlay()
				} else {
					a.pl.PlayQueue(songs, i)
				}
			})
		}
	})
}

// dailyStack is the day's first cover, as a sleeve with its record out as
// far as out, the two covers after it behind; fanned, they spread.
func (a *app) dailyStack(songs []qqmusic.Track, fanned func() bool, out *ui.Animated) {
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	// The small label shares the player bar's cover, without another image size.
	label := ui.NewMemo(func() *ui.Bitmap {
		a.viewRevision()
		a.artRevision()
		cover := songs[0].Album.PicURL
		if tr := a.pl.Current(); tr != nil && tr.Album.PicURL != "" {
			cover = tr.Album.PicURL
		}
		return bitmap(a.art.get(qqmusic.Sized(cover, 120), artCover))
	})
	ui.Box().Key("stack").Style(style.Width(stackWidth), style.Height(sleeveSize)).Style(style.NoShrink(true)).Children(func() {
		// The covers behind, the farthest first.
		for i := min(2, len(songs)-1); i >= 1; i-- {
			size := float32(sleeveSize - 18*i)
			pose := func() style.Transform {
				if fanned() {
					return style.Transform{Rotate: -9 * float32(i), X: -10 * float32(i), Y: -2}
				}
				return style.Transform{Rotate: -5 * float32(i), Y: 2}
			}
			cov := ui.Box().Key(i).Style(style.Position(style.Absolute), style.Left(sleeveLeft-30*float32(i)), style.Top((sleeveSize-size)/2), style.Radius(10), style.Opacity(1-0.12*float32(i)), style.Shadow(style.BoxShadow{Y: 10, Blur: 22, Spread: -6, Color: radixInk.Alpha(0.45)}),
				style.Width(size), style.Height(size), style.Pose(pose), ui.Animate(&ui.Transition{Animation: spring, Pose: true}))

			cov.Children(func() { a.coverFill(songs[i].Album.PicURL, 240, 10) })
		}
		// The record, behind its sleeve.
		mid := float32(sleeveLeft + sleeveSize/2)
		record := ui.Box().Key("record").Style(style.Position(style.Absolute), style.Left(mid+recordOut(0)-recordSize/2), style.X(func() float32 { return recordOut(out.Get()) - recordOut(0) }), style.Top((sleeveSize-recordSize)/2), style.Radius(recordSize/2), style.Shadow(style.BoxShadow{Y: 8, Blur: 20, Spread: -4, Color: radixInk.Alpha(0.5)}), style.Width(recordSize), style.Height(recordSize)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				drawRecord(p, r, label.Peek(), float32(a.dailySpin.angle))
				// Each moving Draw must request its own repaint; the backdrop's
				// request alone leaves this record cached between view updates.
				if a.dailySpin.speed > 0 {
					p.AnimationFrameRate(dailyRate)
				}
			})
		ui.Effect(func() {
			a.viewRevision()
			label.Get()
			out.Get()
			record.Repaint()
		})
		// The sleeve.
		sleeve := ui.Box().Key("sleeve").Style(style.Position(style.Absolute), style.Left(sleeveLeft), style.Top(0), style.Radius(12), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 30, Spread: -8, Color: radixInk.Alpha(0.5)})).Style(style.Width(sleeveSize), style.Height(sleeveSize))

		sleeve.Style(style.Pose(func() style.Transform { return style.Transform{Rotate: -2 * b2f(fanned()), Y: -3 * b2f(fanned())} }),
			ui.Animate(&ui.Transition{Animation: spring, Pose: true}))
		sleeve.Children(func() {
			a.coverFill(songs[0].Album.PicURL, 400, 12)
			// Light on its gloss, and its edge.
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(12), style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)), ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
				{Color: radixInk.Alpha(0), At: 0.7}, {Color: radixInk.Alpha(0.18), At: 1},
			}})).PassThrough(true)

		})
	})
}

// drawRecord paints a vinyl record in r, its label the cover bmp, turned
// to angle: grooves catching the light, which stays where it is as the
// record turns, round a label that turns with it.
func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, radixSage(true, 1), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 0.7, rr)
	}
	// The light on it, in two opposite fans.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Border(r, white.Alpha(0.1), 1, d/2)
	// The label, turning: clipped still, its cover turning inside.
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, radixGreen(false, 9), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Border(label, radixInk.Alpha(0.35), 1.5, lr)
	// The spindle hole.
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, radixSage(true, 1), 2.5)
}

// dailyNote says, shortly, how the day's songs are picked.
func (a *app) dailyNote() string {
	if a.profile == nil {
		return "登录后为你专属生成"
	}
	return "QQ 音乐每日推荐"
}

// dailyBlurb says whose taste the day's songs follow.
func (a *app) dailyBlurb() string {
	if a.profile == nil {
		return "登录 QQ 音乐查看每日推荐"
	}
	return "根据你的音乐口味生成"
}

func (a *app) dailyPage() {
	c := ui.Current()
	loading := len(a.daily) == 0
	if loading && !a.homeLoading {
		a.centered("暂时没有推荐", a.loadHome)
		return
	}
	now := c.Now()
	songs := a.daily
	s := a.pageShimmer()
	header := func() {
		p := a.pal
		ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
			a.dailyArt(now, 212)
			ui.Column().Style(style.Gap(8)).Children(func() {
				ui.Text("每日推荐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text("每日歌曲推荐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
				if loading {
					s.text(13, 1.3).Style(style.Width(240))
					ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
						s.bone(18).Style(style.Width(112), style.Height(36))
						s.bone(18).Style(style.Width(112), style.Height(36))
					})
					return
				}
				ui.Textf("%d 首 · %s", len(songs), a.dailyBlurb()).Style(style.FontSize(13), style.TextColor(p.muted))
				ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
					pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
						if a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(songs, firstPlayable(songs))
					})
					pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
						if !a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(songs, firstPlayable(songs))
					})
				})
			})
		})
	}
	if loading {
		a.trackSkeleton(s, true, header)
		return
	}
	a.trackRows(songs, true, header)
}
