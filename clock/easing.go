package clock

import (
	"math"
	"time"
)

// Curve represents a cubic-bezier timing curve defined by control points
// (0, 0), (X1, Y1), (X2, Y2), and (1, 1).
type Curve struct {
	X1, Y1, X2, Y2 float64
}

// CubicBezier constructs a Curve from control points (x1, y1) and (x2, y2).
func CubicBezier(x1, y1, x2, y2 float64) Curve {
	return Curve{X1: x1, Y1: y1, X2: x2, Y2: y2}
}

// Winmarchy Fluent motion curves from looknfeel.lua.
var (
	// FluentOut is a fast-out deceleration curve for entrances and reveals.
	FluentOut = CubicBezier(0.16, 1.0, 0.3, 1.0)
	// FluentInOut is a balanced accelerate/decelerate curve for state shifts.
	FluentInOut = CubicBezier(0.4, 0.0, 0.2, 1.0)
	// FluentSnap is a crisp responsive snap curve for focus and overlays.
	FluentSnap = CubicBezier(0.22, 1.0, 0.36, 1.0)
)

// Eval evaluates the cubic-bezier curve at normalized progress t (clamped to
// [0, 1]) with zero heap allocations.
func (c Curve) Eval(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	if c.X1 == c.Y1 && c.X2 == c.Y2 {
		return t
	}

	cx := 3.0 * c.X1
	bx := 3.0*(c.X2-c.X1) - cx
	ax := 1.0 - cx - bx

	cy := 3.0 * c.Y1
	by := 3.0*(c.Y2-c.Y1) - cy
	ay := 1.0 - cy - by

	// Solve sampleX(u) == t using Newton-Raphson with bisection fallback.
	u := t
	const eps = 1e-7
	for i := 0; i < 8; i++ {
		err := ((ax*u+bx)*u+cx)*u - t
		if math.Abs(err) < eps {
			return ((ay*u+by)*u + cy) * u
		}
		dx := (3.0*ax*u+2.0*bx)*u + cx
		if math.Abs(dx) < 1e-6 {
			break
		}
		next := u - err/dx
		if next < 0 || next > 1 {
			break
		}
		u = next
	}

	lo, hi := 0.0, 1.0
	u = t
	for i := 0; i < 24; i++ {
		x := ((ax*u+bx)*u + cx) * u
		if math.Abs(x-t) < eps {
			break
		}
		if t > x {
			lo = u
		} else {
			hi = u
		}
		u = 0.5 * (lo + hi)
	}
	return ((ay*u+by)*u + cy) * u
}

// Transition tracks a time-bounded eased transition in [0, 1].
// When animated is false, it snaps immediately to 1.0 (honoring reduced motion).
type Transition struct {
	StartAt  time.Time
	Duration time.Duration
	Active   bool
}

// Start begins (or restarts) a transition at timestamp now lasting dur.
func (tr *Transition) Start(now time.Time, dur time.Duration) {
	tr.StartAt = now
	tr.Duration = dur
	tr.Active = true
}

// Value returns the eased progress in [0, 1] at timestamp now.
// When animated is false, or when the transition has not started or has
// non-positive duration, Value returns 1.0 immediately.
func (tr Transition) Value(now time.Time, curve Curve, animated bool) float64 {
	if !animated || !tr.Active || tr.Duration <= 0 {
		return 1.0
	}
	elapsed := now.Sub(tr.StartAt)
	if elapsed <= 0 {
		return 0.0
	}
	if elapsed >= tr.Duration {
		return 1.0
	}
	progress := float64(elapsed) / float64(tr.Duration)
	return curve.Eval(progress)
}

// Done reports whether the transition has completed at timestamp now.
// Always returns true when animated is false.
func (tr Transition) Done(now time.Time, animated bool) bool {
	if !animated || !tr.Active || tr.Duration <= 0 {
		return true
	}
	return now.Sub(tr.StartAt) >= tr.Duration
}
