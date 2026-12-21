package pulse

import (
	"time"

	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

// FrameContext is an immutable snapshot of runtime state passed to every
// Update, View, Overlay, and Component call.
type FrameContext struct {
	Theme       theme.Theme
	Caps        term.Caps
	Motion      term.MotionPolicy
	Now         time.Time
	Width       int
	Height      int
	Compact     bool
	LayoutEpoch int
	ThemeEpoch  uint64
}

// Animated reports whether full motion/animations are enabled for this frame.
func (fc FrameContext) Animated() bool {
	return fc.Motion == term.MotionAuto
}

// Color converts a semantic theme.Color into a gfx.Color, honoring Caps.NoColor.
func (fc FrameContext) Color(c theme.Color) gfx.Color {
	if !c.Set || fc.Caps.NoColor {
		return gfx.NoColor()
	}
	return gfx.RGB(c.R, c.G, c.B)
}

// Style constructs a gfx.Style from semantic foreground and background theme colors.
func (fc FrameContext) Style(fg, bg theme.Color) gfx.Style {
	return gfx.Style{
		Fg: fc.Color(fg),
		Bg: fc.Color(bg),
	}
}
