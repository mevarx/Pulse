package widget

import "testing"

func TestFuzzyMatchSemantics(t *testing.T) {
	t.Parallel()

	if score, pos, ok := FuzzyMatch("", "anything"); !ok || score != 0 || pos != nil {
		t.Fatalf("empty query = (%d, %v, %v), want (0, nil, true)", score, pos, ok)
	}
	if _, _, ok := FuzzyMatch("xyz", "Switch Theme"); ok {
		t.Fatal("non-subsequence should not match")
	}
	if _, _, ok := FuzzyMatch("theme!", "Switch Theme"); ok {
		t.Fatal("longer query should not match")
	}

	_, pos, ok := FuzzyMatch("QUIT", "Quit Demo")
	if !ok {
		t.Fatal("expected case-insensitive match")
	}
	wantQuit := []int{0, 1, 2, 3}
	if len(pos) != len(wantQuit) {
		t.Fatalf("positions = %v, want %v", pos, wantQuit)
	}
	for i := range wantQuit {
		if pos[i] != wantQuit[i] {
			t.Fatalf("positions = %v, want %v", pos, wantQuit)
		}
	}

	_, upos, ok := FuzzyMatch("É", "café")
	if !ok || len(upos) != 1 || upos[0] != 3 {
		t.Fatalf("unicode match = (%v, %v), want position [3]", upos, ok)
	}

	// Word-boundary alignment must beat an earlier interior alignment.
	boundaryScore, boundaryPos, ok := FuzzyMatch("theme", "Athene Theme")
	if !ok {
		t.Fatal("expected boundary match")
	}
	interiorScore, _, ok := FuzzyMatch("theme", "Atheme widget")
	if !ok {
		t.Fatal("expected interior match")
	}
	if boundaryScore <= interiorScore {
		t.Fatalf("boundary score %d should exceed interior score %d", boundaryScore, interiorScore)
	}
	wantBoundary := []int{7, 8, 9, 10, 11}
	if len(boundaryPos) != len(wantBoundary) {
		t.Fatalf("boundary positions = %v, want %v", boundaryPos, wantBoundary)
	}
	for i := range wantBoundary {
		if boundaryPos[i] != wantBoundary[i] {
			t.Fatalf("boundary positions = %v, want %v", boundaryPos, wantBoundary)
		}
	}

	// Consecutive runs must beat scattered subsequences.
	consecScore, _, _ := FuzzyMatch("open", "Open File")
	scatterScore, _, ok := FuzzyMatch("open", "Old Pane Entry Node")
	if !ok {
		t.Fatal("expected scattered match")
	}
	if consecScore <= scatterScore {
		t.Fatalf("consecutive score %d should exceed scattered score %d", consecScore, scatterScore)
	}
}
