package main

import (
	"testing"
	"time"

	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/testkit"
	"github.com/mevarx/Pulse/theme"
)

func TestPackagerPipelineAndZeroIdleTicks(t *testing.T) {
	t.Parallel()

	m := NewPackagerModel()
	h := testkit.New(m, 120, 32, testkit.WithTheme(theme.Midnight()))
	h.AssertContains(t, "PULSE PKG PIPELINE")
	h.AssertContains(t, "Build Targets")

	// Advance until completion and confirm zero idle ticks after finishing.
	h.Advance(15 * time.Second)
	if !m.Done {
		t.Fatal("expected pipeline to complete after 15s")
	}
	h.AssertContains(t, "COMPLETE")
	before := m.Tick
	h.Advance(3 * time.Second)
	if m.Tick != before {
		t.Fatalf("expected no ticks after completion: before=%d after=%d", before, m.Tick)
	}

	// Replay resets pipeline cleanly.
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'r'})
	if m.Done || m.Tick != 0 {
		t.Fatalf("expected reset pipeline, got done=%v tick=%d", m.Done, m.Tick)
	}
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'q'})
	if !h.Quit() {
		t.Fatal("expected Quit on q")
	}
}
