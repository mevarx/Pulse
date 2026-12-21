package gfx

import (
	"image"
	"image/color"
	"testing"
)

func TestDitherModeStringAndOrderedThresholds(t *testing.T) {
	t.Parallel()

	names := map[DitherMode]string{
		DitherNone:           "none",
		DitherBayer2:         "bayer2",
		DitherBayer4:         "bayer4",
		DitherBayer8:         "bayer8",
		DitherIGN:            "ign",
		DitherFloydSteinberg: "floyd-steinberg",
		DitherAtkinson:       "atkinson",
	}
	for mode, want := range names {
		if got := mode.String(); got != want {
			t.Errorf("DitherMode(%d).String() = %q, want %q", mode, got, want)
		}
	}

	// Verify OrderedThreshold is strictly in [0, 1) across negative and positive coordinates.
	for _, mode := range []DitherMode{DitherNone, DitherBayer2, DitherBayer4, DitherBayer8, DitherIGN} {
		for y := -8; y < 16; y++ {
			for x := -8; x < 16; x++ {
				v := OrderedThreshold(x, y, mode)
				if v < 0 || v >= 1.0 {
					t.Fatalf("OrderedThreshold(%d,%d,%s) = %v, want [0, 1)", x, y, mode, v)
				}
			}
		}
	}

	// Verify Bayer8 contains 64 unique values across an 8x8 tile.
	seen := make(map[float64]bool, 64)
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			seen[OrderedThreshold(x, y, DitherBayer8)] = true
		}
	}
	if len(seen) != 64 {
		t.Errorf("Bayer8 unique thresholds in 8x8 = %d, want 64", len(seen))
	}
}

func TestDitherGridModesAndPaletteMembership(t *testing.T) {
	t.Parallel()

	// Smooth 32x16 grayscale+tint gradient.
	src := NewPixelGrid(32, 16)
	for y := 0; y < src.Height; y++ {
		for x := 0; x < src.Width; x++ {
			v := uint8(x * 255 / (src.Width - 1))
			src.Set(x, y, RGB(v, v, uint8((int(v)*9)/10)))
		}
	}

	palette := []Color{
		RGB(10, 12, 18),
		RGB(90, 100, 120),
		RGB(240, 244, 250),
	}
	palSet := make(map[Color]bool, len(palette))
	for _, c := range palette {
		palSet[c] = true
	}

	allModes := []DitherMode{
		DitherNone,
		DitherBayer2,
		DitherBayer4,
		DitherBayer8,
		DitherIGN,
		DitherFloydSteinberg,
		DitherAtkinson,
	}

	results := make(map[DitherMode]*PixelGrid, len(allModes))
	for _, mode := range allModes {
		out := DitherGrid(src, palette, mode)
		if out.Width != src.Width || out.Height != src.Height {
			t.Fatalf("mode %s size mismatch: %dx%d", mode, out.Width, out.Height)
		}
		for i, c := range out.Pixels {
			if !palSet[c] {
				t.Fatalf("mode %s pixel %d = %+v not in palette", mode, i, c)
			}
		}
		results[mode] = out
	}

	// Verify Bayer8, FloydSteinberg, and Atkinson produce distinct outputs on the gradient.
	gridsEqual := func(a, b *PixelGrid) bool {
		for i := range a.Pixels {
			if a.Pixels[i] != b.Pixels[i] {
				return false
			}
		}
		return true
	}
	if gridsEqual(results[DitherBayer8], results[DitherAtkinson]) {
		t.Error("expected Bayer8 and Atkinson outputs to differ")
	}
	if gridsEqual(results[DitherFloydSteinberg], results[DitherAtkinson]) {
		t.Error("expected Floyd-Steinberg and Atkinson outputs to differ")
	}
	if gridsEqual(results[DitherBayer8], results[DitherFloydSteinberg]) {
		t.Error("expected Bayer8 and Floyd-Steinberg outputs to differ")
	}
	if gridsEqual(results[DitherNone], results[DitherBayer8]) {
		t.Error("expected DitherNone and Bayer8 outputs to differ")
	}
}

func TestDitherGradientRect(t *testing.T) {
	t.Parallel()

	from := RGB(16, 20, 32)
	to := RGB(120, 200, 255)

	// Half-block 2-color gradient across ordered and error-diffusion modes.
	for _, mode := range []DitherMode{DitherNone, DitherBayer4, DitherBayer8, DitherIGN, DitherFloydSteinberg, DitherAtkinson} {
		buf := NewBuffer(24, 6)
		DitherGradientRect(buf, 0, 0, 24, 6, from, to, false, mode, "")
		if buf.At(0, 0).Style.Bg != from {
			t.Errorf("mode %s left edge Bg = %+v, want %+v", mode, buf.At(0, 0).Style.Bg, from)
		}
		if buf.At(23, 5).Style.Bg != to && buf.At(23, 5).Style.Fg != to {
			t.Errorf("mode %s right edge = %+v, expected %+v", mode, buf.At(23, 5), to)
		}
	}

	// Shade-ramp vertical gradient with RampBlocks.
	buf := NewBuffer(10, 8)
	DitherGradientRect(buf, 0, 0, 10, 8, from, to, true, DitherBayer4, RampBlocks)
	if buf.At(0, 0).Rune != ' ' {
		t.Errorf("top of RampBlocks vertical gradient = %q, want ' '", buf.At(0, 0).Rune)
	}
	if buf.At(0, 7).Rune != '█' {
		t.Errorf("bottom of RampBlocks vertical gradient = %q, want '█'", buf.At(0, 7).Rune)
	}
}

func TestRenderImageHalfBlockASCIIBraille(t *testing.T) {
	t.Parallel()

	// Synthetic 64x32 horizontal luminance + color gradient image.
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			v := uint8(x * 255 / 63)
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: uint8(y * 255 / 31), B: 255 - v, A: 255})
		}
	}

	t.Run("half_block", func(t *testing.T) {
		t.Parallel()
		buf := NewBuffer(20, 8)
		pal := []Color{RGB(0, 0, 0), RGB(255, 0, 0), RGB(0, 255, 0), RGB(0, 0, 255), RGB(255, 255, 255)}
		RenderImageHalfBlock(buf, 0, 0, 20, 8, img, ImageOpts{Dither: DitherBayer8, Palette: pal})
		nonZero := 0
		for _, c := range buf.Cells {
			if c.Style.Bg.IsSet() || c.Style.Fg.IsSet() {
				nonZero++
			}
		}
		if nonZero != len(buf.Cells) {
			t.Errorf("expected all cells colored in HalfBlock render, got %d/%d", nonZero, len(buf.Cells))
		}
	})

	t.Run("ascii", func(t *testing.T) {
		t.Parallel()
		buf := NewBuffer(20, 8)
		RenderImageASCII(buf, 0, 0, 20, 8, img, ImageOpts{Dither: DitherBayer4, Ramp: RampASCII, Colorize: true})
		if !buf.At(19, 7).Style.Fg.IsSet() {
			t.Error("expected Colorize=true to populate cell Fg")
		}
		// Dark left vs bright right produces different ramp runes.
		if buf.At(0, 0).Rune == buf.At(19, 7).Rune {
			t.Errorf("expected ASCII ramp gradient variation, got identical %q", buf.At(0, 0).Rune)
		}
	})

	t.Run("braille_atkinson_and_invert", func(t *testing.T) {
		t.Parallel()
		bNorm := NewBuffer(20, 8)
		bInv := NewBuffer(20, 8)
		st := Style{Fg: RGB(220, 230, 245)}
		RenderImageBraille(bNorm, 0, 0, 20, 8, img, ImageOpts{Dither: DitherAtkinson}, st)
		RenderImageBraille(bInv, 0, 0, 20, 8, img, ImageOpts{Dither: DitherAtkinson, Invert: true}, st)

		for _, c := range bNorm.Cells {
			if c.Rune < 0x2800 || c.Rune > 0x28FF {
				t.Fatalf("non-Braille rune %U in RenderImageBraille", c.Rune)
			}
		}
		if bNorm.PlainText() == bInv.PlainText() {
			t.Error("expected Invert=true to change Braille dither output")
		}
	})
}

func makeBenchGradientGrid(w, h int) (*PixelGrid, *PixelGrid, []Color) {
	src := NewPixelGrid(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			src.Set(x, y, RGB(uint8(x*255/max(1, w-1)), uint8(y*255/max(1, h-1)), 128))
		}
	}
	dst := NewPixelGrid(w, h)
	pal := []Color{
		RGB(12, 16, 24),
		RGB(54, 72, 110),
		RGB(110, 168, 224),
		RGB(238, 244, 252),
	}
	return src, dst, pal
}

func BenchmarkDitherBayer8(b *testing.B) {
	src, dst, pal := makeBenchGradientGrid(80, 48)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DitherGridInto(dst, src, pal, DitherBayer8)
	}
}

func BenchmarkDitherAtkinson(b *testing.B) {
	src, dst, pal := makeBenchGradientGrid(80, 48)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DitherGridInto(dst, src, pal, DitherAtkinson)
	}
}

func BenchmarkDitherFloydSteinberg(b *testing.B) {
	src, dst, pal := makeBenchGradientGrid(80, 48)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DitherGridInto(dst, src, pal, DitherFloydSteinberg)
	}
}

func BenchmarkDitherGradientRect(b *testing.B) {
	dst := NewBuffer(80, 24)
	from := RGB(16, 22, 38)
	to := RGB(120, 198, 255)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DitherGradientRect(dst, 0, 0, 80, 24, from, to, false, DitherBayer8, "")
	}
}
