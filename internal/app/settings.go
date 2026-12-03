package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	// QuitOnClose exits the app when the main window is closed; otherwise
	// it stays available from the tray or Dock.
	QuitOnClose bool `json:"quitOnClose"`
	// Notch shows the quick player around the notch: the listener turns
	// it on.
	Notch bool `json:"notch"`
	// DesktopLyrics enables the independent floating lyrics panel.
	DesktopLyrics         bool    `json:"desktopLyrics"`
	DesktopLyricsLocked   bool    `json:"desktopLyricsLocked"`
	DesktopLyricsFontSize float32 `json:"desktopLyricsFontSize,omitempty"`
	// DesktopLyricsDoubleLine previews the next sentence for Chinese lyrics.
	DesktopLyricsDoubleLine bool `json:"desktopLyricsDoubleLine,omitempty"`
	// DesktopLyricsColor is the original lyric color; empty keeps the white palette.
	DesktopLyricsColor string `json:"desktopLyricsColor,omitempty"`
	// TaskbarLyrics embeds a separate compact lyric view in the Windows taskbar.
	TaskbarLyrics bool `json:"taskbarLyrics,omitempty"`
	// TaskbarLyricsHideCover hides the album artwork beside taskbar lyrics.
	TaskbarLyricsHideCover bool `json:"taskbarLyricsHideCover,omitempty"`
	// TaskbarLyricsMaterial selects white or acrylic (also when empty) for the song panel.
	TaskbarLyricsMaterial string `json:"taskbarLyricsMaterial,omitempty"`
	// LyricsMode keeps the preferred location independently of its enabled state.
	LyricsMode string `json:"lyricsMode,omitempty"`
	// NotchActivity shows the cover and the music's levels beside the
	// notch while music plays, which hides the menu bar there.
	NotchActivity bool `json:"notchActivity"`
	// NotchVirtual keeps a notch of the app's own showing at the top of a
	// display without one; else it shows only while the pointer asks.
	NotchVirtual bool `json:"notchVirtual"`
	// NotchGreeted says the notch showed itself, once, as the first song
	// played (greet).
	NotchGreeted bool `json:"notchGreeted"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// SidebarMaterial selects solid or the platform's available translucent materials.
	SidebarMaterial string `json:"sidebarMaterial,omitempty"`
	// Smoke makes the progress bars comets trailing smoke as music plays,
	// for a few percent of a core: the listener turns it on.
	Smoke bool `json:"smoke"`
	// ProgressEffect selects the progress bar's look. Empty keeps the old
	// Smoke choice when reading settings saved before the effect selector.
	ProgressEffect string `json:"progressEffect,omitempty"`
	// LyricsStage shows lyrics on the stage, Folia's style, in Now
	// Playing, rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// LyricsFontSize is the scrolling lyrics' size; zero keeps the original size.
	LyricsFontSize float64 `json:"lyricsFontSize,omitempty"`
	// LyricsFont is the lyric font family; empty follows the app's default.
	LyricsFont string `json:"lyricsFont,omitempty"`
	// StageStyle is how the stage sets its lyrics (stageStyles): empty for
	// Folia's classic, or the id of another of its visualizers.
	StageStyle string `json:"stageStyle,omitempty"`
	// StageSparks throws sparks off each word on the stage as it is sung,
	// whatever its style.
	StageSparks bool `json:"stageSparks,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// PlaybackFade smooths pause, resume and application shutdown.
	PlaybackFade bool `json:"playbackFade"`
	// Normalize is the old volume-balance switch, kept so installs saved
	// before the mode selector can still be read.
	Normalize bool `json:"volumeBalance"`
	// VolumeBalance selects how far QQ's measured loudness is lifted.
	VolumeBalance string `json:"volumeBalanceMode,omitempty"`
	// HotComments shows a song's hot comments in its quiet parts, in
	// place of the lyrics (quietComment): the listener turns it on.
	HotComments bool `json:"hotComments"`
	// Fog is the old backdrop switch, kept for settings saved before the selector.
	Fog bool `json:"fog"`
	// BackdropStyle selects how Now Playing paints the cover behind it.
	BackdropStyle string `json:"backdropStyle,omitempty"`
	// AppIcon is where the app's icon shows on macOS (appIcons); elsewhere
	// it is always in the notification area.
	AppIcon string `json:"appIcon"`
	// Captions writes down episodes as they play, for their captions,
	// once the listener has downloaded the model.
	Captions bool `json:"captions"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB int `json:"cacheMB"`
	// CacheDir is the chosen parent of the dedicated Lilt song cache;
	// empty uses the platform's cache directory.
	CacheDir string `json:"cacheDir,omitempty"`
	// PendingCacheDir is migrated and applied before playback on the next launch.
	// A pointer to an empty string means restore the platform's default.
	PendingCacheDir *string `json:"pendingCacheDir,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory    []string  `json:"searchHistory,omitempty"`
	AutoCheckUpdates *bool     `json:"autoCheckUpdates,omitempty"`
	LastUpdateCheck  time.Time `json:"lastUpdateCheck,omitempty"`

	path string // where they were loaded from, and are saved to
}

func defaultSettings() settings {
	return settings{NotchActivity: true, Quality: "exhigh", Appearance: "system", SidebarMaterial: "acrylic", Volume: 0.8, PlaybackFade: true, Normalize: true, AppIcon: "dock-and-menubar", CacheMB: 2048, Captions: true}
}

func (s settings) autoCheckUpdates() bool {
	return s.AutoCheckUpdates == nil || *s.AutoCheckUpdates
}

const (
	volumeBalanceOff      = "off"
	volumeBalanceQuiet    = "quiet"
	volumeBalanceStandard = "standard"
	volumeBalanceHigh     = "high"
)

var volumeBalances = []struct{ id, label string }{
	{volumeBalanceOff, "关闭"},
	{volumeBalanceQuiet, "安静"},
	{volumeBalanceStandard, "标准"},
	{volumeBalanceHigh, "高音量"},
}

func (s settings) volumeBalance() string {
	switch s.VolumeBalance {
	case volumeBalanceOff, volumeBalanceQuiet, volumeBalanceStandard, volumeBalanceHigh:
		return s.VolumeBalance
	}
	if s.Normalize {
		return volumeBalanceStandard
	}
	return volumeBalanceOff
}

func (s *settings) setVolumeBalance(mode string) {
	s.VolumeBalance = mode
	s.Normalize = mode != volumeBalanceOff
}

const (
	progressStandard = "standard"
	progressSmoke    = "smoke"
	progressSquiggly = "squiggly"
)

var progressEffects = []struct{ id, label string }{
	{progressStandard, "标准"},
	{progressSmoke, "烟雾"},
	{progressSquiggly, "波浪"},
}

func (s settings) progressEffect() string {
	switch s.ProgressEffect {
	case progressStandard, progressSmoke, progressSquiggly:
		return s.ProgressEffect
	}
	if s.Smoke {
		return progressSmoke
	}
	return progressStandard
}

func (s *settings) setProgressEffect(effect string) {
	s.ProgressEffect = effect
	s.Smoke = effect == progressSmoke
}

const (
	backdropFrosted = "frosted"
	backdropFlow    = "flow"
	backdropFog     = "fog"
)

var backdropStyles = []struct{ id, label string }{
	{backdropFrosted, "关闭"},
	{backdropFlow, "流光"},
	{backdropFog, "烟雾"},
}

func (s settings) backdropStyle() string {
	switch s.BackdropStyle {
	case backdropFrosted, backdropFlow, backdropFog:
		return s.BackdropStyle
	}
	if s.Fog {
		return backdropFog
	}
	return backdropFrosted
}

func (s *settings) setBackdropStyle(style string) {
	s.BackdropStyle = style
	s.Fog = style == backdropFog
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// oldName is the QQ fork's name before Lilt; NetEase data stays separate.
const oldName = "MyGo QQ 音乐"

// moveOldData moves the user data and the song cache kept under oldName to
// the directories of the app's name, unless those hold something already:
// the login, settings and where playback was left go on. It must run before
// anything reads them.
func moveOldData() {
	previous := oldName
	if strings.HasSuffix(mygo.App.Name(), " Dev") {
		previous += " Dev"
	}
	for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathCache} {
		dir, err := mygo.App.Path(name)
		if err != nil {
			continue
		}
		moveDir(filepath.Join(filepath.Dir(dir), previous), dir)
	}
}

// moveDir moves the directory old to dir when dir is empty, as Path made
// it, and old exists.
func moveDir(old, dir string) {
	if old == dir {
		return
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
		return
	}
	if _, err := os.Stat(old); err != nil {
		return
	}
	if os.Remove(dir) == nil {
		if err := os.Rename(old, dir); err != nil {
			os.MkdirAll(dir, 0o700)
		}
	}
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	s := defaultSettings()
	if path, err := settingsPath(); err == nil {
		if b, err := os.ReadFile(path); err == nil {
			json.Unmarshal(b, &s)
		}
		s.path = path
		s.readLegacyUpdateSettings()
	}
	s.normalizeLyrics()
	return s
}

func (s *settings) readLegacyUpdateSettings() {
	if s.AutoCheckUpdates != nil && !s.LastUpdateCheck.IsZero() {
		return
	}
	var legacy struct {
		AutomaticChecks *bool     `json:"automaticChecks"`
		LastCheck       time.Time `json:"lastCheck"`
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(s.path), "updater.json"))
	if err != nil || json.Unmarshal(data, &legacy) != nil {
		return
	}
	if s.AutoCheckUpdates == nil {
		s.AutoCheckUpdates = legacy.AutomaticChecks
	}
	if s.LastUpdateCheck.IsZero() {
		s.LastUpdateCheck = legacy.LastCheck
	}
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	path := s.path
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// sidebarVibrancy keeps the Windows material choice across launches while
// preserving the platform's sidebar material elsewhere.
func (s settings) sidebarVibrancy() mygo.Vibrancy {
	if s.SidebarMaterial == "solid" && (runtime.GOOS == "windows" || runtime.GOOS == "darwin") {
		return mygo.VibrancyNone
	}
	if runtime.GOOS != "windows" {
		return mygo.VibrancySidebar
	}
	switch s.SidebarMaterial {
	case "mica":
		return mygo.VibrancyMica
	default:
		return mygo.VibrancyAcrylic
	}
}

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// qualityLevels maps stream levels to their settings labels.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res（FLAC）"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}
