package main

import (
	"testing"
	"time"

	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/testkit"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

func TestArtDemoInitialRender(t *testing.T) {
	t.Parallel()

	m := NewArtDemoModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))

	// Header banner + metadata, floating Liquid Glass inspector, and footer bar.
	h.AssertContains(t, "ART & DITHER STUDIO")
	h.AssertContains(t, "Liquid Glass")
	h.AssertContains(t, "Dither Inspector")
	h.AssertContains(t, "plasma")
	h.AssertContains(t, "blue-noise")
	h.AssertContains(t, "midnight")
	h.AssertContains(t, "LINEAR")

	// Verify 3D shadow banner block runes were drawn in the top-left header.
	hasBlock := false
	for y := 0; y < 6; y++ {
		for x := 0; x < 35; x++ {
			if h.Buffer().At(x, y).Rune == '█' {
				hasBlock = true
				break
			}
		}
	}
	if !hasBlock {
		t.Fatal("expected PULSE 3D shadow banner glyphs in top-left header")
	}

	// Verify floating inspector layer carries MaterialGlass by default.
	if len(h.View().Layers) == 0 || h.View().Layers[0].Glass == nil || h.View().Layers[0].Glass.Material != gfx.MaterialGlass {
		t.Fatalf("expected initial inspector layer with MaterialGlass, got %+v", h.View().Layers)
	}

	// Verify Braille sparkline rendered Braille dots near the bottom strip.
	hasBraille := false
	for y := 29; y < 31; y++ {
		for x := 0; x < 120; x++ {
			r := h.Buffer().At(x, y).Rune
			if r >= 0x2800 && r <= 0x28ff {
				hasBraille = true
				break
			}
		}
	}
	if !hasBraille {
		t.Fatal("expected Braille sparkline glyphs in bottom strip")
	}
}

func TestArtDemoCycleArtDitherViewFontLinearAndInspector(t *testing.T) {
	t.Parallel()

	m := NewArtDemoModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))

	// Cycle all 11 art modes via 'a'.
	wantArts := []widget.ArtKind{
		widget.ArtDitherWave,
		widget.ArtShapeSilhouette,
		widget.ArtShapeMetaballs,
		widget.ArtTorus,
		widget.ArtSphere,
		widget.ArtFlowField,
		widget.ArtDitherCompare,
		widget.ArtContour,
		widget.ArtWave,
		widget.ArtDitherGradient,
		widget.ArtPlasma,
	}
	for _, want := range wantArts {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'a'})
		if m.art.Kind != want {
			t.Fatalf("after 'a', art.Kind = %v, want %v", m.art.Kind, want)
		}
		h.AssertContains(t, want.String())
	}

	// Cycle all 13 dither modes via 'd' and confirm ImageView stays in sync.
	wantDithers := []gfx.DitherMode{
		gfx.DitherJarvis,
		gfx.DitherStucki,
		gfx.DitherAtkinson,
		gfx.DitherFloydSteinberg,
		gfx.DitherBayer8,
		gfx.DitherBayer4,
		gfx.DitherBayer2,
		gfx.DitherHalftone,
		gfx.DitherLines,
		gfx.DitherCrosshatch,
		gfx.DitherIGN,
		gfx.DitherNone,
		gfx.DitherBlueNoise,
	}
	for _, want := range wantDithers {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'd'})
		if m.art.Dither != want || m.imgView.Dither != want {
			t.Fatalf("after 'd', art.Dither=%v imgView.Dither=%v, want %v", m.art.Dither, m.imgView.Dither, want)
		}
		h.AssertContains(t, want.String())
	}

	// Cycle render modes (including Braille HD, Sextant, Edge-ASCII & pure ASCII) via 'v'.
	for _, want := range []gfx.ArtRenderMode{
		gfx.ArtModeBraille,
		gfx.ArtModeSextant,
		gfx.ArtModeEdgeASCII,
		gfx.ArtModeASCII,
		gfx.ArtModeHalfBlock,
		gfx.ArtModeBlocks,
		gfx.ArtModeAuto,
	} {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'v'})
		if m.art.RenderMode != want {
			t.Fatalf("after 'v', RenderMode = %v, want %v", m.art.RenderMode, want)
		}
	}

	// Cycle banner font styles via 'f'.
	for _, want := range []gfx.BannerStyle{
		gfx.BannerBlock,
		gfx.BannerHalfBlock,
		gfx.BannerASCII,
		gfx.BannerShadow,
	} {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'f'})
		if m.banner.Style != want {
			t.Fatalf("after 'f', banner.Style = %v, want %v", m.banner.Style, want)
		}
	}

	// Toggle linear-light dithering via 'l'.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'l'})
	if m.linearDither || m.art.LinearDither || m.imgView.LinearDither {
		t.Fatal("expected linearDither=false after 'l'")
	}
	h.AssertContains(t, "sRGB")

	// Cycle Liquid Glass materials via 'g'.
	for _, want := range []gfx.Material{gfx.MaterialBlurred, gfx.MaterialClear, gfx.MaterialSolid, gfx.MaterialGlass} {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'g'})
		if m.material() != want {
			t.Fatalf("after 'g', material = %v, want %v", m.material(), want)
		}
		h.AssertContains(t, "Material: "+want.String())
	}

	// Toggle glass inspector off and back on via 'i'.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'i'})
	if m.showInspector {
		t.Fatal("expected inspector hidden after 'i'")
	}
	h.AssertNotContains(t, "Dither Inspector")
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'i'})
	if !m.showInspector {
		t.Fatal("expected inspector shown after second 'i'")
	}
	h.AssertContains(t, "Dither Inspector")

	// Toggle Sparkline from Braille to block bars via 'b'.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'b'})
	if m.sparkline.UseBraille {
		t.Fatal("expected UseBraille=false after 'b'")
	}
	h.AssertContains(t, "Sparkline: blocks")
}

func TestArtDemoPauseZeroIdleTicksAndAnimation(t *testing.T) {
	t.Parallel()

	m := NewArtDemoModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))

	// Initially unpaused: LiveClock=true and ticks advance animation phase.
	if !h.View().LiveClock {
		t.Fatal("expected LiveClock=true when unpaused")
	}
	startPhase := m.art.Phase
	h.Advance(250 * time.Millisecond)
	if h.TicksDelivered() == 0 {
		t.Fatal("expected animation ticks while unpaused")
	}
	if m.art.Phase <= startPhase {
		t.Fatalf("expected art.Phase to advance: before=%v after=%v", startPhase, m.art.Phase)
	}

	// Press Space to pause: LiveClock becomes false and zero ticks fire over 3s.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: ' '})
	if h.View().LiveClock {
		t.Fatal("expected LiveClock=false when paused")
	}
	ticksAtPause := h.TicksDelivered()
	phaseAtPause := m.art.Phase
	h.Advance(3 * time.Second)
	if got := h.TicksDelivered(); got != ticksAtPause {
		t.Fatalf("zero-idle-tick invariant violated while paused: ticks %d -> %d", ticksAtPause, got)
	}
	if m.art.Phase != phaseAtPause {
		t.Fatalf("art.Phase mutated while paused: %v -> %v", phaseAtPause, m.art.Phase)
	}
}

func TestArtDemoThemeCyclingAndQuit(t *testing.T) {
	t.Parallel()

	m := NewArtDemoModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))

	prevEpoch := h.Context().ThemeEpoch
	for _, wantName := range []string{"oled-mono", "dawn", "midnight"} {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 't'})
		h.DrainCmds(time.Second)
		if got := h.Context().Theme.Name; got != wantName {
			t.Fatalf("after 't', theme = %q, want %q", got, wantName)
		}
		if h.Context().ThemeEpoch <= prevEpoch {
			t.Fatalf("ThemeEpoch did not bump for %q: %d -> %d", wantName, prevEpoch, h.Context().ThemeEpoch)
		}
		prevEpoch = h.Context().ThemeEpoch
		h.AssertContains(t, wantName)
	}

	// Quit via 'q'.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'q'})
	h.DrainCmds(time.Second)
	if !h.Quit() {
		t.Fatal("expected 'q' to trigger QuitMsg")
	}
}
