package app

import (
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

// The taskbar has its own compact layout, but reads the same playback timeline
// and real word times as the floating lyrics. It never owns a playback clock.
func (d *taskbarLyrics) observeView() {
	d.viewRevision.signal().Get()
	d.a.viewRevision()
}

func (d *taskbarLyrics) view() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	ui.Show(func() bool {
		d.observeView()
		return d.a.settings.TaskbarLyrics && d.visible && d.a.pl.Current() != nil
	}, func() {
		ui.Show(func() bool {
			d.observeView()
			return d.coverWin == nil && d.coverURL() != ""
		}, func() { d.cover(true) })
		d.lyricCanvas(c)
	})
}

func (d *taskbarLyrics) lyricCanvas(c *ui.Context) {
	var state desktopLyricViewState
	var cache externalLyricLayoutCache
	var current, previous taskbarLyricLayout
	var available, inset, offset float32
	var rightAligned, dark bool
	canvas := ui.Box().Key("taskbar-lyrics").Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			viewport := ui.Rect{X: r.X + inset, Y: r.Y, W: available, H: r.H}
			if rightAligned {
				viewport.X = r.X + taskbarLyricsCoverInset
			}
			// Move both lines as a block, clipping them clear of the cover.
			if offset > 0 {
				previous.draw(p, viewport, dark, offset-r.H, rightAligned)
			}
			current.draw(p, viewport, dark, offset, rightAligned)
		})
	watchExternalLyrics(c, d.observeView, func() time.Duration {
		track := d.a.pl.Current()
		if track == nil {
			current, previous = taskbarLyricLayout{}, taskbarLyricLayout{}
			canvas.Repaint()
			return 0
		}
		now, position, playing := c.Now(), d.a.pl.Position(), d.a.pl.Playing()
		content := d.content(position)
		state.step(track.ID, track.MID, d.revision, content, position, now, playing, c.Preferences().ReduceMotion || !playing)
		var next time.Duration
		if playing {
			next = desktopLyricWake(content, position)
		}
		current, previous, offset = taskbarLyricLayout{}, taskbarLyricLayout{}, 0
		canvas.Repaint()
		if content.text == "" || content.index < 0 && !d.a.pl.Instrumental() {
			return next
		}
		size := c.Size().Peek()
		rightAligned, dark = d.placement.rightAligned, d.dark
		inset = taskbarLyricsCoverInset
		if d.coverURL() != "" {
			inset += taskbarInlineCoverSize(size.Height) + taskbarLyricsCoverGap
		}
		available = max(1, size.Width-inset-6)
		family := d.a.settings.LyricsFont
		if family == "" {
			family = c.Theme().Font
		}
		reveal := state.rowReveal(now, content.activeRow, content.secondaryLine.Timed)
		current = cache.taskbarLayout(content, position, dark, size.Height, reveal, family)
		if !state.changed.IsZero() {
			progress := min(1, float32(max(0, now.Sub(state.changed)))/float32(desktopLyricsFade))
			offset = size.Height * (1 - progress) * (1 - progress) * (1 - progress)
			previous = cache.taskbarLayout(state.previous, position, dark, size.Height, 1, family)
		}
		activeLine, activeWidth := content.line, current.width
		if content.activeRow == 1 {
			activeLine, activeWidth = content.secondaryLine, current.secondaryWidth
		} else if !current.preview {
			activeWidth = max(activeWidth, current.secondaryWidth)
		}
		// LRC has no word times. Keep an overflowing line moving only while it plays.
		if playing && activeWidth > available && !activeLine.Timed && activeLine.End > position && position >= activeLine.At {
			delay := min(40*time.Millisecond, activeLine.End-position)
			if next <= 0 || delay < next {
				next = delay
			}
		}
		return state.nextFrame(now, next)
	})
}

func taskbarInlineCoverSize(height float32) float32 { return min(34, max(1, height-4)) }

func (d *taskbarLyrics) coverURL() string {
	if tr := d.a.pl.Current(); tr != nil && d.a.settings.showTaskbarLyricsCover() {
		return tr.Album.PicURL
	}
	return ""
}

func (d *taskbarLyrics) coverView() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	ui.Show(func() bool {
		d.observeView()
		return d.a.settings.TaskbarLyrics && d.visible && d.coverURL() != ""
	}, func() { d.cover(false) })
}

var taskbarControlsIcon = strokeIcon(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 9h18M8 13h7M8 16h3"/><circle cx="16.5" cy="16" r="1.5"/>`)

// A pending new cover shows its placeholder. The same controls target remains
// mounted while the image loads or the cover palette changes.
func (d *taskbarLyrics) cover(inline bool) {
	c := ui.Current()
	size := func() float32 {
		v := c.Size().Get()
		if inline {
			return taskbarInlineCoverSize(v.Height)
		}
		return min(v.Width, v.Height)
	}
	radius := func() float32 { return min(6, size()/2) }
	dark := func() bool { d.observeView(); return d.dark }
	hovered, pressed := ui.NewSignal(false), ui.NewSignal(false)
	cover := ui.ButtonBase().Key("taskbar-cover").Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius),
		s.Background(func() s.Color { return radixGray(dark(), 3) }), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer)).Label("歌曲控制").OnClick(d.toggleControls).OnHover(hovered.Set).OnPress(pressed.Set)
	if inline {
		cover.Style(s.Position(s.Absolute), s.Top(func() float32 { return (c.Size().Get().Height - size()) / 2 }),
			s.Width(size), s.Height(size), s.Dynamic(func() s.Attr {
				d.observeView()
				if d.placement.rightAligned {
					return s.Right(taskbarLyricsCoverInset)
				}
				return s.Left(taskbarLyricsCoverInset)
			}))
	}
	active := ui.AnimateTo(func() float32 {
		d.observeView()
		if hovered.Get() || cover.FocusVisible() || d.controlsOpen {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 120 * time.Millisecond})
	cover.Children(func() {
		art := ui.NewMemo(func() *ui.Bitmap {
			d.observeView()
			d.a.artRevision()
			return bitmap(d.a.art.get(qqmusic.Sized(d.coverURL(), 96), artCover))
		})
		ui.Show(func() bool { return art.Get() != nil }, func() {
			ui.Image(func() ui.ImageSource { return art.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius))
		}, func() {
			noteSize := func() float32 { return size() * 0.4 }
			ui.Icon(iconNote).Style(s.Width(noteSize), s.Height(noteSize), s.TextColor(func() s.Color { return radixGray(dark(), 9) }))
		})
		ui.Box().Key("control-overlay").Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius),
			s.Background(func() s.Color {
				if pressed.Get() {
					return radixBlack(9)
				}
				return radixBlack(7)
			}), s.Opacity(active.Get), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			iconSize := func() float32 { return size() * 0.55 }
			ui.Icon(taskbarControlsIcon).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(radixWhite(12)))
		})
	})
}

func (d *taskbarLyrics) content(position time.Duration) desktopLyricContent {
	if d.a.pl.Current() == nil {
		return desktopLyricContent{index: -1}
	}
	lines, loaded := d.a.pl.Lyrics()
	if loaded && d.a.pl.Instrumental() {
		return desktopLyricContent{index: -1, text: "纯音乐，请欣赏"}
	}
	return lyricAt(lines, loaded, position, true, d.translationPolicy.get(lines, taskbarLyricsTranslation))
}

// Han lyrics without a translation use current/next even when they contain none
// of the simplified forms recognized by the desktop's conservative policy.
// Preserve distinct translations and Japanese/Korean originals; credits do not
// establish the language of the sung text.
func taskbarLyricsTranslation(lines []lyrics.Line) bool {
	if !desktopLyricsTranslation(lines) {
		return false
	}
	han := false
	for _, line := range lines {
		if lyrics.IsCredit(line.Text) {
			continue
		}
		if text := desktopLyricComparable(line.Translation); text != "" && text != desktopLyricComparable(line.Text) {
			return true
		}
		for _, r := range line.Text {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				return true
			}
			han = han || unicode.Is(unicode.Han, r)
		}
	}
	return !han
}

type taskbarLyricLayout struct {
	text, outline, secondary, secondaryOutline    *ui.TextLayout
	width, secondaryWidth, height, originalHeight float32
	progressX, progress                           float32
	secondaryProgressX, secondaryProgress         float32
	secondaryAlpha                                float32
	preview                                       bool
	activeRow                                     int
	words, secondaryWords                         *lyricWordGeometry
	wordColors, secondaryWordColors               []s.Color
}

func (cache *externalLyricLayoutCache) taskbarLayoutDefault(content desktopLyricContent, position time.Duration, dark bool, height float32) taskbarLyricLayout {
	return cache.taskbarLayout(content, position, dark, height, 1, "")
}

func (cache *externalLyricLayoutCache) taskbarLayout(content desktopLyricContent, position time.Duration, dark bool, height float32, rowReveal float32, family string) taskbarLyricLayout {
	if content.text == "" {
		return taskbarLyricLayout{}
	}
	layout := cache.fittedTaskbarLayout(content, height, family)
	layout.activeRow = content.activeRow
	color := radixGray(dark, 12)
	if layout.words != nil {
		layout.wordColors = make([]s.Color, len(content.line.Words))
		if content.activeRow == 1 {
			for i := range content.line.Words {
				layout.wordColors[i] = color.Alpha(desktopLyricsSungAlpha)
			}
			layout.progress = 1
			layout.progressX = layout.width
		} else {
			for i, word := range content.line.Words {
				brightness := desktopLyricsRestAlpha + (desktopLyricsSungAlpha-desktopLyricsRestAlpha)*word.Progress(position)
				layout.wordColors[i] = color.Alpha(brightness)
			}
			for i, word := range content.line.Words {
				if position < word.Start {
					break
				}
				left, right := layout.words.left[i], layout.words.right[i]
				layout.progressX = left + (right-left)*word.Progress(position)
			}
			if layout.width > 0 {
				layout.progress = min(1, max(0, layout.progressX/layout.width))
			}
		}
	} else if content.activeRow == 1 {
		layout.progress = 1
		layout.progressX = layout.width
	} else if content.line.End > content.line.At {
		layout.progress = min(1, max(0, float32(position-content.line.At)/float32(content.line.End-content.line.At)))
		layout.progressX = layout.width * layout.progress
	}
	if layout.preview && layout.secondary != nil {
		if layout.secondaryWords != nil {
			layout.secondaryWordColors = make([]s.Color, len(content.secondaryLine.Words))
			if content.activeRow == 1 {
				for i, word := range content.secondaryLine.Words {
					brightness := desktopLyricsRestAlpha + (desktopLyricsSungAlpha-desktopLyricsRestAlpha)*word.Progress(position)
					layout.secondaryWordColors[i] = color.Alpha(brightness)
				}
				for i, word := range content.secondaryLine.Words {
					if position < word.Start {
						break
					}
					left, right := layout.secondaryWords.left[i], layout.secondaryWords.right[i]
					layout.secondaryProgressX = left + (right-left)*word.Progress(position)
				}
				if layout.secondaryWidth > 0 {
					layout.secondaryProgress = min(1, max(0, layout.secondaryProgressX/layout.secondaryWidth))
				}
			} else {
				for i := range content.secondaryLine.Words {
					layout.secondaryWordColors[i] = color.Alpha(desktopLyricsRestAlpha)
				}
			}
		} else if content.activeRow == 1 {
			layout.secondaryAlpha = desktopLyricsRestAlpha + (desktopLyricsSungAlpha-desktopLyricsRestAlpha)*rowReveal
			if content.secondaryLine.End > content.secondaryLine.At {
				layout.secondaryProgress = min(1, max(0, float32(position-content.secondaryLine.At)/float32(content.secondaryLine.End-content.secondaryLine.At)))
				layout.secondaryProgressX = layout.secondaryWidth * layout.secondaryProgress
			}
		} else {
			layout.secondaryAlpha = desktopLyricsRestAlpha
		}
	}
	return layout
}

var taskbarLyricLineReplacer = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")

func taskbarLyricSingleLine(text string) string { return taskbarLyricLineReplacer.Replace(text) }

// Keep the sung word visible and leave short sentences left aligned. The clamp is
// shared by the original and translation so seeking never leaves stale scroll.
func taskbarLyricOffset(width, available, progressX float32) float32 {
	if width <= available {
		return 0
	}
	return -min(width-available, max(0, progressX-available*0.55))
}

// Right-aligned taskbars flush short lines to the right edge beside the cover,
// while overflowing sentences still follow reading order left-to-right so the
// sung word stays inside the viewport.
func taskbarLyricDrawX(x, available, width, progressX float32, rightAligned bool) float32 {
	if width <= available {
		if rightAligned {
			return x + available - width
		}
		return x
	}
	return x + taskbarLyricOffset(width, available, progressX)
}

var taskbarLyricOutlineOffsets = [4]ui.Point{{X: -0.5}, {X: 0.5}, {Y: -0.5}, {Y: 0.5}}

func (layout taskbarLyricLayout) draw(p *ui.Painter, r ui.Rect, dark bool, offsetY float32, rightAligned bool) {
	if layout.text == nil {
		return
	}
	y := r.Y + (r.H-layout.height)/2 + offsetY
	x := taskbarLyricDrawX(r.X, r.W, layout.width, layout.progressX, rightAligned)
	outline := radixGray(dark, 1).Alpha(0.8)
	p.Clip(r, 0, func() {
		// A fine contrasting edge remains legible on translucent taskbars.
		for _, offset := range taskbarLyricOutlineOffsets {
			p.Text(layout.outline, x+offset.X, y+offset.Y, outline)
		}
		if layout.words == nil {
			p.Text(layout.text, x, y, radixGray(dark, 12))
		} else {
			layout.words.draw(p, x, y, radixGray(dark, 12), layout.wordColors)
		}
		if layout.secondary != nil {
			w, progressX := layout.secondaryWidth, layout.secondaryWidth*layout.progress
			color := radixGray(dark, 12)
			if layout.preview {
				progressX = layout.secondaryProgressX
				alpha := layout.secondaryAlpha
				if alpha <= 0 {
					alpha = desktopLyricsRestAlpha
				}
				color = color.Alpha(alpha)
			}
			x = taskbarLyricDrawX(r.X, r.W, w, progressX, rightAligned)
			y += layout.originalHeight + 1
			for _, offset := range taskbarLyricOutlineOffsets {
				p.Text(layout.secondaryOutline, x+offset.X, y+offset.Y, outline)
			}
			if layout.secondaryWords == nil {
				p.Text(layout.secondary, x, y, color)
			} else {
				layout.secondaryWords.draw(p, x, y, color, layout.secondaryWordColors)
			}
		}
	})
}
