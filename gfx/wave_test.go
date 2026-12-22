package gfx

import (
	"testing"
)

func TestPerlinNoise2DBoundsAndDeterminism(t *testing.T) {
	t.Parallel()

	minV, maxV := 1e9, -1e9
	for y := -10; y <= 10; y++ {
		for x := -10; x <= 10; x++ {
			v := PerlinNoise2D(float64(x)*0.37, float64(y)*0.41)
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	if minV >= -0.2 || maxV <= 0.2 {
		t.Fatalf("expected PerlinNoise2D to span negative and positive range, got [%v, %v]", minV, maxV)
	}
	if a, b := PerlinNoise2D(1.23, 4.56), PerlinNoise2D(1.23, 4.56); a != b {
		t.Fatalf("PerlinNoise2D not deterministic: %v vs %v", a, b)
	}
}

func TestDitherWaveModesAndInteractivity(t *testing.T) {
	t.Parallel()

	opts := DefaultDitherWaveOpts()
	opts.Intro = false

	// Ensure all 13 dither modes render non-empty, varied pixel grids.
	modes := []DitherMode{
		DitherNone, DitherBayer2, DitherBayer4, DitherBayer8, DitherBlueNoise,
		DitherIGN, DitherHalftone, DitherLines, DitherCrosshatch,
		DitherFloydSteinberg, DitherAtkinson, DitherJarvis, DitherStucki,
	}
	for _, mode := range modes {
		o := opts
		o.Dither = mode
		grid := RenderDitherWaveGrid(48, 24, 0.5, o, nil)
		unique := make(map[Color]bool)
		for _, p := range grid.Pixels {
			unique[p] = true
		}
		if len(unique) < 2 {
			t.Fatalf("mode %s produced flat output (%d unique color)", mode, len(unique))
		}
	}

	// Verify palette mode strictly emits palette colors.
	pal := []Color{RGB(8, 10, 16), RGB(80, 110, 170), RGB(230, 240, 255)}
	palSet := map[Color]bool{pal[0]: true, pal[1]: true, pal[2]: true}
	po := opts
	po.Palette = pal
	pGrid := RenderDitherWaveGrid(40, 20, 0.2, po, nil)
	for i, c := range pGrid.Pixels {
		if !palSet[c] {
			t.Fatalf("palette pixel %d = %+v not in palette", i, c)
		}
	}

	// Verify pointer trail erase vs reveal and click ripple affect field output.
	base := RenderDitherWaveGrid(32, 32, 0.4, opts, nil)

	stErase := NewDitherWaveState(false)
	stErase.aspect = 1.0
	stErase.SetPointer(0.5, 0.5, true)
	for i := 0; i < 6; i++ {
		stErase.Step(0.05, opts, true)
	}
	erased := RenderDitherWaveGrid(32, 32, 0.4, opts, stErase)

	stRipple := NewDitherWaveState(false)
	stRipple.aspect = 1.0
	stRipple.AddRipple(0.5, 0.5)
	stRipple.Step(0.2, opts, true)
	if !stRipple.Busy() {
		t.Fatal("expected state with active ripple to report Busy() == true")
	}
	rippled := RenderDitherWaveGrid(32, 32, 0.4, opts, stRipple)

	diff := func(a, b *PixelGrid) int {
		n := 0
		for i := range a.Pixels {
			if a.Pixels[i] != b.Pixels[i] {
				n++
			}
		}
		return n
	}
	if diff(base, erased) == 0 {
		t.Error("expected WaveErase pointer trail to alter wave output")
	}
	if diff(base, rippled) == 0 {
		t.Error("expected click ripple to alter wave output")
	}

	// Verify DrawDitherWave across sub-cell and ASCII render modes.
	for _, rm := range []ArtRenderMode{ArtModeBraille, ArtModeSextant, ArtModeHalfBlock, ArtModeBlocks} {
		buf := NewBuffer(24, 10)
		DrawDitherWave(buf, 0, 0, 24, 10, 0.5, opts, rm, nil)
		nonZero := 0
		for _, c := range buf.Cells {
			if c.Style.Bg.IsSet() || c.Style.Fg.IsSet() {
				nonZero++
			}
		}
		if nonZero != len(buf.Cells) {
			t.Errorf("renderMode %s filled %d/%d cells", rm, nonZero, len(buf.Cells))
		}
	}
}

func TestDitherWaveIntroReveal(t *testing.T) {
	t.Parallel()

	opts := DefaultDitherWaveOpts()
	opts.Intro = true
	st := NewDitherWaveState(true)
	if !st.Busy() {
		t.Fatal("expected intro state to start busy")
	}
	// At reveal == 0.0 corners must remain pure background.
	g0 := RenderDitherWaveGrid(24, 16, 0.2, opts, st)
	if g0.At(0, 0) != opts.Background {
		t.Fatalf("expected corner at intro start to equal background %+v, got %+v", opts.Background, g0.At(0, 0))
	}
	for i := 0; i < 60; i++ {
		st.Step(0.05, opts, true)
	}
	if st.Reveal != 1.0 {
		t.Fatalf("expected intro reveal to finish at 1.0, got %v", st.Reveal)
	}
}

func BenchmarkDrawDitherWaveHalfBlock(b *testing.B) {
	dst := NewBuffer(80, 24)
	opts := DefaultDitherWaveOpts()
	opts.Intro = false
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DrawDitherWave(dst, 0, 0, 80, 24, 0.5, opts, ArtModeHalfBlock, nil)
	}
}
