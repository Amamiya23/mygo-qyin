package app

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"lilt/internal/lyrics"
)

// Keep only enough retained text for the current and outgoing lyric blocks,
// including the taskbar's initial and compact font sizes.
// Position and word brightness never enter these caches.
const lyricLayoutCacheLimit = 16

type lyricLayoutKey struct {
	text  string
	font  lyricFont
	shape ui.TextShape
}

type lyricFont struct {
	Family     string
	Size       float32
	Weight     int
	LineHeight float32
}

func (f lyricFont) attributes() s.Attr {
	return s.Of(s.Font(f.Family), s.FontSize(f.Size), s.FontWeight(s.Weight(f.Weight)), s.LineHeight(f.LineHeight))
}

type lyricLayoutEntry struct {
	key    lyricLayoutKey
	layout *ui.TextLayout
}

type lyricLayoutCache struct {
	entries [lyricLayoutCacheLimit]lyricLayoutEntry
	count   int
}

func (cache *lyricLayoutCache) get(key lyricLayoutKey) *ui.TextLayout {
	for i := 0; i < cache.count; i++ {
		if cache.entries[i].key == key {
			entry := cache.entries[i]
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.layout
		}
	}
	layout := ui.ShapeRichTextWith([]ui.Span{{Text: key.text}}, key.font.attributes(), key.shape)
	copy(cache.entries[1:], cache.entries[:lyricLayoutCacheLimit-1])
	cache.entries[0] = lyricLayoutEntry{key: key, layout: layout}
	cache.count = min(cache.count+1, lyricLayoutCacheLimit)
	return layout
}

type externalLyricLayoutCache struct {
	text   lyricLayoutCache
	words  lyricWordLayoutCache
	fitted taskbarLyricLayoutCache
}

func (cache *externalLyricLayoutCache) retainedText(text string, font lyricFont, shape ui.TextShape) *ui.TextLayout {
	return cache.text.get(lyricLayoutKey{text: text, font: font, shape: shape})
}

type lyricWordGeometry struct {
	texts       []string
	layout      *ui.TextLayout
	runeWords   []int
	left, right []float32
}

func (g *lyricWordGeometry) draw(p *ui.Painter, x, y float32, fallback s.Color, colors []s.Color) {
	p.TextColored(g.layout, x, y, fallback, func(runeIndex int) (s.Color, bool) {
		if runeIndex >= 0 && runeIndex < len(g.runeWords) {
			return colors[g.runeWords[runeIndex]], true
		}
		return s.Color{}, false
	})
}

func (g *lyricWordGeometry) matches(words []lyrics.Word) bool {
	if g == nil || len(g.texts) != len(words) {
		return false
	}
	for i, word := range words {
		if g.texts[i] != word.Text {
			return false
		}
	}
	return true
}

type lyricWordLayoutKey struct {
	font       lyricFont
	shape      ui.TextShape
	singleLine bool
	spacing    float32
}

type lyricWordLayoutEntry struct {
	key      lyricWordLayoutKey
	geometry *lyricWordGeometry
}

type lyricWordLayoutCache struct {
	entries [lyricLayoutCacheLimit]lyricWordLayoutEntry
	count   int
}

func (cache *lyricWordLayoutCache) get(words []lyrics.Word, key lyricWordLayoutKey) *lyricWordGeometry {
	for i := 0; i < cache.count; i++ {
		entry := cache.entries[i]
		if entry.key == key && entry.geometry.matches(words) {
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.geometry
		}
	}
	g := &lyricWordGeometry{texts: make([]string, len(words))}
	spans := make([]ui.Span, len(words))
	for i, word := range words {
		g.texts[i] = word.Text
		text := word.Text
		if key.singleLine {
			text = taskbarLyricSingleLine(text)
		}
		spans[i] = ui.Span{Text: text, Style: s.LetterSpacing(key.spacing)}
		for range text {
			g.runeWords = append(g.runeWords, i)
		}
	}
	// Keep the full sentence together so shaping across word boundaries,
	// including ligatures and bidirectional text, is unchanged.
	g.layout = ui.ShapeRichTextWith(spans, key.font.attributes(), key.shape)
	if key.singleLine {
		g.left, g.right = make([]float32, len(words)), make([]float32, len(words))
		runeIndex := 0
		for i, span := range spans {
			g.left[i], _, _ = g.layout.Caret(runeIndex)
			runeIndex += utf8.RuneCountInString(span.Text)
			g.right[i], _, _ = g.layout.Caret(runeIndex)
		}
	}
	copy(cache.entries[1:], cache.entries[:lyricLayoutCacheLimit-1])
	cache.entries[0] = lyricWordLayoutEntry{key: key, geometry: g}
	cache.count = min(cache.count+1, lyricLayoutCacheLimit)
	return g
}

func (cache *externalLyricLayoutCache) retainedWords(words []lyrics.Word, font lyricFont, shape ui.TextShape, singleLine bool, spacing float32) *lyricWordGeometry {
	return cache.words.get(words, lyricWordLayoutKey{font: font, shape: shape, singleLine: singleLine, spacing: spacing})
}

// Player publishes complete replacement slices. Holding the first line keeps
// that publication alive and lets each external window scan its language once.
type lyricTranslationPolicy struct {
	first *lyrics.Line
	count int
	value bool
}

func (cache *lyricTranslationPolicy) get(lines []lyrics.Line, policy func([]lyrics.Line) bool) bool {
	var first *lyrics.Line
	if len(lines) > 0 {
		first = &lines[0]
	}
	if first != cache.first || len(lines) != cache.count {
		cache.first, cache.count, cache.value = first, len(lines), policy(lines)
	} else if first == nil {
		return policy(lines)
	}
	return cache.value
}
