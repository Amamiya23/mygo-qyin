package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// Choosing how the main panel closes updates and saves the choice in both directions.
func TestQuitOnCloseSettings(t *testing.T) {
	a := newTestApp()
	a.tray = &mygo.Tray{} // A successfully created tray makes hiding available.
	a.settings = defaultSettings()
	a.settings.QuitOnClose = false
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	keepRunning := "最小化到托盘"
	switch runtime.GOOS {
	case "darwin":
		keepRunning = "保持后台运行"
	case "linux":
		keepRunning = "隐藏到托盘"
	}
	for _, choice := range []struct {
		label       string
		quitOnClose bool
	}{
		{"退出应用", true},
		{keepRunning, false},
		{"退出应用", true},
	} {
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settings.QuitOnClose != choice.quitOnClose {
			t.Fatalf("after choosing %q, QuitOnClose = %t, want %t", choice.label, a.settings.QuitOnClose, choice.quitOnClose)
		}
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		restored := defaultSettings()
		restored.QuitOnClose = !choice.quitOnClose
		if err := json.Unmarshal(b, &restored); err != nil {
			t.Fatal(err)
		}
		if restored.QuitOnClose != choice.quitOnClose {
			t.Fatalf("after choosing %q, restored QuitOnClose = %t, want %t", choice.label, restored.QuitOnClose, choice.quitOnClose)
		}
	}
}

// Toggling playback fading saves the selected behavior for the next launch.
func TestPlaybackFadeSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	for _, want := range []bool{false, true, false} {
		if err := tt.Click("切换播放操作淡入淡出"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		restored := defaultSettings()
		if err := json.Unmarshal(b, &restored); err != nil {
			t.Fatal(err)
		}
		if a.settings.PlaybackFade != want || restored.PlaybackFade != want {
			t.Fatalf("playback fade: live=%t saved=%t, want %t", a.settings.PlaybackFade, restored.PlaybackFade, want)
		}
	}
}

// Choosing a volume-balance mode applies it to the current player and persists across launches.
func TestVolumeBalanceSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.setProgressEffect(progressSquiggly)
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	var applied []string
	a.pl.Normalize = func() string {
		mode := a.settings.volumeBalance()
		applied = append(applied, mode)
		return mode
	}
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	for _, choice := range []struct{ label, mode string }{
		{"关闭", volumeBalanceOff},
		{"高音量", volumeBalanceHigh},
		{"标准", volumeBalanceStandard},
		{"安静", volumeBalanceQuiet},
	} {
		before := len(applied)
		if err := tt.Click("选择音量平衡"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := a.settings.volumeBalance(); got != choice.mode {
			t.Fatalf("volume balance = %q, want %q", got, choice.mode)
		}
		if len(applied) <= before || applied[len(applied)-1] != choice.mode {
			t.Fatalf("current player did not apply volume balance %q: %v", choice.mode, applied)
		}
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		restored := defaultSettings()
		restored.Normalize = choice.mode != volumeBalanceOff
		if err := json.Unmarshal(b, &restored); err != nil {
			t.Fatal(err)
		}
		if got := restored.volumeBalance(); got != choice.mode {
			t.Fatalf("restored volume balance = %q, want %q", got, choice.mode)
		}
	}
}

// The old volume-balance switch becomes the standard mode when it was on.
func TestVolumeBalanceMigration(t *testing.T) {
	for _, tc := range []struct {
		legacy bool
		want   string
	}{
		{true, volumeBalanceStandard},
		{false, volumeBalanceOff},
	} {
		s := defaultSettings()
		s.VolumeBalance = ""
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"volumeBalance":%t}`, tc.legacy)), &s); err != nil {
			t.Fatal(err)
		}
		if got := s.volumeBalance(); got != tc.want {
			t.Fatalf("legacy switch %t selects %q, want %q", tc.legacy, got, tc.want)
		}
	}
}

// With NM_FRAMES set, saves migration overlays in both hosts and themes.
func TestSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, phase := range []cacheMovePhase{cacheMoveCopying, cacheMoveDone} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.pl.Cache = newSongCache(a.settings)
			a.route = route{page: pageSettings}
			a.cacheMovePhase, a.cacheMoving = phase, phase == cacheMoveCopying
			a.cacheMoveTarget = filepath.Join(t.TempDir(), "音乐缓存", "Lilt", "songs")
			a.cacheMoveDone, a.cacheMoveTotal = 42<<20, 100<<20
			state := "copying"
			if phase == cacheMoveDone {
				state = "done"
			}
			hosts := []struct {
				name          string
				view          func()
				width, height float32
			}{{"cache-float-" + state + "-" + theme + ".png", a.view, 960, 680}}
			if phase == cacheMoveCopying {
				hosts = append(hosts, struct {
					name          string
					view          func()
					width, height float32
				}{"settings-float-" + theme + ".png", a.settingsView, 560, 720})
			}
			for _, host := range hosts {
				tt := ui.NewTester(host.view, host.width, host.height)
				tt.SetScale(2)
				tt.SetDark(dark)
				tt.Frame()
				tt.Advance(time.Second)
				f, err := os.Create(filepath.Join(dir, host.name))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				closeErr := f.Close()
				if err != nil || closeErr != nil {
					t.Fatalf("write frame: %v, %v", err, closeErr)
				}
			}
		}
	}
}

// Switching between sidebar materials saves the chosen material for the next launch.
func TestSidebarMaterialSettings(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("desktop sidebar material settings")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	choices := []struct {
		label    string
		material string
		vibrancy mygo.Vibrancy
	}{
		{"Mica", "mica", mygo.VibrancyMica},
		{"纯色", "solid", mygo.VibrancyNone},
		{"亚克力", "acrylic", mygo.VibrancyAcrylic},
		{"Mica", "mica", mygo.VibrancyMica},
	}
	if runtime.GOOS == "darwin" {
		choices = []struct {
			label    string
			material string
			vibrancy mygo.Vibrancy
		}{
			{"纯色", "solid", mygo.VibrancyNone},
			{"系统材质", "sidebar", mygo.VibrancySidebar},
			{"纯色", "solid", mygo.VibrancyNone},
		}
	}
	for _, choice := range choices {
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settings.SidebarMaterial != choice.material {
			t.Fatalf("selected %q, want %q", a.settings.SidebarMaterial, choice.material)
		}
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		restored := defaultSettings()
		if err := json.Unmarshal(b, &restored); err != nil {
			t.Fatal(err)
		}
		if restored.SidebarMaterial != choice.material || restored.sidebarVibrancy() != choice.vibrancy {
			t.Fatalf("restored material %q (%q), want %q (%q)", restored.SidebarMaterial, restored.sidebarVibrancy(), choice.material, choice.vibrancy)
		}
	}
}

// Choosing a progress effect from the dropdown saves it across launches and replaces the old smoke-only choice.
func TestProgressEffectSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.setVolumeBalance(volumeBalanceHigh)
	if err := json.Unmarshal([]byte("{\"smoke\":true}"), &a.settings); err != nil {
		t.Fatal(err)
	}
	if got := a.settings.progressEffect(); got != progressSmoke {
		t.Fatalf("old smoke setting selects %q, want %q", got, progressSmoke)
	}
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	for _, choice := range []struct{ label, effect string }{
		{"波浪", progressSquiggly},
		{"标准", progressStandard},
		{"烟雾", progressSmoke},
		{"波浪", progressSquiggly},
	} {
		if err := tt.Click("选择进度条特效"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := a.settings.progressEffect(); got != choice.effect {
			t.Fatalf("after choosing %q, progress effect = %q, want %q", choice.label, got, choice.effect)
		}
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		restored := defaultSettings()
		if err := json.Unmarshal(b, &restored); err != nil {
			t.Fatal(err)
		}
		if got := restored.progressEffect(); got != choice.effect {
			t.Fatalf("after choosing %q, restored effect = %q, want %q", choice.label, got, choice.effect)
		}
		if restored.Smoke != (choice.effect == progressSmoke) {
			t.Fatalf("after choosing %q, saved smoke compatibility = %t", choice.label, restored.Smoke)
		}
	}
}

// The backdrop menu migrates legacy Fog and saves both fields for every selection.
func TestSettingsBackdropStyle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	if got := a.settings.backdropStyle(); got != backdropFrosted {
		t.Fatalf("default backdrop = %q, want %q", got, backdropFrosted)
	}
	for _, saved := range []string{`{"fog":true}`, `{"fog":true,"backdropStyle":"unknown"}`} {
		var legacy settings
		if err := json.Unmarshal([]byte(saved), &legacy); err != nil {
			t.Fatal(err)
		}
		if got := legacy.backdropStyle(); got != backdropFog {
			t.Fatalf("%s resolved to %q, want %q", saved, got, backdropFog)
		}
	}
	a.settings.Fog = true
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 900, 2000)
	for _, choice := range []struct{ label, style string }{
		{"流光", backdropFlow}, {"烟雾", backdropFog}, {"关闭", backdropFrosted},
	} {
		if err := tt.Click("选择动态背景"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var restored settings
		if err := json.Unmarshal(b, &restored); err != nil {
			t.Fatal(err)
		}
		for _, s := range []settings{a.settings, restored} {
			if s.BackdropStyle != choice.style || s.Fog != (choice.style == backdropFog) {
				t.Fatalf("after choosing %q, style = %q, fog = %t", choice.label, s.BackdropStyle, s.Fog)
			}
		}
	}
}

func TestHiResSettingsPersist(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 900, 2000)
	tt.Frame()
	for _, choice := range []struct{ label, level string }{{"Hi-Res（FLAC）", "hires"}, {"无损（FLAC）", "lossless"}, {"Hi-Res（FLAC）", "hires"}} {
		if err := tt.Click("选择音质"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		b, err := os.ReadFile(a.settings.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err := json.Unmarshal(b, &saved); err != nil {
			t.Fatal(err)
		}
		if a.settings.Quality != choice.level || saved.Quality != choice.level {
			t.Fatalf("live=%s saved=%s want=%s", a.settings.Quality, saved.Quality, choice.level)
		}
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		if err := tt.Click("选择音质"); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "hires-settings.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
}

// The badge follows the format of the playing stream.
func TestQualityBadgeUsesActualStreamLevel(t *testing.T) {
	stream := ui.NewSignal[*qqmusic.Stream](nil)
	tt := ui.NewTester(func() { ui.DynamicOn(stream.Get, qualityBadge) }, 200, 80)
	for _, level := range []string{"hires", "lossless", "standard"} {
		stream.Set(&qqmusic.Stream{Level: level})
		tt.Frame()
		_, hiRes := tt.Find("Hi-Res")
		_, lossless := tt.Find("无损")
		if hiRes != (level == "hires") || lossless != (level == "lossless") {
			t.Fatalf("incorrect badge for %s", level)
		}
	}
}

// The separate Settings window follows appearance changes while it is open.
func TestSettingsWindowFollowsAppearance(t *testing.T) {
	a := newTestApp()
	var theme *ui.Memo[bool]
	tt := ui.NewTester(func() {
		c := ui.Current()
		a.settingsView()
		theme = ui.NewMemo(func() bool { return c.Theme().Dark })
	}, 560, 720)
	for _, wantDark := range []bool{true, false} {
		tt.SetDark(wantDark)
		if theme.Get() != wantDark {
			t.Fatalf("settings window dark appearance = %t, want %t", theme.Get(), wantDark)
		}
	}
}

// Turning off automatic checks saves the listener's choice for the next launch.
func TestSettingsDisableAutomaticUpdateChecks(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	// The row's title is labelled as its switch is: click the switch, at
	// the row's end.
	toggle := func(title string) {
		t.Helper()
		bounds, ok := tt.Find(title)
		if !ok {
			t.Fatalf("no row %s", title)
		}
		tt.ClickAt(ui.Point{X: 560 - 28 - 16 - 12, Y: bounds.Y + bounds.H/2})
		tt.Frame()
	}
	toggle("自动检查更新")
	data, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if a.settings.autoCheckUpdates() || saved.autoCheckUpdates() {
		t.Fatal("automatic checks remained enabled")
	}
}

// The old updater's opt-out carries over until the listener changes it in Settings.
func TestSettingsKeepLegacyUpdateOptOut(t *testing.T) {
	dir := t.TempDir()
	const checked = "2026-11-30T00:00:00Z"
	if err := os.WriteFile(filepath.Join(dir, "updater.json"),
		[]byte(`{"automaticChecks":false,"automaticDownloads":true,"lastCheck":"`+checked+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := defaultSettings()
	s.path = filepath.Join(dir, "settings.json")
	s.readLegacyUpdateSettings()
	if s.autoCheckUpdates() || s.LastUpdateCheck.Format(time.RFC3339) != checked {
		t.Fatal("the legacy opt-out or successful check time was lost")
	}
	enabled := true
	s.AutoCheckUpdates = &enabled
	s.readLegacyUpdateSettings()
	if !s.autoCheckUpdates() {
		t.Fatal("the legacy opt-out overrode the new preference")
	}
}

// 检查更新 in the settings checks for updates as the user asked.
func TestSettingsCheckForUpdates(t *testing.T) {
	enabled, check := updaterEnabled, updaterCheck
	defer func() { updaterEnabled, updaterCheck = enabled, check }()
	updaterEnabled = func() bool { return true }
	updaterCheck = func(context.Context) (*updateRelease, error) { return &updateRelease{Version: "1.2.3"}, nil }
	a := newTestApp()
	posted := captureUpdatePosts(a)
	a.settings = defaultSettings()
	a.profile = &qqmusic.Profile{UserID: 1}
	tt := ui.NewTester(a.settingsView, 560, 2000)
	tt.Frame()
	if err := tt.Click("检查更新"); err != nil {
		t.Fatal(err)
	}
	runUpdatePost(t, posted)
	if a.update.state != updateAvailable || a.settings.LastUpdateCheck.IsZero() {
		t.Fatal("settings check did not publish the available release")
	}
}
