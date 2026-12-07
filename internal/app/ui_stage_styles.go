package app

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
)

// The stage sets its lyrics in one of the styles of Folia's visualizers
// (github.com/chthollyphile/folia-major), named as Folia names them: 流光,
// its classic (ui_stage.go); 云阶, which stacks a line in staggered rows,
// each springing in as it is sung; and 倾诉, which breaks a line into a
// few large lines, one of them leaning, its characters swelling as they
// are sung.
var stageStyles = []struct{ id, label, hint string }{
	{"", "流光", "经典浮字"},
	{"partita", "云阶", "错落阶梯"},
	{"tilt", "倾诉", "倾斜大字"},
}

// stageStyleButton names the stage's style, and opens the menu of the
// others.
func (a *app) stageStyleButton() {
	open, choice, sparks := ui.NewSignal(a.stageStyleOpen), ui.NewSignal(a.settings.StageStyle), ui.NewSignal(a.settings.StageSparks)
	ui.Watch(open.Get, func(on, _ bool) { a.stageStyleOpen = on; a.refreshView() })
	ui.Watch(choice.Get, func(id, _ string) {
		if a.settings.StageStyle != id {
			a.settings.StageStyle = id
			a.settings.save()
			a.refreshView()
		}
	})
	ui.Watch(sparks.Get, func(on, _ bool) {
		if a.settings.StageSparks != on {
			a.settings.StageSparks = on
			a.settings.save()
			a.refreshView()
		}
	})
	m := ui.MenuBase(open)
	b := m.Trigger.Key("stage-style").Style(mygostyle.Padding(0, 8, 0, 10), mygostyle.Gap(4)).
		Label("律动效果").Tooltip("律动效果")
	npToolButton(b, open.Get)
	b.Children(func() {
		ui.Text(func() string {
			for _, item := range stageStyles {
				if item.id == choice.Get() {
					return item.label
				}
			}
			return stageStyles[0].label
		}).Style(mygostyle.FontSize(13), mygostyle.FontWeight(func() mygostyle.Weight {
			if open.Get() {
				return mygostyle.Weight(600)
			}
			return mygostyle.Weight(500)
		}))
		angle := ui.AnimateTo(func() float32 { return 180 * b2f(open.Get()) }, ui.Animation{Duration: 140 * time.Millisecond})
		ui.Icon(iconDown).Style(mygostyle.Width(11), mygostyle.Height(11), mygostyle.Rotate(angle.Get),
			mygostyle.TextColor(func() mygostyle.Color {
				if open.Get() {
					return white
				}
				return white.Alpha(0.55)
			}))
	})
	m.Popup(func(panel ui.Element) {
		panel.Style(mygostyle.Enter(mygostyle.Y(-6), mygostyle.Scale(0.96), mygostyle.Opacity(0)), npPopoverMotion()).
			Label("律动效果菜单")
		ui.Column().Style(mygostyle.Width(208), mygostyle.Padding(6), mygostyle.Gap(2), npGlassSurfaceAttrs(),
			mygostyle.Exit(mygostyle.Y(-4), mygostyle.Scale(0.97), mygostyle.Opacity(0)), npPopoverMotion()).
			Material(glass.Blur{Radius: 28}).Children(func() {
			ui.Text("律动样式").Style(mygostyle.FontSize(11), mygostyle.FontWeight(600), mygostyle.TextColor(white.Alpha(0.4)),
				mygostyle.Padding(4, 10, 4, 10))
			for _, style := range stageStyles {
				selected := func() bool { return choice.Get() == style.id }
				item := stageMenuRow(m.RadioItem(choice, style.id)).Label(style.label)
				item.Style(mygostyle.When(selected, mygostyle.Background(white.Alpha(0.12))))
				item.Children(func() {
					ui.Row().Style(mygostyle.Grow(1), mygostyle.Align(mygostyle.Center), mygostyle.Gap(6)).Children(func() {
						ui.Text(style.label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600))
						ui.Text(style.hint).Style(mygostyle.FontSize(11), mygostyle.TextColor(white.Alpha(0.45)))
					})
					ui.Box().Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
						ui.Show(selected, func() {
							ui.Icon(iconCheck).Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.TextColor(white))
						})
					})
				})
			}
			ui.Box().Style(mygostyle.Height(0.5), mygostyle.Margin(4, 10), mygostyle.Background(white.Alpha(0.10)))
			item := stageMenuRow(m.CheckItem(sparks)).Style(mygostyle.Height(36)).Label("火花")
			item.Children(func() {
				ui.Text("火花").Style(mygostyle.FontSize(13), mygostyle.FontWeight(500), mygostyle.Grow(1))
				ui.Box().Style(mygostyle.Width(30), mygostyle.Height(17), mygostyle.Radius(999), mygostyle.Background(white.Alpha(0.18)),
					mygostyle.When(sparks.Get, mygostyle.Background(white.Alpha(0.90)))).Children(func() {
					ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(2), mygostyle.Top(2),
						mygostyle.Radius(6.5), mygostyle.Width(13), mygostyle.Height(13), mygostyle.Background(white.Alpha(0.8)),
						mygostyle.When(sparks.Get, mygostyle.Left(15), mygostyle.Background(radixInk)))
				})
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: mygostyle.End, Offset: 10})
}

func stageMenuRow(item ui.Element) ui.Element {
	return item.Style(mygostyle.Height(38), mygostyle.PaddingX(10), mygostyle.Gap(10), mygostyle.Radius(9),
		mygostyle.Align(mygostyle.Center), mygostyle.TextColor(white),
		mygostyle.Hover(mygostyle.Background(white.Alpha(0.10))), mygostyle.Focused(mygostyle.Background(white.Alpha(0.10))),
		mygostyle.Pressed(mygostyle.Background(white.Alpha(0.16)))).FocusRing(false)
}

// sparkTime is how long a word's sparks fly.
const sparkTime = 0.6

// stageSparks throws sparks off e as a word lands, since seconds after it
// is sung, seed telling one word's from another's: short streaks of the
// accent, white-hot at first, fly out from its edge, slowing, shortening
// and fading; more and farther off a line's last word. They are drawn only
// while they fly, in frames the stage draws for the word anyway.
func stageSparks(e ui.Element, since func() float32, seed float64, last bool, accent mygostyle.Color) {
	visible := ui.NewMemo(func() float32 {
		t := since() / sparkTime
		if t < 0 || t >= 1 {
			return -1
		}
		return t
	})
	ui.Effect(func() { visible.Get(); e.Repaint() })
	e.DrawOver(func(p *ui.Painter, r ui.Rect) {
		t := visible.Peek()
		if t < 0 {
			return
		}
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		n, reach := 9, max(r.W, r.H)*0.75
		if last {
			n, reach = 16, reach*1.6
		}
		out := 1 - (1-t)*(1-t)*(1-t)
		fade := (1 - t) * (1 - t)
		color := accent.Mix(white, 0.6*(1-t))
		for i := range n {
			angle := 2 * math.Pi * (float64(i) + float64(lineRandom(seed, float64(i)))*0.7) / float64(n)
			dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
			// From the word's edge, each at its own speed.
			edge := r.W/2*0.7*abs32(dx) + r.H/2*0.7*abs32(dy)
			head := edge + reach*(0.55+0.45*lineRandom(seed, float64(i)+50))*out
			tail := max(edge, head-reach*0.3*(1-t))
			p.Line(cx+dx*tail, cy+dy*tail, cx+dx*head, cy+dy*head, 0.8+1.6*(1-t), color.Alpha(0.9*fade))
		}
	})
}

func abs32(v float32) float32 { return max(v, -v) }

// stageUnits splits words into the units 云阶 and 倾诉 break a line
// between, as spans [from, to) of its words: a word of a language spaced
// into words, or a phrase of Chinese or Japanese up to its space or
// punctuation, cut in fours when long. Punctuation stays with the word
// before it, and a contraction is one word.
func stageUnits(words []lyrics.Word) [][2]int {
	var units [][2]int
	phrase := func(from, to int) {
		// A long run of characters, in pieces of about four.
		n := (to - from + 3) / 4
		if to-from <= 6 {
			n = 1
		}
		for k := range n {
			units = append(units, [2]int{from + (to-from)*k/n, from + (to-from)*(k+1)/n})
		}
	}
	from := 0
	for i, w := range words {
		if i == from && len(units) > 0 && strings.TrimFunc(w.Text, isMark) == "" {
			// Punctuation alone, after a break: onto the unit before.
			units[len(units)-1][1] = i + 1
			from = i + 1
			continue
		}
		// An apostrophe or hyphen joins the word to the next, as in It’s.
		last, _ := utf8.DecodeLastRuneInString(w.Text)
		if i+1 == len(words) || isMark(last) && !strings.ContainsRune("'’-", last) {
			phrase(from, i+1)
			from = i + 1
		}
	}
	return units
}

// isMark says r breaks a line: a space or punctuation.
func isMark(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) }

// wordsLength is how many characters words have, not counting spaces.
func wordsLength(words []lyrics.Word) int {
	n := 0
	for _, w := range words {
		n += utf8.RuneCountInString(strings.TrimSpace(w.Text))
	}
	return n
}

// partitaRow is a row of a line on 云阶: its words, [from, to), and where
// it sits, its guide on its left or right.
type partitaRow struct {
	from, to    int
	x, y, scale float32
	left        bool
}

// partitaRows breaks l into rows as 云阶 does, unevenly, as a hand would:
// as many as the units of its words, up to as many as fit in h.
func partitaRows(l *lyrics.Line, h float32) []partitaRow {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed, k := float64(l.At/time.Millisecond)/1000, 0.0
	random := func() float32 { k++; return lineRandom(seed, k) }
	count := min(len(units), max(1, int(h*0.65/100)))
	rows := make([]partitaRow, 0, count)
	left, unit := len(units), 0
	for i := range count {
		n := left
		if i < count-1 {
			avg := float32(left) / float32(count-i)
			n = min(int(math.Ceil(float64(avg*1.5))), max(1, int(math.Round(float64(avg+(random()-0.5)*avg)))))
		}
		n = max(1, min(n, left-(count-i-1)))
		stagger := 20 + random()*80
		r := partitaRow{
			from:  units[unit][0],
			to:    units[unit+n-1][1],
			x:     stagger,
			y:     (float32(i) - float32(count-1)/2) * 2.5,
			scale: 0.8 + random()*0.9,
			left:  i%2 == 0,
		}
		if r.left {
			r.x = -stagger
		}
		rows = append(rows, r)
		unit += n
		left -= n
	}
	return rows
}

type partitaLayoutKey struct {
	at     time.Duration
	first  *lyrics.Word
	count  int
	size   float32
	height float32
	family string
}

type partitaLayout struct {
	fontSize float32
	rows     []partitaRow
	shapes   [][]wordShape
}

type partitaLayoutEntry struct {
	key    partitaLayoutKey
	layout partitaLayout
}

type partitaLayoutCache struct {
	entries [stageCacheLimit]partitaLayoutEntry
	count   int
}

func (cache *partitaLayoutCache) get(l *lyrics.Line, f, h float32, family string) partitaLayout {
	var first *lyrics.Word
	if len(l.Words) > 0 {
		first = &l.Words[0]
	}
	key := partitaLayoutKey{at: l.At, first: first, count: len(l.Words), size: f, height: h, family: family}
	for i := 0; i < cache.count; i++ {
		if cache.entries[i].key == key {
			entry := cache.entries[i]
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.layout
		}
	}
	rows := partitaRows(l, h)
	fontSize := f
	if wordsLength(l.Words) > 40 {
		fontSize *= 0.8
	}
	fontSize *= 0.8
	allShapes := make([][]wordShape, len(rows))
	for ri, row := range rows {
		words := l.Words[row.from:row.to]
		shapes := make([]wordShape, len(words))
		widths := make([]float32, len(words))
		seed := float64(words[0].Start/time.Millisecond) / 1000
		for i, w := range words {
			widths[i] = ui.ShapeText(w.Text, mygostyle.Of(mygostyle.Font(family), mygostyle.FontSize(fontSize), mygostyle.FontWeight(800)), 0).Width
			ws := seed + float64(i)*7.13
			shapes[i] = wordShape{
				x:      (lineRandom(ws, 1) - 0.5) * 12,
				y:      (lineRandom(ws, 2) - 0.5) * 12,
				rotate: (lineRandom(ws, 3) - 0.5) * 6,
				scale:  row.scale,
				drift:  (lineRandom(ws, 8) - 0.5) * 20,
			}
		}
		spaceWords(shapes, widths, fontSize*0.1)
		shapes[len(shapes)-1].margin = 0
		shapes[len(shapes)-1].last = ri == len(rows)-1
		allShapes[ri] = shapes
	}
	layout := partitaLayout{fontSize: fontSize, rows: rows, shapes: allShapes}
	copy(cache.entries[1:], cache.entries[:stageCacheLimit-1])
	cache.entries[0] = partitaLayoutEntry{key: key, layout: layout}
	cache.count = min(cache.count+1, stageCacheLimit)
	return layout
}

// partitaLine shows l on 云阶 as it is at pos: its rows stacked in the
// middle, each sliding in from the side of its guide as its first word is
// due, the words in it springing in as classic's do. The whole line is at
// opacity fade, swelling a little as it goes.
func partitaLine(cache *partitaLayoutCache, l *lyrics.Line, pos func() time.Duration, f, h float32,
	fade func() float32, accent mygostyle.Color, sparks bool, family string) {
	const lookahead = 80 * time.Millisecond
	layout := cache.get(l, f, h, family)
	f = layout.fontSize
	group := ui.Column().Key(l.At).Style(fullPlaybackLayer(), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).
		PassThrough(true)
	if fade != nil {
		group.Style(ui.LiveOpacity(fade), mygostyle.Scale(func() float32 { return 1 + 0.05*(1-fade()) }))
	}
	group.Children(func() {
		for ri, row := range layout.rows {
			words := l.Words[row.from:row.to]
			since := func() float32 { return float32((pos() - (words[0].Start - lookahead)).Seconds()) }
			end := max(words[len(words)-1].End, words[len(words)-1].Start+150*time.Millisecond)
			side := float32(40)
			if row.left {
				side = -40
			}
			shapes := layout.shapes[ri]
			pad := max(0, f*(row.scale*1.4-1)/2)
			el := ui.Row().Key(ri).Style(mygostyle.Align(mygostyle.Center), mygostyle.Padding(3, 8), mygostyle.Margin(pad, 0, pad+10, 0),
				ui.LiveOpacity(func() float32 { return clamp01(since() / 0.1) }),
				mygostyle.Pose(func() mygostyle.Transform {
					e := springStep(since())
					return mygostyle.Transform{X: lerp(row.x+side, row.x, e), Y: row.y, Scale: lerp(0.85, 1, e)}
				}))
			type guideLook struct {
				position float32
				color    mygostyle.Color
			}
			guide := ui.NewMemo(func() guideLook {
				t := easeOutCubic(since() / 0.4)
				if pos() > end {
					return guideLook{t, white.Alpha(0.22 * t)}
				}
				return guideLook{t, accent.Alpha(t)}
			})
			ui.Effect(func() { guide.Get(); el.Repaint() })
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				v := guide.Peek()
				if v.position <= 0 {
					return
				}
				direction := float32(1)
				x := r.X
				if !row.left {
					direction = -1
					x += r.W
				}
				bottom := r.Y + r.H
				p.Line(x-8*direction, bottom+16, x-8*direction, bottom+16-32*v.position, 1, v.color)
				p.Line(x-16*direction, bottom+8, x-16*direction+(r.W+36)*v.position*direction, bottom+8, 1, v.color)
			}).Children(func() {
				for i, word := range words {
					stageWord(word, shapes[i], pos, f, accent, sparks, family)
				}
			})
		}
	})
}

// tiltLead is how long before its first word 倾诉 shows a part of a line.
const tiltLead = 250 * time.Millisecond

// tiltPart is a part of a line on 倾诉, its words [from, to): set
// upright, or leaning, larger when it is a short end of a line.
type tiltPart struct {
	from, to   int
	lean, tail bool
}

// tiltParts breaks l into the parts 倾诉 sets it in: from one to four,
// more the longer it is, splitting it where its words break nearest an
// even share of its characters, and one part in about three leaning.
// fits says whether the widest of some parts is as wide as can show:
// while it is not, the line breaks into more, up to four.
func tiltParts(l *lyrics.Line, fits func([]tiltPart) bool) []tiltPart {
	units := stageUnits(l.Words)
	if len(units) == 0 {
		return nil
	}
	seed := float64(l.At/time.Millisecond) / 1000
	chars := wordsLength(l.Words)
	score := math.Log(float64(chars)+4) / math.Log(24) * float64(lineRandom(seed, 1)*0.6+0.7) * 0.75
	n := 4
	for i, at := range []float64{0.45, 1.05, 1.7} {
		if score < at {
			n = i + 1
			break
		}
	}
	var parts []tiltPart
	for {
		parts = splitParts(l.Words, units, min(n, len(units)))
		var lean []int
		for i := range parts {
			if lineRandom(seed, 100+float64(i)) < 0.35 {
				lean = append(lean, i)
			}
		}
		if len(lean) > 0 {
			parts[lean[int(lineRandom(seed, 200)*float32(len(lean)))]].lean = true
		}
		if n >= 4 || n >= len(units) || fits(parts) {
			break
		}
		n++
	}
	if k := len(parts); k > 1 && !parts[k-1].lean {
		last, before := wordsLength(l.Words[parts[k-1].from:parts[k-1].to]), wordsLength(l.Words[parts[k-2].from:parts[k-2].to])
		parts[k-1].tail = last <= 2 && last*2 <= before
	}
	return parts
}

// splitParts splits words into n parts at the ends of units, each break
// where the share of characters before it is nearest k/n, rather after
// punctuation than a space.
func splitParts(words []lyrics.Word, units [][2]int, n int) []tiltPart {
	total := float32(wordsLength(words))
	before := make([]float32, len(units)+1) // characters before each unit
	for i, u := range units {
		before[i+1] = before[i] + float32(wordsLength(words[u[0]:u[1]]))
	}
	parts := make([]tiltPart, 0, n)
	from := 0 // the unit the next part starts at
	for k := 1; k < n; k++ {
		at, best := -1, float32(0)
		for cut := from + 1; cut <= len(units)-(n-k); cut++ {
			d := float32(math.Abs(float64(before[cut] - total*float32(k)/float32(n))))
			if last, _ := utf8.DecodeLastRuneInString(strings.TrimSpace(words[units[cut-1][1]-1].Text)); unicode.IsPunct(last) {
				d -= total * 0.15
			}
			if at < 0 || d < best {
				at, best = cut, d
			}
		}
		parts = append(parts, tiltPart{from: units[from][0], to: units[at-1][1]})
		from = at
	}
	return append(parts, tiltPart{from: units[from][0], to: units[len(units)-1][1]})
}

type tiltLayoutKey struct {
	at     time.Duration
	first  *lyrics.Word
	count  int
	width  float32
	family string
}

type tiltLayout struct {
	size  float32
	parts []tiltPart
}

type tiltLayoutEntry struct {
	key    tiltLayoutKey
	layout tiltLayout
}

type tiltLayoutCache struct {
	entries [stageCacheLimit]tiltLayoutEntry
	count   int
}

func (cache *tiltLayoutCache) get(l *lyrics.Line, w float32, family string) tiltLayout {
	var first *lyrics.Word
	if len(l.Words) > 0 {
		first = &l.Words[0]
	}
	key := tiltLayoutKey{at: l.At, first: first, count: len(l.Words), width: w, family: family}
	for i := 0; i < cache.count; i++ {
		if cache.entries[i].key == key {
			entry := cache.entries[i]
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.layout
		}
	}
	size := min(w*0.06875, 90)
	avail := w * 0.85
	style := func(p tiltPart) (weight int, spacing float32) {
		if p.lean {
			return 300, 0.15
		}
		return 400, 0.08
	}
	width := func(p tiltPart) float32 {
		weight, spacing := style(p)
		var b strings.Builder
		for _, word := range l.Words[p.from:p.to] {
			b.WriteString(word.Text)
		}
		text := strings.TrimSpace(b.String())
		tw := ui.ShapeText(text, mygostyle.Of(mygostyle.Font(family), mygostyle.FontSize(size), mygostyle.FontWeight(mygostyle.Weight(weight))), 0).Width
		return tw + float32(utf8.RuneCountInString(text))*size*spacing
	}
	widest := func(parts []tiltPart) float32 {
		m := float32(0)
		for _, p := range parts {
			m = max(m, width(p))
		}
		return m
	}
	var measured float32
	var measuredParts []tiltPart
	parts := tiltParts(l, func(parts []tiltPart) bool {
		measured = widest(parts)
		measuredParts = parts
		return measured <= avail
	})
	m := measured
	if len(measuredParts) != len(parts) || (len(parts) > 0 && &measuredParts[0] != &parts[0]) {
		m = widest(parts)
	}
	if m > avail {
		size *= max(0.5, avail/m)
	}
	layout := tiltLayout{size: size, parts: parts}
	copy(cache.entries[1:], cache.entries[:stageCacheLimit-1])
	cache.entries[0] = tiltLayoutEntry{key: key, layout: layout}
	cache.count = min(cache.count+1, stageCacheLimit)
	return layout
}

// tiltLine shows l on 倾诉 as it is at pos, its parts one under another in
// the middle of the stage, w wide: each rises in as it is due, its
// characters fading in one after another, swelling as each is sung and
// staying a little larger. The leaning part is lighter, spaced wider, in
// the accent, its characters up and down by turns. The whole line is at
// opacity fade, rising a little as it goes; with sparks, each word throws
// them as it is sung.
func tiltLine(cache *tiltLayoutCache, l *lyrics.Line, pos func() time.Duration, w float32, fade func() float32,
	accent mygostyle.Color, sparks bool, family string) {
	layout := cache.get(l, w, family)
	group := ui.Column().Key(l.At).Style(fullPlaybackLayer(), mygostyle.Align(mygostyle.Center),
		mygostyle.Justify(mygostyle.Center), mygostyle.Gap(14)).PassThrough(true)
	if fade != nil {
		group.Style(ui.LiveOpacity(fade), mygostyle.Y(func() float32 { return -12 * (1 - fade()) }))
	}
	group.Children(func() {
		for i, part := range layout.parts {
			tiltPartView(l.Words[part.from:part.to], part, pos, layout.size, accent, sparks, i == len(layout.parts)-1, family)
		}
	})
}

func tiltPartView(words []lyrics.Word, part tiltPart, pos func() time.Duration, size float32,
	accent mygostyle.Color, sparks, last bool, family string) {
	ease := func(t float32) float32 { t = clamp01(t); return 1 - (1-t)*(1-t) }
	since := func() float32 { return float32((pos() - (words[0].Start - tiltLead)).Seconds()) }
	weight, spacing, gap, color, pulse := 400, float32(0.08), float32(0.25), white, float32(0.15)
	inTime, rise, scale, stagger := float32(0.55), float32(20), float32(1), float32(0.04)
	if part.lean {
		weight, spacing, gap, color, pulse = 300, 0.15, 0.35, accent, 0.18
		inTime, rise, scale, stagger = 0.6, 24, 0.92, 0.05
	} else if part.tail {
		size *= 1.18
	}
	in := ui.NewMemo(func() float32 { return ease(since() / inTime) })
	row := ui.Row().Style(mygostyle.Align(mygostyle.Center), ui.LiveOpacity(in.Get),
		mygostyle.Y(func() float32 { return rise * (1 - in.Get()) }),
		mygostyle.Scale(func() float32 { return lerp(scale, 1, in.Get()) }))
	row.Children(func() {
		k := 0
		for wi, word := range words {
			text := strings.TrimRightFunc(word.Text, unicode.IsSpace)
			n := utf8.RuneCountInString(text)
			each := (word.End - word.Start) / time.Duration(max(n, 1))
			i := 0
			for _, r := range text {
				if unicode.IsSpace(r) {
					ui.Box().Key([2]int{wi, i}).Style(mygostyle.Width(size * gap))
					i++
					continue
				}
				start := word.Start + time.Duration(i)*each
				duration := float32(min(max(each.Seconds(), 0.2), 0.9))
				step := func() float32 { return float32((pos() - start).Seconds()) }
				index := float32(k)
				shown := func() float32 { return ease((since() - index*stagger) / 0.5) }
				ch := ui.Text(string(r)).Key([2]int{wi, i}).Style(mygostyle.Font(family), mygostyle.FontSize(size),
					mygostyle.FontWeight(mygostyle.Weight(weight)), mygostyle.NoWrap(true), mygostyle.TextColor(color),
					mygostyle.MarginEnd(size*spacing), ui.LiveOpacity(shown), mygostyle.Scale(func() float32 {
						t := step()
						swell := float32(0)
						switch {
						case t < 0:
						case t <= duration:
							swell = float32(math.Sin(float64(t / duration * math.Pi)))
						default:
							swell = 0.25 * clamp01((t-duration)/(duration*1.2))
						}
						return 1 + swell*pulse
					}))
				if part.lean {
					direction := float32(1)
					if k%2 == 0 {
						direction = -1
					}
					ch.Style(mygostyle.Italic(true), mygostyle.LineHeight(1.25),
						mygostyle.Y(func() float32 { return direction * size / 6 * (2 - shown()) }))
				} else {
					ch.Style(mygostyle.LineHeight(1.35))
				}
				if sparks && i == 0 {
					stageSparks(ch, step, float64(word.Start/time.Millisecond), last && wi == len(words)-1, accent)
				}
				i++
				k++
			}
			if text != word.Text && wi < len(words)-1 {
				ui.Box().Key([2]int{wi, -1}).Style(mygostyle.Width(size * gap))
			}
		}
	})
}
