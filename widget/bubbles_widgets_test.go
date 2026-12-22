package widget

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

func widgetTestCtx(now time.Time, w, h int, motion term.MotionPolicy) pulse.FrameContext {
	return pulse.FrameContext{
		Theme:      theme.Midnight(),
		Caps:       term.Caps{IsTTY: true},
		Motion:     motion,
		Now:        now,
		Width:      w,
		Height:     h,
		ThemeEpoch: 1,
	}
}

func TestProgressBarEasingClampingAndIndeterminate(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	p := NewProgressBar()
	p.Label = "Build"
	p.Detail = "ETA 4s"

	// NaN and out-of-range values clamp safely.
	p.SetPercent(math.NaN())
	if p.Percent() != 0 {
		t.Fatalf("NaN percent = %v, want 0", p.Percent())
	}
	p.SetPercent(2.5)
	if p.Percent() != 1 {
		t.Fatalf("clamped >1 percent = %v, want 1", p.Percent())
	}
	p.SetPercent(-0.4)
	if p.Percent() != 0 || p.NeedsTick() {
		t.Fatalf("after SetPercent(-0.4): percent=%v needsTick=%v", p.Percent(), p.NeedsTick())
	}

	// Animated transition runs until Duration completes, then clears NeedsTick.
	p.Duration = 200 * time.Millisecond
	p.AnimateTo(0.8, t0, true)
	if !p.NeedsTick() {
		t.Fatal("expected NeedsTick() == true during active transition")
	}
	p.Update(nil, widgetTestCtx(t0.Add(60*time.Millisecond), 50, 1, term.MotionAuto))
	if p.DisplayPercent() <= 0 || p.DisplayPercent() >= 0.8 {
		t.Fatalf("expected eased mid-transition value in (0, 0.8), got %v", p.DisplayPercent())
	}
	p.Update(nil, widgetTestCtx(t0.Add(250*time.Millisecond), 50, 1, term.MotionAuto))
	if p.NeedsTick() || p.DisplayPercent() != 0.8 {
		t.Fatalf("expected settled transition at 0.8: shown=%v needsTick=%v", p.DisplayPercent(), p.NeedsTick())
	}

	// Reduced motion snaps immediately with zero ticks.
	p.AnimateTo(0.25, t0, false)
	if p.NeedsTick() || p.DisplayPercent() != 0.25 {
		t.Fatalf("reduced motion should snap immediately: shown=%v needsTick=%v", p.DisplayPercent(), p.NeedsTick())
	}

	// Render across all 4 styles and indeterminate mode.
	for _, st := range []ProgressStyle{ProgressSmooth, ProgressHalfBlock, ProgressLine, ProgressSolid} {
		p.Style = st
		p.Indeterminate = false
		p.SetPercent(0.63)
		buf := gfx.NewBuffer(48, 1)
		p.Render(widgetTestCtx(t0, 48, 1, term.MotionAuto), buf)
		if !strings.Contains(buf.PlainText(), "63%") {
			t.Fatalf("style %s missing percentage in %q", st, buf.PlainText())
		}
	}

	p.Indeterminate = true
	if !p.NeedsTick() {
		t.Fatal("expected indeterminate bar to report NeedsTick() == true")
	}
	b0 := gfx.NewBuffer(40, 1)
	b1 := gfx.NewBuffer(40, 1)
	p.Render(widgetTestCtx(t0, 40, 1, term.MotionAuto), b0)
	p.Render(widgetTestCtx(t0.Add(200*time.Millisecond), 40, 1, term.MotionAuto), b1)
	if b0.PlainText() == b1.PlainText() {
		t.Fatal("expected indeterminate shimmer sweep to advance across ticks")
	}
}

func TestHelpBarKeyMapCompactTruncationAndGlassLayer(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	km := pulse.NewKeyMap(
		pulse.Binding{Context: "app", Keys: []string{"j", "down"}, Action: "down", Help: "Move down"},
		pulse.Binding{Context: "app", Keys: []string{"k", "up"}, Action: "up", Help: "Move up"},
		pulse.Binding{Context: "app", Keys: []string{"?"}, Action: "help", Help: "Toggle shortcuts"},
		pulse.Binding{Context: "app", Keys: []string{"q"}, Action: "quit", Help: "Quit application"},
	)

	hb := NewHelpBar()
	hb.SetFromKeyMap(km, "app")
	if len(hb.Items) != 4 {
		t.Fatalf("got %d help items from KeyMap, want 4", len(hb.Items))
	}

	// Wide compact bar shows all items; narrow bar truncates cleanly with ellipsis.
	wide := gfx.NewBuffer(100, 1)
	hb.Render(widgetTestCtx(t0, 100, 1, term.MotionAuto), wide)
	if !strings.Contains(wide.PlainText(), "Move down") || !strings.Contains(wide.PlainText(), "Quit application") {
		t.Fatalf("wide help bar missing items: %q", wide.PlainText())
	}

	narrow := gfx.NewBuffer(32, 1)
	hb.Render(widgetTestCtx(t0, 32, 1, term.MotionAuto), narrow)
	if !strings.Contains(narrow.PlainText(), "…") {
		t.Fatalf("narrow help bar should truncate with ellipsis: %q", narrow.PlainText())
	}

	// Floating Liquid Glass cheat-sheet layer renders with MaterialGlass.
	layer := hb.Layer(widgetTestCtx(t0, 80, 24, term.MotionAuto), 80, 24, 50)
	if layer.Glass == nil || layer.Glass.Material != gfx.MaterialGlass {
		t.Fatalf("expected MaterialGlass on HelpBar.Layer, got %+v", layer.Glass)
	}
	if layer.Buf == nil || !strings.Contains(layer.Buf.PlainText(), "Keyboard Shortcuts") {
		t.Fatalf("HelpBar.Layer missing title")
	}
}

func TestPaginatorBoundsNavigationAndStyles(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	p := NewPaginator(4)
	if got := p.SetTotalItems(10); got != 3 {
		t.Fatalf("SetTotalItems(10) = %d, want 3", got)
	}
	s, e := p.GetSliceBounds(10)
	if s != 0 || e != 4 || p.ItemsOnPage(10) != 4 {
		t.Fatalf("page 0 bounds = [%d,%d), want [0,4)", s, e)
	}
	p.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: 'l'}}, widgetTestCtx(t0, 40, 1, term.MotionAuto))
	p.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: 'l'}}, widgetTestCtx(t0, 40, 1, term.MotionAuto))
	if !p.OnLastPage() || p.ItemsOnPage(10) != 2 {
		t.Fatalf("last page = %d items=%d, want page=2 items=2", p.Page, p.ItemsOnPage(10))
	}

	for _, st := range []PaginatorStyle{PaginatorDots, PaginatorArabic, PaginatorBar} {
		p.Style = st
		buf := gfx.NewBuffer(24, 1)
		p.Render(widgetTestCtx(t0, 24, 1, term.MotionAuto), buf)
		if strings.TrimSpace(buf.PlainText()) == "" {
			t.Fatalf("paginator style %s rendered empty", st)
		}
	}
}

func TestStopwatchAndTimerDeterministicClock(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	sw := NewStopwatch("Build")
	if sw.NeedsTick() {
		t.Fatal("paused stopwatch must not need ticks")
	}
	sw.Start(t0)
	if !sw.NeedsTick() {
		t.Fatal("running stopwatch must need ticks")
	}
	lap := sw.Lap(t0.Add(1500 * time.Millisecond))
	if lap != 1500*time.Millisecond || len(sw.Laps()) != 1 {
		t.Fatalf("lap = %v len=%d, want 1.5s len=1", lap, len(sw.Laps()))
	}
	sw.Stop(t0.Add(3200 * time.Millisecond))
	if sw.NeedsTick() || sw.Elapsed(t0.Add(10*time.Second)) != 3200*time.Millisecond {
		t.Fatalf("stopped stopwatch drifted: elapsed=%v needsTick=%v", sw.Elapsed(t0.Add(10*time.Second)), sw.NeedsTick())
	}
	swBuf := gfx.NewBuffer(40, 1)
	sw.Render(widgetTestCtx(t0, 40, 1, term.MotionAuto), swBuf)
	if !strings.Contains(swBuf.PlainText(), "00:03.2") {
		t.Fatalf("stopwatch render = %q, want 00:03.2", swBuf.PlainText())
	}

	fired := 0
	tm := NewTimer("Deploy", 5*time.Second)
	tm.OnTimeout = func() pulse.Cmd {
		fired++
		return nil
	}
	tm.Start(t0)
	tm.Update(nil, widgetTestCtx(t0.Add(3*time.Second), 48, 1, term.MotionAuto))
	if tm.Remaining(t0.Add(3*time.Second)) != 2*time.Second || fired != 0 {
		t.Fatalf("mid timer rem=%v fired=%d", tm.Remaining(t0.Add(3*time.Second)), fired)
	}
	tm.Update(nil, widgetTestCtx(t0.Add(6*time.Second), 48, 1, term.MotionAuto))
	tm.Update(nil, widgetTestCtx(t0.Add(7*time.Second), 48, 1, term.MotionAuto))
	if fired != 1 || tm.NeedsTick() || !tm.TimedOut(t0.Add(6*time.Second)) {
		t.Fatalf("expired timer fired=%d needsTick=%v timedOut=%v", fired, tm.NeedsTick(), tm.TimedOut(t0.Add(6*time.Second)))
	}
	tmBuf := gfx.NewBuffer(48, 1)
	tm.Render(widgetTestCtx(t0.Add(6*time.Second), 48, 1, term.MotionAuto), tmBuf)
	if !strings.Contains(tmBuf.PlainText(), "DONE") {
		t.Fatalf("expired timer render missing DONE: %q", tmBuf.PlainText())
	}
}

func TestFilePickerNavigationFilterHiddenAndSelect(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".secret"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "inside.go"), []byte("package sub"), 0o644); err != nil {
		t.Fatal(err)
	}

	t0 := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	ctx := widgetTestCtx(t0, 68, 12, term.MotionAuto)

	fp := NewFilePicker(root)
	fp.SetAllowedTypes(".go")

	buf := gfx.NewBuffer(68, 12)
	fp.Render(ctx, buf)
	plain := buf.PlainText()
	if !strings.Contains(plain, "sub/") || !strings.Contains(plain, "alpha.go") {
		t.Fatalf("expected sub/ and alpha.go in FilePicker:\n%s", plain)
	}
	if strings.Contains(plain, ".secret") {
		t.Fatalf("expected hidden file .secret hidden by default:\n%s", plain)
	}

	// Toggle hidden files with '.'.
	fp.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: '.'}}, ctx)
	fp.Render(ctx, buf)
	if !strings.Contains(buf.PlainText(), ".secret") {
		t.Fatalf("expected .secret visible after '.' toggle:\n%s", buf.PlainText())
	}

	// Live filter with '/'.
	fp.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: '/'}}, ctx)
	for _, r := range "alpha" {
		fp.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: r}}, ctx)
	}
	fp.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyEnter}}, ctx)
	if e, ok := fp.Highlighted(); !ok || e.Name != "alpha.go" {
		t.Fatalf("filtered highlight = %+v ok=%v, want alpha.go", e, ok)
	}
	fp.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyEnter}}, ctx)
	if !strings.HasSuffix(fp.SelectedPath, "alpha.go") {
		t.Fatalf("SelectedPath = %q, want alpha.go", fp.SelectedPath)
	}

	if got := FormatByteSize(1536); got != "1.5 KB" {
		t.Fatalf("FormatByteSize(1536) = %q, want 1.5 KB", got)
	}
}
