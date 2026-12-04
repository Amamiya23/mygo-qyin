package app

import (
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var cachedFontFamilies = sync.OnceValue(ui.FontFamilies)

// openSettings uses a separate window on macOS and the main navigation elsewhere.
func (a *app) openSettings() {
	if runtime.GOOS != "darwin" {
		a.showMain()
		if a.route.page == pageSettings {
			a.measureCache()
		}
		a.open(route{page: pageSettings})
		a.redraw()
		return
	}
	if a.settingsWin != nil {
		a.settingsWin.Show()
		a.settingsWin.Focus()
		a.measureCache()
		return
	}
	a.measureCache()
	a.settingsWin = mygo.NewWindow(mygo.WindowOptions{
		Title:           "设置",
		Width:           560,
		Height:          720,
		MinWidth:        480,
		MinHeight:       420,
		StateKey:        "settings",
		DisableMaximize: true,
		DisableMinimize: true,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(" + radixSageLight[1] + ", " + radixSageDark[1] + ")",
		Content:         ui.View(a.settingsView),
	})
	a.settingsWin.OnClosed(func() {
		a.settingsWin = nil
		a.syncDock()
	})
	a.syncDock()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

func (a *app) settingsView(c *ui.Context) {
	t := *c.Theme()
	p := paletteFor(&t)
	t.Accent, t.AccentText = p.accent, p.onAccent
	c.SetTheme(&t)
	c.Root().Background(p.sidebar)
	c.OnShortcut(ui.Cmd, ui.KeyW, func() { a.settingsWin.Close() })
	ui.Scroll(c).Fill().Padding(24, 28, 32, 28).Gap(8).Children(func() {
		a.settingsContent(c)
	})
	if a.update.settingsToast != "" {
		c.Toast(a.update.settingsToast)
		a.update.settingsToast = ""
	}
	placeToastViewport(c, false, 0, t.Space(6))
}

// settingsPage shares the settings controls with the macOS window.
func (a *app) settingsPage(c *ui.Context) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("settings-page")).Bind(&a.settingsPane).TrackScroll(&a.pageState().scroll).
		Fill().Background(a.pal.sidebar).Padding(top+pageGap, pagePad, bottom+48, pagePad).
		ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		ui.Row(c).Justify(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).MaxWidth(760).Gap(8).Children(func() {
				a.heading(c, "设置", "")
				a.settingsContent(c)
			})
		})
	})
}

func (a *app) settingsContent(c *ui.Context) {
	p := paletteFor(c.Theme())
	s := &a.settings

	group := func(title string, rows func()) {
		ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.muted).Margin(14, 4, 4, 4)
		ui.Column(c).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
	}
	row := func(label, desc string, control func()) {
		ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, label).FontSize(13.5).FontWeight(500)
				if desc != "" {
					ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
				}
			})
			control()
		})
	}

	group("通用", func() {
		row("外观", "", func() {
			modes := []string{"system", "light", "dark"}
			i := 0
			for k, m := range modes {
				if m == s.Appearance {
					i = k
				}
			}
			if segmented(c.Key("appearance"), &i, "跟随系统", "浅色", "深色") {
				s.Appearance = modes[i]
				a.changed()
			}
		})
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			row("侧边栏材质", "", func() {
				modes := []string{"acrylic", "mica", "solid"}
				labels := []string{"亚克力", "Mica", "纯色"}
				if runtime.GOOS == "darwin" {
					modes = []string{"sidebar", "solid"}
					labels = []string{"系统材质", "纯色"}
				}
				i := 0
				for k, mode := range modes {
					if mode == s.SidebarMaterial {
						i = k
					}
				}
				if segmented(c.Key("sidebar-material"), &i, labels...) {
					s.SidebarMaterial = modes[i]
					if a.win != nil {
						a.win.SetVibrancy(s.sidebarVibrancy())
					}
					s.save()
					a.redraw()
				}
			})
		}

		if a.canHideOnClose() {
			row("关闭主窗口时", "", func() {
				i := 0
				if s.QuitOnClose {
					i = 1
				}
				keepRunning := "最小化到托盘"
				switch runtime.GOOS {
				case "darwin":
					keepRunning = "保持后台运行"
				case "linux":
					keepRunning = "隐藏到托盘"
				}
				if segmented(c.Key("close-action"), &i, keepRunning, "退出应用") {
					s.QuitOnClose = i == 1
					s.save()
				}
			})
			// Only on macOS: elsewhere the icon is always in the notification
			// area.
			if runtime.GOOS == "darwin" {
				row("应用图标", "显示在菜单栏时，关闭窗口后可从菜单栏图标打开", func() {
					labels := make([]string, len(appIcons))
					chosen := appIcons[0].label
					for i, ic := range appIcons {
						labels[i] = ic.label
						if ic.id == s.AppIcon {
							chosen = ic.label
						}
					}
					if ui.Select(c.Key("app-icon"), &chosen, labels).Label("应用图标").Width(150).Changed() {
						for _, ic := range appIcons {
							if ic.label == chosen {
								s.AppIcon = ic.id
							}
						}
						a.changed()
						a.changeAppIcon()
					}
				})
			}
		}
	})

	// Only on macOS, the one with a notch player.
	if a.notch != nil {
		group("刘海播放器", func() {
			row("显示刘海播放器", "在屏幕顶部的刘海处显示迷你播放器，鼠标悬停即可展开", func() {
				if ui.Switch(c.Key("notch"), &s.Notch).Label("显示刘海播放器").Changed() {
					a.changed()
				}
			})
			row("播放时显示实时活动", "在刘海两侧显示封面与音频波形，可能遮挡刘海旁的菜单栏图标", func() {
				if ui.Switch(c.Key("activity"), &s.NotchActivity).Label("播放时显示实时活动").Disabled(!s.Notch).Changed() {
					a.changed()
				}
			})
			row("在无刘海的屏幕上常驻显示", "关闭时，将鼠标移至屏幕顶部中央即可唤出，不会遮挡菜单栏", func() {
				if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label("在无刘海的屏幕上常驻显示").Disabled(!s.Notch).Changed() {
					a.changed()
				}
			})
		})
	}

	group("播放与音质", func() {
		row("音质", "按 QQ 音乐账号权限播放，优先使用所选音质，不可用时自动降低音质；下一首生效", func() {
			labels := make([]string, len(qualityLevels))
			chosen := qualityLevels[1].label
			for i, q := range qualityLevels {
				labels[i] = q.label
				if q.level == s.Quality {
					chosen = q.label
				}
			}
			if ui.Select(c.Key("quality"), &chosen, labels).Label("选择音质").Width(150).Changed() {
				for _, q := range qualityLevels {
					if q.label == chosen {
						s.Quality = q.level
					}
				}
				s.save()
				a.redraw()
			}
		})
		row("音量平衡", "", func() {
			labels := make([]string, len(volumeBalances))
			chosen := volumeBalances[2].label
			for i, balance := range volumeBalances {
				labels[i] = balance.label
				if balance.id == s.volumeBalance() {
					chosen = balance.label
				}
			}
			if ui.Select(c.Key("volume-balance"), &chosen, labels).Label("选择音量平衡").Width(150).Changed() {
				for _, balance := range volumeBalances {
					if balance.label == chosen {
						s.setVolumeBalance(balance.id)
					}
				}
				a.pl.RefreshGain()
				s.save()
				a.redraw()
			}
		})
		row("播放操作淡入淡出", "", func() {
			if ui.Switch(c.Key("playback-fade"), &s.PlaybackFade).Label("切换播放操作淡入淡出").Changed() {
				s.save()
				a.redraw()
			}
		})
		row("进度条特效", "", func() {
			chosen := progressEffects[0].label
			labels := make([]string, len(progressEffects))
			for k, effect := range progressEffects {
				labels[k] = effect.label
				if effect.id == s.progressEffect() {
					chosen = effect.label
				}
			}
			if ui.Select(c.Key("progress-effect"), &chosen, labels).Label("选择进度条特效").Width(150).Changed() {
				for _, effect := range progressEffects {
					if effect.label == chosen {
						s.setProgressEffect(effect.id)
					}
				}
				s.save()
				a.redraw()
			}
		})
	})

	group("歌词", func() {
		row("歌词字体", "", func() {
			const defaultFont = "跟随默认"
			families := cachedFontFamilies()
			labels := make([]string, 1, len(families)+2)
			labels[0] = defaultFont
			chosen := defaultFont
			found := s.LyricsFont == ""
			for _, family := range families {
				labels = append(labels, family.Name)
				if family.Name == s.LyricsFont {
					chosen, found = family.Name, true
				}
			}
			if !found {
				chosen = s.LyricsFont + "（不可用）"
				labels = append(labels, chosen)
			}
			if ui.Select(c.Key("lyrics-font"), &chosen, labels).Label("选择歌词字体").Width(180).Changed() {
				if chosen == defaultFont {
					s.LyricsFont = ""
				} else {
					s.LyricsFont = chosen
				}
				s.save()
				a.redraw()
			}
		})
		row("间奏时显示热评", "前奏、间奏与尾奏时，歌词处换成这首歌的热门评论", func() {
			if ui.Switch(c.Key("hot-comments"), &s.HotComments).Label("切换热评").Changed() {
				s.save()
				a.redraw()
			}
		})
		if supportsTaskbarLyrics() {
			row("外部歌词", "", func() {
				i := 0
				if s.lyricsMode() == lyricsTaskbar {
					i = 1
				}
				if segmented(c.Key("lyrics-mode"), &i, "桌面歌词", "任务栏歌词") {
					mode := lyricsDesktop
					if i == 1 {
						mode = lyricsTaskbar
					}
					a.setLyricsMode(mode)
				}
			})
		}
		if supportsDesktopLyrics() && s.lyricsMode() == lyricsDesktop {
			row("桌面歌词行数", "双行仅针对中文歌", func() {
				i := 0
				if s.DesktopLyricsDoubleLine {
					i = 1
				}
				if segmented(c.Key("desktop-lyrics-lines"), &i, "单行", "双行") {
					s.DesktopLyricsDoubleLine = i == 1
					s.save()
					a.redraw()
				}
			})
			row("桌面歌词颜色", "", func() {
				a.desktopLyricsColorControl(c)
			})
		}
		if supportsTaskbarLyrics() && s.lyricsMode() == lyricsTaskbar {
			row("任务栏面板材质", "", func() {
				i := 0
				if s.TaskbarLyricsMaterial == taskbarMaterialWhite {
					i = 1
				}
				if segmented(c.Key("taskbar-lyrics-material"), &i, "亚克力", "白色") {
					a.setTaskbarLyricsMaterial([]string{taskbarMaterialAcrylic, taskbarMaterialWhite}[i])
				}
			})
			row("任务栏歌词封面", "显示专辑封面，点击可展开歌曲控制", func() {
				show := s.showTaskbarLyricsCover()
				ui.Switch(c.Key("taskbar-lyrics-cover"), &show).Label("显示任务栏歌词封面").OnClick(func() {
					a.setTaskbarLyricsCover(show)
				})
			})
		}
	})

	group("缓存", func() {
		row("缓存上限", a.cacheUsage(), func() {
			labels := make([]string, len(cacheLimits))
			chosen := cacheLimits[2].label
			for i, l := range cacheLimits {
				labels[i] = l.label
				if l.mb == s.CacheMB {
					chosen = l.label
				}
			}
			if ui.Select(c.Key("cache"), &chosen, labels).Label("选择缓存上限").Width(150).Disabled(a.cacheMoving).Changed() {
				for _, l := range cacheLimits {
					if l.label == chosen {
						s.CacheMB = l.mb
					}
				}
				s.save()
				a.redraw()
				a.applyCacheLimit()
			}
		})
		a.cacheDirectoryRow(c)
		row("清除缓存", "", func() {
			if ui.Button(c.Key("clear-cache"), "清除").Disabled(a.cacheMoving || a.cacheUsed <= 0).Clicked() {
				a.clearCache()
			}
		})
	})

	group("实验性功能", func() {
		row("动态背景", "流光让封面色块缓慢流动，烟雾随低音起伏。播放时会多用一些电量。", func() {
			style := s.backdropStyle()
			chosen := backdropStyles[0].label
			labels := make([]string, len(backdropStyles))
			for i, option := range backdropStyles {
				labels[i] = option.label
				if option.id == style {
					chosen = option.label
				}
			}
			if ui.Select(c.Key("backdrop-style"), &chosen, labels).Label("选择动态背景").Width(150).Changed() {
				for _, option := range backdropStyles {
					if option.label == chosen {
						s.setBackdropStyle(option.id)
					}
				}
				s.save()
				a.redraw()
			}
		})
	})

	group("关于与更新", func() {
		desc := ""
		switch a.update.state {
		case updateAvailable:
			desc = "发现新版本 " + updateVersion(a.update.release.Version)
		case updateReady:
			desc = "新版本已就绪"
		}
		row("当前版本 "+mygo.App.Version(), desc, func() {
			ui.Button(c.Key("check-updates"), "检查更新").OnClick(func() {
				a.checkForUpdates(true)
			})
		})
		last := ""
		if t := s.LastUpdateCheck; !t.IsZero() {
			last = "上次检查：" + commentTime(t, time.Now())
		}
		row("自动检查更新", last, func() {
			on := s.autoCheckUpdates()
			if ui.Switch(c.Key("update-checks"), &on).Label("自动检查更新").Changed() {
				s.AutoCheckUpdates = &on
				s.save()
			}
		})
		row("问题反馈", "", func() {
			services := c.Services()
			ui.Button(c.Key("feedback"), "打开").Label("打开问题反馈").OnClick(func() {
				services.OpenURL("https://github.com/Amamiya23/mygo-qyin/issues")
			})
		})
	})
}
