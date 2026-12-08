package app

import (
	"fmt"
	"math"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cacheMigrationOverlay follows migration across pages without affecting layout.
func (a *app) cacheMigrationOverlay(inMain bool) {
	c := ui.Current()
	open := func() bool {
		if !inMain {
			return false
		}
		shown, _ := a.npState()
		return shown
	}
	look := ui.NewMemo(func() toastStyle { return toastStyleFor(c.Theme(), open()) })
	accentColor := ui.NewMemo(func() style.Color { return paletteFor(c.Theme()).accent })
	phase := func() cacheMovePhase { a.viewRevision(); return a.cacheMovePhase }
	ratio := func() float32 {
		a.viewRevision()
		if a.cacheMoveTotal <= 0 {
			return 0
		}
		return clamp01(float32(a.cacheMoveDone) / float32(a.cacheMoveTotal))
	}
	ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(0), style.Bottom(0)).PassThrough(true).Children(func() {
		ui.Show(func() bool {
			a.viewRevision()
			return a.cacheMovePhase != cacheMoveIdle && (!inMain || a.settingsWin == nil)
		}, func() {
			animated := ui.AnimateTo(ratio, ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
			bottom := func() float32 {
				if !inMain {
					return 20
				}
				a.viewRevision()
				_, b := a.toastInsets(open(), 20)
				return b
			}
			root := ui.Row().Key("cache-migration-overlay").Style(
				style.Position(style.Absolute), style.Right(20), style.Bottom(bottom), style.Width(296),
				style.Padding(11, 14), style.Radius(14), style.Gap(11), style.Align(style.Center),
				style.Background(func() style.Color { return look.Get().fill }), style.BorderWidth(.5),
				style.BorderColor(func() style.Color { return look.Get().edge }),
				style.Shadow(func() style.BoxShadow { return style.BoxShadow{Y: 10, Blur: 28, Spread: -6, Color: look.Get().shadow} }),
				style.Enter(style.Y(12), style.Scale(.96), style.Opacity(0)), style.Exit(style.Y(8), style.Scale(.97), style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: .12}}, ExitDuration: 240 * time.Millisecond, ExitEase: ui.EaseOut, Position: true, Pose: true, Opacity: true}),
			).MaterialFunc(func() ui.Material { return glass.Blur{Radius: look.Get().blur} })
			type drawState struct {
				phase  cacheMovePhase
				value  float32
				motion bool
				look   toastStyle
			}
			state := func() drawState {
				v := ratio()
				motion := !c.Preferences().ReduceMotion
				if motion {
					v = animated.Get()
				}
				return drawState{phase(), v, motion, look.Get()}
			}
			ui.Watch(state, func(_, _ drawState) { root.Repaint() })
			root.Draw(func(p *ui.Painter, r ui.Rect) {
				motion := !c.Preferences().ReduceMotion
				v := float32(0)
				if a.cacheMoveTotal > 0 {
					v = clamp01(float32(a.cacheMoveDone) / float32(a.cacheMoveTotal))
				}
				if motion {
					v = clamp01(animated.Peek())
				}
				accent := accentColor.Peek()
				bar := ui.Rect{X: r.X, Y: r.Y + r.H - 2.5, W: r.W, H: 2.5}
				p.Clip(r, 14, func() {
					if a.cacheMovePhase == cacheMoveDone {
						p.Fill(bar, accent.Alpha(.75), 0)
					} else if a.cacheMovePhase == cacheMoveCopying {
						p.Fill(ui.Rect{X: bar.X, Y: bar.Y, W: bar.W * v, H: bar.H}, accent.Alpha(.85), 0)
					}
					if motion && (a.cacheMovePhase == cacheMovePreparing || a.cacheMovePhase == cacheMoveCopying) {
						period, glow, width := 1600*time.Millisecond, accent.Alpha(.55), bar.W
						if a.cacheMovePhase == cacheMoveCopying {
							period, glow, width = 1800*time.Millisecond, white.Alpha(.35), bar.W*v
						}
						t := float32(p.Now().Sub(time.Unix(0, 0))%period) / float32(period)
						w := bar.W * .42
						p.Clip(ui.Rect{X: bar.X, Y: bar.Y, W: width, H: bar.H}, 0, func() {
							p.FillGradient(ui.Rect{X: bar.X - w + t*(bar.W+w), Y: bar.Y, W: w, H: bar.H}, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: glow.Alpha(0), At: 0}, {Color: glow, At: .5}, {Color: glow.Alpha(0), At: 1}}}, 0)
						})
						p.RepaintNext()
					}
				})
			})
			root.Children(func() {
				ring := ui.Box().Style(style.Width(22), style.Height(22), style.Align(style.Center), style.Justify(style.Center))
				ui.Watch(state, func(_, _ drawState) { ring.Repaint() })
				ring.Draw(func(p *ui.Painter, r ui.Rect) {
					cx, cy := r.X+r.W/2, r.Y+r.H/2
					accent := accentColor.Peek()
					circle := (&ui.Path{}).Circle(cx, cy, 8.5)
					p.StrokePath(circle, 1.8, look.Peek().edge.Alpha(.55))
					if a.cacheMovePhase == cacheMoveDone {
						p.Fill(ui.Rect{X: cx - 8.5, Y: cy - 8.5, W: 17, H: 17}, accent.Alpha(.14), 8.5)
						p.StrokePath(circle, 1.8, accent)
						return
					}
					motion := !c.Preferences().ReduceMotion
					v := float32(0)
					if a.cacheMoveTotal > 0 {
						v = clamp01(float32(a.cacheMoveDone) / float32(a.cacheMoveTotal))
					}
					if motion {
						v = clamp01(animated.Peek())
					}
					start, sweep := -math.Pi/2, float64(v)*2*math.Pi
					if a.cacheMovePhase == cacheMovePreparing {
						sweep = 200 * math.Pi / 180
						if motion {
							start += 2 * math.Pi * float64(p.Now().Sub(time.Unix(0, 0))%(1300*time.Millisecond)) / float64(1300*time.Millisecond)
						}
					}
					if sweep > 0 {
						path := &ui.Path{}
						for i := 0; i <= 64; i++ {
							angle := start + sweep*float64(i)/64
							x, y := cx+8.5*float32(math.Cos(angle)), cy+8.5*float32(math.Sin(angle))
							if i == 0 {
								path.MoveTo(x, y)
							} else {
								path.LineTo(x, y)
							}
						}
						p.StrokePath(path, 1.8, accent)
					}
					if a.cacheMovePhase == cacheMoveCopying && motion {
						pulse := float32((math.Sin(2*math.Pi*float64(p.Now().Sub(time.Unix(0, 0))%(1800*time.Millisecond))/float64(1800*time.Millisecond)) + 1) / 2)
						p.Fill(ui.Rect{X: cx - 2.2, Y: cy - 2.2, W: 4.4, H: 4.4}, accent.Alpha(.45+.35*pulse), 2.2)
					}
					if motion && (a.cacheMovePhase == cacheMovePreparing || a.cacheMovePhase == cacheMoveCopying) {
						p.RepaintNext()
					}
				})
				ring.Children(func() {
					ui.Show(func() bool { return phase() == cacheMoveDone }, func() {
						ui.Icon(iconCheck).Style(style.Width(11), style.Height(11), style.TextColor(accentColor.Get), style.Enter(style.Scale(.5)), ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: .25}}}))
					})
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(func() string {
						switch phase() {
						case cacheMovePreparing:
							return "正在准备迁移缓存"
						case cacheMoveDone:
							return "缓存目录已生效"
						default:
							return "正在迁移缓存"
						}
					}).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(func() style.Color { return look.Get().text }), style.SingleLine(true))
					target := func() string { a.viewRevision(); return a.cacheMoveTarget }
					ui.Text(func() string {
						switch phase() {
						case cacheMovePreparing:
							return cacheMoveTargetLabel(a.cacheMoveTarget)
						case cacheMoveDone:
							if a.cacheMoveTotal > 0 {
								return fmt.Sprintf("已迁移 %s，无需重启", megabytes(a.cacheMoveTotal))
							}
							return "已切换至新目录，无需重启"
						default:
							if a.cacheMoveTotal <= 0 {
								return "正在扫描缓存文件…"
							}
							return fmt.Sprintf("%d%% · %s / %s", int(ratio()*100), megabytes(a.cacheMoveDone), megabytes(a.cacheMoveTotal))
						}
					}).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(func() style.Color { return look.Get().muted }), style.SingleLine(true)).Tooltip(target)
				})
				ui.Show(func() bool { a.viewRevision(); return a.cacheMoving }, func() {
					ui.ButtonBase().Key("cancel-cache-move").Label("取消缓存迁移").Tooltip("取消迁移").Style(style.Width(24), style.Height(24), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Dynamic(func() style.Attr {
						return style.Hover(style.Background(look.Get().actionHover), style.TextColor(look.Get().text))
					}), style.TextColor(func() style.Color { return look.Get().muted })).OnClick(a.action(a.cancelCacheMigration)).Children(func() { ui.Icon(iconX).Style(style.Width(12), style.Height(12)) })
				})
			})
		})
	})
}

func cacheMoveTargetLabel(target string) string {
	if target == "" {
		return "默认目录"
	}
	parent := filepath.Dir(target)
	if filepath.Base(parent) == "Lilt" {
		root := filepath.Dir(parent)
		base := filepath.Base(root)
		if base == "" || base == "." || base == string(filepath.Separator) {
			return root
		}
		return base
	}
	return "默认目录"
}
