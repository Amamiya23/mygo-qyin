package app

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songMenu is three dots that open the menu of tr.
func (a *app) songMenu(tr *qqmusic.Track, size float32, color s.Color, surface ...buttonSurface) ui.Element {
	b := iconButton(iconMore, size, color, "更多", surface...)
	b.Menu(a.songItems(tr, 0))
	return b
}

// queueSongItems extends songItems with queue removal for the playback queue list.
func (a *app) queueSongItems(tr *qqmusic.Track, queueIndex int) func(m *ui.Menu) {
	base := a.songItems(tr, 0)
	return func(m *ui.Menu) {
		base(m)
		m.Separator()
		m.Item("移除歌曲").OnClick(a.action(func() {
			a.pl.Remove(queueIndex)
			if a.pl.Current() == nil {
				a.nowPlaying = false
				a.queueOpen = false
			}
		}))
	}
}

// songItems builds the menu of what can be done with tr, behind its dots
// or a right click on its row: playing it next, copying its title, its title
// with its artists, or the link to its page, opening its artists' or album's, and,
// signed in, adding it to a playlist or taking it out of pid, the playlist
// it is listed in, if set.
func (a *app) songItems(tr *qqmusic.Track, pid int64) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if tr.ProgramID != 0 {
			a.programItems(m, tr)
			return
		}
		m.Item("下一首播放").Disabled(!tr.Playable()).OnClick(a.action(func() {
			a.pl.PlayNext(*tr)
			a.toast = "已设为下一首播放"
		}))
		m.Separator()
		m.Item("复制歌名").OnClick(a.action(func() {
			copyText(tr.Name)
		}))
		m.Item("复制歌名和歌手").OnClick(a.action(func() {
			copyText(tr.Name + " - " + tr.ArtistNames())
		}))
		m.Separator()
		m.Item("复制链接").OnClick(a.action(func() {
			copyText(tr.URL())
		}))
		// Its artists' and album's pages, those NetEase has.
		var artists []qqmusic.Artist
		for _, ar := range tr.Artists {
			if ar.ID != 0 {
				artists = append(artists, ar)
			}
		}
		if len(artists) > 0 || tr.Album.ID != 0 {
			m.Separator()
		}
		if len(artists) == 1 {
			m.Item("查看歌手").OnClick(a.action(func() {
				a.openArtist(artists[0].ID)
			}))
		} else if len(artists) > 1 {
			m.Submenu("查看歌手", func(m *ui.Menu) {
				for _, ar := range artists {
					m.Item(ar.Name).OnClick(a.action(func() {
						a.openArtist(ar.ID)
					}))
				}
			})
		}
		if tr.Album.ID != 0 {
			m.Item("查看专辑").OnClick(a.action(func() {
				a.openPage(route{page: pageAlbum, id: tr.Album.ID})
			}))
		}
		a.playlistItems(m, tr, pid)
	}
}

// programItems builds the menu of an episode: copying its title or the
// link to its page, or opening its podcast's.
func (a *app) programItems(m *ui.Menu, tr *qqmusic.Track) {
	m.Item("复制节目名").OnClick(a.action(func() {
		copyText(tr.Name)
	}))
	m.Item("复制链接").OnClick(a.action(func() {
		copyText(tr.URL())
	}))
	m.Separator()
	m.Item("查看播客").OnClick(a.action(func() {
		a.openPage(route{page: pagePodcast, id: tr.PodcastID})
	}))
}
