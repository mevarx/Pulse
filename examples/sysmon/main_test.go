package main

import (
	"testing"
	"time"

	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/testkit"
	"github.com/mevarx/Pulse/theme"
)

func TestSysMonSortInspectAndPause(t *testing.T) {
	t.Parallel()

	m := NewSysMonModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))
	h.AssertContains(t, "PULSE SYSMON")
	h.AssertContains(t, "Processes")

	// Cycle sort key CPU -> MEM -> PID.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 's'})
	if m.SortBy != sortByMem {
		t.Fatalf("expected sortByMem, got %v", m.SortBy)
	}
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 's'})
	if m.SortBy != sortByPID {
		t.Fatalf("expected sortByPID, got %v", m.SortBy)
	}

	// Open and close Liquid Glass process inspector.
	h.SendKey(term.KeyEvent{Key: term.KeyEnter})
	if !m.Inspector {
		t.Fatal("expected inspector modal to open")
	}
	h.AssertContains(t, "Process Inspector")
	h.SendKey(term.KeyEvent{Key: term.KeyEscape})
	if m.Inspector {
		t.Fatal("expected inspector modal to close on Escape")
	}

	// Verify zero-idle-tick invariant when paused.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: ' '})
	before := m.Tick
	h.Advance(2 * time.Second)
	if m.Tick != before || h.TicksDelivered() != 0 {
		t.Fatalf("expected 0 ticks while paused: tick %d->%d delivered=%d", before, m.Tick, h.TicksDelivered())
	}

	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'q'})
	if !h.Quit() {
		t.Fatal("expected Quit on q")
	}
}
