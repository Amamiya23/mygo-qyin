package app

import (
	"github.com/egoist/mygo/ui"
)

type taskbarLyricLayoutKey struct {
	text, secondary, family string
	height                  float32
	preview, timed          bool
	secondaryTimed          bool
}

type taskbarLyricLayoutEntry struct {
	key    taskbarLyricLayoutKey
	layout taskbarLyricLayout
}

type taskbarLyricLayoutCache struct {
	entries [lyricLayoutCacheLimit]taskbarLyricLayoutEntry
	count   int
}

// Retain the final fitted size, not just its text. A compact taskbar otherwise
// measures the large sentence and then its smaller replacement on every tick.
func (cache *externalLyricLayoutCache) fittedTaskbarLayout(content desktopLyricContent, height float32, family string) taskbarLyricLayout {
	secondary := content.translation
	preview := secondary == "" && content.preview != ""
	if preview {
		secondary = content.preview
	}
	key := taskbarLyricLayoutKey{
		text: content.text, secondary: secondary, family: family,
		height: height, preview: preview,
		timed:          content.line.Timed && len(content.line.Words) > 0,
		secondaryTimed: preview && content.secondaryLine.Timed && len(content.secondaryLine.Words) > 0,
	}
	fitted := &cache.fitted
	for i := 0; i < fitted.count; i++ {
		entry := fitted.entries[i]
		if entry.key == key &&
			(!key.timed || entry.layout.words.matches(content.line.Words)) &&
			(!key.secondaryTimed || entry.layout.secondaryWords.matches(content.secondaryLine.Words)) {
			copy(fitted.entries[1:i+1], fitted.entries[:i])
			fitted.entries[0] = entry
			return entry.layout
		}
	}
	text := taskbarLyricSingleLine(content.text)
	secondary = taskbarLyricSingleLine(secondary)
	shape := func(size float32) taskbarLyricLayout {
		font := lyricFont{Family: key.family, Size: size, Weight: 600, LineHeight: 1.15}
		layout := taskbarLyricLayout{
			outline: cache.retainedText(text, font, ui.TextShape{}),
			preview: preview,
		}
		if key.timed {
			layout.words = cache.retainedWords(content.line.Words, font, ui.TextShape{}, true, 0)
			layout.text = layout.words.layout
		} else {
			layout.text = layout.outline
		}
		layout.width, layout.originalHeight = layout.text.Width, layout.text.Height
		layout.height = layout.originalHeight
		if secondary != "" {
			layout.secondaryOutline = cache.retainedText(secondary, font, ui.TextShape{})
			if key.secondaryTimed {
				layout.secondaryWords = cache.retainedWords(content.secondaryLine.Words, font, ui.TextShape{}, true, 0)
				layout.secondary = layout.secondaryWords.layout
			} else {
				layout.secondary = layout.secondaryOutline
			}
			layout.secondaryWidth = layout.secondary.Width
			layout.height += layout.secondary.Height + 1
		}
		return layout
	}
	layout := shape(16)
	if layout.height > max(1, height-2) {
		gap := float32(0)
		if layout.secondary != nil {
			gap = 1
		}
		// Preserve both lines and the existing compact-height fitting formula.
		layout = shape(max(1, 16*max(1, height-2-gap)/(layout.height-gap)))
	}
	copy(fitted.entries[1:], fitted.entries[:lyricLayoutCacheLimit-1])
	fitted.entries[0] = taskbarLyricLayoutEntry{key: key, layout: layout}
	fitted.count = min(fitted.count+1, lyricLayoutCacheLimit)
	return layout
}
