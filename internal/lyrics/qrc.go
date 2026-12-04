package lyrics

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	qrcContent = regexp.MustCompile(`(?s)\bLyricContent="(.*?)"\s*/>`)
	qrcWord    = regexp.MustCompile(`\((\d+),(\d+)\)`)
)

// HasQRC reports whether qrc contains at least one valid word-timed QRC line
// without allocating and sorting the full lyric structure.
func HasQRC(qrc string) bool {
	if m := qrcContent.FindStringSubmatch(qrc); m != nil {
		qrc = html.UnescapeString(m[1])
	}
	for _, raw := range strings.Split(qrc, "\n") {
		raw = strings.TrimSpace(raw)
		header := yrcLine.FindStringSubmatch(raw)
		if header == nil {
			continue
		}
		body := raw[len(header[0]):]
		at := 0
		hasText := false
		for _, m := range qrcWord.FindAllStringSubmatchIndex(body, -1) {
			if strings.TrimSpace(body[at:m[0]]) != "" {
				hasText = true
			}
			at = m[1]
		}
		if hasText && strings.TrimSpace(body[at:]) == "" {
			return true
		}
	}
	return false
}

// ParseQRC reads QQ's word-timed lyrics, either their XML wrapper or its
// LyricContent. Each text fragment precedes its (absolute start, duration)
// in milliseconds; literal parentheses and timed spaces remain in the text.
func ParseQRC(qrc string) []Line {
	if m := qrcContent.FindStringSubmatch(qrc); m != nil {
		// QQ sometimes leaves quotes in credits unescaped. End at the tag's
		// closing marker, not the next quote (as LX Music's removeTag does).
		// Unescape only after extraction: even an encoded closing marker
		// can be part of the lyrics. Preserve the real newlines for timing.
		qrc = html.UnescapeString(m[1])
	}
	ms := func(s string) time.Duration {
		n, _ := strconv.ParseInt(s, 10, 64)
		return time.Duration(n) * time.Millisecond
	}
	var lines []Line
	for _, raw := range strings.Split(qrc, "\n") {
		raw = strings.TrimSpace(raw)
		header := yrcLine.FindStringSubmatch(raw)
		if header == nil {
			continue
		}
		line := Line{At: ms(header[1]), Timed: true}
		line.End = line.At + ms(header[2])
		body := raw[len(header[0]):]
		at := 0
		var textBuf strings.Builder
		textBuf.Grow(len(body))
		for _, m := range qrcWord.FindAllStringSubmatchIndex(body, -1) {
			text := body[at:m[0]]
			at = m[1]
			if text == "" {
				continue // An empty timed unit carries no text to highlight.
			}
			start := ms(body[m[2]:m[3]])
			word := Word{Text: text, Start: start, End: start + ms(body[m[4]:m[5]])}
			line.Words = append(line.Words, word)
			textBuf.WriteString(text)
			line.End = max(line.End, word.End)
		}
		line.Text = strings.TrimSpace(textBuf.String())
		if line.Text != "" && strings.TrimSpace(body[at:]) == "" {
			lines = append(lines, line)
		}
	}
	sortLines(lines)
	return lines
}
