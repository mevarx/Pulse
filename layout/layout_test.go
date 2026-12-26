package layout

import "testing"

func TestRect(t *testing.T) {
	t.Parallel()

	r := Rect{X: 10, Y: 5, W: 20, H: 10}
	if r.Empty() {
		t.Fatal("non-zero rect should not be empty")
	}
	if !(Rect{X: 1, Y: 1, W: 0, H: 5}).Empty() {
		t.Fatal("zero-width rect should be empty")
	}
	if !(Rect{X: 1, Y: 1, W: 5, H: -1}).Empty() {
		t.Fatal("negative-height rect should be empty")
	}

	if !r.Contains(10, 5) || !r.Contains(29, 14) {
		t.Fatal("Contains failed on interior/top-left/bottom-right cells")
	}
	if r.Contains(9, 5) || r.Contains(30, 5) || r.Contains(10, 4) || r.Contains(10, 15) {
		t.Fatal("Contains returned true for out-of-bounds coordinates")
	}
	if (Rect{X: 10, Y: 5, W: 0, H: 10}).Contains(10, 5) {
		t.Fatal("empty rect should not contain any point")
	}

	in := r.Inset(1, 2, 3, 4)
	want := Rect{X: 14, Y: 6, W: 14, H: 6}
	if in != want {
		t.Fatalf("Inset = %+v, want %+v", in, want)
	}

	clamped := r.Inset(20, 20, 20, 20)
	if clamped.W != 0 || clamped.H != 0 || !clamped.Empty() {
		t.Fatalf("over-inset should clamp W and H to 0: %+v", clamped)
	}
}

func TestBreakpointAndEpochTracker(t *testing.T) {
	t.Parallel()

	if DefaultBreakpoint != (Breakpoint{MinWidth: 120, MinHeight: 30}) {
		t.Fatalf("DefaultBreakpoint = %+v, want {120 30}", DefaultBreakpoint)
	}
	if DefaultBreakpoint.IsCompact(120, 30) {
		t.Fatal("120x30 should be wide")
	}
	if !DefaultBreakpoint.IsCompact(119, 30) {
		t.Fatal("119x30 should be compact")
	}
	if !DefaultBreakpoint.IsCompact(120, 29) {
		t.Fatal("120x29 should be compact")
	}

	// Zero-value EpochTracker uses DefaultBreakpoint.
	var tr EpochTracker
	changed, compact := tr.Update(140, 40)
	if changed || compact || tr.Epoch() != 0 {
		t.Fatalf("first Update(140,40) = (%v,%v) epoch=%d, want (false,false) epoch=0", changed, compact, tr.Epoch())
	}

	// Same side does not bump epoch.
	changed, compact = tr.Update(120, 30)
	if changed || compact || tr.Epoch() != 0 {
		t.Fatalf("Update(120,30) = (%v,%v) epoch=%d, want (false,false) epoch=0", changed, compact, tr.Epoch())
	}

	// Cross to compact bumps epoch.
	changed, compact = tr.Update(119, 30)
	if !changed || !compact || tr.Epoch() != 1 || !tr.Compact() {
		t.Fatalf("Update(119,30) = (%v,%v) epoch=%d, want (true,true) epoch=1", changed, compact, tr.Epoch())
	}

	// Staying compact does not bump epoch.
	changed, compact = tr.Update(80, 24)
	if changed || !compact || tr.Epoch() != 1 {
		t.Fatalf("Update(80,24) = (%v,%v) epoch=%d, want (false,true) epoch=1", changed, compact, tr.Epoch())
	}

	// Cross back to wide bumps epoch again.
	changed, compact = tr.Update(130, 35)
	if !changed || compact || tr.Epoch() != 2 || tr.Compact() {
		t.Fatalf("Update(130,35) = (%v,%v) epoch=%d, want (true,false) epoch=2", changed, compact, tr.Epoch())
	}

	custom := NewEpochTracker(Breakpoint{MinWidth: 80, MinHeight: 20})
	_, compact = custom.Update(90, 25)
	if compact {
		t.Fatal("90x25 should be wide for 80x20 breakpoint")
	}
	changed, compact = custom.Update(79, 25)
	if !changed || !compact || custom.Epoch() != 1 {
		t.Fatalf("custom breakpoint flip failed: changed=%v compact=%v epoch=%d", changed, compact, custom.Epoch())
	}
}

func TestSplitRowExactDistributionAndRemainders(t *testing.T) {
	t.Parallel()

	area := Rect{X: 5, Y: 2, W: 100, H: 20}

	// 100 / 3 equal flex items -> 34, 33, 33.
	rects := SplitRow(area, 0, Flex(1), Flex(1), Flex(1))
	wantW := []int{34, 33, 33}
	assertRowRects(t, area, 0, rects, wantW)

	// Gap of 2 between 3 items: 100 - 4 = 96 -> 32, 32, 32.
	rects = SplitRow(area, 2, Flex(1), Flex(1), Flex(1))
	assertRowRects(t, area, 2, rects, []int{32, 32, 32})

	// Weighted remainder allocation: 10 across weights 1, 2, 3 -> exact shares 1.66, 3.33, 5.0 -> 2, 3, 5.
	small := Rect{X: 0, Y: 0, W: 10, H: 4}
	rects = SplitRow(small, 0, Flex(1), Flex(2), Flex(3))
	assertRowRects(t, small, 0, rects, []int{2, 3, 5})
}

func TestSplitRowFixedMinMaxClamping(t *testing.T) {
	t.Parallel()

	area := Rect{X: 0, Y: 0, W: 100, H: 30}

	// Fixed + Flex with Max cap: Fixed(20) leaves 80; Flex(1).Max(20) clamps to 20, remaining 60 goes to Flex(1).
	rects := SplitRow(area, 0, Fixed(20), Flex(1).WithMax(20), Flex(1))
	assertRowRects(t, area, 0, rects, []int{20, 20, 60})

	// Flex with Min clamp: 100 split into Flex(1).Min(50), Flex(1), Flex(1) -> 50, 25, 25.
	rects = SplitRow(area, 0, Flex(1).WithMin(50), Flex(1), Flex(1))
	assertRowRects(t, area, 0, rects, []int{50, 25, 25})

	// Simultaneous Min and Max constraints with gap:
	// avail = 100 - 2 = 98; Flex(1).Min(50) locks 50; remaining 48 across Flex(1).Max(18) + Flex(1) -> 18, 30.
	rects = SplitRow(area, 1, Min(50), Max(18), Flex(1))
	assertRowRects(t, area, 1, rects, []int{50, 18, 30})
}

func TestSplitRowMinMaxMultiPassConservation(t *testing.T) {
	t.Parallel()

	area := Rect{X: 0, Y: 0, W: 100, H: 10}

	// Regression 1: snapshot remaining per pass so i=2 is not falsely locked at Min(10).
	assertRowRects(t, area, 0,
		SplitRow(area, 0, Min(40), Min(40), Min(10)),
		[]int{40, 40, 20},
	)

	// Regression 2: snapshot remaining per pass so i=1 is not falsely locked at Min(18).
	assertRowRects(t, area, 0,
		SplitRow(area, 0, Min(60), Min(18), Flex(1)),
		[]int{60, 20, 20},
	)

	// Regression 3: maxSurplus > minDeficit freezes Max items first so Min(40) gets remaining 80.
	assertRowRects(t, area, 0,
		SplitRow(area, 0, Min(40), Max(10), Max(10)),
		[]int{80, 10, 10},
	)

	// Equal minDeficit == maxSurplus freezes both simultaneously.
	assertRowRects(t, area, 0,
		SplitRow(area, 0, Min(60), Max(40)),
		[]int{60, 40},
	)

	// Mixed weights with simultaneous Min and Max bounds.
	assertRowRects(t, area, 0,
		SplitRow(area, 0, Flex(1).WithMin(40), Flex(2).WithMax(20), Flex(3).WithMin(10)),
		[]int{40, 20, 40},
	)

	// All items capped below area.W: strictly respects Max without exceeding bounds.
	capped := SplitRow(area, 0, Max(10), Max(20))
	if len(capped) != 2 || capped[0].W != 10 || capped[1].W != 20 {
		t.Fatalf("all-capped SplitRow = %+v, want widths [10, 20]", capped)
	}
}

func TestSplitRowOverflowNeverEscapesArea(t *testing.T) {
	t.Parallel()

	area := Rect{X: 4, Y: 3, W: 20, H: 10}

	// Fixed items exceed available width (30 + 10 > 20): scaled proportionally -> 15, 5.
	rects := SplitRow(area, 0, Fixed(30), Fixed(10))
	assertRowRects(t, area, 0, rects, []int{15, 5})

	// Flex mins exceed available width (15 + 15 > 20): scaled proportionally -> 10, 10.
	rects = SplitRow(area, 0, Min(15), Min(15))
	assertRowRects(t, area, 0, rects, []int{10, 10})

	// Gap exceeds total width: all widths 0, X stays clamped inside area.
	rects = SplitRow(area, 30, Flex(1), Flex(1), Flex(1))
	for i, r := range rects {
		if r.W != 0 {
			t.Fatalf("rect %d width = %d, want 0", i, r.W)
		}
		if r.X < area.X || r.X > area.X+area.W {
			t.Fatalf("rect %d X=%d escaped [%d, %d]", i, r.X, area.X, area.X+area.W)
		}
	}

	// Empty specs and empty area.
	if got := SplitRow(area, 1); got != nil {
		t.Fatalf("SplitRow with no specs = %v, want nil", got)
	}
	emptyRects := SplitRow(Rect{X: 1, Y: 2, W: 0, H: 10}, 1, Flex(1), Fixed(5))
	if len(emptyRects) != 2 || !emptyRects[0].Empty() || !emptyRects[1].Empty() {
		t.Fatalf("SplitRow on empty area returned non-empty rects: %+v", emptyRects)
	}
}

func TestSplitCol(t *testing.T) {
	t.Parallel()

	area := Rect{X: 3, Y: 7, W: 80, H: 31}
	// Header(1) + Body(Flex 1) + Footer(3) with gap 1 -> totalGap = 2, avail = 29, body = 25.
	rects := SplitCol(area, 1, Fixed(1), Flex(1), Fixed(3))
	wantH := []int{1, 25, 3}
	if len(rects) != len(wantH) {
		t.Fatalf("len(rects) = %d, want %d", len(rects), len(wantH))
	}

	y := area.Y
	sumH := 0
	for i, r := range rects {
		if r.X != area.X || r.W != area.W {
			t.Fatalf("col rect %d X/W = (%d,%d), want (%d,%d)", i, r.X, r.W, area.X, area.W)
		}
		if r.Y != y || r.H != wantH[i] {
			t.Fatalf("col rect %d = %+v, want Y=%d H=%d", i, r, y, wantH[i])
		}
		if r.Y+r.H > area.Y+area.H {
			t.Fatalf("col rect %d overflows area: %+v > %+v", i, r, area)
		}
		y += r.H + 1
		sumH += r.H
	}
	if sumH+2 != area.H {
		t.Fatalf("sumH + gaps = %d, want %d", sumH+2, area.H)
	}

	if got := SplitCol(area, 0); got != nil {
		t.Fatalf("SplitCol with no specs = %v, want nil", got)
	}
	emptyCols := SplitCol(Rect{X: 1, Y: 2, W: 10, H: 0}, 0, Flex(1))
	if len(emptyCols) != 1 || !emptyCols[0].Empty() {
		t.Fatalf("SplitCol on empty area returned non-empty: %+v", emptyCols)
	}
}

func TestRectCenterAndPlaceAnchors(t *testing.T) {
	t.Parallel()

	area := Rect{X: 10, Y: 5, W: 21, H: 11}
	cases := []struct {
		name   string
		anchor Anchor
		want   Rect
	}{
		{"top-left", AnchorTopLeft, Rect{X: 10, Y: 5, W: 6, H: 4}},
		{"top", AnchorTop, Rect{X: 17, Y: 5, W: 6, H: 4}},
		{"top-right", AnchorTopRight, Rect{X: 25, Y: 5, W: 6, H: 4}},
		{"left", AnchorLeft, Rect{X: 10, Y: 8, W: 6, H: 4}},
		{"center", AnchorCenter, Rect{X: 17, Y: 8, W: 6, H: 4}},
		{"right", AnchorRight, Rect{X: 25, Y: 8, W: 6, H: 4}},
		{"bottom-left", AnchorBottomLeft, Rect{X: 10, Y: 12, W: 6, H: 4}},
		{"bottom", AnchorBottom, Rect{X: 17, Y: 12, W: 6, H: 4}},
		{"bottom-right", AnchorBottomRight, Rect{X: 25, Y: 12, W: 6, H: 4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := area.Place(6, 4, tc.anchor)
			if got != tc.want {
				t.Fatalf("Place(%s) = %+v, want %+v", tc.name, got, tc.want)
			}
			if !area.Contains(got.X, got.Y) || !area.Contains(got.X+got.W-1, got.Y+got.H-1) {
				t.Fatalf("placed rect %+v escapes area %+v", got, area)
			}
		})
	}

	if got := area.Center(6, 4); got != (Rect{X: 17, Y: 8, W: 6, H: 4}) {
		t.Fatalf("Center = %+v, want {17 8 6 4}", got)
	}
	oversized := Rect{X: 3, Y: 4, W: 10, H: 6}.Center(30, 20)
	if oversized != (Rect{X: 3, Y: 4, W: 10, H: 6}) {
		t.Fatalf("oversized Center = %+v, want clamped to container", oversized)
	}
	clamped := Rect{X: 3, Y: 4, W: 10, H: 6}.Center(12, -4)
	if clamped != (Rect{X: 3, Y: 7, W: 10, H: 0}) {
		t.Fatalf("Center with negative height = %+v", clamped)
	}
	if got := (Rect{X: 7, Y: 9, W: 0, H: 5}).Center(3, 3); got != (Rect{X: 7, Y: 9}) {
		t.Fatalf("empty container Center = %+v, want origin-only rect", got)
	}
}

func TestGridTrackPlacement(t *testing.T) {
	t.Parallel()

	area := Rect{X: 1, Y: 2, W: 41, H: 21}
	grid := Grid(area, 1, 1,
		[]Spec{Fixed(3), Flex(1)},
		[]Spec{Fixed(10), Flex(1), Flex(2)},
	)
	if len(grid) != 2 || len(grid[0]) != 3 || len(grid[1]) != 3 {
		t.Fatalf("Grid shape = %dx%d, want 2x3", len(grid), len(grid[0]))
	}
	wantCols := []int{10, 10, 19}
	for r := range grid {
		rowArea := Rect{X: area.X, Y: grid[r][0].Y, W: area.W, H: grid[r][0].H}
		assertRowRects(t, rowArea, 1, grid[r], wantCols)
	}

	if grid[0][0].Y != 2 || grid[0][0].H != 3 {
		t.Fatalf("row 0 = %+v, want Y=2 H=3", grid[0][0])
	}
	if grid[1][0].Y != 6 || grid[1][0].H != 17 {
		t.Fatalf("row 1 = %+v, want Y=6 H=17", grid[1][0])
	}
	for r := range grid {
		for c := range grid[r] {
			cell := grid[r][c]
			if !area.Contains(cell.X, cell.Y) || !area.Contains(cell.X+cell.W-1, cell.Y+cell.H-1) {
				t.Fatalf("grid[%d][%d] = %+v escapes area %+v", r, c, cell, area)
			}
		}
	}

	if got := Grid(area, 0, 0, nil, []Spec{Flex(1)}); got != nil {
		t.Fatalf("Grid with no rows = %v, want nil", got)
	}
	if got := Grid(area, 0, 0, []Spec{Flex(1)}, nil); got != nil {
		t.Fatalf("Grid with no cols = %v, want nil", got)
	}
}

func assertRowRects(t *testing.T, area Rect, gap int, rects []Rect, wantW []int) {
	t.Helper()
	if len(rects) != len(wantW) {
		t.Fatalf("len(rects) = %d, want %d", len(rects), len(wantW))
	}
	x := area.X
	sumW := 0
	for i, r := range rects {
		if r.Y != area.Y || r.H != area.H {
			t.Fatalf("rect %d Y/H = (%d,%d), want (%d,%d)", i, r.Y, r.H, area.Y, area.H)
		}
		if r.X != x || r.W != wantW[i] {
			t.Fatalf("rect %d = %+v, want X=%d W=%d", i, r, x, wantW[i])
		}
		if r.X+r.W > area.X+area.W {
			t.Fatalf("rect %d overflows area: %+v > %+v", i, r, area)
		}
		x += r.W + gap
		sumW += r.W
	}
	totalGaps := gap * (len(rects) - 1)
	if sumW+totalGaps != area.W {
		t.Fatalf("sumW(%d) + gaps(%d) = %d, want %d", sumW, totalGaps, sumW+totalGaps, area.W)
	}
}
