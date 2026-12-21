package uv

import (
	"context"
	"sync"
	"unicode/utf8"

	ultraviolet "github.com/charmbracelet/ultraviolet"
	"github.com/mevarx/Pulse/term"
)

// Compile-time check that UVBackend implements term.Backend.
var _ term.Backend = (*UVBackend)(nil)

// Option configures a UVBackend.
type Option func(*UVBackend)

// WithConsole supplies a custom ultraviolet.Console (for example, a PTY or
// test console). Ignored if WithTerminal is also provided.
func WithConsole(con ultraviolet.Console) Option {
	return func(b *UVBackend) {
		b.con = con
	}
}

// WithUVOptions supplies custom ultraviolet.Options when constructing the
// underlying Terminal. Ignored if WithTerminal is also provided.
func WithUVOptions(opts *ultraviolet.Options) Option {
	return func(b *UVBackend) {
		b.uvOpts = opts
	}
}

// WithTerminal wraps an existing ultraviolet.Terminal directly.
func WithTerminal(t *ultraviolet.Terminal) Option {
	return func(b *UVBackend) {
		b.term = t
	}
}

// WithCaps overrides automatic environment-based capability detection.
func WithCaps(c term.Caps) Option {
	return func(b *UVBackend) {
		b.capsOverride = &c
	}
}

// UVBackend implements term.Backend on top of github.com/charmbracelet/ultraviolet.
// It keeps Ultraviolet isolated in its own sub-module while exposing Pulse's
// standard Backend interface and typed Event stream.
type UVBackend struct {
	con          ultraviolet.Console
	uvOpts       *ultraviolet.Options
	term         *ultraviolet.Terminal
	caps         term.Caps
	capsOverride *term.Caps

	mu             sync.Mutex
	writeMu        sync.Mutex
	entered        bool
	altScreen      bool
	mouseMode      term.MouseMode
	bracketedPaste bool
	cursorVisible  bool
	done           chan struct{}
	pending        []term.Event
}

// New constructs a UVBackend using ultraviolet.DefaultConsole unless overridden
// via Option.
func New(opts ...Option) *UVBackend {
	b := &UVBackend{
		cursorVisible: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}

	if b.term == nil {
		if b.con == nil {
			b.con = ultraviolet.DefaultConsole()
		}
		b.term = ultraviolet.NewTerminal(b.con, b.uvOpts)
	}

	if b.capsOverride != nil {
		b.caps = *b.capsOverride
	} else if b.con != nil {
		_, _, err := b.con.GetSize()
		b.caps = term.DetectCapsFromEnv(err == nil, b.con.LookupEnv)
	} else {
		_, _, err := b.term.GetSize()
		b.caps = term.DetectCaps(err == nil)
	}

	return b
}

// Terminal returns the underlying ultraviolet.Terminal.
func (b *UVBackend) Terminal() *ultraviolet.Terminal {
	return b.term
}

// Caps returns the backend's terminal capabilities.
func (b *UVBackend) Caps() term.Caps {
	return b.caps
}

// Enter starts the underlying Ultraviolet terminal in raw mode.
// Calling Enter when already entered is a no-op.
func (b *UVBackend) Enter() error {
	b.mu.Lock()
	if b.entered {
		b.mu.Unlock()
		return nil
	}
	if err := b.term.Start(); err != nil {
		b.mu.Unlock()
		return err
	}
	b.done = make(chan struct{})
	b.pending = b.pending[:0]
	b.entered = true
	b.mu.Unlock()
	return nil
}

// Exit idempotently stops the Ultraviolet terminal, restores terminal modes,
// and unblocks any in-flight ReadEvent calls with term.ErrClosed.
func (b *UVBackend) Exit() error {
	b.mu.Lock()
	if !b.entered {
		b.mu.Unlock()
		return nil
	}
	b.entered = false
	b.altScreen = false
	b.mouseMode = term.MouseOff
	b.bracketedPaste = false
	b.cursorVisible = true
	b.pending = b.pending[:0]

	done := b.done
	b.done = nil
	b.mu.Unlock()

	if done != nil {
		close(done)
	}
	return b.term.Stop()
}

// Size returns the current terminal width and height in cells.
func (b *UVBackend) Size() (int, int, error) {
	return b.term.GetSize()
}

// Write writes raw bytes directly to the terminal output stream.
func (b *UVBackend) Write(p []byte) (int, error) {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return b.term.Write(p)
}

// SetAltScreen enables or disables the alternate screen buffer.
func (b *UVBackend) SetAltScreen(on bool) error {
	b.mu.Lock()
	if b.altScreen == on {
		b.mu.Unlock()
		return nil
	}
	b.altScreen = on
	b.mu.Unlock()

	scr := b.term.Screen()
	if on {
		scr.EnterAltScreen()
	} else {
		scr.ExitAltScreen()
	}
	return scr.Flush()
}

// SetMouseMode configures SGR mouse reporting on the terminal.
func (b *UVBackend) SetMouseMode(mode term.MouseMode) error {
	b.mu.Lock()
	if b.mouseMode == mode {
		b.mu.Unlock()
		return nil
	}
	b.mouseMode = mode
	b.mu.Unlock()

	scr := b.term.Screen()
	var uvMode ultraviolet.MouseMode
	switch mode {
	case term.MouseClick:
		uvMode = ultraviolet.MouseModeClick
	case term.MouseDrag:
		uvMode = ultraviolet.MouseModeDrag
	case term.MouseAll:
		uvMode = ultraviolet.MouseModeMotion
	default:
		uvMode = ultraviolet.MouseModeNone
	}
	if uvMode != ultraviolet.MouseModeNone {
		scr.SetMouseEncoding(ultraviolet.MouseEncodingSGR)
	}
	scr.SetMouseMode(uvMode)
	return scr.Flush()
}

// SetBracketedPaste enables or disables bracketed paste mode.
func (b *UVBackend) SetBracketedPaste(on bool) error {
	b.mu.Lock()
	if b.bracketedPaste == on {
		b.mu.Unlock()
		return nil
	}
	b.bracketedPaste = on
	b.mu.Unlock()

	scr := b.term.Screen()
	if on {
		scr.EnableBracketedPaste()
	} else {
		scr.DisableBracketedPaste()
	}
	return scr.Flush()
}

// SetCursorVisible shows or hides the terminal cursor.
func (b *UVBackend) SetCursorVisible(visible bool) error {
	b.mu.Lock()
	if b.cursorVisible == visible {
		b.mu.Unlock()
		return nil
	}
	b.cursorVisible = visible
	b.mu.Unlock()

	scr := b.term.Screen()
	if visible {
		scr.ShowCursor()
	} else {
		scr.HideCursor()
	}
	return scr.Flush()
}

// ReadEvent blocks until the next translatable Ultraviolet event arrives,
// ctx is canceled, or Exit is called.
func (b *UVBackend) ReadEvent(ctx context.Context) (term.Event, error) {
	for {
		b.mu.Lock()
		if len(b.pending) > 0 {
			ev := b.pending[0]
			copy(b.pending, b.pending[1:])
			b.pending[len(b.pending)-1] = nil
			b.pending = b.pending[:len(b.pending)-1]
			b.mu.Unlock()
			return ev, nil
		}
		if !b.entered || b.done == nil {
			b.mu.Unlock()
			return nil, term.ErrClosed
		}
		done := b.done
		b.mu.Unlock()

		// Honor an already-canceled context before selecting on events.
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
			return nil, term.ErrClosed
		case uvEv, ok := <-b.term.Events():
			if !ok {
				return nil, term.ErrClosed
			}
			evs := TranslateEvents(uvEv)
			if len(evs) == 0 {
				continue
			}
			if len(evs) > 1 {
				b.mu.Lock()
				b.pending = append(b.pending, evs[1:]...)
				b.mu.Unlock()
			}
			return evs[0], nil
		}
	}
}

// TranslateEvent converts a single Ultraviolet event into a Pulse term.Event.
// It returns (nil, false) for events that have no direct Pulse equivalent
// (such as key releases, terminal query responses, or paste boundary markers).
func TranslateEvent(ev ultraviolet.Event) (term.Event, bool) {
	evs := TranslateEvents(ev)
	if len(evs) == 0 {
		return nil, false
	}
	return evs[0], true
}

// TranslateEvents converts an Ultraviolet event (including MultiEvent or
// multi-rune text key presses) into zero or more Pulse term.Events.
func TranslateEvents(ev ultraviolet.Event) []term.Event {
	switch e := ev.(type) {
	case ultraviolet.KeyPressEvent:
		return translateKeyPress(ultraviolet.Key(e))
	case ultraviolet.MouseClickEvent:
		return []term.Event{translateMouse(ultraviolet.Mouse(e), term.MouseActionPress)}
	case ultraviolet.MouseReleaseEvent:
		return []term.Event{translateMouse(ultraviolet.Mouse(e), term.MouseActionRelease)}
	case ultraviolet.MouseWheelEvent:
		return []term.Event{translateMouse(ultraviolet.Mouse(e), term.MouseActionWheel)}
	case ultraviolet.MouseMotionEvent:
		m := ultraviolet.Mouse(e)
		action := term.MouseActionMove
		if m.Button != ultraviolet.MouseNone {
			action = term.MouseActionDrag
		}
		return []term.Event{translateMouse(m, action)}
	case ultraviolet.PasteEvent:
		return []term.Event{term.PasteEvent{Text: e.Content}}
	case ultraviolet.WindowSizeEvent:
		return []term.Event{term.ResizeEvent{Width: e.Width, Height: e.Height}}
	case ultraviolet.FocusEvent:
		return []term.Event{term.FocusEvent{Focused: true}}
	case ultraviolet.BlurEvent:
		return []term.Event{term.FocusEvent{Focused: false}}
	case ultraviolet.MultiEvent:
		var out []term.Event
		for _, sub := range e {
			out = append(out, TranslateEvents(sub)...)
		}
		return out
	default:
		return nil
	}
}

func translateMod(m ultraviolet.KeyMod) term.Mod {
	var out term.Mod
	if m.Contains(ultraviolet.ModShift) {
		out |= term.ModShift
	}
	if m.Contains(ultraviolet.ModAlt) {
		out |= term.ModAlt
	}
	if m.Contains(ultraviolet.ModCtrl) {
		out |= term.ModCtrl
	}
	return out
}

func translateKeyPress(k ultraviolet.Key) []term.Event {
	mod := translateMod(k.Mod)

	switch k.Code {
	case ultraviolet.KeyEnter, ultraviolet.KeyKpEnter:
		return []term.Event{term.KeyEvent{Key: term.KeyEnter, Mod: mod}}
	case ultraviolet.KeyTab:
		if mod.Has(term.ModShift) {
			return []term.Event{term.KeyEvent{Key: term.KeyBackTab, Mod: mod}}
		}
		return []term.Event{term.KeyEvent{Key: term.KeyTab, Mod: mod}}
	case ultraviolet.KeyBackspace:
		return []term.Event{term.KeyEvent{Key: term.KeyBackspace, Mod: mod}}
	case ultraviolet.KeyEscape:
		return []term.Event{term.KeyEvent{Key: term.KeyEscape, Mod: mod}}
	case ultraviolet.KeyUp, ultraviolet.KeyKpUp:
		return []term.Event{term.KeyEvent{Key: term.KeyUp, Mod: mod}}
	case ultraviolet.KeyDown, ultraviolet.KeyKpDown:
		return []term.Event{term.KeyEvent{Key: term.KeyDown, Mod: mod}}
	case ultraviolet.KeyLeft, ultraviolet.KeyKpLeft:
		return []term.Event{term.KeyEvent{Key: term.KeyLeft, Mod: mod}}
	case ultraviolet.KeyRight, ultraviolet.KeyKpRight:
		return []term.Event{term.KeyEvent{Key: term.KeyRight, Mod: mod}}
	case ultraviolet.KeyHome, ultraviolet.KeyKpHome:
		return []term.Event{term.KeyEvent{Key: term.KeyHome, Mod: mod}}
	case ultraviolet.KeyEnd, ultraviolet.KeyKpEnd:
		return []term.Event{term.KeyEvent{Key: term.KeyEnd, Mod: mod}}
	case ultraviolet.KeyPgUp, ultraviolet.KeyKpPgUp:
		return []term.Event{term.KeyEvent{Key: term.KeyPgUp, Mod: mod}}
	case ultraviolet.KeyPgDown, ultraviolet.KeyKpPgDown:
		return []term.Event{term.KeyEvent{Key: term.KeyPgDn, Mod: mod}}
	case ultraviolet.KeyInsert, ultraviolet.KeyKpInsert:
		return []term.Event{term.KeyEvent{Key: term.KeyInsert, Mod: mod}}
	case ultraviolet.KeyDelete, ultraviolet.KeyKpDelete:
		return []term.Event{term.KeyEvent{Key: term.KeyDelete, Mod: mod}}
	case ultraviolet.KeyF1:
		return []term.Event{term.KeyEvent{Key: term.KeyF1, Mod: mod}}
	case ultraviolet.KeyF2:
		return []term.Event{term.KeyEvent{Key: term.KeyF2, Mod: mod}}
	case ultraviolet.KeyF3:
		return []term.Event{term.KeyEvent{Key: term.KeyF3, Mod: mod}}
	case ultraviolet.KeyF4:
		return []term.Event{term.KeyEvent{Key: term.KeyF4, Mod: mod}}
	case ultraviolet.KeyF5:
		return []term.Event{term.KeyEvent{Key: term.KeyF5, Mod: mod}}
	case ultraviolet.KeyF6:
		return []term.Event{term.KeyEvent{Key: term.KeyF6, Mod: mod}}
	case ultraviolet.KeyF7:
		return []term.Event{term.KeyEvent{Key: term.KeyF7, Mod: mod}}
	case ultraviolet.KeyF8:
		return []term.Event{term.KeyEvent{Key: term.KeyF8, Mod: mod}}
	case ultraviolet.KeyF9:
		return []term.Event{term.KeyEvent{Key: term.KeyF9, Mod: mod}}
	case ultraviolet.KeyF10:
		return []term.Event{term.KeyEvent{Key: term.KeyF10, Mod: mod}}
	case ultraviolet.KeyF11:
		return []term.Event{term.KeyEvent{Key: term.KeyF11, Mod: mod}}
	case ultraviolet.KeyF12:
		return []term.Event{term.KeyEvent{Key: term.KeyF12, Mod: mod}}
	}

	// Printable text events (including multi-rune IME/grapheme input).
	if k.Text != "" {
		// Match term.InputDecoder convention: a shifted printable character like 'A'
		// or '!' without Ctrl/Alt carries the shifted rune without ModShift.
		textMod := mod
		if textMod == term.ModShift && utf8.RuneCountInString(k.Text) == 1 {
			textMod = 0
		}
		var out []term.Event
		for _, r := range k.Text {
			out = append(out, term.KeyEvent{Key: term.KeyRune, Rune: r, Mod: textMod})
		}
		return out
	}

	// Non-text rune key with modifiers (e.g., ctrl+c, alt+p, ctrl+space).
	if k.Code > 0 && k.Code < ultraviolet.KeyExtended {
		return []term.Event{term.KeyEvent{Key: term.KeyRune, Rune: k.Code, Mod: mod}}
	}

	return nil
}

func translateMouse(m ultraviolet.Mouse, action term.MouseAction) term.MouseEvent {
	return term.MouseEvent{
		X:      m.X,
		Y:      m.Y,
		Button: translateMouseButton(m.Button),
		Action: action,
		Mod:    translateMod(m.Mod),
	}
}

func translateMouseButton(b ultraviolet.MouseButton) term.MouseButton {
	switch b {
	case ultraviolet.MouseLeft:
		return term.MouseButtonLeft
	case ultraviolet.MouseMiddle:
		return term.MouseButtonMiddle
	case ultraviolet.MouseRight:
		return term.MouseButtonRight
	case ultraviolet.MouseWheelUp:
		return term.MouseButtonWheelUp
	case ultraviolet.MouseWheelDown:
		return term.MouseButtonWheelDown
	case ultraviolet.MouseWheelLeft:
		return term.MouseButtonWheelLeft
	case ultraviolet.MouseWheelRight:
		return term.MouseButtonWheelRight
	case ultraviolet.MouseBackward:
		return term.MouseButtonBackward
	case ultraviolet.MouseForward:
		return term.MouseButtonForward
	default:
		return term.MouseButtonNone
	}
}
