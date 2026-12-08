package app

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
)

// Tests replace the native picker without opening a system dialog.
var pickCacheDirectory = mygo.Dialog.Open

// cacheDirectoryRow shows the actual song directory and its picker.
func (a *app) cacheDirectoryRow() {
	c := ui.Current()
	p := paletteFor(c.Theme())
	path := func() string {
		a.viewRevision()
		if a.pl.Cache != nil {
			return a.pl.Cache.Directory()
		}
		return "默认目录"
	}
	ui.Column().Key("cache-directory-row").Label("缓存目录行").Style(style.Padding(12, 16), style.MinHeight(48)).Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text("缓存目录").Style(style.FontSize(13.5), style.FontWeight(500))
				ui.Text(path).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true)).Tooltip(path)
				ui.Show(func() bool { a.viewRevision(); return a.cacheDirError != "" }, func() {
					ui.Text(func() string { a.viewRevision(); return a.cacheDirError }).Style(style.FontSize(12), style.TextColor(radixRed(p.dark, 11)), style.LineHeight(1.4))
				})
			})
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Show(func() bool { a.viewRevision(); return a.settings.CacheDir != "" }, func() {
					ui.Button("恢复默认").Key("default-cache-dir").Label("恢复默认缓存目录").Disabled(func() bool { a.viewRevision(); return a.cacheMoving }).OnClick(a.action(func() { a.changeCacheDirectory("") }))
				})
				ui.Button("更改").Key("cache-dir").Label("更改缓存目录").Disabled(func() bool { a.viewRevision(); return a.cacheMoving }).OnClick(a.action(a.chooseCacheDirectory))
			})
		})
	})
}

func (a *app) chooseCacheDirectory() {
	if a.cacheMoving {
		return
	}
	path := a.settings.CacheDir
	if a.settings.PendingCacheDir != nil {
		path = *a.settings.PendingCacheDir
	}
	if path == "" && a.pl.Cache != nil {
		path = filepath.Dir(a.pl.Cache.Directory())
	}
	parent := a.win
	if a.settingsWin != nil {
		parent = a.settingsWin
	}
	paths, err := pickCacheDirectory(mygo.OpenDialogOptions{
		Parent:            parent,
		Title:             "选择缓存目录",
		ButtonLabel:       "选择",
		DefaultPath:       path,
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil {
		a.cacheDirError = "无法打开文件夹选择器"
		return
	}
	if len(paths) == 0 {
		return
	}
	a.changeCacheDirectory(paths[0])
}

func (a *app) changeCacheDirectory(dir string) {
	if err := a.setCacheDirectory(dir); err != nil {
		a.cacheDirError = err.Error()
	}
}

// setCacheDirectory validates the destination before starting a live migration.
func (a *app) setCacheDirectory(dir string) error {
	if a.cacheMoving {
		return fmt.Errorf("正在迁移缓存")
	}
	if dir != "" {
		if !filepath.IsAbs(dir) {
			return fmt.Errorf("请选择完整的文件夹路径")
		}
		dir = filepath.Clean(dir)
	}
	if dir == a.settings.CacheDir && a.settings.PendingCacheDir == nil {
		a.cacheDirError = ""
		return nil
	}
	chosen := a.settings
	chosen.CacheDir = dir
	target, err := prepareSongCache(chosen)
	if err != nil {
		return err
	}
	a.startCacheMove(dir, target)
	return nil
}

func prepareSongCache(s settings) (*player.Cache, error) {
	cache := newSongCache(s)
	if cache == nil {
		return nil, fmt.Errorf("无法获取默认缓存目录")
	}
	if err := os.MkdirAll(cache.Directory(), 0o700); err != nil {
		return nil, fmt.Errorf("无法使用此目录：%w", err)
	}
	probe, err := os.CreateTemp(cache.Directory(), ".write-check-*")
	if err != nil {
		return nil, fmt.Errorf("此目录不可写：%w", err)
	}
	path := probe.Name()
	err = probe.Close()
	removeErr := os.Remove(path)
	if err != nil {
		return nil, fmt.Errorf("无法写入此目录：%w", err)
	}
	if removeErr != nil {
		return nil, fmt.Errorf("无法清理此目录：%w", removeErr)
	}
	return cache, nil
}
