package widget

import (
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
)

// ASCIIPlayer renders static images or animated GIFs using Pulse's 6D internal
// + 10D external shape-matching ASCII engine, caching rendered frames per
// (frameIndex, dimensions, options, themeEpoch) so settled frames incur zero
// redundant vector matching and paused playback arms zero idle ticks.
type ASCIIPlayer struct {
	Opts   gfx.ShapeASCIIOpts
	Loop   bool
	Paused bool
	Speed  float64

	anim       *gfx.ASCIIAnimation
	animVer    uint64
	elapsed    time.Duration
	lastTickAt time.Time
	hasTick    bool

	cacheKey asciiPlayerCacheKey
	cached   *gfx.Buffer
	renders  int
}

var _ pulse.Component = (*ASCIIPlayer)(nil)

type asciiPlayerCacheKey struct {
	width       int
	height      int
	frameIdx    int
	animVer     uint64
	colorMode   gfx.ShapeColorMode
	fitMode     gfx.ShapeFitMode
	charset     string
	fg, bg      gfx.Color
	intContrast float64
	extContrast float64
	blackPoint  float64
	whitePoint  float64
	gamma       float64
	dither      gfx.DitherMode
	invert      bool
	autoLevels  bool
	noColor     bool
	themeEpoch  uint64
}

// NewASCIIPlayer constructs an ASCIIPlayer ready for SetImage, SetAnimation, or
// LoadFile.
func NewASCIIPlayer() *ASCIIPlayer {
	return &ASCIIPlayer{
		Opts:  gfx.DefaultShapeASCIIOpts(),
		Loop:  true,
		Speed: 1.0,
	}
}

// SetImage displays a single static image.
func (p *ASCIIPlayer) SetImage(img image.Image) {
	if img == nil {
		p.anim = nil
	} else {
		b := img.Bounds()
		p.anim = &gfx.ASCIIAnimation{
			Frames: []gfx.ASCIIFrame{{Image: img, Duration: time.Second}},
			Width:  b.Dx(),
			Height: b.Dy(),
			Total:  time.Second,
		}
	}
	p.elapsed = 0
	p.hasTick = false
	p.animVer++
	p.cached = nil
}

// SetAnimation assigns a multi-frame ASCIIAnimation and resets playback to frame 0.
func (p *ASCIIPlayer) SetAnimation(anim *gfx.ASCIIAnimation) {
	p.anim = anim
	p.elapsed = 0
	p.hasTick = false
	p.animVer++
	p.cached = nil
}

// LoadFile loads any JPEG, PNG, or animated GIF from path using only the Go
// standard library.
func (p *ASCIIPlayer) LoadFile(path string) error {
	if strings.HasSuffix(strings.ToLower(path), ".gif") {
		anim, err := gfx.LoadGIFAnimation(path)
		if err != nil {
			return err
		}
		p.SetAnimation(anim)
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	img, format, err := image.Decode(f)
	if err != nil {
		return err
	}
	if format == "gif" {
		anim, err := gfx.LoadGIFAnimation(path)
		if err == nil {
			p.SetAnimation(anim)
			return nil
		}
	}
	p.SetImage(img)
	return nil
}

// IsAnimated reports whether the loaded media has more than 1 frame.
func (p *ASCIIPlayer) IsAnimated() bool {
	return p.anim != nil && len(p.anim.Frames) > 1
}

// FrameCount returns the total number of frames loaded.
func (p *ASCIIPlayer) FrameCount() int {
	if p.anim == nil {
		return 0
	}
	return len(p.anim.Frames)
}

// FrameIndex returns the currently displayed frame index.
func (p *ASCIIPlayer) FrameIndex() int {
	if p.anim == nil {
		return 0
	}
	return p.anim.FrameIndexAt(p.elapsed, p.Loop)
}

// Renders returns the cumulative number of shape-matching render passes (test seam).
func (p *ASCIIPlayer) Renders() int { return p.renders }

// Reset rewinds playback to frame 0.
func (p *ASCIIPlayer) Reset() {
	p.elapsed = 0
	p.hasTick = false
	p.cached = nil
}

// Update advances animation playback on pulse.TickMsg when !Paused && ctx.Animated().
func (p *ASCIIPlayer) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if _, ok := msg.(pulse.TickMsg); !ok {
		return nil
	}
	if p.Paused || !ctx.Animated() || !p.IsAnimated() {
		p.hasTick = false
		return nil
	}
	if !p.hasTick {
		p.lastTickAt = ctx.Now
		p.hasTick = true
		return nil
	}
	dt := ctx.Now.Sub(p.lastTickAt)
	p.lastTickAt = ctx.Now
	if dt <= 0 {
		return nil
	}
	if dt > 250*time.Millisecond {
		dt = 250 * time.Millisecond
	}
	speed := p.Speed
	if speed <= 0 {
		speed = 1.0
	}
	p.elapsed += time.Duration(float64(dt) * speed)
	return nil
}

// Render draws the current frame into buf using cached 6D+10D shape-matching ASCII.
func (p *ASCIIPlayer) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	if p.anim == nil || len(p.anim.Frames) == 0 {
		buf.Clear(ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase))
		return
	}

	opts := p.Opts
	if ctx.Caps.NoColor {
		opts.ColorMode = gfx.ShapeMono
		opts.FgColor = gfx.NoColor()
		opts.BgColor = gfx.NoColor()
	}

	frameIdx := p.FrameIndex()
	key := asciiPlayerCacheKey{
		width:       buf.Width,
		height:      buf.Height,
		frameIdx:    frameIdx,
		animVer:     p.animVer,
		colorMode:   opts.ColorMode,
		fitMode:     opts.FitMode,
		charset:     opts.Charset,
		fg:          opts.FgColor,
		bg:          opts.BgColor,
		intContrast: opts.InternalContrast,
		extContrast: opts.ExternalContrast,
		blackPoint:  opts.BlackPoint,
		whitePoint:  opts.WhitePoint,
		gamma:       opts.Gamma,
		dither:      opts.Dither,
		invert:      opts.Invert,
		autoLevels:  opts.AutoLevels,
		noColor:     ctx.Caps.NoColor,
		themeEpoch:  ctx.ThemeEpoch,
	}

	if p.cached == nil || p.cacheKey != key {
		rendered := gfx.NewBuffer(buf.Width, buf.Height)
		fr := p.anim.Frames[frameIdx]
		if fr.Image != nil {
			gfx.RenderImageShapeASCII(rendered, 0, 0, buf.Width, buf.Height, fr.Image, opts)
		}
		if ctx.Caps.NoColor {
			stripBufferColors(rendered)
		}
		p.cached = rendered
		p.cacheKey = key
		p.renders++
	}

	for y := 0; y < buf.Height && y < p.cached.Height; y++ {
		copyRow(buf, y, p.cached, y, 0)
	}
}
