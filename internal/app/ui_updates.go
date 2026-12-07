package app

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const updateHoverDelay = 450 * time.Millisecond

func (a *app) sidebarUpdateButton() {
	type status struct {
		state   updateState
		release *updateRelease
	}
	ui.DynamicOn(func() status {
		a.viewRevision()
		return status{a.update.state, a.update.release}
	}, func(st status) {
		if st.state == updateIdle || st.release == nil {
			return
		}
		a.updateButton(st.state, st.release)
	})
}

func (a *app) updateButton(state updateState, release *updateRelease) {
	p, c := a.pal, ui.Current()
	version := updateVersion(release.Version)
	label, hint, icon := "新版本", "点击立即更新", iconArrowDown
	detail := func() string { return version }
	tint, fill, edge := p.accent, float32(0.08), float32(0.26)
	switch state {
	case updateDownloading:
		label, hint = "更新中", "正在下载更新"
		detail = func() string {
			a.viewRevision()
			if a.update.total <= 0 {
				return "…"
			}
			return fmt.Sprintf("%d%%", min(99, int(a.update.progress*100+0.5)))
		}
	case updateInstalling:
		label, hint, icon, detail = "安装中", "正在安装更新", iconReload, nil
	case updateReady:
		label, hint, icon = "重启更新", "点击重启完成更新", iconReload
		fill, edge = 0.15, 0.38
	case updateFailed:
		label, hint, icon, detail = "重试更新", "点击重试", iconReload, nil
		tint = radixRed(p.dark, 11)
	}
	b := ui.ButtonBase().Key("sidebar-update").Label(label).
		Style(style.Height(34), style.Padding(0, 9), style.Radius(8), style.Gap(8), style.Align(style.Center), style.Justify(style.Start),
			style.Background(tint.Alpha(fill)), style.BorderWidth(1), style.BorderColor(tint.Alpha(edge)),
			style.Hover(style.Background(tint.Alpha(fill+0.05)), style.BorderColor(tint.Alpha(edge+0.1))))
	if state == updateDownloading || state == updateInstalling {
		a.drawUpdateProgress(b)
	}
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(17), style.Height(17), style.TextColor(tint))
		ui.Text(label).Style(style.Grow(1), style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.text))
		if detail != nil {
			ui.Text(detail).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(p.muted))
		}
	})
	notes := plainUpdateNotes(release.Notes)
	open := readingPopover(b, nil, updateHoverDelay, false, func(panel ui.Element) {
		const size, leading = 13, 1.55
		width := func() float32 { return min(float32(316), max(64, c.Size().Get().Width-32)) }
		a.styleReadingPopover(panel, width).Label("更新说明").Style(style.Gap(9))
		ui.Column().Style(style.Padding(0, 12, 0, 0), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.Text("Lilt "+version).Style(style.Grow(1), style.FontSize(15), style.FontWeight(650), style.TextColor(p.text))
				if !release.Date.IsZero() {
					ui.Text(release.Date.Format("2006-01-02")).Style(style.FontSize(11.5), style.TextColor(p.muted))
				}
			})
			ui.Text(hint).Style(style.FontSize(11.5), style.TextColor(p.muted))
		})
		ui.ScrollView().Key("update-notes-scroll").Style(style.Height(func() style.Length {
			font := style.Of(style.Font(c.Theme().Font), style.FontSize(size), style.LineHeight(leading))
			height := ui.ShapeText(notes, font, width()-34).Height
			return style.Px(min(height+1, 240, max(40, c.Size().Get().Height-112)))
		}), style.Padding(0, 12, 0, 0)).Focusable().Label("更新说明内容").Children(func() {
			ui.Text(notes).Style(style.FontSize(size), style.LineHeight(leading), style.TextColor(p.text))
		})
	})
	b.OnClick(a.action(func() {
		open.Set(false)
		a.activateUpdate()
	}))
}

func (a *app) drawUpdateProgress(button ui.Element) {
	c := ui.Current()
	accent := a.pal.accent
	progress := func() float32 { a.viewRevision(); return a.update.progress }
	motion := func() bool { return !c.Preferences().ReduceMotion }
	animated := ui.AnimateTo(progress, ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut})
	type drawState struct {
		ratio                        float32
		motion, hasTotal, installing bool
	}
	ui.Watch(func() drawState {
		a.viewRevision()
		state := drawState{ratio: a.update.progress, motion: motion(), hasTotal: a.update.total > 0, installing: a.update.state == updateInstalling}
		if state.motion {
			state.ratio = animated.Get()
		}
		return state
	}, func(_, _ drawState) { button.Repaint() })
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		moving := motion()
		ratio := a.update.progress
		if moving {
			ratio = clamp01(animated.Peek())
		}
		indeterminate := a.update.total <= 0 || a.update.state == updateInstalling
		p.Clip(r, 8, func() {
			fill := ui.Rect{X: r.X, Y: r.Y, W: ratio * r.W, H: r.H}
			if fill.W > 0 {
				p.Fill(fill, accent.Alpha(0.14), 0)
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: fill.W, H: 2}, accent, 0)
			}
			if !moving || fill.W <= 0 && !indeterminate {
				return
			}
			track := fill
			if indeterminate {
				track = r
			}
			const period = 1400 * time.Millisecond
			phase := float32(p.Now().Sub(time.Unix(0, 0))%period) / float32(period)
			width := r.W * 0.55
			sweep := ui.Rect{X: track.X - width + phase*(track.W+width), Y: track.Y, W: width, H: track.H}
			p.Clip(track, 0, func() {
				p.FillGradient(sweep, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: accent.Alpha(0), At: 0},
					{Color: accent.Alpha(0.18), At: 0.5},
					{Color: accent.Alpha(0), At: 1},
				}}, 0)
			})
			p.RepaintNext()
		})
	})
}

func updateVersion(version string) string {
	return "v" + strings.TrimPrefix(version, "v")
}

var updateNoteLink = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)

func plainUpdateNotes(markdown string) string {
	lines := strings.Split(normalizeReleaseNotice(markdown), "\n")
	stripInline := strings.NewReplacer("**", "", "__", "", "`", "")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if hashes := strings.TrimLeft(line, "#"); strings.HasPrefix(hashes, " ") {
			line = strings.TrimSpace(hashes)
		}
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
			line = "• " + strings.TrimSpace(line[2:])
		}
		line = updateNoteLink.ReplaceAllString(line, "$1")
		lines[i] = stripInline.Replace(line)
	}
	if notes := strings.TrimSpace(strings.Join(lines, "\n")); notes != "" {
		return notes
	}
	return "包含体验优化与问题修复"
}
