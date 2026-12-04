package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func backdropTestView(art *artwork, tint ui.Color, style string) *ui.Tester {
	a := newTestApp()
	a.settings.setBackdropStyle(style)
	return ui.NewTester(func(c *ui.Context) { a.backdrop(c, art, tint) }, 160, 80)
}

func backdropTestArt(tint color.Color) *artwork {
	cover := image.NewRGBA(image.Rect(0, 0, 32, 32))
	draw.Draw(cover, cover.Bounds(), image.NewUniform(tint), image.Point{}, draw.Src)
	return &artwork{backdrop: ui.NewBitmap(blurImage(cover))}
}

func backdropMeanRGB(img *image.RGBA, box image.Rectangle) (r, g, b float64) {
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			p := img.RGBAAt(x, y)
			r += float64(p.R)
			g += float64(p.G)
			b += float64(p.B)
		}
	}
	total := 255 * float64(box.Dx()*box.Dy())
	return r / total, g / total, b / total
}

func backdropLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// Black covers keep a shadow floor and white covers brighten the backdrop within a readable range.
func TestBackdropCoverTones(t *testing.T) {
	for _, style := range []string{backdropFrosted, backdropFlow} {
		t.Run(style, func(t *testing.T) { testBackdropCoverTones(t, style) })
	}
}

func testBackdropCoverTones(t *testing.T, style string) {
	luma := func(gray uint8) float64 {
		img := backdropTestView(backdropTestArt(color.Gray{Y: gray}), radixGray(true, 2), style).Image()
		return backdropLuma(backdropMeanRGB(img, image.Rect(60, 30, 100, 50)))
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
	tt := backdropTestView(backdropTestArt(color.Gray{Y: 32}), radixGray(true, 2), style)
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

// A neon green cover used to fill Flow with flat, clipped green instead of shaded pools with distinct hues.
func TestBackdropFlowRestrainsNeonGreen(t *testing.T) {
	art := backdropTestArt(color.RGBA{G: 255, A: 255})
	img := backdropTestView(art, radixGray(true, 2), backdropFlow).Image()
	weakest := uint8(255)
	var peakLuma, peakSat float64
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			p := img.RGBAAt(x, y)
			weakest = min(weakest, p.R, p.G, p.B)
			r, g, b := float64(p.R)/255, float64(p.G)/255, float64(p.B)/255
			_, sat, _ := hsv(r, g, b)
			peakSat = max(peakSat, sat)
			peakLuma = max(peakLuma, backdropLuma(r, g, b))
		}
	}
	if weakest == 0 || peakLuma > 0.37 || peakSat > 0.80 {
		t.Fatalf("neon green channel minimum %d, peak luma %.3f, peak saturation %.3f", weakest, peakLuma, peakSat)
	}
	// These regions receive the same vignette and bottom shade.
	lr, lg, lb := backdropMeanRGB(img, image.Rect(35, 15, 45, 25))
	rr, rg, rb := backdropMeanRGB(img, image.Rect(115, 15, 125, 25))
	leftHue, _, _ := hsv(lr, lg, lb)
	rightHue, _, _ := hsv(rr, rg, rb)
	lumaGap := math.Abs(backdropLuma(lr, lg, lb) - backdropLuma(rr, rg, rb))
	hueGap := math.Abs(leftHue - rightHue)
	hueGap = min(hueGap, 360-hueGap)
	if lumaGap < 0.03 || hueGap < 7 {
		t.Fatalf("equally framed green regions differed by %.3f luma and %.1f degrees of hue", lumaGap, hueGap)
	}
}

// The chroma reduction that tames neon covers keeps the warm tint in a muted beige cover.
func TestBackdropFlowKeepsMutedTint(t *testing.T) {
	art := backdropTestArt(color.RGBA{R: 175, G: 153, B: 132, A: 255})
	img := backdropTestView(art, radixGray(true, 2), backdropFlow).Image()
	r, g, b := backdropMeanRGB(img, image.Rect(60, 30, 100, 50))
	if r-g < 0.025 || g-b < 0.025 {
		t.Fatalf("muted beige lost its warm tint, center RGB = (%.3f, %.3f, %.3f)", r, g, b)
	}
}

// Restraining neon covers does not darken or wash out a balanced mid-tone cover.
func TestBackdropFlowKeepsBalancedCoverLuminous(t *testing.T) {
	art := backdropTestArt(color.RGBA{R: 145, G: 95, B: 75, A: 255})
	img := backdropTestView(art, radixGray(true, 2), backdropFlow).Image()
	cr, cg, cb := backdropMeanRGB(img, image.Rect(60, 30, 100, 50))
	mr, mg, mb := backdropMeanRGB(img, img.Bounds())
	centerLuma := backdropLuma(cr, cg, cb)
	meanLuma := backdropLuma(mr, mg, mb)
	if centerLuma < 0.33 || meanLuma < 0.28 || cr-cb < 0.15 {
		t.Fatalf("balanced cover darkened or desaturated: center RGB=(%.3f, %.3f, %.3f) luma=%.3f, mean luma=%.3f", cr, cg, cb, centerLuma, meanLuma)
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

// High-resolution flow windows separate the low-frequency field pass from physical-pixel
// dither and grain, preserving fine grain and dark tones without magnified noise blocks.
func TestBackdropFlowHighResPhysicalGrain(t *testing.T) {
	art := backdropTestArt(color.Gray{Y: 32})
	tint := radixGray(true, 2)
	a := newTestApp()
	a.settings.setBackdropStyle(backdropFlow)
	// 480x270 at 2x scale yields 960x540 physical pixels (> backdropFlowMaxDim).
	tt := ui.NewTester(func(c *ui.Context) { a.backdrop(c, art, tint) }, 480, 270)
	tt.SetScale(2)
	im := tt.Image()

	if a.backdropCache.flow == nil {
		t.Fatal("high-resolution flow did not use the separated low-resolution field pass")
	}
	if fw, fh := a.backdropCache.flow.Size(); fw != backdropFlowMaxDim || fh != 360 {
		t.Fatalf("flow field size = %dx%d, want %dx360", fw, fh, backdropFlowMaxDim)
	}
	if cw, ch := a.backdropCache.canvas.Size(); cw != 960 || ch != 540 {
		t.Fatalf("flow composite canvas size = %dx%d, want 960x540", cw, ch)
	}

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
		t.Fatalf("high-res flat cover produced only %d red levels along a row", count)
	}

	// Magnified low-resolution grain produces long runs of identical adjacent pixels.
	sameAdj, totalAdj := 0, 0
	for yy := y - 40; yy < y+40; yy++ {
		for xx := x - 100; xx < x+100; xx++ {
			if im.RGBAAt(xx, yy).R == im.RGBAAt(xx+1, yy).R {
				sameAdj++
			}
			totalAdj++
		}
	}
	if ratio := float64(sameAdj) / float64(totalAdj); ratio > 0.35 {
		t.Fatalf("adjacent identical red ratio = %.3f, want <= 0.35 (magnified grain detected)", ratio)
	}

	tt.Frame()
	redrawn := tt.Image()
	for i := x - 30; i < x+30; i++ {
		if im.RGBAAt(i, y) != redrawn.RGBAAt(i, y) {
			t.Fatalf("high-res grain changed on redraw at (%d, %d)", i, y)
		}
	}

	// Compare low-frequency center tone against single-pass full-resolution drawFlow.
	ref := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			cw, ch := int(math.Ceil(float64(r.W*p.Scale()))), int(math.Ceil(float64(r.H*p.Scale())))
			cv := ui.NewCanvas(cw, ch)
			cv.Draw(p, func(cp *ui.Painter) {
				drawFlow(cp, ui.Rect{W: float32(cw), H: float32(ch)}, art, tint, 0)
			})
			p.Image(cv.Bitmap(), r, ui.FillBox)
		})
	}, 480, 270)
	ref.SetScale(2)
	refImg := ref.Image()
	box := image.Rect(x-60, y-40, x+60, y+40)
	gr, gg, gb := backdropMeanRGB(im, box)
	rr, rg, rb := backdropMeanRGB(refImg, box)
	if math.Abs(gr-rr) > 1.0/255 || math.Abs(gg-rg) > 1.0/255 || math.Abs(gb-rb) > 1.0/255 {
		t.Fatalf("high-res mean RGB=(%.4f, %.4f, %.4f) drifted from single-pass ref=(%.4f, %.4f, %.4f)", gr, gg, gb, rr, rg, rb)
	}
}

// With NM_FRAMES set, saves side-by-side 1920x1080 (960x540 @2x) crops comparing
// single-pass full-resolution flow against the two-pass separated flow backdrop.
func TestBackdropFlowHighResFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save high-resolution flow comparison frames")
	}
	tint := radixGray(true, 2)
	grad := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			grad.SetRGBA(x, y, color.RGBA{uint8(18 + x/2), uint8(22 + y/3), uint8(45 + (95-x)/2), 255})
		}
	}
	cases := []struct {
		name string
		art  *artwork
	}{
		{"flow_1080p_dark_gray", backdropTestArt(color.Gray{Y: 32})},
		{"flow_1080p_dark_gradient", &artwork{backdrop: ui.NewBitmap(blurImage(grad))}},
	}
	for _, tc := range cases {
		a := newTestApp()
		a.settings.setBackdropStyle(backdropFlow)
		twoPass := ui.NewTester(func(c *ui.Context) { a.backdrop(c, tc.art, tint) }, 960, 540)
		twoPass.SetScale(2)
		got := twoPass.Image()

		ref := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
				cw, ch := int(math.Ceil(float64(r.W*p.Scale()))), int(math.Ceil(float64(r.H*p.Scale())))
				cv := ui.NewCanvas(cw, ch)
				cv.Draw(p, func(cp *ui.Painter) {
					drawFlow(cp, ui.Rect{W: float32(cw), H: float32(ch)}, tc.art, tint, 0)
				})
				p.Image(cv.Bitmap(), r, ui.FillBox)
			})
		}, 960, 540)
		ref.SetScale(2)
		want := ref.Image()

		const cropW, cropH, zoom, gap = 160, 160, 3, 12
		tileW, tileH := cropW*zoom, cropH*zoom
		out := image.NewRGBA(image.Rect(0, 0, 2*tileW+3*gap, 2*tileH+3*gap))
		draw.Draw(out, out.Bounds(), image.NewUniform(color.RGBA{20, 20, 20, 255}), image.Point{}, draw.Src)
		for idx, im := range []*image.RGBA{want, got} {
			cx, cy := im.Bounds().Dx()/2-cropW/2, im.Bounds().Dy()/2-cropH/2
			minV, maxV := uint8(255), uint8(0)
			for y := range cropH {
				for x := range cropW {
					p := im.RGBAAt(cx+x, cy+y)
					minV = min(minV, p.R, p.G, p.B)
					maxV = max(maxV, p.R, p.G, p.B)
				}
			}
			span := float64(max(1, int(maxV)-int(minV)))
			ox := gap + idx*(tileW+gap)
			for y := range cropH {
				for x := range cropW {
					p := im.RGBAAt(cx+x, cy+y)
					ep := color.RGBA{
						R: uint8(math.Round(float64(p.R-minV) / span * 255)),
						G: uint8(math.Round(float64(p.G-minV) / span * 255)),
						B: uint8(math.Round(float64(p.B-minV) / span * 255)),
						A: 255,
					}
					for dy := range zoom {
						for dx := range zoom {
							out.SetRGBA(ox+x*zoom+dx, gap+y*zoom+dy, p)
							out.SetRGBA(ox+x*zoom+dx, 2*gap+tileH+y*zoom+dy, ep)
						}
					}
				}
			}
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, tc.name+"_compare.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, out); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
