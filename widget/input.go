package widget

import (
	"strings"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// TextInput is a single-line UTF-8 text input with cursor navigation, bracketed
// paste support, placeholder rendering, and prompt history recall.
type TextInput struct {
	Prompt      string
	Placeholder string

	runes   []rune
	cursor  int
	focused bool

	history []string
	histIdx int
	draft   string
}

var _ pulse.Component = (*TextInput)(nil)

// NewTextInput constructs an unfocused, empty TextInput.
func NewTextInput() *TextInput {
	return &TextInput{
		Prompt:  "> ",
		histIdx: -1,
	}
}

// Focus enables keyboard and paste handling on the input.
func (ti *TextInput) Focus() { ti.focused = true }

// Blur disables keyboard and paste handling on the input.
func (ti *TextInput) Blur() { ti.focused = false }

// Focused reports whether the input currently holds focus.
func (ti *TextInput) Focused() bool { return ti.focused }

// Value returns the current input text.
func (ti *TextInput) Value() string {
	return string(ti.runes)
}

// SetValue replaces the input text and moves the cursor to the end.
func (ti *TextInput) SetValue(s string) {
	ti.runes = []rune(s)
	ti.cursor = len(ti.runes)
	ti.histIdx = -1
	ti.draft = ""
}

// Cursor returns the current rune cursor position in [0, len(runes)].
func (ti *TextInput) Cursor() int {
	return ti.cursor
}

// AddHistory appends entry to prompt history (ignoring empty strings and
// consecutive duplicates) and resets history navigation.
func (ti *TextInput) AddHistory(entry string) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return
	}
	if len(ti.history) == 0 || ti.history[len(ti.history)-1] != entry {
		ti.history = append(ti.history, entry)
	}
	ti.histIdx = -1
	ti.draft = ""
}

// History returns a copy of stored history entries from oldest to newest.
func (ti *TextInput) History() []string {
	if len(ti.history) == 0 {
		return nil
	}
	out := make([]string, len(ti.history))
	copy(out, ti.history)
	return out
}

// Update handles KeyMsg and PasteMsg when focused.
func (ti *TextInput) Update(msg pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	if !ti.focused {
		return nil
	}

	switch m := msg.(type) {
	case pulse.PasteMsg:
		if m.Text != "" {
			cleaned := sanitizeSingleLine(m.Text)
			ti.insertRunes([]rune(cleaned))
		}
	case pulse.KeyMsg:
		ti.handleKey(m.KeyEvent)
	}
	return nil
}

func (ti *TextInput) handleKey(ev term.KeyEvent) {
	if ev.Mod.Has(term.ModCtrl) && ev.Key == term.KeyRune {
		switch ev.Rune {
		case 'a', 'A':
			ti.cursor = 0
		case 'e', 'E':
			ti.cursor = len(ti.runes)
		case 'u', 'U':
			if ti.cursor > 0 {
				ti.runes = append(ti.runes[:0], ti.runes[ti.cursor:]...)
				ti.cursor = 0
				ti.histIdx = -1
			}
		case 'k', 'K':
			if ti.cursor < len(ti.runes) {
				ti.runes = ti.runes[:ti.cursor]
				ti.histIdx = -1
			}
		}
		return
	}

	if ev.Mod.Has(term.ModAlt) {
		return
	}

	switch ev.Key {
	case term.KeyRune:
		if ev.Rune != 0 {
			ti.insertRunes([]rune{ev.Rune})
		}
	case term.KeyBackspace:
		if ti.cursor > 0 {
			ti.runes = append(ti.runes[:ti.cursor-1], ti.runes[ti.cursor:]...)
			ti.cursor--
			ti.histIdx = -1
		}
	case term.KeyDelete:
		if ti.cursor < len(ti.runes) {
			ti.runes = append(ti.runes[:ti.cursor], ti.runes[ti.cursor+1:]...)
			ti.histIdx = -1
		}
	case term.KeyLeft:
		if ti.cursor > 0 {
			ti.cursor--
		}
	case term.KeyRight:
		if ti.cursor < len(ti.runes) {
			ti.cursor++
		}
	case term.KeyHome:
		ti.cursor = 0
	case term.KeyEnd:
		ti.cursor = len(ti.runes)
	case term.KeyUp:
		ti.recallPrev()
	case term.KeyDown:
		ti.recallNext()
	}
}

func (ti *TextInput) insertRunes(ins []rune) {
	if len(ins) == 0 {
		return
	}
	next := make([]rune, 0, len(ti.runes)+len(ins))
	next = append(next, ti.runes[:ti.cursor]...)
	next = append(next, ins...)
	next = append(next, ti.runes[ti.cursor:]...)
	ti.runes = next
	ti.cursor += len(ins)
	ti.histIdx = -1
}

func (ti *TextInput) recallPrev() {
	if len(ti.history) == 0 {
		return
	}
	// Only enter history recall when empty, cursor at end, or already browsing.
	if ti.histIdx == -1 && len(ti.runes) > 0 && ti.cursor != len(ti.runes) {
		return
	}
	if ti.histIdx == -1 {
		ti.draft = string(ti.runes)
		ti.histIdx = len(ti.history) - 1
	} else if ti.histIdx > 0 {
		ti.histIdx--
	}
	ti.runes = []rune(ti.history[ti.histIdx])
	ti.cursor = len(ti.runes)
}

func (ti *TextInput) recallNext() {
	if ti.histIdx == -1 {
		return
	}
	if ti.histIdx < len(ti.history)-1 {
		ti.histIdx++
		ti.runes = []rune(ti.history[ti.histIdx])
		ti.cursor = len(ti.runes)
		return
	}
	ti.histIdx = -1
	ti.runes = []rune(ti.draft)
	ti.cursor = len(ti.runes)
	ti.draft = ""
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// Render draws the prompt, text (or placeholder), and cursor into row 0 of buf.
func (ti *TextInput) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	bg := ctx.Theme.Overrides.PromptBg
	if !bg.Set {
		bg = tok.BgSurface
	}
	fg := ctx.Theme.Overrides.PromptFg
	if !fg.Set {
		fg = tok.FgBase
	}

	baseSt := ctx.Style(fg, bg)
	buf.FillRect(0, 0, buf.Width, 1, ' ', baseSt)

	col := 0
	if ti.Prompt != "" {
		promptSt := ctx.Style(tok.Primary, bg).Bold()
		if !ti.focused {
			promptSt = ctx.Style(tok.FgMuted, bg)
		}
		col += buf.WriteString(0, 0, ti.Prompt, promptSt)
	}

	avail := buf.Width - col
	if avail <= 0 {
		return
	}

	if len(ti.runes) == 0 {
		if ti.Placeholder != "" {
			ph := TruncateToWidth(ti.Placeholder, avail)
			buf.WriteString(col, 0, ph, ctx.Style(tok.FgMuted, bg))
		}
		if ti.focused && col < buf.Width {
			c := buf.At(col, 0)
			r := c.Rune
			if r == 0 {
				r = ' '
			}
			buf.Set(col, 0, r, baseSt.Reverse())
		}
		return
	}

	// Compute horizontal scroll start index so cursor stays visible within avail cells.
	start := 0
	cursorX := 0
	for i := 0; i < ti.cursor; i++ {
		cursorX += gfx.RuneWidth(ti.runes[i])
	}
	// Reserve 1 cell for cursor when at end of input.
	limit := avail - 1
	if limit < 0 {
		limit = 0
	}
	for cursorX > limit && start < ti.cursor {
		cursorX -= gfx.RuneWidth(ti.runes[start])
		start++
	}

	x := col
	for i := start; i < len(ti.runes) && x < buf.Width; i++ {
		r := ti.runes[i]
		rw := gfx.RuneWidth(r)
		if rw == 0 {
			continue
		}
		if x+rw > buf.Width {
			break
		}
		st := baseSt
		if ti.focused && i == ti.cursor {
			st = baseSt.Reverse()
		}
		buf.Set(x, 0, r, st)
		x += rw
	}

	if ti.focused && ti.cursor == len(ti.runes) && x < buf.Width {
		buf.Set(x, 0, ' ', baseSt.Reverse())
	}
}
