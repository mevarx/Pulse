package widget

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

func testCtx(now time.Time, animated bool) pulse.FrameContext {
	motion := term.MotionAuto
	if !animated {
		motion = term.MotionReduced
	}
	th := theme.Midnight()
	return pulse.FrameContext{
		Theme:       th,
		Motion:      motion,
		Now:         now,
		Width:       80,
		Height:      24,
		LayoutEpoch: 0,
		ThemeEpoch:  th.Epoch,
	}
}

func keyRune(r rune) pulse.KeyMsg {
	return pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: r}}
}

func keySpecial(k term.Key) pulse.KeyMsg {
	return pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: k}}
}

func TestTruncateWrapAndText(t *testing.T) {
	t.Parallel()

	if got := TruncateToWidth("hello", 10); got != "hello" {
		t.Fatalf("TruncateToWidth = %q, want hello", got)
	}
	if got := TruncateToWidth("hello world", 6); got != "hello…" || gfx.StringWidth(got) > 6 {
		t.Fatalf("TruncateToWidth = %q (w=%d), want hello…", got, gfx.StringWidth(got))
	}
	if got := TruncateToWidth("世界こんにちは", 5); gfx.StringWidth(got) > 5 || !strings.HasSuffix(got, "…") {
		t.Fatalf("wide TruncateToWidth = %q (w=%d)", got, gfx.StringWidth(got))
	}
	if got := TruncateToWidth("abc", 1); got != "…" {
		t.Fatalf("TruncateToWidth(maxW=1) = %q, want …", got)
	}
	if got := TruncateToWidth("abc", 0); got != "" {
		t.Fatalf("TruncateToWidth(maxW=0) = %q, want empty", got)
	}

	wrapped := WrapText("alpha beta gamma\n\nsupercalifragilistic", 10)
	want := []string{"alpha beta", "gamma", "", "supercalif", "ragilistic"}
	if len(wrapped) != len(want) {
		t.Fatalf("WrapText = %#v, want %#v", wrapped, want)
	}
	for i := range want {
		if wrapped[i] != want[i] {
			t.Fatalf("line %d = %q, want %q", i, wrapped[i], want[i])
		}
	}

	txt := NewText("hello world from pulse")
	txt.Bold = true
	buf := gfx.NewBuffer(11, 3)
	txt.Render(testCtx(time.Unix(1700000000, 0), true), buf)
	plain := buf.PlainText()
	if !strings.Contains(plain, "hello world") || !strings.Contains(plain, "from pulse") {
		t.Fatalf("Text render unexpected:\n%s", plain)
	}
	if buf.At(0, 0).Style.Attrs&gfx.AttrBold == 0 {
		t.Fatal("expected AttrBold on rendered Text")
	}
}

func TestSpinnerAndStatusBar(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	sp := NewSpinner("Thinking")
	sp.Start(t0)

	// Animated spinner renders gradient scramble + shimmer label.
	animBuf := gfx.NewBuffer(30, 1)
	sp.Render(testCtx(t0.Add(2*time.Second), true), animBuf)
	if !strings.Contains(animBuf.PlainText(), "Thinking") {
		t.Fatalf("animated Spinner missing label: %q", animBuf.PlainText())
	}
	// Gradient should produce distinct foreground colors across the scramble strip.
	if animBuf.At(0, 0).Style.Fg == animBuf.At(7, 0).Style.Fg {
		t.Fatal("animated Spinner should apply Blend1D gradient across scramble strip")
	}

	// Non-animated spinner falls back to deterministic static frame + "...".
	statBuf1 := gfx.NewBuffer(30, 1)
	statBuf2 := gfx.NewBuffer(30, 1)
	sp.Render(testCtx(t0, false), statBuf1)
	sp.Render(testCtx(t0.Add(3*time.Second), false), statBuf2)
	if statBuf1.PlainText() != statBuf2.PlainText() {
		t.Fatalf("static Spinner changed across time: %q vs %q", statBuf1.PlainText(), statBuf2.PlainText())
	}
	if !strings.Contains(statBuf1.PlainText(), "Thinking...") {
		t.Fatalf("static Spinner missing static ellipsis: %q", statBuf1.PlainText())
	}

	// StatusBar wide layout vs narrow squeeze.
	sb := NewStatusBar("READY", "claude-opus", "Pulse")
	sb.Metrics = "42 tok/s · midnight"
	wideBuf := gfx.NewBuffer(80, 1)
	sb.Render(testCtx(t0, true), wideBuf)
	widePlain := wideBuf.PlainText()
	for _, want := range []string{"READY", "claude-opus", "Pulse", "42 tok/s"} {
		if !strings.Contains(widePlain, want) {
			t.Fatalf("wide StatusBar missing %q: %q", want, widePlain)
		}
	}

	// Working state shows live shimmer label and survives narrow width without panicking.
	sb.Working = true
	sb.WorkingLabel = "Streaming"
	sb.WorkingSince = t0
	narrowBuf := gfx.NewBuffer(20, 1)
	sb.Render(testCtx(t0.Add(time.Second), true), narrowBuf)
	if narrowBuf.PlainText() == "" {
		t.Fatal("narrow StatusBar rendered blank")
	}
}

func TestToastSequenceAndContrast(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	toast := NewToast()
	if toast.Active() {
		t.Fatal("new Toast should be inactive")
	}

	seq1 := toast.Show(ToastInfo, "Saved file", t0, 2*time.Second)
	if !toast.Active() || toast.Seq() != seq1 {
		t.Fatalf("unexpected toast state after first Show")
	}

	// Show a newer toast; stale Expire(seq1) must NOT clear it!
	seq2 := toast.Show(ToastError, "Build failed", t0.Add(500*time.Millisecond), 3*time.Second)
	if seq2 <= seq1 || toast.Seq() != seq2 {
		t.Fatalf("expected strictly increasing seq: seq1=%d seq2=%d", seq1, seq2)
	}
	if toast.Expire(seq1) {
		t.Fatal("stale Expire(seq1) should return false")
	}
	if !toast.Active() || toast.Text() != "Build failed" || toast.Level() != ToastError {
		t.Fatalf("stale Expire damaged newer toast: active=%v text=%q", toast.Active(), toast.Text())
	}

	// Render checks badge text and WCAG contrast ink.
	buf := gfx.NewBuffer(40, 1)
	ctx := testCtx(t0.Add(time.Second), true)
	toast.Render(ctx, buf)
	plain := buf.PlainText()
	if !strings.Contains(plain, "ERR") || !strings.Contains(plain, "Build failed") {
		t.Fatalf("Toast render unexpected: %q", plain)
	}
	badgeCell := buf.At(1, 0)
	if cr := gfx.ContrastRatio(badgeCell.Style.Fg, badgeCell.Style.Bg); cr < 4.5 {
		t.Fatalf("Toast badge contrast ratio = %.2f, want >= 4.5", cr)
	}

	// Tick before expiry keeps active; tick at/after expiry clears it.
	if !toast.Tick(t0.Add(3 * time.Second)) {
		t.Fatal("toast should still be active before TTL")
	}
	if toast.Tick(t0.Add(3500 * time.Millisecond)) {
		t.Fatal("toast should expire at TTL")
	}
	if toast.Active() {
		t.Fatal("toast should be inactive after expiry")
	}

	// Matching Expire clears active toast.
	seq3 := toast.Show(ToastOK, "Done", t0, time.Second)
	if !toast.Expire(seq3) || toast.Active() {
		t.Fatal("Expire(seq3) should dismiss active toast")
	}
}

func TestTextInputEditingPasteAndHistory(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	ti := NewTextInput()
	ti.Placeholder = "Ask anything..."

	// Unfocused input ignores typing.
	ti.Update(keyRune('x'), ctx)
	if ti.Value() != "" {
		t.Fatalf("unfocused input accepted key: %q", ti.Value())
	}

	ti.Focus()
	// Insert UTF-8 runes, move cursor, delete/backspace.
	for _, r := range "héllo 世界" {
		ti.Update(keyRune(r), ctx)
	}
	if ti.Value() != "héllo 世界" {
		t.Fatalf("Value() = %q, want héllo 世界", ti.Value())
	}

	ti.Update(keySpecial(term.KeyLeft), ctx)
	ti.Update(keySpecial(term.KeyBackspace), ctx) // deletes '世'
	if ti.Value() != "héllo 界" {
		t.Fatalf("after Left+Backspace: %q", ti.Value())
	}
	ti.Update(keySpecial(term.KeyHome), ctx)
	ti.Update(keySpecial(term.KeyDelete), ctx) // deletes 'h'
	if ti.Value() != "éllo 界" {
		t.Fatalf("after Home+Delete: %q", ti.Value())
	}
	ti.Update(keySpecial(term.KeyEnd), ctx)
	ti.Update(pulse.PasteMsg{PasteEvent: term.PasteEvent{Text: "!\nnext"}}, ctx)
	if ti.Value() != "éllo 界! next" {
		t.Fatalf("after Paste: %q", ti.Value())
	}

	// Prompt history recall with draft preservation.
	ti.AddHistory("first command")
	ti.AddHistory("second command")
	ti.SetValue("draft")

	ti.Update(keySpecial(term.KeyUp), ctx)
	if ti.Value() != "second command" {
		t.Fatalf("first Up = %q, want second command", ti.Value())
	}
	ti.Update(keySpecial(term.KeyUp), ctx)
	if ti.Value() != "first command" {
		t.Fatalf("second Up = %q, want first command", ti.Value())
	}
	ti.Update(keySpecial(term.KeyDown), ctx)
	if ti.Value() != "second command" {
		t.Fatalf("first Down = %q, want second command", ti.Value())
	}
	ti.Update(keySpecial(term.KeyDown), ctx)
	if ti.Value() != "draft" {
		t.Fatalf("second Down = %q, want restored draft", ti.Value())
	}

	buf := gfx.NewBuffer(20, 1)
	ti.Render(ctx, buf)
	if !strings.Contains(buf.PlainText(), "> draft") {
		t.Fatalf("TextInput render = %q, want '> draft'", buf.PlainText())
	}
}

func TestFilterListFilteringNavigationAndClamping(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	items := []ListItem{
		{ID: "toggle-sidebar", Title: "Toggle Sidebar", Description: "Show or hide sidebar"},
		{ID: "switch-theme", Title: "Switch Theme", Description: "Cycle built-in theme"},
		{ID: "simulate-stream", Title: "Simulate Stream", Description: "Run streaming tokens"},
		{ID: "trigger-approval", Title: "Trigger Approval", Description: "Open preemptive modal"},
		{ID: "quit", Title: "Quit", Description: "Exit application"},
	}
	fl := NewFilterList(items)

	// Render into a 4-row buffer (1 filter row + 3 list rows) to test window clamping.
	buf := gfx.NewBuffer(40, 4)
	fl.Render(ctx, buf)

	// Down / PgDn navigation & clamping.
	fl.Update(keySpecial(term.KeyDown), ctx)
	if sel, ok := fl.Selected(); !ok || sel.ID != "switch-theme" {
		t.Fatalf("after Down selected = %+v, ok=%v", sel, ok)
	}
	fl.Update(keySpecial(term.KeyPgDn), ctx)
	if sel, ok := fl.Selected(); !ok || sel.ID != "quit" {
		t.Fatalf("after PgDn selected = %+v, ok=%v", sel, ok)
	}
	fl.Render(ctx, buf)
	if !strings.Contains(buf.PlainText(), "▸ Quit") {
		t.Fatalf("scrolled FilterList missing selected Quit:\n%s", buf.PlainText())
	}

	// Live filter typing narrows results and resets selection safely.
	for _, r := range "theme" {
		fl.Update(keyRune(r), ctx)
	}
	if len(fl.Filtered()) != 1 {
		t.Fatalf("filtered len = %d, want 1", len(fl.Filtered()))
	}
	if sel, ok := fl.Selected(); !ok || sel.ID != "switch-theme" {
		t.Fatalf("filtered selected = %+v, ok=%v", sel, ok)
	}

	// Clear filter and test BlurFilter + j/k vim navigation.
	fl.SetFilter("")
	fl.BlurFilter()
	fl.Update(keyRune('j'), ctx)
	if fl.SelectedIndex() != 1 {
		t.Fatalf("j navigation SelectedIndex = %d, want 1", fl.SelectedIndex())
	}
	fl.Update(keyRune('k'), ctx)
	if fl.SelectedIndex() != 0 {
		t.Fatalf("k navigation SelectedIndex = %d, want 0", fl.SelectedIndex())
	}
}

func TestViewportCachingScrollGroupsAndEpochs(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	vp := NewViewport[int]()

	makeItems := func(n int) []ViewportItem[int] {
		out := make([]ViewportItem[int], n)
		for i := 0; i < n; i++ {
			id := i
			grp := ""
			if i == 1 || i == 2 {
				grp = "exploration"
			}
			out[i] = ViewportItem[int]{
				Key:     id,
				GroupID: grp,
				Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
					b := gfx.NewBuffer(width, 2)
					b.WriteString(0, 0, fmt.Sprintf("block-%d-line-0-abcdef", id), ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase))
					b.WriteString(0, 1, fmt.Sprintf("block-%d-line-1", id), ctx.Style(ctx.Theme.Tokens.FgSubtle, ctx.Theme.Tokens.BgBase))
					return b
				},
			}
		}
		return out
	}

	vp.SetItems(makeItems(5))
	buf := gfx.NewBuffer(30, 4)

	// First render builds all 5 items and pins to bottom (sticky AtBottom).
	vp.Render(ctx, buf)
	if vp.Renders() != 5 {
		t.Fatalf("first render count = %d, want 5", vp.Renders())
	}
	if !vp.AtBottom() {
		t.Fatal("new Viewport should start AtBottom()")
	}
	if !strings.Contains(buf.PlainText(), "block-4-line-1") {
		t.Fatalf("expected sticky bottom to show last block:\n%s", buf.PlainText())
	}

	// Second render with identical width & epochs hits cache (0 new renders).
	vp.Render(ctx, buf)
	if vp.Renders() != 5 {
		t.Fatalf("cached render count = %d, want 5", vp.Renders())
	}

	// Collapse group "exploration" (items 1 & 2): renders 1 group summary, does NOT evict child slots!
	if !vp.ToggleGroup("exploration") {
		t.Fatal("ToggleGroup should return true when collapsed")
	}
	vp.Render(ctx, buf)
	rendersAfterCollapse := vp.Renders()
	if rendersAfterCollapse != 6 {
		t.Fatalf("renders after collapse = %d, want 6", rendersAfterCollapse)
	}

	// Expand group again: child slots 1 & 2 must be cache hits (0 extra renders)!
	if vp.ToggleGroup("exploration") {
		t.Fatal("second ToggleGroup should return false when expanded")
	}
	vp.Render(ctx, buf)
	if vp.Renders() != rendersAfterCollapse {
		t.Fatalf("expanding group caused child re-renders: got %d, want %d", vp.Renders(), rendersAfterCollapse)
	}

	// Mouse wheel up scrolls by 3 lines and disengages AtBottom.
	vp.Update(pulse.MouseMsg{MouseEvent: term.MouseEvent{Button: term.MouseButtonWheelUp, Action: term.MouseActionWheel}}, ctx)
	if vp.AtBottom() {
		t.Fatal("scrolling up should disengage AtBottom")
	}
	if vp.ScrollY() != 3 { // totalHeight=10, height=4 -> maxScroll=6, 6-3=3
		t.Fatalf("ScrollY after wheel up = %d, want 3", vp.ScrollY())
	}

	// Horizontal scroll shifts rendered text cleanly.
	vp.GotoTop()
	vp.SetHOffset(6)
	vp.Render(ctx, buf)
	if !strings.HasPrefix(strings.Split(buf.PlainText(), "\n")[0], "0-line-0") {
		t.Fatalf("horizontal offset render unexpected:\n%s", buf.PlainText())
	}

	// ThemeEpoch bump triggers cache Invalidate() and re-renders all 5 items.
	ctx.ThemeEpoch++
	vp.Render(ctx, buf)
	if vp.Renders() != rendersAfterCollapse+5 {
		t.Fatalf("ThemeEpoch bump renders = %d, want %d", vp.Renders(), rendersAfterCollapse+5)
	}

	// LayoutEpoch bump triggers cache Invalidate() as well.
	beforeLayout := vp.Renders()
	ctx.LayoutEpoch++
	vp.Render(ctx, buf)
	if vp.Renders() != beforeLayout+5 {
		t.Fatalf("LayoutEpoch bump renders = %d, want %d", vp.Renders(), beforeLayout+5)
	}

	// Width change triggers Reset(width) and re-renders.
	beforeResize := vp.Renders()
	wideBuf := gfx.NewBuffer(40, 4)
	vp.Render(ctx, wideBuf)
	if vp.Renders() != beforeResize+5 {
		t.Fatalf("Resize renders = %d, want %d", vp.Renders(), beforeResize+5)
	}
}

func TestModalAndApprovalModalPreemptWithGrace(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	ctx := testCtx(t0, true)

	// Oversized Modal clamps safely via CenterRect with DimBackdrop=true.
	m := NewModal("Command Palette", 120, 40)
	layer := m.Layer(ctx, 40, 12, 10, func(ctx pulse.FrameContext, inner gfx.SubView) {
		inner.WriteString(0, 0, "hello modal", ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgElevated))
	})
	if !layer.DimBackdrop || layer.X != 0 || layer.Y != 0 || layer.Buf.Width != 40 || layer.Buf.Height != 12 {
		t.Fatalf("oversized Modal layer did not clamp cleanly: %+v (%dx%d)", layer, layer.Buf.Width, layer.Buf.Height)
	}
	if !strings.Contains(layer.Buf.PlainText(), "Command Palette") || !strings.Contains(layer.Buf.PlainText(), "hello modal") {
		t.Fatalf("Modal render missing title or body:\n%s", layer.Buf.PlainText())
	}

	// ApprovalModal has PriorityPreempt, absorbs keys during InputGrace, and defaults to Deny on Enter/Esc/N.
	var gotDecision ApprovalDecision
	am := NewApprovalModal("approve-rm", "Confirm Command", "Allow running `rm -rf build/`?", t0)
	am.OnDecision = func(d ApprovalDecision) pulse.Cmd {
		gotDecision = d
		return nil
	}

	if am.Priority() != pulse.PriorityPreempt {
		t.Fatalf("ApprovalModal priority = %v, want PriorityPreempt", am.Priority())
	}

	// Immediate 'y' inside 425ms InputGrace must be absorbed (never approves!).
	_, handled := am.Update(keyRune('y'), testCtx(t0.Add(100*time.Millisecond), true))
	if !handled {
		t.Fatal("ApprovalModal must consume keys during InputGrace")
	}
	if am.Resolved() || am.Decision() != DecisionPending || gotDecision != DecisionPending {
		t.Fatalf("InputGrace failed to absorb early 'y': decision=%v", am.Decision())
	}

	// Render while grace is active should display grace indicator.
	screen := gfx.NewBuffer(80, 20)
	am.Render(testCtx(t0.Add(200*time.Millisecond), true), screen)
	if !strings.Contains(screen.PlainText(), "Confirm Command") {
		t.Fatalf("ApprovalModal render missing title:\n%s", screen.PlainText())
	}
	if screen.At(0, 0).Style.Attrs&gfx.AttrDim == 0 {
		t.Fatal("ApprovalModal should dim backdrop cells outside modal")
	}

	// After quiet window elapses from last key (100ms + 425ms = 525ms), Enter triggers danger-biased default Deny.
	_, handled = am.Update(keySpecial(term.KeyEnter), testCtx(t0.Add(600*time.Millisecond), true))
	if !handled || !am.Resolved() || am.Decision() != DecisionDeny || gotDecision != DecisionDeny {
		t.Fatalf("Enter should resolve to default DecisionDeny, got %v (handled=%v)", am.Decision(), handled)
	}

	// Verify 'y' and 'a' after grace elapses.
	amYes := NewApprovalModal("approve-2", "Confirm", "Run test?", t0)
	amYes.Update(keyRune('y'), testCtx(t0.Add(500*time.Millisecond), true))
	if amYes.Decision() != DecisionApprove {
		t.Fatalf("'y' decision = %v, want DecisionApprove", amYes.Decision())
	}

	amAlways := NewApprovalModal("approve-3", "Confirm", "Run test?", t0)
	amAlways.Update(keyRune('a'), testCtx(t0.Add(500*time.Millisecond), true))
	if amAlways.Decision() != DecisionApproveAlways {
		t.Fatalf("'a' decision = %v, want DecisionApproveAlways", amAlways.Decision())
	}
}

func TestModalAndApprovalModalMaterials(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	ctx := testCtx(t0, true)
	ctx.Theme = theme.Midnight()
	ctx.ThemeEpoch = ctx.Theme.Epoch

	materials := []gfx.Material{
		gfx.MaterialSolid,
		gfx.MaterialClear,
		gfx.MaterialBlurred,
		gfx.MaterialGlass,
	}

	for _, mat := range materials {
		mat := mat
		t.Run("Modal_"+mat.String(), func(t *testing.T) {
			t.Parallel()

			// Prepare a colorful backdrop with text so translucent materials blend against it.
			screen := gfx.NewBuffer(60, 16)
			backdropBg := gfx.RGB(40, 80, 130)
			screen.FillRect(0, 0, 60, 16, '·', gfx.Style{Fg: gfx.RGB(180, 200, 220), Bg: backdropBg})

			m := NewModal("Palette", 36, 10)
			m.Material = mat
			layer := m.Layer(ctx, 60, 16, 10, func(ctx pulse.FrameContext, inner gfx.SubView) {
				var bg theme.Color
				if mat == gfx.MaterialSolid {
					bg = ctx.Theme.Tokens.BgElevated
				}
				inner.WriteString(1, 1, "Glass body", ctx.Style(ctx.Theme.Tokens.FgBase, bg))
			})

			if mat == gfx.MaterialSolid {
				if layer.Glass != nil {
					t.Fatalf("MaterialSolid should leave Layer.Glass nil, got %+v", layer.Glass)
				}
			} else {
				if layer.Glass == nil || layer.Glass.Material != mat {
					t.Fatalf("Layer.Glass = %+v, want material %v", layer.Glass, mat)
				}
				// Interior background cells in modalBuf must stay transparent (ColorNone).
				if c := layer.Buf.At(2, 4); c.Style.Bg.Kind != gfx.ColorNone {
					t.Fatalf("expected transparent modal interior Bg for %v, got %+v", mat, c.Style.Bg)
				}
			}

			var comp gfx.Compositor
			comp.Add(layer)
			comp.Compose(screen)

			plain := screen.PlainText()
			if !strings.Contains(plain, "Palette") || !strings.Contains(plain, "Glass body") {
				t.Fatalf("%v composited screen missing modal content:\n%s", mat, plain)
			}

			// Verify translucent materials preserve underlying backdrop rune through empty interior
			// and apply Tahoe corner-light border + multiplicative drop shadow.
			if mat != gfx.MaterialSolid {
				emptyCell := screen.At(layer.X+3, layer.Y+5)
				if emptyCell.Rune != '·' {
					t.Fatalf("%v empty interior overwrote backdrop rune: got %q, want '·'", mat, emptyCell.Rune)
				}
				if emptyCell.Style.Bg == backdropBg {
					t.Fatalf("%v interior Bg did not blend/tint backdrop color", mat)
				}
				// Multiplicative shadow cell to the right of the modal must be darker than backdropBg.
				shadowCell := screen.At(layer.X+layer.Buf.Width, layer.Y+2)
				if shadowCell.Style.Bg.RelativeLuminance() >= backdropBg.RelativeLuminance() {
					t.Fatalf("%v shadow cell was not darkened: shadow=%+v backdrop=%+v", mat, shadowCell.Style.Bg, backdropBg)
				}
				// Tahoe border TL corner should be brighter than TR corner.
				tl := screen.At(layer.X, layer.Y).Style.Fg.RelativeLuminance()
				tr := screen.At(layer.X+layer.Buf.Width-1, layer.Y).Style.Fg.RelativeLuminance()
				if tl <= tr {
					t.Fatalf("%v Tahoe border TL lum (%v) should exceed TR lum (%v)", mat, tl, tr)
				}
			}
		})

		t.Run("ApprovalModal_"+mat.String(), func(t *testing.T) {
			t.Parallel()

			screen := gfx.NewBuffer(70, 16)
			screen.FillRect(0, 0, 70, 16, 'x', gfx.Style{Fg: gfx.RGB(140, 160, 190), Bg: gfx.RGB(30, 50, 80)})

			am := NewApprovalModal("app-"+mat.String(), "Approve Action", "Run command?", t0)
			am.Material = mat

			layer := am.Layer(ctx, 70, 16, 100)
			if mat == gfx.MaterialSolid && layer.Glass != nil {
				t.Fatal("ApprovalModal MaterialSolid should leave Layer.Glass nil")
			}
			if mat != gfx.MaterialSolid && (layer.Glass == nil || layer.Glass.Material != mat) {
				t.Fatalf("ApprovalModal Layer.Glass = %+v, want %v", layer.Glass, mat)
			}

			am.Render(testCtx(t0.Add(600*time.Millisecond), true), screen)
			plain := screen.PlainText()
			if !strings.Contains(plain, "Approve Action") || !strings.Contains(plain, "Run command?") || !strings.Contains(plain, "[N/Esc] Deny") {
				t.Fatalf("ApprovalModal(%v) render missing expected content:\n%s", mat, plain)
			}
		})
	}
}

func TestDiffViewTwoBandTinting(t *testing.T) {
	t.Parallel()

	diff := strings.Join([]string{
		"--- a/main.go",
		"+++ b/main.go",
		"@@ -10,3 +10,3 @@ func main()",
		" fmt.Println(\"start\")",
		"-fmt.Println(\"old\")",
		"+fmt.Println(\"new\")",
	}, "\n")

	dv := NewDiffView(diff)
	if dv.Height() != 6 {
		t.Fatalf("DiffView.Height() = %d, want 6", dv.Height())
	}

	ctx := testCtx(time.Unix(1700000000, 0), true)
	buf := gfx.NewBuffer(50, 6)
	dv.Render(ctx, buf)

	tok := ctx.Theme.Tokens
	// Row 4 is delete ('-'): gutter uses DiffDeleteGutterBg, body uses DiffDeleteBg.
	delGutter := buf.At(0, 4).Style.Bg
	delBody := buf.At(12, 4).Style.Bg
	if delGutter != ctx.Color(tok.DiffDeleteGutterBg) {
		t.Fatalf("delete gutter bg = %+v, want %+v", delGutter, ctx.Color(tok.DiffDeleteGutterBg))
	}
	if delBody != ctx.Color(tok.DiffDeleteBg) {
		t.Fatalf("delete body bg = %+v, want %+v", delBody, ctx.Color(tok.DiffDeleteBg))
	}

	// Row 5 is insert ('+'): gutter uses DiffInsertGutterBg, body uses DiffInsertBg.
	insGutter := buf.At(0, 5).Style.Bg
	insBody := buf.At(12, 5).Style.Bg
	if insGutter != ctx.Color(tok.DiffInsertGutterBg) {
		t.Fatalf("insert gutter bg = %+v, want %+v", insGutter, ctx.Color(tok.DiffInsertGutterBg))
	}
	if insBody != ctx.Color(tok.DiffInsertBg) {
		t.Fatalf("insert body bg = %+v, want %+v", insBody, ctx.Color(tok.DiffInsertBg))
	}

	plain := buf.PlainText()
	if !strings.Contains(plain, `fmt.Println("old")`) || !strings.Contains(plain, `fmt.Println("new")`) {
		t.Fatalf("DiffView plain text missing lines:\n%s", plain)
	}
}
