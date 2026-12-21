package widget

import (
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// Modal is a framed dialog helper with a rounded border, CIELAB gradient title
// bar, safe CenterRect clamping, and backdrop dimming support.
type Modal struct {
	Title       string
	Width       int
	Height      int
	DimBackdrop bool
	Border      gfx.Border
	BorderColor theme.Color
	TitleStart  theme.Color
	TitleEnd    theme.Color
}

// NewModal constructs a Modal frame with rounded borders and DimBackdrop=true.
func NewModal(title string, width, height int) Modal {
	return Modal{
		Title:       title,
		Width:       width,
		Height:      height,
		DimBackdrop: true,
		Border:      gfx.BorderRounded,
	}
}

// RenderFrame draws the modal background, rounded border, and gradient title
// bar into buf, returning a strictly clipped SubView for the modal's interior.
func (m Modal) RenderFrame(ctx pulse.FrameContext, buf *gfx.Buffer) gfx.SubView {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return gfx.SubView{}
	}

	tok := ctx.Theme.Tokens
	bg := tok.BgElevated
	borderCol := m.BorderColor
	if !borderCol.Set {
		borderCol = tok.BorderFocused
	}
	border := m.Border
	if border == (gfx.Border{}) {
		border = gfx.BorderRounded
	}

	buf.Clear(ctx.Style(tok.FgBase, bg))
	buf.DrawBox(0, 0, buf.Width, buf.Height, border, ctx.Style(borderCol, bg))

	if m.Title != "" && buf.Width >= 4 {
		title := TruncateToWidth(" "+m.Title+" ", buf.Width-2)
		startCol := m.TitleStart
		if !startCol.Set {
			startCol = tok.Primary
		}
		endCol := m.TitleEnd
		if !endCol.Set {
			endCol = tok.Accent
		}

		runes := []rune(title)
		x := 1
		if !ctx.Caps.NoColor && len(runes) > 0 {
			grad := gfx.Blend1D(len(runes), ctx.Color(startCol), ctx.Color(endCol))
			bgC := ctx.Color(bg)
			for i, r := range runes {
				rw := gfx.RuneWidth(r)
				if rw == 0 {
					continue
				}
				if x+rw >= buf.Width {
					break
				}
				buf.Set(x, 0, r, gfx.Style{Fg: grad[i], Bg: bgC}.Bold())
				x += rw
			}
		} else {
			buf.WriteString(1, 0, title, ctx.Style(startCol, bg).Bold())
		}
	}

	if buf.Width <= 2 || buf.Height <= 2 {
		return buf.Sub(0, 0, 0, 0)
	}
	return buf.Sub(1, 1, buf.Width-2, buf.Height-2)
}

// Layer constructs a centered, clamped gfx.Layer for the compositor with
// DimBackdrop preserved.
func (m Modal) Layer(ctx pulse.FrameContext, canvasW, canvasH, z int, renderBody func(ctx pulse.FrameContext, inner gfx.SubView)) gfx.Layer {
	x, y, cw, ch := gfx.CenterRect(canvasW, canvasH, m.Width, m.Height)
	modalBuf := gfx.NewBuffer(cw, ch)
	inner := m.RenderFrame(ctx, modalBuf)
	if renderBody != nil && inner.Width > 0 && inner.Height > 0 {
		renderBody(ctx, inner)
	}
	return gfx.Layer{
		Buf:         modalBuf,
		X:           x,
		Y:           y,
		Z:           z,
		DimBackdrop: m.DimBackdrop,
	}
}

// ApprovalDecision records the outcome of an ApprovalModal prompt.
type ApprovalDecision uint8

const (
	DecisionPending ApprovalDecision = iota
	DecisionApprove
	DecisionApproveAlways
	DecisionDeny
)

// ApprovalModal is a high-stakes confirmation overlay implementing
// pulse.Overlay with PriorityPreempt, danger-biased default Deny, y/a/n/esc
// key handling, and an integrated pulse.InputGrace window.
type ApprovalModal struct {
	id         string
	Title      string
	Body       string
	Width      int
	Height     int
	OnDecision func(ApprovalDecision) pulse.Cmd

	grace    pulse.InputGrace
	decision ApprovalDecision
}

var _ pulse.Overlay = (*ApprovalModal)(nil)

// NewApprovalModal creates an ApprovalModal and arms its InputGrace window at
// openedAt to absorb accidental in-flight keypresses.
func NewApprovalModal(id, title, body string, openedAt time.Time) *ApprovalModal {
	m := &ApprovalModal{
		id:       id,
		Title:    title,
		Body:     body,
		Width:    64,
		Height:   11,
		decision: DecisionPending,
	}
	m.grace.Open(id, openedAt)
	return m
}

// ID implements pulse.Overlay.
func (a *ApprovalModal) ID() string { return a.id }

// Priority implements pulse.Overlay, always returning pulse.PriorityPreempt.
func (a *ApprovalModal) Priority() pulse.Priority { return pulse.PriorityPreempt }

// Decision returns the recorded ApprovalDecision (DecisionPending until resolved).
func (a *ApprovalModal) Decision() ApprovalDecision { return a.decision }

// Resolved reports whether the user has approved or denied the prompt.
func (a *ApprovalModal) Resolved() bool { return a.decision != DecisionPending }

// GraceActive reports whether input grace is still active at now.
func (a *ApprovalModal) GraceActive(now time.Time) bool {
	return a.grace.Active(now)
}

// Close disarms input grace and records the close timestamp for reopen-skip.
func (a *ApprovalModal) Close(now time.Time) {
	a.grace.Close(now)
}

// Update implements pulse.Overlay.
//
// While InputGrace is active, keypresses are absorbed and dropped (never
// approving). Once grace elapses:
//   - 'y' / 'Y' -> DecisionApprove
//   - 'a' / 'A' -> DecisionApproveAlways
//   - 'n' / 'N' / 'esc' / 'enter' -> DecisionDeny (danger-biased default)
func (a *ApprovalModal) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
	key, ok := msg.(pulse.KeyMsg)
	if !ok {
		return nil, false
	}

	// Absorb accidental in-flight keypresses during InputGrace.
	if a.grace.Absorb(ctx.Now) {
		return nil, true
	}

	var next ApprovalDecision
	switch key.String() {
	case "y", "Y", "shift+Y":
		next = DecisionApprove
	case "a", "A", "shift+A":
		next = DecisionApproveAlways
	case "n", "N", "shift+N", "esc", "enter":
		next = DecisionDeny
	default:
		// Preemptive modal captures all non-matching keys so nothing leaks underneath.
		return nil, true
	}

	a.decision = next
	a.grace.Close(ctx.Now)
	if a.OnDecision != nil {
		return a.OnDecision(next), true
	}
	return nil, true
}

// Render implements pulse.Overlay, rendering the centered modal frame (with
// backdrop dimming when buf is larger than the modal).
func (a *ApprovalModal) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	modalW := a.Width
	if modalW <= 0 {
		modalW = 64
	}
	modalH := a.Height
	if modalH <= 0 {
		modalH = 11
	}

	x, y, cw, ch := gfx.CenterRect(buf.Width, buf.Height, modalW, modalH)
	if cw < buf.Width || ch < buf.Height {
		buf.DimRect(0, 0, buf.Width, buf.Height)
	}

	layer := a.Layer(ctx, buf.Width, buf.Height, 100)
	layer.DimBackdrop = false // already dimmed above if larger
	var comp gfx.Compositor
	comp.Add(gfx.Layer{Buf: layer.Buf, X: x, Y: y, Z: 100})
	comp.Compose(buf)
}

// Layer constructs a compositor gfx.Layer for the ApprovalModal with
// DimBackdrop=true and safe CenterRect clamping.
func (a *ApprovalModal) Layer(ctx pulse.FrameContext, canvasW, canvasH, z int) gfx.Layer {
	tok := ctx.Theme.Tokens
	modalW := a.Width
	if modalW <= 0 {
		modalW = 64
	}
	modalH := a.Height
	if modalH <= 0 {
		modalH = 11
	}

	title := a.Title
	if title == "" {
		title = "Approval Required"
	}

	frame := NewModal(title, modalW, modalH)
	frame.BorderColor = tok.Warning
	frame.TitleStart = tok.Warning
	frame.TitleEnd = tok.Destructive

	return frame.Layer(ctx, canvasW, canvasH, z, func(ctx pulse.FrameContext, inner gfx.SubView) {
		bg := tok.BgElevated
		bodySt := ctx.Style(tok.FgBase, bg)
		hintY := inner.Height - 1

		// Wrapped body text above the action footer.
		bodyLines := WrapText(a.Body, max(1, inner.Width-2))
		maxBodyRows := max(0, hintY-1)
		for i := 0; i < len(bodyLines) && i < maxBodyRows; i++ {
			inner.WriteString(1, i, bodyLines[i], bodySt)
		}

		if hintY < 0 {
			return
		}

		// Footer: danger-biased default Deny badge + Approve / Always hints.
		if a.grace.Active(ctx.Now) {
			msg := TruncateToWidth("Reviewing prompt (input grace active)...", max(0, inner.Width-2))
			inner.WriteString(1, hintY, msg, ctx.Style(tok.Warning, bg).Italic())
			return
		}

		col := 1
		denyInk := theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Destructive)
		denyTag := TruncateToWidth(" [N/Esc] Deny ", max(0, inner.Width-col))
		col += inner.WriteString(col, hintY, denyTag, ctx.Style(denyInk, tok.Destructive).Bold())

		if col+2 < inner.Width {
			rest := TruncateToWidth("  [Y] Approve  [A] Always", inner.Width-col-1)
			inner.WriteString(col, hintY, rest, ctx.Style(tok.FgSubtle, bg))
		}
	})
}
