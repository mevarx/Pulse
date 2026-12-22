package gfx

import "math"

// Material defines the surface translucency and optical rendering mode for
// overlays, modals, and cards.
type Material uint8

const (
	// MaterialSolid renders an opaque tinted surface with a clean hairline border.
	MaterialSolid Material = iota
	// MaterialClear preserves underlying backdrop cells with an ultra-light tint.
	MaterialClear
	// MaterialBlurred renders an acrylic frosted surface with softened backdrop
	// contrast and deterministic monochrome frost grain.
	MaterialBlurred
	// MaterialGlass renders Liquid Glass with luminance-adaptive
	// tinting, vibrancy lift, vertical optical sheen, frost grain, and directional
	// corner-light border physics.
	MaterialGlass
)

// String returns the canonical lowercase material name.
func (m Material) String() string {
	switch m {
	case MaterialSolid:
		return "solid"
	case MaterialClear:
		return "clear"
	case MaterialBlurred:
		return "blurred"
	case MaterialGlass:
		return "glass"
	default:
		return "solid"
	}
}

// GlassOpts configures Liquid Glass / Acrylic surface rendering, border optics,
// and multiplicative drop shadows.
type GlassOpts struct {
	Material       Material
	TintColor      Color
	AccentColor    Color
	TintAlpha      float64
	Vibrancy       float64
	GlowWeight     float64
	CornerLight    float64
	Noise          float64
	Shadow         bool
	ShadowStrength float64
	Dark           bool
	Border         Border
}

// DefaultGlassOpts returns tuned defaults for the given material,
// tint/accent colors, and dark/light polarity.
func DefaultGlassOpts(mat Material, tint, accent Color, dark bool) GlassOpts {
	shadowStrength := 0.45
	if !dark {
		shadowStrength = 0.22
	}
	opts := GlassOpts{
		Material:       mat,
		TintColor:      tint,
		AccentColor:    accent,
		Shadow:         true,
		ShadowStrength: shadowStrength,
		Dark:           dark,
		Border:         BorderRounded,
	}
	switch mat {
	case MaterialSolid:
		opts.TintAlpha = 1.0
		opts.Vibrancy = 1.0
		opts.GlowWeight = 0.0
		opts.CornerLight = 0.0
		opts.Noise = 0.0
	case MaterialClear:
		if dark {
			opts.TintAlpha = 0.06
			opts.ShadowStrength = 0.38
		} else {
			opts.TintAlpha = 0.10
			opts.ShadowStrength = 0.18
		}
		opts.Vibrancy = 1.05
		opts.GlowWeight = 0.25
		opts.CornerLight = 0.55
		opts.Noise = 0.0
	case MaterialBlurred:
		if dark {
			opts.TintAlpha = 0.68
			opts.Noise = 0.025
		} else {
			opts.TintAlpha = 0.76
			opts.Noise = 0.016
		}
		opts.Vibrancy = 1.08
		opts.GlowWeight = 0.20
		opts.CornerLight = 0.35
	case MaterialGlass:
		if dark {
			opts.TintAlpha = 0.26
			opts.Vibrancy = 1.30
			opts.GlowWeight = 0.35
			opts.CornerLight = 0.65
			opts.Noise = 0.02
		} else {
			opts.TintAlpha = 0.38
			opts.Vibrancy = 1.22
			opts.GlowWeight = 0.40
			opts.CornerLight = 0.72
			opts.Noise = 0.014
		}
	default:
		opts.Material = MaterialSolid
		opts.TintAlpha = 1.0
		opts.Vibrancy = 1.0
	}
	return opts
}

// ApplyShadow applies a soft 2-column right + 1-row bottom multiplicative drop
// shadow around rectangle (x, y, w, h), darkening underlying cell Fg and Bg RGB
// values without overwriting runes or stamping opaque black blocks.
func ApplyShadow(buf *Buffer, x, y, w, h int, strength float64) {
	if buf == nil || w <= 0 || h <= 0 || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	strength = clamp01(strength)
	if strength <= 0 {
		return
	}

	innerFactor := 1.0 - strength
	outerFactor := 1.0 - strength*0.60

	// Right 2 columns: [x+w, x+w+2) across rows [y+1, y+h+1).
	ryStart := max(0, y+1)
	ryEnd := min(buf.Height, y+h+1)
	for row := ryStart; row < ryEnd; row++ {
		base := row * buf.Width
		if col := x + w; col >= 0 && col < buf.Width {
			darkenCell(&buf.Cells[base+col], innerFactor)
		}
		if col := x + w + 1; col >= 0 && col < buf.Width {
			darkenCell(&buf.Cells[base+col], outerFactor)
		}
	}

	// Bottom 1 row: [x+2, x+w) at row y+h (avoids double-darkening bottom-right corner).
	if row := y + h; row >= 0 && row < buf.Height {
		base := row * buf.Width
		bxStart := max(0, x+2)
		bxEnd := min(buf.Width, x+w)
		for col := bxStart; col < bxEnd; col++ {
			darkenCell(&buf.Cells[base+col], innerFactor)
		}
	}
}

func darkenCell(c *Cell, factor float64) {
	c.Style.Bg = scaleColorRGB(c.Style.Bg, factor, true)
	c.Style.Fg = scaleColorRGB(c.Style.Fg, factor, false)
}

// ApplyGlassRect transforms the underlying cells in buf inside (x, y, w, h)
// according to opts.Material. For translucent materials (Clear, Blurred, Glass),
// underlying cell runes and wide-rune invariants are preserved while colors are
// blended, frosted, and softened so foreground text layered on top reads crisply.
func ApplyGlassRect(buf *Buffer, x, y, w, h int, opts GlassOpts) {
	if buf == nil || w <= 0 || h <= 0 || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	xStart := max(0, x)
	yStart := max(0, y)
	xEnd := min(buf.Width, x+w)
	yEnd := min(buf.Height, y+h)
	if xStart >= xEnd || yStart >= yEnd {
		return
	}

	tint := resolvedColor(opts.TintColor, opts.Dark, true)
	alpha := clamp01(opts.TintAlpha)
	noiseAmp := opts.Noise
	if noiseAmp < 0 {
		noiseAmp = 0
	}

	if opts.Material == MaterialSolid {
		solidSt := Style{Bg: tint}
		for row := yStart; row < yEnd; row++ {
			for col := xStart; col < xEnd; col++ {
				buf.setCellWithWidth(col, row, ' ', 1, solidSt)
			}
		}
		return
	}

	vibrancy := opts.Vibrancy
	if vibrancy <= 0 {
		vibrancy = 1.0
	}
	glow := clamp01(opts.GlowWeight)
	hDenom := float64(max(1, h-1))

	// Hoist constant tint CIELAB conversion outside the per-cell loop.
	tintL, tintA, tintB := rgbToLAB(tint.R, tint.G, tint.B)

	useBlur := (opts.Material == MaterialGlass || opts.Material == MaterialBlurred)
	const maxBlurW = 512
	var blurStack [3][maxBlurW][3]uint8
	rw := xEnd - xStart
	if useBlur && rw <= maxBlurW {
		prevRow := blurStack[0][:rw]
		curRow := blurStack[1][:rw]
		nextRow := blurStack[2][:rw]

		// Preload the first row once.
		base0 := yStart * buf.Width
		for i := 0; i < rw; i++ {
			curRow[i] = effectiveBackdropRGB(&buf.Cells[base0+xStart+i], opts.Dark)
		}
		copy(prevRow, curRow)

		for row := yStart; row < yEnd; row++ {
			if row+1 < yEnd {
				nBase := (row + 1) * buf.Width
				for i := 0; i < rw; i++ {
					nextRow[i] = effectiveBackdropRGB(&buf.Cells[nBase+xStart+i], opts.Dark)
				}
			} else {
				copy(nextRow, curRow)
			}

			base := row * buf.Width
			ty := clamp01(float64(row-y) / hDenom)
			for i := 0; i < rw; i++ {
				col := xStart + i
				cell := &buf.Cells[base+col]
				baseBg := blur3x3RGB(prevRow, curRow, nextRow, i, rw)
				baseFg := resolvedColor(cell.Style.Fg, opts.Dark, false)
				applyGlassCell(cell, baseBg, baseFg, col, row, ty, opts, tintL, tintA, tintB, alpha, vibrancy, glow, noiseAmp)
			}
			prevRow, curRow, nextRow = curRow, nextRow, prevRow
		}
		return
	}

	for row := yStart; row < yEnd; row++ {
		base := row * buf.Width
		ty := clamp01(float64(row-y) / hDenom)

		for col := xStart; col < xEnd; col++ {
			cell := &buf.Cells[base+col]
			bgRGB := effectiveBackdropRGB(cell, opts.Dark)
			baseBg := RGB(bgRGB[0], bgRGB[1], bgRGB[2])
			baseFg := resolvedColor(cell.Style.Fg, opts.Dark, false)
			applyGlassCell(cell, baseBg, baseFg, col, row, ty, opts, tintL, tintA, tintB, alpha, vibrancy, glow, noiseAmp)
		}
	}
}

func isDenseBlockRune(r rune) bool {
	switch r {
	case '▀', '▄', '▌', '▐', '█', '▁', '▂', '▃', '▅', '▆', '▇', '░', '▒', '▓',
		'▘', '▝', '▖', '▞', '▛', '▗', '▚', '▜', '▙', '▟':
		return true
	default:
		return false
	}
}

// effectiveBackdropRGB integrates both Fg and Bg for graphical half-block/shade
// cells so frosted glass captures the true visual luminance & hue behind it.
func effectiveBackdropRGB(cell *Cell, dark bool) [3]uint8 {
	bg := resolvedColor(cell.Style.Bg, dark, true)
	if !isDenseBlockRune(cell.Rune) || !cell.Style.Fg.IsSet() {
		return [3]uint8{bg.R, bg.G, bg.B}
	}
	fg := resolvedColor(cell.Style.Fg, dark, false)
	w := 0.50
	switch cell.Rune {
	case '█':
		w = 1.0
	case '░':
		w = 0.25
	case '▒':
		w = 0.50
	case '▓':
		w = 0.75
	}
	return [3]uint8{
		uint8(math.Round(float64(bg.R)*(1-w) + float64(fg.R)*w)),
		uint8(math.Round(float64(bg.G)*(1-w) + float64(fg.G)*w)),
		uint8(math.Round(float64(bg.B)*(1-w) + float64(fg.B)*w)),
	}
}

func blur3x3RGB(prev, cur, next [][3]uint8, i, rw int) Color {
	il := max(0, i-1)
	ir := min(rw-1, i+1)
	// Weighted tent kernel: center 4, cardinal 2, diagonal 1 (sum = 16).
	r := int(prev[il][0]) + 2*int(prev[i][0]) + int(prev[ir][0]) +
		2*int(cur[il][0]) + 4*int(cur[i][0]) + 2*int(cur[ir][0]) +
		int(next[il][0]) + 2*int(next[i][0]) + int(next[ir][0])
	g := int(prev[il][1]) + 2*int(prev[i][1]) + int(prev[ir][1]) +
		2*int(cur[il][1]) + 4*int(cur[i][1]) + 2*int(cur[ir][1]) +
		int(next[il][1]) + 2*int(next[i][1]) + int(next[ir][1])
	b := int(prev[il][2]) + 2*int(prev[i][2]) + int(prev[ir][2]) +
		2*int(cur[il][2]) + 4*int(cur[i][2]) + 2*int(cur[ir][2]) +
		int(next[il][2]) + 2*int(next[i][2]) + int(next[ir][2])
	return RGB(uint8((r+8)>>4), uint8((g+8)>>4), uint8((b+8)>>4))
}

func applyGlassCell(cell *Cell, baseBg, baseFg Color, col, row int, ty float64, opts GlassOpts, tintL, tintA, tintB, alpha, vibrancy, glow, noiseAmp float64) {
	var newBg Color
	var fgFade float64
	block := isDenseBlockRune(cell.Rune)

	switch opts.Material {
	case MaterialClear:
		newBg = lerpToLAB(baseBg, tintL, tintA, tintB, alpha)
		fgFade = clamp01(0.25 + alpha*0.50)

	case MaterialBlurred:
		newBg = lerpToLAB(baseBg, tintL, tintA, tintB, alpha)
		if noiseAmp > 0 {
			newBg = addMonochromeDelta(newBg, frostGrain(col, row)*noiseAmp)
		}
		if block {
			fgFade = 0.94
		} else {
			fgFade = 0.72
		}
		cell.Style.Attrs |= AttrDim

	case MaterialGlass:
		br, bg, bb := colorToFloat(baseBg)
		br, bg, bb = boostVibrancy(br, bg, bb, vibrancy)
		lum := 0.2126*br + 0.7152*bg + 0.0722*bb

		// Luminance-adaptive tint alpha keeps contrast stable over both dark
		// and bright backdrop regions.
		var adaptAlpha float64
		if opts.Dark {
			adaptAlpha = clamp01(alpha + lum*0.24)
		} else {
			adaptAlpha = clamp01(alpha + (1.0-lum)*0.18)
		}

		vibrantBg := RGB(clampByte(br), clampByte(bg), clampByte(bb))
		newBg = lerpToLAB(vibrantBg, tintL, tintA, tintB, adaptAlpha)

		// Top-to-bottom vertical optical sheen: subtle lift at top, gentle depth at bottom.
		var lift, depth float64
		if opts.Dark {
			lift = 0.075 * max(glow, 0.25)
			depth = 0.045 * max(glow, 0.25)
		} else {
			lift = 0.060 * max(glow, 0.25)
			depth = 0.032 * max(glow, 0.25)
		}
		sheen := (1.0-ty)*lift - ty*depth
		if noiseAmp > 0 {
			sheen += frostGrain(col, row) * noiseAmp
		}
		newBg = addMonochromeDelta(newBg, sheen)
		if block {
			// Strongly soften dense half-block/shade backdrops so floating text reads crisply.
			fgFade = 0.92
		} else if opts.Dark {
			fgFade = 0.64
		} else {
			fgFade = 0.56
		}
		cell.Style.Attrs |= AttrDim
	}

	cell.Style.Bg = newBg
	if block && (opts.Material == MaterialGlass || opts.Material == MaterialBlurred) {
		cell.Style.Fg = lerpSRGB(baseFg, newBg, fgFade)
		// Replace sharp solid/half-block glyphs inside frosted glass with a smooth
		// subtle tint surface so hard vertical stripes never chop behind text.
		if cell.Rune == '▀' || cell.Rune == '▄' || cell.Rune == '▌' || cell.Rune == '▐' || cell.Rune == '█' {
			cell.Rune = ' '
			cell.Width = 1
		}
	} else {
		cell.Style.Fg = lerpSRGB(baseFg, newBg, fgFade)
	}
}

func lerpToLAB(a Color, l2, a2, b2, t float64) Color {
	ar, ag, ab := a.ToRGB()
	if t <= 0 {
		return RGB(ar, ag, ab)
	}
	l1, a1, b1 := rgbToLAB(ar, ag, ab)
	r, g, b := labToRGB(l1+(l2-l1)*t, a1+(a2-a1)*t, b1+(b2-b1)*t)
	return RGB(r, g, b)
}

func lerpSRGB(a, b Color, t float64) Color {
	ar, ag, ab := a.ToRGB()
	br, bg, bb := b.ToRGB()
	return RGB(
		uint8(math.Round(float64(ar)+(float64(br)-float64(ar))*t)),
		uint8(math.Round(float64(ag)+(float64(bg)-float64(ag))*t)),
		uint8(math.Round(float64(ab)+(float64(bb)-float64(ab))*t)),
	)
}

// DrawGlassBorder renders the perimeter border of (x, y, w, h) using directional
// corner-light optical border physics:
//   - Top-left directional light L = normalize(-0.55, -0.83) dotted with each
//     border cell's outward normal for specular rim illumination.
//   - Tahoe corner-light weight brightening TL and BR corners while fading
//     smoothly toward TR and BL corners.
//   - Subtle AccentColor bezel prism tint.
//
// Under MaterialSolid, a uniform muted hairline border is drawn.
func DrawGlassBorder(buf *Buffer, x, y, w, h int, opts GlassOpts) {
	if buf == nil || w <= 0 || h <= 0 || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	border := opts.Border
	if border == (Border{}) {
		border = BorderRounded
	}

	tint := resolvedColor(opts.TintColor, opts.Dark, true)
	accent := opts.AccentColor
	if !accent.IsSet() {
		if opts.Dark {
			accent = RGB(156, 197, 248)
		} else {
			accent = RGB(64, 120, 210)
		}
	}

	// Base rim and specular peak colors.
	var baseRim Color
	glow := clamp01(opts.GlowWeight)
	cornerLight := clamp01(opts.CornerLight)
	var specPeak Color
	if opts.Dark {
		baseRim = LerpLAB(tint, RGB(120, 130, 150), 0.36)
		specPeak = LerpLAB(RGB(255, 255, 255), accent, clamp01(glow*0.48))
	} else {
		// Subtle cool hairline on light surfaces paired with a crisp bright TL specular glint.
		baseRim = LerpLAB(tint, RGB(112, 122, 140), 0.54)
		specPeak = LerpLAB(RGB(255, 255, 255), accent, clamp01(glow*0.24))
	}

	// Normalized top-left directional light vector L = normalize(-0.55, -0.83).
	const (
		lightX = -0.5523724356957945
		lightY = -0.8335986210991081
		diagN  = 0.7071067811865476
	)

	wDenom := float64(max(1, w-1))
	hDenom := float64(max(1, h-1))

	drawEdgeCell := func(bx, by int, r rune, nx, ny float64) {
		if r == 0 || bx < 0 || by < 0 || bx >= buf.Width || by >= buf.Height {
			return
		}
		cellBg := buf.At(bx, by).Style.Bg
		if !cellBg.IsSet() {
			cellBg = tint
		}

		var fg Color
		if opts.Material == MaterialSolid {
			fg = LerpLAB(baseRim, accent, 0.12)
		} else {
			u := float64(bx-x) / wDenom
			v := float64(by-y) / hDenom
			// Tahoe diagonal proximity: 1.0 at TL (0,0) & BR (1,1), 0.0 at TR (1,0) & BL (0,1).
			diagProx := 1.0 - math.Abs(u-v)
			tahoe := diagProx * diagProx
			dirDot := clamp01(nx*lightX + ny*lightY)

			weight := clamp01(0.14 + cornerLight*(0.56*tahoe+0.26*dirDot) + glow*0.24*dirDot)
			fg = LerpLAB(baseRim, specPeak, weight)
		}

		buf.setCellWithWidth(bx, by, r, 1, Style{Fg: fg, Bg: cellBg})
	}

	if w == 1 && h == 1 {
		drawEdgeCell(x, y, border.TopLeft, -diagN, -diagN)
		return
	}

	x2 := x + w - 1
	y2 := y + h - 1

	if h == 1 {
		drawEdgeCell(x, y, border.TopLeft, -diagN, -diagN)
		for col := x + 1; col < x2; col++ {
			drawEdgeCell(col, y, border.Top, 0, -1)
		}
		drawEdgeCell(x2, y, border.TopRight, diagN, -diagN)
		return
	}
	if w == 1 {
		drawEdgeCell(x, y, border.TopLeft, -diagN, -diagN)
		for row := y + 1; row < y2; row++ {
			drawEdgeCell(x, row, border.Left, -1, 0)
		}
		drawEdgeCell(x, y2, border.BottomLeft, -diagN, diagN)
		return
	}

	// Corners.
	drawEdgeCell(x, y, border.TopLeft, -diagN, -diagN)
	drawEdgeCell(x2, y, border.TopRight, diagN, -diagN)
	drawEdgeCell(x, y2, border.BottomLeft, -diagN, diagN)
	drawEdgeCell(x2, y2, border.BottomRight, diagN, diagN)

	// Horizontal edges.
	for col := x + 1; col < x2; col++ {
		drawEdgeCell(col, y, border.Top, 0, -1)
		drawEdgeCell(col, y2, border.Bottom, 0, 1)
	}

	// Vertical edges.
	for row := y + 1; row < y2; row++ {
		drawEdgeCell(x, row, border.Left, -1, 0)
		drawEdgeCell(x2, row, border.Right, 1, 0)
	}
}

func clamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	return uint8(math.Round(clamp01(v) * 255.0))
}

func resolvedColor(c Color, dark bool, isBg bool) Color {
	if c.IsSet() {
		r, g, b := c.ToRGB()
		return RGB(r, g, b)
	}
	if dark {
		if isBg {
			return RGB(12, 14, 18)
		}
		return RGB(215, 220, 230)
	}
	if isBg {
		return RGB(244, 246, 250)
	}
	return RGB(28, 32, 40)
}

func colorToFloat(c Color) (r, g, b float64) {
	r8, g8, b8 := c.ToRGB()
	return float64(r8) / 255.0, float64(g8) / 255.0, float64(b8) / 255.0
}

func scaleColorRGB(c Color, factor float64, isBg bool) Color {
	if !c.IsSet() {
		c = resolvedColor(c, true, isBg)
	}
	r, g, b := colorToFloat(c)
	return RGB(clampByte(r*factor), clampByte(g*factor), clampByte(b*factor))
}

func boostVibrancy(r, g, b, vibrancy float64) (float64, float64, float64) {
	luma := 0.2126*r + 0.7152*g + 0.0722*b
	return clamp01(luma + (r-luma)*vibrancy),
		clamp01(luma + (g-luma)*vibrancy),
		clamp01(luma + (b-luma)*vibrancy)
}

func addMonochromeDelta(c Color, delta float64) Color {
	r, g, b := colorToFloat(c)
	return RGB(clampByte(r+delta), clampByte(g+delta), clampByte(b+delta))
}

func fract(v float64) float64 {
	return v - math.Floor(v)
}

func hash12(px, py float64) float64 {
	p3x := fract(px * 0.1031)
	p3y := fract(py * 0.1031)
	p3z := p3x
	dot := p3x*(p3y+33.33) + p3y*(p3z+33.33) + p3z*(p3x+33.33)
	p3x += dot
	p3y += dot
	p3z += dot
	return fract((p3x + p3y) * p3z)
}

// frostGrain returns a deterministic triangular-distributed monochrome grain
// sample in [-1, 1] for terminal cell coordinates (x, y).
func frostGrain(x, y int) float64 {
	fx, fy := float64(x), float64(y)
	return hash12(fx, fy) + hash12(fx*1.7+17.0, fy*1.7+17.0) - 1.0
}
