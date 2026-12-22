package main

import (
	"testing"
	"time"

	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/testkit"
	"github.com/mevarx/Pulse/theme"
)

func TestDoomFireModesAndZeroIdleTicks(t *testing.T) {
	t.Parallel()

	m := NewDoomFireModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))
	h.AssertContains(t, "DOOM FIRE")
	h.AssertContains(t, "2W×3H Sextant")

	// Cycle render modes.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'v'})
	if m.Mode != FireModeBrailleHD {
		t.Fatalf("expected BrailleHD mode, got %v", m.Mode)
	}
	h.AssertContains(t, "2W×4H Braille HD")

	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'v'})
	if m.Mode != FireModeShapeASCII {
		t.Fatalf("expected ShapeASCII mode, got %v", m.Mode)
	}
	h.AssertContains(t, "4×8 Shape ASCII")

	// Pause must satisfy Pulse's zero-idle-tick invariant.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: ' '})
	before := m.Frame
	h.Advance(3 * time.Second)
	if m.Frame != before {
		t.Fatalf("expected no frame advance while paused: before=%d after=%d", before, m.Frame)
	}
	if h.TicksDelivered() != 0 {
		t.Fatalf("expected 0 delivered ticks while paused, got %d", h.TicksDelivered())
	}

	// Wind, palette, and quit handling.
	h.SendKey(term.KeyEvent{Key: term.KeyRight})
	if m.Wind != 1 {
		t.Fatalf("expected wind=1, got %d", m.Wind)
	}
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p'})
	if m.Palette != PalettePlasma {
		t.Fatalf("expected plasma palette, got %v", m.Palette)
	}
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'q'})
	if !h.Quit() {
		t.Fatal("expected Quit after pressing q")
	}
}
