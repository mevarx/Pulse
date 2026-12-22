package gfx

import (
	"strings"
	"testing"
)

func TestRenderBannerAndWidth(t *testing.T) {
	t.Parallel()

	if w := BannerWidth(""); w != 0 {
		t.Fatalf("BannerWidth(\"\") = %d, want 0", w)
	}
	// "PULSE": 5 glyphs of width 5 + 4 spaces = 29 cols.
	if w := BannerWidth("pulse"); w != 29 {
		t.Fatalf("BannerWidth(\"pulse\") = %d, want 29", w)
	}

	buf := NewBuffer(40, 7)
	grad := []Color{RGB(100, 160, 255), RGB(120, 240, 200)}
	w, h := RenderBanner(buf, 2, 1, "pulse!", RGB(255, 255, 255), Color{}, grad)
	if h != 5 || w != BannerWidth("pulse!") {
		t.Fatalf("RenderBanner returned (%d,%d), want (%d,5)", w, h, BannerWidth("pulse!"))
	}

	plain := buf.PlainText()
	if !strings.Contains(plain, "█") {
		t.Fatalf("expected block glyphs in RenderBanner output:\n%s", plain)
	}
	// Left and right solid banner columns should carry distinct gradient colors.
	leftFg := buf.At(2, 1).Style.Fg
	rightFg := buf.At(2+w-1, 1).Style.Fg
	if !leftFg.IsSet() || !rightFg.IsSet() || leftFg == rightFg {
		t.Errorf("expected horizontal gradient across banner: left=%+v right=%+v", leftFg, rightFg)
	}

	// Verify all digits and punctuation render without panic.
	buf2 := NewBuffer(120, 5)
	RenderBanner(buf2, 0, 0, "0123456789-./:!? AZ", RGB(220, 220, 220), RGB(10, 12, 16), nil)
	if !strings.Contains(buf2.PlainText(), "█") {
		t.Error("expected non-empty banner for digits/punctuation")
	}
}

func TestDrawPlasmaContourWaveAndSphere(t *testing.T) {
	t.Parallel()

	t.Run("plasma", func(t *testing.T) {
		t.Parallel()
		b1 := NewBuffer(24, 10)
		b2 := NewBuffer(24, 10)
		DrawPlasma(b1, 0, 0, 24, 10, 0.0, nil, DitherBayer8)
		DrawPlasma(b2, 0, 0, 24, 10, 1.5, nil, DitherBayer8)
		if b1.Cells[24*4+12] == b2.Cells[24*4+12] && b1.Cells[24*2+6] == b2.Cells[24*2+6] {
			t.Error("expected DrawPlasma to animate with phase")
		}
		// Error-diffusion plasma path also works cleanly.
		b3 := NewBuffer(24, 10)
		DrawPlasma(b3, 0, 0, 24, 10, 0.5, nil, DitherAtkinson)
		if !b3.At(12, 5).Style.Bg.IsSet() {
			t.Error("expected Atkinson DrawPlasma to paint pixels")
		}
	})

	t.Run("contour", func(t *testing.T) {
		t.Parallel()
		b1 := NewBuffer(24, 10)
		b2 := NewBuffer(24, 10)
		st := Style{Fg: RGB(120, 200, 255)}
		DrawContour(b1, 0, 0, 24, 10, 0.0, st)
		DrawContour(b2, 0, 0, 24, 10, 1.2, st)

		nonEmpty := 0
		for _, c := range b1.Cells {
			if c.Rune > 0x2800 && c.Rune <= 0x28FF {
				nonEmpty++
			}
		}
		if nonEmpty == 0 {
			t.Fatal("expected contour lines to draw non-empty Braille dots")
		}
		if b1.PlainText() == b2.PlainText() {
			t.Error("expected DrawContour to animate with phase")
		}
	})

	t.Run("wave", func(t *testing.T) {
		t.Parallel()
		b1 := NewBuffer(24, 8)
		b2 := NewBuffer(24, 8)
		DrawWave(b1, 0, 0, 24, 8, 0.0, RGB(80, 160, 255), RGB(120, 240, 190))
		DrawWave(b2, 0, 0, 24, 8, 1.4, RGB(80, 160, 255), RGB(120, 240, 190))

		if b1.PlainText() == b2.PlainText() {
			t.Error("expected DrawWave to animate with phase")
		}
	})

	t.Run("shaded_sphere", func(t *testing.T) {
		t.Parallel()
		bBayer := NewBuffer(24, 12)
		bAtk := NewBuffer(24, 12)
		bRot := NewBuffer(24, 12)
		DrawShadedSphere(bBayer, 0, 0, 24, 12, 0.4, nil, DitherBayer8)
		DrawShadedSphere(bAtk, 0, 0, 24, 12, 0.4, nil, DitherAtkinson)
		DrawShadedSphere(bRot, 0, 0, 24, 12, 2.2, nil, DitherBayer8)

		sameCells := func(a, b *Buffer) bool {
			for i := range a.Cells {
				if a.Cells[i] != b.Cells[i] {
					return false
				}
			}
			return true
		}
		if sameCells(bBayer, bAtk) {
			t.Error("expected DrawShadedSphere Bayer8 and Atkinson outputs to differ")
		}
		if sameCells(bBayer, bRot) {
			t.Error("expected DrawShadedSphere to change lighting with phase")
		}
	})
}

func TestStyledBannersTorusFlowAndCompare(t *testing.T) {
	t.Parallel()

	t.Run("styled_banners", func(t *testing.T) {
		t.Parallel()
		grad := []Color{RGB(96, 165, 250), RGB(192, 132, 252)}
		for _, style := range []BannerStyle{BannerBlock, BannerShadow, BannerHalfBlock, BannerASCII} {
			w, h := StyledBannerSize("PULSE", style)
			if w <= 0 || h <= 0 {
				t.Fatalf("style %s returned invalid size %dx%d", style, w, h)
			}
			buf := NewBuffer(w+2, h+1)
			rw, rh := RenderStyledBanner(buf, 0, 0, "PULSE", RGB(240, 240, 255), RGB(14, 18, 28), grad, style)
			if rw != w || rh != h {
				t.Fatalf("style %s rendered (%d,%d), want (%d,%d)", style, rw, rh, w, h)
			}
			plain := buf.PlainText()
			if strings.TrimSpace(plain) == "" {
				t.Fatalf("style %s rendered blank banner", style)
			}
			if style == BannerASCII && strings.ContainsRune(plain, '█') {
				t.Fatalf("BannerASCII emitted non-ASCII block glyph:\n%s", plain)
			}
		}
	})

	t.Run("torus_all_modes", func(t *testing.T) {
		t.Parallel()
		for _, rm := range []ArtRenderMode{ArtModeHalfBlock, ArtModeASCII, ArtModeEdgeASCII, ArtModeBraille, ArtModeBlocks} {
			b1 := NewBuffer(36, 16)
			b2 := NewBuffer(36, 16)
			DrawTorus(b1, 0, 0, 36, 16, 0.4, nil, DitherBlueNoise, rm)
			DrawTorus(b2, 0, 0, 36, 16, 1.8, nil, DitherBlueNoise, rm)
			if strings.TrimSpace(b1.PlainText()) == "" && rm != ArtModeHalfBlock {
				t.Fatalf("DrawTorus(%s) rendered blank", rm)
			}
			same := true
			for i := range b1.Cells {
				if b1.Cells[i] != b2.Cells[i] {
					same = false
					break
				}
			}
			if same {
				t.Fatalf("DrawTorus(%s) did not animate with phase", rm)
			}
		}
	})

	t.Run("flow_field", func(t *testing.T) {
		t.Parallel()
		b1 := NewBuffer(32, 12)
		b2 := NewBuffer(32, 12)
		DrawFlowField(b1, 0, 0, 32, 12, 0.2, nil, ArtModeAuto)
		DrawFlowField(b2, 0, 0, 32, 12, 1.5, nil, ArtModeASCII)
		if b1.PlainText() == b2.PlainText() {
			t.Error("expected DrawFlowField auto vs ASCII to differ")
		}
		for _, c := range b2.Cells {
			if c.Rune > 127 {
				t.Fatalf("pure ASCII flow field emitted non-ASCII rune %q", c.Rune)
			}
		}
	})

	t.Run("dither_compare", func(t *testing.T) {
		t.Parallel()
		buf := NewBuffer(60, 24)
		DrawDitherCompare(buf, 0, 0, 60, 24, 0.3, nil, true)
		plain := buf.PlainText()
		for _, label := range []string{"NONE", "BAYER", "BLUE NOISE", "JARVIS", "STUCKI", "ATKINSON"} {
			if !strings.Contains(plain, label) {
				t.Errorf("DrawDitherCompare missing label %q", label)
			}
		}
	})
}
