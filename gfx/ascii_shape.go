package gfx

import (
	"image"
	"image/color"
	"math"
	"strings"
)

// ShapeColorMode selects coloring for 6D shape-matching ASCII rendering.
type ShapeColorMode uint8

const (
	// ShapeMono renders crisp monochrome glyphs (default white-on-black).
	ShapeMono ShapeColorMode = iota
	// ShapeTrueColor tints every glyph with its sampled cell RGB foreground on
	// a clean solid background.
	ShapeTrueColor
	// ShapeDualColor tints foreground with full RGB and background with a
	// subtle darkened tint for rich photographic terminal density.
	ShapeDualColor
)

// String returns the canonical lowercase name of ShapeColorMode.
func (m ShapeColorMode) String() string {
	switch m {
	case ShapeMono:
		return "mono"
	case ShapeTrueColor:
		return "truecolor"
	case ShapeDualColor:
		return "dualcolor"
	default:
		return "mono"
	}
}

// ShapeFitMode controls aspect-ratio fitting when resampling images into
// terminal cells (assuming a 2:1 cell height-to-width ratio).
type ShapeFitMode uint8

const (
	// ShapeFitCover fills the full w×h viewport using a centered aspect-preserving crop.
	ShapeFitCover ShapeFitMode = iota
	// ShapeFitContain preserves the entire image centered inside w×h with padding.
	ShapeFitContain
	// ShapeFitStretch stretches the image directly onto w×h cells.
	ShapeFitStretch
)

// String returns the canonical lowercase name of ShapeFitMode.
func (m ShapeFitMode) String() string {
	switch m {
	case ShapeFitCover:
		return "cover"
	case ShapeFitContain:
		return "contain"
	case ShapeFitStretch:
		return "stretch"
	default:
		return "cover"
	}
}

// Built-in character sets for 6D shape-matching ASCII rendering.
const (
	// ShapeCharsetFull includes all 95 printable ASCII glyphs (U+0020..U+007E).
	ShapeCharsetFull = ""
	// ShapeCharsetPro is a clean, clutter-free photographic ASCII set removing
	// noisy brackets and digits so curves and gradients stay silky and cohesive.
	ShapeCharsetPro = " .,'`^\":;~-_!|/\\()<>+*iIlrtcvunyoapbdqEAHMNWOB#@"
	// ShapeCharsetEditorial is a high-contrast geometric glyph set tuned for
	// crisp photographic silhouettes and minimal visual noise.
	ShapeCharsetEditorial = " .,'`^:;!|\\/irtpyuEAEMWB@#$"
	// ShapeCharsetClean removes noisy brackets while keeping rich curves/diagonals.
	ShapeCharsetClean = " .,'`^\"-:;!i|/\\()_=+*?<>0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ#@$&%"
	// ShapeCharsetMinimal produces iconic ultra-clean architectural ASCII.
	ShapeCharsetMinimal = " .,'`^itrypEAWM"
)

// ShapeASCIIOpts configures the 6D internal + 10D external shape-matching ASCII
// renderer (Alex Harri sampling-circle vector matching).
type ShapeASCIIOpts struct {
	// ColorMode chooses monochrome white-on-black, truecolor fg, or dual-tone.
	ColorMode ShapeColorMode
	// FitMode controls 2:1 terminal cell aspect-ratio handling (default Cover).
	FitMode ShapeFitMode
	// Charset restricts candidate glyphs. Empty uses all 95 printable ASCII chars.
	Charset string
	// FgColor overrides monochrome foreground color (defaults to crisp #F5F7FA).
	FgColor Color
	// BgColor overrides backdrop color (defaults to pure #000000).
	BgColor Color
	// InternalContrast applies global per-cell contrast exponentiation (default 2.2).
	InternalContrast float64
	// ExternalContrast applies directional boundary sharpening using surrounding
	// cells (default 2.6). Set to 0 to disable external sharpening.
	ExternalContrast float64
	// BlackPoint crushes luminance below this threshold cleanly to space (default 0.04).
	BlackPoint float64
	// WhitePoint lifts luminance above this threshold cleanly to 1.0 (default 0.94).
	WhitePoint float64
	// Gamma adjusts midtone response (default 1.0; < 1 brightens midtones).
	Gamma float64
	// CellAspect is the terminal cell height/width ratio (default 2.0).
	CellAspect float64
	// Dither optionally adds subtle ordered noise before matching to soften flat bands.
	Dither DitherMode
	// Frame drives temporal animated dithering when Dither != DitherNone.
	Frame uint64
	// Invert flips luminance (useful when rendering dark ink onto a light background).
	Invert bool
	// AutoLevels stretches frame luminance to span [0, 1] using 1%/99% percentiles.
	AutoLevels bool
}

// DefaultShapeASCIIOpts returns tuned defaults producing razor-sharp,
// clutter-free, high-contrast shape-matched ASCII art with pure black backdrops.
func DefaultShapeASCIIOpts() ShapeASCIIOpts {
	return ShapeASCIIOpts{
		ColorMode:        ShapeMono,
		FitMode:          ShapeFitCover,
		Charset:          ShapeCharsetPro,
		FgColor:          RGB(245, 247, 250),
		BgColor:          RGB(0, 0, 0),
		InternalContrast: 2.2,
		ExternalContrast: 2.6,
		BlackPoint:       0.04,
		WhitePoint:       0.94,
		Gamma:            1.0,
		CellAspect:       2.0,
		Dither:           DitherNone,
	}
}

type asciiShapeGlyph struct {
	r rune
	v [6]float32
}

// asciiShapeTable stores pre-calibrated 6D internal sampling-circle vectors
// averaged across DejaVuSansMono and LiberationMono for universal terminal parity.
// Circle centers (u, v): TL(0.28,0.22), TR(0.72,0.27), ML(0.28,0.47),
// MR(0.72,0.53), BL(0.28,0.72), BR(0.72,0.77).
var asciiShapeTable = [95]asciiShapeGlyph{
	{' ', [6]float32{0.0000, 0.0000, 0.0000, 0.0000, 0.0000, 0.0000}},
	{'!', [6]float32{0.4832, 0.5074, 0.3560, 0.2972, 0.2179, 0.1901}},
	{'"', [6]float32{0.7120, 0.5939, 0.1583, 0.0698, 0.0000, 0.0000}},
	{'#', [6]float32{0.6053, 0.9471, 0.8590, 0.7618, 0.6850, 0.2836}},
	{'$', [6]float32{0.9682, 0.7823, 0.7570, 0.7772, 0.7019, 0.7241}},
	{'%', [6]float32{0.8594, 0.5370, 0.7350, 0.7810, 0.4254, 0.5508}},
	{'&', [6]float32{0.7814, 0.4831, 0.7619, 0.7261, 0.7376, 0.7298}},
	{'\'', [6]float32{0.5137, 0.4729, 0.1075, 0.0283, 0.0000, 0.0000}},
	{'(', [6]float32{0.5904, 0.4933, 0.4937, 0.2600, 0.5898, 0.4434}},
	{')', [6]float32{0.5043, 0.5658, 0.3082, 0.4863, 0.5394, 0.5145}},
	{'*', [6]float32{0.7314, 0.7428, 0.3102, 0.1672, 0.0000, 0.0000}},
	{'+', [6]float32{0.2128, 0.3632, 0.6427, 0.5877, 0.2581, 0.1234}},
	{',', [6]float32{0.0000, 0.0000, 0.0520, 0.0672, 0.5466, 0.3349}},
	{'-', [6]float32{0.0000, 0.0000, 0.2264, 0.2287, 0.0762, 0.0048}},
	{'.', [6]float32{0.0000, 0.0000, 0.0306, 0.0986, 0.3221, 0.2835}},
	{'/', [6]float32{0.0810, 0.5722, 0.4109, 0.3344, 0.5005, 0.0107}},
	{'0', [6]float32{0.8478, 0.8312, 0.7279, 0.7370, 0.6696, 0.5382}},
	{'1', [6]float32{0.7501, 0.6634, 0.4300, 0.5633, 0.6031, 0.6123}},
	{'2', [6]float32{0.6473, 0.8310, 0.3731, 0.5184, 0.7594, 0.4159}},
	{'3', [6]float32{0.6225, 0.8377, 0.3212, 0.7330, 0.5308, 0.5724}},
	{'4', [6]float32{0.5003, 0.8462, 0.6773, 0.7727, 0.4972, 0.4467}},
	{'5', [6]float32{0.9233, 0.6181, 0.5491, 0.6339, 0.5246, 0.5523}},
	{'6', [6]float32{0.8219, 0.7074, 0.7851, 0.6341, 0.6583, 0.5650}},
	{'7', [6]float32{0.5692, 0.8602, 0.3536, 0.4495, 0.3955, 0.1873}},
	{'8', [6]float32{0.8759, 0.8371, 0.7316, 0.7173, 0.6991, 0.5693}},
	{'9', [6]float32{0.8914, 0.8228, 0.6033, 0.7899, 0.5145, 0.5099}},
	{':', [6]float32{0.1671, 0.2357, 0.2358, 0.2245, 0.3221, 0.2835}},
	{';', [6]float32{0.1671, 0.2357, 0.2345, 0.2213, 0.5405, 0.4525}},
	{'<', [6]float32{0.1636, 0.4045, 0.5867, 0.5297, 0.2262, 0.2752}},
	{'=', [6]float32{0.2305, 0.3012, 0.6198, 0.5561, 0.3436, 0.1706}},
	{'>', [6]float32{0.3410, 0.2532, 0.5807, 0.5601, 0.3780, 0.0633}},
	{'?', [6]float32{0.6425, 0.8444, 0.3140, 0.4241, 0.2808, 0.1808}},
	{'@', [6]float32{0.7911, 0.9740, 0.8186, 0.8256, 0.9482, 0.7381}},
	{'A', [6]float32{0.7590, 0.7944, 0.7476, 0.7249, 0.6002, 0.4111}},
	{'B', [6]float32{0.9770, 0.8675, 0.7998, 0.7702, 0.7660, 0.5801}},
	{'C', [6]float32{0.8472, 0.5492, 0.5985, 0.1469, 0.6570, 0.4767}},
	{'D', [6]float32{1.0000, 0.7780, 0.5555, 0.6026, 0.7900, 0.5111}},
	{'E', [6]float32{0.9616, 0.6126, 0.7805, 0.3937, 0.7560, 0.4537}},
	{'F', [6]float32{0.9378, 0.5547, 0.7701, 0.3054, 0.4534, 0.0028}},
	{'G', [6]float32{0.8599, 0.5778, 0.6758, 0.5434, 0.6645, 0.6088}},
	{'H', [6]float32{0.5688, 0.6777, 0.7930, 0.7657, 0.4474, 0.3511}},
	{'I', [6]float32{0.8639, 0.8058, 0.4740, 0.5226, 0.6816, 0.5340}},
	{'J', [6]float32{0.3659, 0.8321, 0.1171, 0.5674, 0.5749, 0.5046}},
	{'K', [6]float32{0.7489, 0.5653, 1.0000, 0.5735, 0.4696, 0.4069}},
	{'L', [6]float32{0.5807, 0.0007, 0.5656, 0.1094, 0.7283, 0.4597}},
	{'M', [6]float32{0.8938, 0.9652, 0.9271, 0.8151, 0.3942, 0.3049}},
	{'N', [6]float32{0.9119, 0.7200, 0.8942, 0.8984, 0.5023, 0.5530}},
	{'O', [6]float32{0.8902, 0.8454, 0.5921, 0.6006, 0.6973, 0.5589}},
	{'P', [6]float32{0.9653, 0.8877, 0.7809, 0.4490, 0.4568, 0.0000}},
	{'Q', [6]float32{0.8902, 0.8456, 0.5915, 0.5991, 0.8072, 0.8972}},
	{'R', [6]float32{0.9896, 0.8743, 0.8519, 0.7156, 0.4481, 0.3785}},
	{'S', [6]float32{0.9077, 0.5427, 0.5690, 0.6246, 0.5304, 0.5800}},
	{'T', [6]float32{0.9847, 0.9124, 0.4670, 0.4494, 0.3896, 0.2753}},
	{'U', [6]float32{0.5685, 0.5939, 0.5605, 0.5843, 0.7021, 0.5686}},
	{'V', [6]float32{0.5840, 0.6013, 0.5961, 0.6113, 0.5938, 0.4120}},
	{'W', [6]float32{0.5819, 0.7295, 0.9929, 1.0000, 0.6759, 0.4717}},
	{'X', [6]float32{0.5830, 0.6528, 0.7478, 0.7053, 0.4652, 0.3635}},
	{'Y', [6]float32{0.5865, 0.6048, 0.6302, 0.5672, 0.3883, 0.2734}},
	{'Z', [6]float32{0.5828, 0.9468, 0.4293, 0.4677, 0.7992, 0.4886}},
	{'[', [6]float32{0.7527, 0.6292, 0.4866, 0.3046, 0.6951, 0.5846}},
	{'\\', [6]float32{0.5826, 0.1162, 0.4161, 0.4203, 0.1411, 0.4014}},
	{']', [6]float32{0.7062, 0.6926, 0.3413, 0.4751, 0.6525, 0.6321}},
	{'^', [6]float32{0.6984, 0.6756, 0.2485, 0.1743, 0.0055, 0.0000}},
	{'_', [6]float32{0.0000, 0.0000, 0.0000, 0.0000, 0.1633, 0.2424}},
	{'`', [6]float32{0.3000, 0.1822, 0.0000, 0.0000, 0.0000, 0.0000}},
	{'a', [6]float32{0.4237, 0.4795, 0.6234, 0.7875, 0.7059, 0.6182}},
	{'b', [6]float32{0.8954, 0.5008, 0.6844, 0.5855, 0.7116, 0.5217}},
	{'c', [6]float32{0.3636, 0.4371, 0.5634, 0.2479, 0.6131, 0.4225}},
	{'d', [6]float32{0.4175, 0.9246, 0.5973, 0.6556, 0.6532, 0.5967}},
	{'e', [6]float32{0.3972, 0.4862, 0.7762, 0.6057, 0.6872, 0.3921}},
	{'f', [6]float32{0.9466, 1.0000, 0.6228, 0.3884, 0.3922, 0.1898}},
	{'g', [6]float32{0.4194, 0.5704, 0.6003, 0.6653, 0.8104, 1.0000}},
	{'h', [6]float32{0.8833, 0.4994, 0.6476, 0.5483, 0.4169, 0.3278}},
	{'i', [6]float32{0.5752, 0.4772, 0.5229, 0.5184, 0.6301, 0.5546}},
	{'j', [6]float32{0.5318, 0.5607, 0.4521, 0.4853, 0.6479, 0.6053}},
	{'k', [6]float32{0.6579, 0.3077, 0.8658, 0.6458, 0.5091, 0.3662}},
	{'l', [6]float32{0.7981, 0.5620, 0.4438, 0.4750, 0.3946, 0.4203}},
	{'m', [6]float32{0.5140, 0.6457, 0.9354, 0.9049, 0.7016, 0.5239}},
	{'n', [6]float32{0.4645, 0.5010, 0.6057, 0.5485, 0.4169, 0.3278}},
	{'o', [6]float32{0.4116, 0.4960, 0.5867, 0.5815, 0.6443, 0.5196}},
	{'p', [6]float32{0.4817, 0.4992, 0.6459, 0.5833, 1.0000, 0.5228}},
	{'q', [6]float32{0.4141, 0.5789, 0.5931, 0.6593, 0.6502, 0.9311}},
	{'r', [6]float32{0.3548, 0.4440, 0.5934, 0.2557, 0.4172, 0.0674}},
	{'s', [6]float32{0.3963, 0.3645, 0.5848, 0.5845, 0.4778, 0.5229}},
	{'t', [6]float32{0.7552, 0.5524, 0.6488, 0.3813, 0.5188, 0.3961}},
	{'u', [6]float32{0.2279, 0.2969, 0.4833, 0.5766, 0.6396, 0.5804}},
	{'v', [6]float32{0.2439, 0.3151, 0.5328, 0.5869, 0.6067, 0.4226}},
	{'w', [6]float32{0.1778, 0.2986, 0.7730, 0.8684, 0.7022, 0.4839}},
	{'x', [6]float32{0.2492, 0.3059, 0.6737, 0.7070, 0.4784, 0.3403}},
	{'y', [6]float32{0.2374, 0.3043, 0.5042, 0.5951, 0.9009, 0.6199}},
	{'z', [6]float32{0.3684, 0.5539, 0.5532, 0.5334, 0.6982, 0.3662}},
	{'{', [6]float32{0.5816, 0.7237, 0.5403, 0.3980, 0.6706, 0.6750}},
	{'|', [6]float32{0.5259, 0.5316, 0.4035, 0.3875, 0.5601, 0.5093}},
	{'}', [6]float32{0.7395, 0.5463, 0.4115, 0.5191, 0.7593, 0.5125}},
	{'~', [6]float32{0.0149, 0.0437, 0.3426, 0.3268, 0.0154, 0.0000}},
}

// Staggered internal sampling circle centers matching asciiShapeTable calibration.
var internalCircles = [6][2]float64{
	{0.28, 0.22}, // TL
	{0.72, 0.27}, // TR
	{0.28, 0.47}, // ML
	{0.72, 0.53}, // MR
	{0.28, 0.72}, // BL
	{0.72, 0.77}, // BR
}

// External boundary sampling points for each internal circle to compute
// directional silhouette contrast sharpening (Alex Harri external circles).
var externalNeighbors = [6][2][2]float64{
	{{-0.12, 0.22}, {0.28, -0.06}}, // TL affected by left & top outside
	{{1.12, 0.27}, {0.72, -0.06}},  // TR affected by right & top outside
	{{-0.12, 0.47}, {0.02, 0.47}},  // ML affected by left outside
	{{1.12, 0.53}, {0.98, 0.53}},   // MR affected by right outside
	{{-0.12, 0.72}, {0.28, 1.06}},  // BL affected by left & bottom outside
	{{1.12, 0.77}, {0.72, 1.06}},   // BR affected by right & bottom outside
}

// RenderImageShapeASCII renders any image.Image into razor-sharp, photorealistic
// ASCII art inside (x, y, w, h) of dst using 6D internal + 10D external
// sampling-circle vector matching.
func RenderImageShapeASCII(dst *Buffer, x, y, w, h int, img image.Image, opts ShapeASCIIOpts) {
	if dst == nil || img == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	opts = normalizeShapeOpts(opts)

	// Supersample at 4×8 per cell for razor-sharp sub-cell circle integration
	// and fine curve/edge fidelity across any photograph or animation frame.
	const subX = 4
	const subY = 8
	sw, sh := w*subX, h*subY

	// Compute aspect-preserving fit inside (w, h) respecting cell aspect (2:1).
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return
	}

	grid := sampleImageFit(img, sw, sh, opts.FitMode, opts.CellAspect)
	renderSupersampledShapeASCII(dst, x, y, w, h, grid, subX, subY, opts)
}

// RenderGridShapeASCII renders a supersampled PixelGrid directly into (x, y, w, h)
// of dst using 6D+10D shape-matching ASCII. Ideal for real-time procedural
// ASCII animations where grid dimensions are (subX*w) × (subY*h) (or any multiple).
func RenderGridShapeASCII(dst *Buffer, x, y, w, h int, grid *PixelGrid, opts ShapeASCIIOpts) {
	if dst == nil || grid == nil || w <= 0 || h <= 0 || grid.Width <= 0 || grid.Height <= 0 {
		return
	}
	opts = normalizeShapeOpts(opts)
	subX := max(1, grid.Width/w)
	subY := max(1, grid.Height/h)
	if grid.Width%w != 0 || grid.Height%h != 0 {
		// Resample cleanly into 2×4 supersampled buffer.
		res := resamplePixelGrid(grid, w*2, h*4)
		renderSupersampledShapeASCII(dst, x, y, w, h, res, 2, 4, opts)
		return
	}
	renderSupersampledShapeASCII(dst, x, y, w, h, grid, subX, subY, opts)
}

// ShapeASCIIString renders img to a multi-line monochrome ASCII art string.
func ShapeASCIIString(img image.Image, w, h int, opts ShapeASCIIOpts) string {
	if img == nil || w <= 0 || h <= 0 {
		return ""
	}
	buf := NewBuffer(w, h)
	opts.ColorMode = ShapeMono
	RenderImageShapeASCII(buf, 0, 0, w, h, img, opts)
	var b strings.Builder
	b.Grow((w + 1) * h)
	for row := 0; row < h; row++ {
		if row > 0 {
			b.WriteByte('\n')
		}
		for col := 0; col < w; col++ {
			r := buf.At(col, row).Rune
			if r == 0 {
				r = ' '
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeShapeOpts(opts ShapeASCIIOpts) ShapeASCIIOpts {
	if opts.CellAspect <= 0 {
		opts.CellAspect = 2.0
	}
	if opts.InternalContrast <= 0 {
		opts.InternalContrast = 2.4
	}
	if opts.ExternalContrast < 0 {
		opts.ExternalContrast = 0
	}
	if opts.WhitePoint <= opts.BlackPoint {
		opts.BlackPoint = 0.05
		opts.WhitePoint = 0.95
	}
	if opts.Gamma <= 0 {
		opts.Gamma = 1.0
	}
	if !opts.FgColor.IsSet() {
		opts.FgColor = RGB(245, 247, 250)
	}
	if !opts.BgColor.IsSet() {
		opts.BgColor = RGB(0, 0, 0)
	}
	return opts
}

func buildCandidateTable(charset string) []asciiShapeGlyph {
	if charset == "" {
		return asciiShapeTable[:]
	}
	var out []asciiShapeGlyph
	seen := make([]bool, 95)
	for _, r := range charset {
		if r >= 32 && r <= 126 {
			idx := int(r - 32)
			if !seen[idx] {
				seen[idx] = true
				out = append(out, asciiShapeTable[idx])
			}
		}
	}
	if len(out) == 0 {
		return asciiShapeTable[:]
	}
	return out
}

func sampleImageFit(img image.Image, dstW, dstH int, fit ShapeFitMode, cellAspect float64) *PixelGrid {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if fit == ShapeFitStretch || srcW <= 0 || srcH <= 0 || cellAspect <= 0 {
		return FromImage(img, dstW, dstH)
	}

	// Target display aspect in square pixels: dstW cells wide × dstH*cellAspect tall?
	// Our supersampled grid already has subX=2, subY=4 so each sub-pixel has aspect (2/4)*cellAspect = 1.0.
	// Thus targetW/targetH directly equals the visual aspect ratio!
	dstAspect := float64(dstW) / float64(dstH)
	srcAspect := float64(srcW) / float64(srcH)

	if fit == ShapeFitContain {
		var rw, rh int
		if srcAspect > dstAspect {
			rw = dstW
			rh = max(1, int(math.Round(float64(dstW)/srcAspect)))
		} else {
			rh = dstH
			rw = max(1, int(math.Round(float64(dstH)*srcAspect)))
		}
		scaled := FromImage(img, rw, rh)
		out := NewPixelGrid(dstW, dstH)
		ox := (dstW - rw) / 2
		oy := (dstH - rh) / 2
		for y := 0; y < rh; y++ {
			copy(out.Pixels[(oy+y)*dstW+ox:(oy+y)*dstW+ox+rw], scaled.Pixels[y*rw:y*rw+rw])
		}
		return out
	}

	// ShapeFitCover: centered crop matching dstAspect.
	var cropX, cropY, cropW, cropH int
	if srcAspect > dstAspect {
		cropH = srcH
		cropW = max(1, int(math.Round(float64(srcH)*dstAspect)))
		cropX = (srcW - cropW) / 2
	} else {
		cropW = srcW
		cropH = max(1, int(math.Round(float64(srcW)/dstAspect)))
		cropY = (srcH - cropH) / 2
	}
	sub := image.Rect(bounds.Min.X+cropX, bounds.Min.Y+cropY, bounds.Min.X+cropX+cropW, bounds.Min.Y+cropY+cropH)
	cropped := &croppedImage{img: img, rect: sub}
	return FromImage(cropped, dstW, dstH)
}

type croppedImage struct {
	img  image.Image
	rect image.Rectangle
}

func (c *croppedImage) ColorModel() color.Model { return c.img.ColorModel() }
func (c *croppedImage) Bounds() image.Rectangle { return c.rect }
func (c *croppedImage) At(x, y int) color.Color { return c.img.At(x, y) }

func resamplePixelGrid(src *PixelGrid, dstW, dstH int) *PixelGrid {
	dst := NewPixelGrid(dstW, dstH)
	if src.Width <= 0 || src.Height <= 0 || dstW <= 0 || dstH <= 0 {
		return dst
	}
	scaleX := float64(src.Width) / float64(dstW)
	scaleY := float64(src.Height) / float64(dstH)
	for y := 0; y < dstH; y++ {
		sy := min(src.Height-1, int((float64(y)+0.5)*scaleY))
		sRow := sy * src.Width
		dRow := y * dstW
		for x := 0; x < dstW; x++ {
			sx := min(src.Width-1, int((float64(x)+0.5)*scaleX))
			dst.Pixels[dRow+x] = src.Pixels[sRow+sx]
		}
	}
	return dst
}

func renderSupersampledShapeASCII(dst *Buffer, x, y, w, h int, grid *PixelGrid, subX, subY int, opts ShapeASCIIOpts) {
	gw, gh := grid.Width, grid.Height
	// Precompute scalar luminance map for ultra-fast bilinear circle sampling.
	luma := make([]float32, gw*gh)
	for i, px := range grid.Pixels {
		l := pixelLuma(px)
		if opts.Invert {
			l = 1.0 - l
		}
		luma[i] = float32(l)
	}

	bp, wp := opts.BlackPoint, opts.WhitePoint
	if opts.AutoLevels {
		var hist [256]int
		for _, lv := range luma {
			bin := max(0, min(255, int(lv*255.0)))
			hist[bin]++
		}
		total := len(luma)
		loTarget := total / 50
		hiTarget := total - total/100
		sum := 0
		for i := 0; i < 256; i++ {
			sum += hist[i]
			if sum >= loTarget {
				bp = float64(i) / 255.0
				break
			}
		}
		sum = 0
		for i := 0; i < 256; i++ {
			sum += hist[i]
			if sum >= hiTarget {
				wp = float64(i) / 255.0
				break
			}
		}
		if wp-bp < 0.08 {
			bp, wp = 0.02, 0.98
		}
	}

	invSpan := 1.0 / max(1e-4, wp-bp)
	for i, lv := range luma {
		v := (float64(lv) - bp) * invSpan
		if v <= 0 {
			luma[i] = 0
			continue
		}
		if v >= 1 {
			luma[i] = 1
			continue
		}
		if opts.Gamma != 1.0 {
			v = math.Pow(v, opts.Gamma)
		}
		luma[i] = float32(v)
	}

	// Fill clean background first.
	dst.FillRect(x, y, w, h, ' ', Style{Fg: opts.FgColor, Bg: opts.BgColor})
	candidates := buildCandidateTable(opts.Charset)

	sampleBilinear := func(fx, fy float64) float64 {
		if fx < 0 {
			fx = 0
		} else if fx > float64(gw-1) {
			fx = float64(gw - 1)
		}
		if fy < 0 {
			fy = 0
		} else if fy > float64(gh-1) {
			fy = float64(gh - 1)
		}
		x0 := int(fx)
		y0 := int(fy)
		x1 := min(x0+1, gw-1)
		y1 := min(y0+1, gh-1)
		tx := fx - float64(x0)
		ty := fy - float64(y0)
		top := float64(luma[y0*gw+x0])*(1-tx) + float64(luma[y0*gw+x1])*tx
		bot := float64(luma[y1*gw+x0])*(1-tx) + float64(luma[y1*gw+x1])*tx
		return top*(1-ty) + bot*ty
	}

	sampleDisc := func(cellX, cellY int, u, v float64) float64 {
		cx := float64(cellX*subX) + u*float64(subX) - 0.5
		cy := float64(cellY*subY) + v*float64(subY) - 0.5
		rx := float64(subX) * 0.24
		ry := float64(subY) * 0.14
		// 5-tap Gaussian-like disc sample (center weight 2 + 4 cardinal points).
		s := 2.0 * sampleBilinear(cx, cy)
		s += sampleBilinear(cx-rx, cy)
		s += sampleBilinear(cx+rx, cy)
		s += sampleBilinear(cx, cy-ry)
		s += sampleBilinear(cx, cy+ry)
		return s * (1.0 / 6.0)
	}

	xStart := max(0, -x)
	yStart := max(0, -y)
	xEnd := min(w, dst.Width-x)
	yEnd := min(h, dst.Height-y)

	for cy := yStart; cy < yEnd; cy++ {
		dy := y + cy
		for cx := xStart; cx < xEnd; cx++ {
			dx := x + cx

			var vec [6]float64
			maxV := 0.0
			for i := 0; i < 6; i++ {
				val := sampleDisc(cx, cy, internalCircles[i][0], internalCircles[i][1])
				if opts.Dither != DitherNone {
					th := OrderedThresholdAnimated(cx*2+(i&1), cy*3+(i/2), opts.Frame, opts.Dither)
					val = clamp01(val + (th-0.5)*0.14)
				}
				vec[i] = val
				if val > maxV {
					maxV = val
				}
			}

			// Pure shadow cells collapse cleanly to blank space.
			if maxV <= 0.01 {
				continue
			}

			// Stage 1: Alex Harri external directional contrast sharpening.
			// Dark neighbors push boundary components sharply toward zero, carving
			// ultra-clean silhouettes against empty space.
			if opts.ExternalContrast > 0 {
				for i := 0; i < 6; i++ {
					extA := sampleDisc(cx, cy, externalNeighbors[i][0][0], externalNeighbors[i][0][1])
					extB := sampleDisc(cx, cy, externalNeighbors[i][1][0], externalNeighbors[i][1][1])
					extMax := max(vec[i], max(extA, extB))
					if extMax > 1e-4 {
						ratio := vec[i] / extMax
						sharpened := math.Pow(ratio, opts.ExternalContrast) * vec[i]
						vec[i] = 0.50*vec[i] + 0.50*sharpened
					}
				}
			}

			// Stage 2: Global per-cell contrast exponentiation (keeps dense blocks
			// solid inside bright regions while edges snap cleanly to strokes).
			if maxV > 1e-4 && opts.InternalContrast != 1.0 {
				invMax := 1.0 / maxV
				for i := 0; i < 6; i++ {
					n := clamp01(vec[i] * invMax)
					vec[i] = math.Pow(n, opts.InternalContrast) * maxV
				}
			}

			// Weighted 6D shape + total-density + horizontal/vertical edge gradient
			// matching so curves stay continuous and smooth instead of picking noisy glyphs.
			v0, v1, v2 := float32(vec[0]), float32(vec[1]), float32(vec[2])
			v3, v4, v5 := float32(vec[3]), float32(vec[4]), float32(vec[5])
			vSum := (v0 + v1 + v2 + v3 + v4 + v5) * (1.0 / 6.0)
			vGX := (v1 + v3 + v5) - (v0 + v2 + v4)
			vGY := (v4 + v5) - (v0 + v1)

			bestRune := ' '
			bestDist := float32(math.MaxFloat32)
			for i := range candidates {
				g := &candidates[i]
				d0 := v0 - g.v[0]
				d1 := v1 - g.v[1]
				d2 := v2 - g.v[2]
				d3 := v3 - g.v[3]
				d4 := v4 - g.v[4]
				d5 := v5 - g.v[5]
				shapeD := d0*d0 + d1*d1 + d2*d2 + d3*d3 + d4*d4 + d5*d5
				gSum := (g.v[0] + g.v[1] + g.v[2] + g.v[3] + g.v[4] + g.v[5]) * (1.0 / 6.0)
				dSum := vSum - gSum
				gGX := (g.v[1] + g.v[3] + g.v[5]) - (g.v[0] + g.v[2] + g.v[4])
				gGY := (g.v[4] + g.v[5]) - (g.v[0] + g.v[1])
				dGX := vGX - gGX
				dGY := vGY - gGY
				d := shapeD + 0.50*dSum*dSum + 0.14*(dGX*dGX+dGY*dGY)
				if d < bestDist {
					bestDist = d
					bestRune = g.r
				}
			}

			st := Style{Fg: opts.FgColor, Bg: opts.BgColor}
			if opts.ColorMode != ShapeMono {
				avg := averageCellRGB(grid, cx, cy, subX, subY)
				r8, g8, b8 := avg.ToRGB()
				// Prevent double-darkening: glyph coverage already encodes luminance,
				// so lift the chromatic fg gently toward full saturation/brightness.
				maxCh := float64(max(r8, max(g8, b8)))
				if maxCh > 1 && maxCh < 200 {
					boost := math.Min(2.4, 215.0/maxCh)
					r8 = uint8(min(255.0, float64(r8)*boost))
					g8 = uint8(min(255.0, float64(g8)*boost))
					b8 = uint8(min(255.0, float64(b8)*boost))
				}
				st.Fg = RGB(r8, g8, b8)
				if opts.ColorMode == ShapeDualColor {
					st.Bg = RGB(uint8(float64(r8)*0.16), uint8(float64(g8)*0.16), uint8(float64(b8)*0.16))
				}
			} else if maxV > 0.72 {
				st = st.Bold()
			}
			dst.setCellWithWidth(dx, dy, bestRune, 1, st)
		}
	}
}

func averageCellRGB(grid *PixelGrid, cellX, cellY, subX, subY int) Color {
	var sr, sg, sb uint64
	var n uint64
	y0 := cellY * subY
	x0 := cellX * subX
	for py := y0; py < y0+subY && py < grid.Height; py++ {
		rowOff := py * grid.Width
		for px := x0; px < x0+subX && px < grid.Width; px++ {
			r, g, b := grid.Pixels[rowOff+px].ToRGB()
			sr += uint64(r)
			sg += uint64(g)
			sb += uint64(b)
			n++
		}
	}
	if n == 0 {
		return RGB(0, 0, 0)
	}
	return RGB(uint8((sr+n/2)/n), uint8((sg+n/2)/n), uint8((sb+n/2)/n))
}
