package main

import (
	"testing"
	"time"

	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/testkit"
	"github.com/mevarx/Pulse/theme"
)

func TestWidgetsWorkbenchTabsHelpAndZeroIdleTicks(t *testing.T) {
	t.Parallel()

	m := NewWidgetsModel(t.TempDir())
	h := testkit.New(m, 100, 26, testkit.WithTheme(theme.Midnight()))

	// Progress tab initially shows shimmer bar -> LiveClock true.
	h.AssertContains(t, "PULSE WIDGETS")
	h.AssertContains(t, "Smooth")
	if !h.View().LiveClock {
		t.Fatal("expected LiveClock=true while indeterminate shimmer active")
	}

	// Switch to Pages tab -> sliding indicator ticks briefly, then zero idle ticks.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: '4'})
	h.AssertContains(t, "ProgressBar")
	if !h.View().LiveClock {
		t.Fatal("expected LiveClock=true while the tab indicator is animating")
	}
	h.Advance(300 * time.Millisecond)
	if h.View().LiveClock {
		t.Fatal("expected LiveClock=false on idle Pages tab once the indicator settles")
	}
	settledTicks := h.TicksDelivered()
	h.Advance(3 * time.Second)
	if h.TicksDelivered() != settledTicks {
		t.Fatalf("expected 0 idle ticks on Pages tab, got %d", h.TicksDelivered()-settledTicks)
	}

	// Toggle Liquid Glass HelpBar modal with '?'.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: '?'})
	h.AssertContains(t, "Pulse Widget Workbench")
	h.PressKey(term.KeyEscape, 0)

	// Start stopwatch on tab 3 -> ticks resume.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: '3'})
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 's'})
	if !h.View().LiveClock {
		t.Fatal("expected LiveClock=true when stopwatch running")
	}
	h.Advance(550 * time.Millisecond)
	h.AssertContains(t, "00:00.5")

	// Quit cleanly.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'q'})
	h.DrainCmds(time.Second)
	if !h.Quit() {
		t.Fatal("expected 'q' to quit widgets workbench")
	}
}

func TestWidgetsWorkbenchCommandPalette(t *testing.T) {
	t.Parallel()

	m := NewWidgetsModel(t.TempDir())
	h := testkit.New(m, 100, 26, testkit.WithTheme(theme.Midnight()))

	// Open the fuzzy command palette with Ctrl+P.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	h.AssertContains(t, "Command Palette")
	h.AssertContains(t, "Go to Files")

	// Fuzzy search a navigation command and run it with Enter.
	h.Type("timers")
	h.AssertContains(t, "Go to Timers")
	h.SendKey(term.KeyEvent{Key: term.KeyEnter})
	h.AssertNotContains(t, "Command Palette")
	h.AssertContains(t, "STOPWATCH")

	// Esc dismisses the palette without changing tabs.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	h.AssertContains(t, "Command Palette")
	h.PressKey(term.KeyEscape, 0)
	h.AssertNotContains(t, "Command Palette")

	// Run a palette action and observe the theme cycle.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	h.Type("cycle theme")
	h.AssertContains(t, "Cycle Theme")
	h.SendKey(term.KeyEvent{Key: term.KeyEnter})
	h.DrainCmds(time.Second)
	if m.themeIdx != 1 {
		t.Fatalf("themeIdx = %d after palette theme action, want 1", m.themeIdx)
	}
	if h.View().LiveClock {
		t.Fatal("expected idle Timers tab after palette action to stop ticking")
	}

	// Quit through the palette.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModCtrl})
	h.Type("quit")
	h.SendKey(term.KeyEvent{Key: term.KeyEnter})
	h.DrainCmds(time.Second)
	if !h.Quit() {
		t.Fatal("expected palette quit command to quit workbench")
	}
}
