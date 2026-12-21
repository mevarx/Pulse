package widget

import (
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// ToastLevel classifies the visual severity of a Toast notification.
type ToastLevel uint8

const (
	ToastOK ToastLevel = iota
	ToastInfo
	ToastWarning
	ToastError
)

// DefaultToastTTL is used when Show is called with a non-positive ttl.
const DefaultToastTTL = 3 * time.Second

// Toast is a sequence-stamped transient notification banner using WCAG
// contrast-checked badge ink. Sequence stamping ensures stale expiration
// timers never dismiss a newer toast.
type Toast struct {
	seq       uint64
	active    bool
	level     ToastLevel
	text      string
	expiresAt time.Time
}

var _ pulse.Component = (*Toast)(nil)

// NewToast constructs an inactive Toast.
func NewToast() *Toast {
	return &Toast{}
}

// Show displays a new toast, increments the sequence number, and returns the
// sequence stamp so callers can guard delayed expiry messages with Expire(seq).
func (t *Toast) Show(level ToastLevel, text string, now time.Time, ttl time.Duration) uint64 {
	if ttl <= 0 {
		ttl = DefaultToastTTL
	}
	t.seq++
	t.active = true
	t.level = level
	t.text = text
	if !now.IsZero() {
		t.expiresAt = now.Add(ttl)
	} else {
		t.expiresAt = time.Time{}
	}
	return t.seq
}

// Expire clears the toast only if seq matches the current toast's sequence
// number. Stale expirations return false and leave the current toast intact.
func (t *Toast) Expire(seq uint64) bool {
	if !t.active || seq != t.seq {
		return false
	}
	t.active = false
	t.text = ""
	t.expiresAt = time.Time{}
	return true
}

// Tick advances the toast against now, dismissing it once its TTL elapses.
// It returns whether the toast remains active.
func (t *Toast) Tick(now time.Time) bool {
	if !t.active {
		return false
	}
	if !t.expiresAt.IsZero() && !now.IsZero() && !now.Before(t.expiresAt) {
		t.active = false
		t.text = ""
		t.expiresAt = time.Time{}
		return false
	}
	return true
}

// Dismiss clears any active toast immediately.
func (t *Toast) Dismiss() {
	t.active = false
	t.text = ""
	t.expiresAt = time.Time{}
}

// Active reports whether a toast is currently visible.
func (t *Toast) Active() bool { return t.active }

// Seq returns the current sequence stamp.
func (t *Toast) Seq() uint64 { return t.seq }

// Text returns the current toast text.
func (t *Toast) Text() string { return t.text }

// Level returns the current toast severity level.
func (t *Toast) Level() ToastLevel { return t.level }

// Update checks expiration on incoming TickMsgs.
func (t *Toast) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	if _, ok := msg.(pulse.TickMsg); ok {
		t.Tick(ctx.Now)
	}
	return nil
}

// Render draws the active toast into row 0 of buf with a contrast-checked badge
// prefix and truncated message body.
func (t *Toast) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if !t.active || buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	fill, badge := toastStyle(tok, t.level)
	ink := theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, fill)

	bg := tok.BgElevated
	buf.FillRect(0, 0, buf.Width, 1, ' ', ctx.Style(tok.FgBase, bg))

	col := 0
	badgeStr := TruncateToWidth(" "+badge+" ", buf.Width)
	col += buf.WriteString(col, 0, badgeStr, ctx.Style(ink, fill).Bold())

	if col+1 < buf.Width && t.text != "" {
		buf.Set(col, 0, ' ', ctx.Style(tok.FgBase, bg))
		col++
		msg := TruncateToWidth(t.text, buf.Width-col)
		buf.WriteString(col, 0, msg, ctx.Style(tok.FgBase, bg))
	}
}

func toastStyle(tok theme.Tokens, level ToastLevel) (fill theme.Color, badge string) {
	switch level {
	case ToastOK:
		return tok.Success, "OK"
	case ToastWarning:
		return tok.Warning, "WARN"
	case ToastError:
		return tok.Error, "ERR"
	default:
		return tok.Info, "INFO"
	}
}
