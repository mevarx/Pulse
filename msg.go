// Package pulse provides a clean-room MVU terminal UI runtime with composable
// overlays, deterministic focus routing, input grace absorption, data-driven
// keymaps, streaming command helpers, and diff-based cell rendering.
package pulse

import (
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

// Msg is any value dispatched through a Program's Update loop.
type Msg any

// KeyMsg wraps a decoded terminal key event.
type KeyMsg struct {
	term.KeyEvent
}

// MouseMsg wraps a decoded terminal mouse event.
type MouseMsg struct {
	term.MouseEvent
}

// PasteMsg wraps a bracketed paste payload.
type PasteMsg struct {
	term.PasteEvent
}

// ResizeMsg reports a change in terminal viewport dimensions.
type ResizeMsg struct {
	Width  int
	Height int
}

// FocusMsg reports terminal window focus gain or loss.
type FocusMsg struct {
	Focused bool
}

// TickMsg wraps a scheduled animation or live-status clock tick.
type TickMsg struct {
	clock.Tick
}

// QuitMsg instructs the running Program to exit cleanly.
type QuitMsg struct{}

// ThemeChangedMsg notifies models that the active Theme (and ThemeEpoch) changed.
type ThemeChangedMsg struct {
	Theme theme.Theme
}

// StreamMsg carries an item, error, or close notification from an async stream.
type StreamMsg[T any] struct {
	Value  T
	Err    error
	Closed bool
}

// Cmd performs an asynchronous or deferred effect and returns a Msg (or nil).
type Cmd func() Msg

type batchMsg []Cmd

type sequenceMsg []Cmd

// Batch combines multiple commands to be executed concurrently. Nil commands
// are ignored. If no non-nil commands remain, Batch returns nil.
func Batch(cmds ...Cmd) Cmd {
	var valid []Cmd
	for _, c := range cmds {
		if c != nil {
			valid = append(valid, c)
		}
	}
	switch len(valid) {
	case 0:
		return nil
	case 1:
		return valid[0]
	default:
		return func() Msg { return batchMsg(valid) }
	}
}

// Sequence combines multiple commands to be executed strictly in order. Nil
// commands are ignored. If no non-nil commands remain, Sequence returns nil.
func Sequence(cmds ...Cmd) Cmd {
	var valid []Cmd
	for _, c := range cmds {
		if c != nil {
			valid = append(valid, c)
		}
	}
	switch len(valid) {
	case 0:
		return nil
	case 1:
		return valid[0]
	default:
		return func() Msg { return sequenceMsg(valid) }
	}
}

// Quit returns a Cmd that emits QuitMsg to terminate the Program cleanly.
func Quit() Cmd {
	return func() Msg { return QuitMsg{} }
}
