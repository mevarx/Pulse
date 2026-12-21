package gfx

// Layer represents a positioned surface in a Z-ordered composition stack.
type Layer struct {
	Buf         *Buffer
	X, Y        int
	Z           int
	DimBackdrop bool
	// Glass optionally renders a Liquid Glass / Acrylic surface, shadow, and
	// optical border underneath Buf before blitting non-transparent cells.
	// When nil, Buf is blitted opaquely (default behavior).
	Glass *GlassOpts
}

// Compositor composites multiple Z-ordered Layers onto a destination Buffer.
// The zero value is ready for use and reuses internal storage across frames.
type Compositor struct {
	layers []Layer
	sorted []Layer
}

// NewCompositor creates an empty Compositor.
func NewCompositor() *Compositor {
	return &Compositor{}
}

// Reset removes all layers while retaining backing slice capacity.
func (c *Compositor) Reset() {
	clear(c.layers)
	c.layers = c.layers[:0]
}

// Add appends a layer to the compositor.
func (c *Compositor) Add(layer Layer) {
	c.layers = append(c.layers, layer)
}

// Compose stably sorts layers by Z ascending, dims the target buffer whenever
// a layer sets DimBackdrop, applies optional Glass materiality (shadow, surface
// frost/tint, and Tahoe optical border), and blits each clipped layer onto dst.
func (c *Compositor) Compose(dst *Buffer) {
	if dst == nil || dst.Width <= 0 || dst.Height <= 0 || len(c.layers) == 0 {
		return
	}

	c.sorted = append(c.sorted[:0], c.layers...)
	// Stable in-place insertion sort: zero allocations and O(n) for nearly sorted stacks.
	for i := 1; i < len(c.sorted); i++ {
		cur := c.sorted[i]
		j := i - 1
		for j >= 0 && c.sorted[j].Z > cur.Z {
			c.sorted[j+1] = c.sorted[j]
			j--
		}
		c.sorted[j+1] = cur
	}

	for _, layer := range c.sorted {
		if layer.DimBackdrop {
			dst.DimRect(0, 0, dst.Width, dst.Height)
		}
		if layer.Glass != nil {
			if layer.Buf == nil || layer.Buf.Width <= 0 || layer.Buf.Height <= 0 {
				continue
			}
			opts := *layer.Glass
			if opts.Shadow {
				ApplyShadow(dst, layer.X, layer.Y, layer.Buf.Width, layer.Buf.Height, opts.ShadowStrength)
			}
			ApplyGlassRect(dst, layer.X, layer.Y, layer.Buf.Width, layer.Buf.Height, opts)
			DrawGlassBorder(dst, layer.X, layer.Y, layer.Buf.Width, layer.Buf.Height, opts)
			blitOverGlass(dst, layer.Buf, layer.X, layer.Y)
			continue
		}
		blitClipped(dst, layer.Buf, layer.X, layer.Y)
	}
}

func blitClipped(dst, src *Buffer, offsetX, offsetY int) {
	if src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
	srcStartX := max(0, -offsetX)
	srcStartY := max(0, -offsetY)
	srcEndX := min(src.Width, dst.Width-offsetX)
	srcEndY := min(src.Height, dst.Height-offsetY)
	if srcStartX >= srcEndX || srcStartY >= srcEndY {
		return
	}

	for sy := srcStartY; sy < srcEndY; sy++ {
		dy := offsetY + sy
		srcRow := sy * src.Width
		for sx := srcStartX; sx < srcEndX; sx++ {
			dx := offsetX + sx
			cell := src.Cells[srcRow+sx]
			if cell.Width == 0 {
				// If the leading half was clipped off the left edge of dst,
				// clear the visible right half cleanly rather than leaving stale backdrop.
				if sx == srcStartX {
					dst.setCellWithWidth(dx, dy, ' ', 1, cell.Style)
				}
				continue
			}
			r := cell.Rune
			w := cell.Width
			if r == 0 {
				r = ' '
				w = 1
			}
			if w == 2 && dx+1 >= dst.Width {
				dst.setCellWithWidth(dx, dy, ' ', 1, cell.Style)
				continue
			}
			dst.setCellWithWidth(dx, dy, r, w, cell.Style)
		}
	}
}

// blitOverGlass composites src onto dst while treating empty cells (Rune == 0)
// and unstyled blank spaces (Rune == ' ' && Style.IsZero()) as transparent so
// the glass surface and border rendered into dst shine through. Spaces inside
// styled text (e.g., Fg or Attrs set with Bg == ColorNone) overwrite underlying
// backdrop/border runes cleanly while inheriting the frosted glass Bg from dst.
func blitOverGlass(dst, src *Buffer, offsetX, offsetY int) {
	if src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
	srcStartX := max(0, -offsetX)
	srcStartY := max(0, -offsetY)
	srcEndX := min(src.Width, dst.Width-offsetX)
	srcEndY := min(src.Height, dst.Height-offsetY)
	if srcStartX >= srcEndX || srcStartY >= srcEndY {
		return
	}

	for sy := srcStartY; sy < srcEndY; sy++ {
		dy := offsetY + sy
		srcRow := sy * src.Width
		dstRow := dy * dst.Width
		for sx := srcStartX; sx < srcEndX; sx++ {
			dx := offsetX + sx
			cell := src.Cells[srcRow+sx]
			if cell.Width == 0 {
				if sx == srcStartX {
					st := cell.Style
					if st.Bg.Kind == ColorNone {
						st.Bg = dst.Cells[dstRow+dx].Style.Bg
					}
					dst.setCellWithWidth(dx, dy, ' ', 1, st)
				}
				continue
			}
			// Transparent cell: leave underlying frosted glass surface/border intact.
			if cell.Rune == 0 || (cell.Rune == ' ' && cell.Style.IsZero()) {
				continue
			}

			st := cell.Style
			if st.Bg.Kind == ColorNone {
				st.Bg = dst.Cells[dstRow+dx].Style.Bg
			}
			w := cell.Width
			if w == 0 {
				w = 1
			}
			if w == 2 && dx+1 >= dst.Width {
				dst.setCellWithWidth(dx, dy, ' ', 1, st)
				continue
			}
			dst.setCellWithWidth(dx, dy, cell.Rune, w, st)
		}
	}
}

// CenterRect computes the centered top-left coordinates and clamped dimensions
// for placing a modal of size (modalW, modalH) inside (canvasW, canvasH).
// Oversized modals clamp cleanly to the canvas size with origin (0, 0).
func CenterRect(canvasW, canvasH, modalW, modalH int) (x, y, clampedW, clampedH int) {
	if canvasW < 0 {
		canvasW = 0
	}
	if canvasH < 0 {
		canvasH = 0
	}
	if modalW < 0 {
		modalW = 0
	}
	if modalH < 0 {
		modalH = 0
	}
	clampedW = min(modalW, canvasW)
	clampedH = min(modalH, canvasH)
	x = (canvasW - clampedW) / 2
	y = (canvasH - clampedH) / 2
	return x, y, clampedW, clampedH
}
