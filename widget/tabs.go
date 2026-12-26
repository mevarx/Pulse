package widget

import (
	"math"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// TabItem is one entry rendered by Tabs.
type TabItem struct {
	Label    string
	Badge    string
	Disabled bool
}

// Tabs is a themed, keyboard-navigable tab bar with optional badges, disabled
// tabs, horizontal overflow scrolling with edge indicators, and a Fluent
// cubic-bezier sliding accent indicator. It arms zero idle ticks once the
// indicator transition settles.
type Tabs struct {
	Items    []TabItem
	Active   int
	ShowLine bool
	Duration time.Duration

	// OnChange fires whenever Update selects a different active tab.
	OnChange func(index int) pulse.Cmd

	viewportStart int
	indicatorPos  float64
	tr            clock.Transition
	trFrom        float64
	trTo          float64
	curve         clock.Curve
}

var _ pulse.Component = (*Tabs)(nil)

// NewTabs constructs a tab bar from labels with animated underline and
// zero-idle-tick defaults.
func NewTabs(labels ...string) *Tabs {
	items := make([]TabItem, len(labels))
	for i, l := range labels {
		items[i] = TabItem{Label: l}
	}
	return &Tabs{
		Items:    items,
		ShowLine: true,
		Duration: 180 * time.Millisecond,
		curve:    clock.FluentOut,
	}
}

// Add appends a tab and returns t for chaining.
func (t *Tabs) Add(label string) *Tabs {
	t.Items = append(t.Items, TabItem{Label: label})
	return t
}

// SetItems replaces the tab list and clamps Active to an enabled tab.
func (t *Tabs) SetItems(items []TabItem) {
	t.Items = make([]TabItem, len(items))
	copy(t.Items, items)
	t.clampActive()
}

func (t *Tabs) clampActive() {
	if len(t.Items) == 0 {
		t.Active = 0
		t.viewportStart = 0
		return
	}
	if t.Active < 0 {
		t.Active = 0
	}
	if t.Active >= len(t.Items) {
		t.Active = len(t.Items) - 1
	}
	if t.Items[t.Active].Disabled {
		for i, it := range t.Items {
			if !it.Disabled {
				t.Active = i
				break
			}
		}
	}
}

// Select activates index without firing OnChange. It returns false when index
// is out of range, disabled, or already active.
func (t *Tabs) Select(index int) bool {
	if index < 0 || index >= len(t.Items) || t.Items[index].Disabled || index == t.Active {
		return false
	}
	t.Active = index
	return true
}

// Next moves to the next enabled tab, wrapping around. It returns true when
// the active tab changed.
func (t *Tabs) Next() bool {
	n := len(t.Items)
	if n == 0 {
		return false
	}
	for step := 1; step <= n; step++ {
		i := (t.Active + step) % n
		if !t.Items[i].Disabled {
			return t.Select(i)
		}
	}
	return false
}

// Prev moves to the previous enabled tab, wrapping around. It returns true
// when the active tab changed.
func (t *Tabs) Prev() bool {
	n := len(t.Items)
	if n == 0 {
		return false
	}
	for step := 1; step <= n; step++ {
		i := ((t.Active-step)%n + n) % n
		if !t.Items[i].Disabled {
			return t.Select(i)
		}
	}
	return false
}

// ActiveTab returns the currently active TabItem, if any.
func (t *Tabs) ActiveTab() (TabItem, bool) {
	if t.Active < 0 || t.Active >= len(t.Items) {
		return TabItem{}, false
	}
	return t.Items[t.Active], true
}

// NeedsTick reports whether the sliding indicator transition is still active.
func (t *Tabs) NeedsTick() bool {
	return t.tr.Active
}

// Update handles tab navigation keys (left/right/h/l, tab/shift+tab,
// home/end, and 1-9 jump) plus tick-driven transition completion.
func (t *Tabs) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	switch m := msg.(type) {
	case pulse.TickMsg:
		if t.tr.Active && t.tr.Done(ctx.Now, ctx.Animated()) {
			t.tr.Active = false
		}
		return nil
	case pulse.KeyMsg:
		prev := t.Active
		switch m.String() {
		case "left", "h", "shift+tab":
			t.Prev()
		case "right", "l", "tab":
			t.Next()
		case "home":
			for i := range t.Items {
				if !t.Items[i].Disabled {
					t.Select(i)
					break
				}
			}
		case "end":
			for i := len(t.Items) - 1; i >= 0; i-- {
				if !t.Items[i].Disabled {
					t.Select(i)
					break
				}
			}
		default:
			if m.Key == term.KeyRune && m.Mod&(term.ModCtrl|term.ModAlt) == 0 && m.Rune >= '1' && m.Rune <= '9' {
				t.Select(int(m.Rune - '1'))
			}
		}
		if t.Active != prev {
			t.beginIndicatorTransition(ctx)
			if t.OnChange != nil {
				return t.OnChange(t.Active)
			}
		}
	}
	return nil
}

func (t *Tabs) beginIndicatorTransition(ctx pulse.FrameContext) {
	if !ctx.Animated() || t.Duration <= 0 {
		t.tr.Active = false
		return
	}
	t.trFrom = t.indicatorPos
	t.trTo = t.indicatorPos
	t.tr.Start(ctx.Now, t.Duration)
}

func (t *Tabs) effectiveCurve() clock.Curve {
	if t.curve == (clock.Curve{}) {
		return clock.FluentOut
	}
	return t.curve
}

func tabItemWidth(it TabItem) int {
	w := 1 + gfx.StringWidth(it.Label) + 1
	if it.Badge != "" {
		w += 1 + gfx.StringWidth(it.Badge)
	}
	return w
}

// Render paints the tab bar across row 0 of buf and, when ShowLine is true
// and buf has at least two rows, a separator row with the sliding active
// indicator across row 1.
func (t *Tabs) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	t.clampActive()
	tok := ctx.Theme.Tokens
	w := buf.Width

	buf.FillRect(0, 0, w, 1, ' ', ctx.Style(tok.FgBase, tok.BgSubtle))
	if len(t.Items) == 0 {
		return
	}

	widths := make([]int, len(t.Items))
	for i, it := range t.Items {
		widths[i] = tabItemWidth(it)
	}

	// Keep the active tab visible within the viewport window.
	if t.viewportStart < 0 {
		t.viewportStart = 0
	}
	if t.viewportStart >= len(t.Items) {
		t.viewportStart = len(t.Items) - 1
	}
	if t.Active < t.viewportStart {
		t.viewportStart = t.Active
	}
	for t.viewportStart < t.Active {
		sum := 0
		for i := t.viewportStart; i <= t.Active; i++ {
			sum += widths[i]
		}
		avail := w - 2 // reserve both edge arrows
		if sum <= avail {
			break
		}
		t.viewportStart++
	}

	leftReserve := 0
	if t.viewportStart > 0 {
		leftReserve = 1
	}
	// Determine how many tabs fit, reserving a right arrow when clipped.
	end := t.viewportStart
	used := 0
	for end < len(t.Items) {
		if leftReserve+used+widths[end] > w {
			break
		}
		used += widths[end]
		end++
	}
	if end < len(t.Items) && leftReserve+used+1 > w {
		// Shrink the window by one tab to make room for the right arrow.
		for end > t.viewportStart && leftReserve+used+1 > w {
			end--
			used -= widths[end]
		}
		if end == t.viewportStart && leftReserve == 1 {
			// Extreme narrow width: drop the left arrow so the active tab
			// still fits.
			t.viewportStart = t.Active
			leftReserve = 0
			end = t.viewportStart
			used = 0
			for end < len(t.Items) && used+widths[end] <= w {
				used += widths[end]
				end++
			}
		}
	}

	if end == t.viewportStart && t.viewportStart < len(t.Items) {
		end = t.viewportStart + 1
	}

	arrowSt := ctx.Style(tok.FgMuted, tok.BgSubtle).Bold()
	if leftReserve == 1 {
		buf.Set(0, 0, '‹', arrowSt)
	}

	curBg := tok.BgSubtle
	activeBg := tok.Primary
	inkActive := ctx.Style(tok.OnPrimary, activeBg).Bold()
	inkInactive := ctx.Style(tok.FgSubtle, curBg)
	inkDisabled := ctx.Style(tok.FgMuted, curBg)

	x := leftReserve
	activeX := 0
	activeW := 0
	for i := t.viewportStart; i < end; i++ {
		it := t.Items[i]
		tabW := widths[i]
		isActive := i == t.Active
		st := inkInactive
		if it.Disabled {
			st = inkDisabled
		}
		if isActive {
			st = inkActive
			activeX = x
			activeW = tabW
			buf.FillRect(x, 0, tabW, 1, ' ', inkActive)
		}

		// Clip this tab to the remaining row width: " Label Badge ".
		clipW := min(tabW, w-x)
		if clipW <= 0 {
			break
		}
		bx := x
		buf.Set(bx, 0, ' ', st)
		bx++
		labelMax := max(0, clipW-2)
		if it.Badge != "" {
			labelMax = max(0, clipW-3-gfx.StringWidth(it.Badge))
		}
		lbl := TruncateToWidth(it.Label, labelMax)
		bx += buf.WriteString(bx, 0, lbl, st)
		if bx < x+clipW {
			buf.Set(bx, 0, ' ', st)
			bx++
		}
		if it.Badge != "" && bx < x+clipW {
			bSt := ctx.Style(tok.Accent, tok.BgSurface).Bold()
			if isActive {
				bSt = ctx.Style(tok.Primary, tok.BgElevated).Bold()
			} else if it.Disabled {
				bSt = ctx.Style(tok.FgMuted, tok.BgSubtle)
			}
			badge := TruncateToWidth(it.Badge, max(0, x+clipW-bx-1))
			bx += buf.WriteString(bx, 0, badge, bSt)
			if bx < x+clipW {
				buf.Set(bx, 0, ' ', st)
			}
		}
		x += tabW
	}
	if end < len(t.Items) && w > 0 {
		buf.Set(w-1, 0, '›', arrowSt)
	}

	if t.ShowLine && buf.Height >= 2 {
		lineSt := ctx.Style(tok.Separator, tok.BgSubtle)
		buf.FillRect(0, 1, w, 1, '─', lineSt)
		indicatorX := float64(activeX)
		if t.tr.Active {
			t.trTo = float64(activeX)
			prog := t.tr.Value(ctx.Now, t.effectiveCurve(), ctx.Animated())
			indicatorX = t.trFrom + (t.trTo-t.trFrom)*prog
			if t.tr.Done(ctx.Now, ctx.Animated()) {
				t.tr.Active = false
				indicatorX = float64(activeX)
			}
		}
		t.indicatorPos = indicatorX
		start := int(math.Round(indicatorX))
		if start < 0 {
			start = 0
		}
		if end <= t.viewportStart && activeW == 0 {
			return
		}
		accSt := ctx.Style(tok.Primary, tok.BgSubtle).Bold()
		for i := 0; i < activeW; i++ {
			cx := start + i
			if cx < 0 || cx >= w {
				continue
			}
			buf.Set(cx, 1, '━', accSt)
		}
	} else {
		t.indicatorPos = float64(activeX)
	}
}
