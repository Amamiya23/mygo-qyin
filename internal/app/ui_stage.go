package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

// The stage shows lyrics as Folia's classic visualizer does: one line at a
// time, its words scattered a little, each springing in as it is sung,
// lighting up with a glow, then settling and drifting. Everything follows
// from where playback is, so seeking shows the same frame playing would.

// wordShape is where a word sits and leans, the same for a line each time;
// last says it ends its line.
type wordShape struct {
	x, y, rotate, scale, drift float32
	margin                     float32
	last                       bool
}

// lineRandom is a small random number generator seeded by a line and a word,
// so a line is laid out the same way every time it shows.
func lineRandom(seed, offset float64) float32 {
	x := math.Sin(seed+offset) * 10000
	return float32(x - math.Floor(x))
}

// springStep is how far a critically-ish damped spring (stiffness 200,
// damping 20, Folia's) has gone towards its target t seconds after it set
// off: it overshoots a little and settles in about half a second.
func springStep(t float32) float32 {
	if t <= 0 {
		return 0
	}
	e := float32(math.Exp(-10 * float64(t)))
	return 1 - e*(float32(math.Cos(10*float64(t)))+float32(math.Sin(10*float64(t))))
}

func clamp01(v float32) float32 { return min(1, max(0, v)) }

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

const stageCacheLimit = 4

type stageClassicKey struct {
	at     time.Duration
	first  *lyrics.Word
	count  int
	size   float32
	family string
}

type stageClassicEntry struct {
	key    stageClassicKey
	shapes []wordShape
}

type stageClassicCache struct {
	entries [stageCacheLimit]stageClassicEntry
	count   int
}

func (cache *stageClassicCache) get(l *lyrics.Line, f float32, family string) []wordShape {
	var first *lyrics.Word
	if len(l.Words) > 0 {
		first = &l.Words[0]
	}
	key := stageClassicKey{at: l.At, first: first, count: len(l.Words), size: f, family: family}
	for i := 0; i < cache.count; i++ {
		if cache.entries[i].key == key {
			entry := cache.entries[i]
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.shapes
		}
	}
	shapes := stageShapes(l, f, family)
	copy(cache.entries[1:], cache.entries[:stageCacheLimit-1])
	cache.entries[0] = stageClassicEntry{key: key, shapes: shapes}
	cache.count = min(cache.count+1, stageCacheLimit)
	return shapes
}

// stageShapes lays out the words of a line at font size f.
func stageShapes(l *lyrics.Line, f float32, family string) []wordShape {
	seed := float64(l.At / time.Millisecond)
	shapes := make([]wordShape, len(l.Words))
	widths := make([]float32, len(l.Words))
	for i, w := range l.Words {
		widths[i] = ui.ShapeText(w.Text, style.Of(style.Font(family), style.FontSize(f), style.FontWeight(800)), 0).Width
	}
	for i := range l.Words {
		ws := seed + float64(i)
		shapes[i] = wordShape{
			x:      (lineRandom(ws, 1) - 0.5) * 36,
			y:      (lineRandom(ws, 2) - 0.5) * 36,
			rotate: (lineRandom(ws, 3) - 0.5) * 10,
			scale:  1.1 + lineRandom(ws, 4)*0.2,
			drift:  (lineRandom(ws, 5) - 0.5) * 10,
		}
	}
	spaceWords(shapes, widths, f*0.08)
	if len(shapes) > 0 {
		shapes[len(shapes)-1].last = true
	}
	return shapes
}

// spaceWords leaves room after each word, so that a word swelling as it
// is sung does not run into the next: half of each one's growth, and how
// far it is moved towards the next, as Folia spaces them, and gap.
func spaceWords(shapes []wordShape, widths []float32, gap float32) {
	for i := range shapes {
		grow := widths[i] * (shapes[i].scale*1.4 - 1) / 2
		next, toward := float32(0), float32(0)
		if i+1 < len(shapes) {
			next = widths[i+1] * (shapes[i+1].scale*1.4 - 1) / 2
			toward = shapes[i].x - shapes[i+1].x
		}
		shapes[i].margin = max(2*gap, grow+next+toward+gap)
	}
}

// stage keeps the current and previous lines mounted while they animate.
func (a *app) stage(tr *qqmusic.Track, accent style.Color) {
	c := ui.Current()
	box := a.npRise(ui.Box().Key("stage").Style(style.Grow(1)), 1)
	type stageContent struct {
		first          *lyrics.Line
		length         int
		loaded         bool
		family, layout string
		sparks         bool
		size           ui.Size
	}
	box.Children(func() {
		ui.DynamicOn(func() stageContent {
			a.viewRevision()
			lines, loaded := a.pl.Lyrics()
			return stageContent{firstLine(lines), len(lines), loaded, a.lyricsFamily(c), a.settings.StageStyle,
				a.settings.StageSparks, c.Size().Get()}
		}, func(content stageContent) {
			lines, _ := a.pl.Lyrics()
			w, h := content.size.Width, content.size.Height
			f := min(64, max(36, w*0.045))
			dim, comment := a.quietPlayback(tr, lines, content.loaded)
			if len(lines) == 0 {
				quietUnder(ui.Column().Style(fullPlaybackLayer(), style.Align(style.Center), style.Justify(style.Center)), dim).
					Children(func() {
						if !content.loaded {
							stageSkeleton(npShimmer(), f, w)
							return
						}
						ui.Text("纯音乐，请欣赏").Style(style.FontSize(28), style.FontWeight(800), style.TextColor(white.Alpha(0.4)))
					})
				a.stageQuiet(dim, comment, f, w)
				return
			}
			pos := ui.NewSignal(a.pl.Position())
			lead := 80 * time.Millisecond
			if content.layout == "tilt" {
				lead = tiltLead
			}
			current := ui.NewMemo(func() int { return lyrics.Index(lines, pos.Get()) })
			var cancel func()
			var tick func()
			tick = func() {
				if cancel != nil {
					cancel()
					cancel = nil
				}
				at := a.pl.Position()
				pos.Set(at)
				if a.pl.Playing() && dim.Peek() < 0.98 && !c.WindowHidden().Peek() {
					cancel = c.After(stageDelay(lines, lyrics.Index(lines, at), at, lead), tick)
				}
			}
			ui.Effect(func() { a.viewRevision(); c.WindowHidden().Get(); tick() })
			ui.Watch(func() bool { return dim.Get() < 0.98 }, func(_, _ bool) { tick() })
			ui.OnCleanup(func() {
				if cancel != nil {
					cancel()
				}
			})
			classic := &stageClassicCache{}
			partita := &partitaLayoutCache{}
			tilt := &tiltLayoutCache{}
			quietUnder(ui.Box().Key("sung").Style(fullPlaybackLayer()).PassThrough(true), dim).Children(func() {
				lineView := func(l *lyrics.Line, fade func() float32) {
					switch content.layout {
					case "partita":
						partitaLine(partita, l, pos.Get, f, h, fade, accent, content.sparks, content.family)
					case "tilt":
						tiltLine(tilt, l, pos.Get, w, fade, accent, content.sparks, content.family)
					default:
						classicLine(classic, l, pos.Get, f, w, h, fade, accent, content.sparks, content.family)
					}
				}
				ui.DynamicOn(current.Get, func(i int) {
					if i > 0 {
						fade := func() float32 { return 1 - easeOutCubic(float32((pos.Get()-lines[i].At).Seconds())/0.4) }
						ui.Show(func() bool { return fade() > 0 }, func() { lineView(&lines[i-1], fade) })
					}
					if i < 0 {
						interlude(pos.Get, 0, lines[0].At)
						return
					}
					if i+1 < len(lines) && lines[i+1].At-lines[i].End > 4*time.Second {
						ui.Show(func() bool { return pos.Get() > lines[i].End+time.Second },
							func() { interlude(pos.Get, lines[i].End, lines[i+1].At) },
							func() { lineView(&lines[i], nil) })
						return
					}
					lineView(&lines[i], nil)
				})
				ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(24),
					style.Align(style.Center), style.Gap(8)).PassThrough(true).Children(func() {
					ui.DynamicOn(current.Get, func(i int) {
						if i >= 0 && lines[i].Translation != "" {
							ui.Text(lines[i].Translation).Key("translation").Style(style.Font(content.family), style.FontSize(18),
								style.FontWeight(600), style.TextColor(white.Alpha(0.72)), style.TextAlign(style.Center))
						}
						if i+1 < len(lines) {
							ui.Text(lines[i+1].Text).Key("next").Style(style.Font(content.family), style.FontSize(14),
								style.TextColor(white.Alpha(0.32)), style.TextAlign(style.Center), style.SingleLine(true))
						}
					})
				})
			})
			a.stageQuiet(dim, comment, f, w)
		})
	})
}

// stageDelay samples quickly while a word arrives, more slowly as it drifts.
func stageDelay(lines []lyrics.Line, cur int, pos, lead time.Duration) time.Duration {
	if cur < 0 {
		return max(time.Millisecond, min(100*time.Millisecond, lines[0].At-pos))
	}
	next, drifting := time.Duration(-1), false
	for i := max(cur-1, 0); i <= min(cur+1, len(lines)-1); i++ {
		for _, w := range lines[i].Words {
			start, end := w.Start-lead, max(w.End, w.Start+150*time.Millisecond)
			switch {
			case pos >= start && pos < max(start+700*time.Millisecond, end+900*time.Millisecond):
				return time.Second / 60
			case pos >= end && pos < end+5*time.Second:
				drifting = true
			case pos < start && (next < 0 || start-pos < next):
				next = start - pos
			}
		}
	}
	if !drifting && next > 0 {
		return min(next, 250*time.Millisecond)
	}
	return 100 * time.Millisecond
}

func classicLine(cache *stageClassicCache, l *lyrics.Line, pos func() time.Duration, f, w, h float32,
	fade func() float32, accent style.Color, sparks bool, family string) {
	seed := int(l.At / time.Millisecond)
	shapes := cache.get(l, f, family)
	justify := [3]style.Alignment{style.Start, style.Center, style.End}[seed%3]
	lift := [3]float32{-0.14, 0, 0.12}[(seed*2)%3] * h
	row := ui.Row().Key(l.At).Style(fullPlaybackLayer(), style.Padding(0, w*0.1), style.Wrap(true), style.Justify(justify),
		style.AlignContent(style.Center), style.Align(style.Center), style.Y(lift)).PassThrough(true)
	if fade != nil {
		row.Style(ui.LiveOpacity(fade))
	}
	row.Children(func() {
		for i, word := range l.Words {
			stageWord(word, shapes[i], pos, f, accent, sparks, family)
		}
	})
}

type wordAppearance struct {
	x, y, scale, rotate, opacity, blur, glow float32
	color                                    style.Color
}

func classicWord(word lyrics.Word, shape wordShape, pos time.Duration) wordAppearance {
	const lookahead = 80 * time.Millisecond
	start := word.Start - lookahead
	end := max(word.End, word.Start+150*time.Millisecond)
	since := float32((pos - start).Seconds())
	after := float32((pos - end).Seconds())
	singing := float32(max(0.08, (end - word.Start).Seconds()))
	x := shape.x + float32(math.Sin(float64(shape.y)))*100
	y := shape.y + float32(math.Cos(float64(shape.x)))*50
	result := wordAppearance{x: x, y: y, scale: 0.5, rotate: shape.rotate + 20, blur: 10, color: white.Alpha(0.5)}
	if since > 0 {
		e := springStep(since)
		result.x, result.y = lerp(x, shape.x, e), lerp(y, shape.y, e)
		result.scale, result.rotate = lerp(0.5, shape.scale*1.4, e), lerp(shape.rotate+20, shape.rotate, e)
		result.opacity = clamp01(since / 0.1)
		result.blur = 10 * (1 - clamp01(since/0.2))
		result.color = white.Alpha(lerp(0.5, 1, clamp01(since/singing)))
		result.glow = clamp01(since / max(0.08, 0.3*singing))
	}
	if after > 0 {
		q := easeOutCubic(after / 0.5)
		result.scale = lerp(shape.scale*1.4, shape.scale, q)
		result.opacity = lerp(1, 0.82, q)
		result.rotate = shape.rotate + shape.drift*clamp01(after/5)
		result.color = white.Alpha(lerp(1, 0.5, easeOutCubic(after/0.8)))
		result.glow = 1 - clamp01(after/0.9)
	}
	return result
}

func stageWord(word lyrics.Word, shape wordShape, pos func() time.Duration, f float32, accent style.Color, sparks bool, family string) {
	look := ui.NewMemo(func() wordAppearance { return classicWord(word, shape, pos()) })
	box := ui.Box().Style(style.MarginEnd(shape.margin),
		ui.LiveOpacity(func() float32 { return look.Get().opacity }),
		style.Pose(func() style.Transform {
			v := look.Get()
			return style.Transform{X: v.x, Y: v.y, Scale: v.scale, Rotate: v.rotate}
		}))
	box.Children(func() {
		textStyle := style.Of(style.Font(family), style.FontSize(f), style.FontWeight(800), style.NoWrap(true))
		ui.Text(word.Text).Key("body").Style(textStyle,
			style.TextColor(func() style.Color { return look.Get().color }), style.Blur(func() float32 { return look.Get().blur }))
		ui.Show(func() bool { return look.Get().glow > 0.01 }, func() {
			ui.Text(word.Text).Key("glow").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), textStyle,
				style.TextColor(func() style.Color { return accent.Alpha(0.85 * look.Get().glow) }), style.Blur(f*0.2)).PassThrough(true)
		})
	})
	if sparks {
		stageSparks(box, func() float32 { return float32((pos() - word.Start).Seconds()) }, float64(word.Start/time.Millisecond), shape.last, accent)
	}
}

func interlude(pos func() time.Duration, from, to time.Duration) {
	ui.Row().Key("interlude").Style(fullPlaybackLayer(), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).
		PassThrough(true).Children(func() {
		for i := range 3 {
			ui.Box().Key(i).Style(style.Width(16), style.Height(16), style.Radius(8),
				style.Background(func() style.Color {
					progress := clamp01(float32((pos() - from).Seconds() / max(0.1, (to-from).Seconds())))
					return white.Alpha(0.2 + 0.7*clamp01(progress*3-float32(i)))
				}), style.Scale(func() float32 {
					return 1 + 0.12*float32(math.Sin(float64(pos()/time.Millisecond)/420))
				}))
		}
	})
}
