package pulse

import "time"

const (
	// DefaultQuietWindow is the quiet period without input required before a
	// newly opened preemptive prompt accepts keystrokes.
	DefaultQuietWindow = 425 * time.Millisecond

	// DefaultMaxCap is the hard upper bound on how long InputGrace can absorb
	// keystrokes from the moment Open was called.
	DefaultMaxCap = 1500 * time.Millisecond

	// DefaultReopenSkip skips grace when the exact same overlay ID reopens
	// within this duration after Close.
	DefaultReopenSkip = 500 * time.Millisecond
)

// InputGrace absorbs accidental in-flight keystrokes immediately after a
// high-stakes (e.g., approval) overlay opens, preventing unintended confirms.
// It never approves or translates keys — it only reports whether a key at now
// must be absorbed (dropped).
//
// Its zero value uses DefaultQuietWindow (425ms), DefaultMaxCap (1500ms),
// and DefaultReopenSkip (500ms).
type InputGrace struct {
	QuietWindow time.Duration
	MaxCap      time.Duration
	ReopenSkip  time.Duration

	active       bool
	openID       string
	openedAt     time.Time
	quietUntil   time.Time
	capUntil     time.Time
	lastClosedID string
	lastClosedAt time.Time
}

func (g *InputGrace) quietWindow() time.Duration {
	if g.QuietWindow > 0 {
		return g.QuietWindow
	}
	return DefaultQuietWindow
}

func (g *InputGrace) maxCap() time.Duration {
	if g.MaxCap > 0 {
		return g.MaxCap
	}
	return DefaultMaxCap
}

func (g *InputGrace) reopenSkip() time.Duration {
	if g.ReopenSkip > 0 {
		return g.ReopenSkip
	}
	return DefaultReopenSkip
}

// Open arms the grace period for overlay id at timestamp now.
// If the same non-empty id was closed within ReopenSkip, grace is skipped so
// rapid deliberate re-opens remain responsive.
func (g *InputGrace) Open(id string, now time.Time) {
	if id != "" && id == g.lastClosedID && !g.lastClosedAt.IsZero() {
		elapsed := now.Sub(g.lastClosedAt)
		if elapsed >= 0 && elapsed <= g.reopenSkip() {
			g.active = false
			g.openID = id
			g.openedAt = now
			g.quietUntil = time.Time{}
			g.capUntil = time.Time{}
			return
		}
	}

	g.active = true
	g.openID = id
	g.openedAt = now
	g.quietUntil = now.Add(g.quietWindow())
	g.capUntil = now.Add(g.maxCap())
}

// Close disarms any active grace window and records the close timestamp for
// ReopenSkip detection.
func (g *InputGrace) Close(now time.Time) {
	if g.openID != "" {
		g.lastClosedID = g.openID
		g.lastClosedAt = now
	}
	g.active = false
	g.openID = ""
	g.openedAt = time.Time{}
	g.quietUntil = time.Time{}
	g.capUntil = time.Time{}
}

// Absorb reports whether a key arriving at now should be absorbed (dropped).
//
// While active and before both QuietWindow and MaxCap expire, Absorb returns
// true and restarts QuietWindow from now without extending past MaxCap.
// Once either QuietWindow passes quietly or MaxCap is reached, Absorb disarms
// grace and returns false.
func (g *InputGrace) Absorb(now time.Time) bool {
	if !g.active {
		return false
	}

	deadline := g.quietUntil
	if g.capUntil.Before(deadline) {
		deadline = g.capUntil
	}

	if !now.Before(deadline) {
		g.active = false
		return false
	}

	nextQuiet := now.Add(g.quietWindow())
	if nextQuiet.After(g.capUntil) {
		nextQuiet = g.capUntil
	}
	g.quietUntil = nextQuiet
	return true
}

// Active reports whether grace is still active at now without mutating timers.
func (g *InputGrace) Active(now time.Time) bool {
	if !g.active {
		return false
	}
	deadline := g.quietUntil
	if g.capUntil.Before(deadline) {
		deadline = g.capUntil
	}
	return now.Before(deadline)
}
