package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// loginState is a QR code login under way.
type loginState struct {
	open     bool
	gen      int // counts logins, to stop the polls of closed ones
	key      string
	code     *ui.Bitmap
	status   int // a QR state, or 0 while the code loads
	scanner  string
	avatar   string
	err      string
	finished bool
	wechat   bool
}

type accountRestoreState struct {
	gen     int
	loading bool
	failed  bool
	boot    bool
	reload  bool
	rescan  bool
	err     string
}

// beginLoginQR is replaced by UI tests so retry actions never contact QQ.
var beginLoginQR = qqmusic.QRKey
var beginWechatLoginQR = qqmusic.WechatQRKey

// Restoration tests isolate credential reads and the page loads that follow a recovered account.
var restoreLoginSession = qqmusic.RestoreSession
var readLoginAccount = qqmusic.Account
var applyLoginProfile = (*app).signedIn

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	a.homeLoading = true
	a.refreshView()
	a.startAccountRestore(true)
}

// Retries re-read credentials only if storage failed before a session reached memory.
func (a *app) startAccountRestore(boot bool) {
	if a.accountRestore.loading {
		return
	}
	a.accountRestore.gen++
	a.accountRestore.loading = true
	a.accountRestore.boot = boot
	gen := a.accountRestore.gen
	reload := boot || a.accountRestore.reload
	go func() {
		var prof *qqmusic.Profile
		var err error
		saved := true
		if reload {
			saved, err = restoreLoginSession()
		}
		if err == nil && saved {
			prof, err = readLoginAccount()
		}
		a.post(func() {
			if !a.acceptAccountRestore(gen, prof, err) {
				return
			}
			if boot || err == nil {
				applyLoginProfile(a, a.profile)
				a.setAccountRestoreError(err)
			}
		})
	}()
}

// acceptAccountRestore applies only the active request; failure keeps the session available to retry.
func (a *app) acceptAccountRestore(gen int, prof *qqmusic.Profile, err error) bool {
	if gen != a.accountRestore.gen || !a.accountRestore.loading {
		return false
	}
	a.accountRestore.loading = false
	a.accountRestore.boot = false
	a.setAccountRestoreError(err)
	if err == nil {
		a.profile = prof
	}
	return true
}

func (a *app) setAccountRestoreError(err error) {
	r := &a.accountRestore
	r.failed = err != nil
	r.reload = qqmusic.SessionNeedsReload(err)
	r.rescan = qqmusic.SessionNeedsLogin(err)
	r.err = ""
	if err != nil {
		r.err = qqmusic.SessionErrorMessage(err)
	}
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *qqmusic.Profile) {
	a.accountRestore = accountRestoreState{gen: a.accountRestore.gen + 1}
	a.profile = prof
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	if prof != nil && a.pl != nil && a.pl.Err() == qqmusic.ErrLoginRequired.Error() {
		a.pl.ClearErr()
	}
	a.mine, a.saved, a.recPlaylists, a.liked = nil, nil, nil, nil
	a.daily = nil
	a.homeAt = time.Time{}
	a.homeCache = homeCacheState{}
	a.likeGen, a.programLikeGen = nil, nil
	a.clearSongShelves()
	a.likedPrograms, a.askedPrograms = nil, nil
	a.likedAlbums = nil
	a.likedScroll = likedScrollState{}
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.resetPlaylistCacheState()
	a.artists, a.albums, a.users, a.podcasts = map[int64]*artistData{}, map[int64]*albumData{}, map[int64]*userData{}, map[int64]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.purchasedEpoch++
	a.purchased = [2]*purchasedData{}
	a.purchasedScroll = [2]listScrollState{}
	a.searches = map[route]*searchData{}
	a.square = squareState{gen: a.square.gen + 1}
	a.load(a.route)
	a.loadHome()
	if prof == nil {
		return
	}
	a.loadLiked(prof.UserID)
	a.loadMine(prof.UserID)
}

func (a *app) openLogin() {
	a.openLoginChannel(false)
}

func (a *app) openLoginChannel(wechat bool) {
	if a.accountRestore.loading && a.accountRestore.boot {
		// Choosing a fresh login must still finish startup if the QR is later dismissed.
		applyLoginProfile(a, nil)
	}
	a.accountRestore.gen++
	a.accountRestore.loading = false
	a.accountRestore.boot = false
	qqmusic.CancelQR(a.login.key)
	a.login = loginState{open: true, gen: a.login.gen + 1, wechat: wechat}
	gen := a.login.gen
	begin := beginLoginQR
	if wechat {
		begin = beginWechatLoginQR
	}
	go func() {
		key, err := begin()
		var code *ui.Bitmap
		if err == nil {
			var png []byte
			png, err = qqmusic.QRImage(key)
			if err == nil {
				code, err = ui.DecodeBitmap(png)
				if err != nil {
					err = &qqmusic.LoginError{Step: "qr-image", Err: err}
				}
			}
		}
		a.post(func() {
			if a.acceptLoginQR(gen, key, code, err) {
				a.pollLogin(gen, key)
			}
		})
	}()
}

// acceptLoginQR applies a worker result on the main thread before polling starts.
func (a *app) acceptLoginQR(gen int, key string, code *ui.Bitmap, err error) bool {
	if gen != a.login.gen || !a.login.open {
		qqmusic.CancelQR(key)
		return false
	}
	if err != nil {
		a.login.err = qqmusic.LoginErrorMessage(err)
		return false
	}
	a.login.key, a.login.code, a.login.status, a.login.err = key, code, qqmusic.QRWaiting, ""
	return true
}

// pollLogin asks every two seconds whether the code was scanned, until the
// login ends or the dialog closes.
func (a *app) pollLogin(gen int, key string) {
	go func() {
		for {
			time.Sleep(2 * time.Second)
			code, msg, name, avatar, err := qqmusic.QRCheck(key)
			var prof *qqmusic.Profile
			if code == qqmusic.QRConfirmed {
				prof, err = qqmusic.Account()
				if err == nil {
					err = qqmusic.SaveSession()
				}
			}
			done := make(chan bool, 1)
			a.post(func() {
				l := &a.login
				if gen != l.gen || !l.open {
					done <- true
					return
				}
				switch {
				case err != nil:
					l.err = qqmusic.LoginErrorMessage(err)
				case code == qqmusic.QRConfirmed:
					if prof == nil {
						l.err = "未能获取 QQ 音乐账号，请刷新二维码"
						break
					}
					l.status, l.finished = code, true
					a.signedIn(prof)
					a.closeLoginSoon(gen)
				case code == qqmusic.QRExpired || code == qqmusic.QRWaiting || code == qqmusic.QRScanned:
					l.status = code
					if name != "" {
						l.scanner, l.avatar = name, avatar
					}
				default:
					l.err = msg
					if l.err == "" {
						l.err = "登录失败，请稍后再试"
					}
				}
				done <- l.status == qqmusic.QRExpired || l.finished || l.err != ""
			})
			if <-done {
				return
			}
		}
	}()
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.post(func() {
			if gen == a.login.gen {
				a.login.open = false
			}
		})
	}()
}

func (a *app) signOut() {
	if a.login.key != "" {
		qqmusic.CancelQR(a.login.key)
		a.login.key = ""
	}
	a.login.gen++
	qqmusic.Logout()
	a.signedIn(nil)
}

// loginDialog shows the selected QQ or WeChat QR code.
func (a *app) loginDialog() {
	p := a.pal
	l := &a.login
	open := a.viewToggle(&l.open)
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(radixInk.Alpha(0.35)))
		panel.Key("login").Style(style.Width(340), style.Padding(28, 28, 26, 28), style.Radius(22), style.Gap(6), style.Align(style.Center),
			style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline),
			style.Shadow(style.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: radixInk.Alpha(0.4)}),
			style.Enter(style.Scale(0.94)), style.Exit(style.Scale(0.96)),
			ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true}))
		ui.Dynamic(func() {
			a.viewRevision()
			channel := "QQ"
			if l.wechat {
				channel = "微信"
			}
			title, sub := "扫码登录", "打开"+channel+"，扫一扫登录"
			switch {
			case l.finished:
				title, sub = "登录成功", "欢迎回来，"+a.profileName()
			case l.err != "":
				title, sub = "登录失败", l.err
			case l.status == qqmusic.QRScanned:
				title, sub = "扫描成功", "请在手机上确认登录"
			case l.status == qqmusic.QRExpired:
				sub = "二维码已失效"
			}
			ui.Text(title).Style(style.FontSize(20), style.FontWeight(700))
			if !l.finished {
				kind := 0
				if l.wechat {
					kind = 1
				}
				segmented(&kind, func() {
					a.openLoginChannel(kind == 1)
					a.refreshView()
				}, "QQ", "微信")
			}
			ui.Text(sub).Style(style.Width(284), style.MaxLines(3), style.FontSize(13), style.TextColor(p.muted), style.TextAlign(style.Center), style.Margin(0, 0, 14, 0))

			ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(16), style.Background(radixPaper), style.BorderWidth(1), style.BorderColor(p.hairline)).Children(func() {
				if l.code != nil {
					code := l.code
					opacity := float32(1)
					if l.status == qqmusic.QRScanned || l.status == qqmusic.QRExpired || l.finished || l.err != "" {
						opacity = 0.12
					}
					ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Opacity(opacity)).
						Children(func() { ui.Image(code).Fit(ui.Contain).Style(style.Width(style.Fill), style.Height(style.Fill)) })
				} else if l.err == "" {
					// On white whatever the appearance, as the code is.
					s := shimmer{base: radixBlack(3), sheen: radixBlack(1)}.in()
					qrSkeleton(s, 14).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
				}
				ui.Column().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
					switch {
					case l.status == qqmusic.QRExpired || l.err != "":
						pillButton(iconRepeat, "刷新二维码", p.accent, p.onAccent).OnClick(a.action(func() {
							a.openLoginChannel(l.wechat)
						}))
					case l.finished || l.status == qqmusic.QRScanned:
						if l.avatar != "" {
							pic := ui.Box().Style(style.Width(72), style.Height(72)).Style(style.Radius(36), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -4, Color: radixInk.Alpha(0.3)}))
							pic.Children(func() { a.coverFill(l.avatar, 160, 36) })
						}
						if l.scanner != "" {
							ui.Text(l.scanner).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(radixSage(false, 12)))
						}
					}
				})
			})
		})
	})

	ui.Watch(open.Get, func(on, _ bool) {
		if !on && l.key != "" {
			qqmusic.CancelQR(l.key)
			l.key = ""
		}
	})
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Nickname
}

func (a *app) accountMenuOpen() *ui.Signal[bool] {
	if a.accountOpen == nil {
		a.accountOpen = ui.NewSignal(false)
	}
	return a.accountOpen
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or sign out, or a way to sign in.
func (a *app) accountRow(glide *hoverGlideTarget) {
	c := ui.Current()
	p := a.pal
	b := ui.ButtonBase().Key("account").Style(style.Height(40), style.Padding(0, 8, 0, 8), style.Gap(10), style.Radius(10), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false)
	open := a.accountMenuOpen()
	glide.bind(b, open.Get, func() bool { return true })
	b.Style(style.Background(func() style.Color {
		if open.Get() {
			return a.sidebarColors(c).accountOpenBg
		}
		return style.Transparent
	}))
	sidebarForeground(b, p, p.muted, true)
	if a.profile == nil {
		status := "未登录"
		if a.accountRestore.loading {
			status = "正在恢复登录"
		} else if a.accountRestore.failed {
			status = "登录恢复失败"
		}
		b.Label("账户").Expanded(open.Get).Children(func() {
			ui.Box().Style(style.Width(26), style.Height(26)).Style(style.Radius(13), style.Background(p.press), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconUser).Style(style.Width(14), style.Height(14))
			})
			ui.Text(status).Style(style.FontSize(13), style.FontWeight(500), style.Grow(1))
			ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.faint))
		})
		b.OnClick(func() {
			open.Set(!open.Peek())
		})
		a.accountMenu(b, open)
		return
	}
	prof := a.profile
	b.Label(prof.Nickname).Expanded(open.Get).Children(func() {
		a.avatar(prof.AvatarURL, 26, p.press)
		ui.Text(prof.Nickname).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
		ui.Icon(iconUpDown).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.faint))
	})
	b.OnClick(func() {
		open.Set(!open.Peek())
	})
	a.accountMenu(b, open)
}

// accountMenu drops up from the account row, as wide as it, in the colors
// of the volume popover: the listener's own page and signing out.
func (a *app) accountMenu(row ui.Element, open *ui.Signal[bool]) {
	pop := popoverColors(a.pal.dark)
	motion := ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 120 * time.Millisecond,
		Pose:         true,
		Opacity:      true,
	})
	ui.PopoverBase(row, open, func(panel ui.Element) {
		panel.Key("account-menu").Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户").
			Style(style.Enter(style.Y(4), style.Opacity(0)), motion)
		// PopoverBase retires the layer's children separately. Give the
		// surface an exit so its contents leave together with its background.
		ui.Column().Style(style.Width(style.Fill), style.Padding(5), style.Gap(1), style.Radius(12),
			style.Background(pop.fill), style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Spread: -4, Color: radixInk.Alpha(0.2)}),
			style.Exit(style.Y(4), style.Opacity(0)), motion).Children(func() {
			first, last := a.accountMenuItems(open, pop.edge)
			if row.FocusVisible() {
				first.AutoFocus()
				return
			}
			// A pointer opening gives the menu the keyboard without highlighting an item.
			panel.TabStop(false).FocusRing(false).AutoFocus().OnKey(func(ev ui.KeyEvent) bool {
				if !panel.Focused() || ev.Mods != 0 {
					return false
				}
				switch ev.Key {
				case ui.KeyDown, ui.KeyHome, ui.KeyTab, ui.KeyEnter, ui.KeySpace:
					first.Focus()
				case ui.KeyUp, ui.KeyEnd:
					last.Focus()
				default:
					return false
				}
				return true
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: style.Start, Offset: 6, MatchWidth: true})
}

func (a *app) accountMenuItems(open *ui.Signal[bool], edge style.Color) (first, last ui.Element) {
	if a.profile != nil {
		home := a.menuItem(iconUser, "我的主页", "").OnClick(func() {
			open.Set(false)
			a.open(route{page: pageUser, id: a.profile.UserID})
		})
		ui.Box().Style(style.Height(0.5), style.Margin(4, 8), style.Background(edge))
		exit := a.menuItem(iconSignOut, "退出登录", "").OnClick(a.action(func() {
			open.Set(false)
			a.signOut()
		}))
		return home, exit
	}
	r := a.accountRestore
	if r.err != "" {
		ui.Text(r.err).Style(style.FontSize(12), style.TextColor(a.pal.muted), style.MaxLines(5), style.Margin(6, 8))
	}
	if (r.failed || r.loading) && !r.rescan {
		retry := a.menuItem(iconRepeat, "重试恢复登录", "").Disabled(r.loading).OnClick(a.action(func() {
			open.Set(false)
			a.startAccountRestore(false)
		}))
		if !r.loading {
			first = retry
		}
	}
	label := "登录 QQ 音乐"
	if r.rescan {
		label = "重新扫码登录"
	}
	scan := a.menuItem(iconUser, label, "").OnClick(a.action(func() {
		open.Set(false)
		a.openLogin()
	}))
	if !first.Valid() {
		first = scan
	}
	return first, scan
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(style.Height(30), style.Padding(0, 8, 0, 8), style.Gap(9), style.Radius(7), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false)
	b.Style(style.Hover(style.Background(p.press)), style.FocusVisible(style.Background(p.press)))
	b.Children(func() {
		ui.Icon(icon).Style(style.Width(15), style.Height(15)).Style(style.TextColor(p.muted))
		ui.Text(label).Style(style.FontSize(13), style.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(style.FontSize(12), style.TextColor(p.faint))
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them.
func (a *app) myPlaylists(title string, lists []qqmusic.Playlist, mine bool, collapsed *bool, allowHover bool, glide *hoverGlideTarget) {
	if len(lists) == 0 {
		return
	}
	p := a.pal
	expanded := ui.NewSignal(!*collapsed)
	ui.Row().Key(title).Style(style.Align(style.Center), style.Margin(18, 4, 6, 6)).Children(func() {
		b := ui.ButtonBase().Key("toggle").Style(style.Grow(1), style.Height(26), style.Padding(0, 4, 0, 4), style.Gap(6), style.Radius(6), style.Align(style.Center), style.Justify(style.Start)).Role(ui.RoleDisclosure).Label(title)
		b.OnClick(func() {
			*collapsed = !*collapsed
			expanded.Set(!*collapsed)
		})
		b.Expanded(expanded.Get)
		sidebarForeground(b, p, p.faint, allowHover)
		b.Children(func() {
			ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.Grow(1))
			ui.Icon(func() *ui.SVG {
				if expanded.Get() {
					return iconDown
				}
				return iconForward
			}).Style(style.Width(12), style.Height(12))
		})
		if mine {
			iconButton(iconPlus, 13, p.faint, "新建歌单").Style(style.Width(26), style.Height(26)).Style(style.Radius(6)).OnClick(a.action(func() {
				a.newPlaylist(nil)
			}))
		}
	})
	ui.Show(expanded, func() {
		for i := range lists {
			pl := &lists[i]
			selected := a.route.page == pagePlaylist && a.route.id == pl.ID && !a.nowPlaying
			b := ui.ButtonBase().Key(pl.ID).Style(style.Height(34), style.Padding(0, 7, 0, 7), style.Gap(10), style.Radius(8), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false).Label(pl.Name)
			glide.bind(b, func() bool { return selected }, func() bool { return allowHover })
			a.styleSidebarItem(b, selected, allowHover)
			b.Children(func() {
				a.cover(pl.Cover(), 80, 22, 5)
				ui.Text(pl.Name).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			if mine && pl.SpecialType != 5 {
				b.ContextMenu(func(m *ui.Menu) {
					m.Item("重命名…").OnClick(a.action(func() {
						a.startRename(pl)
					}))
					m.Separator()
					m.Item("删除歌单…").OnClick(a.action(func() {
						a.confirmDelete(pl)
					}))
				})
			} else if !mine {
				b.ContextMenu(func(m *ui.Menu) {
					m.Item("取消收藏…").OnClick(a.action(func() {
						a.confirmUnfavorite(pl)
					}))
				})
			}
			b.OnClick(func() {
				a.open(route{page: pagePlaylist, id: pl.ID})
			})
		}
	})
}
