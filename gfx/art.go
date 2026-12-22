package gfx

import (
	"math"
	"unicode"
)

// bannerGlyph stores a 5-row 1-bit geometric block glyph (LSB = rightmost column
// or MSB = leftmost column via bit (width-1-col)).
type bannerGlyph struct {
	w    uint8
	rows [5]uint8
}

// bannerFont is a crisp 5-row geometric block font covering A-Z, 0-9, and
// common punctuation (- . / : ! ? space).
var bannerFont = map[rune]bannerGlyph{
	' ':  {w: 3, rows: [5]uint8{0, 0, 0, 0, 0}},
	'A':  {w: 5, rows: [5]uint8{0b01110, 0b10001, 0b11111, 0b10001, 0b10001}},
	'B':  {w: 5, rows: [5]uint8{0b11110, 0b10001, 0b11110, 0b10001, 0b11110}},
	'C':  {w: 5, rows: [5]uint8{0b01111, 0b10000, 0b10000, 0b10000, 0b01111}},
	'D':  {w: 5, rows: [5]uint8{0b11110, 0b10001, 0b10001, 0b10001, 0b11110}},
	'E':  {w: 5, rows: [5]uint8{0b11111, 0b10000, 0b11110, 0b10000, 0b11111}},
	'F':  {w: 5, rows: [5]uint8{0b11111, 0b10000, 0b11110, 0b10000, 0b10000}},
	'G':  {w: 5, rows: [5]uint8{0b01111, 0b10000, 0b10111, 0b10001, 0b01111}},
	'H':  {w: 5, rows: [5]uint8{0b10001, 0b10001, 0b11111, 0b10001, 0b10001}},
	'I':  {w: 3, rows: [5]uint8{0b111, 0b010, 0b010, 0b010, 0b111}},
	'J':  {w: 5, rows: [5]uint8{0b00111, 0b00010, 0b00010, 0b10010, 0b01100}},
	'K':  {w: 5, rows: [5]uint8{0b10001, 0b10010, 0b11100, 0b10010, 0b10001}},
	'L':  {w: 5, rows: [5]uint8{0b10000, 0b10000, 0b10000, 0b10000, 0b11111}},
	'M':  {w: 5, rows: [5]uint8{0b10001, 0b11011, 0b10101, 0b10001, 0b10001}},
	'N':  {w: 5, rows: [5]uint8{0b10001, 0b11001, 0b10101, 0b10011, 0b10001}},
	'O':  {w: 5, rows: [5]uint8{0b01110, 0b10001, 0b10001, 0b10001, 0b01110}},
	'P':  {w: 5, rows: [5]uint8{0b11110, 0b10001, 0b11110, 0b10000, 0b10000}},
	'Q':  {w: 5, rows: [5]uint8{0b01110, 0b10001, 0b10001, 0b10101, 0b01111}},
	'R':  {w: 5, rows: [5]uint8{0b11110, 0b10001, 0b11110, 0b10010, 0b10001}},
	'S':  {w: 5, rows: [5]uint8{0b01111, 0b10000, 0b01110, 0b00001, 0b11110}},
	'T':  {w: 5, rows: [5]uint8{0b11111, 0b00100, 0b00100, 0b00100, 0b00100}},
	'U':  {w: 5, rows: [5]uint8{0b10001, 0b10001, 0b10001, 0b10001, 0b01110}},
	'V':  {w: 5, rows: [5]uint8{0b10001, 0b10001, 0b10001, 0b01010, 0b00100}},
	'W':  {w: 5, rows: [5]uint8{0b10001, 0b10001, 0b10101, 0b11011, 0b10001}},
	'X':  {w: 5, rows: [5]uint8{0b10001, 0b01010, 0b00100, 0b01010, 0b10001}},
	'Y':  {w: 5, rows: [5]uint8{0b10001, 0b01010, 0b00100, 0b00100, 0b00100}},
	'Z':  {w: 5, rows: [5]uint8{0b11111, 0b00010, 0b00100, 0b01000, 0b11111}},
	'0':  {w: 5, rows: [5]uint8{0b01110, 0b10011, 0b10101, 0b11001, 0b01110}},
	'1':  {w: 3, rows: [5]uint8{0b010, 0b110, 0b010, 0b010, 0b111}},
	'2':  {w: 5, rows: [5]uint8{0b11110, 0b00001, 0b01110, 0b10000, 0b11111}},
	'3':  {w: 5, rows: [5]uint8{0b11110, 0b00001, 0b01110, 0b00001, 0b11110}},
	'4':  {w: 5, rows: [5]uint8{0b10010, 0b10010, 0b11111, 0b00010, 0b00010}},
	'5':  {w: 5, rows: [5]uint8{0b11111, 0b10000, 0b11110, 0b00001, 0b11110}},
	'6':  {w: 5, rows: [5]uint8{0b01111, 0b10000, 0b11110, 0b10001, 0b01110}},
	'7':  {w: 5, rows: [5]uint8{0b11111, 0b00001, 0b00010, 0b00100, 0b00100}},
	'8':  {w: 5, rows: [5]uint8{0b01110, 0b10001, 0b01110, 0b10001, 0b01110}},
	'9':  {w: 5, rows: [5]uint8{0b01110, 0b10001, 0b01111, 0b00001, 0b11110}},
	'-':  {w: 4, rows: [5]uint8{0b0000, 0b0000, 0b1111, 0b0000, 0b0000}},
	'.':  {w: 2, rows: [5]uint8{0b00, 0b00, 0b00, 0b11, 0b11}},
	'/':  {w: 5, rows: [5]uint8{0b00001, 0b00010, 0b00100, 0b01000, 0b10000}},
	':':  {w: 2, rows: [5]uint8{0b00, 0b11, 0b00, 0b11, 0b00}},
	'!':  {w: 2, rows: [5]uint8{0b11, 0b11, 0b11, 0b00, 0b11}},
	'?':  {w: 5, rows: [5]uint8{0b01110, 0b10001, 0b00110, 0b00000, 0b00100}},
	'_':  {w: 4, rows: [5]uint8{0b0000, 0b0000, 0b0000, 0b0000, 0b1111}},
	'+':  {w: 5, rows: [5]uint8{0b00000, 0b00100, 0b01110, 0b00100, 0b00000}},
	'=':  {w: 4, rows: [5]uint8{0b0000, 0b1111, 0b0000, 0b1111, 0b0000}},
	'(':  {w: 3, rows: [5]uint8{0b010, 0b100, 0b100, 0b100, 0b010}},
	')':  {w: 3, rows: [5]uint8{0b010, 0b001, 0b001, 0b001, 0b010}},
	'[':  {w: 3, rows: [5]uint8{0b110, 0b100, 0b100, 0b100, 0b110}},
	']':  {w: 3, rows: [5]uint8{0b011, 0b001, 0b001, 0b001, 0b011}},
	'*':  {w: 5, rows: [5]uint8{0b10101, 0b01110, 0b11111, 0b01110, 0b10101}},
	'#':  {w: 5, rows: [5]uint8{0b01010, 0b11111, 0b01010, 0b11111, 0b01010}},
	',':  {w: 2, rows: [5]uint8{0b00, 0b00, 0b00, 0b01, 0b10}},
	';':  {w: 2, rows: [5]uint8{0b00, 0b01, 0b00, 0b01, 0b10}},
	'\'': {w: 2, rows: [5]uint8{0b10, 0b10, 0b00, 0b00, 0b00}},
	'"':  {w: 3, rows: [5]uint8{0b101, 0b101, 0b000, 0b000, 0b000}},
	'<':  {w: 4, rows: [5]uint8{0b0010, 0b0100, 0b1000, 0b0100, 0b0010}},
	'>':  {w: 4, rows: [5]uint8{0b0100, 0b0010, 0b0001, 0b0010, 0b0100}},
	'\\': {w: 5, rows: [5]uint8{0b10000, 0b01000, 0b00100, 0b00010, 0b00001}},
	'|':  {w: 2, rows: [5]uint8{0b10, 0b10, 0b10, 0b10, 0b10}},
	'~':  {w: 5, rows: [5]uint8{0b00000, 0b01001, 0b10110, 0b00000, 0b00000}},
}

func lookupBannerGlyph(r rune) bannerGlyph {
	r = unicode.ToUpper(r)
	if g, ok := bannerFont[r]; ok {
		return g
	}
	return bannerFont[' ']
}

// BannerWidth returns the total display column width of text rendered in
// Pulse's built-in 5-row geometric block font.
func BannerWidth(text string) int {
	total := 0
	first := true
	for _, r := range text {
		g := lookupBannerGlyph(r)
		if !first {
			total++ // 1-column inter-glyph spacing
		}
		total += int(g.w)
		first = false
	}
	return total
}

// RenderBanner renders text in Pulse's built-in 5-row geometric block font onto
// dst at (x, y) with optional horizontal CIELAB gradient stops. It returns the
// banner's (width, height) in cells.
func RenderBanner(dst *Buffer, x, y int, text string, fg, bg Color, gradient []Color) (w, h int) {
	totalW := BannerWidth(text)
	if totalW == 0 {
		return 0, 0
	}
	const bannerH = 5
	if dst == nil || dst.Width <= 0 || dst.Height <= 0 {
		return totalW, bannerH
	}

	var grad []Color
	if len(gradient) >= 2 {
		grad = Blend1D(totalW, gradient...)
	} else if len(gradient) == 1 {
		fg = gradient[0]
	}

	curX := 0
	first := true
	for _, r := range text {
		g := lookupBannerGlyph(r)
		if !first {
			if bg.IsSet() {
				for row := 0; row < bannerH; row++ {
					dst.Set(x+curX, y+row, ' ', Style{Bg: bg})
				}
			}
			curX++
		}
		first = false

		gw := int(g.w)
		for row := 0; row < bannerH; row++ {
			bits := g.rows[row]
			dy := y + row
			if dy < 0 || dy >= dst.Height {
				continue
			}
			for col := 0; col < gw; col++ {
				dx := x + curX + col
				if dx < 0 || dx >= dst.Width {
					continue
				}
				on := bits&(1<<uint(gw-1-col)) != 0
				cellBg := bg
				if !cellBg.IsSet() {
					cellBg = dst.At(dx, dy).Style.Bg
				}
				if on {
					colFg := fg
					if len(grad) > curX+col {
						colFg = grad[curX+col]
					}
					dst.setCellWithWidth(dx, dy, '█', 1, Style{Fg: colFg, Bg: cellBg})
				} else if bg.IsSet() {
					dst.setCellWithWidth(dx, dy, ' ', 1, Style{Bg: bg})
				}
			}
		}
		curX += gw
	}
	return totalW, bannerH
}

// DrawPlasma renders a procedural animated plasma/aurora field into rectangle
// (x, y, w, h) of dst using dithered half-blocks. Ordered modes run with 0 allocs.
func DrawPlasma(dst *Buffer, x, y, w, h int, phase float64, stops []Color, mode DitherMode) {
	DrawPlasmaMode(dst, x, y, w, h, phase, stops, mode, ArtModeHalfBlock, true)
}

// DrawPlasmaMode renders a domain-warped procedural plasma/aurora field into
// rectangle (x, y, w, h) of dst using renderMode (HalfBlock, Braille, ASCII,
// EdgeASCII, or Blocks) and optional linear-light error diffusion.
func DrawPlasmaMode(dst *Buffer, x, y, w, h int, phase float64, stops []Color, mode DitherMode, renderMode ArtRenderMode, linear bool) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	var defaultStops = [5]Color{
		RGB(12, 16, 36),
		RGB(36, 68, 138),
		RGB(64, 148, 224),
		RGB(138, 102, 228),
		RGB(86, 222, 198),
	}
	pal := stops
	if len(pal) < 2 {
		pal = defaultStops[:]
	}

	// Precompute a 64-entry perceptual LUT on the stack for zero-alloc evaluation.
	const lutN = 64
	var lut [lutN]Color
	segs := len(pal) - 1
	for i := 0; i < lutN; i++ {
		pos := float64(i) * float64(segs) / float64(lutN-1)
		seg := int(pos)
		if seg >= segs {
			lut[i] = pal[segs]
		} else {
			lut[i] = LerpLAB(pal[seg], pal[seg+1], pos-float64(seg))
		}
	}

	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(dst.Width, x+w)
	y1 := min(dst.Height, y+h)
	if x0 >= x1 || y0 >= y1 {
		return
	}

	// Route non-half-block modes through high-detail Sextant / Dual-Braille / ASCII / Blocks pipeline.
	frame := uint64(math.Round(math.Abs(phase) * 14.0))
	if renderMode == ArtModeASCII || renderMode == ArtModeEdgeASCII || renderMode == ArtModeBlocks || renderMode == ArtModeBraille || renderMode == ArtModeSextant {
		pw, ph := w, h
		switch renderMode {
		case ArtModeBraille:
			pw, ph = w*2, h*4
		case ArtModeSextant:
			pw, ph = w*2, h*3
		case ArtModeASCII, ArtModeEdgeASCII:
			pw, ph = w*4, h*8
		}
		grid := NewPixelGrid(pw, ph)
		lumBuf := make([]float32, pw*ph)
		invW := 1.0 / float64(max(1, pw))
		invH := 1.0 / float64(max(1, ph))
		for py := 0; py < ph; py++ {
			ny := float64(py) * invH
			off := py * pw
			for px := 0; px < pw; px++ {
				nx := float64(px) * invW
				v := plasmaSample(nx, ny, phase)
				lumBuf[off+px] = float32(v)
				lutIdx := max(0, min(lutN-1, int(v*float64(lutN-1)+0.5)))
				grid.Pixels[off+px] = lut[lutIdx]
			}
		}
		if renderMode == ArtModeASCII || renderMode == ArtModeEdgeASCII {
			opts := DefaultShapeASCIIOpts()
			opts.Charset = ShapeCharsetPro
			opts.ColorMode = ShapeTrueColor
			opts.BgColor = pal[0]
			opts.Dither = mode
			opts.Frame = frame
			opts.InternalContrast = 1.9
			opts.ExternalContrast = 2.0
			renderSupersampledShapeASCII(dst, x, y, w, h, grid, 4, 8, normalizeShapeOpts(opts))
			return
		}
		renderArtGridRampAnim(dst, x, y, w, h, grid, lumBuf, pal, mode, renderMode, linear, RampASCIIDetailed, 0.22, frame)
		return
	}

	invW := 1.0 / float64(max(1, w))
	invH := 1.0 / float64(max(1, h*2))

	if mode.IsErrorDiffusion() {
		grid := NewPixelGrid(w, h*2)
		for py := 0; py < h*2; py++ {
			ny := float64(py) * invH
			rowOff := py * w
			for px := 0; px < w; px++ {
				nx := float64(px) * invW
				v := plasmaSample(nx, ny, phase)
				lutIdx := max(0, min(lutN-1, int(v*float64(lutN-1)+0.5)))
				grid.Pixels[rowOff+px] = lut[lutIdx]
			}
		}
		ditherGridIntoSpace(grid, grid, pal, mode, linear)
		hc := &HalfBlockCanvas{CellW: w, CellH: h, Width: w, Height: h * 2, Pixels: grid.Pixels}
		hc.Render(dst, x, y)
		return
	}

	// Ordered / un-dithered fast path: 0 B/op, 0 allocs/op, temporally animated!
	stopCount := float64(len(pal) - 1)
	useRefined := mode == DitherBlueNoise || mode == DitherIGN
	refinedCount := float64(lutN - 1)
	for row := y0; row < y1; row++ {
		pyTop := (row - y) * 2
		pyBot := pyTop + 1
		nyTop := float64(pyTop) * invH
		nyBot := float64(pyBot) * invH
		for col := x0; col < x1; col++ {
			px := col - x
			nx := float64(px) * invW
			vTop := plasmaSample(nx, nyTop, phase)
			vBot := plasmaSample(nx, nyBot, phase)

			var cTop, cBot Color
			if mode == DitherNone {
				cTop = lut[max(0, min(lutN-1, int(vTop*refinedCount+0.5)))]
				cBot = lut[max(0, min(lutN-1, int(vBot*refinedCount+0.5)))]
			} else if useRefined {
				const bands = 23.0
				thTop := OrderedThresholdAnimated(px, pyTop, frame, mode) - 0.5
				thBot := OrderedThresholdAnimated(px, pyBot, frame, mode) - 0.5
				bTop := clamp01(math.Floor(vTop*bands+0.5+thTop) / bands)
				bBot := clamp01(math.Floor(vBot*bands+0.5+thBot) / bands)
				cTop = lut[max(0, min(lutN-1, int(bTop*refinedCount+0.5)))]
				cBot = lut[max(0, min(lutN-1, int(bBot*refinedCount+0.5)))]
			} else {
				iTop := max(0, min(len(pal)-1, int(math.Floor(vTop*stopCount+OrderedThresholdAnimated(px, pyTop, frame, mode)))))
				iBot := max(0, min(len(pal)-1, int(math.Floor(vBot*stopCount+OrderedThresholdAnimated(px, pyBot, frame, mode)))))
				cTop = pal[iTop]
				cBot = pal[iBot]
			}

			if cTop == cBot {
				dst.setCellWithWidth(col, row, ' ', 1, Style{Bg: cTop})
			} else {
				dst.setCellWithWidth(col, row, '▀', 1, Style{Fg: cTop, Bg: cBot})
			}
		}
	}
}

func plasmaSample(nx, ny, phase float64) float64 {
	// Two-octave domain warping yields silky, fine aurora filaments and crisp
	// high-frequency internal detail instead of giant flat color blobs.
	wx := nx + 0.09*math.Sin(ny*6.4+phase*0.55) + 0.035*math.Cos(ny*15.0-phase*0.85)
	wy := ny + 0.09*math.Cos(nx*5.8-phase*0.45) + 0.035*math.Sin(nx*14.0+phase*0.72)
	dx := wx - 0.5
	dy := wy - 0.5
	s1 := math.Sin(wx*7.5 + phase*0.9)
	s2 := math.Sin(wy*6.2 - phase*0.72)
	s3 := math.Sin((wx+wy)*5.4 + phase*0.52)
	s4 := math.Sin(math.Hypot(dx, dy)*13.5 - phase*1.15)
	// Crisp filament ridge harmonic.
	s5 := 0.55 * math.Sin((wx*11.0-wy*9.0)+math.Cos(ny*8.0+phase*0.6)+phase*0.7)
	raw := 0.5 + 0.125*(s1+s2+s3+s4+s5)
	// Soft vignette keeps extreme edges harmonized with the base surface.
	r2 := (nx-0.5)*(nx-0.5) + (ny-0.5)*(ny-0.5)
	vig := 1.0 - 0.20*clamp01(r2*1.8)
	return clamp01(raw * vig)
}

// DrawContour renders animated topographic elevation contour lines into
// rectangle (x, y, w, h) of dst using a high-resolution BrailleCanvas.
func DrawContour(dst *Buffer, x, y, w, h int, phase float64, st Style) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	bc := NewBrailleCanvas(w, h)
	bw, bh := bc.Width, bc.Height
	invW := 1.0 / float64(max(1, bw))
	invH := 1.0 / float64(max(1, bh))
	const levels = 7.0

	prevRow := make([]int, bw)
	for py := 0; py < bh; py++ {
		ny := float64(py) * invH
		prevCol := 0
		for px := 0; px < bw; px++ {
			nx := float64(px) * invW
			elev := contourElevation(nx, ny, phase)
			band := int(math.Floor(elev * levels))
			if px > 0 && band != prevCol {
				bc.Set(px, py, true)
			} else if py > 0 && band != prevRow[px] {
				bc.Set(px, py, true)
			}
			prevCol = band
			prevRow[px] = band
		}
	}
	bc.Render(dst, x, y, st)
}

func contourElevation(nx, ny, phase float64) float64 {
	dx1, dy1 := nx-0.32, ny-0.42
	dx2, dy2 := nx-0.70, ny-0.58
	hill1 := math.Exp(-9.5 * (dx1*dx1 + dy1*dy1))
	hill2 := 0.85 * math.Exp(-11.0*(dx2*dx2+dy2*dy2))
	ridge := 0.22 * math.Sin(nx*5.0+phase) * math.Cos(ny*4.0-phase*0.7)
	return clamp01(0.15 + 0.55*hill1 + 0.45*hill2 + ridge)
}

// DrawWave renders a smooth multi-harmonic Braille wave with a horizontal
// CIELAB gradient from `from` to `to` across rectangle (x, y, w, h) of dst.
func DrawWave(dst *Buffer, x, y, w, h int, phase float64, from, to Color) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	bc := NewBrailleCanvas(w, h)
	bw, bh := bc.Width, bc.Height
	if bw <= 0 || bh <= 0 {
		return
	}

	midY := float64(bh-1) * 0.5
	amp1 := float64(bh) * 0.30
	amp2 := float64(bh) * 0.14
	invW := 1.0 / float64(max(1, bw-1))

	prevY1, prevY2 := 0, 0
	for px := 0; px < bw; px++ {
		t := float64(px) * invW
		col := LerpLAB(from, to, t)

		y1 := int(math.Round(midY + amp1*math.Sin(t*2.0*math.Pi*1.5+phase) + amp2*math.Sin(t*2.0*math.Pi*3.0-phase*1.3)))
		y2 := int(math.Round(midY + amp1*0.65*math.Cos(t*2.0*math.Pi*2.0-phase*0.85)))
		y1 = max(0, min(bh-1, y1))
		y2 = max(0, min(bh-1, y2))

		if px == 0 {
			bc.SetColor(px, y1, col)
			bc.SetColor(px, y2, col)
		} else {
			bresenham(px-1, prevY1, px, y1, func(dx, dy int) {
				bc.SetColor(dx, dy, col)
			})
			bresenham(px-1, prevY2, px, y2, func(dx, dy int) {
				bc.SetColor(dx, dy, col)
			})
		}
		prevY1, prevY2 = y1, y2
	}

	bc.Render(dst, x, y, Style{Fg: from})
}

// DrawShadedSphere renders a rotating 3D Lambertian-lit sphere into rectangle
// (x, y, w, h) of dst using dithered half-blocks, showcasing ordered vs.
// error-diffusion shading across palette.
func DrawShadedSphere(dst *Buffer, x, y, w, h int, phase float64, palette []Color, mode DitherMode) {
	DrawShadedSphereMode(dst, x, y, w, h, phase, palette, mode, ArtModeHalfBlock, true)
}

// DrawShadedSphereMode renders a rotating 3D Lambertian + Blinn-Phong sphere
// with Fresnel rim glow into (x, y, w, h) of dst using renderMode and optional
// linear-light error diffusion.
func DrawShadedSphereMode(dst *Buffer, x, y, w, h int, phase float64, palette []Color, mode DitherMode, renderMode ArtRenderMode, linear bool) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	var defaultPal = [5]Color{
		RGB(12, 16, 28),
		RGB(44, 62, 102),
		RGB(102, 148, 212),
		RGB(186, 214, 248),
		RGB(246, 250, 255),
	}
	pal := palette
	if len(pal) == 0 {
		pal = defaultPal[:]
	}

	pw, ph := w, h*2
	switch renderMode {
	case ArtModeASCII, ArtModeEdgeASCII:
		pw, ph = w*4, h*8
	case ArtModeBlocks:
		pw, ph = w, h
	case ArtModeSextant:
		pw, ph = w*2, h*3
	case ArtModeBraille:
		pw, ph = w*2, h*4
	}
	grid := NewPixelGrid(pw, ph)
	lumBuf := make([]float32, pw*ph)

	cx := float64(pw-1) * 0.5
	cy := float64(ph-1) * 0.5
	radiusX := float64(pw) * 0.44
	radiusY := float64(ph) * 0.44
	if renderMode == ArtModeBlocks {
		radiusY = math.Min(float64(ph)*0.45, float64(pw)*0.225)
		radiusX = radiusY * 2.0
	} else if renderMode == ArtModeSextant {
		radiusY = math.Min(float64(ph)*0.44, float64(pw)*0.33)
		radiusX = radiusY * (4.0 / 3.0)
	} else {
		r := math.Min(float64(pw), float64(ph)) * 0.44
		radiusX, radiusY = r, r
	}
	if radiusX < 1 {
		radiusX = 1
	}
	if radiusY < 1 {
		radiusY = 1
	}

	// Orbiting directional light vector normalized on the upper hemisphere.
	lx := math.Cos(phase) * 0.72
	ly := -0.44
	lz := math.Sqrt(max(0.01, 1.0-lx*lx-ly*ly))

	bgCol := pal[0]
	hiCol := pal[len(pal)-1]
	midCol := pal[len(pal)/2]

	for py := 0; py < ph; py++ {
		ny := (float64(py) - cy) / radiusY
		off := py * pw
		for px := 0; px < pw; px++ {
			nx := (float64(px) - cx) / radiusX
			r2 := nx*nx + ny*ny
			if r2 > 1.0 {
				// Subtle atmospheric halo just outside the sphere rim.
				halo := math.Exp(-(r2-1.0)*7.5) * 0.14
				if halo > 0.015 {
					grid.Pixels[off+px] = LerpLAB(bgCol, midCol, halo)
					lumBuf[off+px] = float32(halo)
				} else {
					grid.Pixels[off+px] = bgCol
				}
				continue
			}
			nz := math.Sqrt(1.0 - r2)
			// Lambertian diffuse + Blinn-Phong specular + Fresnel rim + subtle floor bounce.
			ndotl := max(0.0, nx*lx+ny*ly+nz*lz)
			hx, hy, hz := lx, ly, lz+1.0
			hLen := math.Sqrt(hx*hx + hy*hy + hz*hz)
			ndoth := max(0.0, (nx*hx+ny*hy+nz*hz)/hLen)
			spec := math.Pow(ndoth, 20.0) * 0.42
			rim := math.Pow(1.0-nz, 3.2) * 0.30
			bounce := max(0.0, ny) * 0.12
			shade := clamp01(0.07 + 0.76*ndotl + spec + rim + bounce)

			lumBuf[off+px] = float32(shade)
			if shade < 0.5 {
				grid.Pixels[off+px] = LerpLAB(bgCol, midCol, shade*2.0)
			} else {
				grid.Pixels[off+px] = LerpLAB(midCol, hiCol, (shade-0.5)*2.0)
			}
		}
	}

	frame := uint64(math.Round(math.Abs(phase) * 14.0))
	if renderMode == ArtModeASCII || renderMode == ArtModeEdgeASCII {
		opts := DefaultShapeASCIIOpts()
		opts.Charset = ShapeCharsetPro
		opts.ColorMode = ShapeTrueColor
		if bgCol.RelativeLuminance() > 0.45 {
			opts.ColorMode = ShapeMono
			opts.FgColor = hiCol
		}
		opts.BgColor = bgCol
		opts.Dither = mode
		opts.Frame = frame
		renderSupersampledShapeASCII(dst, x, y, w, h, grid, 4, 8, normalizeShapeOpts(opts))
		return
	}
	renderArtGridRampAnim(dst, x, y, w, h, grid, lumBuf, pal, mode, renderMode, linear, RampASCII, 0.28, frame)
}
