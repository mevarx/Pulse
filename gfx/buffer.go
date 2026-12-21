package gfx

import "strings"

// Border defines the box-drawing runes used by DrawBox.
// Zero runes are skipped, allowing partial or invisible borders.
type Border struct {
	Top         rune
	Bottom      rune
	Left        rune
	Right       rune
	TopLeft     rune
	TopRight    rune
	BottomLeft  rune
	BottomRight rune
}

var (
	BorderNone = Border{}

	BorderSingle = Border{
		Top: '─', Bottom: '─', Left: '│', Right: '│',
		TopLeft: '┌', TopRight: '┐', BottomLeft: '└', BottomRight: '┘',
	}

	BorderRounded = Border{
		Top: '─', Bottom: '─', Left: '│', Right: '│',
		TopLeft: '╭', TopRight: '╮', BottomLeft: '╰', BottomRight: '╯',
	}

	BorderDouble = Border{
		Top: '═', Bottom: '═', Left: '║', Right: '║',
		TopLeft: '╔', TopRight: '╗', BottomLeft: '╚', BottomRight: '╝',
	}

	BorderThick = Border{
		Top: '━', Bottom: '━', Left: '┃', Right: '┃',
		TopLeft: '┏', TopRight: '┓', BottomLeft: '┗', BottomRight: '┛',
	}

	BorderASCII = Border{
		Top: '-', Bottom: '-', Left: '|', Right: '|',
		TopLeft: '+', TopRight: '+', BottomLeft: '+', BottomRight: '+',
	}
)

// Cell represents a single terminal grid cell.
// Width == 0 marks the trailing continuation cell of a width-2 rune.
type Cell struct {
	Rune  rune
	Width uint8
	Style Style
}

// Buffer is a 2D grid of terminal Cells stored in a flat row-major slice.
type Buffer struct {
	Width  int
	Height int
	Cells  []Cell
}

// NewBuffer allocates a w x h Buffer filled with default blank spaces.
// Negative dimensions are clamped to 0.
func NewBuffer(w, h int) *Buffer {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	b := &Buffer{
		Width:  w,
		Height: h,
		Cells:  make([]Cell, w*h),
	}
	b.Clear(Style{})
	return b
}

// Resize resizes b to w x h, preserving the overlapping top-left contents.
// Any wide rune split at the new right boundary is cleanly cleared to a space.
func (b *Buffer) Resize(w, h int) {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	if w == b.Width && h == b.Height {
		return
	}
	next := make([]Cell, w*h)
	blank := Cell{Rune: ' ', Width: 1}
	for i := range next {
		next[i] = blank
	}
	copyW := min(b.Width, w)
	copyH := min(b.Height, h)
	for y := 0; y < copyH; y++ {
		srcOff := y * b.Width
		dstOff := y * w
		copy(next[dstOff:dstOff+copyW], b.Cells[srcOff:srcOff+copyW])
		// Fix a wide rune whose trailing continuation cell was clipped off.
		if copyW > 0 && next[dstOff+copyW-1].Width == 2 {
			next[dstOff+copyW-1] = Cell{
				Rune:  ' ',
				Width: 1,
				Style: next[dstOff+copyW-1].Style,
			}
		}
	}
	b.Width = w
	b.Height = h
	b.Cells = next
}

// Clone returns a deep copy of b.
func (b *Buffer) Clone() *Buffer {
	if b == nil {
		return nil
	}
	cells := make([]Cell, len(b.Cells))
	copy(cells, b.Cells)
	return &Buffer{
		Width:  b.Width,
		Height: b.Height,
		Cells:  cells,
	}
}

// Clear resets every cell in b to a space with style st.
func (b *Buffer) Clear(st Style) {
	fill := Cell{Rune: ' ', Width: 1, Style: st}
	for i := range b.Cells {
		b.Cells[i] = fill
	}
}

// At returns the Cell at (x, y), or the zero Cell if out of bounds.
func (b *Buffer) At(x, y int) Cell {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return Cell{}
	}
	return b.Cells[y*b.Width+x]
}

// clearOverlap repairs the partner half if the cell at (x, y) is part of a wide rune.
func (b *Buffer) clearOverlap(x, y int) {
	idx := y*b.Width + x
	c := b.Cells[idx]
	if c.Width == 0 {
		// This cell is the trailing half of a wide rune at (x-1, y).
		if x > 0 && b.Cells[idx-1].Width == 2 {
			b.Cells[idx-1] = Cell{Rune: ' ', Width: 1, Style: b.Cells[idx-1].Style}
		}
	} else if c.Width == 2 {
		// This cell is the leading half of a wide rune extending to (x+1, y).
		if x+1 < b.Width && b.Cells[idx+1].Width == 0 {
			b.Cells[idx+1] = Cell{Rune: ' ', Width: 1, Style: b.Cells[idx+1].Style}
		}
	}
}

// setCellWithWidth writes a rune with a known display width (1 or 2) at (x, y),
// repairing any broken wide-rune halves.
func (b *Buffer) setCellWithWidth(x, y int, r rune, w uint8, st Style) {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return
	}
	if w == 2 {
		if x+1 >= b.Width {
			// Wide rune does not fit at the right edge; clear the cell cleanly.
			b.clearOverlap(x, y)
			b.Cells[y*b.Width+x] = Cell{Rune: ' ', Width: 1, Style: st}
			return
		}
		b.clearOverlap(x, y)
		b.clearOverlap(x+1, y)
		idx := y*b.Width + x
		b.Cells[idx] = Cell{Rune: r, Width: 2, Style: st}
		b.Cells[idx+1] = Cell{Rune: 0, Width: 0, Style: st}
		return
	}
	b.clearOverlap(x, y)
	b.Cells[y*b.Width+x] = Cell{Rune: r, Width: 1, Style: st}
}

// Set writes rune r with style st at (x, y), repairing any overlapping wide rune.
// Zero-width runes are ignored; r == 0 is written as a space.
func (b *Buffer) Set(x, y int, r rune, st Style) {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return
	}
	if r == 0 {
		r = ' '
	}
	w := RuneWidth(r)
	if w == 0 {
		return
	}
	b.setCellWithWidth(x, y, r, uint8(w), st)
}

// WriteString draws s starting at (x, y) with style st, clipping to buffer bounds.
// It returns the number of display columns written within the buffer.
func (b *Buffer) WriteString(x, y int, s string, st Style) int {
	if y < 0 || y >= b.Height || x >= b.Width {
		return 0
	}
	col := x
	written := 0
	for _, r := range s {
		if col >= b.Width {
			break
		}
		w := RuneWidth(r)
		if w == 0 {
			continue
		}
		if col+w <= 0 {
			col += w
			continue
		}
		if col < 0 {
			// A width-2 rune straddles the left edge (col == -1, right half at 0).
			b.setCellWithWidth(0, y, ' ', 1, st)
			col += w
			written++
			continue
		}
		if w == 2 && col+1 >= b.Width {
			b.setCellWithWidth(col, y, ' ', 1, st)
			written++
			break
		}
		b.setCellWithWidth(col, y, r, uint8(w), st)
		col += w
		written += w
	}
	return written
}

// FillRect fills the rectangle (x, y, w, h) with rune r and style st.
func (b *Buffer) FillRect(x, y, w, h int, r rune, st Style) {
	if w <= 0 || h <= 0 {
		return
	}
	if r == 0 {
		r = ' '
	}
	rw := RuneWidth(r)
	if rw == 0 {
		return
	}
	yStart := max(0, y)
	yEnd := min(b.Height, y+h)
	xEnd := min(b.Width, x+w)
	for row := yStart; row < yEnd; row++ {
		for col := x; col < xEnd; col += rw {
			if col+rw <= 0 {
				continue
			}
			if col < 0 {
				b.setCellWithWidth(0, row, ' ', 1, st)
				continue
			}
			if rw == 2 && col+1 >= xEnd {
				b.setCellWithWidth(col, row, ' ', 1, st)
				break
			}
			b.setCellWithWidth(col, row, r, uint8(rw), st)
		}
	}
}

// DimRect sets AttrDim on every cell within the rectangle (x, y, w, h).
func (b *Buffer) DimRect(x, y, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	xStart := max(0, x)
	yStart := max(0, y)
	xEnd := min(b.Width, x+w)
	yEnd := min(b.Height, y+h)
	for row := yStart; row < yEnd; row++ {
		base := row * b.Width
		for col := xStart; col < xEnd; col++ {
			b.Cells[base+col].Style.Attrs |= AttrDim
		}
	}
}

// DrawBox draws a box border around the rectangle (x, y, w, h) using border and st.
func (b *Buffer) DrawBox(x, y, w, h int, border Border, st Style) {
	if w <= 0 || h <= 0 {
		return
	}
	if w == 1 && h == 1 {
		if border.TopLeft != 0 {
			b.Set(x, y, border.TopLeft, st)
		}
		return
	}
	x2 := x + w - 1
	y2 := y + h - 1

	if h == 1 {
		if border.TopLeft != 0 {
			b.Set(x, y, border.TopLeft, st)
		}
		if border.Top != 0 {
			for col := x + 1; col < x2; col++ {
				b.Set(col, y, border.Top, st)
			}
		}
		if border.TopRight != 0 {
			b.Set(x2, y, border.TopRight, st)
		}
		return
	}
	if w == 1 {
		if border.TopLeft != 0 {
			b.Set(x, y, border.TopLeft, st)
		}
		if border.Left != 0 {
			for row := y + 1; row < y2; row++ {
				b.Set(x, row, border.Left, st)
			}
		}
		if border.BottomLeft != 0 {
			b.Set(x, y2, border.BottomLeft, st)
		}
		return
	}

	// Corners.
	if border.TopLeft != 0 {
		b.Set(x, y, border.TopLeft, st)
	}
	if border.TopRight != 0 {
		b.Set(x2, y, border.TopRight, st)
	}
	if border.BottomLeft != 0 {
		b.Set(x, y2, border.BottomLeft, st)
	}
	if border.BottomRight != 0 {
		b.Set(x2, y2, border.BottomRight, st)
	}

	// Horizontal edges.
	if border.Top != 0 {
		for col := x + 1; col < x2; col++ {
			b.Set(col, y, border.Top, st)
		}
	}
	if border.Bottom != 0 {
		for col := x + 1; col < x2; col++ {
			b.Set(col, y2, border.Bottom, st)
		}
	}

	// Vertical edges.
	if border.Left != 0 {
		for row := y + 1; row < y2; row++ {
			b.Set(x, row, border.Left, st)
		}
	}
	if border.Right != 0 {
		for row := y + 1; row < y2; row++ {
			b.Set(x2, row, border.Right, st)
		}
	}
}

// PlainText returns the buffer contents as newline-joined lines with trailing
// spaces trimmed from each line, suitable for deterministic golden tests.
func (b *Buffer) PlainText() string {
	if b == nil || b.Height == 0 {
		return ""
	}
	var sb strings.Builder
	var line strings.Builder
	for y := 0; y < b.Height; y++ {
		if y > 0 {
			sb.WriteByte('\n')
		}
		line.Reset()
		base := y * b.Width
		for x := 0; x < b.Width; x++ {
			c := b.Cells[base+x]
			if c.Width == 0 {
				continue
			}
			if c.Rune == 0 {
				line.WriteByte(' ')
			} else {
				line.WriteRune(c.Rune)
			}
		}
		sb.WriteString(strings.TrimRight(line.String(), " "))
	}
	return sb.String()
}

// SubView is a clipped viewport into a parent Buffer.
// All drawing operations are translated by the view's origin and strictly
// clipped so child draws can never escape the SubView's rectangle.
type SubView struct {
	buf     *Buffer
	originX int
	originY int
	clipX   int
	clipY   int
	clipW   int
	clipH   int
	Width   int
	Height  int
}

// Sub creates a SubView clipped to the intersection of (x, y, w, h) with b.
func (b *Buffer) Sub(x, y, w, h int) SubView {
	if b == nil || w <= 0 || h <= 0 {
		return SubView{buf: b}
	}
	cx1 := max(0, x)
	cy1 := max(0, y)
	cx2 := min(b.Width, x+w)
	cy2 := min(b.Height, y+h)
	cw := max(0, cx2-cx1)
	ch := max(0, cy2-cy1)
	return SubView{
		buf:     b,
		originX: x,
		originY: y,
		clipX:   cx1,
		clipY:   cy1,
		clipW:   cw,
		clipH:   ch,
		Width:   w,
		Height:  h,
	}
}

// Sub creates a nested SubView further clipped against the parent SubView.
func (v SubView) Sub(x, y, w, h int) SubView {
	if v.buf == nil || w <= 0 || h <= 0 || v.clipW <= 0 || v.clipH <= 0 {
		return SubView{buf: v.buf}
	}
	ox := v.originX + x
	oy := v.originY + y
	cx1 := max(v.clipX, ox)
	cy1 := max(v.clipY, oy)
	cx2 := min(v.clipX+v.clipW, ox+w)
	cy2 := min(v.clipY+v.clipH, oy+h)
	cw := max(0, cx2-cx1)
	ch := max(0, cy2-cy1)
	return SubView{
		buf:     v.buf,
		originX: ox,
		originY: oy,
		clipX:   cx1,
		clipY:   cy1,
		clipW:   cw,
		clipH:   ch,
		Width:   w,
		Height:  h,
	}
}

func (v SubView) containsAbs(ax, ay int) bool {
	return ax >= v.clipX && ax < v.clipX+v.clipW && ay >= v.clipY && ay < v.clipY+v.clipH
}

// At returns the Cell at (x, y) relative to the SubView, or zero Cell if outside the clip rect.
func (v SubView) At(x, y int) Cell {
	if v.buf == nil {
		return Cell{}
	}
	ax := v.originX + x
	ay := v.originY + y
	if !v.containsAbs(ax, ay) {
		return Cell{}
	}
	return v.buf.At(ax, ay)
}

func (v SubView) setCellWithWidth(x, y int, r rune, w uint8, st Style) {
	if v.buf == nil || v.clipW <= 0 || v.clipH <= 0 {
		return
	}
	ax := v.originX + x
	ay := v.originY + y
	if !v.containsAbs(ax, ay) {
		return
	}
	if w == 2 && ax+1 >= v.clipX+v.clipW {
		// Prevent wide rune from escaping past the SubView's right clip edge.
		v.buf.setCellWithWidth(ax, ay, ' ', 1, st)
		return
	}
	v.buf.setCellWithWidth(ax, ay, r, w, st)
}

// Set writes rune r with style st at (x, y) within the SubView's clipped rect.
func (v SubView) Set(x, y int, r rune, st Style) {
	if r == 0 {
		r = ' '
	}
	w := RuneWidth(r)
	if w == 0 {
		return
	}
	v.setCellWithWidth(x, y, r, uint8(w), st)
}

// Clear fills the SubView's clipped rectangle with spaces in style st.
func (v SubView) Clear(st Style) {
	if v.buf == nil || v.clipW <= 0 || v.clipH <= 0 {
		return
	}
	v.buf.FillRect(v.clipX, v.clipY, v.clipW, v.clipH, ' ', st)
}

// WriteString draws s starting at (x, y) relative to the SubView, clipped to its rect.
// It returns the number of display columns written inside the clip rect.
func (v SubView) WriteString(x, y int, s string, st Style) int {
	if v.buf == nil || v.clipW <= 0 || v.clipH <= 0 {
		return 0
	}
	ay := v.originY + y
	if ay < v.clipY || ay >= v.clipY+v.clipH {
		return 0
	}
	ax := v.originX + x
	rightEdge := v.clipX + v.clipW
	if ax >= rightEdge {
		return 0
	}
	written := 0
	for _, r := range s {
		if ax >= rightEdge {
			break
		}
		w := RuneWidth(r)
		if w == 0 {
			continue
		}
		if ax+w <= v.clipX {
			ax += w
			continue
		}
		if ax < v.clipX {
			// Wide rune straddles the left clip edge.
			v.buf.setCellWithWidth(v.clipX, ay, ' ', 1, st)
			ax += w
			written++
			continue
		}
		if w == 2 && ax+1 >= rightEdge {
			v.buf.setCellWithWidth(ax, ay, ' ', 1, st)
			written++
			break
		}
		v.buf.setCellWithWidth(ax, ay, r, uint8(w), st)
		ax += w
		written += w
	}
	return written
}

// FillRect fills (x, y, w, h) relative to the SubView, clipped to its rect.
func (v SubView) FillRect(x, y, w, h int, r rune, st Style) {
	if v.buf == nil || w <= 0 || h <= 0 || v.clipW <= 0 || v.clipH <= 0 {
		return
	}
	if r == 0 {
		r = ' '
	}
	rw := RuneWidth(r)
	if rw == 0 {
		return
	}
	ax1 := v.originX + x
	ay1 := v.originY + y
	ax2 := min(v.clipX+v.clipW, ax1+w)
	ayStart := max(v.clipY, ay1)
	ayEnd := min(v.clipY+v.clipH, ay1+h)
	for row := ayStart; row < ayEnd; row++ {
		for col := ax1; col < ax2; col += rw {
			if col+rw <= v.clipX {
				continue
			}
			if col < v.clipX {
				v.buf.setCellWithWidth(v.clipX, row, ' ', 1, st)
				continue
			}
			if rw == 2 && col+1 >= ax2 {
				v.buf.setCellWithWidth(col, row, ' ', 1, st)
				break
			}
			v.buf.setCellWithWidth(col, row, r, uint8(rw), st)
		}
	}
}

// DimRect applies AttrDim to (x, y, w, h) relative to the SubView, clipped to its rect.
func (v SubView) DimRect(x, y, w, h int) {
	if v.buf == nil || w <= 0 || h <= 0 || v.clipW <= 0 || v.clipH <= 0 {
		return
	}
	ax1 := max(v.clipX, v.originX+x)
	ay1 := max(v.clipY, v.originY+y)
	ax2 := min(v.clipX+v.clipW, v.originX+x+w)
	ay2 := min(v.clipY+v.clipH, v.originY+y+h)
	if ax2 > ax1 && ay2 > ay1 {
		v.buf.DimRect(ax1, ay1, ax2-ax1, ay2-ay1)
	}
}

// DrawBox draws a clipped box border around (x, y, w, h) relative to the SubView.
func (v SubView) DrawBox(x, y, w, h int, border Border, st Style) {
	if v.buf == nil || w <= 0 || h <= 0 || v.clipW <= 0 || v.clipH <= 0 {
		return
	}
	if w == 1 && h == 1 {
		if border.TopLeft != 0 {
			v.Set(x, y, border.TopLeft, st)
		}
		return
	}
	x2 := x + w - 1
	y2 := y + h - 1

	if h == 1 {
		if border.TopLeft != 0 {
			v.Set(x, y, border.TopLeft, st)
		}
		if border.Top != 0 {
			for col := x + 1; col < x2; col++ {
				v.Set(col, y, border.Top, st)
			}
		}
		if border.TopRight != 0 {
			v.Set(x2, y, border.TopRight, st)
		}
		return
	}
	if w == 1 {
		if border.TopLeft != 0 {
			v.Set(x, y, border.TopLeft, st)
		}
		if border.Left != 0 {
			for row := y + 1; row < y2; row++ {
				v.Set(x, row, border.Left, st)
			}
		}
		if border.BottomLeft != 0 {
			v.Set(x, y2, border.BottomLeft, st)
		}
		return
	}

	if border.TopLeft != 0 {
		v.Set(x, y, border.TopLeft, st)
	}
	if border.TopRight != 0 {
		v.Set(x2, y, border.TopRight, st)
	}
	if border.BottomLeft != 0 {
		v.Set(x, y2, border.BottomLeft, st)
	}
	if border.BottomRight != 0 {
		v.Set(x2, y2, border.BottomRight, st)
	}
	if border.Top != 0 {
		for col := x + 1; col < x2; col++ {
			v.Set(col, y, border.Top, st)
		}
	}
	if border.Bottom != 0 {
		for col := x + 1; col < x2; col++ {
			v.Set(col, y2, border.Bottom, st)
		}
	}
	if border.Left != 0 {
		for row := y + 1; row < y2; row++ {
			v.Set(x, row, border.Left, st)
		}
	}
	if border.Right != 0 {
		for row := y + 1; row < y2; row++ {
			v.Set(x2, row, border.Right, st)
		}
	}
}
