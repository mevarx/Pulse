package main

import (
	"testing"
	"time"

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
