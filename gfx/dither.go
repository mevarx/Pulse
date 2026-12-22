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
	// DitherBlueNoise uses a 16×16 void-and-cluster blue-noise threshold matrix
	// with zero periodic cross-hatching and zero heap allocations.
	DitherBlueNoise
	// DitherJarvis uses serpentine Jarvis-Judice-Ninke 12-tap (÷48) error
	// diffusion for ultra-smooth photographic tone transitions.
	DitherJarvis
	// DitherStucki uses serpentine Stucki 12-tap (÷42) error diffusion for
	// crisp high-detail transitions with reduced worm artifacts.
	DitherStucki
	// DitherHalftone uses a rotated 45° dot halftone ordered screen.
	DitherHalftone
	// DitherLines uses a horizontal scanline ordered screen.
	DitherLines
	// DitherCrosshatch uses a diagonal diamond crosshatch ordered screen.
	DitherCrosshatch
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
	case DitherBlueNoise:
		return "blue-noise"
	case DitherFloydSteinberg:
		return "floyd-steinberg"
	case DitherAtkinson:
		return "atkinson"
	case DitherJarvis:
		return "jarvis"
	case DitherStucki:
		return "stucki"
	case DitherHalftone:
		return "halftone"
	case DitherLines:
		return "lines"
	case DitherCrosshatch:
		return "crosshatch"
	default:
		return "none"
	}
}

// IsErrorDiffusion reports whether m uses spatial error diffusion.
func (m DitherMode) IsErrorDiffusion() bool {
	switch m {
	case DitherFloydSteinberg, DitherAtkinson, DitherJarvis, DitherStucki:
		return true
	default:
		return false
	}
}

// Built-in shade ramps ordered from darkest (empty) to brightest (solid).
const (
	RampBlocks        = " ░▒▓█"
	RampASCII         = " .:-=+*#%@"
	RampASCIIClassic  = " .,:;i1tfLCG08@"
	RampASCIIDetailed = " .'`^\",:;Il!i><~+_-?][}{1)(|\\/tfjrxnuvczXYUJCLQ0OZmwqpdbkhao*#MW&8%B@$"
	RampASCIIHatch    = " ·.:-=+*oO#@"
	RampASCIIShades   = " .:+*#%@█"
	RampBraille       = " ⠁⠃⠇⠏⠟⠿⡿⣿"
	RampDots          = " ·•●"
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

// blueNoise16 is a toroidal 16×16 Ulichney Void-and-Cluster rank matrix
// containing every rank 0..255 exactly once.
var blueNoise16 = [16][16]uint8{
	{238, 16, 114, 183, 24, 127, 44, 205, 22, 241, 98, 30, 250, 10, 59, 153},
	{72, 199, 53, 213, 90, 174, 255, 115, 60, 173, 130, 50, 191, 118, 170, 34},
	{186, 141, 104, 36, 226, 9, 73, 159, 220, 4, 234, 158, 76, 217, 91, 230},
	{3, 85, 246, 161, 135, 108, 192, 31, 138, 80, 110, 206, 19, 146, 43, 131},
	{210, 177, 25, 70, 204, 46, 244, 92, 215, 181, 40, 63, 179, 102, 253, 65},
	{151, 48, 222, 126, 18, 178, 150, 56, 13, 120, 245, 133, 221, 11, 196, 113},
	{233, 89, 165, 101, 232, 81, 117, 228, 163, 198, 28, 87, 160, 58, 167, 29},
	{136, 8, 200, 55, 145, 2, 207, 38, 99, 71, 152, 229, 21, 121, 243, 77},
	{195, 109, 249, 33, 185, 242, 66, 140, 187, 252, 49, 107, 209, 190, 97, 41},
	{171, 64, 156, 129, 86, 111, 169, 23, 119, 6, 175, 139, 74, 1, 147, 225},
	{15, 214, 45, 203, 12, 218, 51, 236, 202, 88, 219, 32, 240, 182, 61, 125},
	{84, 103, 239, 75, 176, 134, 96, 148, 67, 162, 54, 128, 95, 157, 35, 254},
	{144, 20, 124, 154, 27, 251, 37, 184, 17, 106, 247, 193, 14, 212, 112, 194},
	{172, 227, 189, 57, 197, 116, 82, 231, 211, 123, 42, 168, 83, 237, 69, 47},
	{5, 79, 39, 100, 216, 0, 166, 52, 137, 7, 224, 62, 142, 26, 132, 208},
	{122, 164, 248, 143, 68, 235, 149, 94, 188, 78, 155, 201, 105, 180, 223, 93},
}

// srgbToLinLUT maps 8-bit sRGB channels to exact IEC 61966-2-1 linear light.
var srgbToLinLUT = [256]float32{
	0.000000, 0.000304, 0.000607, 0.000911, 0.001214, 0.001518, 0.001821, 0.002125,
	0.002428, 0.002732, 0.003035, 0.003347, 0.003677, 0.004025, 0.004391, 0.004777,
	0.005182, 0.005605, 0.006049, 0.006512, 0.006995, 0.007499, 0.008023, 0.008568,
	0.009134, 0.009721, 0.010330, 0.010960, 0.011612, 0.012286, 0.012983, 0.013702,
	0.014444, 0.015209, 0.015996, 0.016807, 0.017642, 0.018500, 0.019382, 0.020289,
	0.021219, 0.022174, 0.023153, 0.024158, 0.025187, 0.026241, 0.027321, 0.028426,
	0.029557, 0.030713, 0.031896, 0.033105, 0.034340, 0.035601, 0.036889, 0.038204,
	0.039546, 0.040915, 0.042311, 0.043735, 0.045186, 0.046665, 0.048172, 0.049707,
	0.051269, 0.052861, 0.054480, 0.056128, 0.057805, 0.059511, 0.061246, 0.063010,
	0.064803, 0.066626, 0.068478, 0.070360, 0.072272, 0.074214, 0.076185, 0.078187,
	0.080220, 0.082283, 0.084376, 0.086500, 0.088656, 0.090842, 0.093059, 0.095307,
	0.097587, 0.099899, 0.102242, 0.104616, 0.107023, 0.109462, 0.111932, 0.114435,
	0.116971, 0.119538, 0.122139, 0.124772, 0.127438, 0.130136, 0.132868, 0.135633,
	0.138432, 0.141263, 0.144128, 0.147027, 0.149960, 0.152926, 0.155926, 0.158961,
	0.162029, 0.165132, 0.168269, 0.171441, 0.174647, 0.177888, 0.181164, 0.184475,
	0.187821, 0.191202, 0.194618, 0.198069, 0.201556, 0.205079, 0.208637, 0.212231,
	0.215861, 0.219526, 0.223228, 0.226966, 0.230740, 0.234551, 0.238398, 0.242281,
	0.246201, 0.250158, 0.254152, 0.258183, 0.262251, 0.266356, 0.270498, 0.274677,
	0.278894, 0.283149, 0.287441, 0.291771, 0.296138, 0.300544, 0.304987, 0.309469,
	0.313989, 0.318547, 0.323143, 0.327778, 0.332452, 0.337164, 0.341914, 0.346704,
	0.351533, 0.356400, 0.361307, 0.366253, 0.371238, 0.376262, 0.381326, 0.386429,
	0.391572, 0.396755, 0.401978, 0.407240, 0.412543, 0.417885, 0.423268, 0.428690,
	0.434154, 0.439657, 0.445201, 0.450786, 0.456411, 0.462077, 0.467784, 0.473531,
	0.479320, 0.485150, 0.491021, 0.496933, 0.502886, 0.508881, 0.514918, 0.520996,
	0.527115, 0.533276, 0.539479, 0.545724, 0.552011, 0.558340, 0.564712, 0.571125,
	0.577580, 0.584078, 0.590619, 0.597202, 0.603827, 0.610496, 0.617207, 0.623960,
	0.630757, 0.637597, 0.644480, 0.651406, 0.658375, 0.665387, 0.672443, 0.679542,
	0.686685, 0.693872, 0.701102, 0.708376, 0.715694, 0.723055, 0.730461, 0.737910,
	0.745404, 0.752942, 0.760525, 0.768151, 0.775822, 0.783538, 0.791298, 0.799103,
	0.806952, 0.814847, 0.822786, 0.830770, 0.838799, 0.846873, 0.854993, 0.863157,
	0.871367, 0.879622, 0.887923, 0.896269, 0.904661, 0.913099, 0.921582, 0.930111,
	0.938686, 0.947307, 0.955973, 0.964686, 0.973445, 0.982251, 0.991102, 1.000000,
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
	case DitherBlueNoise:
		return (float64(blueNoise16[y&15][x&15]) + 0.5) / 256.0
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
	case DitherHalftone:
		// Rotated 45° diamond/dot halftone screen.
		const invSqrt2Over4 = 0.7071067811865476 / 4.0
		rx := float64(x+y) * invSqrt2Over4
		ry := float64(x-y) * invSqrt2Over4
		dx := fract(rx) - 0.5
		dy := fract(ry) - 0.5
		v := math.Hypot(dx, dy) * 1.4142135623730951
		if v > 0.999 {
			return 0.999
		}
		if v < 0 {
			return 0
		}
		return v
	case DitherLines:
		// Horizontal scanline ordered screen.
		return math.Abs(fract(float64(y)/4.0)-0.5) * 2.0 * 0.999
	case DitherCrosshatch:
		// Diagonal diamond crosshatch screen.
		a := math.Abs(fract(float64(x+y)/6.0)-0.5) * 2.0
		b := math.Abs(fract(float64(x-y)/6.0)-0.5) * 2.0
		if b < a {
			a = b
		}
		return a * 0.999
	default:
		return 0.5
	}
}

// OrderedThresholdAnimated returns a temporally animated threshold in [0, 1)
// using the golden-ratio (φ⁻¹) low-discrepancy sequence so ordered & blue-noise
// dithering shimmers organically across animation frames with zero allocations.
func OrderedThresholdAnimated(x, y int, frame uint64, mode DitherMode) float64 {
	base := OrderedThreshold(x, y, mode)
	if frame == 0 || mode == DitherNone {
		return base
	}
	const invPhi = 0.6180339887498949
	// Wrap frame modulo 64 so float64 precision remains exact forever.
	f := float64(frame & 63)
	// For Bayer tiles also drift sampling coordinates gently via coprime steps
	// to break static screen-door feel.
	if mode == DitherBayer2 || mode == DitherBayer4 || mode == DitherBayer8 {
		base = OrderedThreshold(x+int(frame*3), y+int(frame*5), mode)
	}
	v := fract(base + f*invPhi)
	if v >= 1.0 {
		return 0.999999
	}
	if v < 0 {
		return 0
	}
	return v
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

// DitherGridLinear quantizes src to palette in linear-light space using mode,
// preventing the mid-tone darkening caused by gamma-encoded sRGB error diffusion.
func DitherGridLinear(src *PixelGrid, palette []Color, mode DitherMode) *PixelGrid {
	if src == nil {
		return nil
	}
	dst := NewPixelGrid(src.Width, src.Height)
	DitherGridIntoLinear(dst, src, palette, mode)
	return dst
}

// DitherGridInto quantizes src into dst using palette and mode in sRGB space,
// reusing dst's backing storage when dimensions already match for
// zero-allocation steady-state rendering.
func DitherGridInto(dst, src *PixelGrid, palette []Color, mode DitherMode) {
	ditherGridIntoSpace(dst, src, palette, mode, false)
}

// DitherGridIntoLinear quantizes src into dst using palette and mode in exact
// IEC 61966-2-1 linear-light space with zero steady-state allocations.
func DitherGridIntoLinear(dst, src *PixelGrid, palette []Color, mode DitherMode) {
	ditherGridIntoSpace(dst, src, palette, mode, true)
}

func ditherGridIntoSpace(dst, src *PixelGrid, palette []Color, mode DitherMode, linear bool) {
	if dst == nil || src == nil || src.Width <= 0 || src.Height <= 0 || len(palette) == 0 {
		return
	}
	w, h := src.Width, src.Height
	if dst.Width != w || dst.Height != h || len(dst.Pixels) < w*h {
		dst.Width = w
		dst.Height = h
		dst.Pixels = make([]Color, w*h)
	}

	// Pre-extract palette colors onto the stack (up to 256 colors) to avoid allocations.
	var palBuf [256][3]float32
	var palVal [][3]float32
	if len(palette) <= len(palBuf) {
		palVal = palBuf[:len(palette)]
	} else {
		palVal = make([][3]float32, len(palette))
	}
	for i, c := range palette {
		r, g, b := c.ToRGB()
		if linear {
			palVal[i] = [3]float32{srgbToLinLUT[r], srgbToLinLUT[g], srgbToLinLUT[b]}
		} else {
			palVal[i] = [3]float32{float32(r), float32(g), float32(b)}
		}
	}

	if mode.IsErrorDiffusion() {
		ditherErrorDiffusion(dst, src, palette, palVal, mode, linear)
		return
	}

	spread := float32(orderedSpread(len(palette)))
	if linear {
		spread /= 255.0
	}
	for y := 0; y < h; y++ {
		off := y * w
		for x := 0; x < w; x++ {
			r8, g8, b8 := src.Pixels[off+x].ToRGB()
			var r, g, b float32
			if linear {
				r, g, b = srgbToLinLUT[r8], srgbToLinLUT[g8], srgbToLinLUT[b8]
			} else {
				r, g, b = float32(r8), float32(g8), float32(b8)
			}
			if mode != DitherNone {
				delta := float32(OrderedThreshold(x, y, mode)-0.5) * spread
				if linear {
					r = clamp01f(r + delta)
					g = clamp01f(g + delta)
					b = clamp01f(b + delta)
				} else {
					r = clamp255f(r + delta)
					g = clamp255f(g + delta)
					b = clamp255f(b + delta)
				}
			}
			idx := nearestPaletteIdx(r, g, b, palVal, linear)
			dst.Pixels[off+x] = palette[idx]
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

// nearestPaletteIdx uses fast Redmean perceptual color distance in sRGB space
// and Rec.709-weighted Euclidean distance in linear-light space (0 transcendentals).
func nearestPaletteIdx(r, g, b float32, palVal [][3]float32, linear bool) int {
	bestIdx := 0
	bestDist := float32(math.MaxFloat32)
	if linear {
		for i := range palVal {
			dr := r - palVal[i][0]
			dg := g - palVal[i][1]
			db := b - palVal[i][2]
			d := 2.126*dr*dr + 7.152*dg*dg + 0.722*db*db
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
	for i := range palVal {
		pr, pg, pb := palVal[i][0], palVal[i][1], palVal[i][2]
		rmean := 0.5 * (r + pr)
		dr := r - pr
		dg := g - pg
		db := b - pb
		// Redmean perceptual metric: far more accurate on skin/sky/warm hues.
		wr := 2.0 + rmean*(1.0/256.0)
		wb := 2.0 + (255.0-rmean)*(1.0/256.0)
		d := wr*dr*dr + 4.0*dg*dg + wb*db*db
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

func clamp01f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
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

// ditherErrorDiffusion runs Floyd-Steinberg, Atkinson, Jarvis-Judice-Ninke, or
// Stucki error diffusion using stack-allocated rolling rows for widths <= 512.
func ditherErrorDiffusion(dst, src *PixelGrid, palette []Color, palVal [][3]float32, mode DitherMode, linear bool) {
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

	clampFn := clamp255f
	if linear {
		clampFn = clamp01f
	}

	for y := 0; y < h; y++ {
		off := y * w
		// Atkinson stays classic left-to-right for its iconic retro stipple.
		xStart, xEnd, step := 0, w, 1
		if mode != DitherAtkinson && y&1 == 1 {
			xStart, xEnd, step = w-1, -1, -1
		}

		for x := xStart; x != xEnd; x += step {
			r8, g8, b8 := src.Pixels[off+x].ToRGB()
			var r, g, b float32
			if linear {
				r = clampFn(srgbToLinLUT[r8] + row0[x][0])
				g = clampFn(srgbToLinLUT[g8] + row0[x][1])
				b = clampFn(srgbToLinLUT[b8] + row0[x][2])
			} else {
				r = clampFn(float32(r8) + row0[x][0])
				g = clampFn(float32(g8) + row0[x][1])
				b = clampFn(float32(b8) + row0[x][2])
			}

			idx := nearestPaletteIdx(r, g, b, palVal, linear)
			dst.Pixels[off+x] = palette[idx]

			er := r - palVal[idx][0]
			eg := g - palVal[idx][1]
			eb := b - palVal[idx][2]

			spreadRGBErr(row0, row1, row2, x, y, w, h, step, er, eg, eb, mode)
		}

		row0, row1, row2 = row1, row2, row0
		clear(row2)
	}
}

func spreadRGBErr(r0, r1, r2 [][3]float32, x, y, w, h, step int, er, eg, eb float32, mode DitherMode) {
	add := func(row [][3]float32, col int, k float32) {
		if col >= 0 && col < w {
			row[col][0] += er * k
			row[col][1] += eg * k
			row[col][2] += eb * k
		}
	}

	switch mode {
	case DitherAtkinson:
		const k = float32(1.0 / 8.0)
		add(r0, x+1, k)
		add(r0, x+2, k)
		if y+1 < h {
			add(r1, x-1, k)
			add(r1, x, k)
			add(r1, x+1, k)
		}
		if y+2 < h {
			add(r2, x, k)
		}

	case DitherJarvis:
		// Jarvis-Judice-Ninke: (7,5) / (3,5,7,5,3) / (1,3,5,3,1) ÷ 48.
		const inv = float32(1.0 / 48.0)
		add(r0, x+step, 7*inv)
		add(r0, x+2*step, 5*inv)
		if y+1 < h {
			add(r1, x-2*step, 3*inv)
			add(r1, x-step, 5*inv)
			add(r1, x, 7*inv)
			add(r1, x+step, 5*inv)
			add(r1, x+2*step, 3*inv)
		}
		if y+2 < h {
			add(r2, x-2*step, 1*inv)
			add(r2, x-step, 3*inv)
			add(r2, x, 5*inv)
			add(r2, x+step, 3*inv)
			add(r2, x+2*step, 1*inv)
		}

	case DitherStucki:
		// Stucki: (8,4) / (2,4,8,4,2) / (1,2,4,2,1) ÷ 42.
		const inv = float32(1.0 / 42.0)
		add(r0, x+step, 8*inv)
		add(r0, x+2*step, 4*inv)
		if y+1 < h {
			add(r1, x-2*step, 2*inv)
			add(r1, x-step, 4*inv)
			add(r1, x, 8*inv)
			add(r1, x+step, 4*inv)
			add(r1, x+2*step, 2*inv)
		}
		if y+2 < h {
			add(r2, x-2*step, 1*inv)
			add(r2, x-step, 2*inv)
			add(r2, x, 4*inv)
			add(r2, x+step, 2*inv)
			add(r2, x+2*step, 1*inv)
		}

	default:
		// Serpentine Floyd-Steinberg (7/16, 3/16, 5/16, 1/16).
		const inv = float32(1.0 / 16.0)
		add(r0, x+step, 7*inv)
		if y+1 < h {
			add(r1, x-step, 3*inv)
			add(r1, x, 5*inv)
			add(r1, x+step, 1*inv)
		}
	}
}

func spreadScalarErrMode(r0, r1, r2 []float32, x, y, w, h, step int, errV float32, mode DitherMode) {
	add := func(row []float32, col int, k float32) {
		if col >= 0 && col < w {
			row[col] += errV * k
		}
	}
	switch mode {
	case DitherAtkinson:
		const k = float32(1.0 / 8.0)
		add(r0, x+1, k)
		add(r0, x+2, k)
		if y+1 < h {
			add(r1, x-1, k)
			add(r1, x, k)
			add(r1, x+1, k)
		}
		if y+2 < h {
			add(r2, x, k)
		}

	case DitherJarvis:
		const inv = float32(1.0 / 48.0)
		add(r0, x+step, 7*inv)
		add(r0, x+2*step, 5*inv)
		if y+1 < h {
			add(r1, x-2*step, 3*inv)
			add(r1, x-step, 5*inv)
			add(r1, x, 7*inv)
			add(r1, x+step, 5*inv)
			add(r1, x+2*step, 3*inv)
		}
		if y+2 < h {
			add(r2, x-2*step, 1*inv)
			add(r2, x-step, 3*inv)
			add(r2, x, 5*inv)
			add(r2, x+step, 3*inv)
			add(r2, x+2*step, 1*inv)
		}

	case DitherStucki:
		const inv = float32(1.0 / 42.0)
		add(r0, x+step, 8*inv)
		add(r0, x+2*step, 4*inv)
		if y+1 < h {
			add(r1, x-2*step, 2*inv)
			add(r1, x-step, 4*inv)
			add(r1, x, 8*inv)
			add(r1, x+step, 4*inv)
			add(r1, x+2*step, 2*inv)
		}
		if y+2 < h {
			add(r2, x-2*step, 1*inv)
			add(r2, x-step, 2*inv)
			add(r2, x, 4*inv)
			add(r2, x+step, 2*inv)
			add(r2, x+2*step, 1*inv)
		}

	default:
		const inv = float32(1.0 / 16.0)
		add(r0, x+step, 7*inv)
		if y+1 < h {
			add(r1, x-step, 3*inv)
			add(r1, x, 5*inv)
			add(r1, x+step, 1*inv)
		}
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
		var rampBuf [96]rune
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
	if mode.IsErrorDiffusion() {
		ditherGradientHalfBlockErrDiff(dst, x, y, w, h, x0, y0, x1, y1, from, to, vertical, mode)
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

// DitherGradientRectAnimated renders a temporally animated dithered gradient
// across (x, y, w, h) at frame index frame. Ordered modes run with 0 allocs/op.
func DitherGradientRectAnimated(dst *Buffer, x, y, w, h int, from, to Color, vertical bool, mode DitherMode, ramp string, frame uint64) {
	if frame == 0 || mode == DitherNone || mode.IsErrorDiffusion() || ramp != "" {
		DitherGradientRect(dst, x, y, w, h, from, to, vertical, mode, ramp)
		return
	}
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
			if tTop > OrderedThresholdAnimated(px, pyTop, frame, mode) {
				cTop = to
			} else {
				cTop = from
			}
			if tBot > OrderedThresholdAnimated(px, pyBot, frame, mode) {
				cBot = to
			} else {
				cBot = from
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

	if mode.IsErrorDiffusion() {
		const maxStackW = 512
		var stackErr [3][maxStackW]float32
		var r0, r1, r2 []float32
		if w <= maxStackW {
			r0, r1, r2 = stackErr[0][:w], stackErr[1][:w], stackErr[2][:w]
		} else {
			r0, r1, r2 = make([]float32, w), make([]float32, w), make([]float32, w)
		}
		for ly := 0; ly < h; ly++ {
			row := y + ly
			xStart, xEnd, step := 0, w, 1
			if mode != DitherAtkinson && ly&1 == 1 {
				xStart, xEnd, step = w-1, -1, -1
			}
			for lx := xStart; lx != xEnd; lx += step {
				var t float64
				if vertical {
					t = float64(ly) / hDenom
				} else {
					t = float64(lx) / wDenom
				}
				val := clamp01(t + float64(r0[lx]))
				idx := max(0, min(n-1, int(math.Round(val*maxIdx))))
				quant := float64(idx) / max(1.0, maxIdx)
				spreadScalarErrMode(r0, r1, r2, lx, ly, w, h, step, float32(val-quant), mode)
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
			idx := max(0, min(n-1, int(math.Round(v))))
			dst.setCellWithWidth(col, row, runes[idx], 1, Style{Fg: to, Bg: from})
		}
	}
}

func ditherGradientHalfBlockErrDiff(dst *Buffer, x, y, w, h, x0, y0, x1, y1 int, from, to Color, vertical bool, mode DitherMode) {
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
		xStart, xEnd, step := 0, w, 1
		if mode != DitherAtkinson && py&1 == 1 {
			xStart, xEnd, step = w-1, -1, -1
		}
		for px := xStart; px != xEnd; px += step {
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
			spreadScalarErrMode(r0, r1, r2, px, py, w, subH, step, float32(val-quant), mode)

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

// ImageOpts configures image-to-terminal rendering in RenderImageHalfBlock,
// RenderImageASCII, RenderImageBraille, and RenderImageQuad.
type ImageOpts struct {
	Dither        DitherMode
	Palette       []Color
	Ramp          string
	Colorize      bool
	ColorizeBg    bool
	Invert        bool
	EdgeAware     bool
	EdgeThreshold float64
	Contrast      float64
	Gamma         float64
	LinearDither  bool
}

// RenderImageHalfBlock resamples img to w × 2h pixels, optionally dithers to
// opts.Palette, and renders it via Unicode half-blocks onto dst at (x, y).
func RenderImageHalfBlock(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	grid := FromImage(img, w, h*2)
	if len(opts.Palette) > 0 {
		ditherGridIntoSpace(grid, grid, opts.Palette, opts.Dither, opts.LinearDither)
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
// through opts.Ramp (defaulting to RampASCII) with optional Sobel edge-aware
// directional glyphs, contrast/gamma shaping, dithering, and color.
func RenderImageASCII(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	grid := FromImage(img, w, h)
	RenderGridASCII(dst, x, y, grid, opts)
}

// RenderGridASCII renders an existing PixelGrid directly as ASCII art into dst
// at (x, y) using opts (shade ramp, optional Sobel directional edge detection,
// contrast/gamma shaping, dithering, and foreground/background colorization).
func RenderGridASCII(dst *Buffer, x, y int, grid *PixelGrid, opts ImageOpts) {
	if dst == nil || grid == nil || grid.Width <= 0 || grid.Height <= 0 {
		return
	}
	w, h := grid.Width, grid.Height
	rampStr := opts.Ramp
	if rampStr == "" {
		if opts.EdgeAware {
			rampStr = RampASCIIDetailed
		} else {
			rampStr = RampASCII
		}
	}
	var rampBuf [96]rune
	n := 0
	for _, r := range rampStr {
		if n < len(rampBuf) {
			rampBuf[n] = r
			n++
		}
	}
	if n == 0 {
		return
	}
	runes := rampBuf[:n]

	var colorGrid *PixelGrid
	if opts.Colorize {
		if len(opts.Palette) > 0 {
			colorGrid = NewPixelGrid(w, h)
			ditherGridIntoSpace(colorGrid, grid, opts.Palette, opts.Dither, opts.LinearDither)
		} else {
			colorGrid = grid
		}
	}

	contrast := opts.Contrast
	if contrast <= 0 {
		contrast = 1.0
	}
	gamma := opts.Gamma
	if gamma <= 0 {
		gamma = 1.0
	}
	edgeThresh := opts.EdgeThreshold
	if edgeThresh <= 0 {
		edgeThresh = 0.22
	}

	// Precompute adjusted luminance map when edge detection is enabled.
	var lumaMap []float32
	if opts.EdgeAware {
		lumaMap = make([]float32, w*h)
		for i, px := range grid.Pixels {
			lumaMap[i] = float32(shapeLuma(pixelLuma(px), contrast, gamma, opts.Invert))
		}
	}

	maxIdx := float64(n - 1)
	useErrDiff := opts.Dither.IsErrorDiffusion()

	const maxStackW = 512
	var stackErr [3][maxStackW]float32
	var r0, r1, r2 []float32
	if useErrDiff {
		if w <= maxStackW {
			r0, r1, r2 = stackErr[0][:w], stackErr[1][:w], stackErr[2][:w]
		} else {
			r0, r1, r2 = make([]float32, w), make([]float32, w), make([]float32, w)
		}
	}

	for ly := 0; ly < h; ly++ {
		off := ly * w
		xStart, xEnd, step := 0, w, 1
		if useErrDiff && opts.Dither != DitherAtkinson && ly&1 == 1 {
			xStart, xEnd, step = w-1, -1, -1
		}

		for lx := xStart; lx != xEnd; lx += step {
			var lum float64
			if lumaMap != nil {
				lum = float64(lumaMap[off+lx])
			} else {
				lum = shapeLuma(pixelLuma(grid.Pixels[off+lx]), contrast, gamma, opts.Invert)
			}

			var idx int
			if useErrDiff {
				val := clamp01(lum + float64(r0[lx]))
				idx = max(0, min(n-1, int(math.Round(val*maxIdx))))
				quant := float64(idx) / max(1.0, maxIdx)
				spreadScalarErrMode(r0, r1, r2, lx, ly, w, h, step, float32(val-quant), opts.Dither)
			} else {
				v := lum * maxIdx
				if opts.Dither != DitherNone && n > 1 {
					v += OrderedThreshold(lx, ly, opts.Dither) - 0.5
				}
				idx = max(0, min(n-1, int(math.Round(v))))
			}

			ch := runes[idx]
			if opts.EdgeAware && lx > 0 && lx < w-1 && ly > 0 && ly < h-1 {
				if edgeCh, ok := sobelEdgeGlyph(lumaMap, w, lx, ly, edgeThresh); ok {
					ch = edgeCh
				}
			}

			var st Style
			if colorGrid != nil {
				fg := colorGrid.Pixels[off+lx]
				st.Fg = fg
				if opts.ColorizeBg {
					r8, g8, b8 := fg.ToRGB()
					st.Bg = RGB(uint8(float64(r8)*0.18), uint8(float64(g8)*0.18), uint8(float64(b8)*0.18))
				}
			}
			dst.Set(x+lx, y+ly, ch, st)
		}
		if useErrDiff {
			r0, r1, r2 = r1, r2, r0
			clear(r2)
		}
	}
}

func shapeLuma(lum, contrast, gamma float64, invert bool) float64 {
	if invert {
		lum = 1.0 - lum
	}
	if gamma != 1.0 && lum > 0 {
		lum = math.Pow(lum, gamma)
	}
	if contrast != 1.0 {
		lum = (lum-0.5)*contrast + 0.5
	}
	return clamp01(lum)
}

// sobelEdgeGlyph applies a 3×3 Sobel operator at (x, y) and returns a
// directional ASCII stroke ('|', '_', '/', '\') perpendicular to the gradient
// when edge magnitude exceeds threshold.
func sobelEdgeGlyph(luma []float32, w, x, y int, thresh float64) (rune, bool) {
	tl := float64(luma[(y-1)*w+(x-1)])
	tc := float64(luma[(y-1)*w+x])
	tr := float64(luma[(y-1)*w+(x+1)])
	ml := float64(luma[y*w+(x-1)])
	mr := float64(luma[y*w+(x+1)])
	bl := float64(luma[(y+1)*w+(x-1)])
	bc := float64(luma[(y+1)*w+x])
	br := float64(luma[(y+1)*w+(x+1)])

	gx := -tl + tr - 2*ml + 2*mr - bl + br
	gy := -tl - 2*tc - tr + bl + 2*bc + br
	mag := math.Hypot(gx, gy) * 0.25
	if mag < thresh {
		return 0, false
	}

	// Tangent angle is perpendicular to gradient (gx, gy).
	angle := math.Atan2(gy, gx) + math.Pi*0.5
	if angle < 0 {
		angle += math.Pi
	}
	if angle >= math.Pi {
		angle -= math.Pi
	}

	switch {
	case angle < math.Pi*0.125 || angle >= math.Pi*0.875:
		return '-', true
	case angle < math.Pi*0.375:
		return '\\', true
	case angle < math.Pi*0.625:
		return '|', true
	default:
		return '/', true
	}
}

// RenderImageBraille resamples img to 2w × 4h dots, dithers luminance to 1-bit
// Braille dots using opts.Dither (supporting Bayer, BlueNoise, IGN,
// Floyd-Steinberg, Jarvis, Stucki, and Atkinson), and renders onto dst at (x, y).
func RenderImageBraille(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts, st Style) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	bw, bh := w*2, h*4
	grid := FromImage(img, bw, bh)
	bc := NewBrailleCanvas(w, h)

	contrast := opts.Contrast
	if contrast <= 0 {
		contrast = 1.0
	}
	gamma := opts.Gamma
	if gamma <= 0 {
		gamma = 1.0
	}

	useErrDiff := opts.Dither.IsErrorDiffusion()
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
		if useErrDiff && opts.Dither != DitherAtkinson && py&1 == 1 {
			xStart, xEnd, step = bw-1, -1, -1
		}
		for px := xStart; px != xEnd; px += step {
			col := grid.Pixels[off+px]
			lum := shapeLuma(pixelLuma(col), contrast, gamma, opts.Invert)
			var on bool
			if useErrDiff {
				val := clamp01(lum + float64(r0[px]))
				var quant float64
				if val >= 0.5 {
					on = true
					quant = 1.0
				}
				spreadScalarErrMode(r0, r1, r2, px, py, bw, bh, step, float32(val-quant), opts.Dither)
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

// RenderImageQuad resamples img to 2w × 2h quarter-block pixels, dithers
// luminance to 1-bit quadrant masks, and renders onto dst at (x, y).
func RenderImageQuad(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts, st Style) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	qw, qh := w*2, h*2
	grid := FromImage(img, qw, qh)
	qc := NewQuadCanvas(w, h)

	contrast := opts.Contrast
	if contrast <= 0 {
		contrast = 1.0
	}
	gamma := opts.Gamma
	if gamma <= 0 {
		gamma = 1.0
	}

	useErrDiff := opts.Dither.IsErrorDiffusion()
	const maxStackW = 512
	var stackErr [3][maxStackW]float32
	var r0, r1, r2 []float32
	if useErrDiff {
		if qw <= maxStackW {
			r0, r1, r2 = stackErr[0][:qw], stackErr[1][:qw], stackErr[2][:qw]
		} else {
			r0, r1, r2 = make([]float32, qw), make([]float32, qw), make([]float32, qw)
		}
	}

	for py := 0; py < qh; py++ {
		off := py * qw
		xStart, xEnd, step := 0, qw, 1
		if useErrDiff && opts.Dither != DitherAtkinson && py&1 == 1 {
			xStart, xEnd, step = qw-1, -1, -1
		}
		for px := xStart; px != xEnd; px += step {
			lum := shapeLuma(pixelLuma(grid.Pixels[off+px]), contrast, gamma, opts.Invert)
			var on bool
			if useErrDiff {
				val := clamp01(lum + float64(r0[px]))
				var quant float64
				if val >= 0.5 {
					on = true
					quant = 1.0
				}
				spreadScalarErrMode(r0, r1, r2, px, py, qw, qh, step, float32(val-quant), opts.Dither)
			} else if opts.Dither == DitherNone {
				on = lum >= 0.5
			} else {
				on = lum > OrderedThreshold(px, py, opts.Dither)
			}
			if on {
				qc.Set(px, py, true)
			}
		}
		if useErrDiff {
			r0, r1, r2 = r1, r2, r0
			clear(r2)
		}
	}

	qc.Render(dst, x, y, st)
}

// RenderImageSextant resamples img to 2w × 3h solid Unicode 13 sextant
// sub-pixels (3× finer than half-blocks with zero dot gaps) and renders onto
// dst at (x, y).
func RenderImageSextant(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 {
		return
	}
	grid := FromImage(img, w*2, h*3)
	if len(opts.Palette) > 0 {
		ditherGridIntoSpace(grid, grid, opts.Palette, opts.Dither, opts.LinearDither)
	}
	sc := &SextantCanvas{
		CellW:  w,
		CellH:  h,
		Width:  w * 2,
		Height: h * 3,
		Pixels: grid.Pixels,
	}
	sc.Render(dst, x, y)
}

// RenderImageBrailleDual resamples img to 2w × 4h micro-pixels (4× finer than
// half-blocks!) and packs every cell into optimal dual-color fg/bg Braille dots.
func RenderImageBrailleDual(dst *Buffer, x, y, w, h int, img image.Image, opts ImageOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	bw, bh := w*2, h*4
	grid := FromImage(img, bw, bh)
	if len(opts.Palette) > 0 {
		ditherGridIntoSpace(grid, grid, opts.Palette, opts.Dither, opts.LinearDither)
	}
	cxStart := max(0, -x)
	cyStart := max(0, -y)
	cxEnd := min(w, dst.Width-x)
	cyEnd := min(h, dst.Height-y)
	for cy := cyStart; cy < cyEnd; cy++ {
		dy := y + cy
		for cx := cxStart; cx < cxEnd; cx++ {
			r, st := packBrailleDualCell(grid.Pixels, bw, cx*2, cy*4)
			dst.setCellWithWidth(x+cx, dy, r, 1, st)
		}
	}
}

func pixelLuma(c Color) float64 {
	r, g, b := c.ToRGB()
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
}
