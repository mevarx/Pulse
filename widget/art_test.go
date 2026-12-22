package widget

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

func syntheticGradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8(160)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestBannerWidthHeightGradientAndNoColor(t *testing.T) {
	t.Parallel()

	b := NewBanner("PULSE")
	if b.Text() != "PULSE" {
		t.Fatalf("Text() = %q, want PULSE", b.Text())
	}
	if b.Width() != gfx.BannerWidth("PULSE") {
		t.Fatalf("Width() = %d, want %d", b.Width(), gfx.BannerWidth("PULSE"))
	}
	if b.Height() != 5 {
		t.Fatalf("Height() = %d, want 5", b.Height())
	}

	ctx := testCtx(time.Unix(1700000000, 0), true)
	buf := gfx.NewBuffer(b.Width()+2, 5)
	b.Render(ctx, buf)
	if !strings.Contains(buf.PlainText(), "█") {
		t.Fatalf("Banner rendered no block glyphs:\n%s", buf.PlainText())
	}

	// Horizontal gradient should vary Fg colors between left and right glyphs.
	var firstFg, lastFg gfx.Color
	for x := 0; x < buf.Width; x++ {
		c := buf.At(x, 0)
		if c.Rune == '█' {
			if !firstFg.IsSet() {
				firstFg = c.Style.Fg
			}
			lastFg = c.Style.Fg
		}
	}
	if !firstFg.IsSet() || firstFg == lastFg {
		t.Fatalf("expected horizontal gradient across Banner, firstFg=%+v lastFg=%+v", firstFg, lastFg)
	}

	// NoColor mode must leave all banner cells with ColorNone.
	noColCtx := ctx
	noColCtx.Caps.NoColor = true
	noColBuf := gfx.NewBuffer(b.Width()+2, 5)
	b.Render(noColCtx, noColBuf)
	for y := 0; y < noColBuf.Height; y++ {
		for x := 0; x < noColBuf.Width; x++ {
			c := noColBuf.At(x, y)
			if c.Style.Fg.IsSet() || c.Style.Bg.IsSet() {
				t.Fatalf("NoColor Banner leaked color at (%d,%d): %+v", x, y, c.Style)
			}
		}
	}

	b.SetText("GO")
	if b.Width() != gfx.BannerWidth("GO") {
		t.Fatalf("after SetText Width() = %d, want %d", b.Width(), gfx.BannerWidth("GO"))
	}
}

func TestArtBoxKindsDithersAndPhaseRules(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	tick := pulse.TickMsg{Tick: clock.Tick{At: t0, Epoch: 0, Seq: 1}}

	// Phase advances only when Animated() && !Paused.
	ab := NewArtBox(ArtPlasma)
	if ab.Speed != 0.15 || ab.Dither != gfx.DitherBayer8 || ab.Ramp != gfx.RampBlocks {
		t.Fatalf("unexpected ArtBox defaults: %+v", ab)
	}

	ab.Update(tick, testCtx(t0, true))
	if ab.Phase != 0.15 {
		t.Fatalf("Phase after animated tick = %v, want 0.15", ab.Phase)
	}

	ab.Paused = true
	ab.Update(tick, testCtx(t0, true))
	if ab.Phase != 0.15 {
		t.Fatalf("Paused ArtBox should not advance phase: %v", ab.Phase)
	}

	ab.Paused = false
	ab.Update(tick, testCtx(t0, false))
	if ab.Phase != 0.15 {
		t.Fatalf("Non-animated ArtBox should not advance phase: %v", ab.Phase)
	}

	// Non-animated Render is deterministic (ignores prior Phase).
	staticA := gfx.NewBuffer(20, 8)
	staticB := gfx.NewBuffer(20, 8)
	ab.Phase = 0
	ab.Render(testCtx(t0, false), staticA)
	ab.Phase = 3.14
	ab.Render(testCtx(t0, false), staticB)
	if staticA.PlainText() != staticB.PlainText() {
		t.Fatal("non-animated ArtBox should render deterministic static frame")
	}

	kinds := []ArtKind{ArtPlasma, ArtContour, ArtWave, ArtSphere, ArtDitherGradient, ArtTorus, ArtFlowField, ArtDitherCompare}
	modes := []gfx.DitherMode{
		gfx.DitherNone,
		gfx.DitherBayer2,
		gfx.DitherBayer4,
		gfx.DitherBayer8,
		gfx.DitherIGN,
		gfx.DitherBlueNoise,
		gfx.DitherFloydSteinberg,
		gfx.DitherAtkinson,
		gfx.DitherJarvis,
		gfx.DitherStucki,
	}

	for _, kind := range kinds {
		kind := kind
		t.Run(kind.String(), func(t *testing.T) {
			t.Parallel()
			if kind.String() == "" {
				t.Fatal("empty ArtKind.String()")
			}
			for _, mode := range modes {
				box := NewArtBox(kind)
				box.Dither = mode
				box.Phase = 0.7
				buf := gfx.NewBuffer(24, 10)
				box.Render(testCtx(t0, true), buf)

				// Also verify Dawn light theme and NoColor mode never panic or leak color.
				lightCtx := testCtx(t0, true)
				lightCtx.Theme = theme.Dawn()
				lightCtx.ThemeEpoch = lightCtx.Theme.Epoch
				box.Render(lightCtx, buf)

				noColCtx := testCtx(t0, true)
				noColCtx.Caps.NoColor = true
				ncBuf := gfx.NewBuffer(16, 6)
				box.Render(noColCtx, ncBuf)
				for y := 0; y < ncBuf.Height; y++ {
					for x := 0; x < ncBuf.Width; x++ {
						st := ncBuf.At(x, y).Style
						if st.Fg.IsSet() || st.Bg.IsSet() {
							t.Fatalf("%s/%s leaked color under NoColor at (%d,%d): %+v", kind, mode, x, y, st)
						}
					}
				}
			}
		})
	}
}

func TestImageViewModesAndCacheInvalidation(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	img := syntheticGradientImage(32, 32)
	iv := NewImageView(img)
	if iv.Mode != ImageHalfBlock || iv.Dither != gfx.DitherAtkinson || !iv.Colorize {
		t.Fatalf("unexpected ImageView defaults: %+v", iv)
	}

	for _, m := range []ImageMode{ImageHalfBlock, ImageBraille, ImageASCII} {
		if m.String() == "" {
			t.Fatalf("empty ImageMode(%d).String()", m)
		}
	}

	ctx := testCtx(t0, true)
	buf := gfx.NewBuffer(16, 8)

	// First render rasterizes once; repeated identical renders hit cache.
	iv.Render(ctx, buf)
	if iv.Renders() != 1 {
		t.Fatalf("first Renders() = %d, want 1", iv.Renders())
	}
	iv.Render(ctx, buf)
	iv.Render(ctx, buf)
	if iv.Renders() != 1 {
		t.Fatalf("settled frames re-dithered: Renders() = %d, want 1", iv.Renders())
	}

	// Mode changes invalidate cache and render distinct Braille / ASCII modes.
	iv.Mode = ImageBraille
	iv.Render(ctx, buf)
	if iv.Renders() != 2 {
		t.Fatalf("after ImageBraille Renders() = %d, want 2", iv.Renders())
	}
	hasBraille := false
	for _, r := range buf.PlainText() {
		if r >= 0x2800 && r <= 0x28FF {
			hasBraille = true
			break
		}
	}
	if !hasBraille {
		t.Fatalf("ImageBraille produced no Braille runes:\n%s", buf.PlainText())
	}

	iv.Mode = ImageASCII
	iv.UseThemePalette = true
	iv.Render(ctx, buf)
	if iv.Renders() != 3 {
		t.Fatalf("after ImageASCII Renders() = %d, want 3", iv.Renders())
	}

	// Resize invalidates cache.
	wideBuf := gfx.NewBuffer(24, 8)
	iv.Render(ctx, wideBuf)
	if iv.Renders() != 4 {
		t.Fatalf("after resize Renders() = %d, want 4", iv.Renders())
	}

	// ThemeEpoch change invalidates cache.
	ctx.ThemeEpoch++
	iv.Render(ctx, wideBuf)
	if iv.Renders() != 5 {
		t.Fatalf("after ThemeEpoch bump Renders() = %d, want 5", iv.Renders())
	}

	// SetImage invalidates cache; nil image renders blank without error.
	iv.SetImage(syntheticGradientImage(16, 16))
	iv.Render(ctx, wideBuf)
	if iv.Renders() != 6 {
		t.Fatalf("after SetImage Renders() = %d, want 6", iv.Renders())
	}
	iv.SetImage(nil)
	iv.Render(ctx, wideBuf)
	if iv.Renders() != 6 {
		t.Fatalf("nil image should not increment Renders(): %d", iv.Renders())
	}
}

func TestSparklineBrailleBlocksCapAndEdgeCases(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	sp := NewSparkline()
	if sp.MaxSamples != 128 || !sp.UseBraille || !sp.Gradient {
		t.Fatalf("unexpected Sparkline defaults: %+v", sp)
	}

	// Empty series renders cleanly with no panic.
	buf := gfx.NewBuffer(20, 4)
	sp.Render(ctx, buf)
	if strings.TrimSpace(buf.PlainText()) != "" {
		t.Fatalf("empty Sparkline rendered non-blank: %q", buf.PlainText())
	}

	// MaxSamples capping via Push and SetValues.
	sp.MaxSamples = 5
	for i := 1; i <= 8; i++ {
		sp.Push(float64(i))
	}
	vals := sp.Values()
	if len(vals) != 5 || vals[0] != 4 || vals[4] != 8 {
		t.Fatalf("Push capped values = %v, want [4 5 6 7 8]", vals)
	}

	// Braille mode emits Braille patterns with gradient colors.
	sp.Render(ctx, buf)
	hasLitBraille := false
	for y := 0; y < buf.Height; y++ {
		for x := 0; x < buf.Width; x++ {
			if r := buf.At(x, y).Rune; r > 0x2800 && r <= 0x28FF {
				hasLitBraille = true
			}
		}
	}
	if !hasLitBraille {
		t.Fatalf("Braille Sparkline produced no lit dots:\n%s", buf.PlainText())
	}

	// Block bar mode renders Unicode block runes ▁..█.
	sp.UseBraille = false
	blockBuf := gfx.NewBuffer(10, 3)
	sp.Render(ctx, blockBuf)
	hasBlock := false
	for _, r := range blockBuf.PlainText() {
		if strings.ContainsRune(sparkBlockRunes, r) {
			hasBlock = true
			break
		}
	}
	if !hasBlock {
		t.Fatalf("block Sparkline rendered no block runes:\n%s", blockBuf.PlainText())
	}
	// Left and right bars should have distinct gradient Fg colors.
	if blockBuf.At(0, 2).Style.Fg == blockBuf.At(9, 2).Style.Fg {
		t.Fatal("block Sparkline should apply horizontal Blend1D gradient")
	}

	// Constant series renders safely without NaN/div-by-zero in both modes.
	sp.SetValues([]float64{42, 42, 42, 42})
	sp.UseBraille = true
	sp.Render(ctx, buf)
	sp.UseBraille = false
	sp.Render(ctx, blockBuf)
	if strings.TrimSpace(blockBuf.PlainText()) == "" {
		t.Fatal("constant Sparkline rendered blank in block mode")
	}
}
