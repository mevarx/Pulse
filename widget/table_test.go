package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

func wheel(btn term.MouseButton) pulse.MouseMsg {
	return pulse.MouseMsg{MouseEvent: term.MouseEvent{Button: btn, Action: term.MouseActionWheel}}
}

func TestTableColumnWidthsAndAlignment(t *testing.T) {
	t.Parallel()

	cols := []TableColumn{
		{Title: "Name", Width: 8},
		{Title: "Qty", Width: 5, Align: AlignRight},
		{Title: "Ok", Width: 6, Align: AlignCenter},
	}
	tbl := NewTable(cols, [][]string{{"alpha", "7", "y"}, {"beta", "12", "n"}})

	// Mixed fixed + flex widths use exact integer distribution.
	flex := NewTable([]TableColumn{{Title: "A", Width: 6}, {Title: "B", Flex: 1}, {Title: "C"}}, nil)
	widths := flex.ColumnWidths(40)
	if len(widths) != 3 || widths[0] != 6 || widths[1]+widths[2] != 36-6 || widths[1] != 15 || widths[2] != 15 {
		t.Fatalf("ColumnWidths(40) = %v, want [6 15 15]", widths)
	}

	ctx := testCtx(time.Unix(1700000000, 0), true)
	buf := gfx.NewBuffer(30, 4)
	tbl.Render(ctx, buf)

	lines := strings.Split(buf.PlainText(), "\n")
	if !strings.Contains(lines[0], "Name") || !strings.Contains(lines[0], "Qty") || !strings.Contains(lines[0], "Ok") {
		t.Fatalf("header missing titles: %q", lines[0])
	}
	if !strings.Contains(lines[1], "alpha") {
		t.Fatalf("row 1 missing alpha: %q", lines[1])
	}
	// Right-aligned '7' ends its 5-wide column (x=10..14); centered 'y' sits at x=18.
	if got := buf.At(14, 1).Rune; got != '7' {
		t.Fatalf("right-aligned cell at x=14 = %q, want '7'", got)
	}
	if got := buf.At(18, 1).Rune; got != 'y' {
		t.Fatalf("centered cell at x=18 = %q, want 'y'", got)
	}
	// Header is bold on an elevated background.
	if buf.At(1, 0).Style.Attrs&gfx.AttrBold == 0 {
		t.Fatal("header should be bold")
	}
	if buf.At(0, 0).Style.Bg != ctx.Color(ctx.Theme.Tokens.BgElevated) {
		t.Fatalf("header bg = %+v", buf.At(0, 0).Style.Bg)
	}
}

func TestTableTruncationSelectionAndZebra(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	tok := ctx.Theme.Tokens
	tbl := NewTable([]TableColumn{{Title: "Col", Width: 6}}, [][]string{
		{"abcdefghijkl"}, {"two"}, {"three"},
	})

	buf := gfx.NewBuffer(12, 4)
	tbl.Render(ctx, buf)
	if !strings.Contains(buf.PlainText(), "abcde…") {
		t.Fatalf("expected truncated cell abcde…:\n%s", buf.PlainText())
	}

	// Selected row 0 gets the selection background; row 1 is zebra BgSubtle; row 2 BgBase.
	if bg := buf.At(0, 1).Style.Bg; bg != ctx.Color(tok.BgSurface) {
		t.Fatalf("selected row bg = %+v, want BgSurface", bg)
	}
	if bg := buf.At(0, 2).Style.Bg; bg != ctx.Color(tok.BgSubtle) {
		t.Fatalf("zebra row bg = %+v, want BgSubtle", bg)
	}
	if bg := buf.At(0, 3).Style.Bg; bg != ctx.Color(tok.BgBase) {
		t.Fatalf("even row bg = %+v, want BgBase", bg)
	}

	// Empty table shows a placeholder.
	empty := NewTable([]TableColumn{{Title: "X", Width: 4}}, nil)
	if empty.SelectedIndex() != -1 {
		t.Fatalf("empty SelectedIndex = %d, want -1", empty.SelectedIndex())
	}
	if _, ok := empty.SelectedRow(); ok {
		t.Fatal("empty table should have no selected row")
	}
	ebuf := gfx.NewBuffer(12, 3)
	empty.Render(ctx, ebuf)
	if !strings.Contains(ebuf.PlainText(), "No rows") {
		t.Fatalf("empty table missing placeholder:\n%s", ebuf.PlainText())
	}
}

func TestTableNavigationScrollAndRowAtY(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	rows := make([][]string, 6)
	for i := range rows {
		rows[i] = []string{string(rune('a' + i))}
	}
	tbl := NewTable([]TableColumn{{Title: "L", Width: 4}}, rows)

	tbl.Update(keySpecial(term.KeyDown), ctx)
	tbl.Update(keyRune('j'), ctx)
	if tbl.SelectedIndex() != 2 {
		t.Fatalf("after Down+j SelectedIndex = %d, want 2", tbl.SelectedIndex())
	}
	tbl.Update(keyRune('k'), ctx)
	if tbl.SelectedIndex() != 1 {
		t.Fatalf("after k SelectedIndex = %d, want 1", tbl.SelectedIndex())
	}
	tbl.Update(keySpecial(term.KeyEnd), ctx)
	if row, ok := tbl.SelectedRow(); !ok || row[0] != "f" {
		t.Fatalf("End selected row = %v ok=%v", row, ok)
	}
	tbl.Update(keySpecial(term.KeyHome), ctx)
	if tbl.SelectedIndex() != 0 {
		t.Fatalf("Home SelectedIndex = %d", tbl.SelectedIndex())
	}
	tbl.Update(wheel(term.MouseButtonWheelDown), ctx)
	if tbl.SelectedIndex() != 3 {
		t.Fatalf("wheel down SelectedIndex = %d, want 3", tbl.SelectedIndex())
	}
	tbl.Update(wheel(term.MouseButtonWheelUp), ctx)
	if tbl.SelectedIndex() != 0 {
		t.Fatalf("wheel up SelectedIndex = %d, want 0", tbl.SelectedIndex())
	}

	// Render into a 3-row buffer (header + 2 body rows) to exercise scrolling.
	buf := gfx.NewBuffer(10, 3)
	tbl.Render(ctx, buf)
	if idx, ok := tbl.RowAtY(0); ok {
		t.Fatalf("RowAtY(0) hits header: %d", idx)
	}
	if idx, ok := tbl.RowAtY(1); !ok || idx != 0 {
		t.Fatalf("RowAtY(1) = %d,%v want 0,true", idx, ok)
	}
	tbl.Update(keySpecial(term.KeyEnd), ctx)
	tbl.Render(ctx, buf)
	if idx, ok := tbl.RowAtY(1); !ok || idx != 4 {
		t.Fatalf("scrolled RowAtY(1) = %d,%v want 4,true", idx, ok)
	}
	if idx, ok := tbl.RowAtY(2); !ok || idx != 5 {
		t.Fatalf("scrolled RowAtY(2) = %d,%v want 5,true", idx, ok)
	}
	if _, ok := tbl.RowAtY(3); ok {
		t.Fatal("RowAtY past end should miss")
	}

	// PgUp pages by the visible body height (2).
	tbl.Update(keySpecial(term.KeyPgUp), ctx)
	if tbl.SelectedIndex() != 3 {
		t.Fatalf("PgUp SelectedIndex = %d, want 3", tbl.SelectedIndex())
	}

	// SetRows clamps selection; Rows returns a deep copy.
	tbl.SetRows([][]string{{"only"}})
	if tbl.SelectedIndex() != 0 {
		t.Fatalf("after SetRows SelectedIndex = %d, want 0", tbl.SelectedIndex())
	}
	cp := tbl.Rows()
	cp[0][0] = "mutated"
	if row, _ := tbl.SelectedRow(); row[0] != "only" {
		t.Fatalf("Rows() leaked internal state: %v", row)
	}
}
