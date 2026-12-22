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

	// Switch to Pages tab -> zero idle ticks!
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: '4'})
	h.AssertContains(t, "ProgressBar")
	if h.View().LiveClock {
		t.Fatal("expected LiveClock=false on idle Pages tab")
	}
	h.Advance(3 * time.Second)
	if h.TicksDelivered() != 0 {
		t.Fatalf("expected 0 idle ticks on Pages tab, got %d", h.TicksDelivered())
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
