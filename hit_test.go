package pulse

import (
	"testing"

	"github.com/mevarx/Pulse/layout"
)

func TestHitMapPrecedenceAndReset(t *testing.T) {
	t.Parallel()

	hm := NewHitMap()
	if id, ok := hm.HitTest(0, 0); ok || id != "" {
		t.Fatalf("empty HitMap HitTest = (%q, %v), want (\"\", false)", id, ok)
	}

	// Empty rect is ignored cleanly.
	hm.Register("empty", layout.Rect{X: 0, Y: 0, W: 0, H: 10}, 100)
	if len(hm.Regions()) != 0 {
		t.Fatalf("expected empty rect not to be registered, got %v", hm.Regions())
	}

	// Overlapping regions at Z=0: last registered wins on ties.
	hm.Register("transcript", layout.Rect{X: 0, Y: 0, W: 80, H: 30}, 0)
	hm.Register("composer", layout.Rect{X: 0, Y: 25, W: 80, H: 5}, 0)

	// Higher Z modal registered BEFORE another Z=0 region still wins!
	hm.Register("modal", layout.Rect{X: 20, Y: 10, W: 40, H: 16}, 50)
	hm.Register("sidebar", layout.Rect{X: 50, Y: 0, W: 30, H: 30}, 0)

	tests := []struct {
		name   string
		x, y   int
		wantID string
		wantOK bool
	}{
		{"transcript only", 5, 5, "transcript", true},
		{"tie at Z=0 picks last registered (composer)", 10, 27, "composer", true},
		{"tie at Z=0 picks last registered (sidebar over transcript & composer)", 65, 27, "sidebar", true},
		{"higher Z modal beats later lower-Z sidebar", 55, 15, "modal", true},
		{"higher Z modal beats composer overlap", 30, 25, "modal", true},
		{"out of bounds", 100, 100, "", false},
		{"negative coords", -1, 0, "", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotID, gotOK := hm.HitTest(tc.x, tc.y)
			if gotID != tc.wantID || gotOK != tc.wantOK {
				t.Fatalf("HitTest(%d, %d) = (%q, %v), want (%q, %v)",
					tc.x, tc.y, gotID, gotOK, tc.wantID, tc.wantOK)
			}
		})
	}

	// Regions returns defensive copy.
	regs := hm.Regions()
	if len(regs) != 4 {
		t.Fatalf("len(Regions()) = %d, want 4", len(regs))
	}
	regs[0].ID = "mutated"
	if hm.Regions()[0].ID != "transcript" {
		t.Fatal("mutating Regions() slice mutated internal HitMap state")
	}

	// Reset clears regions and supports reuse.
	hm.Reset()
	if len(hm.Regions()) != 0 {
		t.Fatalf("expected 0 regions after Reset, got %d", len(hm.Regions()))
	}
	if _, ok := hm.HitTest(30, 15); ok {
		t.Fatal("expected HitTest miss after Reset")
	}
	hm.Register("fresh", layout.Rect{X: 0, Y: 0, W: 10, H: 10}, 1)
	if id, ok := hm.HitTest(5, 5); !ok || id != "fresh" {
		t.Fatalf("HitTest after reuse = (%q, %v), want (\"fresh\", true)", id, ok)
	}
}
