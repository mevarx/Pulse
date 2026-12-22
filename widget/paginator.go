package widget

import (
	"fmt"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// PaginatorStyle selects how Paginator renders page state.
type PaginatorStyle uint8

const (
	// PaginatorDots renders themed active/inactive dot pills (● ○ ○).
	PaginatorDots PaginatorStyle = iota
	// PaginatorArabic renders a crisp compact page badge ( 1 / 5 ).
	PaginatorArabic
	// PaginatorBar renders a sleek mini sub-cell progress track paired with page numbers.
	PaginatorBar
)

// String returns the canonical lowercase name of PaginatorStyle.
func (s PaginatorStyle) String() string {
	switch s {
	case PaginatorDots:
		return "dots"
	case PaginatorArabic:
		return "arabic"
	case PaginatorBar:
		return "bar"
	default:
		return "dots"
	}
}

// Paginator tracks 0-indexed page state, calculates slice bounds cleanly, and
// renders themed dot, arabic-badge, or sub-cell progress pagination indicators.
type Paginator struct {
	Style      PaginatorStyle
	Page       int
	PerPage    int
	TotalPages int

	ActiveDot   rune
	InactiveDot rune
	MaxDots     int // Caps rendered dot count before switching to compact arabic badge.
}

var _ pulse.Component = (*Paginator)(nil)

// NewPaginator constructs a Paginator with themed dots and perPage items/page.
func NewPaginator(perPage int) *Paginator {
	if perPage < 1 {
		perPage = 1
	}
	return &Paginator{
		Style:       PaginatorDots,
		PerPage:     perPage,
		TotalPages:  1,
		ActiveDot:   '●',
		InactiveDot: '○',
		MaxDots:     12,
	}
}

// SetTotalItems recomputes TotalPages from item count and clamps Page safely.
func (p *Paginator) SetTotalItems(items int) int {
	if p.PerPage < 1 {
		p.PerPage = 1
	}
	if items <= 0 {
		p.TotalPages = 1
		p.Page = 0
		return 1
	}
	n := (items + p.PerPage - 1) / p.PerPage
	p.TotalPages = n
	if p.Page >= n {
		p.Page = n - 1
	}
	if p.Page < 0 {
		p.Page = 0
	}
	return n
}

// GetSliceBounds returns the [start, end) slice range for the current page.
func (p *Paginator) GetSliceBounds(length int) (start, end int) {
	if length <= 0 || p.PerPage < 1 {
		return 0, 0
	}
	start = p.Page * p.PerPage
	if start >= length {
		return length, length
	}
	end = min(start+p.PerPage, length)
	return start, end
}

// ItemsOnPage returns the number of items visible on the current page.
func (p *Paginator) ItemsOnPage(totalItems int) int {
	start, end := p.GetSliceBounds(totalItems)
	return max(0, end-start)
}

// PrevPage moves one page backward (clamped to page 0).
func (p *Paginator) PrevPage() bool {
	if p.Page > 0 {
		p.Page--
		return true
	}
	return false
}

// NextPage moves one page forward (clamped to TotalPages-1).
func (p *Paginator) NextPage() bool {
	if p.Page < max(0, p.TotalPages-1) {
		p.Page++
		return true
	}
	return false
}

// FirstPage jumps to page 0.
func (p *Paginator) FirstPage() { p.Page = 0 }

// LastPage jumps to the final page.
func (p *Paginator) LastPage() {
	if p.TotalPages > 0 {
		p.Page = p.TotalPages - 1
	} else {
		p.Page = 0
	}
}

// OnFirstPage reports whether Page is 0.
func (p *Paginator) OnFirstPage() bool { return p.Page <= 0 }

// OnLastPage reports whether Page is the final page.
func (p *Paginator) OnLastPage() bool { return p.Page >= max(0, p.TotalPages-1) }

// Update handles left/right/h/l/pgup/pgdown/home/end/g/G pagination keys.
func (p *Paginator) Update(msg pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	k, ok := msg.(pulse.KeyMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "left", "h", "pgup":
		p.PrevPage()
	case "right", "l", "pgdown":
		p.NextPage()
	case "home", "g":
		p.FirstPage()
	case "end", "G":
		p.LastPage()
	}
	return nil
}

// Render paints the pagination control centered vertically on row 0 of buf.
func (p *Paginator) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	p.renderAt(ctx, buf, 0, 0, buf.Width, theme.Color{})
}

func (p *Paginator) renderAt(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, w int, bg theme.Color) int {
	if w <= 0 || y < 0 || y >= buf.Height {
		return 0
	}
	tok := ctx.Theme.Tokens
	total := max(1, p.TotalPages)
	cur := max(0, min(total-1, p.Page))

	maxDots := p.MaxDots
	if maxDots <= 0 {
		maxDots = 12
	}

	style := p.Style
	if style == PaginatorDots && (total > maxDots || total*2 > w) {
		style = PaginatorArabic
	}

	switch style {
	case PaginatorDots:
		act := p.ActiveDot
		if act == 0 {
			act = '●'
		}
		inact := p.InactiveDot
		if inact == 0 {
			inact = '○'
		}
		col := x
		actSt := ctx.Style(tok.Primary, bg).Bold()
		inactSt := ctx.Style(tok.FgMuted, bg)
		for i := 0; i < total && col < x+w; i++ {
			if i == cur {
				buf.Set(col, y, act, actSt)
			} else {
				buf.Set(col, y, inact, inactSt)
			}
			col++
			if i < total-1 && col < x+w {
				buf.Set(col, y, ' ', gfx.Style{Bg: ctx.Color(bg)})
				col++
			}
		}
		return col - x

	case PaginatorBar:
		label := fmt.Sprintf(" %d/%d ", cur+1, total)
		labelW := gfx.StringWidth(label)
		trackW := w - labelW
		if trackW < 4 {
			ink := theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Primary)
			return buf.WriteString(x, y, TruncateToWidth(label, w), ctx.Style(ink, tok.Primary).Bold())
		}
		ratio := float64(cur+1) / float64(total)
		bar := NewProgressBar()
		bar.ShowPercent = false
		bar.Style = ProgressLine
		bar.SetPercent(ratio)
		bar.renderAt(ctx, buf, x, y, trackW, bg)
		n := buf.WriteString(x+trackW, y, label, ctx.Style(tok.FgSubtle, bg).Bold())
		return trackW + n

	default:
		badge := fmt.Sprintf(" %d / %d ", cur+1, total)
		ink := theme.BadgeInk(ctx.Theme.Overrides.BadgeDarkInk, ctx.Theme.Overrides.BadgeLightInk, tok.Primary)
		return buf.WriteString(x, y, TruncateToWidth(badge, w), ctx.Style(ink, tok.Primary).Bold())
	}
}
