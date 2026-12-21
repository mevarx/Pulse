package cache

import "testing"

type blockKey struct {
	ID      int
	Version int
	Theme   uint64
}

func TestBlockCacheLookupStoreAndZeroValue(t *testing.T) {
	t.Parallel()

	var c BlockCache[blockKey, string]
	c.Reset(80)

	k0 := blockKey{ID: 1, Version: 1, Theme: 1}
	if _, _, ok := c.Lookup(0, k0, 80); ok {
		t.Fatal("expected miss on empty cache")
	}

	c.Store(0, k0, 80, 4, "rendered-block-0")
	if c.Renders() != 1 {
		t.Fatalf("Renders() = %d, want 1", c.Renders())
	}

	// Settled entry hits without re-rendering.
	for i := 0; i < 5; i++ {
		val, h, ok := c.Lookup(0, k0, 80)
		if !ok || val != "rendered-block-0" || h != 4 {
			t.Fatalf("Lookup hit failed: val=%q h=%d ok=%v", val, h, ok)
		}
	}
	if c.Renders() != 1 {
		t.Fatalf("Renders() changed on hits: %d", c.Renders())
	}

	// Mismatched key or width misses.
	if _, _, ok := c.Lookup(0, blockKey{ID: 1, Version: 2, Theme: 1}, 80); ok {
		t.Fatal("expected miss on changed key")
	}
	if _, _, ok := c.Lookup(0, k0, 100); ok {
		t.Fatal("expected miss on changed width")
	}
	if _, _, ok := c.Lookup(-1, k0, 80); ok {
		t.Fatal("expected miss on negative index")
	}
}

func TestBlockCacheResetVsInvalidate(t *testing.T) {
	t.Parallel()

	c := NewBlockCache[blockKey, string]()
	k := blockKey{ID: 1, Version: 1, Theme: 1}

	c.Reset(80)
	if c.Width() != 80 {
		t.Fatalf("Width() = %d, want 80", c.Width())
	}
	c.Store(0, k, 80, 3, "v1")
	c.StoreGroup(0, k, 80, 1, "grp-a", "g1")

	// Reset with identical width is a no-op.
	c.Reset(80)
	if _, _, ok := c.Lookup(0, k, 80); !ok {
		t.Fatal("Reset with unchanged width must not evict slots")
	}
	if _, _, ok := c.LookupGroup(0, k, 80, "grp-a"); !ok {
		t.Fatal("Reset with unchanged width must not evict groups")
	}

	// Invalidate clears entries WITHOUT pretending width changed.
	c.Invalidate()
	if c.Width() != 80 {
		t.Fatalf("Invalidate modified Width(): got %d, want 80", c.Width())
	}
	if _, _, ok := c.Lookup(0, k, 80); ok {
		t.Fatal("Invalidate must clear slots")
	}
	if _, _, ok := c.LookupGroup(0, k, 80, "grp-a"); ok {
		t.Fatal("Invalidate must clear groups")
	}

	// Re-store after Invalidate; Reset(80) remains a no-op because width stayed 80.
	c.Store(0, k, 80, 3, "v2")
	c.Reset(80)
	if val, _, ok := c.Lookup(0, k, 80); !ok || val != "v2" {
		t.Fatalf("expected v2 to survive Reset(80) after Invalidate, got %q ok=%v", val, ok)
	}

	// Reset with a new width clears everything and updates Width().
	c.Reset(120)
	if c.Width() != 120 {
		t.Fatalf("Width() = %d, want 120", c.Width())
	}
	if _, _, ok := c.Lookup(0, k, 80); ok {
		t.Fatal("Reset(120) must evict previous entries")
	}
}

func TestBlockCacheCollapsedGroupPreservesChildren(t *testing.T) {
	t.Parallel()

	c := NewBlockCache[blockKey, string]()
	c.Reset(100)

	childKey0 := blockKey{ID: 10, Version: 1}
	childKey1 := blockKey{ID: 11, Version: 1}
	groupKey := blockKey{ID: 10, Version: 99}

	// Render expanded children.
	c.Store(0, childKey0, 100, 6, "expanded-child-0")
	c.Store(1, childKey1, 100, 8, "expanded-child-1")
	rendersAfterExpand := c.Renders()

	// Collapse group at index 0: stores collapsed header in Groups[0].
	c.StoreGroup(0, groupKey, 100, 1, "tools:2", "collapsed-header")
	if c.Renders() != rendersAfterExpand+1 {
		t.Fatalf("Renders() = %d, want %d", c.Renders(), rendersAfterExpand+1)
	}

	// Collapsed header hits with exact groupKey and misses with a different groupKey.
	if val, h, ok := c.LookupGroup(0, groupKey, 100, "tools:2"); !ok || val != "collapsed-header" || h != 1 {
		t.Fatalf("LookupGroup failed: val=%q h=%d ok=%v", val, h, ok)
	}
	if _, _, ok := c.LookupGroup(0, groupKey, 100, "tools:3"); ok {
		t.Fatal("LookupGroup should miss on changed groupKey")
	}

	// Re-expand: both child entries must still be cached with zero extra renders!
	if val, h, ok := c.Lookup(0, childKey0, 100); !ok || val != "expanded-child-0" || h != 6 {
		t.Fatalf("child 0 was evicted by group collapse: val=%q h=%d ok=%v", val, h, ok)
	}
	if val, h, ok := c.Lookup(1, childKey1, 100); !ok || val != "expanded-child-1" || h != 8 {
		t.Fatalf("child 1 was evicted by group collapse: val=%q h=%d ok=%v", val, h, ok)
	}
	if c.Renders() != rendersAfterExpand+1 {
		t.Fatalf("re-expanding caused extra renders: %d", c.Renders())
	}
}

func TestBlockCacheEnsureSlotAndTrim(t *testing.T) {
	t.Parallel()

	c := NewBlockCache[int, string]()
	c.Reset(80)

	c.Store(0, 100, 80, 2, "a")
	c.Store(1, 200, 80, 3, "b")
	c.Store(2, 300, 80, 4, "c")
	c.StoreGroup(0, 100, 80, 1, "g0", "ga")
	c.StoreGroup(2, 300, 80, 1, "g2", "gc")

	rendersBefore := c.Renders()

	// EnsureSlot keeps matching slot intact.
	c.EnsureSlot(1, 200, 80)
	if val, _, ok := c.Lookup(1, 200, 80); !ok || val != "b" {
		t.Fatal("EnsureSlot cleared matching entry")
	}

	// EnsureSlot evicts mismatched slot without incrementing Renders().
	c.EnsureSlot(1, 999, 80)
	if _, _, ok := c.Lookup(1, 200, 80); ok {
		t.Fatal("EnsureSlot should have evicted mismatched entry")
	}
	if c.Renders() != rendersBefore {
		t.Fatalf("EnsureSlot should not increment Renders(): got %d, want %d", c.Renders(), rendersBefore)
	}

	// EnsureSlot grows slots cleanly for higher indices.
	c.EnsureSlot(5, 500, 80)

	// Trim discards slots and groups >= n.
	c.Trim(2)
	if _, _, ok := c.Lookup(0, 100, 80); !ok {
		t.Fatal("Trim(2) should retain slot 0")
	}
	if _, _, ok := c.Lookup(2, 300, 80); ok {
		t.Fatal("Trim(2) should discard slot 2")
	}
	if _, _, ok := c.LookupGroup(0, 100, 80, "g0"); !ok {
		t.Fatal("Trim(2) should retain group 0")
	}
	if _, _, ok := c.LookupGroup(2, 300, 80, "g2"); ok {
		t.Fatal("Trim(2) should discard group 2")
	}

	c.Trim(-1)
	if _, _, ok := c.Lookup(0, 100, 80); ok {
		t.Fatal("Trim(-1) should clear all entries")
	}
}

func TestCoalescer(t *testing.T) {
	t.Parallel()

	var co Coalescer
	if co.Dirty() {
		t.Fatal("zero Coalescer should not be dirty")
	}
	if co.Flushes() != 0 {
		t.Fatalf("Flushes() = %d, want 0", co.Flushes())
	}

	called := 0
	if co.Flush(func() { called++ }) {
		t.Fatal("Flush on clean Coalescer should return false")
	}
	if called != 0 || co.Flushes() != 0 {
		t.Fatalf("clean Flush ran callback: called=%d flushes=%d", called, co.Flushes())
	}

	// Burst of dirty marks coalesces to a single Flush.
	co.MarkDirty()
	co.MarkDirty()
	co.MarkDirty()
	if !co.Dirty() {
		t.Fatal("expected Dirty() == true after MarkDirty")
	}
	if !co.Flush(func() { called++ }) {
		t.Fatal("Flush on dirty Coalescer should return true")
	}
	if co.Dirty() || called != 1 || co.Flushes() != 1 {
		t.Fatalf("unexpected state after Flush: dirty=%v called=%d flushes=%d", co.Dirty(), called, co.Flushes())
	}

	// Re-marking dirty inside Flush keeps Dirty() true for next tick.
	co.MarkDirty()
	co.Flush(func() {
		called++
		co.MarkDirty()
	})
	if !co.Dirty() || called != 2 || co.Flushes() != 2 {
		t.Fatalf("re-entrant MarkDirty not preserved: dirty=%v called=%d flushes=%d", co.Dirty(), called, co.Flushes())
	}

	// FlushNow runs immediately even when dirty or clean and clears dirty.
	co.FlushNow(func() { called++ })
	if co.Dirty() || called != 3 || co.Flushes() != 3 {
		t.Fatalf("unexpected state after FlushNow(dirty): dirty=%v called=%d flushes=%d", co.Dirty(), called, co.Flushes())
	}

	co.FlushNow(func() { called++ })
	if co.Dirty() || called != 4 || co.Flushes() != 4 {
		t.Fatalf("unexpected state after FlushNow(clean): dirty=%v called=%d flushes=%d", co.Dirty(), called, co.Flushes())
	}

	// Nil callbacks are safe.
	co.MarkDirty()
	if !co.Flush(nil) {
		t.Fatal("Flush(nil) on dirty should return true")
	}
	co.FlushNow(nil)
}

func BenchmarkBlockCacheLookupHit(b *testing.B) {
	c := NewBlockCache[blockKey, string]()
	c.Reset(100)
	k := blockKey{ID: 42, Version: 3, Theme: 1}
	c.Store(10, k, 100, 12, "rendered-markdown-block")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = c.Lookup(10, k, 100)
	}
}

func BenchmarkBlockCacheStore(b *testing.B) {
	c := NewBlockCache[blockKey, string]()
	c.Reset(100)
	k := blockKey{ID: 42, Version: 3, Theme: 1}
	c.Store(63, k, 100, 12, "init")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c.Store(i&63, k, 100, 12, "rendered-markdown-block")
	}
}

func BenchmarkBlockCacheLookupGroupHit(b *testing.B) {
	c := NewBlockCache[blockKey, string]()
	c.Reset(100)
	k := blockKey{ID: 42, Version: 3, Theme: 1}
	c.StoreGroup(10, k, 100, 1, "tool-group-4", "collapsed-summary")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = c.LookupGroup(10, k, 100, "tool-group-4")
	}
}

func BenchmarkCoalescer(b *testing.B) {
	var co Coalescer
	noop := func() {}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		co.MarkDirty()
		co.Flush(noop)
	}
}
