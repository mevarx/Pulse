package widget

import (
	"strings"
	"testing"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

func typePaletteQuery(p *CommandPalette, ctx pulse.FrameContext, s string) {
	for _, r := range s {
		p.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: r}}, ctx)
	}
}

func pressPaletteKey(p *CommandPalette, ctx pulse.FrameContext, key term.Key) pulse.Cmd {
	return p.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: key}}, ctx)
}

func TestCommandPaletteFuzzyFilterHighlightAndRun(t *testing.T) {
	t.Parallel()

	ctx := tabsTestCtx(time.Unix(1700000000, 0))
	closes := 0
	ranFallback := ""
	runCalled := false

	p := NewCommandPalette(
		PaletteCommand{ID: "open", Title: "Open File", Description: "Browse workspace", KeyHint: "Ctrl+O", Keywords: []string{"file", "workspace"}},
		PaletteCommand{
			ID: "theme", Title: "Toggle Theme", Description: "Cycle color scheme", Category: "View",
			Run: func() pulse.Cmd {
				runCalled = true
				return func() pulse.Msg { return "theme" }
			},
		},
		PaletteCommand{ID: "disabled", Title: "Disabled Action", Disabled: true},
		PaletteCommand{ID: "quit", Title: "Quit App", Description: "Exit cleanly", KeyHint: "Ctrl+C"},
	)
	p.OnClose = func() pulse.Cmd {
		closes++
		return func() pulse.Msg { return "close" }
	}
	p.OnRun = func(c PaletteCommand) pulse.Cmd {
		ranFallback = c.ID
		return nil
	}

	if got := len(p.Filtered()); got != 4 {
		t.Fatalf("initial filtered count = %d, want 4", got)
	}

	typePaletteQuery(p, ctx, "thm")
	filtered := p.Filtered()
	if len(filtered) == 0 || filtered[0].ID != "theme" {
		t.Fatalf("filtered for 'thm' = %+v, want Toggle Theme first", filtered)
	}
	sel, ok := p.Selected()
	if !ok || sel.ID != "theme" {
		t.Fatalf("Selected = (%+v, %v), want theme", sel, ok)
	}

	buf := gfx.NewBuffer(64, 12)
	p.Render(ctx, buf)
	if got := rowText(buf, 2); !strings.Contains(got, "Toggle Theme") {
		t.Fatalf("first result row = %q, want Toggle Theme", got)
	}
	// Matched characters are highlighted with the theme primary color.
	primary := ctx.Color(ctx.Theme.Tokens.Primary)
	foundHighlight := false
	for x := 0; x < buf.Width; x++ {
		c := buf.At(x, 2)
		if c.Rune == 'T' && c.Style.Fg == primary {
			foundHighlight = true
			break
		}
	}
	if !foundHighlight {
		t.Fatalf("row 2 = %q, want highlighted matched title characters", rowText(buf, 2))
	}

	cmd := pressPaletteKey(p, ctx, term.KeyEnter)
	if !runCalled {
		t.Fatal("expected command Run callback to execute on Enter")
	}
	if closes != 1 {
		t.Fatalf("closes = %d, want 1", closes)
	}
	if ranFallback != "" {
		t.Fatalf("OnRun fallback should not fire when Run is set, got %q", ranFallback)
	}
	if cmd == nil {
		t.Fatal("expected a close/run command from Enter")
	}

	if got := pressPaletteKey(p, ctx, term.KeyEscape); got == nil {
		t.Fatal("expected OnClose command from Esc")
	}
	if closes != 2 {
		t.Fatalf("closes = %d after Esc, want 2", closes)
	}
}

func TestCommandPaletteNavigationSkipsDisabledAndFallsBackToOnRun(t *testing.T) {
	t.Parallel()

	ctx := tabsTestCtx(time.Unix(1700000000, 0))
	ran := ""
	p := NewCommandPalette(
		PaletteCommand{ID: "a", Title: "Alpha"},
		PaletteCommand{ID: "b", Title: "Beta", Disabled: true},
		PaletteCommand{ID: "c", Title: "Gamma"},
	)
	p.OnRun = func(c PaletteCommand) pulse.Cmd {
		ran = c.ID
		return nil
	}

	if sel, _ := p.Selected(); sel.ID != "a" {
		t.Fatalf("initial selection = %q, want a", sel.ID)
	}
	pressPaletteKey(p, ctx, term.KeyDown)
	if sel, _ := p.Selected(); sel.ID != "c" {
		t.Fatalf("after Down selection = %q, want c (skip Beta)", sel.ID)
	}
	pressPaletteKey(p, ctx, term.KeyDown)
	if sel, _ := p.Selected(); sel.ID != "c" {
		t.Fatalf("Down at end selection = %q, want c", sel.ID)
	}
	pressPaletteKey(p, ctx, term.KeyUp)
	if sel, _ := p.Selected(); sel.ID != "a" {
		t.Fatalf("after Up selection = %q, want a (skip Beta)", sel.ID)
	}

	pressPaletteKey(p, ctx, term.KeyEnter)
	if ran != "a" {
		t.Fatalf("OnRun fallback ran %q, want a", ran)
	}

	// Disabled first match should not be runnable.
	p.Reset()
	p.SetCommands([]PaletteCommand{
		{ID: "off", Title: "Alpha Disabled", Disabled: true},
		{ID: "on", Title: "Alpha Enabled"},
	})
	if sel, _ := p.Selected(); sel.ID != "on" {
		t.Fatalf("selection after SetCommands = %q, want first enabled on", sel.ID)
	}
}

func TestCommandPaletteEmptyStateResetAndDescriptionSearch(t *testing.T) {
	t.Parallel()

	ctx := tabsTestCtx(time.Unix(1700000000, 0))
	p := NewCommandPalette(
		PaletteCommand{ID: "copy", Title: "Copy Summary", Description: "Copy session to clipboard"},
		PaletteCommand{ID: "theme", Title: "Switch Theme", Description: "Cycle midnight and dawn"},
	)

	typePaletteQuery(p, ctx, "zzzz")
	if got := len(p.Filtered()); got != 0 {
		t.Fatalf("filtered count for nonsense = %d, want 0", got)
	}
	if idx := p.SelectedIndex(); idx != -1 {
		t.Fatalf("SelectedIndex for no matches = %d, want -1", idx)
	}
	if _, ok := p.Selected(); ok {
		t.Fatal("Selected should be false with no matches")
	}
	if cmd := pressPaletteKey(p, ctx, term.KeyEnter); cmd != nil {
		t.Fatal("Enter with no matches must be a no-op")
	}
	buf := gfx.NewBuffer(56, 8)
	p.Render(ctx, buf)
	if !strings.Contains(rowText(buf, 2), "No matching commands") {
		t.Fatalf("empty state row = %q", rowText(buf, 2))
	}

	p.Reset()
	if p.Input.Value() != "" {
		t.Fatalf("Reset left query %q", p.Input.Value())
	}
	typePaletteQuery(p, ctx, "clipboard")
	if f := p.Filtered(); len(f) != 1 || f[0].ID != "copy" {
		t.Fatalf("description search = %+v, want Copy Summary", f)
	}
	typePaletteQuery(p, ctx, "\n") // ignored by single-line input sanitizer
	pressPaletteKey(p, ctx, term.KeyBackspace)
	if f := p.Filtered(); len(f) != 0 && f[0].ID != "copy" {
		t.Fatalf("filter after edit = %+v, want copy", f)
	}
}

func TestCommandPaletteLayerGlassAndFooter(t *testing.T) {
	t.Parallel()

	ctx := tabsTestCtx(time.Unix(1700000000, 0))
	p := NewCommandPalette(
		PaletteCommand{ID: "open", Title: "Open File", Description: "Browse workspace", KeyHint: "Ctrl+O"},
		PaletteCommand{ID: "theme", Title: "Toggle Theme", KeyHint: "Ctrl+T"},
	)
	layer := p.Layer(ctx, 80, 24, 50)
	if layer.Glass == nil {
		t.Fatal("expected Liquid Glass opts on palette layer")
	}
	if layer.Buf == nil || layer.Buf.Width > 80 || layer.Buf.Height > 24 {
		t.Fatalf("layer buffer = %+v, want within 80x24", layer.Buf)
	}

	canvas := gfx.NewBuffer(80, 24)
	canvas.Clear(ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase))
	var comp gfx.Compositor
	comp.Add(layer)
	comp.Compose(canvas)

	var all strings.Builder
	for y := 0; y < canvas.Height; y++ {
		all.WriteString(rowText(canvas, y))
		all.WriteByte('\n')
	}
	text := all.String()
	for _, want := range []string{"Command Palette", "Open File", "Toggle Theme", "Ctrl+O", "navigate"} {
		if !strings.Contains(text, want) {
			t.Fatalf("composed palette missing %q:\n%s", want, text)
		}
	}

	// Solid material must not attach glass options.
	p.Material = gfx.MaterialSolid
	if got := p.Layer(ctx, 80, 24, 50); got.Glass != nil {
		t.Fatal("MaterialSolid palette should not attach glass opts")
	}
}
