package gfx

import (
	"image"
	"math"
)

// HalfBlockCanvas is a W × 2H sub-cell pixel canvas rendered onto a Buffer
// using Unicode upper half-blocks ('▀', top pixel as Fg, bottom pixel as Bg)
// and solid spaces when both pixels match.
type HalfBlockCanvas struct {
	CellW  int
	CellH  int
	Width  int
	Height int
	Pixels []Color
}

// NewHalfBlockCanvas allocates a HalfBlockCanvas covering cellW × cellH terminal
// cells (cellW × 2*cellH pixels). Negative dimensions are clamped to 0.
func NewHalfBlockCanvas(cellW, cellH int) *HalfBlockCanvas {
	if cellW < 0 {
		cellW = 0
	}
	if cellH < 0 {
		cellH = 0
	}
	w := cellW
	h := cellH * 2
	return &HalfBlockCanvas{
		CellW:  cellW,
		CellH:  cellH,
		Width:  w,
		Height: h,
		Pixels: make([]Color, w*h),
	}
}

// Resize resizes c to cellW × cellH cells, preserving overlapping top-left pixels.
func (c *HalfBlockCanvas) Resize(cellW, cellH int) {
	if cellW < 0 {
		cellW = 0
	}
	if cellH < 0 {
		cellH = 0
	}
	if cellW == c.CellW && cellH == c.CellH {
		return
	}
	newW := cellW
	newH := cellH * 2
	next := make([]Color, newW*newH)
	copyW := min(c.Width, newW)
	copyH := min(c.Height, newH)
	for py := 0; py < copyH; py++ {
		copy(next[py*newW:py*newW+copyW], c.Pixels[py*c.Width:py*c.Width+copyW])
	}
	c.CellW = cellW
	c.CellH = cellH
	c.Width = newW
	c.Height = newH
	c.Pixels = next
}

// Clear fills every pixel in c with col.
func (c *HalfBlockCanvas) Clear(col Color) {
	for i := range c.Pixels {
		c.Pixels[i] = col
	}
}

// Set writes col at pixel coordinate (px, py). Out-of-bounds writes are ignored.
func (c *HalfBlockCanvas) Set(px, py int, col Color) {
	if px < 0 || py < 0 || px >= c.Width || py >= c.Height {
		return
	}
	c.Pixels[py*c.Width+px] = col
}

// At returns the pixel Color at (px, py), or ColorNone if out of bounds.
func (c *HalfBlockCanvas) At(px, py int) Color {
	if px < 0 || py < 0 || px >= c.Width || py >= c.Height {
		return Color{}
	}
	return c.Pixels[py*c.Width+px]
}

// DrawLine draws an integer Bresenham line from (x0, y0) to (x1, y1) in col.
func (c *HalfBlockCanvas) DrawLine(x0, y0, x1, y1 int, col Color) {
	bresenham(x0, y0, x1, y1, func(px, py int) {
		c.Set(px, py, col)
	})
}

// FillRect fills the pixel rectangle (x, y, w, h) with col.
func (c *HalfBlockCanvas) FillRect(x, y, w, h int, col Color) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(c.Width, x+w)
	y1 := min(c.Height, y+h)
	for py := y0; py < y1; py++ {
		off := py * c.Width
		for px := x0; px < x1; px++ {
			c.Pixels[off+px] = col
		}
	}
}

// FillCircle draws a filled circle centered at (cx, cy) with pixel radius r.
func (c *HalfBlockCanvas) FillCircle(cx, cy, r int, col Color) {
	if r < 0 {
		return
	}
	r2 := r * r
	y0 := max(0, cy-r)
	y1 := min(c.Height-1, cy+r)
	x0 := max(0, cx-r)
	x1 := min(c.Width-1, cx+r)
	for py := y0; py <= y1; py++ {
		dy := py - cy
		dy2 := dy * dy
		off := py * c.Width
		for px := x0; px <= x1; px++ {
			dx := px - cx
			if dx*dx+dy2 <= r2 {
				c.Pixels[off+px] = col
			}
		}
	}
}

// Render composites c onto dst starting at cell coordinate (x, y), clipped to dst.
func (c *HalfBlockCanvas) Render(dst *Buffer, x, y int) {
	if c == nil || dst == nil || c.CellW <= 0 || c.CellH <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	cxStart := max(0, -x)
	cyStart := max(0, -y)
	cxEnd := min(c.CellW, dst.Width-x)
	cyEnd := min(c.CellH, dst.Height-y)
	for cy := cyStart; cy < cyEnd; cy++ {
		dy := y + cy
		topRow := (cy * 2) * c.Width
		botRow := (cy*2 + 1) * c.Width
		for cx := cxStart; cx < cxEnd; cx++ {
			top := c.Pixels[topRow+cx]
			bot := c.Pixels[botRow+cx]
			if top == bot {
				dst.setCellWithWidth(x+cx, dy, ' ', 1, Style{Bg: top})
			} else {
				dst.setCellWithWidth(x+cx, dy, '▀', 1, Style{Fg: top, Bg: bot})
			}
		}
	}
}

// brailleBits maps sub-cell offset (dy in 0..3, dx in 0..1) to standard
// Unicode Braille dot bits (U+2800 | bits).
var brailleBits = [4][2]uint8{
	{0x01, 0x08}, // dots 1, 4
	{0x02, 0x10}, // dots 2, 5
	{0x04, 0x20}, // dots 3, 6
	{0x40, 0x80}, // dots 7, 8
}

// BrailleCanvas is a 2W × 4H sub-cell dot canvas rendered using Unicode Braille
// patterns (U+2800..U+28FF) with optional per-cell foreground colors.
type BrailleCanvas struct {
	CellW  int
	CellH  int
	Width  int
	Height int
	cells  []uint8
	colors []Color
}

// NewBrailleCanvas allocates a BrailleCanvas covering cellW × cellH terminal
// cells (2*cellW × 4*cellH dots).
func NewBrailleCanvas(cellW, cellH int) *BrailleCanvas {
	if cellW < 0 {
		cellW = 0
	}
	if cellH < 0 {
		cellH = 0
	}
	n := cellW * cellH
	return &BrailleCanvas{
		CellW:  cellW,
		CellH:  cellH,
		Width:  cellW * 2,
		Height: cellH * 4,
		cells:  make([]uint8, n),
		colors: make([]Color, n),
	}
}

// Resize resizes b to cellW × cellH cells, preserving overlapping top-left cells.
func (b *BrailleCanvas) Resize(cellW, cellH int) {
	if cellW < 0 {
		cellW = 0
	}
	if cellH < 0 {
		cellH = 0
	}
	if cellW == b.CellW && cellH == b.CellH {
		return
	}
	n := cellW * cellH
	nextCells := make([]uint8, n)
	nextColors := make([]Color, n)
	copyW := min(b.CellW, cellW)
	copyH := min(b.CellH, cellH)
	for cy := 0; cy < copyH; cy++ {
		copy(nextCells[cy*cellW:cy*cellW+copyW], b.cells[cy*b.CellW:cy*b.CellW+copyW])
		copy(nextColors[cy*cellW:cy*cellW+copyW], b.colors[cy*b.CellW:cy*b.CellW+copyW])
	}
	b.CellW = cellW
	b.CellH = cellH
	b.Width = cellW * 2
	b.Height = cellH * 4
	b.cells = nextCells
	b.colors = nextColors
}

// Clear clears all dots and per-cell colors without reallocating.
func (b *BrailleCanvas) Clear() {
	clear(b.cells)
	clear(b.colors)
}

// Set enables or disables the Braille dot at sub-cell coordinate (px, py).
func (b *BrailleCanvas) Set(px, py int, on bool) {
	if px < 0 || py < 0 || px >= b.Width || py >= b.Height {
		return
	}
	idx := (py/4)*b.CellW + (px / 2)
	bit := brailleBits[py&3][px&1]
	if on {
		b.cells[idx] |= bit
	} else {
		b.cells[idx] &^= bit
	}
}

// At reports whether the Braille dot at (px, py) is set.
func (b *BrailleCanvas) At(px, py int) bool {
	if px < 0 || py < 0 || px >= b.Width || py >= b.Height {
		return false
	}
	idx := (py/4)*b.CellW + (px / 2)
	return b.cells[idx]&brailleBits[py&3][px&1] != 0
}

// SetColor assigns foreground color c to the Braille cell containing (px, py).
// When c is set (not ColorNone), it also turns on the dot at (px, py).
func (b *BrailleCanvas) SetColor(px, py int, c Color) {
	if px < 0 || py < 0 || px >= b.Width || py >= b.Height {
		return
	}
	idx := (py/4)*b.CellW + (px / 2)
	b.colors[idx] = c
	if c.IsSet() {
		b.cells[idx] |= brailleBits[py&3][px&1]
	}
}

// DrawLine draws an integer Bresenham line of dots from (x0, y0) to (x1, y1).
func (b *BrailleCanvas) DrawLine(x0, y0, x1, y1 int) {
	bresenham(x0, y0, x1, y1, func(px, py int) {
		b.Set(px, py, true)
	})
}

// DrawCircle draws a 1-dot outline circle centered at (cx, cy) with radius r.
func (b *BrailleCanvas) DrawCircle(cx, cy, r int) {
	if r < 0 {
		return
	}
	if r == 0 {
		b.Set(cx, cy, true)
		return
	}
	x := r
	y := 0
	err := 1 - r
	for x >= y {
		b.Set(cx+x, cy+y, true)
		b.Set(cx+y, cy+x, true)
		b.Set(cx-y, cy+x, true)
		b.Set(cx-x, cy+y, true)
		b.Set(cx-x, cy-y, true)
		b.Set(cx-y, cy-x, true)
		b.Set(cx+y, cy-x, true)
		b.Set(cx+x, cy-y, true)
		y++
		if err < 0 {
			err += 2*y + 1
		} else {
			x--
			err += 2*(y-x) + 1
		}
	}
}

// DrawPolyline connects consecutive points in pts with Bresenham lines.
func (b *BrailleCanvas) DrawPolyline(pts [][2]int) {
	if len(pts) == 0 {
		return
	}
	if len(pts) == 1 {
		b.Set(pts[0][0], pts[0][1], true)
		return
	}
	for i := 1; i < len(pts); i++ {
		b.DrawLine(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1])
	}
}

// Render writes b onto dst at cell coordinate (x, y) using st (overriding Fg
// per cell whenever SetColor was applied).
func (b *BrailleCanvas) Render(dst *Buffer, x, y int, st Style) {
	if b == nil || dst == nil || b.CellW <= 0 || b.CellH <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	cxStart := max(0, -x)
	cyStart := max(0, -y)
	cxEnd := min(b.CellW, dst.Width-x)
	cyEnd := min(b.CellH, dst.Height-y)
	for cy := cyStart; cy < cyEnd; cy++ {
		dy := y + cy
		rowOff := cy * b.CellW
		for cx := cxStart; cx < cxEnd; cx++ {
			idx := rowOff + cx
			cellSt := st
			if col := b.colors[idx]; col.IsSet() {
				cellSt.Fg = col
			}
			r := rune(0x2800) | rune(b.cells[idx])
			dst.setCellWithWidth(x+cx, dy, r, 1, cellSt)
		}
	}
}

// quadRunes maps 4-bit quadrant masks (bit0=TL, bit1=TR, bit2=BL, bit3=BR)
// to the 16 Unicode block quadrant runes " ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█".
var quadRunes = [16]rune{
	' ', '▘', '▝', '▀',
	'▖', '▌', '▞', '▛',
	'▗', '▚', '▐', '▜',
	'▄', '▙', '▟', '█',
}

// QuadCanvas is a 2W × 2H quarter-block pixel canvas rendered via Unicode
// quadrant block elements.
type QuadCanvas struct {
	CellW  int
	CellH  int
	Width  int
	Height int
	cells  []uint8
}

// NewQuadCanvas allocates a QuadCanvas covering cellW × cellH terminal cells
// (2*cellW × 2*cellH sub-pixels).
func NewQuadCanvas(cellW, cellH int) *QuadCanvas {
	if cellW < 0 {
		cellW = 0
	}
	if cellH < 0 {
		cellH = 0
	}
	return &QuadCanvas{
		CellW:  cellW,
		CellH:  cellH,
		Width:  cellW * 2,
		Height: cellH * 2,
		cells:  make([]uint8, cellW*cellH),
	}
}

// Clear resets all quadrants without reallocating.
func (q *QuadCanvas) Clear() {
	clear(q.cells)
}

// Set turns the quadrant pixel at (px, py) on or off.
func (q *QuadCanvas) Set(px, py int, on bool) {
	if px < 0 || py < 0 || px >= q.Width || py >= q.Height {
		return
	}
	idx := (py/2)*q.CellW + (px / 2)
	bit := uint8(1) << ((py&1)*2 + (px & 1))
	if on {
		q.cells[idx] |= bit
	} else {
		q.cells[idx] &^= bit
	}
}

// At reports whether the quadrant pixel at (px, py) is set.
func (q *QuadCanvas) At(px, py int) bool {
	if px < 0 || py < 0 || px >= q.Width || py >= q.Height {
		return false
	}
	idx := (py/2)*q.CellW + (px / 2)
	bit := uint8(1) << ((py&1)*2 + (px & 1))
	return q.cells[idx]&bit != 0
}

// Render writes q onto dst at cell coordinate (x, y) using st.
func (q *QuadCanvas) Render(dst *Buffer, x, y int, st Style) {
	if q == nil || dst == nil || q.CellW <= 0 || q.CellH <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	cxStart := max(0, -x)
	cyStart := max(0, -y)
	cxEnd := min(q.CellW, dst.Width-x)
	cyEnd := min(q.CellH, dst.Height-y)
	for cy := cyStart; cy < cyEnd; cy++ {
		dy := y + cy
		rowOff := cy * q.CellW
		for cx := cxStart; cx < cxEnd; cx++ {
			r := quadRunes[q.cells[rowOff+cx]&0x0f]
			dst.setCellWithWidth(x+cx, dy, r, 1, st)
		}
	}
}

// PixelGrid is a flat row-major RGB pixel buffer for image resampling,
// dithering, and procedural graphics.
type PixelGrid struct {
	Width  int
	Height int
	Pixels []Color
}

// NewPixelGrid allocates a w × h PixelGrid. Negative dimensions clamp to 0.
func NewPixelGrid(w, h int) *PixelGrid {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return &PixelGrid{
		Width:  w,
		Height: h,
		Pixels: make([]Color, w*h),
	}
}

// Set writes col at (x, y). Out-of-bounds writes are ignored.
func (g *PixelGrid) Set(x, y int, col Color) {
	if g == nil || x < 0 || y < 0 || x >= g.Width || y >= g.Height {
		return
	}
	g.Pixels[y*g.Width+x] = col
}

// At returns the Color at (x, y), or ColorNone if out of bounds.
func (g *PixelGrid) At(x, y int) Color {
	if g == nil || x < 0 || y < 0 || x >= g.Width || y >= g.Height {
		return Color{}
	}
	return g.Pixels[y*g.Width+x]
}

// FromImage resamples img into a w × h PixelGrid using area averaging when
// downsampling and bilinear interpolation when upsampling.
func FromImage(img image.Image, w, h int) *PixelGrid {
	grid := NewPixelGrid(w, h)
	if img == nil || w <= 0 || h <= 0 {
		return grid
	}
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return grid
	}

	scaleX := float64(srcW) / float64(w)
	scaleY := float64(srcH) / float64(h)

	// Area averaging when downsampling on either axis; bilinear when upsampling.
	if scaleX >= 1.0 && scaleY >= 1.0 {
		for y := 0; y < h; y++ {
			sy0 := int(math.Floor(float64(y) * scaleY))
			sy1 := int(math.Ceil(float64(y+1) * scaleY))
			if sy1 <= sy0 {
				sy1 = sy0 + 1
			}
			if sy1 > srcH {
				sy1 = srcH
			}
			rowOff := y * w
			for x := 0; x < w; x++ {
				sx0 := int(math.Floor(float64(x) * scaleX))
				sx1 := int(math.Ceil(float64(x+1) * scaleX))
				if sx1 <= sx0 {
					sx1 = sx0 + 1
				}
				if sx1 > srcW {
					sx1 = srcW
				}
				var sumR, sumG, sumB uint64
				var count uint64
				for sy := sy0; sy < sy1; sy++ {
					for sx := sx0; sx < sx1; sx++ {
						r, g, b := sampleImageRGB(img, bounds.Min.X+sx, bounds.Min.Y+sy)
						sumR += uint64(r)
						sumG += uint64(g)
						sumB += uint64(b)
						count++
					}
				}
				if count > 0 {
					grid.Pixels[rowOff+x] = RGB(
						uint8((sumR+count/2)/count),
						uint8((sumG+count/2)/count),
						uint8((sumB+count/2)/count),
					)
				}
			}
		}
		return grid
	}

	// Bilinear resampling for upscaling or mixed aspect scaling.
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*scaleY - 0.5
		if fy < 0 {
			fy = 0
		}
		y0 := int(math.Floor(fy))
		y1 := min(y0+1, srcH-1)
		wy := fy - float64(y0)
		if y0 >= srcH-1 {
			y0 = srcH - 1
			y1 = srcH - 1
			wy = 0
		}
		rowOff := y * w
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*scaleX - 0.5
			if fx < 0 {
				fx = 0
			}
			x0 := int(math.Floor(fx))
			x1 := min(x0+1, srcW-1)
			wx := fx - float64(x0)
			if x0 >= srcW-1 {
				x0 = srcW - 1
				x1 = srcW - 1
				wx = 0
			}
			r00, g00, b00 := sampleImageRGB(img, bounds.Min.X+x0, bounds.Min.Y+y0)
			r10, g10, b10 := sampleImageRGB(img, bounds.Min.X+x1, bounds.Min.Y+y0)
			r01, g01, b01 := sampleImageRGB(img, bounds.Min.X+x0, bounds.Min.Y+y1)
			r11, g11, b11 := sampleImageRGB(img, bounds.Min.X+x1, bounds.Min.Y+y1)

			r := bilerp(r00, r10, r01, r11, wx, wy)
			g := bilerp(g00, g10, g01, g11, wx, wy)
			b := bilerp(b00, b10, b01, b11, wx, wy)
			grid.Pixels[rowOff+x] = RGB(r, g, b)
		}
	}
	return grid
}

func sampleImageRGB(img image.Image, x, y int) (uint8, uint8, uint8) {
	r, g, b, _ := img.At(x, y).RGBA()
	// RGBA returns alpha-premultiplied 16-bit channels (composited over black).
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}

func bilerp(c00, c10, c01, c11 uint8, wx, wy float64) uint8 {
	top := float64(c00)*(1-wx) + float64(c10)*wx
	bot := float64(c01)*(1-wx) + float64(c11)*wx
	v := top*(1-wy) + bot*wy
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func bresenham(x0, y0, x1, y1 int, plot func(x, y int)) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	for {
		plot(x0, y0)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}
