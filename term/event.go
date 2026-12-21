package term

import (
	"strconv"
	"strings"
)

// Event is a typed terminal input or lifecycle event.
type Event interface {
	isTermEvent()
}

// Mod is a bitmask of keyboard/mouse modifier keys.
type Mod uint8

const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
)

// Has reports whether all bits in m are set.
func (mod Mod) Has(m Mod) bool {
	return mod&m == m
}

// Key identifies a logical keyboard key.
type Key uint16

const (
	KeyUnknown Key = iota
	KeyRune
	KeyEnter
	KeyTab
	KeyBackTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDn
	KeyInsert
	KeyDelete
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

// KeyEvent represents a decoded keyboard press.
type KeyEvent struct {
	Key  Key
	Rune rune
	Mod  Mod
}

func (KeyEvent) isTermEvent() {}

// String returns the canonical string representation of a KeyEvent, such as
// "ctrl+c", "alt+p", "shift+tab", "enter", "esc", "f1", "pgup", or "a".
func (k KeyEvent) String() string {
	mod := k.Mod
	if k.Key == KeyBackTab {
		mod |= ModShift
	}

	var b strings.Builder
	if mod.Has(ModCtrl) {
		b.WriteString("ctrl+")
	}
	if mod.Has(ModAlt) {
		b.WriteString("alt+")
	}
	if mod.Has(ModShift) {
		b.WriteString("shift+")
	}

	switch k.Key {
	case KeyRune:
		if k.Rune == ' ' {
			b.WriteString("space")
		} else if k.Rune != 0 {
			b.WriteRune(k.Rune)
		} else {
			b.WriteString("unknown")
		}
	case KeyEnter:
		b.WriteString("enter")
	case KeyTab, KeyBackTab:
		b.WriteString("tab")
	case KeyBackspace:
		b.WriteString("backspace")
	case KeyEscape:
		b.WriteString("esc")
	case KeyUp:
		b.WriteString("up")
	case KeyDown:
		b.WriteString("down")
	case KeyLeft:
		b.WriteString("left")
	case KeyRight:
		b.WriteString("right")
	case KeyHome:
		b.WriteString("home")
	case KeyEnd:
		b.WriteString("end")
	case KeyPgUp:
		b.WriteString("pgup")
	case KeyPgDn:
		b.WriteString("pgdn")
	case KeyInsert:
		b.WriteString("insert")
	case KeyDelete:
		b.WriteString("delete")
	case KeyF1, KeyF2, KeyF3, KeyF4, KeyF5, KeyF6,
		KeyF7, KeyF8, KeyF9, KeyF10, KeyF11, KeyF12:
		b.WriteByte('f')
		b.WriteString(strconv.Itoa(int(k.Key-KeyF1) + 1))
	default:
		b.WriteString("unknown")
	}

	return b.String()
}

// MouseButton identifies a mouse button or wheel direction.
type MouseButton uint8

const (
	MouseButtonNone MouseButton = iota
	MouseButtonLeft
	MouseButtonMiddle
	MouseButtonRight
	MouseButtonWheelUp
	MouseButtonWheelDown
	MouseButtonWheelLeft
	MouseButtonWheelRight
	MouseButtonBackward
	MouseButtonForward
)

// MouseAction describes the type of mouse event.
type MouseAction uint8

const (
	MouseActionPress MouseAction = iota
	MouseActionRelease
	MouseActionMove
	MouseActionDrag
	MouseActionWheel
)

// MouseEvent represents a decoded SGR mouse event with 0-based coordinates.
type MouseEvent struct {
	X      int
	Y      int
	Button MouseButton
	Action MouseAction
	Mod    Mod
}

func (MouseEvent) isTermEvent() {}

// PasteEvent represents text received inside a bracketed paste sequence.
type PasteEvent struct {
	Text string
}

func (PasteEvent) isTermEvent() {}

// ResizeEvent reports a terminal viewport dimension change in cells.
type ResizeEvent struct {
	Width  int
	Height int
}

func (ResizeEvent) isTermEvent() {}

// FocusEvent reports terminal window focus gain or loss.
type FocusEvent struct {
	Focused bool
}

func (FocusEvent) isTermEvent() {}
