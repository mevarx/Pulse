package gfx

import "testing"

func TestBufferWideRuneOverwriteCleanup(t *testing.T) {
	t.Parallel()

	st := Style{Fg: RGB(200, 200, 200)}
	st2 := Style{Fg: RGB(100, 255, 100)}

	t.Run("overwrite_lead_half_with_narrow", func(t *testing.T) {
		t.Parallel()
		b := NewBuffer(6, 1)
		b.Set(1, 0, '中', st)
		if b.At(1, 0).Width != 2 || b.At(2, 0).Width != 0 {
			t.Fatalf("wide rune setup failed: %+v %+v", b.At(1, 0), b.At(2, 0))
		}
		b.Set(1, 0, 'A', st2)
		if got := b.At(1, 0); got.Rune != 'A' || got.Width != 1 {
			t.Errorf("at (1,0) = %+v, want 'A' width 1", got)
		}
		if got := b.At(2, 0); got.Rune != ' ' || got.Width != 1 {
			t.Errorf("orphaned trailing half at (2,0) = %+v, want space width 1", got)
		}
	})

	t.Run("overwrite_trailing_half_with_narrow", func(t *testing.T) {
		t.Parallel()
		b := NewBuffer(6, 1)
		b.Set(1, 0, '🚀', st)
		b.Set(2, 0, 'B', st2)
		if got := b.At(1, 0); got.Rune != ' ' || got.Width != 1 {
			t.Errorf("orphaned leading half at (1,0) = %+v, want space width 1", got)
		}
		if got := b.At(2, 0); got.Rune != 'B' || got.Width != 1 {
			t.Errorf("at (2,0) = %+v, want 'B' width 1", got)
		}
	})

	t.Run("wide_rune_straddling_two_wide_runes", func(t *testing.T) {
		t.Parallel()
		b := NewBuffer(6, 1)
		b.Set(0, 0, '日', st) // cols 0..1
		b.Set(2, 0, '本', st) // cols 2..3
		// Place '語' at cols 1..2, breaking both '日' and '本'.
		b.Set(1, 0, '語', st2)

		if got := b.At(0, 0); got.Rune != ' ' || got.Width != 1 {
			t.Errorf("col 0 = %+v, want space width 1", got)
		}
		if got := b.At(1, 0); got.Rune != '語' || got.Width != 2 {
			t.Errorf("col 1 = %+v, want '語' width 2", got)
		}
		if got := b.At(2, 0); got.Rune != 0 || got.Width != 0 {
			t.Errorf("col 2 = %+v, want continuation width 0", got)
		}
		if got := b.At(3, 0); got.Rune != ' ' || got.Width != 1 {
			t.Errorf("col 3 = %+v, want space width 1", got)
		}
		if got := b.PlainText(); got != " 語" {
			t.Errorf("PlainText() = %q, want %q", got, " 語")
		}
	})

	t.Run("wide_rune_at_right_edge_clamped", func(t *testing.T) {
		t.Parallel()
		b := NewBuffer(4, 1)
		b.WriteString(0, 0, "abcd", st)
		b.Set(3, 0, '中', st2)
		if got := b.At(3, 0); got.Rune != ' ' || got.Width != 1 || got.Style != st2 {
			t.Errorf("col 3 = %+v, want styled space width 1", got)
		}
		if got := b.PlainText(); got != "abc" {
			t.Errorf("PlainText() = %q, want %q", got, "abc")
		}
	})
}

func TestBufferResizeAndClone(t *testing.T) {
	t.Parallel()

	b := NewBuffer(6, 2)
	b.WriteString(0, 0, "a中b", Style{}) // cols: 0='a', 1..2='中', 3='b'
	b.WriteString(0, 1, "hello!", Style{})

	clone := b.Clone()
	clone.Set(0, 0, 'Z', Style{})
	if b.At(0, 0).Rune != 'a' {
		t.Fatal("mutating clone affected original buffer")
	}

	// Shrink width to 2: col 1 held lead half of '中'; must be cleaned to space!
	b.Resize(2, 1)
	if b.Width != 2 || b.Height != 1 {
		t.Fatalf("size = %dx%d, want 2x1", b.Width, b.Height)
	}
	if got := b.At(1, 0); got.Rune != ' ' || got.Width != 1 {
		t.Errorf("split wide rune after Resize = %+v, want space width 1", got)
	}

	// Grow back and verify new cells are initialized spaces.
	b.Resize(4, 2)
	if got := b.At(3, 1); got.Rune != ' ' || got.Width != 1 {
		t.Errorf("newly grown cell = %+v, want space width 1", got)
	}
}

func TestBufferDrawBoxFillDimAndPlainText(t *testing.T) {
	t.Parallel()

	b := NewBuffer(8, 4)
	b.DrawBox(0, 0, 8, 4, BorderSingle, Style{})
	b.WriteString(2, 1, "Hi!", Style{Fg: RGB(255, 255, 0)})
	b.FillRect(1, 2, 6, 1, '.', Style{})
	b.DimRect(1, 1, 6, 2)

	want := "┌──────┐\n│ Hi!  │\n│......│\n└──────┘"
	if got := b.PlainText(); got != want {
		t.Errorf("PlainText() =\n%s\nwant:\n%s", got, want)
	}

	// DimRect affected inner cells but not border cells.
	if b.At(2, 1).Style.Attrs&AttrDim == 0 {
		t.Error("expected inner cell (2,1) to have AttrDim")
	}
	if b.At(2, 1).Style.Fg != RGB(255, 255, 0) {
		t.Error("DimRect should preserve Fg color")
	}
	if b.At(0, 0).Style.Attrs&AttrDim != 0 {
		t.Error("border cell (0,0) should not be dimmed")
	}
}

func TestBufferWriteStringClipping(t *testing.T) {
	t.Parallel()

	b := NewBuffer(5, 1)
	w := b.WriteString(-1, 0, "中AB中", Style{})
	// '中' straddles -1..0 -> col 0 gets space (1 col), 'A' at 1, 'B' at 2, '中' at 3..4 -> total 5 cols.
	if w != 5 {
		t.Errorf("written = %d, want 5", w)
	}
	if got := b.PlainText(); got != " AB中" {
		t.Errorf("PlainText() = %q, want %q", got, " AB中")
	}

	// Zero-width combining marks are skipped cleanly.
	b.Clear(Style{})
	w = b.WriteString(0, 0, "e\u0301x", Style{})
	if w != 2 || b.PlainText() != "ex" {
		t.Errorf("combining mark WriteString: written=%d text=%q", w, b.PlainText())
	}
}

func TestSubViewClipping(t *testing.T) {
	t.Parallel()

	parent := NewBuffer(10, 6)
	parent.FillRect(0, 0, 10, 6, '#', Style{})

	sv := parent.Sub(2, 1, 5, 3) // abs x: [2..7), y: [1..4)
	sv.Clear(Style{})
	sv.DrawBox(0, 0, 5, 3, BorderASCII, Style{})
	// Attempt to draw outside SubView in all four directions.
	sv.Set(-1, 0, 'X', Style{})
	sv.Set(5, 0, 'X', Style{})
	sv.Set(0, -1, 'X', Style{})
	sv.Set(0, 3, 'X', Style{})
	sv.WriteString(-2, 1, "1234567890", Style{})
	// Wide rune at right clip edge (x=4 inside sv -> abs x=6) must NOT escape into abs x=7!
	sv.Set(4, 1, '中', Style{})
	// FillRect overflowing SubView must stay clipped.
	sv.FillRect(-3, 2, 20, 5, '=', Style{})
	// DimRect overflowing SubView must not dim border '#' outside SubView.
	sv.DimRect(-5, -5, 30, 30)

	// Verify every cell outside [2..7) x [1..4) is completely untouched '#' without AttrDim.
	for y := 0; y < parent.Height; y++ {
		for x := 0; x < parent.Width; x++ {
			inside := x >= 2 && x < 7 && y >= 1 && y < 4
			c := parent.At(x, y)
			if !inside {
				if c.Rune != '#' || c.Width != 1 || c.Style != (Style{}) {
					t.Errorf("parent cell (%d,%d) escaped SubView clip: %+v", x, y, c)
				}
			}
		}
	}

	// Verify right-edge wide rune inside SubView was cleanly replaced by space.
	if c := sv.At(4, 1); c.Rune != ' ' || c.Width != 1 {
		t.Errorf("SubView right-edge wide rune = %+v, want space width 1", c)
	}
	if c := sv.At(5, 1); c != (Cell{}) {
		t.Errorf("SubView.At out of bounds = %+v, want zero Cell", c)
	}

	// Nested SubView further restricts clip rect.
	nested := sv.Sub(1, 1, 10, 10) // clipped to abs [3..7) x [2..4)
	nested.FillRect(0, 0, 10, 10, '*', Style{})
	if parent.At(2, 2).Rune == '*' {
		t.Error("nested SubView wrote left of its own origin")
	}
	if parent.At(7, 2).Rune == '*' {
		t.Error("nested SubView escaped parent SubView right edge")
	}
	if parent.At(3, 2).Rune != '*' {
		t.Error("nested SubView did not write inside intersection")
	}
}
