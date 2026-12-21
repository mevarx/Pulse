package gfx

import (
	"image"
	"math"
)

// DitherMode selects an ordered or error-diffusion dithering algorithm.
type DitherMode uint8

const (
	// DitherNone disables dithering (direct nearest-color / threshold quantization).
	DitherNone DitherMode = iota
	// DitherBayer2 uses a 2×2 Bayer ordered threshold matrix.
	DitherBayer2
	// DitherBayer4 uses a 4×4 Bayer ordered threshold matrix.
	DitherBayer4
	// DitherBayer8 uses an 8×8 Bayer ordered threshold matrix.
	DitherBayer8
	// DitherIGN uses Interleaved Gradient Noise (blue-noise-like ordered dither).
	DitherIGN
	// DitherFloydSteinberg uses serpentine 7/3/5/1 (÷16) error diffusion.
	DitherFloydSteinberg
	// DitherAtkinson uses Bill Atkinson's 1/8×6 high-contrast error diffusion.
	DitherAtkinson
)

// String returns the canonical lowercase name of DitherMode.
func (m DitherMode) String() string {
	switch m {
	case DitherNone:
		return "none"
	case DitherBayer2:
		return "bayer2"
	case DitherBayer4:
		return "bayer4"
	case DitherBayer8:
		return "bayer8"
	case DitherIGN:
		return "ign"
	case DitherFloydSteinberg:
		return "floyd-steinberg"
	case DitherAtkinson:
		return "atkinson"
	default:
		return "none"
	}
}

// Built-in shade ramps ordered from darkest (empty) to brightest (solid).
const (
	RampBlocks  = " ░▒▓█"
	RampASCII   = " .:-=+*#%@"
	RampBraille = " ⠁⠃⠇⠏⠟⠿⡿⣿"
	RampDots    = " ·•●"
)

var bayer2 = [2][2]uint8{
	{0, 2},
	{3, 1},
}

var bayer4 = [4][4]uint8{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

var bayer8 = [8][8]uint8{
	{0, 32, 8, 40, 2, 34, 10, 42},
	{48, 16, 56, 24, 50, 18, 58, 26},
	{12, 44, 4, 36, 14, 46, 6, 38},
	{60, 28, 52, 20, 62, 30, 54, 22},
	{3, 35, 11, 43, 1, 33, 9, 41},
	{51, 19, 59, 27, 49, 17, 57, 25},
	{15, 47, 7, 39, 13, 45, 5, 37},
	{63, 31, 55, 23, 61, 29, 53, 21},
}

// OrderedThreshold returns a deterministic threshold in [0, 1) for pixel (x, y)
// under an ordered DitherMode with zero heap allocations.
func OrderedThreshold(x, y int, mode DitherMode) float64 {
	switch mode {
	case DitherBayer2:
		return (float64(bayer2[y&1][x&1]) + 0.5) / 4.0
	case DitherBayer4:
		return (float64(bayer4[y&3][x&3]) + 0.5) / 16.0
	case DitherBayer8:
		return (float64(bayer8[y&7][x&7]) + 0.5) / 64.0
	case DitherIGN:
		// Interleaved Gradient Noise (Jimenez): crisp blue-noise-like pattern in [0, 1).
		v := fract(52.9829189 * fract(0.06711056*float64(x)+0.00583715*float64(y)))
		if v >= 1.0 {
			return 0.999999
		}
		if v < 0 {
			return 0
		}
		return v
	default:
		return 0.5
	}
}

// DitherGrid quantizes src to palette using mode and returns a newly allocated
// PixelGrid of the same dimensions.
func DitherGrid(src *PixelGrid, palette []Color, mode DitherMode) *PixelGrid {
	if src == nil {
		return nil
	}
	dst := NewPixelGrid(src.Width, src.Height)
	DitherGridInto(dst, src, palette, mode)
	return dst
}

// DitherGridInto quantizes src into dst using palette and mode, reusing dst's
// backing storage when dimensions already match for zero-allocation steady-state
// rendering.
func DitherGridInto(dst, src *PixelGrid, palette []Color, mode DitherMode) {
	if dst == nil || src == nil || src.Width <= 0 || src.Height <= 0 || len(palette) == 0 {
		return
	}
	w, h := src.Width, src.Height
	if dst.Width != w || dst.Height != h || len(dst.Pixels) < w*h {
		dst.Width = w
		dst.Height = h
		dst.Pixels = make([]Color, w*h)
	}

	// Pre-extract palette RGBs onto the stack (up to 256 colors) to avoid allocations.
	var palRGBBuf [256][3]float32
	var palRGB [][3]float32
	if len(palette) <= len(palRGBBuf) {
		palRGB = palRGBBuf[:len(palette)]
	} else {
		palRGB = make([][3]float32, len(palette))
	}
	for i, c := range palette {
		r, g, b := c.ToRGB()
		palRGB[i] = [3]float32{float32(r), float32(g), float32(b)}
	}

	switch mode {
	case DitherFloydSteinberg:
		ditherErrorDiffusion(dst, src, palette, palRGB, false)
	case DitherAtkinson:
		ditherErrorDiffusion(dst, src, palette, palRGB, true)
	default:
		spread := orderedSpread(len(palette))
		for y := 0; y < h; y++ {
			off := y * w
			for x := 0; x < w; x++ {
				r8, g8, b8 := src.Pixels[off+x].ToRGB()
				r, g, b := float32(r8), float32(g8), float32(b8)
				if mode != DitherNone {
					delta := float32((OrderedThreshold(x, y, mode) - 0.5) * spread)
					r = clamp255f(r + delta)
					g = clamp255f(g + delta)
					b = clamp255f(b + delta)
				}
				idx := nearestPaletteIdx(r, g, b, palRGB)
				dst.Pixels[off+x] = palette[idx]
			}
		}
	}
}

func orderedSpread(palLen int) float64 {
	if palLen <= 2 {
		return 112.0
	}
	if palLen <= 4 {
		return 84.0
	}
	if palLen <= 8 {
		return 56.0
	}
	if palLen <= 16 {
		return 40.0
	}
	return 28.0
}

func nearestPaletteIdx(r, g, b float32, palRGB [][3]float32) int {
	bestIdx := 0
	bestDist := float32(math.MaxFloat32)
	for i := range palRGB {
		dr := r - palRGB[i][0]
		dg := g - palRGB[i][1]
		db := b - palRGB[i][2]
		// Perceptual luma-weighted RGB distance (fast, accurate, 0 transcendentals).
		d := 2.0*dr*dr + 4.0*dg*dg + 3.0*db*db
		if d < bestDist {
			bestDist = d
			bestIdx = i
			if d == 0 {
				return i
			}
		}
	}
	return bestIdx
}

func clamp255f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// ditherErrorDiffusion runs either serpentine Floyd-Steinberg or Atkinson
// error diffusion using stack-allocated rolling error rows for widths <= 512.
func ditherErrorDiffusion(dst, src *PixelGrid, palette []Color, palRGB [][3]float32, atkinson bool) {
	w, h := src.Width, src.Height
	const maxStackW = 512

	var stackErr [3][maxStackW][3]float32
	var row0, row1, row2 [][3]float32
	if w <= maxStackW {
		row0 = stackErr[0][:w]
		row1 = stackErr[1][:w]
		row2 = stackErr[2][:w]
	} else {
		row0 = make([][3]float32, w)
		row1 = make([][3]float32, w)
		row2 = make([][3]float32, w)
	}

	for y := 0; y < h; y++ {
		off := y * w
		if atkinson {
			// Atkinson diffuses 1/8 to 6 neighbors (total 6/8) left-to-right.
			for x := 0; x < w; x++ {
				r8, g8, b8 := src.Pixels[off+x].ToRGB()
				r := clamp255f(float32(r8) + row0[x][0])
				g := clamp255f(float32(g8) + row0[x][1])
				b := clamp255f(float32(b8) + row0[x][2])

				idx := nearestPaletteIdx(r, g, b, palRGB)
				dst.Pixels[off+x] = palette[idx]

				er := (r - palRGB[idx][0]) * 0.125
				eg := (g - palRGB[idx][1]) * 0.125
				eb := (b - palRGB[idx][2]) * 0.125

				if x+1 < w {
					row0[x+1][0] += er
					row0[x+1][1] += eg
					row0[x+1][2] += eb
				}
				if x+2 < w {
					row0[x+2][0] += er
					row0[x+2][1] += eg
					row0[x+2][2] += eb
				}
				if y+1 < h {
					if x > 0 {
						row1[x-1][0] += er
						row1[x-1][1] += eg
						row1[x-1][2] += eb
					}
					row1[x][0] += er
					row1[x][1] += eg
					row1[x][2] += eb
					if x+1 < w {
						row1[x+1][0] += er
						row1[x+1][1] += eg
						row1[x+1][2] += eb
					}
				}
				if y+2 < h {
					row2[x][0] += er
					row2[x][1] += eg
					row2[x][2] += eb
				}
			}
		} else {
			// Serpentine Floyd-Steinberg (7/16, 3/16, 5/16, 1/16).
			xStart, xEnd, step := 0, w, 1
			if y&1 == 1 {
				xStart, xEnd, step = w-1, -1, -1
			}
			for x := xStart; x != xEnd; x += step {
				r8, g8, b8 := src.Pixels[off+x].ToRGB()
				r := clamp255f(float32(r8) + row0[x][0])
				g := clamp255f(float32(g8) + row0[x][1])
				b := clamp255f(float32(b8) + row0[x][2])

				idx := nearestPaletteIdx(r, g, b, palRGB)
				dst.Pixels[off+x] = palette[idx]

				er := (r - palRGB[idx][0]) * (1.0 / 16.0)
				eg := (g - palRGB[idx][1]) * (1.0 / 16.0)
				eb := (b - palRGB[idx][2]) * (1.0 / 16.0)

				if nx := x + step; nx >= 0 && nx < w {
					row0[nx][0] += er * 7
					row0[nx][1] += eg * 7
					row0[nx][2] += eb * 7
				}
				if y+1 < h {
					if bx := x - step; bx >= 0 && bx < w {
						row1[bx][0] += er * 3
						row1[bx][1] += eg * 3
						row1[bx][2] += eb * 3
					}
					row1[x][0] += er * 5
					row1[x][1] += eg * 5
					row1[x][2] += eb * 5
					if fx := x + step; fx >= 0 && fx < w {
						row1[fx][0] += er
						row1[fx][1] += eg
						row1[fx][2] += eb
					}
				}
			}
		}

		// Rotate rolling error buffers and zero the recycled row.
		row0, row1, row2 = row1, row2, row0
		clear(row2)
	}
}

// DitherGradientRect renders a dithered 2-color or shade-ramp gradient across
// rectangle (x, y, w, h) directly into dst. Ordered modes run with 0 allocs/op.
func DitherGradientRect(dst *Buffer, x, y, w, h int, from, to Color, vertical bool, mode DitherMode, ramp string) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(dst.Width, x+w)
	y1 := min(dst.Height, y+h)
	if x0 >= x1 || y0 >= y1 {
		return
	}

	if ramp != "" {
		var rampBuf [32]rune
		n := 0
		for _, r := range ramp {
			if n < len(rampBuf) {
				rampBuf[n] = r
				n++
			}
		}
		if n == 0 {
			return
		}
		ditherGradientRamp(dst, x, y, w, h, x0, y0, x1, y1, from, to, vertical, mode, rampBuf[:n])
		return
	}

	// Half-block 2-color dithered gradient (W × 2H sub-pixels).
	if mode == DitherFloydSteinberg || mode == DitherAtkinson {
		ditherGradientHalfBlockErrDiff(dst, x, y, w, h, x0, y0, x1, y1, from, to, vertical, mode == DitherAtkinson)
		return
	}

	wDenom := float64(max(1, w-1))
	hDenom := float64(max(1, h*2-1))

	for row := y0; row < y1; row++ {
		pyTop := (row - y) * 2
		pyBot := pyTop + 1
		for col := x0; col < x1; col++ {
			px := col - x
			var tTop, tBot float64
			if vertical {
				tTop = float64(pyTop) / hDenom
				tBot = float64(pyBot) / hDenom
			} else {
				tTop = float64(px) / wDenom
				tBot = tTop
			}

			var cTop, cBot Color
			if mode == DitherNone {
				cTop = LerpLAB(from, to, tTop)
				if tBot == tTop {
					cBot = cTop
				} else {
					cBot = LerpLAB(from, to, tBot)
				}
			} else {
				if tTop > OrderedThreshold(px, pyTop, mode) {
					cTop = to
				} else {
					cTop = from
				}
				if tBot > OrderedThreshold(px, pyBot, mode) {
					cBot = to
				} else {
					cBot = from
				}
			}

			if cTop == cBot {
				dst.setCellWithWidth(col, row, ' ', 1, Style{Bg: cTop})
			} else {
				dst.setCellWithWidth(col, row, '▀', 1, Style{Fg: cTop, Bg: cBot})
			}
		}
	}
}

func ditherGradientRamp(dst *Buffer, x, y, w, h, x0, y0, x1, y1 int, from, to Color, vertical bool, mode DitherMode, runes []rune) {
	n := len(runes)
	maxIdx := float64(n - 1)
	wDenom := float64(max(1, w-1))
	hDenom := float64(max(1, h-1))

	if mode == DitherFloydSteinberg || mode == DitherAtkinson {
		const maxStackW = 512
		var stackErr [3][maxStackW]float32
		var r0, r1, r2 []float32
		if w <= maxStackW {
			r0, r1, r2 = stackErr[0][:w], stackErr[1][:w], stackErr[2][:w]
		} else {
			r0, r1, r2 = make([]float32, w), make([]float32, w), make([]float32, w)
		}
		atkinson := mode == DitherAtkinson
		for ly := 0; ly < h; ly++ {
			row := y + ly
			for lx := 0; lx < w; lx++ {
				var t float64
				if vertical {
					t = float64(ly) / hDenom
				} else {
					t = float64(lx) / wDenom
				}
				val := clamp01(t + float64(r0[lx]))
				idx := int(math.Round(val * maxIdx))
				if idx < 0 {
					idx = 0
				} else if idx >= n {
					idx = n - 1
				}
				quant := float64(idx) / max(1.0, maxIdx)
				errV := float32(val - quant)
				spreadScalarErr(r0, r1, r2, lx, ly, w, h, errV, atkinson)
				col := x + lx
				if col >= x0 && col < x1 && row >= y0 && row < y1 {
					dst.setCellWithWidth(col, row, runes[idx], 1, Style{Fg: to, Bg: from})
				}
			}
			r0, r1, r2 = r1, r2, r0
			clear(r2)
		}
		return
	}

	for row := y0; row < y1; row++ {
		ly := row - y
		for col := x0; col < x1; col++ {
			lx := col - x
			var t float64
			if vertical {
				t = float64(ly) / hDenom
			} else {
				t = float64(lx) / wDenom
			}
			v := t * maxIdx
			if mode != DitherNone && n > 1 {
				v += OrderedThreshold(lx, ly, mode) - 0.5
			}
			idx := int(math.Round(v))
			if idx < 0 {
				idx = 0
			} else if idx >= n {
				idx = n - 1
			}
			dst.setCellWithWidth(col, row, runes[idx], 1, Style{Fg: to, Bg: from})
		}
	}
}

func ditherGradientHalfBlockErrDiff(dst *Buffer, x, y, w, h, x0, y0, x1, y1 int, from, to Color, vertical bool, atkinson bool) {
	subH := h * 2
	wDenom := float64(max(1, w-1))
	hDenom := float64(max(1, subH-1))

	const maxStackW = 512
	var stackErr [3][maxStackW]float32
	var r0, r1, r2 []float32
	if w <= maxStackW {
		r0, r1, r2 = stackErr[0][:w], stackErr[1][:w], stackErr[2][:w]
	} else {
		r0, r1, r2 = make([]float32, w), make([]float32, w), make([]float32, w)
	}

	var topRowBuf [maxStackW]Color
	var topRow []Color
	if w <= maxStackW {
		topRow = topRowBuf[:w]
	} else {
		topRow = make([]Color, w)
	}

	for py := 0; py < subH; py++ {
		isBot := py&1 == 1
		row := y + py/2
		for px := 0; px < w; px++ {
			var t float64
			if vertical {
				t = float64(py) / hDenom
			} else {
				t = float64(px) / wDenom
			}
			val := clamp01(t + float64(r0[px]))
			var pick Color
			var quant float64
			if val >= 0.5 {
				pick = to
				quant = 1.0
			} else {
				pick = from
				quant = 0.0
			}
			spreadScalarErr(r0, r1, r2, px, py, w, subH, float32(val-quant), atkinson)

			if !isBot {
				topRow[px] = pick
			} else {
				col := x + px
				if col >= x0 && col < x1 && row >= y0 && row < y1 {
					cTop := topRow[px]
					if cTop == pick {
						dst.setCellWithWidth(col, row, ' ', 1, Style{Bg: cTop})
					} else {
						dst.setCellWithWidth(col, row, '▀', 1, Style{Fg: cTop, Bg: pick})
					}
				}
			}
		}
		r0, r1, r2 = r1, r2, r0
		clear(r2)
	}
}

func spreadScalarErr(r0, r1, r2 []float32, x, y, w, h int, errV float32, atkinson bool) {
	if atkinson {
		e := errV * 0.125
		if x+1 < w {
			r0[x+1] += e
		}
		if x+2 < w {
			r0[x+2] += e
		}
		if y+1 < h {
			if x > 0 {
				r1[x-1] += e
			}
			r1[x] += e
			if x+1 < w {
				r1[x+1] += e
			}
		}
		if y+2 < h {
			r2[x] += e
		}
		return
	}
	e := errV * (1.0 / 16.0)
	if x+1 < w {
		r0[x+1] += e * 7
	}
	if y+1 < h {
		if x > 0 {
			r1[x-1] += e * 3
		}
		r1[x] += e * 5
		if x+1 < w {
			r1[x+1] += e
		}
	}
}

// ImageOpts configures image-to-terminal rendering in RenderImageHalfBlock,
// RenderImageASCII, and RenderImageBraille.
type ImageOpts struct {
	Dither   DitherMode
	Palette  []Color
	Ramp     string
	Colorize bool
	Invert   bool
}

// RenderImageHalfBlock resamples img to w × 2h pixels, optionally dithers to
// opts.Palette, and renders it via Unicode half-blocks onto dst at (x, y).
func RenderImageHalfBlock(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	grid := FromImage(img, w, h*2)
	if len(opts.Palette) > 0 {
		DitherGridInto(grid, grid, opts.Palette, opts.Dither)
	}
	canvas := &HalfBlockCanvas{
		CellW:  w,
		CellH:  h,
		Width:  w,
		Height: h * 2,
		Pixels: grid.Pixels,
	}
	canvas.Render(dst, x, y)
}

// RenderImageASCII resamples img to w × h cells and renders luminance values
// through opts.Ramp (defaulting to RampASCII) with optional dithering & color.
func RenderImageASCII(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	rampStr := opts.Ramp
	if rampStr == "" {
		rampStr = RampASCII
	}
	runes := []rune(rampStr)
	if len(runes) == 0 {
		return
	}

	grid := FromImage(img, w, h)
	var colorGrid *PixelGrid
	if opts.Colorize {
		if len(opts.Palette) > 0 {
			colorGrid = DitherGrid(grid, opts.Palette, opts.Dither)
		} else {
			colorGrid = grid
		}
	}

	n := len(runes)
	maxIdx := float64(n - 1)
	useErrDiff := opts.Dither == DitherFloydSteinberg || opts.Dither == DitherAtkinson
	atkinson := opts.Dither == DitherAtkinson

	var r0, r1, r2 []float32
	if useErrDiff {
		r0, r1, r2 = make([]float32, w), make([]float32, w), make([]float32, w)
	}

	for ly := 0; ly < h; ly++ {
		off := ly * w
		for lx := 0; lx < w; lx++ {
			lum := pixelLuma(grid.Pixels[off+lx])
			if opts.Invert {
				lum = 1.0 - lum
			}
			var idx int
			if useErrDiff {
				val := clamp01(lum + float64(r0[lx]))
				idx = int(math.Round(val * maxIdx))
				idx = max(0, min(n-1, idx))
				quant := float64(idx) / max(1.0, maxIdx)
				spreadScalarErr(r0, r1, r2, lx, ly, w, h, float32(val-quant), atkinson)
			} else {
				v := lum * maxIdx
				if opts.Dither != DitherNone && n > 1 {
					v += OrderedThreshold(lx, ly, opts.Dither) - 0.5
				}
				idx = max(0, min(n-1, int(math.Round(v))))
			}
			var st Style
			if colorGrid != nil {
				st.Fg = colorGrid.Pixels[off+lx]
			}
			dst.Set(x+lx, y+ly, runes[idx], st)
		}
		if useErrDiff {
			r0, r1, r2 = r1, r2, r0
			clear(r2)
		}
	}
}

// RenderImageBraille resamples img to 2w × 4h dots, dithers luminance to 1-bit
// Braille dots using opts.Dither (supporting Bayer, IGN, Floyd-Steinberg, and
// Atkinson), and renders onto dst at (x, y) using st.
func RenderImageBraille(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts, st Style) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	bw, bh := w*2, h*4
	grid := FromImage(img, bw, bh)
	bc := NewBrailleCanvas(w, h)

	useErrDiff := opts.Dither == DitherFloydSteinberg || opts.Dither == DitherAtkinson
	atkinson := opts.Dither == DitherAtkinson

	var r0, r1, r2 []float32
	if useErrDiff {
		r0, r1, r2 = make([]float32, bw), make([]float32, bw), make([]float32, bw)
	}

	for py := 0; py < bh; py++ {
		off := py * bw
		for px := 0; px < bw; px++ {
			col := grid.Pixels[off+px]
			lum := pixelLuma(col)
			if opts.Invert {
				lum = 1.0 - lum
			}
			var on bool
			if useErrDiff {
				val := clamp01(lum + float64(r0[px]))
				var quant float64
				if val >= 0.5 {
					on = true
					quant = 1.0
				}
				spreadScalarErr(r0, r1, r2, px, py, bw, bh, float32(val-quant), atkinson)
			} else if opts.Dither == DitherNone {
				on = lum >= 0.5
			} else {
				on = lum > OrderedThreshold(px, py, opts.Dither)
			}
			if on {
				if opts.Colorize {
					bc.SetColor(px, py, col)
				} else {
					bc.Set(px, py, true)
				}
			}
		}
		if useErrDiff {
			r0, r1, r2 = r1, r2, r0
			clear(r2)
		}
	}

	bc.Render(dst, x, y, st)
}

func pixelLuma(c Color) float64 {
	r, g, b := c.ToRGB()
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
}
