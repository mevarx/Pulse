package widget

import (
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// Spinner renders a clock-locked scramble strip paired with an optional label
// and animated ellipsis. When ctx.Animated() is true, it applies a CIELAB
// Blend1D gradient across the scramble strip; otherwise it renders a static
// fallback without motion.
type Spinner struct {
	Width     int
	Label     string
	HasSuffix bool
	Since     time.Time
	Active    bool
}

var _ pulse.Component = (*Spinner)(nil)

// NewSpinner creates an active Spinner with a default 8-cell scramble strip.
func NewSpinner(label string) *Spinner {
	return &Spinner{
		Width:  8,
		Label:  label,
		Active: true,
	}
}

// Start activates the spinner and records its start time for birth progression.
func (s *Spinner) Start(now time.Time) {
	s.Active = true
	s.Since = now
}

// Stop deactivates the spinner.
func (s *Spinner) Stop() {
	s.Active = false
}

// Update implements pulse.Component.
func (s *Spinner) Update(_ pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if s.Active && s.Since.IsZero() && !ctx.Now.IsZero() {
		s.Since = ctx.Now
	}
	return nil
}

// Render draws the spinner into row 0 of buf.
func (s *Spinner) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 || !s.Active {
		return
	}
	s.renderAt(ctx, buf, 0, 0, buf.Width, theme.Color{})
}

func (s *Spinner) renderAt(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, maxW int, bg theme.Color) int {
	if maxW <= 0 {
		return 0
	}
	stripW := s.Width
	if stripW <= 0 {
		stripW = 8
	}
	if stripW > maxW {
		stripW = maxW
	}

	tok := ctx.Theme.Tokens
	animated := ctx.Animated()
	row := clock.ScrambleRow(stripW, s.Since, ctx.Now, animated)

	bgColor := ctx.Color(bg)
	col := x
	if animated && !ctx.Caps.NoColor && len(row) > 0 {
		grad := gfx.Blend1D(len(row), ctx.Color(tok.Primary), ctx.Color(tok.Accent), ctx.Color(tok.Secondary))
		for i := 0; i < len(row) && col < x+maxW; i++ {
			buf.Set(col, y, rune(row[i]), gfx.Style{Fg: grad[i], Bg: bgColor})
			col++
		}
	} else {
		st := ctx.Style(tok.FgMuted, bg)
		col += buf.WriteString(col, y, row, st)
	}

	if s.Label == "" || col+1 >= x+maxW {
		return col - x
	}

	buf.Set(col, y, ' ', ctx.Style(tok.FgSubtle, bg))
	col++

	age := clock.TickIndex(ctx.Now, clock.DefaultInterval) / 4
	ellipsis := clock.Ellipsis(age, s.HasSuffix, animated)
	fullLabel := TruncateToWidth(s.Label+ellipsis, x+maxW-col)

	if animated && !ctx.Caps.NoColor {
		runs := clock.ShimmerRuns(fullLabel, ctx.Now)
		for _, run := range runs {
			col += buf.WriteString(col, y, run.Text, shimmerStyle(ctx, run.Tier, bg))
		}
	} else {
		col += buf.WriteString(col, y, fullLabel, ctx.Style(tok.FgSubtle, bg))
	}

	return col - x
}

func shimmerStyle(ctx pulse.FrameContext, tier int, bg theme.Color) gfx.Style {
	tok := ctx.Theme.Tokens
	switch tier {
	case 2:
		return ctx.Style(tok.ShimmerBright, bg).Bold()
	case 1:
		return ctx.Style(tok.ShimmerMid, bg)
	default:
		return ctx.Style(tok.ShimmerDim, bg)
	}
}

// StatusBar renders a single-line status bar with left context (status, model,
// workspace), an optional live scramble + shimmer working indicator, and right
// metrics with graceful narrow-width squeezing.
type StatusBar struct {
	Status       string
	Model        string
	Workspace    string
	Working      bool
	WorkingLabel string
	WorkingSince time.Time
	Metrics      string
}

var _ pulse.Component = (*StatusBar)(nil)

// NewStatusBar constructs a StatusBar with default fields.
func NewStatusBar(status, model, workspace string) *StatusBar {
	return &StatusBar{
		Status:    status,
		Model:     model,
		Workspace: workspace,
	}
}

// Update implements pulse.Component.
func (sb *StatusBar) Update(_ pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if sb.Working && sb.WorkingSince.IsZero() && !ctx.Now.IsZero() {
		sb.WorkingSince = ctx.Now
	}
	return nil
}

// Render draws the status bar across row 0 of buf.
func (sb *StatusBar) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	bg := tok.BgSubtle
	baseSt := ctx.Style(tok.FgSubtle, bg)
	buf.FillRect(0, 0, buf.Width, 1, ' ', baseSt)

	// Measure right-hand metrics first so we know how much room remains.
	metricsText := ""
	metricsW := 0
	if sb.Metrics != "" && buf.Width >= 24 {
		maxMetrics := buf.Width / 2
		metricsText = TruncateToWidth(sb.Metrics, maxMetrics)
		metricsW = gfx.StringWidth(metricsText)
	}

	leftBudget := buf.Width
	if metricsW > 0 {
		leftBudget = buf.Width - metricsW - 2 // leave space before metrics + right padding
	}
	if leftBudget < 0 {
		leftBudget = 0
	}

	col := 1
	maxLeft := leftBudget
	if maxLeft > buf.Width {
		maxLeft = buf.Width
	}

	// 1. Live working indicator (highest priority when active) OR status pill.
	if sb.Working {
		label := sb.WorkingLabel
		if label == "" {
			label = "Working"
		}
		sp := Spinner{
			Width:     6,
			Label:     label,
			HasSuffix: sb.Model != "" || sb.Workspace != "",
			Since:     sb.WorkingSince,
			Active:    true,
		}
		if col < maxLeft {
			col += sp.renderAt(ctx, buf, col, 0, maxLeft-col, bg)
		}
	} else if sb.Status != "" && col < maxLeft {
		pillText := TruncateToWidth(" "+sb.Status+" ", maxLeft-col)
		ink := theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Primary)
		col += buf.WriteString(col, 0, pillText, ctx.Style(ink, tok.Primary).Bold())
	}

	sepSt := ctx.Style(tok.FgMuted, bg)

	// 2. Model name (included when space allows).
	if sb.Model != "" && col+4 < maxLeft {
		col += buf.WriteString(col, 0, " · ", sepSt)
		modelText := TruncateToWidth(sb.Model, maxLeft-col)
		col += buf.WriteString(col, 0, modelText, ctx.Style(tok.FgBase, bg))
	}

	// 3. Workspace name (squeezed/dropped gracefully on narrow terminals).
	if sb.Workspace != "" && col+6 < maxLeft {
		col += buf.WriteString(col, 0, " · ", sepSt)
		wsText := TruncateToWidth(sb.Workspace, maxLeft-col)
		col += buf.WriteString(col, 0, wsText, ctx.Style(tok.FgMuted, bg))
	}

	// 4. Right-aligned metrics.
	if metricsW > 0 {
		rx := buf.Width - metricsW - 1
		if rx < col+1 {
			avail := buf.Width - col - 2
			if avail > 0 {
				metricsText = TruncateToWidth(metricsText, avail)
				metricsW = gfx.StringWidth(metricsText)
				rx = buf.Width - metricsW - 1
			} else {
				return
			}
		}
		if rx >= 0 {
			buf.WriteString(rx, 0, metricsText, ctx.Style(tok.FgMuted, bg))
		}
	}
}
