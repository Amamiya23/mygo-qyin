package app

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const updateHoverDelay = 450 * time.Millisecond

type updateHover struct {
	release       *updateRelease
	entered, left time.Time
	open          bool
	dismissed     bool
	notes         string
	width, height float32
	font          ui.Font
}

func (a *app) sidebarUpdateButton(c *ui.Context) {
	u, p := &a.update, a.pal
	if u.state == updateIdle {
		return
	}
	version := updateVersion(u.release.Version)
	label, detail, hint, icon := "新版本", version, "点击立即更新", iconArrowDown
	switch u.state {
	case updateDownloading:
		label, detail, hint = "更新中", "…", "正在下载更新"
		if u.total > 0 {
			detail = fmt.Sprintf("%d%%", min(99, int(u.progress*100+0.5)))
		}
	case updateInstalling:
		label, detail, hint, icon = "安装中", "", "正在安装更新", iconReload
	case updateReady:
		label, hint, icon = "重启更新", "点击重启完成更新", iconReload
	case updateFailed:
		label, detail, hint, icon = "重试更新", "", "点击重试", iconReload
	}
	b := ui.ButtonBase(c.Key("sidebar-update")).Label(label).Height(34).PaddingX(9).
		Radius(8).Gap(8).AlignItems(ui.Center).Justify(ui.Start)
	hovered := b.Hovered()
	tint, fill, edge := p.accent, float32(0.08), float32(0.26)
	switch u.state {
	case updateReady:
		fill, edge = 0.15, 0.38
	case updateFailed:
		tint = radixRed(p.dark, 11)
	}
	if hovered {
		fill += 0.05
		edge += 0.1
	}
	b.Background(tint.Alpha(fill)).Border(1, tint.Alpha(edge))
	if u.state == updateDownloading || u.state == updateInstalling {
		a.drawUpdateProgress(c, b)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(tint)
		ui.Text(c, label).Grow(1).FontSize(13.5).FontWeight(500).TextColor(p.text)
		if detail != "" {
			ui.Text(c, detail).FontSize(11.5).FontFeatures("tnum").TextColor(p.muted)
		}
	})
	a.updateNotesPopover(c, b, version, hint)
}

func (a *app) drawUpdateProgress(c *ui.Context, button ui.Element) {
	u, accent := &a.update, a.pal.accent
	motion := !c.Preferences().ReduceMotion
	progress := u.progress
	phase := float32(0)
	if motion {
		const period = 1400 * time.Millisecond
		phase = float32(c.Now().Sub(time.Unix(0, 0))%period) / float32(period)
		progress = clamp01(button.AnimateTo("progress", progress, ui.Animation{
			Duration: 220 * time.Millisecond,
			Ease:     ui.EaseOut,
		}))
		c.Invalidate()
	}
	indeterminate := u.total <= 0 || u.state == updateInstalling
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 8, func() {
			fill := ui.Rect{X: r.X, Y: r.Y, W: progress * r.W, H: r.H}
			if fill.W > 0 {
				p.Fill(fill, accent.Alpha(0.14), 0)
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: fill.W, H: 2}, accent, 0)
			}
			if !motion || (fill.W <= 0 && !indeterminate) {
				return
			}
			track := fill
			if indeterminate {
				track = r
			}
			width := r.W * 0.55
			sweep := ui.Rect{X: track.X - width + phase*(track.W+width), Y: track.Y, W: width, H: track.H}
			p.Clip(track, 0, func() {
				p.FillGradient(sweep, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: accent.Alpha(0), At: 0},
					{Color: accent.Alpha(0.18), At: 0.5},
					{Color: accent.Alpha(0), At: 1},
				}}, 0)
			})
		})
	})
}

func (a *app) updateNotesPopover(c *ui.Context, anchor ui.Element, version, hint string) {
	s := ui.Local(anchor, "hover", func() updateHover { return updateHover{} })
	release, p := a.update.release, a.pal
	if s.release != release {
		*s = updateHover{release: release}
	}
	hovered, now := anchor.Hovered(), c.Now()
	if hovered && !s.open && !s.dismissed {
		if s.entered.IsZero() {
			s.entered = now
		}
		if wait := updateHoverDelay - now.Sub(s.entered); wait > 0 {
			c.After(wait)
		} else {
			s.open = true
		}
	}
	if !hovered {
		s.entered = time.Time{}
	}
	anchor.OnClick(func() {
		s.open, s.dismissed = false, true
		a.activateUpdate()
	})
	wasOpen := s.open
	panel := ui.PopoverBase(c.Key("update-notes"), anchor, &s.open, func(panel ui.Element) {
		w, h := c.Size()
		width := min(float32(316), max(64, w-32))
		font := ui.Font{Family: c.Theme().Font, Size: 13, LineHeight: 1.55, Lang: c.Locale()}
		if s.notes == "" {
			s.notes = plainUpdateNotes(release.Notes)
		}
		if s.width != width || s.font != font {
			s.width, s.font = width, font
			_, s.height = ui.ShapeText(s.notes, font, width-34).Size()
		}
		a.styleReadingPopover(panel, width).Label("更新说明").Gap(9)
		ui.Column(c).Padding(0, 12, 0, 0).Gap(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "Lilt "+version).Grow(1).FontSize(15).FontWeight(650).TextColor(p.text)
				if !release.Date.IsZero() {
					ui.Text(c, release.Date.Format("2006-01-02")).FontSize(11.5).TextColor(p.muted)
				}
			})
			ui.Text(c, hint).FontSize(11.5).TextColor(p.muted)
		})
		ui.Scroll(c.Key("update-notes-scroll")).Height(min(s.height+1, 240, max(40, h-112))).
			Padding(0, 12, 0, 0).Focusable().Label("更新说明内容").Children(func() {
			ui.Text(c, s.notes).FontSize(font.Size).LineHeight(font.LineHeight).TextColor(p.text)
		})
	})
	if wasOpen && !s.open {
		s.dismissed = true
	}
	if hovered || panel.Hovered() || panel.FocusWithin() {
		s.left = time.Time{}
		return
	}
	s.dismissed = false
	if s.open {
		if s.left.IsZero() {
			s.left = now
		}
		if wait := readingHoverGrace - now.Sub(s.left); wait > 0 {
			c.After(wait)
		} else {
			s.open = false
			c.Invalidate()
		}
	}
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
