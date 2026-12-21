package widget

import (
	"strings"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
)

// ColumnAlign controls horizontal text alignment within a table column.
type ColumnAlign uint8

const (
	AlignLeft ColumnAlign = iota
	AlignRight
	AlignCenter
)

// TableColumn describes one table column. Width > 0 fixes the column width;
// otherwise Flex (default 1) distributes the remaining space proportionally.
type TableColumn struct {
	Title string
	Width int
	Flex  int
	Align ColumnAlign
}

// Table is a selectable, scrollable data table with a styled header, subtle
// zebra rows, selection highlight, and per-column alignment and truncation.
type Table struct {
	cols     []TableColumn
	rows     [][]string
	selected int
	offset   int
	pageSize int
}

var _ pulse.Component = (*Table)(nil)

// NewTable constructs a Table with the given columns and rows.
func NewTable(cols []TableColumn, rows [][]string) *Table {
	t := &Table{pageSize: 10}
	t.SetColumns(cols)
	t.SetRows(rows)
	return t
}

// SetColumns replaces the column definitions.
func (t *Table) SetColumns(cols []TableColumn) {
	t.cols = make([]TableColumn, len(cols))
	copy(t.cols, cols)
}

// SetRows replaces the table rows (deep-copied) and clamps the selection.
func (t *Table) SetRows(rows [][]string) {
	t.rows = make([][]string, len(rows))
	for i, r := range rows {
		t.rows[i] = append([]string(nil), r...)
	}
	t.clampSelection()
}

// Rows returns a deep copy of the table rows.
func (t *Table) Rows() [][]string {
	out := make([][]string, len(t.rows))
	for i, r := range t.rows {
		out[i] = append([]string(nil), r...)
	}
	return out
}

// SelectedIndex returns the selected row index, or -1 when the table is empty.
func (t *Table) SelectedIndex() int {
	if len(t.rows) == 0 {
		return -1
	}
	return t.selected
}

// SetSelected selects row i (clamped to the valid range).
func (t *Table) SetSelected(i int) {
	t.selected = i
	t.clampSelection()
}

// SelectedRow returns a copy of the selected row's cells.
func (t *Table) SelectedRow() ([]string, bool) {
	if len(t.rows) == 0 || t.selected < 0 || t.selected >= len(t.rows) {
		return nil, false
	}
	return append([]string(nil), t.rows[t.selected]...), true
}

// RowAtY maps a y offset local to the rendered buffer (row 0 is the header)
// to a data row index.
func (t *Table) RowAtY(localY int) (int, bool) {
	if localY < 1 {
		return 0, false
	}
	idx := t.offset + localY - 1
	if idx < 0 || idx >= len(t.rows) {
		return 0, false
	}
	return idx, true
}

// ColumnWidths computes exact integer column widths for a table rendered into
// totalW cells (1-cell outer padding on each side, 1-cell gaps between columns).
func (t *Table) ColumnWidths(totalW int) []int {
	if len(t.cols) == 0 {
		return nil
	}
	specs := make([]layout.Spec, len(t.cols))
	for i, c := range t.cols {
		switch {
		case c.Width > 0:
			specs[i] = layout.Fixed(c.Width)
		case c.Flex > 0:
			specs[i] = layout.Flex(c.Flex)
		default:
			specs[i] = layout.Flex(1)
		}
	}
	avail := max(0, totalW-2)
	rects := layout.SplitRow(layout.Rect{W: avail, H: 1}, 1, specs...)
	out := make([]int, len(rects))
	for i, r := range rects {
		out[i] = r.W
	}
	return out
}

// Update handles navigation keys and mouse-wheel scrolling.
func (t *Table) Update(msg pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	switch m := msg.(type) {
	case pulse.MouseMsg:
		switch m.Button {
		case term.MouseButtonWheelUp:
			t.move(-3)
		case term.MouseButtonWheelDown:
			t.move(3)
		}
	case pulse.KeyMsg:
		switch m.String() {
		case "up", "k":
			t.move(-1)
		case "down", "j":
			t.move(1)
		case "pgup":
			t.move(-max(1, t.pageSize))
		case "pgdn":
			t.move(max(1, t.pageSize))
		case "home":
			t.SetSelected(0)
		case "end":
			t.SetSelected(len(t.rows) - 1)
		}
	}
	return nil
}

func (t *Table) move(delta int) {
	if len(t.rows) == 0 {
		return
	}
	t.SetSelected(t.selected + delta)
}

func (t *Table) clampSelection() {
	if len(t.rows) == 0 {
		t.selected, t.offset = 0, 0
		return
	}
	if t.selected < 0 {
		t.selected = 0
	}
	if t.selected >= len(t.rows) {
		t.selected = len(t.rows) - 1
	}
	t.clampWindow()
}

func (t *Table) clampWindow() {
	vis := max(1, t.pageSize)
	if t.selected < t.offset {
		t.offset = t.selected
	}
	if t.selected >= t.offset+vis {
		t.offset = t.selected - vis + 1
	}
	if maxOff := max(0, len(t.rows)-vis); t.offset > maxOff {
		t.offset = maxOff
	}
	if t.offset < 0 {
		t.offset = 0
	}
}

func alignCell(s string, w int, align ColumnAlign) string {
	if w <= 0 {
		return ""
	}
	s = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
	s = TruncateToWidth(s, w)
	pad := w - gfx.StringWidth(s)
	if pad <= 0 {
		return s
	}
	switch align {
	case AlignRight:
		return strings.Repeat(" ", pad) + s
	case AlignCenter:
		left := pad / 2
		return strings.Repeat(" ", left) + s + strings.Repeat(" ", pad-left)
	default:
		return s + strings.Repeat(" ", pad)
	}
}

func (t *Table) drawRow(buf *gfx.Buffer, y int, widths []int, cells []string, st gfx.Style, useAlign bool) {
	x := 1
	for i, w := range widths {
		text := ""
		if i < len(cells) {
			text = cells[i]
		}
		align := AlignLeft
		if i < len(t.cols) {
			align = t.cols[i].Align
		}
		if !useAlign {
			align = AlignLeft
		}
		buf.WriteString(x, y, alignCell(text, w, align), st)
		x += w + 1
	}
}

// Render draws the header, visible rows (zebra + selection), and column text.
func (t *Table) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	widths := t.ColumnWidths(buf.Width)

	hdrSt := ctx.Style(tok.FgSubtle, tok.BgElevated).Bold()
	buf.FillRect(0, 0, buf.Width, 1, ' ', hdrSt)
	titles := make([]string, len(t.cols))
	for i, c := range t.cols {
		titles[i] = c.Title
	}
	t.drawRow(buf, 0, widths, titles, hdrSt, true)

	bodyH := buf.Height - 1
	if bodyH <= 0 {
		return
	}
	t.pageSize = bodyH
	t.clampSelection()

	if len(t.rows) == 0 {
		buf.WriteString(1, 1, TruncateToWidth("No rows", max(0, buf.Width-2)), ctx.Style(tok.FgMuted, tok.BgBase))
		return
	}

	for row := 0; row < bodyH; row++ {
		idx := t.offset + row
		if idx >= len(t.rows) {
			break
		}
		y := 1 + row
		rowBg := tok.BgBase
		if idx%2 == 1 {
			rowBg = tok.BgSubtle
		}
		st := ctx.Style(tok.FgBase, rowBg)
		if idx == t.selected {
			st = ctx.Style(tok.Primary, tok.BgSurface).Bold()
		}
		buf.FillRect(0, y, buf.Width, 1, ' ', st)
		t.drawRow(buf, y, widths, t.rows[idx], st, true)
	}
}
