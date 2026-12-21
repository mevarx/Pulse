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

func TestDemoResponsiveResizeAcrossBreakpoint(t *testing.T) {
	t.Parallel()

	m := NewDemoModel()
	// Start wide (>= 120x30): sidebar should be visible.
	h := testkit.New(m, 130, 34)

	if h.Context().Compact {
		t.Fatalf("expected wide mode at 130x34, got Compact=true")
	}
	initialEpoch := h.Context().LayoutEpoch
	h.AssertContains(t, "SESSION SIDEBAR")
	h.AssertContains(t, "DIFF PREVIEW")

	// Shrink below 120x30 breakpoint: LayoutEpoch must bump and sidebar must hide.
	h.Resize(100, 26)
	if !h.Context().Compact {
		t.Fatalf("expected compact mode at 100x26, got Compact=false")
	}
	if h.Context().LayoutEpoch <= initialEpoch {
		t.Fatalf("LayoutEpoch did not bump across breakpoint: before=%d after=%d",
			initialEpoch, h.Context().LayoutEpoch)
	}
	h.AssertNotContains(t, "SESSION SIDEBAR")
	h.AssertContains(t, "[COMPACT]")

	// Grow back to wide: LayoutEpoch bumps again and sidebar returns.
	compactEpoch := h.Context().LayoutEpoch
	h.Resize(128, 32)
	if h.Context().Compact {
		t.Fatalf("expected wide mode again at 128x32")
	}
	if h.Context().LayoutEpoch <= compactEpoch {
		t.Fatalf("LayoutEpoch did not bump returning to wide: before=%d after=%d",
			compactEpoch, h.Context().LayoutEpoch)
	}
	h.AssertContains(t, "SESSION SIDEBAR")

	// Ctrl+B toggles sidebar manually in wide mode.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'b', Mod: term.ModCtrl})
	h.AssertNotContains(t, "SESSION SIDEBAR")
}

func TestDemoPalettePreemptedByApprovalAndInputGrace(t *testing.T) {
	t.Parallel()

	m := NewDemoModel()
	h := testkit.New(m, 120, 32)

	// Open Command Palette via Ctrl+P.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	if !m.overlays.Has(overlayPalette) {
		t.Fatal("expected Command Palette overlay to be active after Ctrl+P")
	}
	h.AssertContains(t, "Type a command...")

	// Trigger ApprovalModal via Ctrl+A (PriorityPreempt): must drop Command Palette!
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'a', Mod: term.ModCtrl})
	if m.overlays.Has(overlayPalette) {
		t.Fatal("PriorityPreempt ApprovalModal should have dropped Command Palette")
	}
	if !m.overlays.Has(overlayApprove) {
		t.Fatal("expected ApprovalModal to be active after Ctrl+A")
	}
	h.AssertContains(t, "Approve Destructive Action")
	h.AssertNotContains(t, "Type a command...")

	// Attempting to open Command Palette while ApprovalModal is active must be blocked.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	if m.overlays.Has(overlayPalette) {
		t.Fatal("PriorityNormal palette must be blocked while PriorityPreempt overlay is active")
	}

	// InputGrace: immediate 'y' or 'n' within 425ms must be absorbed without resolving!
	h.Advance(100 * time.Millisecond)
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'y'})
	if !m.overlays.Has(overlayApprove) {
		t.Fatal("InputGrace should have absorbed immediate 'y' keypress")
	}
	if m.lastDecision != widget.DecisionPending {
		t.Fatalf("decision changed during InputGrace: %v", m.lastDecision)
	}

	// Advance past QuietWindow (425ms since last absorbed key) so grace expires.
	h.Advance(500 * time.Millisecond)
	h.PressKey(term.KeyEscape, 0)

	if m.overlays.Has(overlayApprove) {
		t.Fatal("expected ApprovalModal to close on Esc after InputGrace expired")
	}
	if m.lastDecision != widget.DecisionDeny {
		t.Fatalf("expected DecisionDeny on Esc, got %v", m.lastDecision)
	}
	h.AssertContains(t, "Denied command")
}

func TestDemoLiveThemeSwitchingBumpsThemeEpoch(t *testing.T) {
	t.Parallel()

	m := NewDemoModel()
	h := testkit.New(m, 124, 32, testkit.WithTheme(theme.Midnight()))

	if h.Context().Theme.Name != "midnight" {
		t.Fatalf("initial theme = %q, want midnight", h.Context().Theme.Name)
	}
	e0 := h.Context().ThemeEpoch

	// Cycle midnight -> oled-mono via Ctrl+T.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 't', Mod: term.ModCtrl})
	if h.Context().Theme.Name != "oled-mono" {
		t.Fatalf("after 1st Ctrl+T theme = %q, want oled-mono", h.Context().Theme.Name)
	}
	e1 := h.Context().ThemeEpoch
	if e1 <= e0 {
		t.Fatalf("ThemeEpoch did not bump on midnight->oled-mono: %d -> %d", e0, e1)
	}

	// Cycle oled-mono -> dawn via Ctrl+T.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 't', Mod: term.ModCtrl})
	if h.Context().Theme.Name != "dawn" || !h.Context().Theme.Light {
		t.Fatalf("after 2nd Ctrl+T theme = %q (light=%v), want dawn (light=true)",
			h.Context().Theme.Name, h.Context().Theme.Light)
	}
	e2 := h.Context().ThemeEpoch
	if e2 <= e1 {
		t.Fatalf("ThemeEpoch did not bump on oled-mono->dawn: %d -> %d", e1, e2)
	}
	h.AssertContains(t, "theme:dawn")
	if len(h.LastDiffBytes()) == 0 {
		t.Fatal("expected non-empty ANSI diff on theme switch")
	}
}

func TestDemoIdleZeroTickInvariantAndStreamingTicks(t *testing.T) {
	t.Parallel()

	m := NewDemoModel(WithStreamDelay(25 * time.Millisecond))
	h := testkit.New(m, 120, 32)

	// Idle state must arm ZERO ticks even across a 5-second advance.
	if h.View().LiveClock {
		t.Fatal("expected LiveClock=false while idle")
	}
	h.Advance(5 * time.Second)
	if got := h.TicksDelivered(); got != 0 {
		t.Fatalf("idle zero-tick invariant violated: got %d ticks over 5s, want 0", got)
	}

	// Start simulated stream via Ctrl+S: LiveClock becomes true and ticks fire.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 's', Mod: term.ModCtrl})
	if !h.View().LiveClock {
		t.Fatal("expected LiveClock=true while streaming")
	}
	h.Advance(250 * time.Millisecond)
	if got := h.TicksDelivered(); got == 0 {
		t.Fatal("expected animation ticks while streaming")
	}

	// Drain streaming tokens to completion and verify LiveClock returns to false.
	h.DrainCmds(2 * time.Second)
	if h.View().LiveClock {
		t.Fatal("expected LiveClock=false once streaming finishes")
	}
	h.AssertContains(t, "All invariants green.")

	// Subsequent idle advance must again deliver zero additional ticks.
	beforeIdle := h.TicksDelivered()
	h.Advance(3 * time.Second)
	if got := h.TicksDelivered(); got != beforeIdle {
		t.Fatalf("post-stream idle ticks delivered: %d -> %d", beforeIdle, got)
	}
}

func TestDemoGroupToggleAndPaletteCommandExecution(t *testing.T) {
	t.Parallel()

	m := NewDemoModel()
	h := testkit.New(m, 124, 32)

	// Exploration group starts expanded; Space collapses it, Space again expands it.
	h.AssertContains(t, "[read_file] gfx/diff.go")
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: ' '})
	h.AssertContains(t, "3 tool steps collapsed")
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: ' '})
	h.AssertContains(t, "[read_file] gfx/diff.go")

	// Open palette, filter for "quit", press Enter -> triggers QuitMsg.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	h.Type("quit")
	h.PressKey(term.KeyEnter, 0)
	if !h.Quit() {
		t.Fatal("expected executing 'quit' from Command Palette to quit the app")
	}
}

func TestDemoMaterialCyclingAndWinmarchyThemes(t *testing.T) {
	t.Parallel()

	m := NewDemoModel()
	h := testkit.New(m, 130, 34, testkit.WithTheme(theme.Halo()))

	// Initial state: Halo theme + Liquid Glass material.
	if h.Context().Theme.Name != "halo" {
		t.Fatalf("initial theme = %q, want halo", h.Context().Theme.Name)
	}
	if m.material() != gfx.MaterialGlass {
		t.Fatalf("initial material = %v, want glass", m.material())
	}
	h.AssertContains(t, "theme:halo")
	h.AssertContains(t, "mat:glass")

	// Open Command Palette so we can observe live Layer.Glass updates across all 4 materials.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	if !m.overlays.Has(overlayPalette) {
		t.Fatal("expected Command Palette open")
	}
	findPaletteLayer := func() *gfx.Layer {
		for i := range h.View().Layers {
			// Palette sits at z=10 (below toast z=200).
			if h.View().Layers[i].Z == 10 {
				return &h.View().Layers[i]
			}
		}
		return nil
	}

	if l := findPaletteLayer(); l == nil || l.Glass == nil || l.Glass.Material != gfx.MaterialGlass {
		t.Fatalf("expected initial palette Layer.Glass with MaterialGlass, got %+v", l)
	}

	// Cycle Ctrl+G: glass -> blurred -> clear -> solid -> glass.
	steps := []struct {
		wantMat   gfx.Material
		wantGlass bool
	}{
		{gfx.MaterialBlurred, true},
		{gfx.MaterialClear, true},
		{gfx.MaterialSolid, false},
		{gfx.MaterialGlass, true},
	}
	for _, st := range steps {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'g', Mod: term.ModCtrl})
		if m.material() != st.wantMat {
			t.Fatalf("after Ctrl+G material = %v, want %v", m.material(), st.wantMat)
		}
		h.AssertContains(t, "mat:"+st.wantMat.String())
		h.AssertContains(t, "Material: "+st.wantMat.String())
		if len(h.LastDiffBytes()) == 0 {
			t.Fatalf("expected non-empty diff when switching to %v", st.wantMat)
		}

		layer := findPaletteLayer()
		if layer == nil {
			t.Fatalf("missing palette layer for material %v", st.wantMat)
		}
		if st.wantGlass {
			if layer.Glass == nil || layer.Glass.Material != st.wantMat {
				t.Fatalf("palette Layer.Glass = %+v, want material %v", layer.Glass, st.wantMat)
			}
		} else if layer.Glass != nil {
			t.Fatalf("expected nil Layer.Glass for MaterialSolid, got %+v", layer.Glass)
		}
	}

	// Close palette and cycle through all 5 themes starting at halo -> sumi -> midnight -> oled-mono -> dawn -> halo.
	h.PressKey(term.KeyEscape, 0)
	wantThemes := []string{"sumi", "midnight", "oled-mono", "dawn", "halo"}
	prevEpoch := h.Context().ThemeEpoch
	for _, wantName := range wantThemes {
		h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 't', Mod: term.ModCtrl})
		if got := h.Context().Theme.Name; got != wantName {
			t.Fatalf("after Ctrl+T theme = %q, want %q", got, wantName)
		}
		if h.Context().ThemeEpoch <= prevEpoch {
			t.Fatalf("ThemeEpoch did not bump on %q: prev=%d now=%d", wantName, prevEpoch, h.Context().ThemeEpoch)
		}
		prevEpoch = h.Context().ThemeEpoch
		h.AssertContains(t, "theme:"+wantName)
	}
}
