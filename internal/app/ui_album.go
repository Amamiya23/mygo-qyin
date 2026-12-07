package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"lilt/internal/qqmusic"
)

// albumDetail loads an album from NetEase; tests replace it.
var albumDetail = qqmusic.AlbumDetail

// albumData is what the app has of an album.
type albumData struct {
	album                         *qqmusic.AlbumProfile
	loading                       bool
	err                           string
	likeUID                       int64
	liked, likeKnown, likeLoading bool
}

func (a *app) loadAlbum(id int64) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{}
		a.albums[id] = d
	}
	if d.album != nil || d.loading {
		if d.album != nil {
			a.loadAlbumLike(d)
		}
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := albumDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "专辑加载失败"
				return
			}
			d.album = al
			a.loadAlbumLike(d)
		})
	}()
}

func (a *app) albumPage() {
	id := a.route.id
	d := a.albums[id]
	if d.album == nil {
		if !d.loading {
			a.centered(d.err, func() { a.loadAlbum(id) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, false, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	a.trackRows(d.album.Songs, false, func() { a.albumHeader(d.album) })
}

func (a *app) albumHeader(al *qqmusic.AlbumProfile) {
	p := a.pal
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(al.PicURL, 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			ui.Text("专辑").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text(al.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			a.albumMetaRow(al)
			a.collectionDescription(al.Description)
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(al.Songs, firstPlayable(al.Songs))
				})
				a.albumLikeButton(al)
			})
		})
	})
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(albums []qqmusic.AlbumProfile) {
	ui.Box().Style(style.Columns(style.Repeat(a.columns(156), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		var seen map[int64]struct{}
		for i := range albums {
			id := albums[i].ID
			if id > 0 {
				if seen == nil {
					seen = make(map[int64]struct{}, len(albums))
				}
				if _, dup := seen[id]; dup {
					continue
				}
				seen[id] = struct{}{}
				a.albumCard(&albums[i])
			} else {
				a.albumCard(&albums[i])
			}
		}
	})
}

// albumCard is an album's cover, lifting under the pointer, over its name
// and the year it came out.
func (a *app) albumCard(al *qqmusic.AlbumProfile) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch)).FocusRing(false).Label(al.Name)
	hovered := ui.NewSignal(false)
	card.OnHover(hovered.Set)
	card.Children(func() {
		a.liftingCover(hovered.Get).Children(func() { a.coverFill(al.PicURL, 400, 10) })
		ui.Text(al.Name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		var meta []string
		if a.route.page != pageArtist {
			meta = append(meta, al.ArtistNames())
		}
		if al.PublishTime > 0 {
			meta = append(meta, time.UnixMilli(al.PublishTime).Format("2006"))
		}
		ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		a.open(route{page: pageAlbum, id: al.ID})
	})
}
