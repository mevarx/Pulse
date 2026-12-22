package widget

import (
	"fmt"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// Stopwatch tracks elapsed time deterministically from FrameContext.Now (zero
// global IDs, zero leaked tickers, zero idle ticks when paused).
type Stopwatch struct {
	Label    string
	ShowTent bool // Show tenths of a second (MM:SS.d).

	running bool
	startAt time.Time
	accum   time.Duration
	laps    []time.Duration
}

var _ pulse.Component = (*Stopwatch)(nil)

// NewStopwatch constructs a paused Stopwatch ready to start at any timestamp.
func NewStopwatch(label string) *Stopwatch {
	return &Stopwatch{
		Label:    label,
		ShowTent: true,
	}
}

// Start begins counting from now. No-op if already running.
func (s *Stopwatch) Start(now time.Time) {
	if s.running {
		return
	}
	s.running = true
	s.startAt = now
}

// Stop pauses counting and folds elapsed delta into the accumulator.
func (s *Stopwatch) Stop(now time.Time) {
	if !s.running {
		return
	}
	if !s.startAt.IsZero() && now.After(s.startAt) {
		s.accum += now.Sub(s.startAt)
	}
	s.running = false
	s.startAt = time.Time{}
}

// Toggle starts a paused stopwatch or pauses a running one.
func (s *Stopwatch) Toggle(now time.Time) bool {
	if s.running {
		s.Stop(now)
	} else {
		s.Start(now)
	}
	return s.running
}

// Reset clears elapsed time and recorded laps. If running, restarts from now.
func (s *Stopwatch) Reset(now time.Time) {
	s.accum = 0
	s.laps = nil
	if s.running {
		s.startAt = now
	} else {
		s.startAt = time.Time{}
	}
}

// Lap records the current elapsed time and returns it.
func (s *Stopwatch) Lap(now time.Time) time.Duration {
	el := s.Elapsed(now)
	s.laps = append(s.laps, el)
	return el
}

// Laps returns a copy of recorded lap timestamps.
func (s *Stopwatch) Laps() []time.Duration {
	if len(s.laps) == 0 {
		return nil
	}
	cp := make([]time.Duration, len(s.laps))
	copy(cp, s.laps)
	return cp
}

// Elapsed returns the deterministic elapsed duration as of now.
func (s *Stopwatch) Elapsed(now time.Time) time.Duration {
	el := s.accum
	if s.running && !s.startAt.IsZero() && now.After(s.startAt) {
		el += now.Sub(s.startAt)
	}
	return el
}

// Running reports whether the stopwatch is actively ticking.
func (s *Stopwatch) Running() bool { return s.running }

// NeedsTick reports whether the host View should keep LiveClock enabled.
func (s *Stopwatch) NeedsTick() bool { return s.running }

// Update anchors startAt on first frame if started with a zero timestamp.
func (s *Stopwatch) Update(_ pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if s.running && s.startAt.IsZero() && !ctx.Now.IsZero() {
		s.startAt = ctx.Now
	}
	return nil
}

// Render paints a status pill, label, and crisp tabular elapsed clock on row 0.
func (s *Stopwatch) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	tok := ctx.Theme.Tokens
	bg := theme.Color{}
	col := 0

	badgeText := " ‖ PAUSE "
	badgeBg := tok.BgSurface
	badgeFg := tok.FgSubtle
	if s.running {
		badgeText = " ● RUN "
		badgeBg = tok.Success
		badgeFg = theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Success)
	}
	col += buf.WriteString(col, 0, TruncateToWidth(badgeText, buf.Width), ctx.Style(badgeFg, badgeBg).Bold())
	if col < buf.Width {
		buf.Set(col, 0, ' ', gfx.Style{Bg: ctx.Color(bg)})
		col++
	}
	if s.Label != "" && col < buf.Width {
		lbl := TruncateToWidth(s.Label, max(0, buf.Width-col-12))
		col += buf.WriteString(col, 0, lbl, ctx.Style(tok.FgSubtle, bg))
		if col < buf.Width {
			buf.Set(col, 0, ' ', gfx.Style{Bg: ctx.Color(bg)})
			col++
		}
	}
	clockStr := FormatDuration(s.Elapsed(ctx.Now), s.ShowTent)
	clockSt := ctx.Style(tok.FgBase, bg).Bold()
	if s.running {
		clockSt = ctx.Style(tok.Primary, bg).Bold()
	}
	buf.WriteString(col, 0, TruncateToWidth(clockStr, max(0, buf.Width-col)), clockSt)
}

// Timer is a deterministic countdown widget with an integrated visual progress
// bar, automatic urgency color shift (normal → warning → error/done), and
// strict zero-idle-tick behavior when paused or expired.
type Timer struct {
	Label    string
	Duration time.Duration
	ShowBar  bool
	ShowTent bool

	// OnTimeout fires once when remaining time reaches 0 while running.
	OnTimeout func() pulse.Cmd

	running       bool
	timedOutFired bool
	startAt       time.Time
	consumed      time.Duration
}

var _ pulse.Component = (*Timer)(nil)

// NewTimer constructs a paused countdown Timer for duration d.
func NewTimer(label string, d time.Duration) *Timer {
	if d < 0 {
		d = 0
	}
	return &Timer{
		Label:    label,
		Duration: d,
		ShowBar:  true,
		ShowTent: false,
	}
}

// Start begins or resumes counting down from now (no-op if already expired).
func (t *Timer) Start(now time.Time) {
	if t.running || t.TimedOut(now) {
		return
	}
	t.running = true
	t.startAt = now
}

// Stop pauses the countdown.
func (t *Timer) Stop(now time.Time) {
	if !t.running {
		return
	}
	if !t.startAt.IsZero() && now.After(t.startAt) {
		t.consumed += now.Sub(t.startAt)
	}
	t.running = false
	t.startAt = time.Time{}
}

// Toggle starts a paused timer or pauses a running timer.
func (t *Timer) Toggle(now time.Time) bool {
	if t.running {
		t.Stop(now)
	} else {
		t.Start(now)
	}
	return t.running
}

// Reset restores full Duration and clears any expired state.
func (t *Timer) Reset(now time.Time) {
	t.consumed = 0
	t.timedOutFired = false
	if t.running {
		t.startAt = now
	} else {
		t.startAt = time.Time{}
	}
}

// Remaining returns the clamped remaining duration as of now.
func (t *Timer) Remaining(now time.Time) time.Duration {
	used := t.consumed
	if t.running && !t.startAt.IsZero() && now.After(t.startAt) {
		used += now.Sub(t.startAt)
	}
	rem := t.Duration - used
	if rem < 0 {
		return 0
	}
	return rem
}

// Progress returns remaining fraction in [0, 1].
func (t *Timer) Progress(now time.Time) float64 {
	if t.Duration <= 0 {
		return 0
	}
	return float64(t.Remaining(now)) / float64(t.Duration)
}

// TimedOut reports whether the countdown reached zero.
func (t *Timer) TimedOut(now time.Time) bool {
	return t.Remaining(now) <= 0
}

// Running reports whether the timer is actively counting down.
func (t *Timer) Running() bool { return t.running }

// NeedsTick reports whether the host View should keep LiveClock enabled.
func (t *Timer) NeedsTick() bool { return t.running && !t.timedOutFired }

// Update checks timeout transitions and invokes OnTimeout exactly once.
func (t *Timer) Update(_ pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if !t.running {
		return nil
	}
	if t.startAt.IsZero() && !ctx.Now.IsZero() {
		t.startAt = ctx.Now
		return nil
	}
	if t.Remaining(ctx.Now) <= 0 {
		t.Stop(ctx.Now)
		t.consumed = t.Duration
		if !t.timedOutFired {
			t.timedOutFired = true
			if t.OnTimeout != nil {
				return t.OnTimeout()
			}
		}
	}
	return nil
}

// Render paints status pill, label, tabular countdown, and optional urgency bar.
func (t *Timer) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	tok := ctx.Theme.Tokens
	bg := theme.Color{}
	rem := t.Remaining(ctx.Now)
	ratio := t.Progress(ctx.Now)
	done := rem <= 0

	badgeText := " ‖ PAUSE "
	badgeBg := tok.BgSurface
	badgeFg := tok.FgSubtle
	accent := tok.Primary
	switch {
	case done:
		badgeText = " ✓ DONE "
		badgeBg = tok.Error
		badgeFg = theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Error)
		accent = tok.Error
	case t.running && ratio <= 0.15:
		badgeText = " ! LOW "
		badgeBg = tok.Error
		badgeFg = theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Error)
		accent = tok.Error
	case t.running && ratio <= 0.35:
		badgeText = " ● RUN "
		badgeBg = tok.Warning
		badgeFg = theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Warning)
		accent = tok.Warning
	case t.running:
		badgeText = " ● RUN "
		badgeBg = tok.Info
		badgeFg = theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Info)
		accent = tok.Primary
	}

	col := 0
	col += buf.WriteString(col, 0, TruncateToWidth(badgeText, buf.Width), ctx.Style(badgeFg, badgeBg).Bold())
	if col < buf.Width {
		buf.Set(col, 0, ' ', gfx.Style{Bg: ctx.Color(bg)})
		col++
	}
	if t.Label != "" && col < buf.Width {
		lbl := TruncateToWidth(t.Label, max(0, buf.Width-col-12))
		col += buf.WriteString(col, 0, lbl, ctx.Style(tok.FgSubtle, bg))
		if col < buf.Width {
			buf.Set(col, 0, ' ', gfx.Style{Bg: ctx.Color(bg)})
			col++
		}
	}

	clockStr := FormatDuration(rem, t.ShowTent)
	col += buf.WriteString(col, 0, TruncateToWidth(clockStr, max(0, buf.Width-col)), ctx.Style(accent, bg).Bold())

	if t.ShowBar && col+6 < buf.Width {
		buf.Set(col, 0, ' ', gfx.Style{Bg: ctx.Color(bg)})
		col++
		bar := NewProgressBar()
		bar.ShowPercent = false
		bar.Style = ProgressSmooth
		bar.FillStart = accent
		bar.FillEnd = tok.Accent
		bar.SetPercent(ratio)
		bar.renderAt(ctx, buf, col, 0, buf.Width-col, bg)
	}
}

// FormatDuration formats d as crisp tabular MM:SS, HH:MM:SS, or MM:SS.d.
func FormatDuration(d time.Duration, showTenths bool) string {
	if d < 0 {
		d = 0
	}
	totalSec := int64(d / time.Second)
	hrs := totalSec / 3600
	mins := (totalSec % 3600) / 60
	secs := totalSec % 60
	if showTenths {
		tenths := int64((d % time.Second) / (100 * time.Millisecond))
		if hrs > 0 {
			return fmt.Sprintf("%02d:%02d:%02d.%d", hrs, mins, secs, tenths)
		}
		return fmt.Sprintf("%02d:%02d.%d", mins, secs, tenths)
	}
	if hrs > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", hrs, mins, secs)
	}
	return fmt.Sprintf("%02d:%02d", mins, secs)
}
