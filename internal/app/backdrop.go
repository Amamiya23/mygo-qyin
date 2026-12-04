package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"lilt/internal/player"
)

// Now Playing paints the softened cover through a frosted glass treatment.
// It caches the result at the window's pixel resolution. Dither and grain
// are applied before the canvas rounds the colors to eight bits.
//
// The experimental fog makes it alive, as NetEase's mobile
// player's is: fog of the cover's color, billowing as it rises slowly
// through a deep shade of it, with specks of dust glinting in it, brighter
// and thicker with the bass. A shader paints it into a canvas, half the
// window across on the GPU, thirty times a second while the music plays;
// the CPU paints it still. Paused, the fog glides to a stop, and the
// canvas stays as it is.
//
// Another song's backdrop fades in over the last one's, which stays as it
// was, in a canvas of its own, until it is gone.

// The difference of two interleaved gradient noise samples gives triangular
// dither centered on zero, with a peak of one 8-bit code value in either direction.
const backdropDither = `
func dither(pixel vec2) float {
	a := fract(52.9829189 * fract(dot(pixel, vec2(0.06711056, 0.00583715))))
	b := fract(52.9829189 * fract(dot(pixel + vec2(17, 31), vec2(-0.00583715, 0.06711056))))
	return a - b
}
`

const backdropGrain = `
func grain(pixel vec2) float {
	p := fract(pixel.xyx * vec3(0.1031, 0.1030, 0.0973))
	p += dot(p, p.yzx + vec3(33.33))
	return fract((p.x + p.y) * p.z) * 2.0 - 1.0
}
`

const backdropSource = `package main

var Top vec4
var Foot vec4
var Shade vec4
var Cover vec4
var Base vec3
` + backdropDither + backdropGrain + `

func Fragment(dst vec4, pos vec2) vec4 {
	uv := pos / rectSize()
	c := mix(Top.rgb, Foot.rgb, uv.y)
	size := image0Size()
	if size.x > 0 {
		at := (pos - Cover.xy) / Cover.zw * size
		body := image0Sample(at).rgb
		// Let the outer cover colors come through even in a wide crop.
		wide := image0Sample((uv * 0.9 + vec2(0.05)) * size).rgb
		cover := clamp(mix(body, wide, 0.18), vec3(0), vec3(1))
		luma := dot(cover, vec3(0.2126, 0.7152, 0.0722))
		// Lift shadows with charcoal, compress highlights, and soften chroma.
		tone := 0.44 * luma * (1.45 - 0.45*luma)
		c = Base + vec3(tone) + 0.38*(cover - vec3(luma))
	}
	c = mix(c, Shade.rgb, Shade.a * smoothstep(0.62, 1.0, uv.y))
	c = mix(c, Shade.rgb, 0.06 * smoothstep(0.25, 0.75, length(uv - vec2(0.5))))
	pixel := floor(dst.xy)
	n := dither(pixel) + 2.0*grain(pixel)
	return vec4(clamp(c + vec3(n / 255.0), vec3(0), vec3(1)), 1)
}
`

var backdropShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(backdropSource) })

const flowBody = `
func rotate(p vec2, angle float) vec2 {
	s := sin(angle)
	c := cos(angle)
	return vec2(c*p.x - s*p.y, s*p.x + c*p.y)
}

func coverAt(p vec2, size vec2) vec3 {
	return image0Sample(clamp((p + vec2(0.5))*size, vec2(0.5), size - vec2(0.5))).rgb
}

func glow(p vec2, t float, phase float) float {
	center := vec2(0.35*sin(0.36*t + phase), 0.28*sin(0.29*t + 2.0*phase))
	d := (p - center) / vec2(0.33, 0.39)
	return exp(-dot(d, d))
}

// Rodrigues rotation around the neutral (1, 1, 1) axis leaves grays unchanged.
func rotateHue(c vec3, angle float) vec3 {
	gray := vec3(dot(c, vec3(1.0 / 3.0)))
	return gray + (c - gray)*cos(angle) + (c.yzx - c.zxy)*(0.5773502692*sin(angle))
}

// Scale all chroma channels together to keep the hue and luma inside the gamut.
func fitChroma(mid vec3, delta vec3, vivid float) vec3 {
	floorColor := max(Base*0.50, mid*0.38) * vivid
	ceilColor := mix(vec3(1.0), vec3(0.88), vivid)
	down := (mid - floorColor) / max(-delta, vec3(0.0001))
	up := (ceilColor - mid) / max(delta, vec3(0.0001))
	k := min(down, up)
	return mid + min(1.0, min(k.r, min(k.g, k.b)))*delta
}

func flowColor(pos vec2) vec3 {
	uv := pos / rectSize()
	c := mix(Top.rgb, Foot.rgb, uv.y)
	size := image0Size()
	if size.x > 0 {
		t := Time
		p := uv - vec2(0.5)
		warp := 0.09 * vec2(sin(4.0*p.y + 0.34*t), cos(4.0*p.x - 0.31*t))
		base := coverAt(rotate(0.91*p + warp, 0.23*t), size)
		a := glow(p, t, 0.3)
		b := glow(p, t, 2.4)
		d := glow(p, t, 4.5)
		poolWeight := a + b + d
		lumField := 1.0 - (1.0-a)*(1.0-b)*(1.0-d)
		sweep := 0.22*t
		warm := coverAt(rotate(vec2(0.32, 0), 0.3 + sweep), size)
		anchor := coverAt(rotate(vec2(0.32, 0), 2.4 + sweep), size)
		cool := coverAt(rotate(vec2(0.32, 0), 4.5 + sweep), size)
		// Screen the moving lights over the cover before compressing highlights.
		one := vec3(1)
		cover := one - (one-base)*(one-0.55*a*warm)*(one-0.55*b*anchor)*(one-0.55*d*cool)

		lumaWeights := vec3(0.2126, 0.7152, 0.0722)
		luma := dot(cover, lumaWeights)
		delta := cover - vec3(luma)
		maxC := max(cover.r, max(cover.g, cover.b))
		minC := min(cover.r, min(cover.g, cover.b))
		chroma := maxC - minC
		sat := chroma / max(maxC, 0.001)
		// Soft-knee detector: leaves normal covers identical to the original and engages smoothly on vivid neon areas.
		vivid := smoothstep(0.34, 0.88, chroma) * smoothstep(0.38, 0.85, sat)
		green := max(cover.g - max(0.65*cover.r, 0.85*cover.b), 0.0)
		yellow := max(min(cover.r, cover.g) - cover.b, 0.0)
		harsh := (0.65*green + 0.50*yellow) * vivid
		// Restrain glare and sculpt light pools only where vivid colors would otherwise look harsh or flat.
		glare := vivid * smoothstep(0.25, 0.85, luma)
		restraint := 1.0 - 0.24*glare - 0.14*harsh*luma
		shadow := (1.0 - lumField) * (1.0 - luma*luma*(1.0 - 0.65*vivid))
		tone := 0.44 * luma * (1.45 - 0.45*luma)
		tone *= restraint * (1.0 - 0.42*vivid*shadow)
		gain := 0.88 / (1.0 + 1.50*vivid + 1.05*harsh)
		angle := vivid * mix(-0.15, (0.18*a - 0.23*d) / max(poolWeight, 0.001), lumField)
		delta = rotateHue(delta, angle)
		delta -= vec3(dot(delta, lumaWeights))
		c = fitChroma(Base + vec3(tone), gain*delta, vivid)
	}
	c = mix(c, Shade.rgb, Shade.a * smoothstep(0.62, 1.0, uv.y))
	c = mix(c, Shade.rgb, 0.06 * smoothstep(0.25, 0.75, length(uv - vec2(0.5))))
	return c
}
`

const flowSource = `package main

var Time float
var Top vec4
var Foot vec4
var Shade vec4
var Base vec3
` + backdropDither + backdropGrain + flowBody + `
func Fragment(dst vec4, pos vec2) vec4 {
	c := flowColor(pos)
	pixel := floor(dst.xy)
	n := dither(pixel) + 2.0*grain(pixel)
	return vec4(clamp(c + vec3(n / 255.0), vec3(0), vec3(1)), 1)
}
`

// flowFieldSource shades the low-frequency flow field into a capped offscreen
// canvas. Triangular 1-bit dither prevents 8-bit quantization steps before
// flowGrainSource upsamples it and applies physical-pixel grain.
const flowFieldSource = `package main

var Time float
var Top vec4
var Foot vec4
var Shade vec4
var Base vec3
` + backdropDither + flowBody + `
func Fragment(dst vec4, pos vec2) vec4 {
	c := flowColor(pos)
	n := dither(floor(dst.xy))
	return vec4(clamp(c + vec3(n / 255.0), vec3(0), vec3(1)), 1)
}
`

const flowGrainSource = `package main
` + backdropDither + backdropGrain + `
func Fragment(dst vec4, pos vec2) vec4 {
	uv := pos / rectSize()
	size := image0Size()
	c := image0Sample(clamp(uv*size, vec2(0.5), size - vec2(0.5))).rgb
	pixel := floor(dst.xy)
	n := dither(pixel) + 2.0*grain(pixel)
	return vec4(clamp(c + vec3(n / 255.0), vec3(0), vec3(1)), 1)
}
`

var (
	flowShader      = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(flowSource) })
	flowFieldShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(flowFieldSource) })
	flowGrainShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(flowGrainSource) })
)

// fogSource paints the fog: noise of five octaves, warped by noise of
// its own so that it billows rather than slides, rising with Time, Fog
// over Deep where it is thick; thickest a little above the middle, and
// thinning toward the top and the controls at the foot.
const fogSource = `package main

var Time float
var Bass float
var Deep vec4
var Fog vec4
` + backdropDither + `

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3.0 - 2.0*f)
	a := hash(i)
	b := hash(i + vec2(1, 0))
	c := hash(i + vec2(0, 1))
	d := hash(i + vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

func fbm(p vec2) float {
	v := 0.0
	amp := 0.5
	for i := 0; i < 5; i++ {
		v += amp * noise(p)
		p = p*2.03 + vec2(1.7, 9.2)
		amp *= 0.5
	}
	return v
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	p := pos / size.y * 2.4
	t := Time
	rise := vec2(0, t*0.1)
	q := vec2(fbm(p+rise+vec2(0, t*0.04)), fbm(p+rise+vec2(5.2, 1.3)-vec2(t*0.05, 0)))
	f := fbm(p + rise + 0.9*q)
	// Broad banks of it, and the puffs within them.
	bank := fbm(p*0.45 + rise*0.6 + vec2(3.7, 0))
	cloud := smoothstep(0.3-0.06*Bass, 0.78, f) * (0.45 + 0.75*smoothstep(0.3, 0.65, bank))
	// Thickest a little above the middle.
	m := smoothstep(-0.1, 0.4, uv.y) * (1.0 - 0.5*smoothstep(0.65, 1.0, uv.y))
	c := mix(Deep.rgb, Fog.rgb, min(cloud*m*(0.85+0.35*Bass), 1.0))
	// A broad glow behind it all, darker at the corners.
	g := length((uv - vec2(0.5, 0.42)) * vec2(1.0, 1.25))
	c *= 1.08 - 0.45*smoothstep(0.2, 0.85, g)
	// Specks of dust, rising with the fog, each glinting in its own time.
	cell := size.y / 22
	sp := (pos + vec2(0, t*cell*0.9)) / cell
	id := floor(sp)
	h := hash(id + vec2(3.1, 7.7))
	if h > 0.93 {
		at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(8.1, 4.3)))*0.8 + 0.1
		d := length((fract(sp)-at)*cell) / max(cell*0.05, 0.7)
		glint := 0.5 + 0.5*sin(t*(1.5+2.0*h)+h*40.0)
		c += vec3(0.75, 0.82, 1.0) * exp(-d*d) * glint * (0.25 + 0.3*m)
	}
	return vec4(clamp(c + vec3(dither(floor(dst.xy)) / 255.0), vec3(0), vec3(1)), 1)
}
`

var fogShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(fogSource) })

// backdropFrame is how often an animated backdrop is painted while it moves.
const backdropFrame = time.Second / 30

// backdropFade is how long another song's backdrop takes to fade in.
const backdropFade = 700 * time.Millisecond

// backdropFlowMaxDim caps the low-frequency flow field pass before
// flowGrainShader upsamples it with physical-pixel dither and grain.
const backdropFlowMaxDim = 640

func backdropFlowFieldSize(cw, ch int) (int, int) {
	if m := max(cw, ch); m > backdropFlowMaxDim {
		return max(1, cw*backdropFlowMaxDim/m), max(1, ch*backdropFlowMaxDim/m)
	}
	return cw, ch
}

// backdropCache is the backdrop as last painted, and where the fog's
// drift and its pulse are.
type backdropCache struct {
	canvas   *ui.Canvas
	before   *ui.Canvas // the song before's, fading out over it
	flow     *ui.Canvas // low-resolution flow field pass when canvas exceeds backdropFlowMaxDim
	fadeAt   time.Time  // when it began to
	art      *artwork
	tint     ui.Color
	style    string
	at       time.Time // when it was painted
	drift    float64   // the clouds' time, in seconds, which stops on pause
	speed    float64   // how fast drift goes: 1 playing, 0 paused
	level    barState
	last     time.Time
	uniforms map[string]any
}

// backdrop paints the selected backdrop behind Now Playing.
func (a *app) backdrop(c *ui.Context, art *artwork, tint ui.Color) {
	pl := a.pl
	style, still := a.settings.backdropStyle(), c.Preferences().ReduceMotion
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		gpu := p.Accelerated()
		scale := p.Scale()
		cw := max(1, int(math.Ceil(float64(r.W*scale))))
		ch := max(1, int(math.Ceil(float64(r.H*scale))))
		if style == backdropFog {
			div := float32(8)
			if gpu {
				div = 2
			}
			cw, ch = int(r.W/div)+1, int(r.H/div)+1
		}
		bd := &a.backdropCache
		if bd.style != style {
			*bd = backdropCache{style: style}
		}
		if bd.canvas != nil {
			if w, h := bd.canvas.Size(); w != cw || h != ch {
				bd.canvas, bd.before, bd.flow = nil, nil, nil
			}
		}
		now := p.Now()
		if bd.canvas != nil && (bd.art != art || bd.tint != tint) {
			// Another song: the last one's stays as it was, fading out.
			bd.canvas, bd.before, bd.fadeAt = bd.before, bd.canvas, now
		}
		moved := false
		moving := gpu && !still
		switch style {
		case backdropFog:
			lv, live := pl.Levels()
			moved = bd.step(now, pl.Playing() && moving, lv, live && moving)
		case backdropFlow:
			moved = bd.stepFlow(now, pl.Playing(), moving && art != nil && art.backdrop != nil)
		}
		due := now.Sub(bd.at) >= backdropFrame-2*time.Millisecond
		if bd.canvas == nil || bd.art != art || bd.tint != tint || moved && due {
			if bd.canvas == nil {
				bd.canvas = ui.NewCanvas(cw, ch)
			}
			bd.art, bd.tint, bd.at = art, tint, now
			if bd.uniforms == nil {
				bd.uniforms = make(map[string]any, 6)
			}
			if style == backdropFlow && max(cw, ch) > backdropFlowMaxDim {
				fw, fh := backdropFlowFieldSize(cw, ch)
				if bd.flow != nil {
					if w, h := bd.flow.Size(); w != fw || h != fh {
						bd.flow = nil
					}
				}
				if bd.flow == nil {
					bd.flow = ui.NewCanvas(fw, fh)
				}
				bd.flow.Draw(p, func(cp *ui.Painter) {
					drawFlowWith(cp, ui.Rect{W: float32(fw), H: float32(fh)}, art, tint, float32(bd.drift), bd.uniforms, flowFieldShader())
				})
				bd.canvas.Draw(p, func(cp *ui.Painter) {
					flowGrainShader().Draw(cp, ui.Rect{W: float32(cw), H: float32(ch)}, shader.Options{
						Images: [4]*ui.Bitmap{bd.flow.Bitmap()},
					})
				})
			} else {
				bd.flow = nil
				bd.canvas.Draw(p, func(cp *ui.Painter) {
					box := ui.Rect{W: float32(cw), H: float32(ch)}
					switch style {
					case backdropFog:
						drawFogInto(cp, box, tint, float32(bd.drift), bd.level.group(0, 6), bd.uniforms)
					case backdropFlow:
						drawFlowInto(cp, box, art, tint, float32(bd.drift), bd.uniforms)
					default:
						drawBackdrop(cp, box, art, tint)
					}
				})
			}
		}
		p.Image(bd.canvas.Bitmap(), r, ui.FillBox)
		if bd.before != nil {
			if k := float32(now.Sub(bd.fadeAt)) / float32(backdropFade); k < 1 {
				// Eased out, as it fades.
				k = 1 - (1-k)*(1-k)*(1-k)
				p.ImageRegion(bd.before.Bitmap(), ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(1 - k)})
				p.AnimationFrame()
			} else {
				bd.before = nil
			}
		}
		if moved {
			p.After(backdropFrame)
		}
	})
}

// stepFlow freezes immediately when animation is disabled and otherwise eases with playback.
func (bd *backdropCache) stepFlow(now time.Time, playing, animate bool) bool {
	if !animate {
		bd.speed, bd.last = 0, time.Time{}
		return false
	}
	bd.stepDrift(now, playing)
	return bd.speed > 0
}

// step moves the drift and the pulse on to now, and reports whether
// either still moves.
func (bd *backdropCache) step(now time.Time, playing bool, lv [player.Bands]float32, live bool) bool {
	bd.stepDrift(now, playing)
	bd.level.step(now, lv, live)
	return bd.speed > 0 || bd.level.group(0, 6) > 0.004
}

func (bd *backdropCache) stepDrift(now time.Time, playing bool) {
	dt := now.Sub(bd.last).Seconds()
	if bd.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 30
	}
	bd.last = now
	to := 0.0
	if playing {
		to = 1
	}
	// The drift eases in as the music plays, and glides to a stop.
	bd.speed += (to - bd.speed) * min(1, 2.5*dt)
	if math.Abs(to-bd.speed) < 0.005 {
		bd.speed = to
	}
	bd.drift += bd.speed * dt
}

// drawBackdrop paints the still backdrop in r.
func drawBackdrop(p *ui.Painter, r ui.Rect, art *artwork, tint ui.Color) {
	top, foot := backdropColors(tint)
	var blurred *ui.Bitmap
	var cover ui.Rect
	if art != nil && art.backdrop != nil {
		blurred = art.backdrop
		w, h := blurred.Size()
		cover = coverRect(r, float32(w), float32(h))
	}
	backdropShader().Draw(p, r, shader.Options{
		Uniforms: map[string]any{
			"Top": top, "Foot": foot, "Shade": radixInk.Alpha(0.22), "Base": radixGray(true, 2),
			"Cover": [4]float32{cover.X - r.X, cover.Y - r.Y, cover.W, cover.H},
		},
		Images: [4]*ui.Bitmap{blurred},
	})
}

// drawFlow paints the overlapping cover colors at drift seconds.
func drawFlow(p *ui.Painter, r ui.Rect, art *artwork, tint ui.Color, drift float32) {
	drawFlowInto(p, r, art, tint, drift, make(map[string]any, 5))
}

func drawFlowInto(p *ui.Painter, r ui.Rect, art *artwork, tint ui.Color, drift float32, uniforms map[string]any) {
	drawFlowWith(p, r, art, tint, drift, uniforms, flowShader())
}

func drawFlowWith(p *ui.Painter, r ui.Rect, art *artwork, tint ui.Color, drift float32, uniforms map[string]any, sh *shader.Shader) {
	top, foot := backdropColors(tint)
	var blurred *ui.Bitmap
	if art != nil {
		blurred = art.backdrop
	}
	clear(uniforms)
	uniforms["Time"] = drift
	uniforms["Top"] = top
	uniforms["Foot"] = foot
	uniforms["Shade"] = radixInk.Alpha(0.22)
	uniforms["Base"] = radixGray(true, 2)
	sh.Draw(p, r, shader.Options{
		Uniforms: uniforms,
		Images:   [4]*ui.Bitmap{blurred},
	})
}

// coverRect centers an image of w×h with a small overscan past r.
func coverRect(r ui.Rect, w, h float32) ui.Rect {
	s := 1.08 * max(r.W/w, r.H/h)
	return ui.Rect{X: r.X + (r.W-w*s)/2, Y: r.Y + (r.H-h*s)/2, W: w * s, H: h * s}
}

// backdropColors returns the top and the foot of the backdrop's gradient
// for a cover of tint: its hue, deep and rich, at the same depth whatever
// the cover, so that white reads over it, as NetEase's player paints it.
// A gray cover stays gray.
func backdropColors(tint ui.Color) (top, foot ui.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.3, 0.45), 0.66)
	}
	return hsvColor(h, s, 0.35), hsvColor(h, min(s*1.05, 0.7), 0.24)
}

// drawFog paints the fog of tint in r at drift seconds, lit by bass.
func drawFog(p *ui.Painter, r ui.Rect, tint ui.Color, drift, bass float32) {
	drawFogInto(p, r, tint, drift, bass, make(map[string]any, 4))
}

func drawFogInto(p *ui.Painter, r ui.Rect, tint ui.Color, drift, bass float32, uniforms map[string]any) {
	deep, fog := fogColors(tint)
	clear(uniforms)
	uniforms["Time"] = drift
	uniforms["Bass"] = min(bass, 1)
	uniforms["Deep"] = deep
	uniforms["Fog"] = fog
	fogShader().Draw(p, r, shader.Options{Uniforms: uniforms})
}

// fogColors returns the deep shade behind the fog and the fog's own for a
// cover of tint: its hue, rich, at the same depths whatever the cover, so
// that white reads over them. A gray cover stays gray.
func fogColors(tint ui.Color) (deep, fog ui.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.3, 0.6), 0.85)
	}
	return hsvColor(h, s, 0.3), hsvColor(h, s*0.6, 0.72)
}

// hsvColor is the color of hue h (degrees), saturation s and value v.
func hsvColor(h, s, v float64) ui.Color {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := v - c
	return ui.RGB(uint8((r+m)*255+0.5), uint8((g+m)*255+0.5), uint8((b+m)*255+0.5))
}

// backdropOver paints the backdrop again over band, a strip of win, the
// box the backdrop fills, as opaque at each height in band as alpha says
// for it, from 0 at its top to 1 at its foot: what moves under the strip
// fades into the backdrop with no edge, the very pixels around it where
// it is opaque.
func (a *app) backdropOver(p *ui.Painter, win, band ui.Rect, alpha func(t float32) float32) {
	bd := &a.backdropCache
	if bd.canvas == nil || win.W <= 0 || win.H <= 0 || band.H <= 0 {
		return
	}
	cw, ch := bd.canvas.Size()
	sx, sy := float32(cw)/win.W, float32(ch)/win.H
	// Its song's fading in over the song before's, as the backdrop.
	before := float32(0)
	if bd.before != nil {
		if k := float32(p.Now().Sub(bd.fadeAt)) / float32(backdropFade); k < 1 {
			before = (1 - k) * (1 - k) * (1 - k)
		}
	}
	const strip = 2
	for y := float32(0); y < band.H; y += strip {
		o := alpha((y + strip/2) / band.H)
		if o <= 0.004 {
			continue
		}
		dst := ui.Rect{X: band.X, Y: band.Y + y, W: band.W, H: min(strip, band.H-y)}
		src := ui.Rect{X: (dst.X - win.X) * sx, Y: (dst.Y - win.Y) * sy, W: dst.W * sx, H: dst.H * sy}
		p.ImageRegion(bd.canvas.Bitmap(), src, dst, ui.ImageOptions{Tint: white.Alpha(o)})
		if before > 0 {
			p.ImageRegion(bd.before.Bitmap(), src, dst, ui.ImageOptions{Tint: white.Alpha(o * before)})
		}
	}
}
