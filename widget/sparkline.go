package widget

import (
	"math"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
)

const sparkBlockRunes = "▁▂▃▄▅▆▇█"

// Sparkline renders a compact time-series chart either at high resolution using
// Unicode Braille polylines (UseBraille=true) or with crisp Unicode block bars
// (▁▂▃▄▅▆▇█) and an optional horizontal CIELAB theme gradient.
type Sparkline struct {
	MaxSamples int
	UseBraille bool
	Gradient   bool
	Fill       bool

	values []float64
}

var _ pulse.Component = (*Sparkline)(nil)

// NewSparkline constructs a Sparkline with MaxSamples=128, UseBraille=true,
// and Gradient=true defaults.
func NewSparkline() *Sparkline {
	return &Sparkline{
		MaxSamples: 128,
		UseBraille: true,
		Gradient:   true,
	}
}

// Values returns a copy of the stored sample slice (or nil if empty).
func (s *Sparkline) Values() []float64 {
	if len(s.values) == 0 {
		return nil
	}
	out := make([]float64, len(s.values))
	copy(out, s.values)
	return out
}

// SetValues replaces the stored samples, retaining at most MaxSamples trailing
// values when MaxSamples > 0.
func (s *Sparkline) SetValues(vals []float64) {
	if len(vals) == 0 {
		s.values = nil
		return
	}
	start := 0
	if s.MaxSamples > 0 && len(vals) > s.MaxSamples {
		start = len(vals) - s.MaxSamples
	}
	n := len(vals) - start
	s.values = make([]float64, n)
	copy(s.values, vals[start:])
}

// Push appends a sample and trims the oldest samples when MaxSamples > 0.
func (s *Sparkline) Push(v float64) {
	s.values = append(s.values, v)
	if s.MaxSamples > 0 && len(s.values) > s.MaxSamples {
		trim := len(s.values) - s.MaxSamples
		copy(s.values, s.values[trim:])
		s.values = s.values[:s.MaxSamples]
	}
}

// Update implements pulse.Component.
func (s *Sparkline) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd { return nil }

// Render draws the sparkline into buf. Empty series render a clean blank
// background; constant series render along the vertical midline.
func (s *Sparkline) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	bgSt := ctx.Style(tok.FgBase, tok.BgBase)
	buf.Clear(bgSt)

	if len(s.values) == 0 {
		return
	}

	minV, maxV, ok := finiteBounds(s.values)
	if !ok {
		return
	}

	var grad []gfx.Color
	if s.Gradient && !ctx.Caps.NoColor {
		grad = gfx.Blend1D(buf.Width, ctx.Color(tok.Primary), ctx.Color(tok.Accent))
	}

	if s.UseBraille {
		s.renderBraille(ctx, buf, minV, maxV, grad)
		return
	}
	s.renderBlocks(ctx, buf, minV, maxV, grad)
}

func (s *Sparkline) renderBraille(ctx pulse.FrameContext, buf *gfx.Buffer, minV, maxV float64, grad []gfx.Color) {
	tok := ctx.Theme.Tokens
	bc := gfx.NewBrailleCanvas(buf.Width, buf.Height)
	bw, bh := bc.Width, bc.Height
	if bw <= 0 || bh <= 0 {
		return
	}

	n := len(s.values)
	pts := make([][2]int, bw)
	for px := 0; px < bw; px++ {
		v := sampleAt(s.values, px, bw)
		norm := normalizeSample(v, minV, maxV)
		py := bh - 1 - int(math.Round(norm*float64(bh-1)))
		py = max(0, min(bh-1, py))
		pts[px] = [2]int{px, py}
		if n == 1 {
			bc.Set(px, py, true)
		}
	}

	// Optional subtle Bayer-stippled area fill underneath the curve.
	if s.Fill {
		bg := ctx.Color(tok.BgBase)
		for px := 0; px < bw; px++ {
			topY := pts[px][1]
			for py := topY + 1; py < bh; py++ {
				if (px+py)%2 == 0 && py%2 == 1 {
					bc.Set(px, py, true)
					if len(grad) > 0 && !ctx.Caps.NoColor {
						// Soften area dots smoothly toward BgBase.
						t := 0.35 + 0.35*float64(py-topY)/float64(max(1, bh-topY))
						bc.SetColor(px, py, gfx.LerpLAB(grad[px/2], bg, t))
					}
				}
			}
		}
	}

	if n > 1 {
		bc.DrawPolyline(pts)
	}

	if len(grad) > 0 {
		// Assign crisp horizontal gradient colors along the plotted polyline curve.
		for px := 0; px < bw; px++ {
			py := pts[px][1]
			if bc.At(px, py) {
				bc.SetColor(px, py, grad[px/2])
			}
			if px > 0 {
				y0, y1 := pts[px-1][1], py
				if y0 > y1 {
					y0, y1 = y1, y0
				}
				for yy := y0; yy <= y1; yy++ {
					if bc.At(px, yy) {
						bc.SetColor(px, yy, grad[px/2])
					}
				}
			}
		}
	}

	bc.Render(buf, 0, 0, ctx.Style(tok.Primary, tok.BgBase))
}

func (s *Sparkline) renderBlocks(ctx pulse.FrameContext, buf *gfx.Buffer, minV, maxV float64, grad []gfx.Color) {
	tok := ctx.Theme.Tokens
	blocks := []rune(sparkBlockRunes)
	totalLevels := buf.Height * len(blocks)

	bg := ctx.Color(tok.BgBase)
	baseFg := ctx.Color(tok.Primary)

	for x := 0; x < buf.Width; x++ {
		v := sampleAt(s.values, x, buf.Width)
		norm := normalizeSample(v, minV, maxV)
		level := int(math.Round(norm * float64(totalLevels)))
		if level < 1 {
			level = 1
		}
		if level > totalLevels {
			level = totalLevels
		}

		fg := baseFg
		if len(grad) > x {
			fg = grad[x]
		}
		st := gfx.Style{Fg: fg, Bg: bg}

		rem := level
		for y := buf.Height - 1; y >= 0 && rem > 0; y-- {
			if rem >= len(blocks) {
				buf.Set(x, y, blocks[len(blocks)-1], st)
				rem -= len(blocks)
			} else {
				buf.Set(x, y, blocks[rem-1], st)
				rem = 0
			}
		}
	}
}

func finiteBounds(vals []float64) (minV, maxV float64, ok bool) {
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if !ok {
			minV, maxV, ok = v, v, true
			continue
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	return minV, maxV, ok
}

func sampleAt(vals []float64, pos, span int) float64 {
	n := len(vals)
	if n == 1 || span <= 1 {
		return vals[n-1]
	}
	idx := int(math.Round(float64(pos) * float64(n-1) / float64(span-1)))
	idx = max(0, min(n-1, idx))
	return vals[idx]
}

func normalizeSample(v, minV, maxV float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || maxV <= minV {
		return 0.5
	}
	norm := (v - minV) / (maxV - minV)
	if norm < 0 {
		return 0
	}
	if norm > 1 {
		return 1
	}
	return norm
}
