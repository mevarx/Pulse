package widget

import (
	"image"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// Banner renders big geometric block, 3D shadow, compact half-block, or pure
// ASCII typography using Pulse's built-in font with an optional horizontal
// theme gradient.
type Banner struct {
	text     string
	Style    gfx.BannerStyle
	Gradient bool
	Bg       theme.Color
}

var _ pulse.Component = (*Banner)(nil)

// NewBanner constructs a Banner with horizontal theme gradient enabled.
func NewBanner(text string) *Banner {
	return &Banner{
		text:     text,
		Style:    gfx.BannerBlock,
		Gradient: true,
	}
}

// Text returns the banner's current text string.
func (b *Banner) Text() string { return b.text }

// SetText updates the banner text.
func (b *Banner) SetText(text string) { b.text = text }

// Width returns the display column width of the banner for its current Style.
func (b *Banner) Width() int {
	w, _ := gfx.StyledBannerSize(b.text, b.Style)
	return w
}

// Height returns the row height of the banner for its current Style.
func (b *Banner) Height() int {
	if b.text == "" {
		switch b.Style {
		case gfx.BannerShadow, gfx.BannerASCII:
			return 6
		case gfx.BannerHalfBlock:
			return 3
		default:
			return 5
		}
	}
	_, h := gfx.StyledBannerSize(b.text, b.Style)
	return h
}

// Update implements pulse.Component.
func (b *Banner) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd { return nil }

// Render draws the banner into buf starting at (0, 0).
func (b *Banner) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 || b.text == "" {
		return
	}
	tok := ctx.Theme.Tokens
	fg := ctx.Color(tok.Primary)
	bg := ctx.Color(b.Bg)

	var grad []gfx.Color
	if b.Gradient && !ctx.Caps.NoColor {
		grad = []gfx.Color{
			ctx.Color(tok.Primary),
			ctx.Color(tok.Accent),
			ctx.Color(tok.Secondary),
		}
	}
	gfx.RenderStyledBanner(buf, 0, 0, b.text, fg, bg, grad, b.Style)
}

// ArtKind selects a procedural TUI art renderer for ArtBox.
type ArtKind uint8

const (
	ArtPlasma ArtKind = iota
	ArtContour
	ArtWave
	ArtSphere
	ArtDitherGradient
	ArtTorus
	ArtFlowField
	ArtDitherCompare
	ArtShapeMetaballs
	ArtShapeSilhouette
	ArtDitherWave
)

// String returns the canonical lowercase name of ArtKind.
func (k ArtKind) String() string {
	switch k {
	case ArtPlasma:
		return "plasma"
	case ArtContour:
		return "contour"
	case ArtWave:
		return "wave"
	case ArtSphere:
		return "sphere"
	case ArtDitherGradient:
		return "dither-gradient"
	case ArtTorus:
		return "torus"
	case ArtFlowField:
		return "flow"
	case ArtDitherCompare:
		return "compare"
	case ArtShapeMetaballs:
		return "metaballs"
	case ArtShapeSilhouette:
		return "silhouette"
	case ArtDitherWave:
		return "dither-wave"
	default:
		return "plasma"
	}
}

// ArtBox renders procedural terminal art (plasma, 3D Z-buffered torus,
// topographic contours, multi-harmonic Braille waves, Fresnel rim-lit spheres,
// directional vector flow fields, live dither kernel comparisons, Perlin FBM
// domain-warped dither waves, or dithered gradients) harmonized with the active
// Theme and MotionPolicy.
type ArtBox struct {
	Kind         ArtKind
	Dither       gfx.DitherMode
	RenderMode   gfx.ArtRenderMode
	LinearDither bool
	Phase        float64
	Speed        float64
	Paused       bool
	Ramp         string
	Vertical     bool

	// Optional interactive state for ArtDitherWave (pointer trails, click ripples, intro reveal).
	WaveOpts  gfx.DitherWaveOpts
	WaveState *gfx.DitherWaveState
}

var _ pulse.Component = (*ArtBox)(nil)

// NewArtBox constructs an ArtBox with DitherBayer8, Speed=0.15 rad/tick,
// RampBlocks, and LinearDither=true defaults.
func NewArtBox(kind ArtKind) *ArtBox {
	return &ArtBox{
		Kind:         kind,
		Dither:       gfx.DitherBayer8,
		RenderMode:   gfx.ArtModeAuto,
		LinearDither: true,
		Speed:        0.15,
		Ramp:         gfx.RampBlocks,
		WaveOpts:     gfx.DefaultDitherWaveOpts(),
		WaveState:    gfx.NewDitherWaveState(false),
	}
}

// Update advances Phase on pulse.TickMsg only when !Paused && ctx.Animated().
func (a *ArtBox) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if _, ok := msg.(pulse.TickMsg); ok {
		if !a.Paused && ctx.Animated() {
			a.Phase += a.Speed
			if a.Kind == ArtDitherWave {
				if a.WaveState == nil {
					a.WaveState = gfx.NewDitherWaveState(false)
				}
				opts := a.WaveOpts
				opts.Dither = a.Dither
				opts.LinearDither = a.LinearDither
				a.WaveState.Step(0.05, opts, true)
			}
		}
	}
	return nil
}

// Render paints the configured procedural art into buf using colors derived
// from ctx.Theme.Tokens. When !ctx.Animated(), a deterministic static phase (0)
// is rendered.
func (a *ArtBox) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	phase := a.Phase
	if !ctx.Animated() {
		phase = 0
	}

	switch a.Kind {
	case ArtPlasma:
		bg := ctx.Color(tok.BgBase)
		mid1 := ctx.Color(tok.BgSurface)
		pri := ctx.Color(tok.Primary)
		sec := ctx.Color(tok.Secondary)
		acc := ctx.Color(tok.Accent)
		stops := []gfx.Color{
			bg,
			gfx.LerpLAB(bg, mid1, 0.5),
			mid1,
			gfx.LerpLAB(mid1, pri, 0.45),
			pri,
			gfx.LerpLAB(pri, sec, 0.5),
			sec,
			gfx.LerpLAB(sec, acc, 0.5),
			acc,
		}
		if ctx.Caps.NoColor {
			ramp := a.effectiveRamp(gfx.RampASCIIDetailed)
			gfx.DitherGradientRect(buf, 0, 0, buf.Width, buf.Height, gfx.NoColor(), gfx.NoColor(), a.Vertical, a.Dither, ramp)
			return
		}
		gfx.DrawPlasmaMode(buf, 0, 0, buf.Width, buf.Height, phase, stops, a.Dither, a.effectiveMode(gfx.ArtModeSextant), a.LinearDither)

	case ArtTorus:
		pal := a.themeSpherePalette(ctx)
		if ctx.Caps.NoColor {
			mode := a.effectiveMode(gfx.ArtModeEdgeASCII)
			if mode == gfx.ArtModeHalfBlock || mode == gfx.ArtModeSextant {
				mode = gfx.ArtModeEdgeASCII
			}
			gfx.DrawTorus(buf, 0, 0, buf.Width, buf.Height, phase, pal, a.Dither, mode)
			stripBufferColors(buf)
			return
		}
		gfx.DrawTorus(buf, 0, 0, buf.Width, buf.Height, phase, pal, a.Dither, a.effectiveMode(gfx.ArtModeBraille))

	case ArtFlowField:
		pal := []gfx.Color{
			ctx.Color(tok.BgBase),
			ctx.Color(tok.Primary),
			ctx.Color(tok.Accent),
			ctx.Color(tok.Secondary),
		}
		if ctx.Caps.NoColor {
			mode := a.effectiveMode(gfx.ArtModeASCII)
			if mode == gfx.ArtModeHalfBlock {
				mode = gfx.ArtModeASCII
			}
			gfx.DrawFlowField(buf, 0, 0, buf.Width, buf.Height, phase, pal, mode)
			stripBufferColors(buf)
			return
		}
		gfx.DrawFlowField(buf, 0, 0, buf.Width, buf.Height, phase, pal, a.effectiveMode(gfx.ArtModeAuto))

	case ArtDitherCompare:
		pal := a.themeComparePalette(ctx)
		if ctx.Caps.NoColor {
			gfx.DitherGradientRect(buf, 0, 0, buf.Width, buf.Height, gfx.NoColor(), gfx.NoColor(), false, a.Dither, a.effectiveRamp(gfx.RampBlocks))
			return
		}
		gfx.DrawDitherCompare(buf, 0, 0, buf.Width, buf.Height, phase, pal, a.LinearDither)

	case ArtContour:
		st := ctx.Style(tok.Accent, tok.BgBase)
		buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
		gfx.DrawContour(buf, 0, 0, buf.Width, buf.Height, phase, st)

	case ArtWave:
		bgSt := ctx.Style(tok.FgBase, tok.BgBase)
		buf.Clear(bgSt)
		if ctx.Caps.NoColor {
			gfx.DrawWave(buf, 0, 0, buf.Width, buf.Height, phase, gfx.NoColor(), gfx.NoColor())
			stripBufferColors(buf)
			return
		}
		gfx.DrawWave(buf, 0, 0, buf.Width, buf.Height, phase, ctx.Color(tok.Primary), ctx.Color(tok.Accent))
		applyDefaultBg(buf, ctx.Color(tok.BgBase))

	case ArtSphere:
		if ctx.Caps.NoColor {
			gfx.DrawShadedSphereMode(buf, 0, 0, buf.Width, buf.Height, phase, nil, a.Dither, gfx.ArtModeEdgeASCII, a.LinearDither)
			stripBufferColors(buf)
			return
		}
		pal := a.themeSpherePalette(ctx)
		gfx.DrawShadedSphereMode(buf, 0, 0, buf.Width, buf.Height, phase, pal, a.Dither, a.effectiveMode(gfx.ArtModeBraille), a.LinearDither)

	case ArtDitherGradient:
		from := ctx.Color(tok.BgBase)
		to := ctx.Color(tok.Primary)
		ramp := a.Ramp
		switch a.RenderMode {
		case gfx.ArtModeASCII, gfx.ArtModeEdgeASCII:
			ramp = gfx.RampASCIIDetailed
		case gfx.ArtModeBlocks:
			ramp = gfx.RampBlocks
		case gfx.ArtModeBraille:
			ramp = gfx.RampBraille
		}
		frame := uint64(0)
		if ctx.Animated() && phase > 0 {
			frame = uint64(phase * 14.0)
		}
		gfx.DitherGradientRectAnimated(buf, 0, 0, buf.Width, buf.Height, from, to, a.Vertical, a.Dither, ramp, frame)

	case ArtShapeMetaballs:
		opts := gfx.DefaultShapeASCIIOpts()
		opts.Dither = a.Dither
		if ctx.Caps.NoColor {
			opts.ColorMode = gfx.ShapeMono
			opts.FgColor = gfx.NoColor()
			opts.BgColor = gfx.NoColor()
		} else if a.RenderMode == gfx.ArtModeHalfBlock || a.RenderMode == gfx.ArtModeBraille {
			opts.ColorMode = gfx.ShapeTrueColor
			opts.BgColor = gfx.RGB(0, 0, 0)
		} else if a.RenderMode == gfx.ArtModeASCII || a.RenderMode == gfx.ArtModeEdgeASCII {
			opts.ColorMode = gfx.ShapeMono
			opts.FgColor = gfx.RGB(245, 247, 250)
			opts.BgColor = gfx.RGB(0, 0, 0)
		} else {
			// Default iconic crisp monochrome white-on-black matching classic shape-ASCII art.
			opts.ColorMode = gfx.ShapeMono
			opts.FgColor = gfx.RGB(245, 247, 250)
			opts.BgColor = gfx.RGB(0, 0, 0)
		}
		if ctx.Theme.Light && !ctx.Caps.NoColor && opts.ColorMode == gfx.ShapeMono {
			opts.FgColor = ctx.Color(tok.FgBase)
			opts.BgColor = ctx.Color(tok.BgBase)
		}
		gfx.DrawMetaballsShapeASCII(buf, 0, 0, buf.Width, buf.Height, phase, opts)
		if ctx.Caps.NoColor {
			stripBufferColors(buf)
		}

	case ArtShapeSilhouette:
		opts := gfx.DefaultShapeASCIIOpts()
		opts.Dither = a.Dither
		if ctx.Caps.NoColor {
			opts.ColorMode = gfx.ShapeMono
			opts.FgColor = gfx.NoColor()
			opts.BgColor = gfx.NoColor()
		} else if a.RenderMode == gfx.ArtModeHalfBlock || a.RenderMode == gfx.ArtModeBraille {
			opts.ColorMode = gfx.ShapeTrueColor
			opts.BgColor = gfx.RGB(0, 0, 0)
		} else {
			opts.ColorMode = gfx.ShapeMono
			opts.FgColor = gfx.RGB(245, 247, 250)
			opts.BgColor = gfx.RGB(0, 0, 0)
		}
		if ctx.Theme.Light && !ctx.Caps.NoColor && opts.ColorMode == gfx.ShapeMono {
			opts.FgColor = ctx.Color(tok.FgBase)
			opts.BgColor = ctx.Color(tok.BgBase)
		}
		gfx.DrawSilhouetteSceneShapeASCII(buf, 0, 0, buf.Width, buf.Height, phase, opts)
		if ctx.Caps.NoColor {
			stripBufferColors(buf)
		}

	case ArtDitherWave:
		opts := a.WaveOpts
		if opts.WaveFrequency <= 0 {
			opts = gfx.DefaultDitherWaveOpts()
		}
		opts.Dither = a.Dither
		opts.LinearDither = a.LinearDither
		if !opts.WaveColor.IsSet() {
			opts.WaveColor = ctx.Color(tok.FgBase)
		}
		if !opts.Background.IsSet() {
			opts.Background = ctx.Color(tok.BgBase)
		}
		if ctx.Caps.NoColor {
			opts.WaveColor = gfx.RGB(215, 215, 215)
			opts.Background = gfx.RGB(0, 0, 0)
		}
		t := phase
		if a.WaveState != nil && a.WaveState.Time > 0 && ctx.Animated() {
			t = a.WaveState.Time
		}
		gfx.DrawDitherWave(buf, 0, 0, buf.Width, buf.Height, t, opts, a.effectiveMode(gfx.ArtModeBraille), a.WaveState)
		if ctx.Caps.NoColor {
			stripBufferColors(buf)
		}
	}
}

func (a *ArtBox) effectiveMode(fallback gfx.ArtRenderMode) gfx.ArtRenderMode {
	if a.RenderMode == gfx.ArtModeAuto {
		return fallback
	}
	return a.RenderMode
}

func (a *ArtBox) effectiveRamp(fallback string) string {
	if a.Ramp != "" {
		return a.Ramp
	}
	return fallback
}

func (a *ArtBox) themeSpherePalette(ctx pulse.FrameContext) []gfx.Color {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	pri := ctx.Color(tok.Primary)
	acc := ctx.Color(tok.Accent)
	sec := ctx.Color(tok.Secondary)
	fg := ctx.Color(tok.FgBase)
	if ctx.Theme.Light {
		return []gfx.Color{
			bg,
			gfx.LerpLAB(bg, sec, 0.45),
			sec,
			gfx.LerpLAB(sec, pri, 0.5),
			pri,
			gfx.LerpLAB(pri, acc, 0.5),
			acc,
			gfx.LerpLAB(acc, fg, 0.5),
			fg,
		}
	}
	return []gfx.Color{
		bg,
		gfx.LerpLAB(bg, pri, 0.30),
		gfx.LerpLAB(bg, pri, 0.62),
		pri,
		gfx.LerpLAB(pri, sec, 0.5),
		sec,
		acc,
		gfx.LerpLAB(acc, fg, 0.5),
		fg,
	}
}

func (a *ArtBox) themeComparePalette(ctx pulse.FrameContext) []gfx.Color {
	tok := ctx.Theme.Tokens
	if ctx.Theme.Light {
		return []gfx.Color{
			ctx.Color(tok.BgBase),
			ctx.Color(tok.Primary),
			ctx.Color(tok.FgBase),
		}
	}
	return []gfx.Color{
		ctx.Color(tok.BgBase),
		ctx.Color(tok.Primary),
		ctx.Color(tok.Accent),
		ctx.Color(tok.FgBase),
	}
}

func stripBufferColors(buf *gfx.Buffer) {
	for i := range buf.Cells {
		buf.Cells[i].Style.Fg = gfx.NoColor()
		buf.Cells[i].Style.Bg = gfx.NoColor()
	}
}

func applyDefaultBg(buf *gfx.Buffer, bg gfx.Color) {
	if !bg.IsSet() {
		return
	}
	for i := range buf.Cells {
		if !buf.Cells[i].Style.Bg.IsSet() {
			buf.Cells[i].Style.Bg = bg
		}
	}
}

// ImageMode selects the terminal rasterization mode for ImageView.
type ImageMode uint8

const (
	ImageHalfBlock ImageMode = iota
	ImageBraille
	ImageASCII
	ImageEdgeASCII
	ImageQuad
	ImageShapeASCII
	ImageSextant
	ImageBrailleDual
)

// String returns the canonical lowercase name of ImageMode.
func (m ImageMode) String() string {
	switch m {
	case ImageHalfBlock:
		return "half-block"
	case ImageBraille:
		return "braille"
	case ImageASCII:
		return "ascii"
	case ImageEdgeASCII:
		return "edge-ascii"
	case ImageQuad:
		return "quad"
	case ImageShapeASCII:
		return "shape-ascii"
	case ImageSextant:
		return "sextant"
	case ImageBrailleDual:
		return "braille-hd"
	default:
		return "half-block"
	}
}

type imageCacheKey struct {
	width           int
	height          int
	mode            ImageMode
	dither          gfx.DitherMode
	useThemePalette bool
	linearDither    bool
	ramp            string
	colorize        bool
	colorizeBg      bool
	invert          bool
	edgeThreshold   float64
	contrast        float64
	gamma           float64
	imgVersion      uint64
	themeEpoch      uint64
	noColor         bool
}

// ImageView renders an image.Image into a terminal buffer via HalfBlock,
// Braille, Quad, ASCII, or Sobel Edge-Aware ASCII dithering and caches the
// rendered buffer across settled frames so repeated paints incur zero
// re-dithering.
type ImageView struct {
	Mode            ImageMode
	Dither          gfx.DitherMode
	UseThemePalette bool
	LinearDither    bool
	Ramp            string
	Colorize        bool
	ColorizeBg      bool
	Invert          bool
	EdgeThreshold   float64
	Contrast        float64
	Gamma           float64

	img        image.Image
	imgVersion uint64
	cacheKey   imageCacheKey
	cached     *gfx.Buffer
	renders    int
}

var _ pulse.Component = (*ImageView)(nil)

// NewImageView constructs an ImageView with ImageHalfBlock, DitherAtkinson,
// Colorize=true, and LinearDither=true defaults.
func NewImageView(img image.Image) *ImageView {
	v := &ImageView{
		Mode:         ImageHalfBlock,
		Dither:       gfx.DitherAtkinson,
		Colorize:     true,
		LinearDither: true,
		img:          img,
	}
	if img != nil {
		v.imgVersion = 1
	}
	return v
}

// SetImage replaces the displayed image and invalidates the render cache.
func (v *ImageView) SetImage(img image.Image) {
	v.img = img
	v.imgVersion++
	v.cached = nil
}

// Image returns the currently assigned image.Image.
func (v *ImageView) Image() image.Image { return v.img }

// Renders returns the cumulative number of image rasterization passes (test seam).
func (v *ImageView) Renders() int { return v.renders }

// Update implements pulse.Component.
func (v *ImageView) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd { return nil }

// Render blits the cached rasterized image into buf, re-dithering only when
// dimensions, image version, theme epoch, color capability, or render options
// change.
func (v *ImageView) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	tok := ctx.Theme.Tokens
	if v.img == nil {
		buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
		return
	}

	key := imageCacheKey{
		width:           buf.Width,
		height:          buf.Height,
		mode:            v.Mode,
		dither:          v.Dither,
		useThemePalette: v.UseThemePalette,
		linearDither:    v.LinearDither,
		ramp:            v.Ramp,
		colorize:        v.Colorize,
		colorizeBg:      v.ColorizeBg,
		invert:          v.Invert,
		edgeThreshold:   v.EdgeThreshold,
		contrast:        v.Contrast,
		gamma:           v.Gamma,
		imgVersion:      v.imgVersion,
		themeEpoch:      ctx.ThemeEpoch,
		noColor:         ctx.Caps.NoColor,
	}

	if v.cached == nil || v.cacheKey != key {
		rendered := gfx.NewBuffer(buf.Width, buf.Height)
		rendered.Clear(ctx.Style(tok.FgBase, tok.BgBase))

		opts := gfx.ImageOpts{
			Dither:        v.Dither,
			Ramp:          v.Ramp,
			Colorize:      v.Colorize && !ctx.Caps.NoColor,
			ColorizeBg:    v.ColorizeBg && !ctx.Caps.NoColor,
			Invert:        v.Invert,
			EdgeThreshold: v.EdgeThreshold,
			Contrast:      v.Contrast,
			Gamma:         v.Gamma,
			LinearDither:  v.LinearDither,
		}
		if v.UseThemePalette && !ctx.Caps.NoColor {
			opts.Palette = buildThemePalette(ctx)
		}

		switch v.Mode {
		case ImageBraille:
			gfx.RenderImageBraille(rendered, 0, 0, buf.Width, buf.Height, v.img, opts, ctx.Style(tok.FgBase, tok.BgBase))
		case ImageQuad:
			gfx.RenderImageQuad(rendered, 0, 0, buf.Width, buf.Height, v.img, opts, ctx.Style(tok.Primary, tok.BgBase))
		case ImageASCII:
			if opts.Ramp == "" {
				opts.Ramp = gfx.RampASCIIDetailed
			}
			gfx.RenderImageASCII(rendered, 0, 0, buf.Width, buf.Height, v.img, opts)
			applyDefaultBg(rendered, ctx.Color(tok.BgBase))
		case ImageEdgeASCII:
			opts.EdgeAware = true
			if opts.Ramp == "" {
				opts.Ramp = gfx.RampASCIIDetailed
			}
			gfx.RenderImageASCII(rendered, 0, 0, buf.Width, buf.Height, v.img, opts)
			applyDefaultBg(rendered, ctx.Color(tok.BgBase))
		case ImageShapeASCII:
			sopts := gfx.DefaultShapeASCIIOpts()
			sopts.Dither = v.Dither
			sopts.Invert = v.Invert
			if v.Gamma > 0 {
				sopts.Gamma = v.Gamma
			}
			if ctx.Caps.NoColor || !v.Colorize {
				sopts.ColorMode = gfx.ShapeMono
				sopts.FgColor = gfx.RGB(245, 247, 250)
				sopts.BgColor = gfx.RGB(0, 0, 0)
			} else {
				sopts.ColorMode = gfx.ShapeTrueColor
				sopts.BgColor = gfx.RGB(0, 0, 0)
			}
			if ctx.Theme.Light && !ctx.Caps.NoColor && sopts.ColorMode == gfx.ShapeMono {
				sopts.FgColor = ctx.Color(tok.FgBase)
				sopts.BgColor = ctx.Color(tok.BgBase)
			}
			gfx.RenderImageShapeASCII(rendered, 0, 0, buf.Width, buf.Height, v.img, sopts)
			if ctx.Caps.NoColor {
				stripBufferColors(rendered)
			}
		case ImageSextant:
			if ctx.Caps.NoColor {
				gfx.RenderImageBraille(rendered, 0, 0, buf.Width, buf.Height, v.img, opts, ctx.Style(tok.FgBase, tok.BgBase))
			} else {
				gfx.RenderImageSextant(rendered, 0, 0, buf.Width, buf.Height, v.img, opts)
			}
		case ImageBrailleDual:
			if ctx.Caps.NoColor {
				gfx.RenderImageBraille(rendered, 0, 0, buf.Width, buf.Height, v.img, opts, ctx.Style(tok.FgBase, tok.BgBase))
			} else {
				gfx.RenderImageBrailleDual(rendered, 0, 0, buf.Width, buf.Height, v.img, opts)
			}
		default:
			if ctx.Caps.NoColor {
				gfx.RenderImageASCII(rendered, 0, 0, buf.Width, buf.Height, v.img, gfx.ImageOpts{
					Dither:   v.Dither,
					Ramp:     gfx.RampBlocks,
					Colorize: false,
					Invert:   v.Invert,
				})
			} else {
				gfx.RenderImageHalfBlock(rendered, 0, 0, buf.Width, buf.Height, v.img, opts)
			}
		}

		v.cached = rendered
		v.cacheKey = key
		v.renders++
	}

	for y := 0; y < buf.Height && y < v.cached.Height; y++ {
		copyRow(buf, y, v.cached, y, 0)
	}
}

func buildThemePalette(ctx pulse.FrameContext) []gfx.Color {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	pri := ctx.Color(tok.Primary)
	acc := ctx.Color(tok.Accent)
	sec := ctx.Color(tok.Secondary)
	fg := ctx.Color(tok.FgBase)
	return []gfx.Color{
		bg,
		ctx.Color(tok.BgElevated),
		ctx.Color(tok.BgSurface),
		gfx.LerpLAB(bg, pri, 0.45),
		pri,
		sec,
		acc,
		gfx.LerpLAB(acc, fg, 0.45),
		ctx.Color(tok.FgSubtle),
		fg,
	}
}
