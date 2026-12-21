package term

import (
	"reflect"
	"testing"
)

func decodeAll(input []byte) []Event {
	dec := NewInputDecoder()
	evs := dec.Feed(input)
	evs = append(evs, dec.Flush()...)
	return evs
}

func decodeByteByByte(input []byte) []Event {
	dec := NewInputDecoder()
	var evs []Event
	for i := range input {
		evs = append(evs, dec.Feed(input[i:i+1])...)
	}
	evs = append(evs, dec.Flush()...)
	return evs
}

func TestInputDecoderSequences(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  []Event
	}{
		{
			name:  "ascii runes",
			input: "hi!",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'h'},
				KeyEvent{Key: KeyRune, Rune: 'i'},
				KeyEvent{Key: KeyRune, Rune: '!'},
			},
		},
		{
			name:  "utf8 multibyte runes",
			input: "é日本語🚀",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'é'},
				KeyEvent{Key: KeyRune, Rune: '日'},
				KeyEvent{Key: KeyRune, Rune: '本'},
				KeyEvent{Key: KeyRune, Rune: '語'},
				KeyEvent{Key: KeyRune, Rune: '🚀'},
			},
		},
		{
			name:  "ctrl keys and control characters",
			input: "\x03\x01\x1a\x00\r\t\x7f\x08",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'c', Mod: ModCtrl},
				KeyEvent{Key: KeyRune, Rune: 'a', Mod: ModCtrl},
				KeyEvent{Key: KeyRune, Rune: 'z', Mod: ModCtrl},
				KeyEvent{Key: KeyRune, Rune: ' ', Mod: ModCtrl},
				KeyEvent{Key: KeyEnter},
				KeyEvent{Key: KeyTab},
				KeyEvent{Key: KeyBackspace},
				KeyEvent{Key: KeyBackspace},
			},
		},
		{
			name:  "lone escape on flush",
			input: "\x1b",
			want:  []Event{KeyEvent{Key: KeyEscape}},
		},
		{
			name:  "alt keys ascii and utf8",
			input: "\x1bp\x1b\x03\x1b\r\x1bλ",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'p', Mod: ModAlt},
				KeyEvent{Key: KeyRune, Rune: 'c', Mod: ModCtrl | ModAlt},
				KeyEvent{Key: KeyEnter, Mod: ModAlt},
				KeyEvent{Key: KeyRune, Rune: 'λ', Mod: ModAlt},
			},
		},
		{
			name:  "csi arrows home end",
			input: "\x1b[A\x1b[B\x1b[C\x1b[D\x1b[H\x1b[F",
			want: []Event{
				KeyEvent{Key: KeyUp},
				KeyEvent{Key: KeyDown},
				KeyEvent{Key: KeyRight},
				KeyEvent{Key: KeyLeft},
				KeyEvent{Key: KeyHome},
				KeyEvent{Key: KeyEnd},
			},
		},
		{
			name:  "csi modifiers xterm 1;mod style",
			input: "\x1b[1;2A\x1b[1;3C\x1b[1;5B\x1b[1;6D\x1b[1;8H",
			want: []Event{
				KeyEvent{Key: KeyUp, Mod: ModShift},
				KeyEvent{Key: KeyRight, Mod: ModAlt},
				KeyEvent{Key: KeyDown, Mod: ModCtrl},
				KeyEvent{Key: KeyLeft, Mod: ModCtrl | ModShift},
				KeyEvent{Key: KeyHome, Mod: ModCtrl | ModAlt | ModShift},
			},
		},
		{
			name:  "shift-tab CSI Z",
			input: "\x1b[Z\x1b[1;3Z",
			want: []Event{
				KeyEvent{Key: KeyBackTab},
				KeyEvent{Key: KeyBackTab, Mod: ModAlt},
			},
		},
		{
			name:  "csi tilde nav and F5-F12",
			input: "\x1b[2~\x1b[3~\x1b[5~\x1b[6~\x1b[15~\x1b[17~\x1b[18~\x1b[19~\x1b[20~\x1b[21~\x1b[23~\x1b[24~\x1b[5;5~",
			want: []Event{
				KeyEvent{Key: KeyInsert},
				KeyEvent{Key: KeyDelete},
				KeyEvent{Key: KeyPgUp},
				KeyEvent{Key: KeyPgDn},
				KeyEvent{Key: KeyF5},
				KeyEvent{Key: KeyF6},
				KeyEvent{Key: KeyF7},
				KeyEvent{Key: KeyF8},
				KeyEvent{Key: KeyF9},
				KeyEvent{Key: KeyF10},
				KeyEvent{Key: KeyF11},
				KeyEvent{Key: KeyF12},
				KeyEvent{Key: KeyPgUp, Mod: ModCtrl},
			},
		},
		{
			name:  "ss3 F1-F4 and app arrows",
			input: "\x1bOP\x1bOQ\x1bOR\x1bOS\x1bOA\x1bOB\x1bOC\x1bOD",
			want: []Event{
				KeyEvent{Key: KeyF1},
				KeyEvent{Key: KeyF2},
				KeyEvent{Key: KeyF3},
				KeyEvent{Key: KeyF4},
				KeyEvent{Key: KeyUp},
				KeyEvent{Key: KeyDown},
				KeyEvent{Key: KeyRight},
				KeyEvent{Key: KeyLeft},
			},
		},
		{
			name:  "sgr mouse click release drag move wheel modifiers",
			input: "\x1b[<0;10;20M\x1b[<0;10;20m\x1b[<32;11;20M\x1b[<35;12;21M\x1b[<64;5;6M\x1b[<65;5;6M\x1b[<22;1;1M",
			want: []Event{
				MouseEvent{X: 9, Y: 19, Button: MouseButtonLeft, Action: MouseActionPress},
				MouseEvent{X: 9, Y: 19, Button: MouseButtonLeft, Action: MouseActionRelease},
				MouseEvent{X: 10, Y: 19, Button: MouseButtonLeft, Action: MouseActionDrag},
				MouseEvent{X: 11, Y: 20, Button: MouseButtonNone, Action: MouseActionMove},
				MouseEvent{X: 4, Y: 5, Button: MouseButtonWheelUp, Action: MouseActionWheel},
				MouseEvent{X: 4, Y: 5, Button: MouseButtonWheelDown, Action: MouseActionWheel},
				MouseEvent{X: 0, Y: 0, Button: MouseButtonRight, Action: MouseActionPress, Mod: ModShift | ModCtrl},
			},
		},
		{
			name:  "focus in and out",
			input: "\x1b[I\x1b[O",
			want: []Event{
				FocusEvent{Focused: true},
				FocusEvent{Focused: false},
			},
		},
		{
			name:  "bracketed paste with newlines escapes and utf8",
			input: "a\x1b[200~hello\nworld\t\x1b[31m🚀\x1b[201~b",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'a'},
				PasteEvent{Text: "hello\nworld\t\x1b[31m🚀"},
				KeyEvent{Key: KeyRune, Rune: 'b'},
			},
		},
		{
			name:  "bracketed paste containing partial end marker",
			input: "\x1b[200~foo\x1b[201bar\x1b[201~",
			want: []Event{
				PasteEvent{Text: "foo\x1b[201bar"},
			},
		},
		{
			name:  "kitty keyboard press repeat ignore release",
			input: "\x1b[97;1:1u\x1b[97;1:2u\x1b[97;1:3u\x1b[99;5:1u\x1b[99;5:3u",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'a'},
				KeyEvent{Key: KeyRune, Rune: 'a'},
				KeyEvent{Key: KeyRune, Rune: 'c', Mod: ModCtrl},
			},
		},
		{
			name:  "kitty shifted codepoints and base layout",
			input: "\x1b[97:65;2u\x1b[47:63:47;2:1u\x1b[97:65;6u\x1b[97:65;2:3u",
			want: []Event{
				KeyEvent{Key: KeyRune, Rune: 'A'},
				KeyEvent{Key: KeyRune, Rune: '?'},
				KeyEvent{Key: KeyRune, Rune: 'A', Mod: ModCtrl | ModShift},
			},
		},
		{
			name:  "kitty functional PUA keys and modifier-only ignore",
			input: "\x1b[57344u\x1b[57345;5u\x1b[57346;2u\x1b[57347u\x1b[57348u\x1b[57349u\x1b[57350u\x1b[57351u\x1b[57352u\x1b[57353u\x1b[57354u\x1b[57355u\x1b[57356u\x1b[57357u\x1b[57364u\x1b[57375;3u\x1b[57441;2u\x1b[57442;5:3u",
			want: []Event{
				KeyEvent{Key: KeyEscape},
				KeyEvent{Key: KeyEnter, Mod: ModCtrl},
				KeyEvent{Key: KeyBackTab},
				KeyEvent{Key: KeyBackspace},
				KeyEvent{Key: KeyInsert},
				KeyEvent{Key: KeyDelete},
				KeyEvent{Key: KeyLeft},
				KeyEvent{Key: KeyRight},
				KeyEvent{Key: KeyUp},
				KeyEvent{Key: KeyDown},
				KeyEvent{Key: KeyPgUp},
				KeyEvent{Key: KeyPgDn},
				KeyEvent{Key: KeyHome},
				KeyEvent{Key: KeyEnd},
				KeyEvent{Key: KeyF1},
				KeyEvent{Key: KeyF12, Mod: ModAlt},
			},
		},
		{
			name:  "CSI 1;mod P/Q/R/S F1-F4 and release ignore",
			input: "\x1b[1;5P\x1b[1;2Q\x1b[1;3R\x1b[1;6S\x1b[1;5:3P\x1b[1;5:3A\x1b[5;1:3~",
			want: []Event{
				KeyEvent{Key: KeyF1, Mod: ModCtrl},
				KeyEvent{Key: KeyF2, Mod: ModShift},
				KeyEvent{Key: KeyF3, Mod: ModAlt},
				KeyEvent{Key: KeyF4, Mod: ModCtrl | ModShift},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			gotWhole := decodeAll([]byte(tc.input))
			if !reflect.DeepEqual(gotWhole, tc.want) {
				t.Fatalf("whole decode mismatch:\ngot:  %#v\nwant: %#v", gotWhole, tc.want)
			}

			gotSplit := decodeByteByByte([]byte(tc.input))
			if !reflect.DeepEqual(gotSplit, tc.want) {
				t.Fatalf("byte-by-byte decode mismatch:\ngot:  %#v\nwant: %#v", gotSplit, tc.want)
			}
		})
	}
}

func TestInputDecoderPartialReadsAndPending(t *testing.T) {
	t.Parallel()

	dec := NewInputDecoder()

	// Partial UTF-8 rune ("🚀" = F0 9F 9A 80)
	if evs := dec.Feed([]byte{0xF0, 0x9F}); len(evs) != 0 {
		t.Fatalf("expected 0 events for partial UTF-8, got %#v", evs)
	}
	if !dec.Pending() {
		t.Fatalf("expected Pending() == true for partial UTF-8")
	}
	evs := dec.Feed([]byte{0x9A, 0x80})
	want := []Event{KeyEvent{Key: KeyRune, Rune: '🚀'}}
	if !reflect.DeepEqual(evs, want) {
		t.Fatalf("got %#v, want %#v", evs, want)
	}
	if dec.Pending() {
		t.Fatalf("expected Pending() == false after completing UTF-8")
	}

	// Partial CSI across three chunks
	if evs := dec.Feed([]byte{0x1b}); len(evs) != 0 || !dec.Pending() {
		t.Fatalf("expected pending after ESC, got evs=%#v pending=%v", evs, dec.Pending())
	}
	if evs := dec.Feed([]byte("[1;5")); len(evs) != 0 || !dec.Pending() {
		t.Fatalf("expected pending during CSI, got evs=%#v pending=%v", evs, dec.Pending())
	}
	evs = dec.Feed([]byte("A"))
	want = []Event{KeyEvent{Key: KeyUp, Mod: ModCtrl}}
	if !reflect.DeepEqual(evs, want) {
		t.Fatalf("got %#v, want %#v", evs, want)
	}

	// Partial bracketed paste split mid-end-marker
	if evs := dec.Feed([]byte("\x1b[200~abc\x1b[20")); len(evs) != 0 || !dec.InPaste() {
		t.Fatalf("expected paste mode with 0 events, got evs=%#v inPaste=%v", evs, dec.InPaste())
	}
	evs = dec.Feed([]byte("1~"))
	want = []Event{PasteEvent{Text: "abc"}}
	if !reflect.DeepEqual(evs, want) || dec.InPaste() {
		t.Fatalf("got evs=%#v inPaste=%v, want %#v false", evs, dec.InPaste(), want)
	}
}

func FuzzDecodeInput(f *testing.F) {
	seeds := [][]byte{
		[]byte("hello world"),
		[]byte("\x1b"),
		[]byte("\x1b[A\x1b[1;5B\x1b[Z"),
		[]byte("\x1bOP\x1bOQ\x1bOR\x1bOS"),
		[]byte("\x1b[<0;10;20M\x1b[<64;1;1M\x1b[<0;10;20m"),
		[]byte("\x1b[200~pasted \x1b[201 text\x1b[201~"),
		[]byte("\x1b[200~unclosed paste"),
		[]byte("\x1b[1;2;3;4;5;6;7;8;9;10;11;12;13;14;15;16;17;18;19;20;21;22;23;24;25~"),
		[]byte{0xff, 0xfe, 0x1b, '[', 0x00, 0x80, 0xf0, 0x9f},
		[]byte("日本語🚀\x1bλ"),
		[]byte("\x1b[97:65:97;2:1u\x1b[57364;5:3u\x1b[1;5P"),
		[]byte("\x1b[:::::;:::::u"),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		// Whole-buffer decode must never panic or hang.
		d1 := NewInputDecoder()
		_ = d1.Feed(data)
		_ = d1.Flush()
		if d1.Pending() || d1.InPaste() {
			t.Fatalf("decoder not drained after Flush: pending=%v inPaste=%v", d1.Pending(), d1.InPaste())
		}

		// Arbitrary chunked decode must also never panic, hang, or leave leftover state.
		d2 := NewInputDecoder()
		for i := 0; i < len(data); {
			step := (int(data[i]) % 5) + 1
			end := i + step
			if end > len(data) {
				end = len(data)
			}
			_ = d2.Feed(data[i:end])
			i = end
		}
		_ = d2.Flush()
		if d2.Pending() || d2.InPaste() {
			t.Fatalf("chunked decoder not drained after Flush: pending=%v inPaste=%v", d2.Pending(), d2.InPaste())
		}
	})
}
