package gfx

import (
	"math"
	"strings"
)

// BannerStyle selects the typographic rendering style for RenderStyledBanner.
type BannerStyle uint8

const (
	// BannerBlock renders the classic 5-row solid '█' geometric block font.
	BannerBlock BannerStyle = iota
	// BannerShadow renders an extruded 3D ANSI-Shadow style block font with
	// directional box-drawing drop bevels (╗ ═ ║ ╚ ╝) and depth shading.
	BannerShadow
	// BannerHalfBlock packs the 5-row font into a sleek 3-row high-density
	// half-block (▀▄█) header suitable for compact layouts.
	BannerHalfBlock
	// BannerASCII renders a pure 7-bit ASCII art banner with crisp stroke bevels
	// compatible with strict ASCII terminals and NO_COLOR output.
	BannerASCII
)

// String returns the canonical lowercase name of BannerStyle.
func (s BannerStyle) String() string {
	switch s {
	case BannerBlock:
		return "block"
	case BannerShadow:
		return "shadow"
	case BannerHalfBlock:
		return "half-block"
	case BannerASCII:
		return "ascii"
	default:
		return "block"
	}
}

// ArtRenderMode selects how procedural art renders its scalar/color field to
// terminal cells.
type ArtRenderMode uint8

const (
	// ArtModeAuto uses each renderer's native representation (HalfBlock for
	// plasma/sphere/torus, Braille for contour/wave, directional glyphs for flow).
	ArtModeAuto ArtRenderMode = iota
	// ArtModeHalfBlock renders W×2H truecolor sub-pixels via '▀'.
	ArtModeHalfBlock
	// ArtModeBraille renders 2W×4H Unicode Braille dot matrices.
	ArtModeBraille
	// ArtModeASCII renders luminance through the 70-step RampASCIIDetailed ramp.
	ArtModeASCII
	// ArtModeEdgeASCII renders Sobel directional edges (| - / \) blended with
	// photographic ASCII density shading.
	ArtModeEdgeASCII
	// ArtModeBlocks renders luminance through classic block shades ( ░▒▓█).
	ArtModeBlocks
)

// String returns the canonical lowercase name of ArtRenderMode.
func (m ArtRenderMode) String() string {
	switch m {
	case ArtModeAuto:
		return "auto"
	case ArtModeHalfBlock:
		return "half-block"
	case ArtModeBraille:
		return "braille"
	case ArtModeASCII:
		return "ascii"
	case ArtModeEdgeASCII:
		return "edge-ascii"
	case ArtModeBlocks:
		return "blocks"
	default:
		return "auto"
	}
}

// StyledBannerSize returns the rendered (width, height) in terminal cells for
// text under style.
func StyledBannerSize(text string, style BannerStyle) (w, h int) {
	baseW := BannerWidth(text)
	if baseW == 0 {
		return 0, 0
	}
	switch style {
	case BannerShadow:
		return baseW + 1, 6
	case BannerHalfBlock:
		return baseW, 3
	case BannerASCII:
		return baseW + 1, 6
	default:
		return baseW, 5
	}
}

// RenderStyledBanner renders text onto dst at (x, y) using style with optional
// horizontal CIELAB gradient stops, returning the banner's (width, height).
func RenderStyledBanner(dst *Buffer, x, y int, text string, fg, bg Color, gradient []Color, style BannerStyle) (w, h int) {
	switch style {
	case BannerBlock:
		return RenderBanner(dst, x, y, text, fg, bg, gradient)
	case BannerHalfBlock:
		return renderBannerHalfBlock(dst, x, y, text, fg, bg, gradient)
	case BannerShadow:
		return renderBannerShadow(dst, x, y, text, fg, bg, gradient, false)
	case BannerASCII:
		return renderBannerShadow(dst, x, y, text, fg, bg, gradient, true)
	default:
		return RenderBanner(dst, x, y, text, fg, bg, gradient)
	}
}

func buildBannerMask(text string) (mask []bool, w, h int) {
	w = BannerWidth(text)
	if w == 0 {
		return nil, 0, 0
	}
	h = 5
	mask = make([]bool, w*h)
	curX := 0
	first := true
	for _, r := range text {
		g := lookupBannerGlyph(r)
		if !first {
			curX++
		}
		first = false
		gw := int(g.w)
		for row := 0; row < h; row++ {
			bits := g.rows[row]
			for col := 0; col < gw; col++ {
				if bits&(1<<uint(gw-1-col)) != 0 {
					mask[row*w+curX+col] = true
				}
			}
		}
		curX += gw
	}
	return mask, w, h
}

func renderBannerHalfBlock(dst *Buffer, x, y int, text string, fg, bg Color, gradient []Color) (w, h int) {
	mask, mw, mh := buildBannerMask(text)
	if mw == 0 {
		return 0, 0
	}
	outH := (mh + 1) / 2 // 3 rows for 5-row font
	if dst == nil || dst.Width <= 0 || dst.Height <= 0 {
		return mw, outH
	}

	var grad []Color
	if len(gradient) >= 2 {
		grad = Blend1D(mw, gradient...)
	} else if len(gradient) == 1 {
		fg = gradient[0]
	}

	for row := 0; row < outH; row++ {
		dy := y + row
		if dy < 0 || dy >= dst.Height {
			continue
		}
		rTop := row * 2
		rBot := rTop + 1
		for col := 0; col < mw; col++ {
			dx := x + col
			if dx < 0 || dx >= dst.Width {
				continue
			}
			topOn := rTop < mh && mask[rTop*mw+col]
			botOn := rBot < mh && mask[rBot*mw+col]
			colFg := fg
			if len(grad) > col {
				colFg = grad[col]
			}
			cellBg := bg
			if !cellBg.IsSet() {
				cellBg = dst.At(dx, dy).Style.Bg
			}
			switch {
			case topOn && botOn:
				dst.setCellWithWidth(dx, dy, '█', 1, Style{Fg: colFg, Bg: cellBg})
			case topOn:
				dst.setCellWithWidth(dx, dy, '▀', 1, Style{Fg: colFg, Bg: cellBg})
			case botOn:
				dst.setCellWithWidth(dx, dy, '▄', 1, Style{Fg: colFg, Bg: cellBg})
			case bg.IsSet():
				dst.setCellWithWidth(dx, dy, ' ', 1, Style{Bg: bg})
			}
		}
	}
	return mw, outH
}

func renderBannerShadow(dst *Buffer, x, y int, text string, fg, bg Color, gradient []Color, pureASCII bool) (w, h int) {
	mask, mw, mh := buildBannerMask(text)
	if mw == 0 {
		return 0, 0
	}
	outW := mw + 1
	outH := mh + 1
	if dst == nil || dst.Width <= 0 || dst.Height <= 0 {
		return outW, outH
	}

	var grad []Color
	if len(gradient) >= 2 {
		grad = Blend1D(mw, gradient...)
	} else if len(gradient) == 1 {
		fg = gradient[0]
	}

	on := func(cx, cy int) bool {
		if cx < 0 || cy < 0 || cx >= mw || cy >= mh {
			return false
		}
		return mask[cy*mw+cx]
	}

	// Determine dark/light polarity for subtle extruded bevel shadow tinting.
	shadowTarget := RGB(12, 16, 26)
	if bg.IsSet() && bg.RelativeLuminance() > 0.45 {
		shadowTarget = RGB(148, 162, 188)
	}

	for row := 0; row < outH; row++ {
		dy := y + row
		if dy < 0 || dy >= dst.Height {
			continue
		}
		for col := 0; col < outW; col++ {
			dx := x + col
			if dx < 0 || dx >= dst.Width {
				continue
			}
			cellBg := bg
			if !cellBg.IsSet() {
				cellBg = dst.At(dx, dy).Style.Bg
			}
			gIdx := min(col, mw-1)
			colFg := fg
			if len(grad) > gIdx {
				colFg = grad[gIdx]
			}

			if on(col, row) {
				glyph := '█'
				if pureASCII {
					// Subtle top-to-bottom ASCII texture shading inside the stroke.
					if row == 0 {
						glyph = '@'
					} else if row == mh-1 {
						glyph = '#'
					} else {
						glyph = '#'
					}
				}
				dst.setCellWithWidth(dx, dy, glyph, 1, Style{Fg: colFg, Bg: cellBg}.Bold())
				continue
			}

			left := on(col-1, row)
			up := on(col, row-1)
			upLeft := on(col-1, row-1)
			if !left && !up && !upLeft {
				if bg.IsSet() {
					dst.setCellWithWidth(dx, dy, ' ', 1, Style{Bg: bg})
				}
				continue
			}

			var sr rune
			if pureASCII {
				switch {
				case left && up:
					sr = '/'
				case left && !up && !upLeft:
					sr = '\\'
				case left:
					sr = '|'
				case up && !left && !upLeft:
					sr = '\\'
				case up:
					sr = '_'
				default:
					sr = '\''
				}
			} else {
				switch {
				case left && up:
					sr = '╝'
				case left && !up && !upLeft:
					sr = '╗'
				case left:
					sr = '║'
				case up && !left && !upLeft:
					sr = '╚'
				case up:
					sr = '═'
				default:
					sr = '╝'
				}
			}

			shadowFg := colFg
			if colFg.IsSet() {
				shadowFg = LerpLAB(colFg, shadowTarget, 0.56)
			}
			dst.setCellWithWidth(dx, dy, sr, 1, Style{Fg: shadowFg, Bg: cellBg})
		}
	}
	return outW, outH
}

// DrawTorus renders an animated, Z-buffered 3D torus (donut) with Lambertian
// diffuse + Blinn-Phong specular lighting, depth fog, and CIELAB palette
// shading using renderMode (HalfBlock, Braille, ASCII, EdgeASCII, or Blocks).
func DrawTorus(dst *Buffer, x, y, w, h int, phase float64, palette []Color, dither DitherMode, renderMode ArtRenderMode) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	defaultPal := [5]Color{
		RGB(10, 14, 24),
		RGB(44, 70, 128),
		RGB(96, 152, 232),
		RGB(178, 210, 250),
		RGB(246, 250, 255),
	}
	pal := palette
	if len(pal) < 2 {
		pal = defaultPal[:]
	}

	// Select native resolution for sub-cell modes.
	pw, ph := w, h
	aspect := 2.0 // typical terminal cell height/width ratio
	switch renderMode {
	case ArtModeAuto, ArtModeHalfBlock:
		pw, ph = w, h*2
		aspect = 1.0 // W×2H half-block pixels are nearly square!
	case ArtModeBraille:
		pw, ph = w*2, h*4
		aspect = 1.0
	}

	grid := NewPixelGrid(pw, ph)
	zbuf := make([]float32, pw*ph)
	lumBuf := make([]float32, pw*ph)

	bgCol := pal[0]
	for i := range grid.Pixels {
		grid.Pixels[i] = bgCol
	}

	// Precompute smooth 64-step CIELAB ramp across palette.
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

	// Rotation angles driven by phase so the torus hole opens heroically by default.
	rotA := 0.78 + phase*0.72
	rotB := 0.28 + phase*0.42
	cosA, sinA := math.Cos(rotA), math.Sin(rotA)
	cosB, sinB := math.Cos(rotB), math.Sin(rotB)

	const (
		r1 = 1.0  // minor radius (tube thickness)
		r2 = 2.35 // major radius (ring radius — generous crisp hole)
		k2 = 5.6  // camera distance
	)
	scaleY := float64(ph) * 0.56
	scaleX := scaleY * aspect
	if float64(pw)*0.48 < scaleX {
		scaleX = float64(pw) * 0.48
		scaleY = scaleX / aspect
	}
	k1x := scaleX * k2 / (r1 + r2)
	k1y := scaleY * k2 / (r1 + r2)
	cx := float64(pw) * 0.5
	cy := float64(ph) * 0.5

	// Directional key light (normalized upper-left-front).
	lx, ly, lz := -0.44, -0.58, 0.68
	// Halfway vector for Blinn-Phong specular highlight (view dir = 0,0,1).
	hx, hy, hz := lx, ly, lz+1.0
	hLen := math.Sqrt(hx*hx + hy*hy + hz*hz)
	hx, hy, hz = hx/hLen, hy/hLen, hz/hLen

	// Adaptive sampling step ensures solid coverage even at large terminal sizes.
	thetaStep := 0.06
	phiStep := 0.022
	if pw*ph > 20000 {
		thetaStep = 0.045
		phiStep = 0.018
	}

	for theta := 0.0; theta < 2*math.Pi; theta += thetaStep {
		cosT, sinT := math.Cos(theta), math.Sin(theta)
		circleX := r2 + r1*cosT
		circleY := r1 * sinT

		for phi := 0.0; phi < 2*math.Pi; phi += phiStep {
			cosP, sinP := math.Cos(phi), math.Sin(phi)

			// 3D position after X (rotA) and Z (rotB) rotation.
			px := circleX*(cosB*cosP+sinA*sinB*sinP) - circleY*cosA*sinB
			py := circleX*(sinB*cosP-sinA*cosB*sinP) + circleY*cosA*cosB
			pz := k2 + cosA*circleX*sinP + circleY*sinA
			if pz <= 0.1 {
				continue
			}
			ooz := 1.0 / pz

			xp := int(math.Round(cx + k1x*ooz*px))
			yp := int(math.Round(cy - k1y*ooz*py))
			if xp < 0 || xp >= pw || yp < 0 || yp >= ph {
				continue
			}
			idx := yp*pw + xp
			if float32(ooz) <= zbuf[idx] {
				continue
			}

			// Rotated outward surface normal (facing camera when nz > 0).
			nx := cosT*(cosB*cosP+sinA*sinB*sinP) - sinT*cosA*sinB
			ny := cosT*(sinB*cosP-sinA*cosB*sinP) + sinT*cosA*cosB
			nz := cosA*cosT*sinP + sinT*sinA
			ndotl := max(0.0, nx*lx+ny*ly+nz*lz)
			ndoth := max(0.0, nx*hx+ny*hy+nz*hz)
			spec := math.Pow(ndoth, 16.0) * 0.42
			// Subtle Fresnel rim glow highlights silhouette curves.
			viewDot := clamp01(nz)
			rim := math.Pow(1.0-viewDot, 2.8) * 0.30
			// Depth fog softly pushes the back ring into the background.
			depth := clamp01((ooz - 1.0/(k2+r2+r1)) / (1.0/(k2-r2-r1) - 1.0/(k2+r2+r1)))
			shade := clamp01((0.24 + 0.68*ndotl + spec + rim) * (0.58 + 0.42*depth))

			zbuf[idx] = float32(ooz)
			lumBuf[idx] = float32(shade)
			lutIdx := max(0, min(lutN-1, int(shade*float64(lutN-1)+0.5)))
			grid.Pixels[idx] = lut[lutIdx]
		}
	}

	renderArtGridRamp(dst, x, y, w, h, grid, lumBuf, pal, dither, renderMode, true, " .,-~:;=!*#$@", 0.34)
}

// DrawFlowField renders an animated curl-like vector flow field into (x, y, w, h)
// of dst using crisp directional Unicode/ASCII strokes or Braille streamlines.
func DrawFlowField(dst *Buffer, x, y, w, h int, phase float64, palette []Color, renderMode ArtRenderMode) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	defaultPal := [4]Color{
		RGB(12, 16, 28),
		RGB(64, 134, 214),
		RGB(134, 114, 232),
		RGB(92, 224, 198),
	}
	pal := palette
	if len(pal) < 2 {
		pal = defaultPal[:]
	}
	bg := pal[0]
	fgStops := pal[1:]
	if len(fgStops) == 1 {
		fgStops = []Color{fgStops[0], fgStops[0]}
	}

	const lutN = 64
	var lut [lutN]Color
	segs := len(fgStops) - 1
	for i := 0; i < lutN; i++ {
		pos := float64(i) * float64(segs) / float64(lutN-1)
		seg := int(pos)
		if seg >= segs {
			lut[i] = fgStops[segs]
		} else {
			lut[i] = LerpLAB(fgStops[seg], fgStops[seg+1], pos-float64(seg))
		}
	}

	if renderMode == ArtModeBraille {
		bc := NewBrailleCanvas(w, h)
		bw, bh := bc.Width, bc.Height
		stepX := max(4, bw/20)
		stepY := max(4, bh/10)
		for sy := stepY / 2; sy < bh; sy += stepY {
			ny := float64(sy) / float64(max(1, bh-1))
			for sx := stepX / 2; sx < bw; sx += stepX {
				nx := float64(sx) / float64(max(1, bw-1))
				ang, mag := flowSample(nx, ny, phase)
				length := 2.0 + mag*float64(max(stepX, stepY))*0.85
				ex := int(math.Round(float64(sx) + math.Cos(ang)*length))
				ey := int(math.Round(float64(sy) + math.Sin(ang)*length))
				col := lut[max(0, min(lutN-1, int(mag*float64(lutN-1)+0.5)))]
				bresenham(sx, sy, ex, ey, func(dx, dy int) {
					bc.SetColor(dx, dy, col)
				})
			}
		}
		// Ensure background fills empty Braille cells cleanly.
		for row := y; row < min(dst.Height, y+h); row++ {
			for col := x; col < min(dst.Width, x+w); col++ {
				if col >= 0 && row >= 0 {
					dst.setCellWithWidth(col, row, ' ', 1, Style{Bg: bg})
				}
			}
		}
		bc.Render(dst, x, y, Style{Fg: fgStops[0], Bg: bg})
		return
	}

	pureASCII := renderMode == ArtModeASCII || renderMode == ArtModeEdgeASCII
	useBlocks := renderMode == ArtModeBlocks

	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(dst.Width, x+w)
	y1 := min(dst.Height, y+h)
	invW := 1.0 / float64(max(1, w-1))
	invH := 1.0 / float64(max(1, h-1))

	for row := y0; row < y1; row++ {
		ny := float64(row-y) * invH
		for col := x0; col < x1; col++ {
			nx := float64(col-x) * invW
			ang, mag := flowSample(nx, ny, phase)
			// Normalize angle to [0, pi) for symmetric stroke orientation.
			a := math.Mod(ang, math.Pi)
			if a < 0 {
				a += math.Pi
			}

			var ch rune
			if useBlocks {
				switch {
				case mag < 0.22:
					ch = '·'
				case mag < 0.44:
					ch = '░'
				case mag < 0.68:
					ch = '▒'
				case mag < 0.86:
					ch = '▓'
				default:
					ch = '█'
				}
			} else if mag < 0.16 {
				ch = '.'
				if !pureASCII {
					ch = '·'
				}
			} else {
				switch {
				case a < math.Pi*0.125 || a >= math.Pi*0.875:
					if pureASCII {
						ch = '-'
					} else {
						ch = '─'
					}
				case a < math.Pi*0.375:
					if pureASCII {
						ch = '\\'
					} else {
						ch = '╲'
					}
				case a < math.Pi*0.625:
					if pureASCII {
						ch = '|'
					} else {
						ch = '│'
					}
				default:
					if pureASCII {
						ch = '/'
					} else {
						ch = '╱'
					}
				}
			}

			cIdx := max(0, min(lutN-1, int(mag*float64(lutN-1)+0.5)))
			fg := lut[cIdx]
			if mag < 0.30 {
				fg = LerpLAB(bg, fg, 0.55)
			}
			st := Style{Fg: fg, Bg: bg}
			if mag > 0.78 {
				st = st.Bold()
			}
			dst.setCellWithWidth(col, row, ch, 1, st)
		}
	}
}

func flowSample(nx, ny, phase float64) (angle, magnitude float64) {
	p := phase * 0.65
	a := math.Sin(nx*5.4+p)*math.Cos(ny*4.2-p*0.8) +
		0.55*math.Sin((nx-ny)*6.8+p*1.15) +
		0.35*math.Cos(math.Hypot(nx-0.5, ny-0.5)*11.0-p*1.4)
	mag := clamp01(0.5 + 0.38*math.Sin(nx*4.8-ny*3.6+p) + 0.25*math.Cos(math.Hypot(nx-0.5, ny-0.5)*9.0-p*0.9))
	return a * math.Pi, mag
}

// DrawDitherCompare renders live side-by-side comparison strips showing how each
// dithering kernel (None, Bayer 4×4, Bayer 8×8, Blue Noise, IGN, Floyd-Steinberg,
// Jarvis, Stucki, Atkinson) quantizes an identical smooth gradient and tinted
// glow bar into palette.
func DrawDitherCompare(dst *Buffer, x, y, w, h int, phase float64, palette []Color, linear bool) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	defaultPal := [3]Color{
		RGB(14, 18, 30),
		RGB(108, 152, 232),
		RGB(240, 246, 255),
	}
	pal := palette
	if len(pal) < 2 {
		pal = defaultPal[:]
	}
	bg := pal[0]
	labelFg := pal[len(pal)-1]
	mutedFg := LerpLAB(bg, labelFg, 0.62)

	type entry struct {
		label string
		mode  DitherMode
	}
	entries := []entry{
		{"NONE (banded)", DitherNone},
		{"BAYER 8×8", DitherBayer8},
		{"BLUE NOISE 16", DitherBlueNoise},
		{"IGN", DitherIGN},
		{"FLOYD-STEIN.", DitherFloydSteinberg},
		{"JARVIS (JJN)", DitherJarvis},
		{"STUCKI", DitherStucki},
		{"ATKINSON", DitherAtkinson},
	}

	// Fill backdrop cleanly.
	dst.FillRect(x, y, w, h, ' ', Style{Fg: labelFg, Bg: bg})

	labelW := 16
	if w < 30 {
		labelW = 0
	}
	barX := x + labelW
	barW := w - labelW - 1
	if barW < 4 {
		return
	}

	baseH := h / len(entries)
	rem := h % len(entries)
	if baseH < 1 {
		baseH = 1
		rem = 0
	}
	hiColor := pal[len(pal)-1]
	midColor := pal[len(pal)/2]
	if len(pal) >= 3 {
		midColor = pal[1]
	}
	// Smooth subtle accent shift driven by phase without jagged vertical row notches.
	shift := 0.04 * math.Sin(phase*0.8)

	ry := y
	for i, e := range entries {
		if ry >= y+h || ry >= dst.Height {
			break
		}
		stripH := baseH
		if i < rem {
			stripH++
		}
		// Leave a crisp 1-row visual breathing gap when height allows.
		drawH := stripH
		if stripH >= 3 {
			drawH = stripH - 1
		}
		if drawH <= 0 {
			ry += stripH
			continue
		}

		if labelW > 0 {
			lStyle := Style{Fg: mutedFg, Bg: bg}
			if e.mode == DitherBlueNoise || e.mode == DitherJarvis || e.mode == DitherStucki {
				lStyle = Style{Fg: hiColor, Bg: bg}.Bold()
			}
			lbl := e.label
			if len(lbl) > labelW-2 {
				lbl = lbl[:labelW-2]
			}
			labelY := ry + (drawH-1)/2
			dst.WriteString(x+1, labelY, lbl+strings.Repeat(" ", max(0, labelW-2-len(lbl))), lStyle)
		}

		// Build a smooth horizontal perceptual gradient for direct side-by-side comparison.
		grid := NewPixelGrid(barW, drawH*2)
		invW := 1.0 / float64(max(1, barW-1))
		for py := 0; py < drawH*2; py++ {
			off := py * barW
			for px := 0; px < barW; px++ {
				t := clamp01(float64(px)*invW + shift)
				if t < 0.5 {
					grid.Pixels[off+px] = LerpLAB(bg, midColor, t*2.0)
				} else {
					grid.Pixels[off+px] = LerpLAB(midColor, hiColor, (t-0.5)*2.0)
				}
			}
		}
		ditherGridIntoSpace(grid, grid, pal, e.mode, linear)
		hc := &HalfBlockCanvas{CellW: barW, CellH: drawH, Width: barW, Height: drawH * 2, Pixels: grid.Pixels}
		hc.Render(dst, barX, ry)
		ry += stripH
	}
}

// renderArtGrid routes a rendered PixelGrid + optional scalar luminance map
// into dst using HalfBlock, Braille, ASCII, EdgeASCII, or Blocks.
func renderArtGrid(dst *Buffer, x, y, w, h int, grid *PixelGrid, lumBuf []float32, pal []Color, dither DitherMode, renderMode ArtRenderMode, linear bool) {
	renderArtGridRamp(dst, x, y, w, h, grid, lumBuf, pal, dither, renderMode, linear, RampASCIIDetailed, 0.22)
}

func renderArtGridRamp(dst *Buffer, x, y, w, h int, grid *PixelGrid, lumBuf []float32, pal []Color, dither DitherMode, renderMode ArtRenderMode, linear bool, asciiRamp string, edgeThresh float64) {
	switch renderMode {
	case ArtModeASCII, ArtModeEdgeASCII:
		bg := Color{}
		hi := RGB(230, 236, 248)
		if len(pal) > 0 {
			bg = pal[0]
			hi = pal[len(pal)-1]
		}
		// Lift lit pixel colors slightly away from bg so shadow-side ASCII strokes stay readable.
		litGrid := grid
		if bg.IsSet() && len(lumBuf) == len(grid.Pixels) {
			litGrid = NewPixelGrid(grid.Width, grid.Height)
			for i, px := range grid.Pixels {
				if lumBuf[i] <= 0.02 {
					litGrid.Pixels[i] = bg
				} else {
					litGrid.Pixels[i] = LerpLAB(px, hi, 0.24)
				}
			}
		}
		dst.FillRect(x, y, w, h, ' ', Style{Bg: bg})
		RenderGridASCII(dst, x, y, litGrid, ImageOpts{
			Dither:        dither,
			Ramp:          asciiRamp,
			Colorize:      true,
			EdgeAware:     renderMode == ArtModeEdgeASCII,
			EdgeThreshold: edgeThresh,
			Contrast:      1.20,
			LinearDither:  linear,
		})
		for row := max(0, y); row < min(dst.Height, y+h); row++ {
			base := row * dst.Width
			for col := max(0, x); col < min(dst.Width, x+w); col++ {
				if !dst.Cells[base+col].Style.Bg.IsSet() {
					dst.Cells[base+col].Style.Bg = bg
				}
			}
		}

	case ArtModeBlocks:
		bg := Color{}
		if len(pal) > 0 {
			bg = pal[0]
		}
		dst.FillRect(x, y, w, h, ' ', Style{Bg: bg})
		RenderGridASCII(dst, x, y, grid, ImageOpts{
			Dither:       dither,
			Ramp:         RampBlocks,
			Colorize:     true,
			Contrast:     1.15,
			LinearDither: linear,
		})
		for row := max(0, y); row < min(dst.Height, y+h); row++ {
			base := row * dst.Width
			for col := max(0, x); col < min(dst.Width, x+w); col++ {
				if !dst.Cells[base+col].Style.Bg.IsSet() {
					dst.Cells[base+col].Style.Bg = bg
				}
			}
		}

	case ArtModeBraille:
		bc := NewBrailleCanvas(w, h)
		bw, bh := bc.Width, bc.Height
		bg := pal[0]
		dst.FillRect(x, y, w, h, ' ', Style{Bg: bg})
		useErrDiff := dither.IsErrorDiffusion()
		const maxStackW = 512
		var stackErr [3][maxStackW]float32
		var r0, r1, r2 []float32
		if useErrDiff {
			if bw <= maxStackW {
				r0, r1, r2 = stackErr[0][:bw], stackErr[1][:bw], stackErr[2][:bw]
			} else {
				r0, r1, r2 = make([]float32, bw), make([]float32, bw), make([]float32, bw)
			}
		}
		for py := 0; py < bh; py++ {
			off := py * bw
			xStart, xEnd, step := 0, bw, 1
			if useErrDiff && dither != DitherAtkinson && py&1 == 1 {
				xStart, xEnd, step = bw-1, -1, -1
			}
			for px := xStart; px != xEnd; px += step {
				lum := float64(lumBuf[off+px])
				var on bool
				if useErrDiff {
					val := clamp01(lum + float64(r0[px]))
					var q float64
					if val >= 0.5 {
						on = true
						q = 1.0
					}
					spreadScalarErrMode(r0, r1, r2, px, py, bw, bh, step, float32(val-q), dither)
				} else if dither == DitherNone {
					on = lum >= 0.5
				} else {
					on = lum > OrderedThreshold(px, py, dither)
				}
				if on {
					bc.SetColor(px, py, grid.Pixels[off+px])
				}
			}
			if useErrDiff {
				r0, r1, r2 = r1, r2, r0
				clear(r2)
			}
		}
		bc.Render(dst, x, y, Style{Fg: pal[len(pal)-1], Bg: bg})

	default:
		ditherGridIntoSpace(grid, grid, pal, dither, linear)
		hc := &HalfBlockCanvas{CellW: w, CellH: h, Width: w, Height: h * 2, Pixels: grid.Pixels}
		hc.Render(dst, x, y)
	}
}
