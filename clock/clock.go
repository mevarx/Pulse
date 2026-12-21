// Package clock provides deterministic animation scheduling, lost-tick recovery,
// and pure-Go visual motion primitives (shimmer, scramble, reveal pacing).
package clock

import "time"

const (
	// DefaultFPS is the default animation frame rate (20 FPS).
	DefaultFPS = 20

	// DefaultInterval is the tick period for DefaultFPS (50ms).
	DefaultInterval = 50 * time.Millisecond

	// StaticRefresh is the slower tick cadence used for non-animated live
	// indicators (such as elapsed-time counters).
	StaticRefresh = time.Second

	// LostTickAfter is the grace window after which an armed tick is considered
	// lost and Arm may supersede its sequence number to recover.
	LostTickAfter = 2 * time.Second

	// TickSlack is added to TickDelay so timer jitter does not wake just before
	// the target interval boundary and repeat the same tick index.
	TickSlack = time.Microsecond
)

// Tick represents a scheduled animation tick bound to a specific epoch and
// sequence number.
type Tick struct {
	At    time.Time
	Epoch int
	Seq   int
}

// Controller manages monotonic tick scheduling with epoch invalidation,
// single-in-flight arming, a no-idle-tick invariant, and lost-tick recovery.
//
// Its zero value is ready to use.
type Controller struct {
	Epoch      int
	Seq        int
	Armed      bool
	LastTickAt time.Time

	armedAt time.Time
}

// BumpEpoch advances the epoch and clears the armed flag so any in-flight ticks
// from earlier turns or states are dropped by Accept.
func (c *Controller) BumpEpoch() {
	c.Epoch++
	c.Armed = false
	c.armedAt = time.Time{}
}

// Arm computes the next tick delay and token when live is true.
//
// It returns ok=false when:
//   - live is false (enforcing the no-idle-tick invariant), or
//   - a tick is already armed and younger than LostTickAfter.
//
// If a tick has been armed for at least LostTickAfter without being accepted,
// Arm supersedes Seq so the lost tick is dropped if it ever arrives late.
// When animated is true, DefaultInterval is used; otherwise StaticRefresh.
func (c *Controller) Arm(now time.Time, live bool, animated bool) (delay time.Duration, tick Tick, ok bool) {
	if !live {
		return 0, Tick{}, false
	}
	if c.Armed && now.Sub(c.armedAt) < LostTickAfter {
		return 0, Tick{}, false
	}

	interval := StaticRefresh
	if animated {
		interval = DefaultInterval
	}

	c.Seq++
	c.Armed = true
	c.armedAt = now

	delay = TickDelay(now, interval)
	tick = Tick{
		At:    now.Add(delay),
		Epoch: c.Epoch,
		Seq:   c.Seq,
	}
	return delay, tick, true
}

// Accept validates an arriving tick against the controller's current armed
// state, Epoch, and Seq. Stale or duplicate ticks are dropped and return false.
// Accepted ticks clear Armed and update LastTickAt.
func (c *Controller) Accept(t Tick) bool {
	if !c.Armed || t.Epoch != c.Epoch || t.Seq != c.Seq {
		return false
	}
	c.Armed = false
	c.armedAt = time.Time{}
	c.LastTickAt = t.At
	return true
}

// NormalizeInterval returns DefaultInterval when interval <= 0, otherwise
// returning interval unchanged.
func NormalizeInterval(interval time.Duration) time.Duration {
	if interval <= 0 {
		return DefaultInterval
	}
	return interval
}

// TickIndex returns the floor-divided interval index for now.
func TickIndex(now time.Time, interval time.Duration) int64 {
	step := int64(NormalizeInterval(interval))
	ns := now.UnixNano()
	q := ns / step
	if ns < 0 && ns%step != 0 {
		q--
	}
	return q
}

// Frame returns a deterministic frame index in [0, n) synchronized to now and
// interval. Returns 0 when n <= 0.
func Frame(n int, now time.Time, interval time.Duration) int {
	if n <= 0 {
		return 0
	}
	idx := TickIndex(now, interval)
	f := int(idx % int64(n))
	if f < 0 {
		f += n
	}
	return f
}

// TickDelay returns the duration from now until the next interval boundary,
// plus TickSlack to guard against early timer wakeups.
func TickDelay(now time.Time, interval time.Duration) time.Duration {
	iv := NormalizeInterval(interval)
	step := int64(iv)
	rem := now.UnixNano() % step
	if rem < 0 {
		rem += step
	}
	return time.Duration(step-rem) + TickSlack
}
