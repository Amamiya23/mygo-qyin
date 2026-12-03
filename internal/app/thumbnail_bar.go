package app

import (
	"bytes"
	"image/color"
	"image/png"
	"log"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/player"
)

const thumbnailIconSize = 64

type thumbnailState struct {
	enabled, playing, dark bool
}

type thumbnailBar struct {
	set       func([]mygo.ThumbButton) error
	dark      func() bool
	offTheme  func()
	state     thumbnailState
	installed bool
}

type thumbnailIconSet struct {
	prev, play, pause, next []byte
}

var (
	thumbIconPrev  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><g fill-opacity="0.86" transform="translate(12 12) scale(0.56) translate(-12 -12)">` + iconPrevPath + `</g></svg>`))
	thumbIconNext  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><g fill-opacity="0.86" transform="translate(12 12) scale(0.56) translate(-12 -12)">` + iconNextPath + `</g></svg>`))
	thumbIconPlay  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><g transform="translate(11.6 12) scale(0.66) translate(-12 -12)">` + iconPlayPath + `</g></svg>`))
	thumbIconPause = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><g transform="translate(12 12) scale(0.62) translate(-12 -12)">` + iconPausePath + `</g></svg>`))
)

func (bar *thumbnailBar) isDark() bool {
	if bar.dark != nil {
		return bar.dark()
	}
	return true
}

func (a *app) syncThumbnailBar() {
	if a.thumbnailBar.set != nil && !a.quitting {
		if err := a.thumbnailBar.sync(a.pl); err != nil {
			log.Println("thumbnail toolbar:", err)
		}
	}
}

func (bar *thumbnailBar) sync(pl *player.Player) error {
	state := thumbnailState{
		enabled: len(pl.Queue()) > 0,
		playing: pl.Playing(),
		dark:    bar.isDark(),
	}
	if bar.installed && bar.state == state {
		return nil
	}
	icons, err := thumbnailIcons(state.dark)
	if err != nil {
		return err
	}
	button := func(icon []byte, tip string, action func()) mygo.ThumbButton {
		return mygo.ThumbButton{
			Icon: icon, ToolTip: tip, Disabled: !state.enabled,
			Click: func(*mygo.ThumbButton, *mygo.Window) { action() },
		}
	}
	toggle, tip := icons.play, "播放"
	if state.enabled && state.playing {
		toggle, tip = icons.pause, "暂停"
	}
	err = bar.set([]mygo.ThumbButton{
		button(icons.prev, "上一首", pl.Prev),
		button(toggle, tip, pl.TogglePlay),
		button(icons.next, "下一首", pl.Next),
	})
	if err == nil {
		bar.state, bar.installed = state, true
	}
	return err
}

func thumbnailIcons(dark bool) (thumbnailIconSet, error) {
	if dark {
		return thumbnailIconsDark()
	}
	return thumbnailIconsLight()
}

var (
	thumbnailIconsDark  = sync.OnceValues(func() (thumbnailIconSet, error) { return renderThumbnailIcons(true) })
	thumbnailIconsLight = sync.OnceValues(func() (thumbnailIconSet, error) { return renderThumbnailIcons(false) })
)

func renderThumbnailIcons(dark bool) (thumbnailIconSet, error) {
	c := radixSage(dark, 12)
	ink := color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
	render := func(svg *ui.SVG) ([]byte, error) {
		img := svg.Image(thumbnailIconSize, thumbnailIconSize, ink)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	var set thumbnailIconSet
	var err error
	if set.prev, err = render(thumbIconPrev); err != nil {
		return set, err
	}
	if set.play, err = render(thumbIconPlay); err != nil {
		return set, err
	}
	if set.pause, err = render(thumbIconPause); err != nil {
		return set, err
	}
	if set.next, err = render(thumbIconNext); err != nil {
		return set, err
	}
	return set, nil
}
