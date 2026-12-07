package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/lyrics"
	"lilt/internal/qqmusic"
	"lilt/internal/speech"
)

// captionsPane shows the episode playing's captions as lyrics show, in
// Now Playing: written down on the device as it plays. Without the model,
// it offers to download it.
func (a *app) captionsPane(tr *qqmusic.Track, h float32) {
	cs := &a.captions
	type captionContent struct {
		note  string
		first *lyrics.Line
		count int
	}
	ui.DynamicOn(func() captionContent {
		a.viewRevision()
		switch {
		case !a.modelReady():
			return captionContent{note: "model"}
		case !a.settings.Captions:
			return captionContent{note: "disabled"}
		case cs.program == tr.ProgramID && len(cs.lines) > 0:
			return captionContent{first: firstLine(cs.lines), count: len(cs.lines)}
		case cs.program != tr.ProgramID:
			return captionContent{note: "正在识别…"}
		case cs.failed == cs.program:
			return captionContent{note: "字幕生成失败"}
		case a.captionsWritten():
			return captionContent{note: "这期节目没有识别到语音"}
		default:
			return captionContent{note: "正在识别…"}
		}
	}, func(content captionContent) {
		switch content.note {
		case "model":
			a.modelCard()
		case "disabled":
			a.captionsNote("字幕已关闭", "开启字幕", func() {
				a.settings.Captions = true
				a.settings.save()
				a.syncCaptions()
				a.refreshView()
			})
		case "":
			scroll := a.lyricScroller(tr, h, "captions")
			lines := cs.lines
			a.timedLines(scroll, lines,
				func() linesStyle {
					a.viewRevision()
					return linesStyle{size: 24, translationSize: 17, weight: 700, lineHeight: 1.4}
				},
				func(i int, pos time.Duration) bool { return i >= 0 && pos >= lines[i].End && a.captionsWriting(pos) }, nil, func() {
					ui.Show(func() bool { a.viewRevision(); return cs.work != nil }, func() {
						ui.Text("正在识别…").Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.35)), s.Padding(16, 12))
					})
				}, nil)
		default:
			a.captionsNote(content.note, "", nil)
		}
	})
}

// captionsNote says how the captions are, in the middle of the pane, with
// a button if there is something to do.
func (a *app) captionsNote(text, button string, act func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(18)).Children(func() {
		ui.Text(text).Style(s.FontSize(22), s.FontWeight(700), s.TextColor(white.Alpha(0.4)))
		if button != "" {
			pillButton(nil, button, white.Alpha(0.14), white).OnClick(act)
		}
	})
}

// modelCard offers to download the model that writes captions, and shows
// how far its download is.
func (a *app) modelCard() {
	m := &a.captions.model
	ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Gap(14), s.Padding(0, 12, 48, 12), s.MaxWidth(440)).Children(func() {
		ui.Text("为播客生成字幕").Style(s.FontSize(24), s.FontWeight(800), s.LetterSpacing(-0.3))
		ui.Textf("下载语音识别模型（约 %s）后，节目会在本机边播边转写成字幕，像歌词一样随播放滚动，点一句即可跳到那里。音频不会上传。", megabytes(speech.ModelSize())).
			Style(s.FontSize(14), s.LineHeight(1.6), s.TextColor(white.Alpha(0.6)))
		ui.Show(func() bool { a.viewRevision(); return m.downloading }, func() {
			ui.Box().Style(s.Height(6), s.Radius(3), s.Background(white.Alpha(0.14)), s.Margin(6, 0, 0, 0)).Children(func() {
				ui.Box().Style(s.Height(6), s.Radius(3), s.Width(func() s.Length {
					a.viewRevision()
					if m.total <= 0 {
						return s.Px(0)
					}
					return s.Percent(float32(m.done) * 100 / float32(m.total))
				}), s.Background(white.Alpha(0.85)))
			})
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				ui.Text(func() string {
					a.viewRevision()
					return fmt.Sprintf("正在下载 %s / %s", megabytes(m.done), megabytes(m.total))
				}).
					Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
				ui.Spacer()
				pillButton(nil, "取消", white.Alpha(0.14), white).OnClick(func() {
					a.cancelModelDownload()
					a.refreshView()
				})
			})
		}, func() {
			ui.DynamicOn(func() string { a.viewRevision(); return m.err }, func(message string) {
				label := "下载模型"
				if message != "" {
					label = "重试"
					ui.Text(message).Style(s.FontSize(13), s.TextColor(radixRed(true, 11)))
				}
				ui.Row().Style(s.Margin(6, 0, 0, 0)).Children(func() {
					pillButton(nil, label, white, radixSage(false, 12)).OnClick(func() {
						a.startModelDownload()
						a.refreshView()
					})
				})
			})
		})
	})
}

// megabytes says n bytes in megabytes, or gigabytes once there are many.
func megabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}
