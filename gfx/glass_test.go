package gfx

import (
	"math"
	"testing"
)

func TestMaterialStringAndDefaults(t *testing.T) {
	t.Parallel()

	cases := []struct {
		mat  Material
		want string
	}{
		{MaterialSolid, "solid"},
		{MaterialClear, "clear"},
		{MaterialBlurred, "blurred"},
		{MaterialGlass, "glass"},
		{Material(99), "solid"},
	}
	for _, tc := range cases {
		if got := tc.mat.String(); got != tc.want {
			t.Errorf("Material(%d).String() = %q, want %q", tc.mat, got, tc.want)
		}
	}

	tint := RGB(21, 24, 32)
	accent := RGB(156, 197, 248)
	glass := DefaultGlassOpts(MaterialGlass, tint, accent, true)
	if glass.TintAlpha <= 0 || glass.TintAlpha >= 0.5 {
		t.Errorf("unexpected Glass TintAlpha: %v", glass.TintAlpha)
	}
	if glass.Vibrancy < 1.2 {
		t.Errorf("expected Glass Vibrancy >= 1.2, got %v", glass.Vibrancy)
	}
	if !glass.Shadow || glass.ShadowStrength <= 0 {
		t.Errorf("expected Glass shadow enabled by default: %+v", glass)
	}
	if glass.Border != BorderRounded {
		t.Errorf("expected default border BorderRounded, got %+v", glass.Border)
	}

	solid := DefaultGlassOpts(MaterialSolid, tint, accent, true)
	if solid.TintAlpha != 1.0 {
		t.Errorf("Solid TintAlpha = %v, want 1.0", solid.TintAlpha)
	}
}

func TestApplyShadowMultiplicativeDarkening(t *testing.T) {
	t.Parallel()

	buf := NewBuffer(16, 10)
	origFg := RGB(200, 180, 160)
	origBg := RGB(80, 120, 160)
	buf.FillRect(0, 0, 16, 10, 'X', Style{Fg: origFg, Bg: origBg})

	// Modal rect at (3, 2, 6, 4) -> right shadow at x=9,10 y=3..6; bottom shadow at x=5..8 y=6.
	ApplyShadow(buf, 3, 2, 6, 4, 0.45)

	// Unaffected cells outside shadow remain unchanged.
	if got := buf.At(0, 0); got.Rune != 'X' || got.Style.Bg != origBg || got.Style.Fg != origFg {
		t.Errorf("cell outside shadow mutated: %+v", got)
	}
	// Top-right cell at (9, 2) is above shadow start y+1=3 -> untouched.
	if got := buf.At(9, 2); got.Style.Bg != origBg {
		t.Errorf("cell (9,2) above shadow should be untouched: %+v", got)
	}
	// Bottom-left cell at (4, 6) is left of shadow start x+2=5 -> untouched.
	if got := buf.At(4, 6); got.Style.Bg != origBg {
		t.Errorf("cell (4,6) left of shadow should be untouched: %+v", got)
	}

	// Inner right shadow (9, 3) and bottom shadow (5, 6): darkened by ~0.55 while preserving rune 'X'!
	for _, pt := range [][2]int{{9, 3}, {9, 6}, {5, 6}, {8, 6}} {
		c := buf.At(pt[0], pt[1])
		if c.Rune != 'X' {
			t.Errorf("shadow cell %v overwrote rune: got %q, want 'X'", pt, c.Rune)
		}
		if c.Style.Bg.RelativeLuminance() >= origBg.RelativeLuminance() {
			t.Errorf("shadow cell %v Bg not darkened: %+v vs %+v", pt, c.Style.Bg, origBg)
		}
		if c.Style.Fg.RelativeLuminance() >= origFg.RelativeLuminance() {
			t.Errorf("shadow cell %v Fg not darkened: %+v vs %+v", pt, c.Style.Fg, origFg)
		}
		// Ensure it's multiplicative (not stamped pure black).
		if c.Style.Bg == RGB(0, 0, 0) {
			t.Errorf("shadow cell %v stamped opaque black instead of multiplicative darken", pt)
		}
	}

	// Outer right penumbra column (10, 3) is darkened, but softer than inner column (9, 3).
	inner := buf.At(9, 3).Style.Bg.RelativeLuminance()
	outer := buf.At(10, 3).Style.Bg.RelativeLuminance()
	if !(outer > inner && outer < origBg.RelativeLuminance()) {
		t.Errorf("expected soft penumbra outer (%v) between inner (%v) and orig (%v)",
			outer, inner, origBg.RelativeLuminance())
	}
}

func TestApplyGlassRectAllMaterials(t *testing.T) {
	t.Parallel()

	tint := RGB(21, 24, 32)
	accent := RGB(156, 197, 248)
	bgBackdrop := RGB(60, 140, 210)
	fgBackdrop := RGB(240, 240, 240)

	makeBackdrop := func() *Buffer {
		b := NewBuffer(12, 8)
		b.FillRect(0, 0, 12, 8, 'A', Style{Fg: fgBackdrop, Bg: bgBackdrop})
		return b
	}

	t.Run("solid", func(t *testing.T) {
		t.Parallel()
		b := makeBackdrop()
		ApplyGlassRect(b, 2, 1, 8, 6, DefaultGlassOpts(MaterialSolid, tint, accent, true))
		c := b.At(4, 3)
		if c.Rune != ' ' || c.Style.Bg != tint {
			t.Errorf("Solid cell = %+v, want space with Bg %+v", c, tint)
		}
		if b.At(0, 0).Style.Bg != bgBackdrop {
			t.Error("Solid escaped rect bounds")
		}
	})

	t.Run("clear", func(t *testing.T) {
		t.Parallel()
		b := makeBackdrop()
		ApplyGlassRect(b, 2, 1, 8, 6, DefaultGlassOpts(MaterialClear, tint, accent, true))
		c := b.At(4, 3)
		if c.Rune != 'A' {
			t.Errorf("Clear should preserve backdrop rune 'A', got %q", c.Rune)
		}
		// Very close to original backdrop (ultra-light tint).
		if math.Abs(float64(c.Style.Bg.B)-float64(bgBackdrop.B)) > 25 {
			t.Errorf("Clear tinted too heavily: got %+v from %+v", c.Style.Bg, bgBackdrop)
		}
	})

	t.Run("blurred", func(t *testing.T) {
		t.Parallel()
		b := makeBackdrop()
		ApplyGlassRect(b, 2, 1, 8, 6, DefaultGlassOpts(MaterialBlurred, tint, accent, true))
		c := b.At(4, 3)
		if c.Rune != 'A' || c.Style.Attrs&AttrDim == 0 {
			t.Errorf("Blurred should preserve rune and dim backdrop: %+v", c)
		}
		// Much closer to tint than Clear is.
		if c.Style.Bg.B >= bgBackdrop.B-60 {
			t.Errorf("Blurred did not frost strongly enough toward tint: %+v", c.Style.Bg)
		}
	})

	t.Run("glass_sheen_and_determinism", func(t *testing.T) {
		t.Parallel()
		b1 := makeBackdrop()
		b2 := makeBackdrop()
		opts := DefaultGlassOpts(MaterialGlass, tint, accent, true)
		ApplyGlassRect(b1, 2, 1, 8, 6, opts)
		ApplyGlassRect(b2, 2, 1, 8, 6, opts)

		// Deterministic frost grain: two identical passes match cell-for-cell.
		for y := 0; y < b1.Height; y++ {
			for x := 0; x < b1.Width; x++ {
				if b1.At(x, y) != b2.At(x, y) {
					t.Fatalf("non-deterministic glass cell at (%d,%d): %+v vs %+v", x, y, b1.At(x, y), b2.At(x, y))
				}
			}
		}

		// Vertical optical sheen: top row (y=1) has higher average luminance than bottom row (y=6).
		var topLum, botLum float64
		for x := 2; x < 10; x++ {
			topLum += b1.At(x, 1).Style.Bg.RelativeLuminance()
			botLum += b1.At(x, 6).Style.Bg.RelativeLuminance()
		}
		if topLum <= botLum {
			t.Errorf("expected top glass sheen (%v) > bottom depth (%v)", topLum, botLum)
		}
	})
}

func TestDrawGlassBorderTahoeCornerLightAsymmetry(t *testing.T) {
	t.Parallel()

	buf := NewBuffer(20, 10)
	tint := RGB(21, 24, 32)
	accent := RGB(156, 197, 248)
	opts := DefaultGlassOpts(MaterialGlass, tint, accent, true)

	ApplyGlassRect(buf, 2, 1, 16, 8, opts)
	DrawGlassBorder(buf, 2, 1, 16, 8, opts)

	tl := buf.At(2, 1)
	tr := buf.At(17, 1)
	bl := buf.At(2, 8)
	br := buf.At(17, 8)

	if tl.Rune != '╭' || tr.Rune != '╮' || bl.Rune != '╰' || br.Rune != '╯' {
		t.Fatalf("unexpected corner runes: TL=%q TR=%q BL=%q BR=%q", tl.Rune, tr.Rune, bl.Rune, br.Rune)
	}

	tlLum := tl.Style.Fg.RelativeLuminance()
	trLum := tr.Style.Fg.RelativeLuminance()
	blLum := bl.Style.Fg.RelativeLuminance()
	brLum := br.Style.Fg.RelativeLuminance()

	// Tahoe optical physics: TL & BR corners are both brighter than TR & BL corners!
	if tlLum <= trLum || tlLum <= blLum {
		t.Errorf("TL corner (%v) should be brighter than TR (%v) and BL (%v)", tlLum, trLum, blLum)
	}
	if brLum <= trLum || brLum <= blLum {
		t.Errorf("BR corner (%v) should be brighter than TR (%v) and BL (%v)", brLum, trLum, blLum)
	}
}

func TestLightThemeGlassContrastAndMaterials(t *testing.T) {
	t.Parallel()

	// Dawn light theme palette values.
	tint := RGB(255, 255, 255)
	accent := RGB(37, 99, 235)
	bgBackdrop := RGB(214, 224, 240)
	fgBackdrop := RGB(30, 41, 59)

	// Softer drop shadow on light surfaces vs dark surfaces.
	lightGlass := DefaultGlassOpts(MaterialGlass, tint, accent, false)
	darkGlass := DefaultGlassOpts(MaterialGlass, RGB(21, 24, 32), accent, true)
	if lightGlass.ShadowStrength >= darkGlass.ShadowStrength {
		t.Errorf("expected softer light shadow (%v) than dark shadow (%v)",
			lightGlass.ShadowStrength, darkGlass.ShadowStrength)
	}
	if lightGlass.ShadowStrength < 0.15 || lightGlass.ShadowStrength > 0.30 {
		t.Errorf("light ShadowStrength = %v, expected ~0.22", lightGlass.ShadowStrength)
	}

	// Render all 4 materials over identical light backdrop and verify distinct progression:
	// Clear (closest to backdrop) < Glass < Blurred < Solid (pure tint).
	sampleLum := func(mat Material) (Color, float64) {
		b := NewBuffer(16, 10)
		b.FillRect(0, 0, 16, 10, 'L', Style{Fg: fgBackdrop, Bg: bgBackdrop})
		opts := DefaultGlassOpts(mat, tint, accent, false)
		ApplyGlassRect(b, 2, 1, 12, 8, opts)
		c := b.At(8, 5).Style.Bg
		return c, c.RelativeLuminance()
	}

	cClear, lumClear := sampleLum(MaterialClear)
	cGlass, lumGlass := sampleLum(MaterialGlass)
	cBlurred, lumBlurred := sampleLum(MaterialBlurred)
	cSolid, lumSolid := sampleLum(MaterialSolid)

	if !(lumClear < lumGlass && lumGlass < lumBlurred && lumBlurred < lumSolid) {
		t.Errorf("expected airy light material progression Clear < Glass < Blurred < Solid, got Clear=%+v(%v) Glass=%+v(%v) Blurred=%+v(%v) Solid=%+v(%v)",
			cClear, lumClear, cGlass, lumGlass, cBlurred, lumBlurred, cSolid, lumSolid)
	}

	// Verify light glass border keeps a visible hairline at TR/BL and bright specular glint at TL/BR.
	buf := NewBuffer(20, 10)
	buf.FillRect(0, 0, 20, 10, ' ', Style{Fg: fgBackdrop, Bg: RGB(248, 250, 252)})
	ApplyGlassRect(buf, 2, 1, 16, 8, lightGlass)
	DrawGlassBorder(buf, 2, 1, 16, 8, lightGlass)

	tlLum := buf.At(2, 1).Style.Fg.RelativeLuminance()
	trLum := buf.At(17, 1).Style.Fg.RelativeLuminance()
	blLum := buf.At(2, 8).Style.Fg.RelativeLuminance()
	brLum := buf.At(17, 8).Style.Fg.RelativeLuminance()
	if tlLum <= trLum || tlLum <= blLum || brLum <= trLum || brLum <= blLum {
		t.Errorf("light Tahoe border asymmetry failed: TL=%v BR=%v TR=%v BL=%v", tlLum, brLum, trLum, blLum)
	}
	// Shadowed hairline (BL) must remain clearly distinguishable from pure white (not washed out).
	if blLum > 0.70 {
		t.Errorf("light border shadowed hairline too washed out: BL lum=%v", blLum)
	}
}

func TestGlassWideRuneSafetyAndCompositorTransparency(t *testing.T) {
	t.Parallel()

	canvas := NewBuffer(16, 6)
	canvas.FillRect(0, 0, 16, 6, '.', Style{Fg: RGB(180, 180, 190), Bg: RGB(20, 40, 80)})
	// Place wide CJK runes across the glass boundary and interior.
	canvas.WriteString(1, 2, "日本語テスト", Style{Fg: RGB(230, 230, 240), Bg: RGB(30, 60, 110)})

	// Create a modal buffer with transparent interior spaces (Style{}) and styled multi-word text.
	modal := NewBuffer(12, 4)
	modal.Clear(Style{}) // Rune=' ', Style.IsZero() -> transparent over glass!
	modal.WriteString(1, 0, " Hi Glass ", Style{Fg: RGB(156, 197, 248)}.Bold())
	modal.WriteString(2, 1, "Run cmd", Style{Fg: RGB(255, 255, 255)}.Bold())
	modal.WriteString(2, 2, "Badge", Style{Fg: RGB(10, 10, 10), Bg: RGB(156, 197, 248)})

	glassOpts := DefaultGlassOpts(MaterialGlass, RGB(21, 24, 32), RGB(156, 197, 248), true)

	comp := NewCompositor()
	comp.Add(Layer{Buf: modal, X: 2, Y: 1, Z: 10, Glass: &glassOpts})
	comp.Compose(canvas)

	// Border was drawn by Glass optics since modal corners were transparent spaces.
	if got := canvas.At(2, 1).Rune; got != '╭' {
		t.Errorf("expected Tahoe glass border corner '╭' at (2,1), got %q", got)
	}

	// Styled multi-word title space overwrote underlying '─' border rune while inheriting glass Bg!
	titleSpace := canvas.At(6, 1) // space between "Hi" and "Glass" on top border row
	if titleSpace.Rune != ' ' || !titleSpace.Style.Bg.IsSet() {
		t.Errorf("expected styled title space at (6,1) to clear '─' and inherit glass Bg, got %+v", titleSpace)
	}

	// Styled multi-word body space overwrote underlying backdrop glyph while inheriting glass Bg!
	bodySpace := canvas.At(7, 2) // space between "Run" and "cmd"
	if bodySpace.Rune != ' ' || !bodySpace.Style.Bg.IsSet() {
		t.Errorf("expected styled body space at (7,2) to clear backdrop and inherit glass Bg, got %+v", bodySpace)
	}

	// Foreground text 'R' at (4,2) inherited frosted glass Bg (not ColorNone!).
	textCell := canvas.At(4, 2)
	if textCell.Rune != 'R' || textCell.Style.Fg != RGB(255, 255, 255) || textCell.Style.Attrs&AttrBold == 0 {
		t.Errorf("unexpected modal text cell at (4,2): %+v", textCell)
	}
	if !textCell.Style.Bg.IsSet() {
		t.Errorf("expected modal text cell to inherit frosted glass Bg, got ColorNone")
	}

	// Explicit badge Bg at (4,3) is preserved.
	badgeCell := canvas.At(4, 3)
	if badgeCell.Rune != 'B' || badgeCell.Style.Bg != RGB(156, 197, 248) {
		t.Errorf("explicit badge Bg not preserved: %+v", badgeCell)
	}

	// Verify no orphaned wide-rune halves exist anywhere in canvas!
	for y := 0; y < canvas.Height; y++ {
		for x := 0; x < canvas.Width; x++ {
			c := canvas.At(x, y)
			if c.Width == 2 {
				if x+1 >= canvas.Width || canvas.At(x+1, y).Width != 0 {
					t.Errorf("broken wide rune lead at (%d,%d): next=%+v", x, y, canvas.At(x+1, y))
				}
			}
			if c.Width == 0 {
				if x == 0 || canvas.At(x-1, y).Width != 2 {
					t.Errorf("orphaned wide rune continuation at (%d,%d): prev=%+v", x, y, canvas.At(x-1, y))
				}
			}
		}
	}
}

func BenchmarkApplyGlassRect(b *testing.B) {
	buf := NewBuffer(120, 40)
	buf.FillRect(0, 0, 120, 40, '.', Style{Fg: RGB(200, 210, 225), Bg: RGB(20, 32, 54)})
	opts := DefaultGlassOpts(MaterialGlass, RGB(21, 24, 32), RGB(156, 197, 248), true)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ApplyGlassRect(buf, 30, 10, 60, 20, opts)
	}
}

func BenchmarkCompositorGlass(b *testing.B) {
	canvas := NewBuffer(120, 40)
	bg := NewBuffer(120, 40)
	bg.FillRect(0, 0, 120, 40, ' ', Style{Fg: RGB(200, 210, 225), Bg: RGB(15, 22, 36)})
	for y := 0; y < 40; y++ {
		bg.WriteString(2, y, "underlying transcript line behind liquid glass", Style{Fg: RGB(200, 210, 225), Bg: RGB(15, 22, 36)})
	}

	mx, my, mw, mh := CenterRect(120, 40, 60, 18)
	modal := NewBuffer(mw, mh)
	modal.Clear(Style{})
	modal.WriteString(2, 2, "Liquid Glass Modal", Style{Fg: RGB(255, 255, 255)}.Bold())
	modal.WriteString(2, 4, "Frosted backdrop shines through transparent cells.", Style{Fg: RGB(220, 228, 240)})

	glassOpts := DefaultGlassOpts(MaterialGlass, RGB(21, 24, 32), RGB(156, 197, 248), true)
	comp := NewCompositor()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		comp.Reset()
		comp.Add(Layer{Buf: bg, X: 0, Y: 0, Z: 0})
		comp.Add(Layer{Buf: modal, X: mx, Y: my, Z: 10, Glass: &glassOpts})
		comp.Compose(canvas)
	}
}
