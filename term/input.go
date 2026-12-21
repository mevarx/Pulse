package term

import (
	"bytes"
	"unicode/utf8"
)

const (
	escByte         = 0x1b
	maxCSILen       = 64
	pasteStartSeq   = "\x1b[200~"
	pasteEndSeq     = "\x1b[201~"
	pasteEndSeqLen  = len(pasteEndSeq)
	maxPasteBufSize = 16 << 20 // 16 MiB defensive cap
)

var pasteEndBytes = []byte(pasteEndSeq)

// InputDecoder is a pure-Go streaming terminal input decoder.
// It handles arbitrarily split byte chunks across calls to Feed.
type InputDecoder struct {
	buf      []byte
	inPaste  bool
	pasteBuf []byte
}

// NewInputDecoder creates a fresh streaming InputDecoder.
func NewInputDecoder() *InputDecoder {
	return &InputDecoder{}
}

// Reset clears any buffered input and exits paste mode.
func (d *InputDecoder) Reset() {
	d.buf = d.buf[:0]
	d.inPaste = false
	d.pasteBuf = d.pasteBuf[:0]
}

// Pending reports whether the decoder has buffered bytes awaiting additional
// input (for example, a lone ESC that may be an escape keypress or the start
// of a sequence, or an incomplete escape sequence).
func (d *InputDecoder) Pending() bool {
	return len(d.buf) > 0 && !d.inPaste
}

// InPaste reports whether the decoder is currently collecting bracketed paste data.
func (d *InputDecoder) InPaste() bool {
	return d.inPaste
}

// Feed appends p to the decoder buffer and returns all completely decoded events.
// Incomplete trailing sequences remain buffered until subsequent Feed or Flush calls.
func (d *InputDecoder) Feed(p []byte) []Event {
	if len(p) > 0 {
		d.buf = append(d.buf, p...)
	}
	return d.decode(false)
}

// Flush forces decoding of any buffered ambiguous prefix (such as a lone ESC
// after an escape timeout or a truncated sequence at EOF).
func (d *InputDecoder) Flush() []Event {
	return d.decode(true)
}

func (d *InputDecoder) decode(flush bool) []Event {
	var events []Event

	for len(d.buf) > 0 {
		if d.inPaste {
			ev, progressed := d.consumePaste(flush)
			if ev != nil {
				events = append(events, ev)
			}
			if !progressed {
				break
			}
			continue
		}

		b := d.buf[0]
		if b == escByte {
			ev, consumed, wait := d.decodeEscape(flush)
			if wait {
				break
			}
			if consumed <= 0 {
				// Defensive guard against zero-progress loops.
				consumed = 1
			}
			d.consume(consumed)
			if ev != nil {
				events = append(events, ev)
			}
			continue
		}

		if b < 0x80 {
			ev := decodeASCII(b)
			d.consume(1)
			events = append(events, ev)
			continue
		}

		// Multi-byte UTF-8 sequence.
		if !utf8.FullRune(d.buf) && !flush {
			break
		}
		r, size := utf8.DecodeRune(d.buf)
		if size <= 0 {
			size = 1
		}
		d.consume(size)
		if r == utf8.RuneError && size == 1 {
			// Skip invalid lone UTF-8 lead/continuation byte cleanly.
			continue
		}
		events = append(events, KeyEvent{Key: KeyRune, Rune: r})
	}

	if flush && d.inPaste {
		d.appendPaste(d.buf)
		d.buf = d.buf[:0]
		text := string(d.pasteBuf)
		d.pasteBuf = d.pasteBuf[:0]
		d.inPaste = false
		events = append(events, PasteEvent{Text: text})
	}

	return events
}

func (d *InputDecoder) consume(n int) {
	if n >= len(d.buf) {
		d.buf = d.buf[:0]
		return
	}
	copy(d.buf, d.buf[n:])
	d.buf = d.buf[:len(d.buf)-n]
}

func (d *InputDecoder) consumePaste(flush bool) (Event, bool) {
	if idx := bytes.Index(d.buf, pasteEndBytes); idx >= 0 {
		d.appendPaste(d.buf[:idx])
		d.consume(idx + pasteEndSeqLen)
		text := string(d.pasteBuf)
		d.pasteBuf = d.pasteBuf[:0]
		d.inPaste = false
		return PasteEvent{Text: text}, true
	}

	// Keep a trailing suffix that might be a prefix of "\x1b[201~".
	keep := trailingPasteEndPrefixLen(d.buf)
	if flush {
		d.appendPaste(d.buf)
		d.buf = d.buf[:0]
		text := string(d.pasteBuf)
		d.pasteBuf = d.pasteBuf[:0]
		d.inPaste = false
		return PasteEvent{Text: text}, true
	}

	emit := len(d.buf) - keep
	if emit > 0 {
		d.appendPaste(d.buf[:emit])
		d.consume(emit)
	}
	return nil, false
}

func (d *InputDecoder) appendPaste(p []byte) {
	if len(p) == 0 || len(d.pasteBuf) >= maxPasteBufSize {
		return
	}
	rem := maxPasteBufSize - len(d.pasteBuf)
	if len(p) > rem {
		p = p[:rem]
	}
	d.pasteBuf = append(d.pasteBuf, p...)
}

func trailingPasteEndPrefixLen(b []byte) int {
	maxCheck := pasteEndSeqLen - 1
	if len(b) < maxCheck {
		maxCheck = len(b)
	}
	for n := maxCheck; n > 0; n-- {
		if bytes.Equal(b[len(b)-n:], pasteEndBytes[:n]) {
			return n
		}
	}
	return 0
}

func decodeASCII(b byte) KeyEvent {
	switch b {
	case 0x00:
		return KeyEvent{Key: KeyRune, Rune: ' ', Mod: ModCtrl}
	case 0x08, 0x7f:
		return KeyEvent{Key: KeyBackspace}
	case 0x09:
		return KeyEvent{Key: KeyTab}
	case 0x0d:
		return KeyEvent{Key: KeyEnter}
	case 0x1c:
		return KeyEvent{Key: KeyRune, Rune: '\\', Mod: ModCtrl}
	case 0x1d:
		return KeyEvent{Key: KeyRune, Rune: ']', Mod: ModCtrl}
	case 0x1e:
		return KeyEvent{Key: KeyRune, Rune: '^', Mod: ModCtrl}
	case 0x1f:
		return KeyEvent{Key: KeyRune, Rune: '_', Mod: ModCtrl}
	default:
		if b >= 0x01 && b <= 0x1a {
			return KeyEvent{Key: KeyRune, Rune: rune('a' + b - 1), Mod: ModCtrl}
		}
		return KeyEvent{Key: KeyRune, Rune: rune(b)}
	}
}

func (d *InputDecoder) decodeEscape(flush bool) (ev Event, consumed int, wait bool) {
	if len(d.buf) == 1 {
		if !flush {
			return nil, 0, true
		}
		return KeyEvent{Key: KeyEscape}, 1, false
	}

	next := d.buf[1]
	switch next {
	case '[':
		return d.decodeCSI(flush)
	case 'O':
		return d.decodeSS3(flush)
	case escByte:
		// Double ESC: emit the first ESC and leave the second to be parsed next.
		return KeyEvent{Key: KeyEscape}, 1, false
	}

	// Alt + ASCII or Alt + UTF-8 rune.
	if next < 0x80 {
		ke := decodeASCII(next)
		ke.Mod |= ModAlt
		return ke, 2, false
	}

	rest := d.buf[1:]
	if !utf8.FullRune(rest) && !flush {
		return nil, 0, true
	}
	r, size := utf8.DecodeRune(rest)
	if size <= 0 {
		size = 1
	}
	if r == utf8.RuneError && size == 1 {
		return KeyEvent{Key: KeyEscape}, 1, false
	}
	return KeyEvent{Key: KeyRune, Rune: r, Mod: ModAlt}, 1 + size, false
}

func (d *InputDecoder) decodeSS3(flush bool) (Event, int, bool) {
	if len(d.buf) < 3 {
		if !flush {
			return nil, 0, true
		}
		return KeyEvent{Key: KeyRune, Rune: 'O', Mod: ModAlt}, 2, false
	}

	switch d.buf[2] {
	case 'P':
		return KeyEvent{Key: KeyF1}, 3, false
	case 'Q':
		return KeyEvent{Key: KeyF2}, 3, false
	case 'R':
		return KeyEvent{Key: KeyF3}, 3, false
	case 'S':
		return KeyEvent{Key: KeyF4}, 3, false
	case 'A':
		return KeyEvent{Key: KeyUp}, 3, false
	case 'B':
		return KeyEvent{Key: KeyDown}, 3, false
	case 'C':
		return KeyEvent{Key: KeyRight}, 3, false
	case 'D':
		return KeyEvent{Key: KeyLeft}, 3, false
	case 'H':
		return KeyEvent{Key: KeyHome}, 3, false
	case 'F':
		return KeyEvent{Key: KeyEnd}, 3, false
	default:
		// Unrecognized SS3 final byte: drop cleanly.
		return nil, 3, false
	}
}

func (d *InputDecoder) decodeCSI(flush bool) (Event, int, bool) {
	// d.buf starts with "\x1b[".
	if len(d.buf) == 2 {
		if !flush {
			return nil, 0, true
		}
		return KeyEvent{Key: KeyRune, Rune: '[', Mod: ModAlt}, 2, false
	}

	// Scan ECMA-48 CSI parameter bytes (0x30..0x3f), intermediate bytes (0x20..0x2f),
	// and final byte (0x40..0x7e).
	limit := len(d.buf)
	if limit > maxCSILen {
		limit = maxCSILen
	}

	i := 2
	for i < limit && d.buf[i] >= 0x30 && d.buf[i] <= 0x3f {
		i++
	}
	paramEnd := i
	for i < limit && d.buf[i] >= 0x20 && d.buf[i] <= 0x2f {
		i++
	}
	if i >= len(d.buf) {
		if !flush && len(d.buf) < maxCSILen {
			return nil, 0, true
		}
		// Truncated CSI on flush: consume cleanly to guarantee progress.
		return nil, len(d.buf), false
	}
	if i >= maxCSILen {
		// Overlong CSI without a final byte: discard prefix cleanly.
		return nil, i, false
	}

	final := d.buf[i]
	if final < 0x40 || final > 0x7e {
		// Malformed byte inside CSI; emit alt+[ and re-sync after "\x1b[".
		return KeyEvent{Key: KeyRune, Rune: '[', Mod: ModAlt}, 2, false
	}

	params := d.buf[2:paramEnd]
	consumed := i + 1

	// Ignore sequences with intermediate bytes (e.g. CSI 2 SP q).
	if paramEnd != i {
		return nil, consumed, false
	}

	// Bracketed paste start/end.
	if final == '~' && paramEnd == i {
		if bytes.Equal(params, []byte("200")) {
			d.inPaste = true
			d.pasteBuf = d.pasteBuf[:0]
			return nil, consumed, false
		}
		if bytes.Equal(params, []byte("201")) {
			return nil, consumed, false
		}
	}

	// SGR mouse: CSI < b;x;y M  or  CSI < b;x;y m
	if len(params) > 0 && params[0] == '<' && (final == 'M' || final == 'm') {
		if ev, ok := parseSGRMouse(params[1:], final); ok {
			return ev, consumed, false
		}
		return nil, consumed, false
	}

	// Focus in/out.
	if len(params) == 0 && paramEnd == i {
		if final == 'I' {
			return FocusEvent{Focused: true}, consumed, false
		}
		if final == 'O' {
			return FocusEvent{Focused: false}, consumed, false
		}
	}

	// Parse numeric CSI parameters with optional colon subparameters
	// (e.g., Kitty keyboard protocol "97:65;2:1").
	cparams, ok := parseCSIParamsWithSubs(params)
	if !ok {
		return nil, consumed, false
	}

	// Kitty report-event-types: ignore key release events (:3) across CSI sequences
	// so terminals with Kitty keyboard protocol never double-trigger actions.
	if len(cparams) >= 2 && cparams[1].nsub >= 1 && cparams[1].subs[0] == 3 {
		return nil, consumed, false
	}

	// Shift-Tab (CSI Z or CSI 1;mod Z).
	if final == 'Z' {
		var mod Mod
		if len(cparams) >= 2 {
			mod = decodeXtermMod(cparams[1].val)
		}
		// KeyBackTab inherently represents Shift+Tab; avoid duplicating ModShift
		// unless additional modifiers are present.
		mod &^= ModShift
		return KeyEvent{Key: KeyBackTab, Mod: mod}, consumed, false
	}

	// Tilde keys: CSI code ~ or CSI code;mod[:event_type] ~
	if final == '~' {
		if len(cparams) == 0 {
			return nil, consumed, false
		}
		// xterm modifyOtherKeys: CSI 27;mod;codepoint ~
		if cparams[0].val == 27 && len(cparams) >= 3 {
			mod := decodeXtermMod(cparams[1].val)
			if ev, ok := kittyKeyFromCodepoint(cparams[2].val, 0, mod); ok {
				return ev, consumed, false
			}
			return nil, consumed, false
		}
		var mod Mod
		if len(cparams) >= 2 {
			mod = decodeXtermMod(cparams[1].val)
		}
		if k, ok := tildeKey(cparams[0].val); ok {
			return KeyEvent{Key: k, Mod: mod}, consumed, false
		}
		return nil, consumed, false
	}

	// CSI u (Kitty / fixterms): CSI codepoint[:shifted][:base] ; modifiers[:event_type] u
	if final == 'u' {
		if len(cparams) == 0 {
			return nil, consumed, false
		}
		var shifted int
		if cparams[0].nsub >= 1 {
			shifted = cparams[0].subs[0]
		}
		var mod Mod
		if len(cparams) >= 2 {
			mod = decodeXtermMod(cparams[1].val)
		}
		if ev, ok := kittyKeyFromCodepoint(cparams[0].val, shifted, mod); ok {
			return ev, consumed, false
		}
		return nil, consumed, false
	}

	// Standard letter finals: CSI A or CSI 1;mod[:event_type] A (including F1-F4 P/Q/R/S)
	if k, ok := csiFinalKey(final); ok {
		var mod Mod
		if len(cparams) >= 2 {
			mod = decodeXtermMod(cparams[1].val)
		}
		return KeyEvent{Key: k, Mod: mod}, consumed, false
	}

	return nil, consumed, false
}

func csiFinalKey(final byte) (Key, bool) {
	switch final {
	case 'A':
		return KeyUp, true
	case 'B':
		return KeyDown, true
	case 'C':
		return KeyRight, true
	case 'D':
		return KeyLeft, true
	case 'H':
		return KeyHome, true
	case 'F':
		return KeyEnd, true
	case 'P':
		return KeyF1, true
	case 'Q':
		return KeyF2, true
	case 'R':
		return KeyF3, true
	case 'S':
		return KeyF4, true
	default:
		return KeyUnknown, false
	}
}

func tildeKey(code int) (Key, bool) {
	switch code {
	case 1, 7:
		return KeyHome, true
	case 2:
		return KeyInsert, true
	case 3:
		return KeyDelete, true
	case 4, 8:
		return KeyEnd, true
	case 5:
		return KeyPgUp, true
	case 6:
		return KeyPgDn, true
	case 11:
		return KeyF1, true
	case 12:
		return KeyF2, true
	case 13:
		return KeyF3, true
	case 14:
		return KeyF4, true
	case 15:
		return KeyF5, true
	case 17:
		return KeyF6, true
	case 18:
		return KeyF7, true
	case 19:
		return KeyF8, true
	case 20:
		return KeyF9, true
	case 21:
		return KeyF10, true
	case 23:
		return KeyF11, true
	case 24:
		return KeyF12, true
	default:
		return KeyUnknown, false
	}
}

func kittyKeyFromCodepoint(cp, shifted int, mod Mod) (KeyEvent, bool) {
	switch cp {
	case 9, 57346:
		if mod.Has(ModShift) {
			return KeyEvent{Key: KeyBackTab, Mod: mod &^ ModShift}, true
		}
		return KeyEvent{Key: KeyTab, Mod: mod}, true
	case 13, 57345, 57414:
		return KeyEvent{Key: KeyEnter, Mod: mod}, true
	case 27, 57344:
		return KeyEvent{Key: KeyEscape, Mod: mod}, true
	case 8, 127, 57347:
		return KeyEvent{Key: KeyBackspace, Mod: mod}, true
	case 57348, 57425:
		return KeyEvent{Key: KeyInsert, Mod: mod}, true
	case 57349, 57426:
		return KeyEvent{Key: KeyDelete, Mod: mod}, true
	case 57350, 57417:
		return KeyEvent{Key: KeyLeft, Mod: mod}, true
	case 57351, 57418:
		return KeyEvent{Key: KeyRight, Mod: mod}, true
	case 57352, 57419:
		return KeyEvent{Key: KeyUp, Mod: mod}, true
	case 57353, 57420:
		return KeyEvent{Key: KeyDown, Mod: mod}, true
	case 57354, 57421:
		return KeyEvent{Key: KeyPgUp, Mod: mod}, true
	case 57355, 57422:
		return KeyEvent{Key: KeyPgDn, Mod: mod}, true
	case 57356, 57423:
		return KeyEvent{Key: KeyHome, Mod: mod}, true
	case 57357, 57424:
		return KeyEvent{Key: KeyEnd, Mod: mod}, true
	case 57409:
		return KeyEvent{Key: KeyRune, Rune: '.', Mod: mod}, true
	case 57410:
		return KeyEvent{Key: KeyRune, Rune: '/', Mod: mod}, true
	case 57411:
		return KeyEvent{Key: KeyRune, Rune: '*', Mod: mod}, true
	case 57412:
		return KeyEvent{Key: KeyRune, Rune: '-', Mod: mod}, true
	case 57413:
		return KeyEvent{Key: KeyRune, Rune: '+', Mod: mod}, true
	case 57415:
		return KeyEvent{Key: KeyRune, Rune: '=', Mod: mod}, true
	}

	// Kitty functional F1..F12 (57364..57375).
	if cp >= 57364 && cp <= 57375 {
		return KeyEvent{Key: KeyF1 + Key(cp-57364), Mod: mod}, true
	}
	// Kitty keypad digits KP_0..KP_9 (57399..57408).
	if cp >= 57399 && cp <= 57408 {
		return KeyEvent{Key: KeyRune, Rune: rune('0' + (cp - 57399)), Mod: mod}, true
	}
	// Ignore unmapped Kitty PUA functional/modifier-only keys (57344..57454).
	if cp >= 57344 && cp <= 57454 {
		return KeyEvent{}, false
	}

	// Use Kitty shifted codepoint when Shift is active.
	if mod.Has(ModShift) && shifted > 0 && shifted <= utf8.MaxRune && utf8.ValidRune(rune(shifted)) {
		outMod := mod
		if !mod.Has(ModCtrl) && !mod.Has(ModAlt) {
			outMod &^= ModShift
		}
		return KeyEvent{Key: KeyRune, Rune: rune(shifted), Mod: outMod}, true
	}

	if cp > 0 && cp <= utf8.MaxRune && utf8.ValidRune(rune(cp)) {
		return KeyEvent{Key: KeyRune, Rune: rune(cp), Mod: mod}, true
	}
	return KeyEvent{}, false
}

type csiParam struct {
	val  int
	subs [3]int
	nsub int
}

func parseCSIParamsWithSubs(p []byte) ([]csiParam, bool) {
	if len(p) == 0 {
		return nil, true
	}
	var out [4]csiParam
	count := 0
	var cur csiParam
	subIdx := -1 // -1 means parsing main val; >= 0 means parsing subs[subIdx]
	val := 0
	hasAny := false

	commitVal := func() {
		if subIdx < 0 {
			cur.val = val
		} else if subIdx < len(cur.subs) {
			cur.subs[subIdx] = val
			cur.nsub = subIdx + 1
		}
		val = 0
	}

	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c >= '0' && c <= '9':
			if val < 1<<20 {
				val = val*10 + int(c-'0')
			}
			hasAny = true
		case c == ':':
			commitVal()
			subIdx++
			hasAny = true
		case c == ';':
			commitVal()
			if count < len(out) {
				out[count] = cur
				count++
			}
			cur = csiParam{}
			subIdx = -1
			hasAny = true
		default:
			return nil, false
		}
	}
	if hasAny {
		commitVal()
		if count < len(out) {
			out[count] = cur
			count++
		}
	}
	return out[:count], true
}

func decodeXtermMod(m int) Mod {
	if m <= 1 {
		return 0
	}
	bits := m - 1
	var mod Mod
	if bits&1 != 0 {
		mod |= ModShift
	}
	if bits&2 != 0 {
		mod |= ModAlt
	}
	if bits&4 != 0 {
		mod |= ModCtrl
	}
	return mod
}

func parseCSIParams(p []byte) ([]int, bool) {
	if len(p) == 0 {
		return nil, true
	}
	var out [4]int
	count := 0
	val := 0
	hasDigit := false

	for i := 0; i < len(p); i++ {
		c := p[i]
		if c >= '0' && c <= '9' {
			if val < 1<<20 {
				val = val*10 + int(c-'0')
			}
			hasDigit = true
			continue
		}
		if c == ';' {
			if count < len(out) {
				out[count] = val
				count++
			}
			val = 0
			hasDigit = false
			continue
		}
		return nil, false
	}
	if hasDigit || count > 0 {
		if count < len(out) {
			out[count] = val
			count++
		}
	}
	return out[:count], true
}

func parseSGRMouse(params []byte, final byte) (MouseEvent, bool) {
	nums, ok := parseCSIParams(params)
	if !ok || len(nums) != 3 {
		return MouseEvent{}, false
	}

	b, x, y := nums[0], nums[1], nums[2]
	if x > 0 {
		x--
	} else {
		x = 0
	}
	if y > 0 {
		y--
	} else {
		y = 0
	}

	var mod Mod
	if b&4 != 0 {
		mod |= ModShift
	}
	if b&8 != 0 {
		mod |= ModAlt
	}
	if b&16 != 0 {
		mod |= ModCtrl
	}

	motion := b&32 != 0
	wheel := b&64 != 0
	extra := b&128 != 0
	code := b & 3

	var btn MouseButton
	var action MouseAction

	switch {
	case wheel:
		switch code {
		case 0:
			btn = MouseButtonWheelUp
		case 1:
			btn = MouseButtonWheelDown
		case 2:
			btn = MouseButtonWheelLeft
		case 3:
			btn = MouseButtonWheelRight
		}
		action = MouseActionWheel
	case extra:
		switch code {
		case 0:
			btn = MouseButtonBackward
		case 1:
			btn = MouseButtonForward
		default:
			btn = MouseButtonNone
		}
		switch {
		case final == 'm':
			action = MouseActionRelease
		case motion:
			action = MouseActionDrag
		default:
			action = MouseActionPress
		}
	default:
		switch code {
		case 0:
			btn = MouseButtonLeft
		case 1:
			btn = MouseButtonMiddle
		case 2:
			btn = MouseButtonRight
		default:
			btn = MouseButtonNone
		}
		switch {
		case final == 'm':
			action = MouseActionRelease
		case motion && code == 3:
			action = MouseActionMove
		case motion:
			action = MouseActionDrag
		default:
			action = MouseActionPress
		}
	}

	return MouseEvent{
		X:      x,
		Y:      y,
		Button: btn,
		Action: action,
		Mod:    mod,
	}, true
}
