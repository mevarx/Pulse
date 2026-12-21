package gfx

import (
	"math"
	"testing"
)

func TestColorAndHex(t *testing.T) {
	t.Parallel()

	if (Color{}).IsSet() {
		t.Fatal("zero Color should not be set")
	}
	if NoColor().IsSet() {
		t.Fatal("NoColor should not be set")
	}

	c16 := ANSI16(20)
	if c16.Kind != ColorANSI16 || c16.Index != 15 {
		t.Fatalf("ANSI16(20) = %+v, want Index 15", c16)
	}

	c256 := ANSI256(196)
	if !c256.IsSet() || c256.ToANSI256() != 196 {
		t.Fatalf("ANSI256(196) mismatch: %+v", c256)
	}
	r, g, b := c256.ToRGB()
	if r != 255 || g != 0 || b != 0 {
		t.Fatalf("ANSI256(196).ToRGB() = (%d,%d,%d), want (255,0,0)", r, g, b)
	}

	hexCases := []struct {
		in      string
		want    Color
		wantErr bool
	}{
		{"#ff00aa", RGB(255, 0, 170), false},
		{"#FF00AA", RGB(255, 0, 170), false},
		{"00ff80", RGB(0, 255, 128), false},
		{"#f0a", RGB(255, 0, 170), false},
		{"08f", RGB(0, 136, 255), false},
		{"", Color{}, true},
		{"#12", Color{}, true},
		{"#12345", Color{}, true},
		{"#zzzzzz", Color{}, true},
		{"#ggg", Color{}, true},
	}

	for _, tc := range hexCases {
		got, err := Hex(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Hex(%q) expected error, got %+v", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Hex(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Hex(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestLuminanceAndContrast(t *testing.T) {
	t.Parallel()

	black := RGB(0, 0, 0)
	white := RGB(255, 255, 255)

	if l := black.RelativeLuminance(); l != 0 {
		t.Errorf("black luminance = %v, want 0", l)
	}
	if l := white.RelativeLuminance(); math.Abs(l-1.0) > 1e-6 {
		t.Errorf("white luminance = %v, want 1", l)
	}
	if cr := ContrastRatio(black, white); math.Abs(cr-21.0) > 1e-6 {
		t.Errorf("black/white contrast = %v, want 21", cr)
	}
	if cr := ContrastRatio(white, black); math.Abs(cr-21.0) > 1e-6 {
		t.Errorf("white/black contrast = %v, want 21 (symmetric)", cr)
	}
	if cr := ContrastRatio(RGB(100, 150, 200), RGB(100, 150, 200)); math.Abs(cr-1.0) > 1e-6 {
		t.Errorf("identical color contrast = %v, want 1", cr)
	}
}

func TestStyleImmutability(t *testing.T) {
	t.Parallel()

	base := Style{}
	if !base.IsZero() {
		t.Fatal("zero Style should report IsZero() == true")
	}

	derived := base.
		WithFg(RGB(255, 100, 50)).
		WithBg(ANSI256(236)).
		Bold().
		Dim().
		Italic().
		Underline().
		Blink().
		Reverse().
		Strike()

	if !base.IsZero() {
		t.Fatal("fluent builders mutated base Style")
	}
	wantAttrs := AttrBold | AttrDim | AttrItalic | AttrUnderline | AttrBlink | AttrReverse | AttrStrike
	if derived.Attrs != wantAttrs {
		t.Fatalf("derived.Attrs = %08b, want %08b", derived.Attrs, wantAttrs)
	}
	withoutBold := derived.WithoutAttr(AttrBold)
	if derived.Attrs&AttrBold == 0 {
		t.Fatal("WithoutAttr mutated receiver")
	}
	if withoutBold.Attrs&AttrBold != 0 {
		t.Fatal("WithoutAttr did not clear AttrBold")
	}
}

func TestLerpLABAndBlend1D(t *testing.T) {
	t.Parallel()

	black := RGB(0, 0, 0)
	white := RGB(255, 255, 255)
	red := RGB(255, 0, 0)
	blue := RGB(0, 0, 255)

	if got := LerpLAB(red, blue, 0); got != red {
		t.Errorf("LerpLAB(t=0) = %+v, want %+v", got, red)
	}
	if got := LerpLAB(red, blue, -0.5); got != red {
		t.Errorf("LerpLAB(t=-0.5) = %+v, want %+v", got, red)
	}
	if got := LerpLAB(red, blue, 1); got != blue {
		t.Errorf("LerpLAB(t=1) = %+v, want %+v", got, blue)
	}
	if got := LerpLAB(red, blue, 1.5); got != blue {
		t.Errorf("LerpLAB(t=1.5) = %+v, want %+v", got, blue)
	}

	// Perceptual midpoint of black->white has L*=50 (~sRGB 119,119,119).
	mid := LerpLAB(black, white, 0.5)
	if mid.R != mid.G || mid.G != mid.B {
		t.Errorf("black->white midpoint not neutral gray: %+v", mid)
	}
	if mid.R < 110 || mid.R > 128 {
		t.Errorf("black->white perceptual midpoint R=%d, expected ~119", mid.R)
	}

	// Blend1D edge cases.
	if got := Blend1D(0, red, blue); got != nil {
		t.Errorf("Blend1D(0, ...) = %v, want nil", got)
	}
	if got := Blend1D(5); got != nil {
		t.Errorf("Blend1D(5) with no stops = %v, want nil", got)
	}
	if got := Blend1D(3, red); len(got) != 3 || got[0] != red || got[2] != red {
		t.Errorf("Blend1D(3, red) = %v, want 3x red", got)
	}
	if got := Blend1D(1, red, blue); len(got) != 1 || got[0] != red {
		t.Errorf("Blend1D(1, red, blue) = %v, want [red]", got)
	}

	// Multi-stop gradient: black -> white must have strictly increasing luminance.
	grad := Blend1D(10, black, white)
	if len(grad) != 10 {
		t.Fatalf("len(grad) = %d, want 10", len(grad))
	}
	if grad[0] != black || grad[9] != white {
		t.Fatalf("endpoints mismatch: first=%+v last=%+v", grad[0], grad[9])
	}
	for i := 1; i < len(grad); i++ {
		if grad[i].RelativeLuminance() <= grad[i-1].RelativeLuminance() {
			t.Errorf("non-monotonic luminance at %d: %v <= %v",
				i, grad[i].RelativeLuminance(), grad[i-1].RelativeLuminance())
		}
	}

	// 3-stop gradient hits middle stop cleanly at index 2 of 5.
	green := RGB(0, 255, 0)
	tri := Blend1D(5, red, green, blue)
	if tri[0] != red || tri[2] != green || tri[4] != blue {
		t.Errorf("3-stop gradient stops mismatch: [0]=%+v [2]=%+v [4]=%+v", tri[0], tri[2], tri[4])
	}
}

func TestRGBToANSI256(t *testing.T) {
	t.Parallel()

	// Exact cube corners and grayscale ramp.
	if idx := RGB(255, 0, 0).ToANSI256(); idx != 196 {
		t.Errorf("pure red -> ANSI256 %d, want 196", idx)
	}
	if idx := RGB(0, 255, 0).ToANSI256(); idx != 46 {
		t.Errorf("pure green -> ANSI256 %d, want 46", idx)
	}
	if idx := RGB(0, 0, 255).ToANSI256(); idx != 21 {
		t.Errorf("pure blue -> ANSI256 %d, want 21", idx)
	}
	if idx := RGB(128, 128, 128).ToANSI256(); idx < 232 {
		t.Errorf("neutral gray (128,128,128) -> ANSI256 %d, expected grayscale ramp (>=232)", idx)
	}
}
