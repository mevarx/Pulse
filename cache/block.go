// Package cache provides value-keyed render caching and frame dirty-flag
// coalescing for terminal UI views.
package cache

// Entry holds a cached rendered value together with its key, dimensions, and
// optional group identifier.
type Entry[K comparable, V any] struct {
	Key      K
	Width    int
	Height   int
	Value    V
	GroupKey string
}

type slot[K comparable, V any] struct {
	entry Entry[K, V]
	valid bool
}

// BlockCache caches rendered blocks by list index and comparable key, with an
// independent group cache so collapsing a group never evicts expanded child
// entries.
//
// Its zero value is ready to use.
type BlockCache[K comparable, V any] struct {
	width   int
	renders int
	slots   []slot[K, V]
	Groups  map[int]Entry[K, V]
}

// NewBlockCache constructs an empty BlockCache.
func NewBlockCache[K comparable, V any]() *BlockCache[K, V] {
	return &BlockCache[K, V]{
		Groups: make(map[int]Entry[K, V]),
	}
}

// Lookup returns the cached value and height for index i if its key and width
// match.
func (c *BlockCache[K, V]) Lookup(i int, key K, width int) (V, int, bool) {
	var zero V
	if i < 0 || i >= len(c.slots) {
		return zero, 0, false
	}
	s := c.slots[i]
	if !s.valid || s.entry.Key != key || s.entry.Width != width {
		return zero, 0, false
	}
	return s.entry.Value, s.entry.Height, true
}

// Store records a rendered value and height at index i and increments the
// render counter.
func (c *BlockCache[K, V]) Store(i int, key K, width, height int, val V) {
	if i < 0 {
		return
	}
	c.growSlots(i + 1)
	c.slots[i] = slot[K, V]{
		entry: Entry[K, V]{
			Key:    key,
			Width:  width,
			Height: height,
			Value:  val,
		},
		valid: true,
	}
	c.renders++
}

// LookupGroup returns the cached group-header value and height at index i if
// key, width, and groupKey all match. It does not read or disturb child slots.
func (c *BlockCache[K, V]) LookupGroup(i int, key K, width int, groupKey string) (V, int, bool) {
	var zero V
	if i < 0 || c.Groups == nil {
		return zero, 0, false
	}
	e, ok := c.Groups[i]
	if !ok || e.Key != key || e.Width != width || e.GroupKey != groupKey {
		return zero, 0, false
	}
	return e.Value, e.Height, true
}

// StoreGroup records a rendered group-header value and height at index i and
// increments the render counter. It does not evict or modify the child entry
// stored at index i.
func (c *BlockCache[K, V]) StoreGroup(i int, key K, width, height int, groupKey string, val V) {
	if i < 0 {
		return
	}
	if c.Groups == nil {
		c.Groups = make(map[int]Entry[K, V])
	}
	c.Groups[i] = Entry[K, V]{
		Key:      key,
		Width:    width,
		Height:   height,
		Value:    val,
		GroupKey: groupKey,
	}
	c.renders++
}

// EnsureSlot ensures the slot backing slice can address index i and clears the
// slot if it holds a stale key or width.
func (c *BlockCache[K, V]) EnsureSlot(i int, key K, width int) {
	if i < 0 {
		return
	}
	c.growSlots(i + 1)
	s := c.slots[i]
	if s.valid && (s.entry.Key != key || s.entry.Width != width) {
		c.slots[i] = slot[K, V]{}
	}
}

// Reset updates the cache's width epoch. If width differs from the current
// width, all cached slots and group entries are cleared; if width is unchanged,
// Reset is a no-op.
func (c *BlockCache[K, V]) Reset(width int) {
	if c.width == width {
		return
	}
	c.width = width
	c.clearEntries()
}

// Invalidate clears all cached slots and group entries (for example on a theme
// or layout-breakpoint epoch change) without modifying Width().
func (c *BlockCache[K, V]) Invalidate() {
	c.clearEntries()
}

// Trim discards any cached slots and group entries at indices >= n.
func (c *BlockCache[K, V]) Trim(n int) {
	if n < 0 {
		n = 0
	}
	if len(c.slots) > n {
		clear(c.slots[n:])
		c.slots = c.slots[:n]
	}
	for idx := range c.Groups {
		if idx >= n {
			delete(c.Groups, idx)
		}
	}
}

// Width returns the cache's current width epoch.
func (c *BlockCache[K, V]) Width() int {
	return c.width
}

// Renders returns the cumulative count of Store and StoreGroup calls.
func (c *BlockCache[K, V]) Renders() int {
	return c.renders
}

func (c *BlockCache[K, V]) growSlots(n int) {
	if n <= len(c.slots) {
		return
	}
	if n <= cap(c.slots) {
		c.slots = c.slots[:n]
		return
	}
	next := make([]slot[K, V], n, max(n, cap(c.slots)*2))
	copy(next, c.slots)
	c.slots = next
}

func (c *BlockCache[K, V]) clearEntries() {
	clear(c.slots)
	c.slots = c.slots[:0]
	clear(c.Groups)
}
