package app

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"

	"lilt/internal/qqmusic"
)

// The toolbar tracks play and pause without sending redundant updates to Explorer.
func TestThumbnailBarPlayback(t *testing.T) {
	a := newTestApp()
	a.thumbnailBar.dark = func() bool { return true }
	var buttons []mygo.ThumbButton
	updates := 0
	a.thumbnailBar.set = func(next []mygo.ThumbButton) error {
		buttons = next
		updates++
		return nil
	}
	syncBar := func() {
		t.Helper()
		if err := a.thumbnailBar.sync(a.pl); err != nil {
			t.Fatal(err)
		}
	}
	syncBar()
	if len(buttons) != 3 {
		t.Fatalf("got %d transport buttons, want 3", len(buttons))
	}
	for i, b := range buttons {
		if !b.Disabled {
			t.Fatalf("button %d: empty queue left a transport button enabled", i)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b.Icon))
		if err != nil {
			t.Fatalf("button %d: decode PNG config: %v", i, err)
		}
		if cfg.Width != thumbnailIconSize || cfg.Height != thumbnailIconSize {
			t.Fatalf("button %d: got %dx%d PNG, want %dx%d", i, cfg.Width, cfg.Height, thumbnailIconSize, thumbnailIconSize)
		}
	}
	play := buttons[1].Icon

	a.pl.Cue([]qqmusic.Track{{ID: 7, Duration: 200000}})
	a.pl.PlaybackFade = func() bool { return false }
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	defer out.Close()
	a.pl.Attach(out)
	a.pl.Changed = syncBar
	syncBar()
	pause := buttons[1].Icon
	if buttons[0].Disabled || buttons[1].Disabled || buttons[2].Disabled || bytes.Equal(pause, play) {
		t.Fatal("playing did not enable the controls and switch from the play icon")
	}
	syncBar()
	if updates != 2 {
		t.Fatalf("got %d toolbar updates before clicking, want 2", updates)
	}

	buttons[1].Click(&buttons[1], nil)
	if a.pl.Playing() || !bytes.Equal(buttons[1].Icon, play) {
		t.Fatal("the toolbar pause button did not pause and switch back to the exact play icon")
	}
	buttons[1].Click(&buttons[1], nil)
	if !a.pl.Playing() || !bytes.Equal(buttons[1].Icon, pause) {
		t.Fatal("the toolbar play button did not resume and switch back to the pause icon")
	}
}

// Switching taskbar theme regenerates monochrome icons for dark and light contrast without redundant updates.
func TestThumbnailBarTheme(t *testing.T) {
	a := newTestApp()
	dark := true
	a.thumbnailBar.dark = func() bool { return dark }
	var buttons []mygo.ThumbButton
	updates := 0
	a.thumbnailBar.set = func(next []mygo.ThumbButton) error {
		buttons = next
		updates++
		return nil
	}
	syncBar := func() {
		t.Helper()
		if err := a.thumbnailBar.sync(a.pl); err != nil {
			t.Fatal(err)
		}
	}

	syncBar()
	darkPrev := buttons[0].Icon
	darkPlay := buttons[1].Icon
	darkNext := buttons[2].Icon

	dark = false
	syncBar()
	if updates != 2 {
		t.Fatalf("got %d updates after theme switch, want 2", updates)
	}
	lightPrev := buttons[0].Icon
	lightPlay := buttons[1].Icon
	lightNext := buttons[2].Icon
	if bytes.Equal(darkPrev, lightPrev) || bytes.Equal(darkPlay, lightPlay) || bytes.Equal(darkNext, lightNext) {
		t.Fatal("theme switch did not regenerate all three monochrome icons")
	}
	if avgOpaqueLuma(t, darkPrev) <= avgOpaqueLuma(t, lightPrev) {
		t.Fatal("dark taskbar prev icon was not brighter than light taskbar prev icon")
	}
	if avgOpaqueLuma(t, darkPlay) <= avgOpaqueLuma(t, lightPlay) {
		t.Fatal("dark taskbar play icon was not brighter than light taskbar play icon")
	}
	if avgOpaqueLuma(t, darkNext) <= avgOpaqueLuma(t, lightNext) {
		t.Fatal("dark taskbar next icon was not brighter than light taskbar next icon")
	}

	syncBar()
	if updates != 2 {
		t.Fatalf("got %d updates on redundant theme sync, want 2", updates)
	}
}

func decodePNGImage(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG: %v", err)
	}
	return img
}

func avgOpaqueLuma(t *testing.T, data []byte) float64 {
	t.Helper()
	img := decodePNGImage(t, data)
	b := img.Bounds()
	var sum, weight float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			// RGBA() is alpha-premultiplied in [0, 65535].
			luma := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / float64(a)
			w := float64(a) / 65535.0
			sum += luma * w
			weight += w
		}
	}
	if weight == 0 {
		t.Fatal("PNG has no visible pixels")
	}
	return sum / weight
}
