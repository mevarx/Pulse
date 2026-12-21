package widget

import (
	"fmt"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/cache"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// ViewportItem represents one cacheable block in a Viewport.
// Consecutive items sharing a non-empty GroupID collapse together when that
// group is collapsed via ToggleGroup.
type ViewportItem[K comparable] struct {
	Key     K
	GroupID string
	Render  func(ctx pulse.FrameContext, width int) *gfx.Buffer
}

// GroupSummaryRenderer builds a collapsed summary buffer for a contiguous run
// of items sharing groupID.
type GroupSummaryRenderer[K comparable] func(ctx pulse.FrameContext, groupID string, items []ViewportItem[K], width int) *gfx.Buffer

// Viewport is a generic scrollable container backed by cache.BlockCache with
// sticky bottom autoscroll, horizontal offset scrolling, collapsible groups
// that preserve expanded child cache entries, and automatic invalidation on
// width, theme-epoch, or layout-epoch changes.
type Viewport[K comparable] struct {
	cache       cache.BlockCache[K, *gfx.Buffer]
	items       []ViewportItem[K]
	collapsed   map[string]bool
	groupRender GroupSummaryRenderer[K]

	scrollY      int
	hOffset      int
	stickyBottom bool
	width        int
	height       int
	totalHeight  int

	epochInit       bool
	lastThemeEpoch  uint64
	lastLayoutEpoch int
}

var _ pulse.Component = (*Viewport[int])(nil)

// NewViewport constructs a Viewport with sticky bottom autoscroll enabled.
func NewViewport[K comparable]() *Viewport[K] {
	return &Viewport[K]{
		collapsed:    make(map[string]bool),
		stickyBottom: true,
	}
}

// SetGroupRenderer sets a custom renderer for collapsed group summary rows.
func (v *Viewport[K]) SetGroupRenderer(fn GroupSummaryRenderer[K]) {
	v.groupRender = fn
}

// SetItems updates the viewport's item slice and trims stale cache slots.
func (v *Viewport[K]) SetItems(items []ViewportItem[K]) {
	v.items = make([]ViewportItem[K], len(items))
	copy(v.items, items)
	v.cache.Trim(len(v.items))
}

// ToggleGroup toggles collapse state for groupID and returns the new collapsed
// state (true = collapsed). Collapsing never evicts expanded child cache slots.
func (v *Viewport[K]) ToggleGroup(groupID string) bool {
	if groupID == "" {
		return false
	}
	if v.collapsed == nil {
		v.collapsed = make(map[string]bool)
	}
	next := !v.collapsed[groupID]
	v.collapsed[groupID] = next
	return next
}

// SetCollapsed explicitly sets whether groupID is collapsed.
func (v *Viewport[K]) SetCollapsed(groupID string, collapsed bool) {
	if groupID == "" {
		return
	}
	if v.collapsed == nil {
		v.collapsed = make(map[string]bool)
	}
	v.collapsed[groupID] = collapsed
}

// IsCollapsed reports whether groupID is currently collapsed.
func (v *Viewport[K]) IsCollapsed(groupID string) bool {
	return v.collapsed[groupID]
}

// AtBottom reports whether the viewport is currently pinned at the bottom.
func (v *Viewport[K]) AtBottom() bool {
	return v.stickyBottom || v.scrollY >= v.maxScroll()
}

// Scroll adjusts the vertical scroll position by delta lines (positive scrolls
// down, negative scrolls up). Scrolling up disengages sticky autoscroll;
// scrolling to or past the bottom re-engages it.
func (v *Viewport[K]) Scroll(delta int) {
	if delta == 0 {
		return
	}
	maxS := v.maxScroll()
	if v.stickyBottom && delta < 0 {
		v.scrollY = maxS
	}
	v.scrollY += delta
	if v.scrollY < 0 {
		v.scrollY = 0
	}
	if v.scrollY >= maxS {
		v.scrollY = maxS
		v.stickyBottom = true
	} else {
		v.stickyBottom = false
	}
}

// GotoTop scrolls to line 0 and disables sticky bottom autoscroll when content
// exceeds viewport height.
func (v *Viewport[K]) GotoTop() {
	v.scrollY = 0
	v.stickyBottom = v.maxScroll() == 0
}

// GotoBottom jumps to the bottom and re-enables sticky bottom autoscroll.
func (v *Viewport[K]) GotoBottom() {
	v.scrollY = v.maxScroll()
	v.stickyBottom = true
}

// ScrollY returns the top visible line index.
func (v *Viewport[K]) ScrollY() int { return v.scrollY }

// TotalHeight returns the total rendered content height in lines from the most
// recent Render call.
func (v *Viewport[K]) TotalHeight() int { return v.totalHeight }

// HOffset returns the current horizontal scroll offset in cells.
func (v *Viewport[K]) HOffset() int { return v.hOffset }

// SetHOffset sets the horizontal scroll offset (clamped >= 0).
func (v *Viewport[K]) SetHOffset(x int) {
	if x < 0 {
		x = 0
	}
	v.hOffset = x
}

// ScrollHorizontal shifts HOffset by delta cells (clamped >= 0).
func (v *Viewport[K]) ScrollHorizontal(delta int) {
	v.SetHOffset(v.hOffset + delta)
}

// Invalidate clears all cached block buffers without changing cached width.
func (v *Viewport[K]) Invalidate() {
	v.cache.Invalidate()
}

// Renders returns the cumulative number of cache-miss block/group renders
// (test seam).
func (v *Viewport[K]) Renders() int {
	return v.cache.Renders()
}

// Update handles mouse wheel scrolling (3 lines per tick) and keyboard
// scrolling shortcuts.
func (v *Viewport[K]) Update(msg pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	switch m := msg.(type) {
	case pulse.MouseMsg:
		switch m.Button {
		case term.MouseButtonWheelUp:
			v.Scroll(-3)
		case term.MouseButtonWheelDown:
			v.Scroll(3)
		case term.MouseButtonWheelLeft:
			v.ScrollHorizontal(-4)
		case term.MouseButtonWheelRight:
			v.ScrollHorizontal(4)
		}
	case pulse.KeyMsg:
		page := max(1, v.height-1)
		switch m.String() {
		case "up", "k":
			v.Scroll(-1)
		case "down", "j":
			v.Scroll(1)
		case "pgup":
			v.Scroll(-page)
		case "pgdn":
			v.Scroll(page)
		case "home", "g":
			v.GotoTop()
		case "end", "G", "shift+G":
			v.GotoBottom()
		case "left":
			v.ScrollHorizontal(-4)
		case "right":
			v.ScrollHorizontal(4)
		}
	}
	return nil
}

type renderedSpan struct {
	buf    *gfx.Buffer
	yStart int
	height int
}

// Render renders visible cached blocks into buf, invalidating automatically on
// width changes (Reset) or theme/layout epoch changes (Invalidate).
func (v *Viewport[K]) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	if !v.epochInit {
		v.epochInit = true
		v.lastThemeEpoch = ctx.ThemeEpoch
		v.lastLayoutEpoch = ctx.LayoutEpoch
	} else if ctx.ThemeEpoch != v.lastThemeEpoch || ctx.LayoutEpoch != v.lastLayoutEpoch {
		v.cache.Invalidate()
		v.lastThemeEpoch = ctx.ThemeEpoch
		v.lastLayoutEpoch = ctx.LayoutEpoch
	}

	v.cache.Reset(buf.Width)
	v.width = buf.Width
	v.height = buf.Height

	spans := make([]renderedSpan, 0, len(v.items))
	cursorY := 0

	for i := 0; i < len(v.items); {
		item := v.items[i]

		// Collapse contiguous items belonging to a collapsed GroupID.
		if item.GroupID != "" && v.collapsed[item.GroupID] {
			end := i + 1
			for end < len(v.items) && v.items[end].GroupID == item.GroupID {
				end++
			}
			run := v.items[i:end]
			groupKey := fmt.Sprintf("%s:%d", item.GroupID, len(run))

			gBuf, gH, ok := v.cache.LookupGroup(i, item.Key, buf.Width, groupKey)
			if !ok {
				if v.groupRender != nil {
					gBuf = v.groupRender(ctx, item.GroupID, run, buf.Width)
				} else {
					gBuf = defaultGroupSummary(ctx, item.GroupID, len(run), buf.Width)
				}
				if gBuf != nil {
					gH = gBuf.Height
				}
				v.cache.StoreGroup(i, item.Key, buf.Width, gH, groupKey, gBuf)
			}
			spans = append(spans, renderedSpan{buf: gBuf, yStart: cursorY, height: gH})
			cursorY += gH
			i = end
			continue
		}

		itemBuf, itemH, ok := v.cache.Lookup(i, item.Key, buf.Width)
		if !ok {
			if item.Render != nil {
				itemBuf = item.Render(ctx, buf.Width)
			}
			if itemBuf != nil {
				itemH = itemBuf.Height
			}
			v.cache.Store(i, item.Key, buf.Width, itemH, itemBuf)
		}
		spans = append(spans, renderedSpan{buf: itemBuf, yStart: cursorY, height: itemH})
		cursorY += itemH
		i++
	}

	v.totalHeight = cursorY
	maxS := v.maxScroll()
	if v.stickyBottom {
		v.scrollY = maxS
	} else if v.scrollY > maxS {
		v.scrollY = maxS
	}
	if v.scrollY < 0 {
		v.scrollY = 0
	}

	tok := ctx.Theme.Tokens
	buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))

	viewTop := v.scrollY
	viewBottom := viewTop + buf.Height
	for _, sp := range spans {
		if sp.buf == nil || sp.height <= 0 {
			continue
		}
		spBottom := sp.yStart + sp.height
		if spBottom <= viewTop || sp.yStart >= viewBottom {
			continue
		}
		firstRow := max(0, viewTop-sp.yStart)
		lastRow := min(sp.height, viewBottom-sp.yStart)
		for sr := firstRow; sr < lastRow; sr++ {
			dy := (sp.yStart + sr) - viewTop
			copyRow(buf, dy, sp.buf, sr, v.hOffset)
		}
	}
}

func (v *Viewport[K]) maxScroll() int {
	if v.totalHeight <= v.height {
		return 0
	}
	return v.totalHeight - v.height
}

func defaultGroupSummary(ctx pulse.FrameContext, groupID string, count, width int) *gfx.Buffer {
	b := gfx.NewBuffer(width, 1)
	tok := ctx.Theme.Tokens
	st := ctx.Style(tok.FgSubtle, tok.BgSubtle).Bold()
	b.FillRect(0, 0, width, 1, ' ', st)
	label := fmt.Sprintf("▸ %s (%d items)", groupID, count)
	b.WriteString(1, 0, TruncateToWidth(label, max(0, width-2)), st)
	return b
}
