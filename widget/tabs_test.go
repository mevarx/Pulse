package widget

import (
	"strings"
	"testing"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

func tabsTestCtx(now time.Time) pulse.FrameContext {
	return pulse.FrameContext{
		Theme:  theme.Midnight(),
		Motion: term.MotionAuto,
		Now:    now,
		Width:  40,
		Height: 3,
	}
}

func rowText(buf *gfx.Buffer, y int) string {
	var b strings.Builder
	for x := 0; x < buf.Width; x++ {
		r := buf.At(x, y).Rune
		if r == 0 {
			r = ' '
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestTabsNavigationSelectionAndDisabledSkip(t *testing.T) {
	t.Parallel()

	base := time.Unix(1700000000, 0)
	ctx := tabsTestCtx(base)

	tabs := NewTabs("One", "Two", "Three")
	tabs.Items[1].Badge = "3"
	tabs.Items[2].Disabled = true

	var changes []int
	tabs.OnChange = func(i int) pulse.Cmd {
		changes = append(changes, i)
		return func() pulse.Msg { return i }
	}

	buf := gfx.NewBuffer(40, 2)
	tabs.Render(ctx, buf)
	text := rowText(buf, 0)
	for _, want := range []string{"One", "Two", "3", "Three"} {
		if !strings.Contains(text, want) {
			t.Fatalf("row 0 = %q, want it to contain %q", text, want)
		}
	}
	activeBg := ctx.Color(ctx.Theme.Tokens.Primary)
	if got := buf.At(0, 0).Style.Bg; got != activeBg {
		t.Fatalf("active tab pill bg = %v, want primary %v", got, activeBg)
	}
	if buf.At(0, 1).Rune != '━' {
		t.Fatalf("row 1 = %q, want active underline at x=0", rowText(buf, 1))
	}

	cmd := tabs.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRight}}, ctx)
	if tabs.Active != 1 {
		t.Fatalf("Active = %d after right, want 1", tabs.Active)
	}
	if cmd == nil || cmd() != 1 {
		t.Fatalf("OnChange cmd returned %v, want 1", cmd)
	}
	if !tabs.NeedsTick() {
		t.Fatal("expected sliding indicator transition to arm a tick")
	}

	// Next skips the disabled third tab and wraps to One.
	tabs.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRight}}, ctx)
	if tabs.Active != 0 {
		t.Fatalf("Active = %d after skipping disabled tab, want 0", tabs.Active)
	}
	if len(changes) != 2 || changes[0] != 1 || changes[1] != 0 {
		t.Fatalf("changes = %v, want [1 0]", changes)
	}

	// Digit jump, Home, End, and direct Select.
	tabs.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: '2'}}, ctx)
	if tabs.Active != 1 {
		t.Fatalf("Active = %d after '2', want 1", tabs.Active)
	}
	tabs.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyEnd}}, ctx)
	if tabs.Active != 1 {
		t.Fatalf("Active = %d after End with last tab disabled, want 1", tabs.Active)
	}
	tabs.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyHome}}, ctx)
	if tabs.Active != 0 {
		t.Fatalf("Active = %d after Home, want 0", tabs.Active)
	}
	if tabs.Select(2) {
		t.Fatal("Select must refuse a disabled tab")
	}
	if !tabs.Select(1) || tabs.Active != 1 {
		t.Fatalf("Select(1) failed, Active=%d", tabs.Active)
	}
	item, ok := tabs.ActiveTab()
	if !ok || item.Label != "Two" {
		t.Fatalf("ActiveTab = (%+v, %v), want Two", item, ok)
	}

	// Settle the transition via a tick.
	doneCtx := ctx
	doneCtx.Now = base.Add(tabs.Duration)
	tabs.Update(pulse.TickMsg{}, doneCtx)
	if tabs.NeedsTick() {
		t.Fatal("expected no tick once indicator transition completes")
	}
}

func TestTabsIndicatorSlidesAndReducedMotionSnaps(t *testing.T) {
	t.Parallel()

	base := time.Unix(1700000000, 0)
	ctx := tabsTestCtx(base)
	tabs := NewTabs("One", "Two")
	buf := gfx.NewBuffer(20, 2)

	tabs.Render(ctx, buf)
	if tabs.indicatorPos != 0 {
		t.Fatalf("initial indicatorPos = %v, want 0", tabs.indicatorPos)
	}

	tabs.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRight}}, ctx)
	mid := ctx
	mid.Now = base.Add(tabs.Duration / 2)
	tabs.Render(mid, buf)
	if tabs.indicatorPos <= 0 || tabs.indicatorPos >= 5 {
		t.Fatalf("mid-transition indicatorPos = %v, want between 0 and tab1 x=5", tabs.indicatorPos)
	}
	if !tabs.NeedsTick() {
		t.Fatal("expected transition active mid-flight")
	}

	end := ctx
	end.Now = base.Add(tabs.Duration)
	tabs.Render(end, buf)
	if tabs.indicatorPos != 5 {
		t.Fatalf("settled indicatorPos = %v, want 5", tabs.indicatorPos)
	}
	if got := rowText(buf, 1); !strings.HasPrefix(got, "─────") || buf.At(5, 1).Rune != '━' {
		t.Fatalf("settled underline = %q, want active accent at x=5", got)
	}

	// Reduced/off motion snaps instantly and arms no tick.
	offCtx := ctx
	offCtx.Motion = term.MotionOff
	tabs2 := NewTabs("One", "Two")
	tabs2.Render(offCtx, buf)
	tabs2.Update(pulse.KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRight}}, offCtx)
	if tabs2.NeedsTick() {
		t.Fatal("reduced motion must not arm indicator ticks")
	}
	tabs2.Render(offCtx, buf)
	if tabs2.indicatorPos != 5 {
		t.Fatalf("reduced-motion indicatorPos = %v, want 5", tabs2.indicatorPos)
	}
}

func TestTabsOverflowScrollingKeepsActiveVisible(t *testing.T) {
	t.Parallel()

	ctx := tabsTestCtx(time.Unix(1700000000, 0))
	tabs := NewTabs("Alpha", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot")
	buf := gfx.NewBuffer(24, 2)

	tabs.Render(ctx, buf)
	first := rowText(buf, 0)
	if !strings.Contains(first, "Alpha") {
		t.Fatalf("initial overflow row = %q, want Alpha visible", first)
	}
	if !strings.Contains(first, "›") {
		t.Fatalf("initial overflow row = %q, want right overflow indicator", first)
	}
	if strings.Contains(first, "‹") {
		t.Fatalf("initial overflow row = %q, should not show left indicator", first)
	}

	tabs.Select(5)
	tabs.Render(ctx, buf)
	last := rowText(buf, 0)
	if !strings.Contains(last, "Foxtrot") {
		t.Fatalf("scrolled overflow row = %q, want Foxtrot visible", last)
	}
	if !strings.Contains(last, "‹") {
		t.Fatalf("scrolled overflow row = %q, want left overflow indicator", last)
	}
	if strings.Contains(last, "›") {
		t.Fatalf("scrolled overflow row = %q, should not show right indicator at end", last)
	}
	if strings.Contains(last, "Alpha") {
		t.Fatalf("scrolled overflow row = %q, Alpha should be scrolled out", last)
	}
}

func TestTabsEmptyAndSetItemsClamp(t *testing.T) {
	t.Parallel()

	ctx := tabsTestCtx(time.Unix(1700000000, 0))
	var tabs Tabs
	buf := gfx.NewBuffer(10, 1)
	tabs.Render(ctx, buf) // must not panic on zero value
	if tabs.Next() || tabs.Prev() || tabs.Select(0) {
		t.Fatal("empty zero-value Tabs must not report selection changes")
	}
	if _, ok := tabs.ActiveTab(); ok {
		t.Fatal("empty Tabs should not return an active tab")
	}

	tabs.SetItems([]TabItem{{Label: "Only"}})
	if tabs.Active != 0 {
		t.Fatalf("Active = %d after SetItems, want 0", tabs.Active)
	}
	if added := tabs.Add("Second"); len(added.Items) != 2 {
		t.Fatalf("Add returned %d items, want 2", len(added.Items))
	}
	if !tabs.Next() || tabs.Active != 1 {
		t.Fatalf("Active = %d after Next, want 1", tabs.Active)
	}
	tabs.SetItems([]TabItem{{Label: "Fresh"}})
	if tabs.Active != 0 || len(tabs.Items) != 1 {
		t.Fatalf("SetItems did not clamp: Active=%d len=%d", tabs.Active, len(tabs.Items))
	}
}
