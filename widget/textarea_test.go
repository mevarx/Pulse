package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

func altEnter() pulse.KeyMsg {
	return pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyEnter, Mod: term.ModAlt}}
}

func ctrlKey(r rune) pulse.KeyMsg {
	return pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: r, Mod: term.ModCtrl}}
}

func typeInto(ta *TextArea, ctx pulse.FrameContext, s string) {
	for _, r := range s {
		ta.Update(keyRune(r), ctx)
	}
}

func TestTextAreaMultilineEditing(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	ta := NewTextArea()

	// Unfocused ignores input.
	ta.Update(keyRune('x'), ctx)
	if ta.Value() != "" {
		t.Fatalf("unfocused TextArea accepted key: %q", ta.Value())
	}

	ta.Focus()
	typeInto(ta, ctx, "hello")
	ta.Update(keySpecial(term.KeyEnter), ctx)
	typeInto(ta, ctx, "wörld")
	if ta.Value() != "hello\nwörld" || ta.LineCount() != 2 {
		t.Fatalf("Value() = %q lines=%d", ta.Value(), ta.LineCount())
	}
	if ta.CursorRow() != 1 || ta.CursorCol() != 5 {
		t.Fatalf("cursor = (%d,%d), want (1,5)", ta.CursorRow(), ta.CursorCol())
	}

	// Up keeps the column; Home goes to line start; Backspace at (0,0) is a no-op.
	ta.Update(keySpecial(term.KeyUp), ctx)
	if ta.CursorRow() != 0 || ta.CursorCol() != 5 {
		t.Fatalf("after Up cursor = (%d,%d), want (0,5)", ta.CursorRow(), ta.CursorCol())
	}
	ta.Update(keySpecial(term.KeyHome), ctx)
	ta.Update(keySpecial(term.KeyBackspace), ctx)
	if ta.Value() != "hello\nwörld" {
		t.Fatalf("Backspace at (0,0) changed value: %q", ta.Value())
	}

	// Backspace at start of line 1 joins lines.
	ta.Update(keySpecial(term.KeyDown), ctx)
	ta.Update(keySpecial(term.KeyHome), ctx)
	ta.Update(keySpecial(term.KeyBackspace), ctx)
	if ta.Value() != "hellowörld" || ta.CursorRow() != 0 || ta.CursorCol() != 5 {
		t.Fatalf("join: value=%q cursor=(%d,%d)", ta.Value(), ta.CursorRow(), ta.CursorCol())
	}

	// Delete at end of line joins with the next line.
	ta.SetValue("ab\ncd")
	ta.Update(keySpecial(term.KeyUp), ctx)
	ta.Update(keySpecial(term.KeyEnd), ctx)
	ta.Update(keySpecial(term.KeyDelete), ctx)
	if ta.Value() != "abcd" {
		t.Fatalf("Delete join = %q, want abcd", ta.Value())
	}

	// Left/Right wrap across line boundaries.
	ta.SetValue("a\nb")
	ta.Update(keySpecial(term.KeyHome), ctx)
	ta.Update(keySpecial(term.KeyLeft), ctx)
	if ta.CursorRow() != 0 || ta.CursorCol() != 1 {
		t.Fatalf("Left wrap cursor = (%d,%d), want (0,1)", ta.CursorRow(), ta.CursorCol())
	}
	ta.Update(keySpecial(term.KeyRight), ctx)
	if ta.CursorRow() != 1 || ta.CursorCol() != 0 {
		t.Fatalf("Right wrap cursor = (%d,%d), want (1,0)", ta.CursorRow(), ta.CursorCol())
	}
}

func TestTextAreaPasteAndEditChords(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	ta := NewTextArea()
	ta.Focus()

	ta.Update(pulse.PasteMsg{PasteEvent: term.PasteEvent{Text: "a\r\nb\nc\td"}}, ctx)
	if ta.LineCount() != 3 || ta.Value() != "a\nb\nc    d" {
		t.Fatalf("paste value = %q lines=%d", ta.Value(), ta.LineCount())
	}

	// Ctrl+W deletes the previous word.
	ta.SetValue("foo bar baz")
	ta.Update(ctrlKey('w'), ctx)
	if ta.Value() != "foo bar " {
		t.Fatalf("Ctrl+W = %q, want %q", ta.Value(), "foo bar ")
	}

	// Ctrl+U kills to line start.
	ta.Update(ctrlKey('u'), ctx)
	if ta.Value() != "" {
		t.Fatalf("Ctrl+U = %q, want empty", ta.Value())
	}

	// Ctrl+K kills to end of line; Ctrl+A / Ctrl+E move to line ends.
	ta.SetValue("abc def")
	ta.Update(ctrlKey('a'), ctx)
	for i := 0; i < 3; i++ {
		ta.Update(keySpecial(term.KeyRight), ctx)
	}
	ta.Update(ctrlKey('k'), ctx)
	if ta.Value() != "abc" {
		t.Fatalf("Ctrl+K = %q, want abc", ta.Value())
	}
	ta.Update(ctrlKey('a'), ctx)
	if ta.CursorCol() != 0 {
		t.Fatalf("Ctrl+A col = %d, want 0", ta.CursorCol())
	}
	ta.Update(ctrlKey('e'), ctx)
	if ta.CursorCol() != 3 {
		t.Fatalf("Ctrl+E col = %d, want 3", ta.CursorCol())
	}
}

func TestTextAreaSubmitAndHistory(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	ta := NewTextArea()
	ta.Focus()

	var got []string
	ta.OnSubmit = func(v string) pulse.Cmd {
		got = append(got, v)
		return func() pulse.Msg { return nil }
	}

	// Plain Enter inserts a newline and does not submit.
	typeInto(ta, ctx, "line1")
	ta.Update(keySpecial(term.KeyEnter), ctx)
	typeInto(ta, ctx, "line2")
	if len(got) != 0 {
		t.Fatalf("Enter submitted: %v", got)
	}

	// Alt+Enter submits, clears, and records history.
	cmd := ta.Update(altEnter(), ctx)
	if cmd == nil || len(got) != 1 || got[0] != "line1\nline2" {
		t.Fatalf("Alt+Enter submit: cmd=%v got=%v", cmd != nil, got)
	}
	if ta.Value() != "" {
		t.Fatalf("value not cleared after submit: %q", ta.Value())
	}
	if h := ta.History(); len(h) != 1 || h[0] != "line1\nline2" {
		t.Fatalf("history = %v", h)
	}

	// Ctrl+Enter also submits; empty submit is ignored.
	ctrlEnter := pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyEnter, Mod: term.ModCtrl}}
	if cmd := ta.Update(ctrlEnter, ctx); cmd != nil || len(got) != 1 {
		t.Fatalf("empty submit should be ignored (got=%v)", got)
	}

	// Up on empty recalls history; Down restores the draft.
	ta.Update(keySpecial(term.KeyUp), ctx)
	if ta.Value() != "line1\nline2" {
		t.Fatalf("recall = %q", ta.Value())
	}
	ta.Update(keySpecial(term.KeyDown), ctx)
	if ta.Value() != "" {
		t.Fatalf("Down after recall = %q, want restored empty draft", ta.Value())
	}

	// KeepOnSubmit retains the text.
	ta.KeepOnSubmit = true
	ta.SetValue("keep me")
	ta.Update(altEnter(), ctx)
	if ta.Value() != "keep me" || len(got) != 2 {
		t.Fatalf("KeepOnSubmit: value=%q got=%v", ta.Value(), got)
	}
}

func TestTextAreaSoftWrapClickAndRender(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	ta := NewTextArea()
	ta.Focus()
	ta.SetValue("abcdefghijklmnop") // 16 runes

	// 12 wide, prompt "> " (2) -> text width 10, wrap width 9.
	buf := gfx.NewBuffer(12, 3)
	ta.Render(ctx, buf)
	lines := strings.Split(buf.PlainText(), "\n")
	if lines[0] != "> abcdefghi" || lines[1] != "  jklmnop" {
		t.Fatalf("wrapped render:\n%s", buf.PlainText())
	}
	if ta.DesiredHeight(12) != 2 {
		t.Fatalf("DesiredHeight = %d, want 2", ta.DesiredHeight(12))
	}

	// Cursor starts at end (row index 1). Up keeps the visual column.
	ta.Update(keySpecial(term.KeyUp), ctx)
	if ta.CursorCol() != 7 {
		t.Fatalf("Up in wrapped line col = %d, want 7", ta.CursorCol())
	}
	ta.Update(keySpecial(term.KeyDown), ctx)
	if ta.CursorCol() != 16 {
		t.Fatalf("Down in wrapped line col = %d, want 16", ta.CursorCol())
	}

	// ClickAt maps visual cells back to logical columns.
	ta.ClickAt(2+3, 1)
	if ta.CursorRow() != 0 || ta.CursorCol() != 12 {
		t.Fatalf("ClickAt(5,1) cursor = (%d,%d), want (0,12)", ta.CursorRow(), ta.CursorCol())
	}
	ta.ClickAt(0, 0)
	if ta.CursorCol() != 0 {
		t.Fatalf("ClickAt(0,0) col = %d, want 0", ta.CursorCol())
	}
	ta.ClickAt(50, 9) // beyond right/bottom clamps to end
	if ta.CursorCol() != 16 {
		t.Fatalf("ClickAt past end col = %d, want 16", ta.CursorCol())
	}

	// Cursor cell is rendered reversed when focused.
	ta.Render(ctx, buf)
	cx := 2 + 7 // col 16 -> row 1, x = 16-9 = 7
	if buf.At(cx, 1).Style.Attrs&gfx.AttrReverse == 0 {
		t.Fatalf("expected reversed cursor cell at (%d,1): %+v", cx, buf.At(cx, 1))
	}
}

func TestTextAreaMaxHeightScrollAndPlaceholder(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	ta := NewTextArea()
	ta.Placeholder = "Ask anything..."

	buf := gfx.NewBuffer(30, 6)
	ta.Render(ctx, buf)
	if !strings.Contains(buf.PlainText(), "> Ask anything...") {
		t.Fatalf("placeholder missing:\n%s", buf.PlainText())
	}

	ta.Focus()
	ta.MaxHeight = 3
	ta.SetValue("l1\nl2\nl3\nl4\nl5")
	if ta.DesiredHeight(30) != 3 {
		t.Fatalf("DesiredHeight = %d, want 3", ta.DesiredHeight(30))
	}
	ta.Render(ctx, buf)
	plain := buf.PlainText()
	if strings.Contains(plain, "l1") || strings.Contains(plain, "l2") || !strings.Contains(plain, "l5") {
		t.Fatalf("scrolled render should show l3..l5:\n%s", plain)
	}
	if !strings.HasPrefix(plain, "> l3") {
		t.Fatalf("prompt row should show l3 first:\n%s", plain)
	}
	// Rows beyond MaxHeight stay blank.
	if strings.Contains(strings.Split(plain, "\n")[3], "l") {
		t.Fatalf("rows beyond MaxHeight should be empty:\n%s", plain)
	}

	// Page keys move the cursor within bounds.
	ta.Update(keySpecial(term.KeyPgUp), ctx)
	if ta.CursorRow() >= 4 {
		t.Fatalf("PgUp should move up, row=%d", ta.CursorRow())
	}
	ta.Update(keySpecial(term.KeyPgDn), ctx)
	if ta.CursorRow() != 4 {
		t.Fatalf("PgDn should reach last row, row=%d", ta.CursorRow())
	}
}
