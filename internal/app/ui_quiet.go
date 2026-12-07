package app

import (
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
)

// Through the quiet parts of a song, its intro, an interlude or its outro,
// the lyrics dim, and one of its hot comments (热评) rises in where they
// were, down the lyrics pane or in the middle of the stage, with who wrote
// it and how many liked it, giving way as the singing comes back. A long quiet shows a few, one after another; a song without
// lyrics shows them all along. A click on one opens the comments. The
// listener turns them on (settings.HotComments).

const (
	quietLeast = 8 * time.Second         // the shortest quiet a comment shows in
	quietLead  = 1200 * time.Millisecond // into the quiet before it shows
	quietTail  = 1000 * time.Millisecond // before the singing, it is gone
	quietSlot  = 10 * time.Second        // about how long each shows in a long quiet
	quietRunes = 140                     // the longest comment shown
)

// quietState is the quiet parts of the song Now Playing shows, and the
// comment shown in one, kept as it fades away.
type quietState struct {
	track    int64
	lines    int // how many lines they were found among
	loaded   bool
	quiets   []lyrics.Quiet
	cm       *qqmusic.Comment
	hotTrack int64
	hotFirst *qqmusic.Comment
	hotLen   int
	hotShort []*qqmusic.Comment
}

// quietComment returns the hot comment to show at pos, nil for none, and
// how long until that changes, 0 for never.
func (a *app) quietComment(tr *qqmusic.Track, lines []lyrics.Line, loaded bool, pos time.Duration) (*qqmusic.Comment, time.Duration) {
	if !a.settings.HotComments {
		return nil, 0
	}
	qs := &a.quiet
	if qs.track != tr.ID || qs.lines != len(lines) || qs.loaded != loaded || qs.quiets == nil {
		qs.track, qs.lines, qs.loaded = tr.ID, len(lines), loaded
		qs.quiets = lyrics.Quiets(lines, tr.Length(), quietLeast)
		if len(lines) == 0 && loaded && tr.Length() >= quietLeast {
			qs.quiets = []lyrics.Quiet{{From: 0, To: tr.Length()}}
		}
		if qs.quiets == nil {
			qs.quiets = []lyrics.Quiet{}
		}
	}
	var hot []*qqmusic.Comment
	if cs := &a.comments; cs.track == tr.ID {
		var first *qqmusic.Comment
		if len(cs.hot) > 0 {
			first = &cs.hot[0]
		}
		if qs.hotTrack != cs.track || qs.hotFirst != first || qs.hotLen != len(cs.hot) {
			qs.hotTrack, qs.hotFirst, qs.hotLen = cs.track, first, len(cs.hot)
			qs.hotShort = qs.hotShort[:0]
			for i := range cs.hot {
				if n := utf8.RuneCountInString(cs.hot[i].Content); n > 0 && n <= quietRunes {
					qs.hotShort = append(qs.hotShort, &cs.hot[i])
				}
			}
		}
		hot = qs.hotShort
	}
	if len(hot) == 0 {
		return nil, 0
	}
	shown := 0 // the comments the quiets before showed
	for _, q := range qs.quiets {
		from, to := q.From+quietLead, q.To-quietTail
		if pos < from {
			return nil, from - pos
		}
		// As many as fit about a slot each, sharing the quiet evenly.
		slots := max(1, int((to-from+quietSlot/2)/quietSlot))
		each := (to - from) / time.Duration(slots)
		if pos < to {
			slot := min(int((pos-from)/each), slots-1)
			next := to
			if slot+1 < slots {
				next = from + time.Duration(slot+1)*each
			}
			return hot[(shown+slot)%len(hot)], next - pos
		}
		shown += slots
	}
	return nil, 0
}

// quietPlayback schedules the next comment boundary against the audio clock.
func (a *app) quietPlayback(tr *qqmusic.Track, lines []lyrics.Line, loaded bool) (*ui.Animated, *ui.Signal[*qqmusic.Comment]) {
	c := ui.Current()
	dim := ui.NewAnimated(0, ui.Animation{Duration: 600 * time.Millisecond, NonMotion: true})
	comment := ui.NewSignal[*qqmusic.Comment](nil)
	var cancel func()
	var tick func()
	tick = func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		cm, next := a.quietComment(tr, lines, loaded, a.pl.Position())
		if cm != nil {
			comment.Set(cm)
		}
		dim.Set(b2f(cm != nil))
		if a.pl.Playing() && next > 0 {
			cancel = c.After(next+20*time.Millisecond, tick)
		}
	}
	ui.Effect(func() { a.viewRevision(); tick() })
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return dim, comment
}

// quietFaded is how much of the lyrics shows beneath a hot comment.
const quietFaded = 0.06

func quietUnder(e ui.Element, dim *ui.Animated) ui.Element {
	return e.Style(ui.LiveOpacity(func() float32 { return 1 - (1-quietFaded)*dim.Get() }),
		s.Invisible(func() bool { return dim.Get() > 0.98 }))
}

func (a *app) quietCard(dim *ui.Animated, comment *ui.Signal[*qqmusic.Comment], top float32) {
	a.hotCard(dim, comment, 22, s.Of(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(24)))
}

func (a *app) stageQuiet(dim *ui.Animated, comment *ui.Signal[*qqmusic.Comment], f, w float32) {
	ui.Column().Style(fullPlaybackLayer(), s.Align(s.Center), s.Justify(s.Center)).PassThrough(true).Children(func() {
		a.hotCard(dim, comment, min(34, max(24, f*0.55)), s.Width(min(760, w*0.6)))
	})
}

func (a *app) hotCard(dim *ui.Animated, comment *ui.Signal[*qqmusic.Comment], size float32, place s.Attr) {
	ui.Show(func() bool { return dim.Get() > 0.01 }, func() {
		ui.DynamicOn(comment.Get, func(cm *qqmusic.Comment) {
			if cm == nil {
				return
			}
			in := ui.NewAnimated(0, ui.Animation{Spring: ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.1}})
			ui.OnFrame(func(ui.Frame) bool {
				in.Set(1)
				return false
			})
			card := ui.ButtonBase().Key("quiet").Style(place, s.Direction(s.Vertical), s.Align(s.Start), s.Padding(16, 12), s.Gap(14), s.Radius(14),
				ui.LiveOpacity(func() float32 { return min(dim.Get(), max(0, in.Get())) }), s.Y(func() float32 { return (1 - in.Get()) * 16 }),
				s.Hover(s.Background(white.Alpha(0.06)))).FocusRing(false).Label("查看评论")
			card.OnClick(func() { a.choosePane(paneComments) })
			card.Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.5))).Children(func() {
					ui.Icon(iconComment).Style(s.Width(14), s.Height(14))
					ui.Text("热评").Style(s.FontSize(12.5), s.FontWeight(700), s.LetterSpacing(0.6))
				})
				ui.Text(cm.Content).Style(s.FontSize(size), s.FontWeight(600), s.LineHeight(1.5), s.TextColor(white.Alpha(0.92)), s.MaxLines(6))
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					a.avatar(cm.User.AvatarURL, 22, white.Alpha(0.1))
					ui.Text(cm.User.Nickname).Style(s.FontSize(13), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
					if cm.LikedCount > 0 {
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Margin(0, 0, 0, 6), s.TextColor(white.Alpha(0.45))).Children(func() {
							ui.Icon(iconThumb).Style(s.Width(13), s.Height(13))
							ui.Text(count(cm.LikedCount)).Style(s.FontSize(12), s.FontFeatures("tnum"))
						})
					}
				})
			})
		})
	})
}
