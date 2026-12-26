// Package layout provides integer rectangle geometry, responsive breakpoint
// epoch tracking, and an exact integer constraint splitter for terminal UIs.
package layout

// Rect is an integer rectangle in terminal cell coordinates.
type Rect struct {
	X, Y, W, H int
}

// Empty reports whether r has non-positive width or height.
func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// Inset returns a copy of r shrunk inward by top, right, bottom, and left
// cells. Width and height are clamped to >= 0.
func (r Rect) Inset(top, right, bottom, left int) Rect {
	w := r.W - left - right
	if w < 0 {
		w = 0
	}
	h := r.H - top - bottom
	if h < 0 {
		h = 0
	}
	return Rect{
		X: r.X + left,
		Y: r.Y + top,
		W: w,
		H: h,
	}
}

// Contains reports whether cell coordinate (x, y) lies inside r.
func (r Rect) Contains(x, y int) bool {
	if r.Empty() {
		return false
	}
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Anchor identifies where a fixed-size rectangle sits inside a container
// rectangle.
type Anchor uint8

const (
	AnchorTopLeft Anchor = iota
	AnchorTop
	AnchorTopRight
	AnchorLeft
	AnchorCenter
	AnchorRight
	AnchorBottomLeft
	AnchorBottom
	AnchorBottomRight
)

// Center returns a w×h rectangle centered inside r, clamped so it never
// escapes r. When a dimension cannot be split evenly, the extra cell biases
// toward the top/left. Oversized requests shrink to r's size.
func (r Rect) Center(w, h int) Rect {
	return r.Place(w, h, AnchorCenter)
}

// Place returns a w×h rectangle positioned inside r according to anchor,
// clamped so it never escapes r. Oversized requests shrink to r's size, and
// negative sizes clamp to zero.
func (r Rect) Place(w, h int, anchor Anchor) Rect {
	if r.Empty() {
		return Rect{X: r.X, Y: r.Y}
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	if w > r.W {
		w = r.W
	}
	if h > r.H {
		h = r.H
	}
	var dx, dy int
	switch anchor {
	case AnchorTopLeft, AnchorLeft, AnchorBottomLeft:
		dx = 0
	case AnchorTopRight, AnchorRight, AnchorBottomRight:
		dx = r.W - w
	default:
		dx = (r.W - w) / 2
	}
	switch anchor {
	case AnchorTopLeft, AnchorTop, AnchorTopRight:
		dy = 0
	case AnchorBottomLeft, AnchorBottom, AnchorBottomRight:
		dy = r.H - h
	default:
		dy = (r.H - h) / 2
	}
	return Rect{X: r.X + dx, Y: r.Y + dy, W: w, H: h}
}

// Breakpoint defines the minimum terminal dimensions required for a wide
// (non-compact) layout.
type Breakpoint struct {
	MinWidth  int
	MinHeight int
}

// DefaultBreakpoint is the standard wide-layout threshold (120x30).
var DefaultBreakpoint = Breakpoint{MinWidth: 120, MinHeight: 30}

// IsCompact reports whether a viewport of size (w, h) is below b's thresholds.
func (b Breakpoint) IsCompact(w, h int) bool {
	return w < b.MinWidth || h < b.MinHeight
}

// EpochTracker tracks transitions between compact and wide layouts, advancing
// its epoch whenever the viewport crosses the configured breakpoint so render
// caches can invalidate.
//
// Its zero value uses DefaultBreakpoint.
type EpochTracker struct {
	Breakpoint Breakpoint

	initialized bool
	compact     bool
	epoch       int
}

// NewEpochTracker creates an EpochTracker with the given breakpoint. If both
// dimensions of bp are <= 0, DefaultBreakpoint is used.
func NewEpochTracker(bp Breakpoint) *EpochTracker {
	if bp.MinWidth <= 0 && bp.MinHeight <= 0 {
		bp = DefaultBreakpoint
	}
	return &EpochTracker{Breakpoint: bp}
}

// Update evaluates (w, h) against the breakpoint. The first call records the
// initial layout mode with changed=false. Subsequent calls that cross between
// compact and wide increment Epoch and return changed=true.
func (t *EpochTracker) Update(w, h int) (changed bool, compact bool) {
	bp := t.Breakpoint
	if bp.MinWidth <= 0 && bp.MinHeight <= 0 {
		bp = DefaultBreakpoint
	}
	next := bp.IsCompact(w, h)
	if !t.initialized {
		t.initialized = true
		t.compact = next
		return false, next
	}
	if next != t.compact {
		t.compact = next
		t.epoch++
		return true, next
	}
	return false, next
}

// Epoch returns the number of compact/wide breakpoint transitions observed.
func (t *EpochTracker) Epoch() int {
	return t.epoch
}

// Compact returns the most recently observed compact state.
func (t *EpochTracker) Compact() bool {
	return t.compact
}

// Spec describes sizing constraints for a single slot along a row or column.
type Spec struct {
	Fixed int // Exact size when > 0 (takes precedence over Flex).
	Flex  int // Proportional weight when Fixed == 0.
	Min   int // Minimum size (clamped >= 0).
	Max   int // Maximum size when > 0.
}

// Fixed creates a Spec with an exact size of n cells.
func Fixed(n int) Spec {
	return Spec{Fixed: n}
}

// Flex creates a Spec with proportional weight.
func Flex(weight int) Spec {
	return Spec{Flex: weight}
}

// Min creates a flexible Spec with a minimum size of n cells.
func Min(n int) Spec {
	return Spec{Flex: 1, Min: n}
}

// Max creates a flexible Spec with a maximum size of n cells.
func Max(n int) Spec {
	return Spec{Flex: 1, Max: n}
}

// WithMin returns a copy of s with Min set to n.
func (s Spec) WithMin(n int) Spec {
	s.Min = n
	return s
}

// WithMax returns a copy of s with Max set to n.
func (s Spec) WithMax(n int) Spec {
	s.Max = n
	return s
}

// WithFlex returns a copy of s with Flex weight set to weight.
func (s Spec) WithFlex(weight int) Spec {
	s.Flex = weight
	return s
}

// SplitRow divides area horizontally into len(specs) rectangles separated by
// gap cells.
func SplitRow(area Rect, gap int, specs ...Spec) []Rect {
	if len(specs) == 0 {
		return nil
	}
	if gap < 0 {
		gap = 0
	}
	out := make([]Rect, len(specs))
	if area.Empty() {
		for i := range out {
			out[i] = Rect{X: area.X, Y: area.Y}
		}
		return out
	}

	sizes := solveAxis(area.W, gap, specs)
	x := area.X
	limit := area.X + area.W
	for i, w := range sizes {
		if x > limit {
			x = limit
		}
		out[i] = Rect{X: x, Y: area.Y, W: w, H: area.H}
		x += w + gap
	}
	return out
}

// SplitCol divides area vertically into len(specs) rectangles separated by gap
// cells.
func SplitCol(area Rect, gap int, specs ...Spec) []Rect {
	if len(specs) == 0 {
		return nil
	}
	if gap < 0 {
		gap = 0
	}
	out := make([]Rect, len(specs))
	if area.Empty() {
		for i := range out {
			out[i] = Rect{X: area.X, Y: area.Y}
		}
		return out
	}

	sizes := solveAxis(area.H, gap, specs)
	y := area.Y
	limit := area.Y + area.H
	for i, h := range sizes {
		if y > limit {
			y = limit
		}
		out[i] = Rect{X: area.X, Y: y, W: area.W, H: h}
		y += h + gap
	}
	return out
}

// Grid divides area into len(rows) rows and len(cols) columns using exact
// integer constraints, with colGap cells between adjacent columns and rowGap
// rows between adjacent rows. The result is indexed [row][col]. It returns
// nil when either rows or cols is empty.
func Grid(area Rect, colGap, rowGap int, rows, cols []Spec) [][]Rect {
	if len(rows) == 0 || len(cols) == 0 {
		return nil
	}
	rowRects := SplitCol(area, rowGap, rows...)
	out := make([][]Rect, len(rowRects))
	for i, rr := range rowRects {
		out[i] = SplitRow(rr, colGap, cols...)
	}
	return out
}

type itemState struct {
	fixed  bool
	want   int
	weight int
	minV   int
	maxV   int
	locked bool
	size   int
}

// solveAxis distributes total integer cells (minus inter-item gaps) across
// specs using exact integer water-filling with largest-remainder allocation.
func solveAxis(total, gap int, specs []Spec) []int {
	n := len(specs)
	sizes := make([]int, n)
	if n == 0 || total <= 0 {
		return sizes
	}

	totalGap := gap * (n - 1)
	avail := total - totalGap
	if avail <= 0 {
		return sizes
	}

	items := make([]itemState, n)
	fixedSum := 0
	flexCount := 0
	flexMinSum := 0

	for i, s := range specs {
		minV := s.Min
		if minV < 0 {
			minV = 0
		}
		maxV := s.Max
		if maxV < 0 {
			maxV = 0
		}
		if maxV > 0 && maxV < minV {
			maxV = minV
		}

		if s.Fixed > 0 {
			want := s.Fixed
			if want < minV {
				want = minV
			}
			if maxV > 0 && want > maxV {
				want = maxV
			}
			items[i] = itemState{fixed: true, want: want, minV: minV, maxV: maxV, locked: true}
			fixedSum += want
			continue
		}

		weight := s.Flex
		if weight <= 0 && (minV > 0 || maxV > 0) {
			weight = 1
		}
		if weight <= 0 {
			items[i] = itemState{locked: true, size: 0}
			continue
		}
		items[i] = itemState{weight: weight, minV: minV, maxV: maxV}
		flexCount++
		flexMinSum += minV
	}

	// Allocate fixed items first.
	if fixedSum > avail {
		// Scale fixed items proportionally with largest-remainder so total never overflows avail.
		weights := make([]int, n)
		for i, it := range items {
			if it.fixed {
				weights[i] = it.want
			}
		}
		alloc := distributeProportional(avail, weights, nil)
		for i := range items {
			if items[i].fixed {
				sizes[i] = alloc[i]
			}
		}
		return sizes
	}

	remaining := avail
	for i := range items {
		if items[i].fixed {
			items[i].size = items[i].want
			remaining -= items[i].want
		}
	}

	if flexCount == 0 || remaining <= 0 {
		for i, it := range items {
			sizes[i] = it.size
		}
		return sizes
	}

	// If even the flex minimums cannot fit in remaining, distribute proportionally to minV.
	if flexMinSum > remaining {
		weights := make([]int, n)
		for i, it := range items {
			if !it.locked && it.minV > 0 {
				weights[i] = it.minV
			}
		}
		alloc := distributeProportional(remaining, weights, nil)
		for i := range items {
			if items[i].fixed {
				sizes[i] = items[i].size
			} else {
				sizes[i] = alloc[i]
			}
		}
		return sizes
	}

	// Exact integer water-filling loop for flex items with Min/Max bounds
	// (matching CSS Flexbox §9.7 freeze-by-sign resolution so neither Min nor
	// Max freezes prematurely and remaining is never mutated mid-pass).
	for {
		totalWeight := 0
		for _, it := range items {
			if !it.locked {
				totalWeight += it.weight
			}
		}
		if totalWeight == 0 || remaining <= 0 {
			break
		}

		passRem := int64(remaining)
		passWeight := int64(totalWeight)
		var minDeficit, maxSurplus int64

		for _, it := range items {
			if it.locked {
				continue
			}
			shareNum := passRem * int64(it.weight)
			if it.minV > 0 {
				minNum := int64(it.minV) * passWeight
				if shareNum < minNum {
					minDeficit += minNum - shareNum
				}
			}
			if it.maxV > 0 {
				maxNum := int64(it.maxV) * passWeight
				if shareNum > maxNum {
					maxSurplus += shareNum - maxNum
				}
			}
		}

		if minDeficit > 0 || maxSurplus > 0 {
			lockMin := minDeficit >= maxSurplus
			lockMax := maxSurplus >= minDeficit
			for i := range items {
				it := &items[i]
				if it.locked {
					continue
				}
				shareNum := passRem * int64(it.weight)
				if lockMin && it.minV > 0 && shareNum < int64(it.minV)*passWeight {
					it.size = it.minV
					it.locked = true
					remaining -= it.minV
				} else if lockMax && it.maxV > 0 && shareNum > int64(it.maxV)*passWeight {
					it.size = it.maxV
					it.locked = true
					remaining -= it.maxV
				}
			}
			continue
		}

		// No active item violates Min or Max: distribute remaining with largest-remainder.
		weights := make([]int, n)
		maxBounds := make([]int, n)
		for i, it := range items {
			if !it.locked {
				weights[i] = it.weight
				maxBounds[i] = it.maxV
			}
		}
		alloc := distributeProportional(remaining, weights, maxBounds)
		for i := range items {
			if !items[i].locked {
				items[i].size = alloc[i]
				items[i].locked = true
			}
		}
		break
	}

	for i, it := range items {
		sizes[i] = it.size
	}
	return sizes
}

// distributeProportional splits budget across positive weights using exact
// integer quotients plus largest-remainder allocation (breaking ties by lower
// index) while respecting optional positive maxBounds.
func distributeProportional(budget int, weights []int, maxBounds []int) []int {
	n := len(weights)
	out := make([]int, n)
	if budget <= 0 || n == 0 {
		return out
	}

	var totalWeight int64
	for _, w := range weights {
		if w > 0 {
			totalWeight += int64(w)
		}
	}
	if totalWeight == 0 {
		return out
	}

	rems := make([]int64, n)
	used := 0
	for i, w := range weights {
		if w <= 0 {
			continue
		}
		num := int64(budget) * int64(w)
		q := int(num / totalWeight)
		r := num % totalWeight
		if maxBounds != nil && maxBounds[i] > 0 && q > maxBounds[i] {
			q = maxBounds[i]
			r = 0
		}
		out[i] = q
		rems[i] = r
		used += q
	}

	leftover := budget - used
	for leftover > 0 {
		bestIdx := -1
		var bestRem int64 = -1
		for i, w := range weights {
			if w <= 0 {
				continue
			}
			if maxBounds != nil && maxBounds[i] > 0 && out[i] >= maxBounds[i] {
				continue
			}
			if rems[i] > bestRem {
				bestRem = rems[i]
				bestIdx = i
			}
		}
		if bestIdx == -1 {
			break
		}
		out[bestIdx]++
		rems[bestIdx] = -1
		leftover--
	}

	return out
}
