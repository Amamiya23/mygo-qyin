package app

import (
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
)

const desktopLyricsToolbarHeight float32 = 44
const desktopLyricsFade = 240 * time.Millisecond
const desktopLyricsRowFade = 160 * time.Millisecond
const desktopLyricsRestAlpha float32 = 0.478
const desktopLyricsSungAlpha float32 = 0.95

// desktopLyricContent is a snapshot of the player's timeline, never a second clock.
type desktopLyricContent struct {
	line              lyrics.Line
	secondaryLine     lyrics.Line
	preview           string
	index             int
	activeRow         int
	text, translation string
	next              time.Duration
}

func (c desktopLyricContent) pairStart() int {
	if c.index < 0 {
		return c.index
	}
	return c.index - c.activeRow
}

// desktopLyricAt keeps the current line through instrumental gaps until its successor starts.
func desktopLyricAt(lines []lyrics.Line, loaded bool, position time.Duration, doubleLine bool) desktopLyricContent {
	return lyricAt(lines, loaded, position, doubleLine, desktopLyricsTranslation(lines))
}

func lyricAt(lines []lyrics.Line, loaded bool, position time.Duration, doubleLine, translation bool) desktopLyricContent {
	out := desktopLyricContent{index: -1}
	if !loaded {
		out.text = "歌词加载中…"
		return out
	}
	if len(lines) == 0 {
		out.text = "暂无歌词"
		return out
	}
	index := lyrics.Index(lines, position)
	if index+1 < len(lines) {
		out.next = lines[index+1].At - position
	}
	if index < 0 {
		return out
	}
	line := lines[index]
	out.index = index
	if translation {
		out.line, out.text, out.translation = line, line.Text, line.Translation
	} else if doubleLine {
		firstSung := 0
		for firstSung < len(lines) && lyrics.IsCredit(lines[firstSung].Text) {
			firstSung++
		}
		if index < firstSung {
			out.line, out.text = line, line.Text
			if index+1 < firstSung {
				out.secondaryLine = lines[index+1]
				out.preview = lines[index+1].Text
			}
		} else {
			offset := index - firstSung
			base := firstSung + offset - offset%2
			out.line, out.activeRow, out.text = lines[base], offset%2, lines[base].Text
			if base+1 < len(lines) {
				out.secondaryLine = lines[base+1]
				out.preview = lines[base+1].Text
			}
		}
	} else {
		out.line, out.text = line, line.Text
	}
	if out.translation != "" && desktopLyricComparable(out.translation) == desktopLyricComparable(out.text) {
		out.translation = ""
	}
	return out
}

func desktopLyricComparable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

// Track language is not available in QQ's current model. Kana or Hangul anywhere
// in the lyrics keeps translations, even for a Han-only line. The small set below
// contains common simplified Chinese forms absent from Japanese shinjitai; Han
// alone (including traditional Chinese) remains unknown and keeps distinct text.
func desktopLyricsTranslation(lines []lyrics.Line) bool {
	chinese := false
	for _, line := range lines {
		for _, r := range line.Text {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				return true
			}
			if strings.ContainsRune("们这说吗别该爱谢为对妈亲谁让", r) {
				chinese = true
			}
		}
	}
	return !chinese
}

// desktopLyricWake waits through genuine word gaps instead of keeping a 25 Hz loop.
func desktopLyricWake(content desktopLyricContent, position time.Duration) time.Duration {
	next := content.next
	active := content.line
	if content.activeRow == 1 {
		active = content.secondaryLine
	}
	if content.index < 0 || !active.Timed {
		return next
	}
	for _, word := range active.Words {
		delay := time.Duration(0)
		if position < word.Start {
			delay = word.Start - position
		} else if position < word.End {
			delay = min(40*time.Millisecond, word.End-position)
		}
		if delay > 0 && (next == 0 || delay < next) {
			next = delay
		}
	}
	return next
}

type desktopLyricViewState struct {
	track               int64
	mid                 string
	revision            uint64
	current, previous   desktopLyricContent
	changed, rowChanged time.Time
	seen                time.Time
	position            time.Duration
	initialized         bool
}

type desktopLyricBlend struct {
	currentAlpha, previousAlpha float32
	currentY, previousY         float32
}

// Clear the outgoing sentence before revealing the new one, avoiding the
// illegible double image of two outlined sentences crossfading in place.
func (s *desktopLyricViewState) blend(now time.Time) desktopLyricBlend {
	if s.changed.IsZero() {
		return desktopLyricBlend{currentAlpha: 1}
	}
	elapsed := max(0, now.Sub(s.changed))
	if elapsed >= desktopLyricsFade {
		return desktopLyricBlend{currentAlpha: 1}
	}
	exit := time.Duration(0)
	out := float32(0)
	if s.previous.text != "" {
		exit = 60 * time.Millisecond
		p := min(1, float32(elapsed)/float32(exit))
		out = 1 - p*p
	}
	p := max(0, float32(elapsed-exit)/float32(desktopLyricsFade-exit))
	in := 1 - (1-p)*(1-p)*(1-p)
	return desktopLyricBlend{currentAlpha: in, previousAlpha: out,
		currentY: 4 * (1 - in), previousY: -2 * (1 - out)}
}

func (s *desktopLyricViewState) rowReveal(now time.Time, activeRow int, timed bool) float32 {
	if activeRow == 0 || timed || s.rowChanged.IsZero() {
		return 1
	}
	elapsed := max(0, now.Sub(s.rowChanged))
	if elapsed >= desktopLyricsRowFade {
		return 1
	}
	p := float32(elapsed) / float32(desktopLyricsRowFade)
	return 1 - (1-p)*(1-p)
}

func (s *desktopLyricViewState) step(track int64, mid string, revision uint64, content desktopLyricContent, position time.Duration, now time.Time, playing, reduced bool) {
	changed := !s.initialized || s.track != track || s.mid != mid || s.revision != revision
	jump := position < s.position
	if s.initialized && !changed && playing {
		drift := (position - s.position) - now.Sub(s.seen)
		jump = jump || drift > 500*time.Millisecond || drift < -500*time.Millisecond
	} else if s.initialized && position != s.position {
		jump = true
	}
	different := content.pairStart() != s.current.pairStart() || content.text != s.current.text || content.translation != s.current.translation || content.preview != s.current.preview
	rowSwitched := !different && content.activeRow != s.current.activeRow
	if changed || jump || reduced {
		s.previous, s.changed, s.rowChanged = desktopLyricContent{}, time.Time{}, time.Time{}
	} else if different {
		s.previous, s.changed, s.rowChanged = s.current, now, time.Time{}
	} else if rowSwitched {
		s.rowChanged = now
	}
	if !s.changed.IsZero() && now.Sub(s.changed) >= desktopLyricsFade {
		s.previous, s.changed = desktopLyricContent{}, time.Time{}
	}
	if !s.rowChanged.IsZero() && now.Sub(s.rowChanged) >= desktopLyricsRowFade {
		s.rowChanged = time.Time{}
	}
	s.track, s.mid, s.current, s.position, s.seen, s.initialized = track, mid, content, position, now, true
	s.revision = revision
}

func (s *desktopLyricViewState) nextFrame(now time.Time, next time.Duration) time.Duration {
	for _, delay := range []time.Duration{
		desktopLyricsFade - now.Sub(s.changed),
		desktopLyricsRowFade - now.Sub(s.rowChanged),
	} {
		if delay > 0 {
			delay = min(time.Second/60, delay)
			if next <= 0 || delay < next {
				next = delay
			}
		}
	}
	return next
}

type externalLyricsRevision struct{ value *ui.Signal[uint64] }

func (rev *externalLyricsRevision) signal() *ui.Signal[uint64] {
	if rev.value == nil {
		rev.value = ui.NewSignal(uint64(0))
	}
	return rev.value
}

func (rev *externalLyricsRevision) refresh() {
	if rev.value != nil {
		rev.value.Set(rev.value.Peek() + 1)
	}
}

// Follow lyric boundaries and word advances without requesting idle frames.
// Replacing the playback snapshot cancels the old clock wakeup.
func watchExternalLyrics(c *ui.Context, observe func(), render func() time.Duration) {
	var stop func()
	var update func()
	update = func() {
		if stop != nil {
			stop()
			stop = nil
		}
		if next := render(); next > 0 && !c.WindowHidden().Peek() {
			stop = c.After(next, update)
		}
	}
	ui.WatchFunc(func() struct{} {
		observe()
		c.Size().Get()
		c.WindowHidden().Get()
		c.Preferences()
		c.Theme()
		return struct{}{}
	}, func(_, _ struct{}) { update() }, nil)
	ui.OnCleanup(func() {
		if stop != nil {
			stop()
		}
	})
}

type desktopLyricPresentation struct {
	content           string
	current, previous desktopLyricLayouts
	blend             desktopLyricBlend
}

func (d *desktopLyrics) observeView() {
	d.viewRevision.signal().Get()
	d.a.viewRevision()
}

func (d *desktopLyrics) view() {
	c := ui.Current()
	c.Root().Style(style.Background(style.Transparent))
	ui.Show(func() bool {
		d.observeView()
		return d.a.settings.DesktopLyrics
	}, func() {
		d.lyricPanel(c)
	})
}

func (d *desktopLyrics) lyricPanel(c *ui.Context) {
	var state desktopLyricViewState
	var cache externalLyricLayoutCache
	presentation := ui.NewSignalFunc(desktopLyricPresentation{}, nil)
	hovered := ui.NewSignal(false)
	unlocked := func() bool {
		d.observeView()
		return !d.a.settings.DesktopLyricsLocked
	}
	showTools := func() bool { return unlocked() && hovered.Get() }
	root := ui.Box().Key("desktop-lyrics").Style(style.Width(style.Fill), style.Height(style.Fill), style.TextColor(radixWhite(12)),
		style.Dynamic(func() style.Attr {
			if showTools() {
				return style.Of(style.Background(radixBlack(4)), style.Radius(16), style.BorderWidth(1), style.BorderColor(radixWhite(2)))
			}
			return style.Attr{}
		})).DragWindow().OnHover(hovered.Set)
	root.Children(func() {
		ui.Box().Key("toolbar-space").Style(style.Position(style.Absolute), style.Top(4), style.Left(16), style.Right(16), style.Height(36)).Children(func() {
			ui.Show(showTools, d.toolbar)
		})
		// Anchor drawing to the committed viewport while the native window
		// catches up to a different text block height.
		ui.Box().Key("lyric-body").Style(style.Position(style.Absolute), style.Top(desktopLyricsToolbarHeight),
			style.Left(24), style.Right(24), style.Bottom(28), style.Dynamic(func() style.Attr {
				if unlocked() {
					return style.Cursor(style.CursorGrab)
				}
				return style.Attr{}
			})).Label(func() string { return presentation.Get().content }).Children(func() {
			desktopLyricLayer("previous", func() (desktopLyricLayouts, float32, float32) {
				v := presentation.Get()
				return v.previous, v.blend.previousAlpha, v.blend.previousY
			})
			desktopLyricLayer("current", func() (desktopLyricLayouts, float32, float32) {
				v := presentation.Get()
				return v.current, v.blend.currentAlpha, v.blend.currentY
			})
		})
		ui.Show(unlocked, func() { d.widthGrips(showTools) })
	})
	watchExternalLyrics(c, d.observeView, func() time.Duration {
		var track int64
		var mid string
		content := desktopLyricContent{index: -1}
		now, position := c.Now(), d.a.pl.Position()
		if tr := d.a.pl.Current(); tr != nil {
			track, mid = tr.ID, tr.MID
			lines, loaded := d.a.pl.Lyrics()
			content = lyricAt(lines, loaded, position, d.a.settings.DesktopLyricsDoubleLine, d.translationPolicy.get(lines, desktopLyricsTranslation))
		}
		playing := d.a.pl.Playing()
		state.step(track, mid, d.revision, content, position, now, playing, c.Preferences().ReduceMotion)
		width := max(c.Size().Peek().Width-48, 1)
		size, color := d.fontSize(), d.a.settings.desktopLyricsColor()
		family := d.a.settings.LyricsFont
		if family == "" {
			family = c.Theme().Font
		}
		reveal := state.rowReveal(now, content.activeRow, content.secondaryLine.Timed)
		current := cache.desktopLayouts(content, position, size, width, color, reveal, family)
		previous := cache.desktopLayouts(state.previous, position, size, width, color, 1, family)
		d.fitHeight(float64(desktopLyricsToolbarHeight + max(current.height, previous.height) + 28))
		presentation.Set(desktopLyricPresentation{content.text, current, previous, state.blend(now)})
		var next time.Duration
		if playing {
			next = desktopLyricWake(content, position)
		}
		return state.nextFrame(now, next)
	})
}

func desktopLyricLayer(key string, snapshot func() (desktopLyricLayouts, float32, float32)) {
	var layout desktopLyricLayouts
	var offset float32
	layer := ui.Box().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(func() float32 {
		layout, alpha, _ := snapshot()
		return alpha * layout.opacity
	})).Draw(func(p *ui.Painter, r ui.Rect) {
		r.Y += r.H - layout.height + offset
		layout.draw(p, r, 1)
	})
	ui.Effect(func() {
		layout, _, offset = snapshot()
		layer.Repaint()
	})
}

func drawDesktopLyricLayers(current, previous desktopLyricLayouts, height float32, blend desktopLyricBlend) {
	ui.Box().Style(style.Width(style.Fill), style.Height(height)).Children(func() {
		// Static presentation used by the frame probes.
		layer := func(key string, layout desktopLyricLayouts, alpha, offset float32) {
			ui.Box().Key(key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(alpha*layout.opacity)).
				Draw(func(p *ui.Painter, r ui.Rect) {
					r.Y += r.H - layout.height + offset
					layout.draw(p, r, 1)
				})
		}
		layer("previous", previous, blend.previousAlpha, blend.previousY)
		layer("current", current, blend.currentAlpha, blend.currentY)
	})
}

var desktopLyricsLockIcon = strokeIcon(`<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/>`)
var desktopLyricsMinusIcon = strokeIcon(`<path d="M5 12h14"/>`)

func (d *desktopLyrics) toolbar() {
	ui.Row().Key("toolbar").Style(style.Height(36), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Padding(1, 6), style.Gap(2), style.Align(style.Center), style.Radius(12), style.Background(radixBlack(10)), style.BorderWidth(1), style.BorderColor(radixWhite(3))).Children(func() {
			desktopLyricsButton(iconPrev, "上一首").OnClick(func() { d.a.pl.Prev(); d.a.redraw() })
			desktopLyricsButton(func() *ui.SVG {
				d.observeView()
				if d.a.pl.Playing() {
					return iconPause
				}
				return iconPlay
			}, "播放/暂停").OnClick(func() { d.a.pl.TogglePlay(); d.a.redraw() })
			desktopLyricsButton(iconNext, "下一首").OnClick(func() { d.a.pl.Next(); d.a.redraw() })
			ui.Box().Style(style.Width(1), style.Height(16), style.Background(radixWhite(4)), style.Margin(0, 5, 0, 5))
			desktopLyricsButton(desktopLyricsMinusIcon, "减小桌面歌词字号").Disabled(func() bool {
				d.observeView()
				return d.fontSize() <= 18
			}).OnClick(func() { d.setFontSize(d.fontSize() - 2) })
			desktopLyricsButton(iconPlus, "增大桌面歌词字号").Disabled(func() bool {
				d.observeView()
				return d.fontSize() >= 64
			}).OnClick(func() { d.setFontSize(d.fontSize() + 2) })
			desktopLyricsButton(desktopLyricsLockIcon, "锁定桌面歌词").OnClick(func() { d.setLocked(true) })
			desktopLyricsButton(iconX, "关闭桌面歌词").OnClick(d.close)
		})
	})
}

func desktopLyricsButton[V ui.SVGValue](icon V, label string) ui.Element {
	return ui.ButtonBase().Style(style.Width(32), style.Height(32), style.Align(style.Center), style.Justify(style.Center),
		style.Radius(8), style.TextColor(radixWhite(12)),
		style.Hover(style.Background(radixWhite(3))), style.FocusVisible(style.Background(radixWhite(3))),
		style.Pressed(style.Background(radixWhite(4)))).
		Label(label).Tooltip(label).Children(func() { ui.Icon(icon).Style(style.Width(17), style.Height(17)) })
}

func (d *desktopLyrics) widthGrips(shown func() bool) {
	var lastX float32
	var dragging, visible bool
	grip := ui.ButtonBase().Key("width-grip").Style(style.Position(style.Absolute), style.Right(0),
		style.Top(desktopLyricsToolbarHeight), style.Bottom(8), style.Width(16), style.Cursor(style.CursorResizeEW)).
		Label("调整桌面歌词宽度").OnPointer(func(event ui.PointerEvent) {
		if event.Button != 0 {
			return
		}
		switch event.Kind {
		case ui.PointerPress:
			dragging, lastX = true, event.Window.X
		case ui.PointerMove:
			if dragging && event.Window.X != lastX {
				d.resizeWidth(float64(event.Window.X - lastX))
				lastX = event.Window.X
			}
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		if visible {
			p.Fill(ui.Rect{X: r.X + 7, Y: r.Y + r.H/2 - 12, W: 2, H: 24}, radixWhite(5), 1)
		}
	})
	ui.Effect(func() { visible = shown(); grip.Repaint() })
}

type desktopLyricLayouts struct {
	outline, text, translationOutline, translation *ui.TextLayout
	previewOutline, preview                        *ui.TextLayout
	originalHeight, height                         float32
	opacity                                        float32
	color, previewColor                            style.Color
	words, previewWords                            *lyricWordGeometry
	wordColors, previewWordColors                  []style.Color
}

func (cache *externalLyricLayoutCache) desktopLayoutsDefault(content desktopLyricContent, position time.Duration, size, width float32, color style.Color) desktopLyricLayouts {
	return cache.desktopLayouts(content, position, size, width, color, 1, "")
}

func (cache *externalLyricLayoutCache) desktopLayouts(content desktopLyricContent, position time.Duration, size, width float32, color style.Color, rowReveal float32, family string) desktopLyricLayouts {
	if content.text == "" {
		return desktopLyricLayouts{}
	}
	font := lyricFont{Family: family, Size: size, Weight: 700, LineHeight: 1.3}
	shape := ui.TextShape{Width: width, Align: style.Center}
	text := content.text
	// Rich-text spans use zero alpha to mean inherited color. Apply the
	// user's opacity to the complete layer, including its outline, instead.
	opacity := float32(color.A) / 255
	color = style.RGB(color.R, color.G, color.B)
	layout := desktopLyricLayouts{outline: cache.retainedText(text, font, shape), opacity: opacity, color: desktopLyricWordColor(color, 1)}
	if content.line.Timed && len(content.line.Words) > 0 {
		layout.words = cache.retainedWords(content.line.Words, font, shape, false, 0)
		layout.text = layout.words.layout
		layout.wordColors = make([]style.Color, len(content.line.Words))
		for i, word := range content.line.Words {
			progress := float32(1)
			if content.activeRow == 0 {
				progress = word.Progress(position)
			}
			layout.wordColors[i] = desktopLyricWordColor(color, progress)
		}
	} else {
		layout.text = layout.outline
	}
	layout.originalHeight = layout.text.Height
	layout.height = layout.originalHeight
	if content.translation != "" {
		font.Size, font.Weight = size*0.625, 500
		layout.translationOutline = cache.retainedText(content.translation, font, shape)
		layout.translation = layout.translationOutline
		layout.height += layout.translation.Height + 6
	} else if content.preview != "" {
		layout.previewOutline = cache.retainedText(content.preview, font, shape)
		if content.secondaryLine.Timed && len(content.secondaryLine.Words) > 0 {
			layout.previewWords = cache.retainedWords(content.secondaryLine.Words, font, shape, false, 0)
			layout.preview = layout.previewWords.layout
			layout.previewWordColors = make([]style.Color, len(content.secondaryLine.Words))
			for i, word := range content.secondaryLine.Words {
				progress := float32(0)
				if content.activeRow == 1 {
					progress = word.Progress(position)
				}
				layout.previewWordColors[i] = desktopLyricWordColor(color, progress)
			}
		} else {
			progress := float32(0)
			if content.activeRow == 1 {
				progress = rowReveal
			}
			layout.previewColor = desktopLyricWordColor(color, progress)
			layout.preview = layout.previewOutline
		}
		layout.height += layout.preview.Height + 6
	}
	return layout
}

var desktopLyricOutlineOffsets = func() [8]ui.Point {
	var offsets [8]ui.Point
	for i := range offsets {
		angle := float64(i) * math.Pi / 4
		offsets[i] = ui.Point{X: float32(math.Cos(angle)) * 0.8, Y: float32(math.Sin(angle)) * 0.8}
	}
	return offsets
}()

func (layout desktopLyricLayouts) draw(p *ui.Painter, r ui.Rect, alpha float32) {
	if layout.text == nil || alpha <= 0 {
		return
	}
	draw := func(outline, text *ui.TextLayout, y float32, color style.Color, words *lyricWordGeometry, colors []style.Color) {
		if text == nil {
			return
		}
		p.Text(outline, r.X, y+2, radixBlack(7).Alpha(0.5*alpha))
		stroke := radixBlack(12).Alpha(0.95 * alpha)
		for _, off := range desktopLyricOutlineOffsets {
			p.Text(outline, r.X+off.X, y+off.Y, stroke)
		}
		if words != nil {
			words.draw(p, r.X, y, color, colors)
		} else {
			p.Text(text, r.X, y, color)
		}
	}
	draw(layout.outline, layout.text, r.Y, layout.color, layout.words, layout.wordColors)
	draw(layout.translationOutline, layout.translation, r.Y+layout.originalHeight+6, radixGray(true, 12), nil, nil)
	previewColor := layout.previewColor
	if previewColor == (style.Color{}) {
		previewColor = radixWhite(12)
	}
	draw(layout.previewOutline, layout.preview, r.Y+layout.originalHeight+6, previewColor, layout.previewWords, layout.previewWordColors)
}
