package term

import "testing"

func TestKeyEventString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ev   KeyEvent
		want string
	}{
		{KeyEvent{Key: KeyRune, Rune: 'a'}, "a"},
		{KeyEvent{Key: KeyRune, Rune: 'A'}, "A"},
		{KeyEvent{Key: KeyRune, Rune: ' '}, "space"},
		{KeyEvent{Key: KeyRune, Rune: ' ', Mod: ModCtrl}, "ctrl+space"},
		{KeyEvent{Key: KeyRune, Rune: 'c', Mod: ModCtrl}, "ctrl+c"},
		{KeyEvent{Key: KeyRune, Rune: 'p', Mod: ModAlt}, "alt+p"},
		{KeyEvent{Key: KeyRune, Rune: 'x', Mod: ModCtrl | ModAlt | ModShift}, "ctrl+alt+shift+x"},
		{KeyEvent{Key: KeyRune, Rune: 'λ'}, "λ"},
		{KeyEvent{Key: KeyEnter}, "enter"},
		{KeyEvent{Key: KeyEnter, Mod: ModShift}, "shift+enter"},
		{KeyEvent{Key: KeyTab}, "tab"},
		{KeyEvent{Key: KeyTab, Mod: ModShift}, "shift+tab"},
		{KeyEvent{Key: KeyBackTab}, "shift+tab"},
		{KeyEvent{Key: KeyBackTab, Mod: ModShift}, "shift+tab"},
		{KeyEvent{Key: KeyBackTab, Mod: ModAlt}, "alt+shift+tab"},
		{KeyEvent{Key: KeyBackspace}, "backspace"},
		{KeyEvent{Key: KeyEscape}, "esc"},
		{KeyEvent{Key: KeyUp}, "up"},
		{KeyEvent{Key: KeyDown, Mod: ModCtrl}, "ctrl+down"},
		{KeyEvent{Key: KeyLeft, Mod: ModAlt}, "alt+left"},
		{KeyEvent{Key: KeyRight, Mod: ModShift}, "shift+right"},
		{KeyEvent{Key: KeyHome}, "home"},
		{KeyEvent{Key: KeyEnd}, "end"},
		{KeyEvent{Key: KeyPgUp}, "pgup"},
		{KeyEvent{Key: KeyPgDn}, "pgdn"},
		{KeyEvent{Key: KeyInsert}, "insert"},
		{KeyEvent{Key: KeyDelete}, "delete"},
		{KeyEvent{Key: KeyF1}, "f1"},
		{KeyEvent{Key: KeyF4, Mod: ModAlt}, "alt+f4"},
		{KeyEvent{Key: KeyF12, Mod: ModCtrl | ModShift}, "ctrl+shift+f12"},
		{KeyEvent{Key: KeyUnknown}, "unknown"},
	}

	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			if got := tc.ev.String(); got != tc.want {
				t.Fatalf("(%+v).String() = %q, want %q", tc.ev, got, tc.want)
			}
		})
	}
}

func TestEventInterfaceTypes(t *testing.T) {
	t.Parallel()

	events := []Event{
		KeyEvent{Key: KeyEnter},
		MouseEvent{X: 1, Y: 2, Button: MouseButtonLeft, Action: MouseActionPress},
		PasteEvent{Text: "hello"},
		ResizeEvent{Width: 80, Height: 24},
		FocusEvent{Focused: true},
	}
	if len(events) != 5 {
		t.Fatalf("unexpected events slice length: %d", len(events))
	}
}
