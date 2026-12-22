package widget

import (
	"fmt"
	"math"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// ProgressStyle selects the visual track geometry for ProgressBar.
type ProgressStyle uint8

const (
	// ProgressSmooth renders 8-level Unicode fractional blocks (▏▎▍▌▋▊▉█)
	// for razor-smooth horizontal fill transitions.
	ProgressSmooth ProgressStyle = iota
	// ProgressHalfBlock renders 2-level half-block fills (▌█).
	ProgressHalfBlock
	// ProgressLine renders crisp thin-line progress rails (━ and ─).
	ProgressLine
	// ProgressSolid renders classic solid/shaded block bars (█ and ░).
	ProgressSolid
)

// String returns the canonical lowercase name of ProgressStyle.
func (s ProgressStyle) String() string {
	switch s {
	case ProgressSmooth:
		return "smooth"
	case ProgressHalfBlock:
		return "half-block"
	case ProgressLine:
		return "line"
	case ProgressSolid:
		return "solid"
	default:
		return "smooth"
	}
}

var smoothEighths = [8]rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉'}

// ProgressBar renders a theme-aware, CIELAB-gradient progress bar with 8-level
// sub-cell horizontal resolution, Fluent cubic-bezier eased transitions (zero
// external spring dependency), optional indeterminate shimmer, and zero idle
// ticks once settled.
type ProgressBar struct {
	Label         string
	Detail        string // Optional right-side hint (e.g. ETA, throughput, step count).
	Style         ProgressStyle
	Gradient      bool
	ShowPercent   bool
	PercentFormat string // Defaults to " %3.0f%%".
	Indeterminate bool
	ScaleGradient bool // Stretch gradient across filled portion instead of full track.
	Duration      time.Duration

	// Optional semantic color overrides (zero theme.Color uses theme tokens).
	FillStart theme.Color
	FillEnd   theme.Color
	TrackFg   theme.Color

	target float64
	from   float64
	shown  float64
	tr     clock.Transition
	curve  clock.Curve
}

var _ pulse.Component = (*ProgressBar)(nil)

// NewProgressBar constructs a ProgressBar with smooth 8-level fractional
// blocks, perceptual CIELAB gradient fill, percentage readout, and FluentOut
// easing.
func NewProgressBar() *ProgressBar {
	return &ProgressBar{
		Style:         ProgressSmooth,
		Gradient:      true,
		ShowPercent:   true,
		PercentFormat: " %3.0f%%",
		Duration:      260 * time.Millisecond,
		curve:         clock.FluentOut,
	}
}

// Percent returns the target completion ratio in [0, 1].
func (p *ProgressBar) Percent() float64 {
	return p.target
}

// DisplayPercent returns the currently rendered (possibly eased) ratio in [0, 1].
func (p *ProgressBar) DisplayPercent() float64 {
	return p.shown
}

// SetPercent snaps immediately to v (clamped to [0, 1]; NaN becomes 0) without
// arming an animation transition.
func (p *ProgressBar) SetPercent(v float64) {
	v = clampProgress(v)
	p.target = v
	p.from = v
	p.shown = v
	p.tr.Active = false
}

// AnimateTo eases smoothly from the currently displayed value toward v using
// Pulse's Fluent cubic-bezier clock. When animated is false (reduced motion) or
// Duration <= 0, it snaps immediately so zero idle ticks are armed.
func (p *ProgressBar) AnimateTo(v float64, now time.Time, animated bool) {
	v = clampProgress(v)
	if !animated || p.Duration <= 0 || math.Abs(v-p.shown) < 0.0005 {
		p.SetPercent(v)
		return
	}
	p.from = p.shown
	p.target = v
	p.tr.Start(now, p.Duration)
}

// Increment eases the bar forward by delta.
func (p *ProgressBar) Increment(delta float64, now time.Time, animated bool) {
	p.AnimateTo(p.target+delta, now, animated)
}

// NeedsTick reports whether the bar requires clock ticks to animate an active
// transition or indeterminate shimmer sweep.
func (p *ProgressBar) NeedsTick() bool {
	return p.Indeterminate || p.tr.Active
}

// Update advances any active transition deterministically using ctx.Now.
func (p *ProgressBar) Update(_ pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if p.tr.Active {
		t := p.tr.Value(ctx.Now, p.effectiveCurve(), ctx.Animated())
		p.shown = p.from + (p.target-p.from)*t
		if p.tr.Done(ctx.Now, ctx.Animated()) {
			p.shown = p.target
			p.tr.Active = false
		}
	}
	return nil
}

// Render paints the progress bar across row 0 of buf.
func (p *ProgressBar) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	p.renderAt(ctx, buf, 0, 0, buf.Width, theme.Color{})
}

func (p *ProgressBar) renderAt(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, w int, bg theme.Color) {
	if w <= 0 || y < 0 || y >= buf.Height {
		return
	}
	tok := ctx.Theme.Tokens
	bgCol := ctx.Color(bg)
	col := x
	endX := x + w

	// Left label (clipped gracefully to leave room for the track).
	if p.Label != "" && w >= 12 {
		maxLbl := max(0, w/2-2)
		lbl := TruncateToWidth(p.Label, maxLbl)
		col += buf.WriteString(col, y, lbl, ctx.Style(tok.FgBase, bg).Bold())
		if col < endX {
			buf.Set(col, y, ' ', gfx.Style{Bg: bgCol})
			col++
		}
	}

	// Build right suffix (percentage and optional detail hint).
	right := ""
	if p.ShowPercent && !p.Indeterminate {
		fmtStr := p.PercentFormat
		if fmtStr == "" {
			fmtStr = " %3.0f%%"
		}
		right += fmt.Sprintf(fmtStr, p.currentPercent(ctx)*100.0)
	}
	if p.Detail != "" {
		if right != "" {
			right += " · "
		} else {
			right += " "
		}
		right += p.Detail
	}

	rem := endX - col
	if rem <= 0 {
		return
	}

	rightW := gfx.StringWidth(right)
	if rightW > rem-4 {
		if rem >= 8 {
			right = TruncateToWidth(right, rem/2)
			rightW = gfx.StringWidth(right)
		} else {
			right = ""
			rightW = 0
		}
	}
	trackW := rem - rightW
	if trackW < 1 {
		trackW = 1
	}

	startCol := p.FillStart
	if !startCol.Set {
		startCol = tok.Primary
	}
	endCol := p.FillEnd
	if !endCol.Set {
		endCol = tok.Accent
	}
	trackCol := p.TrackFg
	if !trackCol.Set {
		trackCol = tok.Border
	}

	if p.Indeterminate {
		p.renderIndeterminate(ctx, buf, col, y, trackW, startCol, endCol, trackCol, bgCol)
	} else {
		p.renderDeterminate(ctx, buf, col, y, trackW, p.currentPercent(ctx), startCol, endCol, trackCol, bgCol)
	}

	if rightW > 0 {
		rx := col + trackW
		if rx < endX {
			pctSt := ctx.Style(tok.FgSubtle, bg)
			if p.currentPercent(ctx) >= 0.999 && !p.Indeterminate {
				pctSt = ctx.Style(tok.Success, bg).Bold()
			}
			buf.WriteString(rx, y, TruncateToWidth(right, endX-rx), pctSt)
		}
	}
}

func (p *ProgressBar) renderDeterminate(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, trackW int, ratio float64, startCol, endCol, trackCol theme.Color, bgCol gfx.Color) {
	cStart := ctx.Color(startCol)
	cEnd := ctx.Color(endCol)
	cTrack := ctx.Color(trackCol)

	exact := ratio * float64(trackW)
	fullCells := int(math.Floor(exact))
	frac := exact - float64(fullCells)

	var grad []gfx.Color
	if p.Gradient && !ctx.Caps.NoColor && trackW > 0 {
		span := trackW
		if p.ScaleGradient && fullCells > 0 {
			span = max(1, int(math.Ceil(exact)))
		}
		grad = gfx.Blend1D(span, cStart, cEnd)
	}

	fullGlyph := '█'
	emptyGlyph := '░'
	switch p.Style {
	case ProgressLine:
		fullGlyph = '━'
		emptyGlyph = '─'
	case ProgressSmooth, ProgressHalfBlock:
		emptyGlyph = '─'
	}

	fillAt := func(i int) gfx.Color {
		if ctx.Caps.NoColor {
			return gfx.NoColor()
		}
		if len(grad) > 0 {
			idx := min(i, len(grad)-1)
			return grad[idx]
		}
		return cStart
	}

	for i := 0; i < trackW; i++ {
		dx := x + i
		if i < fullCells {
			buf.Set(dx, y, fullGlyph, gfx.Style{Fg: fillAt(i), Bg: bgCol})
			continue
		}
		if i == fullCells && frac > 0.01 {
			switch p.Style {
			case ProgressSmooth:
				eighth := int(math.Round(frac * 8.0))
				if eighth >= 8 {
					buf.Set(dx, y, '█', gfx.Style{Fg: fillAt(i), Bg: bgCol})
					continue
				}
				if eighth > 0 {
					buf.Set(dx, y, smoothEighths[eighth], gfx.Style{Fg: fillAt(i), Bg: bgCol})
					continue
				}
			case ProgressHalfBlock:
				if frac >= 0.5 {
					buf.Set(dx, y, '▌', gfx.Style{Fg: fillAt(i), Bg: bgCol})
					continue
				}
			}
		}
		buf.Set(dx, y, emptyGlyph, gfx.Style{Fg: cTrack, Bg: bgCol})
	}
}

func (p *ProgressBar) renderIndeterminate(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, trackW int, startCol, endCol, trackCol theme.Color, bgCol gfx.Color) {
	cStart := ctx.Color(startCol)
	cEnd := ctx.Color(endCol)
	cTrack := ctx.Color(trackCol)

	segW := max(2, trackW/3)
	period := max(1, trackW+segW)
	pos := 0
	if ctx.Animated() {
		pos = int(clock.TickIndex(ctx.Now, clock.DefaultInterval)) % period
	} else {
		pos = (trackW - segW) / 2
	}
	head := pos - segW
	emptyGlyph := '─'
	fullGlyph := '━'
	if p.Style == ProgressSolid {
		emptyGlyph = '░'
		fullGlyph = '█'
	}

	for i := 0; i < trackW; i++ {
		dx := x + i
		rel := i - head
		if rel >= 0 && rel < segW {
			t := float64(rel) / float64(max(1, segW-1))
			fg := cStart
			if !ctx.Caps.NoColor && p.Gradient {
				fg = gfx.LerpLAB(cStart, cEnd, t)
			}
			buf.Set(dx, y, fullGlyph, gfx.Style{Fg: fg, Bg: bgCol})
		} else {
			buf.Set(dx, y, emptyGlyph, gfx.Style{Fg: cTrack, Bg: bgCol})
		}
	}
}

func (p *ProgressBar) currentPercent(ctx pulse.FrameContext) float64 {
	if !p.tr.Active {
		return clampProgress(p.shown)
	}
	t := p.tr.Value(ctx.Now, p.effectiveCurve(), ctx.Animated())
	return clampProgress(p.from + (p.target-p.from)*t)
}

func (p *ProgressBar) effectiveCurve() clock.Curve {
	if p.curve == (clock.Curve{}) {
		return clock.FluentOut
	}
	return p.curve
}

func clampProgress(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
