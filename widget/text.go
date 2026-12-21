// Package widget provides composable, theme-aware starter UI components built
// on top of pulse, gfx, clock, cache, layout, and theme with zero external
// dependencies and zero package-level mutable globals.
package widget

import (
	"strings"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// TruncateToWidth shortens s so its terminal display width does not exceed
// maxW cells, appending '…' when truncation occurs.
func TruncateToWidth(s string, maxW int) string {
	if maxW <= 0 || s == "" {
		return ""
	}
	if gfx.StringWidth(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}

	limit := maxW - 1
	var b strings.Builder
	b.Grow(len(s))
	w := 0
	for _, r := range s {
		rw := gfx.RuneWidth(r)
		if w+rw > limit {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

// WrapText wraps s to fit within width terminal cells per line, preserving
// explicit newlines and wrapping on spaces when possible before falling back
// to rune-level hard wrapping for oversized tokens.
func WrapText(s string, width int) []string {
	if width <= 0 {
		return nil
	}
	paragraphs := strings.Split(s, "\n")
	lines := make([]string, 0, len(paragraphs))
	for _, para := range paragraphs {
		if para == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, wrapParagraph(para, width)...)
	}
	return lines
}

func wrapParagraph(para string, width int) []string {
	if gfx.StringWidth(para) <= width {
		return []string{para}
	}

	var out []string
	var cur strings.Builder
	curW := 0

	words := strings.Split(para, " ")
	for _, word := range words {
		wordW := gfx.StringWidth(word)

		if curW > 0 {
			if curW+1+wordW <= width {
				cur.WriteByte(' ')
				cur.WriteString(word)
				curW += 1 + wordW
				continue
			}
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
		}

		if wordW <= width {
			cur.WriteString(word)
			curW = wordW
			continue
		}

		// Hard-wrap a single token wider than width by rune display width.
		for _, r := range word {
			rw := gfx.RuneWidth(r)
			if rw > width && curW == 0 {
				// Single wide rune exceeds a 1-cell column; emit it on its own line.
				cur.WriteRune(r)
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
				continue
			}
			if curW > 0 && curW+rw > width {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += rw
		}
	}

	if curW > 0 || len(out) == 0 {
		out = append(out, cur.String())
	}
	return out
}

// Text is a simple wrapped styled text component implementing pulse.Component.
type Text struct {
	Content string
	Style   gfx.Style
	Fg      theme.Color
	Bg      theme.Color
	Bold    bool
	Dim     bool
	Italic  bool
}

var _ pulse.Component = (*Text)(nil)

// NewText constructs a Text component with the given content.
func NewText(content string) *Text {
	return &Text{Content: content}
}

// Update implements pulse.Component.
func (t *Text) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	return nil
}

// Render wraps t.Content to buf.Width and draws each visible line into buf.
func (t *Text) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	st := t.resolveStyle(ctx)
	lines := WrapText(t.Content, buf.Width)
	for y := 0; y < len(lines) && y < buf.Height; y++ {
		buf.WriteString(0, y, lines[y], st)
	}
}

func (t *Text) resolveStyle(ctx pulse.FrameContext) gfx.Style {
	if !t.Style.IsZero() {
		return t.Style
	}
	fg := t.Fg
	if !fg.Set {
		fg = ctx.Theme.Tokens.FgBase
	}
	st := ctx.Style(fg, t.Bg)
	if t.Bold {
		st = st.Bold()
	}
	if t.Dim {
		st = st.Dim()
	}
	if t.Italic {
		st = st.Italic()
	}
	return st
}
