package widget

import (
	"strings"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// taRow is one visual (soft-wrapped) row of a TextArea: the rune range
// [start, end) of logical line `line`.
type taRow struct {
	line  int
	start int
	end   int
}

// TextArea is a multiline UTF-8 text editor with soft wrapping, cursor
// navigation, bracketed paste that preserves newlines, prompt history recall,
// mouse cursor placement via ClickAt, and a configurable submit chord.
//
// Enter inserts a newline. Keys listed in SubmitKeys (default "ctrl+enter" and
// "alt+enter") invoke OnSubmit with the current value.
type TextArea struct {
	Prompt      string
	Placeholder string
	// MaxHeight caps the number of visual rows rendered (0 = unlimited).
	MaxHeight int
	// Wrap enables soft-wrapping of long lines at the rendered width.
	Wrap bool
	// SubmitKeys lists canonical key names (term.KeyEvent.String()) that submit.
	SubmitKeys []string
	// OnSubmit receives the current value on submit and may return a Cmd.
	OnSubmit func(value string) pulse.Cmd
	// KeepOnSubmit retains the text after submit (default clears it).
	KeepOnSubmit bool

	lines    [][]rune
	row, col int
	goalX    int
	focused  bool
	scrollY  int

	history []string
	histIdx int
	draft   string

	textW   int
	promptW int
}

var _ pulse.Component = (*TextArea)(nil)

// NewTextArea constructs an unfocused, empty, soft-wrapping TextArea.
func NewTextArea() *TextArea {
	return &TextArea{
		Prompt:     "> ",
		Wrap:       true,
		SubmitKeys: []string{"ctrl+enter", "alt+enter"},
		lines:      [][]rune{{}},
		histIdx:    -1,
		goalX:      -1,
	}
}

// Focus enables keyboard and paste handling.
func (ta *TextArea) Focus() { ta.focused = true }

// Blur disables keyboard and paste handling.
func (ta *TextArea) Blur() { ta.focused = false }

// Focused reports whether the TextArea holds focus.
func (ta *TextArea) Focused() bool { return ta.focused }

// Value returns the full text with lines joined by "\n".
func (ta *TextArea) Value() string {
	parts := make([]string, len(ta.lines))
	for i, ln := range ta.lines {
		parts[i] = string(ln)
	}
	return strings.Join(parts, "\n")
}

// SetValue replaces the text (normalizing CRLF/CR to LF and tabs to 4 spaces)
// and moves the cursor to the end.
func (ta *TextArea) SetValue(s string) {
	ta.setLines(splitTextLines(s))
	ta.histIdx = -1
	ta.draft = ""
}

func (ta *TextArea) setLines(lines [][]rune) {
	if len(lines) == 0 {
		lines = [][]rune{{}}
	}
	ta.lines = lines
	ta.row = len(lines) - 1
	ta.col = len(lines[ta.row])
	ta.goalX = -1
}

// LineCount returns the number of logical lines.
func (ta *TextArea) LineCount() int { return len(ta.lines) }

// CursorRow returns the cursor's logical line index.
func (ta *TextArea) CursorRow() int { return ta.row }

// CursorCol returns the cursor's rune offset within its logical line.
func (ta *TextArea) CursorCol() int { return ta.col }

// AddHistory appends a submitted entry to prompt history (ignoring empty
// entries and consecutive duplicates) and resets history navigation.
func (ta *TextArea) AddHistory(entry string) {
	entry = strings.TrimSpace(entry)
	if entry == "" {
		return
	}
	if len(ta.history) == 0 || ta.history[len(ta.history)-1] != entry {
		ta.history = append(ta.history, entry)
	}
	ta.histIdx = -1
	ta.draft = ""
}

// History returns a copy of stored history entries from oldest to newest.
func (ta *TextArea) History() []string {
	if len(ta.history) == 0 {
		return nil
	}
	out := make([]string, len(ta.history))
	copy(out, ta.history)
	return out
}

// DesiredHeight returns the number of rows needed to display the current text
// at total width (including the prompt), clamped to MaxHeight and at least 1.
func (ta *TextArea) DesiredHeight(width int) int {
	pw := gfx.StringWidth(ta.Prompt)
	tw := max(1, width-pw)
	rows := ta.layoutRows(ta.wrapWidthFor(tw))
	h := len(rows)
	if ta.MaxHeight > 0 && h > ta.MaxHeight {
		h = ta.MaxHeight
	}
	return max(1, h)
}

// ClickAt places the cursor at the cell (localX, localY) relative to the
// TextArea's rendered buffer. It uses geometry from the most recent Render.
func (ta *TextArea) ClickAt(localX, localY int) {
	rows := ta.layoutRows(ta.wrapWidth())
	if len(rows) == 0 {
		return
	}
	ri := ta.scrollY + localY
	if ri < 0 {
		ri = 0
	}
	if ri >= len(rows) {
		ri = len(rows) - 1
	}
	x := localX - ta.promptW
	if x < 0 {
		x = 0
	}
	tr := rows[ri]
	ta.row = tr.line
	ta.col = ta.colAtX(tr, x, ri+1 < len(rows) && rows[ri+1].line == tr.line)
	ta.goalX = -1
}

// Update handles KeyMsg and PasteMsg while focused.
func (ta *TextArea) Update(msg pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	if !ta.focused {
		return nil
	}
	switch m := msg.(type) {
	case pulse.PasteMsg:
		if m.Text != "" {
			ta.touch()
			ta.goalX = -1
			ta.insertText(m.Text)
		}
	case pulse.KeyMsg:
		return ta.handleKey(m)
	}
	return nil
}

func (ta *TextArea) handleKey(m pulse.KeyMsg) pulse.Cmd {
	ev := m.KeyEvent
	keyStr := m.String()
	for _, sk := range ta.SubmitKeys {
		if keyStr == sk {
			return ta.submit()
		}
	}

	vertical := ev.Key == term.KeyUp || ev.Key == term.KeyDown ||
		ev.Key == term.KeyPgUp || ev.Key == term.KeyPgDn
	if !vertical {
		ta.goalX = -1
	}

	if ev.Mod.Has(term.ModCtrl) && ev.Key == term.KeyRune {
		switch ev.Rune {
		case 'a', 'A':
			ta.col = 0
		case 'e', 'E':
			ta.col = len(ta.lines[ta.row])
		case 'k', 'K':
			ta.killToEnd()
		case 'u', 'U':
			ta.killToStart()
		case 'w', 'W':
			ta.deleteWordBack()
		}
		return nil
	}

	if ev.Key == term.KeyEnter {
		ta.touch()
		ta.newline()
		return nil
	}
	if ev.Mod.Has(term.ModAlt) || ev.Mod.Has(term.ModCtrl) {
		return nil
	}

	switch ev.Key {
	case term.KeyRune:
		if ev.Rune != 0 {
			ta.touch()
			ta.insertText(string(ev.Rune))
		}
	case term.KeyBackspace:
		ta.touch()
		ta.backspace()
	case term.KeyDelete:
		ta.touch()
		ta.deleteForward()
	case term.KeyLeft:
		if ta.col > 0 {
			ta.col--
		} else if ta.row > 0 {
			ta.row--
			ta.col = len(ta.lines[ta.row])
		}
	case term.KeyRight:
		if ta.col < len(ta.lines[ta.row]) {
			ta.col++
		} else if ta.row < len(ta.lines)-1 {
			ta.row++
			ta.col = 0
		}
	case term.KeyHome:
		ta.col = 0
	case term.KeyEnd:
		ta.col = len(ta.lines[ta.row])
	case term.KeyUp:
		if !ta.moveVertical(-1) {
			ta.recallPrev()
		}
	case term.KeyDown:
		if !ta.moveVertical(1) {
			ta.recallNext()
		}
	case term.KeyPgUp:
		ta.page(-1)
	case term.KeyPgDn:
		ta.page(1)
	}
	return nil
}

func (ta *TextArea) submit() pulse.Cmd {
	val := ta.Value()
	if strings.TrimSpace(val) == "" {
		return nil
	}
	ta.AddHistory(val)
	var cmd pulse.Cmd
	if ta.OnSubmit != nil {
		cmd = ta.OnSubmit(val)
	}
	if !ta.KeepOnSubmit {
		ta.SetValue("")
	}
	return cmd
}

// touch marks an edit: leaves history browsing.
func (ta *TextArea) touch() {
	ta.histIdx = -1
}

func splitTextLines(s string) [][]rune {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	parts := strings.Split(s, "\n")
	out := make([][]rune, len(parts))
	for i, p := range parts {
		out[i] = []rune(strings.ReplaceAll(p, "\t", "    "))
	}
	return out
}

func (ta *TextArea) insertText(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	for _, r := range s {
		switch {
		case r == '\n':
			ta.newline()
		case r == '\t':
			ta.insertRunes([]rune("    "))
		case r < 0x20 || r == 0x7f:
			// Drop other control characters.
		default:
			ta.insertRunes([]rune{r})
		}
	}
}

func (ta *TextArea) insertRunes(ins []rune) {
	ln := ta.lines[ta.row]
	next := make([]rune, 0, len(ln)+len(ins))
	next = append(next, ln[:ta.col]...)
	next = append(next, ins...)
	next = append(next, ln[ta.col:]...)
	ta.lines[ta.row] = next
	ta.col += len(ins)
}

func (ta *TextArea) newline() {
	ln := ta.lines[ta.row]
	head := append([]rune(nil), ln[:ta.col]...)
	tail := append([]rune(nil), ln[ta.col:]...)
	lines := make([][]rune, 0, len(ta.lines)+1)
	lines = append(lines, ta.lines[:ta.row]...)
	lines = append(lines, head, tail)
	lines = append(lines, ta.lines[ta.row+1:]...)
	ta.lines = lines
	ta.row++
	ta.col = 0
}

func (ta *TextArea) joinWithNext(row int) {
	if row < 0 || row >= len(ta.lines)-1 {
		return
	}
	a, b := ta.lines[row], ta.lines[row+1]
	joined := make([]rune, 0, len(a)+len(b))
	joined = append(joined, a...)
	joined = append(joined, b...)
	lines := make([][]rune, 0, len(ta.lines)-1)
	lines = append(lines, ta.lines[:row]...)
	lines = append(lines, joined)
	lines = append(lines, ta.lines[row+2:]...)
	ta.lines = lines
}

func (ta *TextArea) backspace() {
	if ta.col > 0 {
		ln := ta.lines[ta.row]
		next := make([]rune, 0, len(ln)-1)
		next = append(next, ln[:ta.col-1]...)
		next = append(next, ln[ta.col:]...)
		ta.lines[ta.row] = next
		ta.col--
		return
	}
	if ta.row > 0 {
		newCol := len(ta.lines[ta.row-1])
		ta.joinWithNext(ta.row - 1)
		ta.row--
		ta.col = newCol
	}
}

func (ta *TextArea) deleteForward() {
	ln := ta.lines[ta.row]
	if ta.col < len(ln) {
		next := make([]rune, 0, len(ln)-1)
		next = append(next, ln[:ta.col]...)
		next = append(next, ln[ta.col+1:]...)
		ta.lines[ta.row] = next
		return
	}
	ta.joinWithNext(ta.row)
}

func (ta *TextArea) killToEnd() {
	ta.touch()
	ln := ta.lines[ta.row]
	if ta.col < len(ln) {
		ta.lines[ta.row] = append([]rune(nil), ln[:ta.col]...)
		return
	}
	ta.joinWithNext(ta.row)
}

func (ta *TextArea) killToStart() {
	ta.touch()
	ln := ta.lines[ta.row]
	ta.lines[ta.row] = append([]rune(nil), ln[ta.col:]...)
	ta.col = 0
}

func (ta *TextArea) deleteWordBack() {
	ta.touch()
	ln := ta.lines[ta.row]
	i := ta.col
	for i > 0 && ln[i-1] == ' ' {
		i--
	}
	for i > 0 && ln[i-1] != ' ' {
		i--
	}
	if i == ta.col {
		return
	}
	next := make([]rune, 0, len(ln)-(ta.col-i))
	next = append(next, ln[:i]...)
	next = append(next, ln[ta.col:]...)
	ta.lines[ta.row] = next
	ta.col = i
}

// wrapWidth returns the soft-wrap width from the last Render (0 = no wrap).
func (ta *TextArea) wrapWidth() int {
	tw := ta.textW
	if tw <= 0 {
		tw = max(1, 80-gfx.StringWidth(ta.Prompt))
	}
	return ta.wrapWidthFor(tw)
}

func (ta *TextArea) wrapWidthFor(textW int) int {
	if !ta.Wrap {
		return 0
	}
	// Reserve one cell so the end-of-line cursor always fits.
	return max(1, textW-1)
}

func (ta *TextArea) layoutRows(wrapW int) []taRow {
	rows := make([]taRow, 0, len(ta.lines))
	for li, ln := range ta.lines {
		if wrapW <= 0 {
			rows = append(rows, taRow{line: li, start: 0, end: len(ln)})
			continue
		}
		start, w := 0, 0
		for i, r := range ln {
			rw := gfx.RuneWidth(r)
			if w+rw > wrapW && i > start {
				rows = append(rows, taRow{line: li, start: start, end: i})
				start, w = i, 0
			}
			w += rw
		}
		rows = append(rows, taRow{line: li, start: start, end: len(ln)})
	}
	return rows
}

func (ta *TextArea) cursorRowIndex(rows []taRow) int {
	ci := 0
	for i, r := range rows {
		if r.line == ta.row && r.start <= ta.col {
			ci = i
		} else if r.line > ta.row {
			break
		}
	}
	return ci
}

func (ta *TextArea) xInRow(r taRow, col int) int {
	ln := ta.lines[r.line]
	w := 0
	for i := r.start; i < col && i < len(ln); i++ {
		w += gfx.RuneWidth(ln[i])
	}
	return w
}

func (ta *TextArea) colAtX(r taRow, x int, hasNext bool) int {
	ln := ta.lines[r.line]
	w, c := 0, r.start
	for c < r.end {
		rw := gfx.RuneWidth(ln[c])
		if w+rw > x {
			break
		}
		w += rw
		c++
	}
	if hasNext && c >= r.end && r.end > r.start {
		c = r.end - 1
	}
	return c
}

func (ta *TextArea) moveVertical(delta int) bool {
	rows := ta.layoutRows(ta.wrapWidth())
	ci := ta.cursorRowIndex(rows)
	target := ci + delta
	if target < 0 || target >= len(rows) {
		return false
	}
	if ta.goalX < 0 {
		ta.goalX = ta.xInRow(rows[ci], ta.col)
	}
	tr := rows[target]
	ta.row = tr.line
	ta.col = ta.colAtX(tr, ta.goalX, target+1 < len(rows) && rows[target+1].line == tr.line)
	return true
}

func (ta *TextArea) page(dir int) {
	step := 5
	if ta.MaxHeight > 1 {
		step = ta.MaxHeight - 1
	}
	moved := false
	for i := 0; i < step; i++ {
		if !ta.moveVertical(dir) {
			break
		}
		moved = true
	}
	if !moved {
		if dir < 0 {
			ta.col = 0
		} else {
			ta.col = len(ta.lines[ta.row])
		}
	}
}

func (ta *TextArea) isEmpty() bool {
	return len(ta.lines) == 1 && len(ta.lines[0]) == 0
}

func (ta *TextArea) recallPrev() {
	if len(ta.history) == 0 {
		return
	}
	if ta.histIdx == -1 && !ta.isEmpty() {
		return
	}
	if ta.histIdx == -1 {
		ta.draft = ta.Value()
		ta.histIdx = len(ta.history) - 1
	} else if ta.histIdx > 0 {
		ta.histIdx--
	}
	idx := ta.histIdx
	ta.setLines(splitTextLines(ta.history[idx]))
	ta.histIdx = idx
}

func (ta *TextArea) recallNext() {
	if ta.histIdx == -1 {
		return
	}
	if ta.histIdx < len(ta.history)-1 {
		idx := ta.histIdx + 1
		ta.setLines(splitTextLines(ta.history[idx]))
		ta.histIdx = idx
		return
	}
	draft := ta.draft
	ta.setLines(splitTextLines(draft))
	ta.histIdx = -1
	ta.draft = ""
}

// Render draws the prompt, visible text rows (soft-wrapped when Wrap is true),
// placeholder, and cursor into buf.
func (ta *TextArea) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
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
	base := ctx.Style(fg, bg)
	buf.FillRect(0, 0, buf.Width, buf.Height, ' ', base)

	ta.promptW = min(gfx.StringWidth(ta.Prompt), max(0, buf.Width-1))
	ta.textW = max(1, buf.Width-ta.promptW)

	if ta.Prompt != "" && ta.promptW > 0 {
		pst := ctx.Style(tok.Primary, bg).Bold()
		if !ta.focused {
			pst = ctx.Style(tok.FgMuted, bg)
		}
		buf.WriteString(0, 0, TruncateToWidth(ta.Prompt, ta.promptW), pst)
	}

	if ta.isEmpty() {
		if ta.Placeholder != "" {
			buf.WriteString(ta.promptW, 0, TruncateToWidth(ta.Placeholder, ta.textW), ctx.Style(tok.FgMuted, bg))
		}
		if ta.focused && ta.promptW < buf.Width {
			c := buf.At(ta.promptW, 0)
			r := c.Rune
			if r == 0 {
				r = ' '
			}
			buf.Set(ta.promptW, 0, r, c.Style.Reverse())
		}
		return
	}

	rows := ta.layoutRows(ta.wrapWidthFor(ta.textW))
	visible := buf.Height
	if ta.MaxHeight > 0 && visible > ta.MaxHeight {
		visible = ta.MaxHeight
	}
	ci := ta.cursorRowIndex(rows)
	if ci < ta.scrollY {
		ta.scrollY = ci
	}
	if ci >= ta.scrollY+visible {
		ta.scrollY = ci - visible + 1
	}
	if maxS := max(0, len(rows)-visible); ta.scrollY > maxS {
		ta.scrollY = maxS
	}
	if ta.scrollY < 0 {
		ta.scrollY = 0
	}

	for y := 0; y < visible; y++ {
		ri := ta.scrollY + y
		if ri >= len(rows) {
			break
		}
		r := rows[ri]
		ln := ta.lines[r.line]
		x := ta.promptW
		for i := r.start; i < r.end; i++ {
			rw := gfx.RuneWidth(ln[i])
			if rw == 0 {
				continue
			}
			if x+rw > buf.Width {
				break
			}
			st := base
			if ta.focused && ri == ci && r.line == ta.row && i == ta.col {
				st = base.Reverse()
			}
			buf.Set(x, y, ln[i], st)
			x += rw
		}
		if ta.focused && ri == ci && ta.col >= r.end && ta.col == len(ln) {
			cx := ta.promptW + ta.xInRow(r, ta.col)
			if cx < buf.Width {
				buf.Set(cx, y, ' ', base.Reverse())
			}
		}
	}
}
