package cache

// Coalescer batches bursty state mutations into a single render pass per tick
// while allowing discrete user events to flush immediately.
//
// Its zero value is ready to use.
type Coalescer struct {
	dirty   bool
	flushes int
}

// MarkDirty marks the coalescer as having pending work for the next Flush.
func (c *Coalescer) MarkDirty() {
	c.dirty = true
}

// Dirty reports whether pending work has been marked since the last flush.
func (c *Coalescer) Dirty() bool {
	return c.dirty
}

// Flush runs fn only if the coalescer is dirty. When dirty, it clears the
// dirty flag, increments the flush count, invokes fn (if non-nil), and returns
// true. Otherwise it returns false without invoking fn.
func (c *Coalescer) Flush(fn func()) bool {
	if !c.dirty {
		return false
	}
	c.dirty = false
	c.flushes++
	if fn != nil {
		fn()
	}
	return true
}

// FlushNow unconditionally clears the dirty flag, increments the flush count,
// and invokes fn (if non-nil). Use this for discrete events that should render
// immediately without waiting for the next frame tick.
func (c *Coalescer) FlushNow(fn func()) {
	c.dirty = false
	c.flushes++
	if fn != nil {
		fn()
	}
}

// Flushes returns the total number of flushes executed via Flush and FlushNow.
func (c *Coalescer) Flushes() int {
	return c.flushes
}
