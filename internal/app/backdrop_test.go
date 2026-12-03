package app

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func backdropTestView(art *artwork, tint ui.Color, style string) *ui.Tester {
	a := newTestApp()
	a.settings.setBackdropStyle(style)
	return ui.NewTester(func(c *ui.Context) { a.backdrop(c, art, tint) }, 160, 80)
}

func backdropTestArt(gray uint8) *artwork {
	cover := image.NewGray(image.Rect(0, 0, 32, 32))
	draw.Draw(cover, cover.Bounds(), image.NewUniform(color.Gray{Y: gray}), image.Point{}, draw.Src)
	return &artwork{backdrop: ui.NewBitmap(blurImage(cover))}
}

// Black covers keep a shadow floor and white covers brighten the backdrop within a readable range.
func TestBackdropCoverTones(t *testing.T) {
	for _, style := range []string{backdropFrosted, backdropFlow} {
		t.Run(style, func(t *testing.T) { testBackdropCoverTones(t, style) })
	}
}

func testBackdropCoverTones(t *testing.T, style string) {
	luma := func(gray uint8) float64 {
		img := backdropTestView(backdropTestArt(gray), radixGray(true, 2), style).Image()
		var sum float64
		for y := 30; y < 50; y++ {
			for x := 60; x < 100; x++ {
				c := img.RGBAAt(x, y)
				sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
			}
		}
		return sum / (20 * 40 * 255)
	}
	dark, light := luma(0), luma(255)
	if dark < 0.05 || light < dark+0.3 || light > 0.55 {
		t.Fatalf("center luma: black cover %.3f, white cover %.3f", dark, light)
	}
}

// Missing artwork and artwork without a blurred cover both show the tinted fallback.
func TestBackdropFallback(t *testing.T) {
	for _, style := range []string{backdropFrosted, backdropFlow} {
		t.Run(style, func(t *testing.T) { testBackdropFallback(t, style) })
	}
}

func testBackdropFallback(t *testing.T, style string) {
	tint := radixAmber(false, 9)
	missing := backdropTestView(nil, tint, style).Image()
	pending := backdropTestView(&artwork{}, tint, style).Image()
	top, foot := missing.RGBAAt(80, 12), missing.RGBAAt(80, 70)
	if top.A != 255 || foot.A != 255 || top.R <= top.B || top.R <= foot.R {
		t.Fatalf("expected an opaque, tinted fallback with a darker foot, got %v and %v", top, foot)
	}
	if missing.RGBAAt(80, 12) != pending.RGBAAt(80, 12) {
		t.Fatal("artwork without a blurred cover changed the fallback")
	}
}

// A smooth dark cover varies at the physical pixel scale and keeps the same grain on redraw.
func TestBackdropPhysicalGrain(t *testing.T) {
	for _, style := range []string{backdropFrosted, backdropFlow} {
		t.Run(style, func(t *testing.T) { testBackdropPhysicalGrain(t, style) })
	}
}

func testBackdropPhysicalGrain(t *testing.T, style string) {
	tt := backdropTestView(backdropTestArt(32), radixGray(true, 2), style)
	tt.SetScale(2)
	im := tt.Image()
	y, x := im.Bounds().Dy()/2, im.Bounds().Dx()/2
	var levels [256]bool
	for i := x - 30; i < x+30; i++ {
		levels[im.RGBAAt(i, y).R] = true
	}
	count := 0
	for _, present := range levels {
		if present {
			count++
		}
	}
	if count < 4 {
		t.Fatalf("flat cover produced only %d red levels along a row", count)
	}
	tt.Frame()
	redrawn := tt.Image()
	for i := x - 30; i < x+30; i++ {
		if im.RGBAAt(i, y) != redrawn.RGBAAt(i, y) {
			t.Fatalf("grain changed on redraw at (%d, %d)", i, y)
		}
	}
}

// Flow visibly changes a broad area of a multicolor cover in 2.5 seconds without jumping between frames.
func TestBackdropFlowEvolvesSmoothly(t *testing.T) {
	cover := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			cover.SetRGBA(x, y, color.RGBA{uint8(2 * x), uint8(2 * y), uint8(240 - 2*x), 255})
		}
	}
	art := &artwork{backdrop: ui.NewBitmap(blurImage(cover))}
	render := func(drift float32) *image.RGBA {
		return ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				drawFlow(p, r, art, radixGray(true, 2), drift)
			})
		}, 160, 80).Image()
	}
	before, next, later := render(0), render(1.0/30), render(2.5)
	difference := func(a, b color.RGBA) float64 {
		return math.Abs(float64(a.R)-float64(b.R)) +
			math.Abs(float64(a.G)-float64(b.G)) +
			math.Abs(float64(a.B)-float64(b.B))
	}
	var near float64
	var changed, samples int
	for y := 0; y < 80; y += 4 {
		for x := 0; x < 160; x += 4 {
			start := before.RGBAAt(x, y)
			near = max(near, difference(start, next.RGBAAt(x, y)))
			if difference(start, later.RGBAAt(x, y)) >= 24 {
				changed++
			}
			samples++
		}
	}
	if near > 6 || changed*4 < samples {
		t.Fatalf("largest RGB change after one frame = %.0f, substantial changes after 2.5 seconds = %d/%d", near, changed, samples)
	}
}
