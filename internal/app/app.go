package app

import (
	"context"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
	"lilt/internal/qqmusic"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	pagePurchased
	pageSettings
	pageSongShelf
	pageSquare
)

type route struct {
	page pageKind
	// id is the playlist, artist, album, user or podcast the page shows.
	id int64
	// query and kind are what a search page searched for.
	query string
	kind  qqmusic.SearchType
	// tab selects singles or albums on the purchased music page.
	tab int
	// A recommendation detail keeps the snapshot it opened, even after a refresh.
	shelf *qqmusic.SongShelf
}

// pageScrollState belongs to one route; MyGo's list and scroll state keep stable identities.
type pageScrollState struct {
	tracks listScrollState
	scroll *ui.ScrollState
}

func (a *app) pageState() *pageScrollState {
	if a.pageStates == nil {
		a.pageStates = make(map[route]*pageScrollState)
	}
	state := a.pageStates[a.route]
	if state == nil {
		state = &pageScrollState{scroll: ui.NewScrollState()}
		a.pageStates[a.route] = state
	}
	return state
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
// sessionWrites owns the synchronized state of its persistence worker.
type app struct {
	viewChanges   *ui.Signal[uint64]
	artChanges    *ui.Signal[uint64]
	win           *mygo.Window
	notch         *notch
	desktopLyrics *desktopLyrics
	taskbarLyrics *taskbarLyrics
	thumbnailBar  thumbnailBar
	tray          *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art           *artCache
	pl            *player.Player
	pal           palette

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	profile        *qqmusic.Profile
	mine, saved    []qqmusic.Playlist // the listener's playlists: made, and saved
	recPlaylists   []qqmusic.Playlist // playlists picked for the listener by the home feed
	songShelves    *songShelfData
	shelfPagers    map[*qqmusic.SongShelf]*songShelfPager
	login          loginState
	accountRestore accountRestoreState
	accountOpen    *ui.Signal[bool] // the dropdown of the account row shows
	naming         nameDialog       // the name of a playlist asked for
	deleting       deleteDialog     // whether to delete a playlist, asked
	liked          map[int64]bool   // the songs the listener likes
	likeGen        map[int64]int
	likedAlbums    *likedAlbumData
	likedScroll    likedScrollState
	toast          string   // a message to show once
	picked         pickedUp // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms map[int64]bool
	programLikeGen               map[int64]int

	daily         []qqmusic.Track
	dailySpin     spinState          // the record on the daily card
	dailyBars     barState           // the bars on its play button
	dailyBackdrop dailyBackdropCache // cached shader backdrop for the home daily card
	featured      []qqmusic.Playlist
	charts        []qqmusic.Playlist
	homeErr       string
	homeLoading   bool
	homeAt        time.Time // when what the home page shows was asked for
	homeGen       int
	homeCache     homeCacheState
	homeWriter    homeCacheWriter
	square        squareState

	playlists       map[int64]*qqmusic.Playlist
	playlistLRU     []int64
	plSynced        map[int64]bool
	plSyncedAt      map[int64]time.Time
	plStale         map[int64]bool
	refreshingPl    map[int64]bool
	plGen           map[int64]int
	plEpoch         int
	playAfterPl     map[int64]bool
	loadingPl       map[int64]bool
	plErr           map[int64]string
	postFn          func(func()) // test hook for main-thread callbacks without a window
	artists         map[int64]*artistData
	artistTab       int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums          map[int64]*albumData
	users           map[int64]*userData
	podcasts        map[int64]*podcastData
	podcastTab      *podcastTab // the podcasts tab's lists
	purchased       [2]*purchasedData
	purchasedScroll [2]listScrollState
	purchasedEpoch  int
	purchasedWrites [2]purchasedCacheWriter
	// Each page keeps its place when navigating or while Now Playing covers it.
	pageStates map[route]*pageScrollState
	navScroll  *ui.ScrollState

	mineCollapsed, savedCollapsed bool

	query         string
	searchBox     ui.Element
	searchDraft   *ui.Signal[string]
	historyScroll *ui.ScrollState
	searches      map[route]*searchData // the results of each search, by its page
	searched      route                 // the search last shown, which the sidebar goes back to
	suggestions   suggestState          // what the search field's query may be after

	nowPlaying  bool
	npView      *nowPlayingState
	npOpen      bool    // Now Playing as it last showed: open or not
	npT         float32 // how far open Now Playing last showed, 0 to 1
	npShift     float32 // how far down it showed while pulled
	npPull      float32 // how far the pointer has pulled it down
	npHeld      bool    // whether the pointer is pulling it
	npStill     bool    // reduced motion: fade in place
	npFrom      ui.Rect // the player bar's cover, which it grows out of
	npPane      int     // paneLyrics, paneQueue, paneStage, paneComments, paneProgram or paneCaptions
	npPaneTop   float32 // how far the cover beside the pane starts below its top
	lyricScroll *ui.ScrollState
	lyricAt     int
	lyricBrowse bool // the listener scrolled the lyrics: they stay put until told to follow again
	lyricResume bool // re-anchor following lyrics after the window restores its layout
	lyricTrack  int64
	lyricSize   float32   // size used for the preceding lyrics layout
	lyricFont   string    // font used for the preceding lyrics layout
	lyricSizeAt time.Time // frame in which the lyrics changed size
	queueList   *ui.ScrollState
	queueAt     int // the row of the queue pane last scrolled to, -1 while it is hidden
	comments    commentState
	tabCount    rollState // the count on the comments' tab, as it rolls

	stageStyleOpen    bool // the stage's effect menu shows
	lyricsSizeOpen    bool // the scrolling lyrics' size popover shows
	lyricsSizeDirty   bool // lyric size changed while dragging and awaits release to save
	lyricsSizeTrigger ui.Element

	queueOpen    bool // the player bar's floating queue shows
	queuePopup   *ui.ScrollState
	queuePopupAt int // the floating queue's last followed row, reset when opened

	fmMode        int    // the FM mode chosen, in fmModes
	radioStarting string // the radio asked for its first songs, or ""

	scrub      float64
	scrubbing  bool
	volume     float64
	volumeOpen bool // the volume popover of the player bar shows
	mutedFrom  float64

	rowBars          barState
	activePageScroll *ui.Signal[*ui.ScrollState]
	collectionTabs   *ui.Animated
	barScrub         scrubState
	npScrub          scrubState
	backdropCache    backdropCache // the backdrop of Now Playing, as last painted
	npArt            *artwork      // the cover whose colors Now Playing shows
	npCoverState     coverState    // the cover of Now Playing, as it is tilted and flicked
	wallState        wallState     // the wall of the queue's covers, as it is dragged
	quiet            quietState    // the quiet parts of the song playing, for its hot comments
	captions         captionState  // the episode playing's captions, and the model that writes them
	sig              playerSig
	quitting         bool

	settings                      settings
	settingsWin                   *mygo.Window
	settingsPane                  ui.Element
	cacheUsed                     int64  // the bytes the song cache takes, -1 until measured
	cacheDirError                 string // a directory selection that could not be applied
	cacheMoving                   bool
	cacheMoveDone, cacheMoveTotal int64
	cacheMovePhase                cacheMovePhase
	cacheMoveTarget               string
	cacheMoveCancel               context.CancelFunc
	cacheMoveEpoch                uint64
	cacheMoveTimer                *time.Timer
	deferredCacheCleanups         []deferredCacheCleanup
	lastActiveCachePath           string
	update                        appUpdate

	restored      bool // playback picked up where it was left
	sessionWrites sessionWriter
	sessionDue    bool // a save of the session is due
}

// viewRevision makes a binding follow changes to main-thread app data.
func (a *app) viewRevision() uint64 {
	if a.viewChanges == nil {
		a.viewChanges = ui.NewSignal(uint64(0))
	}
	return a.viewChanges.Get()
}

func (a *app) refreshView() {
	if a.viewChanges != nil {
		a.viewChanges.Set(a.viewChanges.Peek() + 1)
	}
}

func (a *app) artRevision() uint64 {
	if a.artChanges == nil {
		a.artChanges = ui.NewSignal(uint64(0))
	}
	return a.artChanges.Get()
}

func (a *app) refreshArt() {
	if a.artChanges != nil {
		a.artChanges.Set(a.artChanges.Peek() + 1)
	}
}

func (a *app) action(fn func()) func() {
	return func() {
		fn()
		a.refreshView()
	}
}

// viewToggle binds a retained dialog or popover to its existing model flag.
func (a *app) viewToggle(value *bool) *ui.Signal[bool] {
	open := ui.NewSignal(*value)
	ui.Watch(func() bool {
		a.viewRevision()
		return *value
	}, func(v, _ bool) {
		open.Set(v)
	})
	ui.Watch(open.Get, func(v, _ bool) {
		if v != *value {
			*value = v
			a.refreshView()
		}
	})
	return open
}

// post runs fn on the main thread and redraws all windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.postFn != nil {
		a.postFn(a.action(fn))
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

// postArt runs fn on the main thread and redraws only windows that render
// artwork, avoiding desktop/taskbar lyric and settings redraw storms while
// browsing cover grids.
func (a *app) postArt(fn func()) {
	apply := func() {
		fn()
		a.refreshArt()
	}
	if a.postFn != nil {
		a.postFn(apply)
		return
	}
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		apply()
		invalidateWindow(a.win)
		if a.notch != nil && a.notch.win != nil {
			invalidateWindow(a.notch.win)
		}
		if d := a.taskbarLyrics; d != nil && d.visible && a.settings.TaskbarLyrics {
			if d.coverWin != nil {
				invalidateWindow(d.coverWin)
			} else if d.win != nil && a.settings.showTaskbarLyricsCover() {
				invalidateWindow(d.win)
			}
		}
		if d := a.taskbarLyrics; d != nil && d.controls != nil && d.controlsOpen {
			invalidateWindow(d.controls)
		}
	})
}

func (a *app) redraw() {
	a.refreshView()
	if a.win != nil {
		invalidateWindow(a.win)
	}
	if a.settingsWin != nil {
		invalidateWindow(a.settingsWin)
	}
	if a.notch != nil && a.notch.win != nil {
		invalidateWindow(a.notch.win)
		a.notch.refreshView()
	}
	if d := a.desktopLyrics; d != nil && d.win != nil && a.settings.DesktopLyrics {
		invalidateWindow(d.win)
		d.refreshView()
	}
	if d := a.taskbarLyrics; d != nil && d.win != nil && d.visible && a.settings.TaskbarLyrics {
		invalidateWindow(d.win)
		d.refreshView()
		if d.coverWin != nil {
			invalidateWindow(d.coverWin)
		}
	}
	if d := a.taskbarLyrics; d != nil && d.controls != nil && d.controlsOpen {
		invalidateWindow(d.controls)
	}
}

var invalidateWindow = (*mygo.Window).Invalidate

// Remember following before a hidden window can discard its scroll layout.
func (a *app) suspendMainWindow() {
	if !a.lyricBrowse {
		a.lyricResume = true
	}
}

// resumeMainWindow rebuilds playback UI from the audio clock instead of
// presenting the frame cached before minimization. Focus is also a resume
// signal: Wayland does not consistently report iconified/restored states.
func (a *app) resumeMainWindow() {
	if a.win != nil {
		if !a.lyricBrowse {
			a.lyricResume = true
		}
		a.refreshView()
		invalidateWindow(a.win)
	}
}

// playerChanged keeps every window in sync, including seeks while paused.
func (a *app) playerChanged() {
	a.retryCacheCleanupsOnPlaybackChange()
	a.syncThumbnailBar()
	if a.desktopLyrics != nil {
		a.desktopLyrics.revision++
	}
	if a.taskbarLyrics != nil {
		a.taskbarLyrics.revision++
		a.taskbarLyrics.syncCoverWindow()
	}
	a.keepSession()
	a.syncCaptions()
	a.redraw()
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// canHideOnClose requires a way to bring the hidden main window back.
func (a *app) canHideOnClose() bool {
	return runtime.GOOS == "darwin" || a.tray != nil
}

// Breeze can clip KDE's window decoration SVGs when GTK uses the theme's
// fixed background size. Fit the images within MyGo's native buttons,
// keeping the theme's icons and states as well as GTK's window actions.
const linuxWindowButtonsCSS = `headerbar.mygo-window-controls button.titlebutton {
	background-size: contain;
}`

// Run runs the app until it quits.
func Run() error {
	// Starting the app again, as from its shortcut while it plays from the
	// tray, hands the launch over to the instance already running, which
	// opens its window again, instead of running a second app beside it.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	// MyGo loads this sheet when GTK starts and reports any parse error.
	mygo.Theme.SetGTKCSS(linuxWindowButtonsCSS)
	moveOldData()
	a := &app{
		homeLoading: true,
		playlists:   map[int64]*qqmusic.Playlist{},
		loadingPl:   map[int64]bool{},
		plErr:       map[int64]string{},
		artists:     map[int64]*artistData{},
		albums:      map[int64]*albumData{},
		users:       map[int64]*userData{},
		podcasts:    map[int64]*podcastData{},
		podcastTab:  &podcastTab{},
		searches:    map[route]*searchData{},
		lyricAt:     -1,
		queueAt:     -1,
		cacheUsed:   -1,
	}
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		a.startUpdateChecks()
		a.settings.applyAppearance()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.postArt)
		a.pl = player.New(a.post)
		a.pl.Quality = func() string { return a.settings.Quality }
		a.pl.Normalize = func() string { return a.settings.volumeBalance() }
		a.pl.PlaybackFade = func() bool { return a.settings.PlaybackFade }
		a.pl.Cache = newSongCache(a.settings)
		a.art.disk = a.pl.Cache
		a.pl.Changed = a.playerChanged
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		vibrancy := a.settings.sidebarVibrancy()
		solidSidebar := runtime.GOOS == "windows" && vibrancy == mygo.VibrancyNone
		if solidSidebar {
			// Windows needs material support at creation to switch back to a backdrop later.
			vibrancy = mygo.VibrancyAcrylic
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             vibrancy,
			Hidden:               solidSidebar,
			BackgroundColor:      "light-dark(#fbfdfc, #101211)",
			Content:              ui.View(a.view),
		})
		if runtime.GOOS == "windows" {
			a.thumbnailBar.set = a.win.SetThumbBar
			a.thumbnailBar.dark = taskbarUsesDarkTheme
			a.thumbnailBar.offTheme = mygo.Theme.OnUpdated(a.syncThumbnailBar)
			a.syncThumbnailBar()
		}
		if solidSidebar {
			a.win.SetVibrancy(mygo.VibrancyNone)
			a.win.OnReadyToShow(a.win.Show)
		}
		a.setMenu()
		a.boot()
		a.startPendingCacheMigration()
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.win.OnShow(a.syncDock)
		a.win.OnShow(a.resumeMainWindow)
		a.win.OnHide(a.syncDock)
		a.win.OnHide(a.suspendMainWindow)
		a.win.OnMinimize(a.suspendMainWindow)
		a.win.OnRestore(a.resumeMainWindow)
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(func() {
			a.freshenHome()
			a.resumeMainWindow()
		})
		a.applyTray()
		a.syncDesktopLyrics()
		a.syncTaskbarLyrics()
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window follows the listener's choice. Without a tray
		// or Dock to bring it back, closing it always quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			a.mainWindowClose(e, a.win.Hide, mygo.App.Quit)
		})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		if a.thumbnailBar.offTheme != nil {
			a.thumbnailBar.offTheme()
			a.thumbnailBar.offTheme = nil
		}
		if a.desktopLyrics != nil {
			a.desktopLyrics.destroy()
		}
		if a.taskbarLyrics != nil {
			a.taskbarLyrics.destroy()
		}
		a.settings.Volume = a.volume
		a.settings.save()
		a.saveSession()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	// The event loop has stopped: no UI callbacks can start another track.
	// This also runs before an updater relaunch releases the process.
	mygo.App.OnQuit(a.finishAudio)
	mygo.App.OnWindowAllClosed(func() {})
	// The Dock icon's click, and the launch another instance handed over
	// above, as the shortcut's while the window hides in the tray.
	mygo.App.OnActivate(func(bool) { a.showMain() })
	mygo.App.OnSecondInstance(func([]string, string) { a.showMain() })
	return mygo.App.Run()
}
