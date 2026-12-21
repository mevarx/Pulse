package widget

import (
	"image"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// Banner renders big 5-row geometric block typography using Pulse's built-in
// banner font with an optional horizontal theme gradient.
type Banner struct {
	text     string
	Gradient bool
	Bg       theme.Color
}

var _ pulse.Component = (*Banner)(nil)

// NewBanner constructs a Banner with horizontal theme gradient enabled.
func NewBanner(text string) *Banner {
	return &Banner{
		text:     text,
		Gradient: true,
	}
}

// Text returns the banner's current text string.
func (b *Banner) Text() string { return b.text }

// SetText updates the banner text.
func (b *Banner) SetText(text string) { b.text = text }

// Width returns the display column width of the banner.
func (b *Banner) Width() int { return gfx.BannerWidth(b.text) }

// Height returns the fixed 5-row height of the block font.
func (b *Banner) Height() int { return 5 }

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
	gfx.RenderBanner(buf, 0, 0, b.text, fg, bg, grad)
}

// ArtKind selects a procedural TUI art renderer for ArtBox.
type ArtKind uint8

const (
	ArtPlasma ArtKind = iota
	ArtContour
	ArtWave
	ArtSphere
	ArtDitherGradient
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
	default:
		return "plasma"
	}
}

// ArtBox renders procedural terminal art (plasma, topographic contours,
// multi-harmonic Braille waves, Lambertian-lit shaded spheres, or dithered
// gradients) harmonized with the active Theme and MotionPolicy.
type ArtBox struct {
	Kind     ArtKind
	Dither   gfx.DitherMode
	Phase    float64
	Speed    float64
	Paused   bool
	Ramp     string
	Vertical bool
}

var _ pulse.Component = (*ArtBox)(nil)

// NewArtBox constructs an ArtBox with DitherBayer8, Speed=0.15 rad/tick, and
// RampBlocks defaults.
func NewArtBox(kind ArtKind) *ArtBox {
	return &ArtBox{
		Kind:   kind,
		Dither: gfx.DitherBayer8,
		Speed:  0.15,
		Ramp:   gfx.RampBlocks,
	}
}

// Update advances Phase on pulse.TickMsg only when !Paused && ctx.Animated().
func (a *ArtBox) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if _, ok := msg.(pulse.TickMsg); ok {
		if !a.Paused && ctx.Animated() {
			a.Phase += a.Speed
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
		stops := []gfx.Color{
			ctx.Color(tok.BgBase),
			ctx.Color(tok.BgSurface),
			ctx.Color(tok.Primary),
			ctx.Color(tok.Secondary),
			ctx.Color(tok.Accent),
		}
		if ctx.Caps.NoColor {
			ramp := a.Ramp
			if ramp == "" {
				ramp = gfx.RampBlocks
			}
			gfx.DitherGradientRect(buf, 0, 0, buf.Width, buf.Height, gfx.NoColor(), gfx.NoColor(), a.Vertical, a.Dither, ramp)
			return
		}
		gfx.DrawPlasma(buf, 0, 0, buf.Width, buf.Height, phase, stops, a.Dither)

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
			ramp := a.Ramp
			if ramp == "" {
				ramp = gfx.RampBlocks
			}
			gfx.DitherGradientRect(buf, 0, 0, buf.Width, buf.Height, gfx.NoColor(), gfx.NoColor(), a.Vertical, a.Dither, ramp)
			return
		}
		var pal []gfx.Color
		if ctx.Theme.Light {
			pal = []gfx.Color{
				ctx.Color(tok.BgBase),
				ctx.Color(tok.BgElevated),
				ctx.Color(tok.Border),
				ctx.Color(tok.Primary),
				ctx.Color(tok.FgBase),
			}
		} else {
			pal = []gfx.Color{
				ctx.Color(tok.BgBase),
				ctx.Color(tok.BgElevated),
				ctx.Color(tok.Primary),
				ctx.Color(tok.Accent),
				ctx.Color(tok.FgBase),
			}
		}
		gfx.DrawShadedSphere(buf, 0, 0, buf.Width, buf.Height, phase, pal, a.Dither)

	case ArtDitherGradient:
		from := ctx.Color(tok.BgBase)
		to := ctx.Color(tok.Primary)
		gfx.DitherGradientRect(buf, 0, 0, buf.Width, buf.Height, from, to, a.Vertical, a.Dither, a.Ramp)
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
	ramp            string
	colorize        bool
	invert          bool
	imgVersion      uint64
	themeEpoch      uint64
	noColor         bool
}

// ImageView renders an image.Image into a terminal buffer via HalfBlock,
// Braille, or ASCII dithering and caches the rendered buffer across settled
// frames so repeated paints incur zero re-dithering.
type ImageView struct {
	Mode            ImageMode
	Dither          gfx.DitherMode
	UseThemePalette bool
	Ramp            string
	Colorize        bool
	Invert          bool

	img        image.Image
	imgVersion uint64
	cacheKey   imageCacheKey
	cached     *gfx.Buffer
	renders    int
}

var _ pulse.Component = (*ImageView)(nil)

// NewImageView constructs an ImageView with ImageHalfBlock, DitherAtkinson,
// and Colorize=true defaults.
func NewImageView(img image.Image) *ImageView {
	v := &ImageView{
		Mode:     ImageHalfBlock,
		Dither:   gfx.DitherAtkinson,
		Colorize: true,
		img:      img,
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
		ramp:            v.Ramp,
		colorize:        v.Colorize,
		invert:          v.Invert,
		imgVersion:      v.imgVersion,
		themeEpoch:      ctx.ThemeEpoch,
		noColor:         ctx.Caps.NoColor,
	}

	if v.cached == nil || v.cacheKey != key {
		rendered := gfx.NewBuffer(buf.Width, buf.Height)
		rendered.Clear(ctx.Style(tok.FgBase, tok.BgBase))

		opts := gfx.ImageOpts{
			Dither:   v.Dither,
			Ramp:     v.Ramp,
			Colorize: v.Colorize && !ctx.Caps.NoColor,
			Invert:   v.Invert,
		}
		if v.UseThemePalette && !ctx.Caps.NoColor {
			opts.Palette = buildThemePalette(ctx)
		}

		switch v.Mode {
		case ImageBraille:
			gfx.RenderImageBraille(rendered, 0, 0, buf.Width, buf.Height, v.img, opts, ctx.Style(tok.FgBase, tok.BgBase))
		case ImageASCII:
			gfx.RenderImageASCII(rendered, 0, 0, buf.Width, buf.Height, v.img, opts)
			applyDefaultBg(rendered, ctx.Color(tok.BgBase))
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
	return []gfx.Color{
		ctx.Color(tok.BgBase),
		ctx.Color(tok.BgSubtle),
		ctx.Color(tok.BgElevated),
		ctx.Color(tok.BgSurface),
		ctx.Color(tok.FgMuted),
		ctx.Color(tok.FgSubtle),
		ctx.Color(tok.FgBase),
		ctx.Color(tok.Primary),
		ctx.Color(tok.Secondary),
		ctx.Color(tok.Accent),
		ctx.Color(tok.Info),
		ctx.Color(tok.Success),
		ctx.Color(tok.Warning),
		ctx.Color(tok.Error),
	}
}
