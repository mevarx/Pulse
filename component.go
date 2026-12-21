package pulse

import (
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

// Model is the root Elm/MVU application state machine driven by a Program.
type Model interface {
	Init() Cmd
	Update(msg Msg, ctx FrameContext) (Model, Cmd)
	View(ctx FrameContext) View
}

// View declaratively describes the rendered surfaces and terminal modes for a frame.
type View struct {
	Root           *gfx.Buffer
	Layers         []gfx.Layer
	AltScreen      bool
	MouseMode      term.MouseMode
	BracketedPaste bool
	CursorVisible  bool
	Background     theme.Color
	LiveClock      bool
}

// Component is a reusable sub-widget that updates on messages and renders into
// a caller-supplied (or SubView-clipped) cell buffer.
type Component interface {
	Update(msg Msg, ctx FrameContext) Cmd
	Render(ctx FrameContext, buf *gfx.Buffer)
}
