package gfx

import (
	"errors"
	"fmt"
	"math"
)

// ColorKind distinguishes how a Color is encoded.
type ColorKind uint8

const (
	// ColorNone represents the terminal's default foreground or background color.
	ColorNone ColorKind = iota
	// ColorANSI16 represents a standard 16-color palette index (0..15).
	ColorANSI16
	// ColorANSI256 represents an xterm 256-color palette index (0..255).
	ColorANSI256
	// ColorRGB represents a 24-bit truecolor sRGB value.
	ColorRGB
)

// Color is a compact, immutable terminal color value.
// The zero value represents ColorNone (default terminal color).
type Color struct {
	Kind  ColorKind
	R     uint8
	G     uint8
	B     uint8
	Index uint8
}

// NoColor returns the default (unset) terminal color.
func NoColor() Color {
	return Color{}
}

// ANSI16 returns a standard 16-color palette Color (index clamped to 0..15).
func ANSI16(idx uint8) Color {
	if idx > 15 {
		idx = 15
	}
	return Color{Kind: ColorANSI16, Index: idx}
}

// ANSI256 returns an xterm 256-color palette Color.
func ANSI256(idx uint8) Color {
	return Color{Kind: ColorANSI256, Index: idx}
}

// RGB returns a 24-bit truecolor sRGB Color.
func RGB(r, g, b uint8) Color {
	return Color{Kind: ColorRGB, R: r, G: g, B: b}
}

// Hex parses a hex color string ("#RGB", "#RRGGBB", "RGB", or "RRGGBB")
// into a truecolor RGB Color.
func Hex(s string) (Color, error) {
	if len(s) == 0 {
		return Color{}, errors.New("gfx: empty hex color")
	}
	raw := s
	if s[0] == '#' {
		s = s[1:]
	}
	switch len(s) {
	case 3:
		r, ok1 := parseHexNibble(s[0])
		g, ok2 := parseHexNibble(s[1])
		b, ok3 := parseHexNibble(s[2])
		if !ok1 || !ok2 || !ok3 {
			return Color{}, fmt.Errorf("gfx: invalid hex color %q", raw)
		}
		return RGB(r*17, g*17, b*17), nil
	case 6:
		r, ok1 := parseHexByte(s[0], s[1])
		g, ok2 := parseHexByte(s[2], s[3])
		b, ok3 := parseHexByte(s[4], s[5])
		if !ok1 || !ok2 || !ok3 {
			return Color{}, fmt.Errorf("gfx: invalid hex color %q", raw)
		}
		return RGB(r, g, b), nil
	default:
		return Color{}, fmt.Errorf("gfx: invalid hex color length %q", raw)
	}
}

func parseHexNibble(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseHexByte(hi, lo byte) (uint8, bool) {
	h, ok1 := parseHexNibble(hi)
	l, ok2 := parseHexNibble(lo)
	if !ok1 || !ok2 {
		return 0, false
	}
	return h<<4 | l, true
}

// IsSet reports whether the color is set (not ColorNone).
func (c Color) IsSet() bool {
	return c.Kind != ColorNone
}

// ansi16Palette holds standard xterm 16-color RGB approximations.
var ansi16Palette = [16][3]uint8{
	{0, 0, 0},       // 0: black
	{205, 0, 0},     // 1: red
	{0, 205, 0},     // 2: green
	{205, 205, 0},   // 3: yellow
	{0, 0, 238},     // 4: blue
	{205, 0, 205},   // 5: magenta
	{0, 205, 205},   // 6: cyan
	{229, 229, 229}, // 7: white
	{127, 127, 127}, // 8: bright black
	{255, 0, 0},     // 9: bright red
	{0, 255, 0},     // 10: bright green
	{255, 255, 0},   // 11: bright yellow
	{92, 92, 255},   // 12: bright blue
	{255, 0, 255},   // 13: bright magenta
	{0, 255, 255},   // 14: bright cyan
	{255, 255, 255}, // 15: bright white
}

var cubeSteps = [6]uint8{0, 95, 135, 175, 215, 255}

// ToRGB converts any Color to its sRGB (r, g, b) components.
// ColorNone returns (0, 0, 0).
func (c Color) ToRGB() (r, g, b uint8) {
	switch c.Kind {
	case ColorRGB:
		return c.R, c.G, c.B
	case ColorANSI16:
		idx := c.Index
		if idx > 15 {
			idx = 15
		}
		rgb := ansi16Palette[idx]
		return rgb[0], rgb[1], rgb[2]
	case ColorANSI256:
		return ansi256ToRGB(c.Index)
	default:
		return 0, 0, 0
	}
}

func ansi256ToRGB(idx uint8) (uint8, uint8, uint8) {
	if idx < 16 {
		rgb := ansi16Palette[idx]
		return rgb[0], rgb[1], rgb[2]
	}
	if idx < 232 {
		n := idx - 16
		r := n / 36
		g := (n / 6) % 6
		b := n % 6
		return cubeSteps[r], cubeSteps[g], cubeSteps[b]
	}
	gray := 8 + (idx-232)*10
	return gray, gray, gray
}

// ToANSI256 maps a Color to the nearest xterm 256-color palette index.
func (c Color) ToANSI256() uint8 {
	switch c.Kind {
	case ColorANSI16:
		if c.Index > 15 {
			return 15
		}
		return c.Index
	case ColorANSI256:
		return c.Index
	case ColorRGB:
		return rgbToANSI256(c.R, c.G, c.B)
	default:
		return 0
	}
}

func nearestCubeIndex(v uint8) int {
	best := 0
	bestDist := int(v) - int(cubeSteps[0])
	if bestDist < 0 {
		bestDist = -bestDist
	}
	for i := 1; i < 6; i++ {
		d := int(v) - int(cubeSteps[i])
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			best = i
		}
	}
	return best
}

func rgbToANSI256(r, g, b uint8) uint8 {
	// Candidate 1: nearest 6x6x6 color cube entry.
	ri := nearestCubeIndex(r)
	gi := nearestCubeIndex(g)
	bi := nearestCubeIndex(b)
	cr, cg, cb := cubeSteps[ri], cubeSteps[gi], cubeSteps[bi]
	cubeIdx := uint8(16 + 36*ri + 6*gi + bi)
	cubeDist := sqDistRGB(r, g, b, cr, cg, cb)

	// Candidate 2: nearest 24-step grayscale ramp entry (232..255).
	avg := (int(r) + int(g) + int(b)) / 3
	grayStep := 0
	if avg > 8 {
		grayStep = (avg - 8 + 5) / 10
		if grayStep > 23 {
			grayStep = 23
		}
	}
	grayVal := uint8(8 + grayStep*10)
	grayIdx := uint8(232 + grayStep)
	grayDist := sqDistRGB(r, g, b, grayVal, grayVal, grayVal)

	if grayDist < cubeDist {
		return grayIdx
	}
	return cubeIdx
}

func sqDistRGB(r1, g1, b1, r2, g2, b2 uint8) int {
	dr := int(r1) - int(r2)
	dg := int(g1) - int(g2)
	db := int(b1) - int(b2)
	return dr*dr + dg*dg + db*db
}

// RelativeLuminance returns the WCAG 2.1 relative luminance in [0, 1].
func (c Color) RelativeLuminance() float64 {
	r, g, b := c.ToRGB()
	rl := srgbToLinear(float64(r) / 255.0)
	gl := srgbToLinear(float64(g) / 255.0)
	bl := srgbToLinear(float64(b) / 255.0)
	return 0.2126*rl + 0.7152*gl + 0.0722*bl
}

// ContrastRatio returns the WCAG 2.1 contrast ratio between a and b in [1, 21].
func ContrastRatio(a, b Color) float64 {
	la := a.RelativeLuminance()
	lb := b.RelativeLuminance()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Attr is a bitmask of terminal text attributes.
type Attr uint8

const (
	AttrBold Attr = 1 << iota
	AttrDim
	AttrItalic
	AttrUnderline
	AttrBlink
	AttrReverse
	AttrStrike
)

// Style holds foreground color, background color, and text attributes.
// Style is a small immutable value type; all builder methods return a copy.
type Style struct {
	Fg    Color
	Bg    Color
	Attrs Attr
}

// IsZero reports whether the style has default colors and no attributes.
func (s Style) IsZero() bool {
	return s == (Style{})
}

// WithFg returns a copy of s with the foreground color set to c.
func (s Style) WithFg(c Color) Style {
	s.Fg = c
	return s
}

// WithBg returns a copy of s with the background color set to c.
func (s Style) WithBg(c Color) Style {
	s.Bg = c
	return s
}

// WithAttr returns a copy of s with attribute bit(s) a enabled.
func (s Style) WithAttr(a Attr) Style {
	s.Attrs |= a
	return s
}

// WithoutAttr returns a copy of s with attribute bit(s) a cleared.
func (s Style) WithoutAttr(a Attr) Style {
	s.Attrs &^= a
	return s
}

// Bold returns a copy of s with AttrBold enabled.
func (s Style) Bold() Style {
	s.Attrs |= AttrBold
	return s
}

// Dim returns a copy of s with AttrDim enabled.
func (s Style) Dim() Style {
	s.Attrs |= AttrDim
	return s
}

// Italic returns a copy of s with AttrItalic enabled.
func (s Style) Italic() Style {
	s.Attrs |= AttrItalic
	return s
}

// Underline returns a copy of s with AttrUnderline enabled.
func (s Style) Underline() Style {
	s.Attrs |= AttrUnderline
	return s
}

// Blink returns a copy of s with AttrBlink enabled.
func (s Style) Blink() Style {
	s.Attrs |= AttrBlink
	return s
}

// Reverse returns a copy of s with AttrReverse enabled.
func (s Style) Reverse() Style {
	s.Attrs |= AttrReverse
	return s
}

// Strike returns a copy of s with AttrStrike enabled.
func (s Style) Strike() Style {
	s.Attrs |= AttrStrike
	return s
}

// --- Perceptual CIELAB color math (sRGB <-> XYZ D65 <-> CIELAB) ---

const (
	d65Xn = 0.95047
	d65Yn = 1.00000
	d65Zn = 1.08883

	labEpsilon = 216.0 / 24389.0 // (6/29)^3
	labKappa   = 24389.0 / 27.0  // (29/3)^3
)

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSRGB(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1.0/2.4) - 0.055
}

func labF(t float64) float64 {
	if t > labEpsilon {
		return math.Cbrt(t)
	}
	return (labKappa*t + 16.0) / 116.0
}

func labInvF(t float64) float64 {
	if t3 := t * t * t; t3 > labEpsilon {
		return t3
	}
	return (116.0*t - 16.0) / labKappa
}

func rgbToLAB(r, g, b uint8) (L, a, bStar float64) {
	rl := srgbToLinear(float64(r) / 255.0)
	gl := srgbToLinear(float64(g) / 255.0)
	bl := srgbToLinear(float64(b) / 255.0)

	// Linear sRGB to CIE XYZ (D65).
	x := 0.4124564*rl + 0.3575761*gl + 0.1804375*bl
	y := 0.2126729*rl + 0.7151522*gl + 0.0721750*bl
	z := 0.0193339*rl + 0.1191920*gl + 0.9503041*bl

	fx := labF(x / d65Xn)
	fy := labF(y / d65Yn)
	fz := labF(z / d65Zn)

	L = 116.0*fy - 16.0
	a = 500.0 * (fx - fy)
	bStar = 200.0 * (fy - fz)
	return L, a, bStar
}

func labToRGB(L, a, bStar float64) (uint8, uint8, uint8) {
	fy := (L + 16.0) / 116.0
	fx := fy + a/500.0
	fz := fy - bStar/200.0

	x := d65Xn * labInvF(fx)
	y := d65Yn * labInvF(fy)
	z := d65Zn * labInvF(fz)

	// CIE XYZ (D65) to linear sRGB.
	rl := 3.2404542*x - 1.5371385*y - 0.4985314*z
	gl := -0.9692660*x + 1.8760108*y + 0.0415560*z
	bl := 0.0556434*x - 0.2040259*y + 1.0572252*z

	r := uint8(math.Round(linearToSRGB(rl) * 255.0))
	g := uint8(math.Round(linearToSRGB(gl) * 255.0))
	b := uint8(math.Round(linearToSRGB(bl) * 255.0))
	return r, g, b
}

// LerpLAB perceptually interpolates between colors a and b in CIELAB space.
// t is clamped to [0, 1]; t <= 0 returns a's RGB, t >= 1 returns b's RGB.
func LerpLAB(a, b Color, t float64) Color {
	ar, ag, ab := a.ToRGB()
	if t <= 0 {
		return RGB(ar, ag, ab)
	}
	br, bg, bb := b.ToRGB()
	if t >= 1 {
		return RGB(br, bg, bb)
	}
	l1, a1, b1 := rgbToLAB(ar, ag, ab)
	l2, a2, b2 := rgbToLAB(br, bg, bb)

	l := l1 + (l2-l1)*t
	ca := a1 + (a2-a1)*t
	cb := b1 + (b2-b1)*t

	r, g, bl := labToRGB(l, ca, cb)
	return RGB(r, g, bl)
}

// Blend1D generates a smooth 1D gradient of length steps across stops in CIELAB space.
// Returns nil when steps <= 0 or no stops are provided.
func Blend1D(steps int, stops ...Color) []Color {
	if steps <= 0 || len(stops) == 0 {
		return nil
	}
	out := make([]Color, steps)
	if len(stops) == 1 {
		r, g, b := stops[0].ToRGB()
		c := RGB(r, g, b)
		for i := range out {
			out[i] = c
		}
		return out
	}
	if steps == 1 {
		r, g, b := stops[0].ToRGB()
		out[0] = RGB(r, g, b)
		return out
	}
	segments := len(stops) - 1
	denom := float64(steps - 1)
	for i := 0; i < steps; i++ {
		pos := float64(i) * float64(segments) / denom
		seg := int(pos)
		if seg >= segments {
			seg = segments - 1
			out[i] = LerpLAB(stops[seg], stops[seg+1], 1.0)
			continue
		}
		localT := pos - float64(seg)
		out[i] = LerpLAB(stops[seg], stops[seg+1], localT)
	}
	return out
}
