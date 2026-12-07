package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

var (
	notchLyricRest = white.Alpha(0.42)
	notchLyricSung = white.Alpha(0.96)
	notchLyricGold = radixAmber(true, 9)
)

// lyric shares the player's real word times and retained text between the
// compact and expanded notch. Plain LRC remains line-timed, never estimated.
func (n *notch) lyric(tr *qqmusic.Track, align s.Alignment) ui.Element {
	c := ui.Current()
	pl := n.a.pl
	type lyricFrame struct {
		text   string
		layout notchLyricLayout
	}
	var cache externalLyricLayoutCache
	frame := ui.NewSignalFunc(lyricFrame{}, nil)
	watchExternalLyrics(c, n.observeView, func() time.Duration {
		position := pl.Position()
		lines, loaded := pl.Lyrics()
		content := lyricAt(lines, loaded, position, false, false)
		if content.text == "" && content.index < 0 && tr != nil {
			content.text = tr.Name
		}
		v := lyricFrame{text: content.text}
		if content.line.Timed && len(content.line.Words) != 0 {
			v.layout = cache.notchLayout(content.line, position, c.Theme().Font)
		}
		frame.Set(v)
		if pl.Playing() && !pl.Loading() {
			return desktopLyricWake(content, position)
		}
		return 0
	})
	return ui.Box().Style(s.MinWidth(0)).Children(func() {
		text := func() string { return frame.Get().text }
		ui.Show(func() bool { return frame.Get().layout.words != nil }, func() {
			var layout notchLyricLayout
			node := ui.Box().Style(s.Width(s.Fill), s.Height(func() float32 { return frame.Get().layout.height })).
				Role(ui.RoleText).Label(text).Draw(func(p *ui.Painter, r ui.Rect) { layout.draw(p, r, align) })
			ui.Effect(func() { layout = frame.Get().layout; node.Repaint() })
		}, func() {
			ui.Text(text).Style(s.Width(s.Fill), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(800),
				s.LetterSpacing(-0.4), s.TextColor(white.Alpha(0.68)), s.TextAlign(align), s.SingleLine(true))
		})
	})
}

type notchLyricLayout struct {
	words                    *lyricWordGeometry
	colors                   []s.Color
	fills                    []ui.Rect
	width, height, progressX float32
}

func (cache *externalLyricLayoutCache) notchLayout(line lyrics.Line, position time.Duration, family string) notchLyricLayout {
	font := lyricFont{Family: family, Size: 12.5, Weight: 800}
	words := cache.retainedWords(line.Words, font, ui.TextShape{}, true, -0.4)
	layout := notchLyricLayout{words: words, colors: make([]s.Color, len(line.Words))}
	layout.width, layout.height = words.layout.Width, words.layout.Height
	for i, word := range line.Words {
		layout.colors[i] = notchLyricRest
		if position >= word.End {
			layout.colors[i] = notchLyricSung
		}
		if position < word.Start {
			continue
		}
		left, right := words.left[i], words.right[i]
		progress := word.Progress(position)
		edge := left + (right-left)*progress
		layout.progressX = edge
		if position < word.End && progress > 0 {
			// Carets may run right to left. Clip the fill in that direction
			// while preserving the sentence's original shaping and spacing.
			layout.fills = append(layout.fills, ui.Rect{
				X: min(left, edge), W: max(left, edge) - min(left, edge), H: layout.height,
			})
		}
	}
	return layout
}

func (layout notchLyricLayout) offset(available float32, align s.Alignment) float32 {
	if layout.width > available {
		// Follow the sung word through long lines, including paused seeks.
		return taskbarLyricOffset(layout.width, available, layout.progressX)
	}
	if align == s.Center {
		return (available - layout.width) / 2
	}
	return 0
}

func (layout notchLyricLayout) draw(p *ui.Painter, r ui.Rect, align s.Alignment) {
	if layout.words == nil {
		return
	}
	x := r.X + layout.offset(r.W, align)
	y := r.Y + (r.H-layout.height)/2
	p.Clip(r, 0, func() {
		layout.words.draw(p, x, y, white, layout.colors)
		for _, fill := range layout.fills {
			fill.X, fill.Y = fill.X+x, y
			p.Clip(fill, 0, func() { p.Text(layout.words.layout, x, y, notchLyricGold) })
		}
	})
}
