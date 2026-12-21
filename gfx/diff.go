package gfx

import (
	"bytes"
	"strconv"
	"unicode/utf8"
)

const (
	syncBegin = "\x1b[?2026h"
	syncEnd   = "\x1b[?2026l"
	sgrReset  = "\x1b[0m"
)

// DiffOpts configures ANSI escape sequence generation in Diff.
type DiffOpts struct {
	// SyncOutput wraps non-empty frame updates in DEC synchronized output
	// markers (\x1b[?2026h ... \x1b[?2026l).
	SyncOutput bool
	// TrueColor enables 24-bit RGB SGR codes (38;2;r;g;b / 48;2;r;g;b).
	// When false, RGB colors are automatically downgraded to ANSI256.
	TrueColor bool
	// NoColor suppresses all foreground and background color SGR codes while
	// preserving non-color text attributes (bold, dim, underline, etc.).
	NoColor bool
}

func normalizeColor(c Color, opts DiffOpts) Color {
	if opts.NoColor || c.Kind == ColorNone {
		return Color{}
	}
	if !opts.TrueColor && c.Kind == ColorRGB {
		return ANSI256(c.ToANSI256())
	}
	return c
}

func normalizeStyle(s Style, opts DiffOpts) Style {
	return Style{
		Fg:    normalizeColor(s.Fg, opts),
		Bg:    normalizeColor(s.Bg, opts),
		Attrs: s.Attrs,
	}
}

func cellsEqualEffective(a, b Cell, opts DiffOpts) bool {
	if a.Rune != b.Rune || a.Width != b.Width {
		return false
	}
	if a.Style == b.Style {
		return true
	}
	return normalizeStyle(a.Style, opts) == normalizeStyle(b.Style, opts)
}

// Diff computes the minimal ANSI terminal update to transform prev into curr
// and appends it to dst. When prev is nil or has different dimensions, Diff
// emits a full paint of curr. If no cells differ, dst is not written to.
func Diff(prev, curr *Buffer, dst *bytes.Buffer, opts DiffOpts) {
	if curr == nil || dst == nil || curr.Width <= 0 || curr.Height <= 0 {
		return
	}

	fullPaint := prev == nil || prev.Width != curr.Width || prev.Height != curr.Height

	curX, curY := -1, -1
	var curStyle Style
	emitted := false

	var runeScratch [utf8.UTFMax]byte
	var escScratch [64]byte

	w := curr.Width
	h := curr.Height

	for y := 0; y < h; y++ {
		rowOff := y * w
		for x := 0; x < w; x++ {
			c := curr.Cells[rowOff+x]
			// Skip trailing continuation cells of wide runes.
			if c.Width == 0 {
				continue
			}

			if !fullPaint {
				p := prev.Cells[rowOff+x]
				if cellsEqualEffective(p, c, opts) {
					continue
				}
			}

			if !emitted {
				if opts.SyncOutput {
					dst.WriteString(syncBegin)
				}
				if fullPaint {
					dst.WriteString(sgrReset)
				}
				emitted = true
			}

			// Move cursor only when not already positioned at (x, y).
			if curX != x || curY != y {
				writeCUP(dst, escScratch[:0], x, y)
				curX = x
				curY = y
			}

			// Emit minimal SGR transition only when effective style changes.
			nextStyle := normalizeStyle(c.Style, opts)
			if nextStyle != curStyle {
				writeSGRDiff(dst, escScratch[:0], curStyle, nextStyle)
				curStyle = nextStyle
			}

			r := c.Rune
			cw := int(c.Width)
			if r == 0 {
				r = ' '
				cw = 1
			}
			// Guard against malformed wide cell at the right edge.
			if cw == 2 && x+1 >= w {
				r = ' '
				cw = 1
			}

			if r < utf8.RuneSelf {
				dst.WriteByte(byte(r))
			} else {
				n := utf8.EncodeRune(runeScratch[:], r)
				dst.Write(runeScratch[:n])
			}
			curX += cw
		}
	}

	if emitted {
		if !curStyle.IsZero() {
			dst.WriteString(sgrReset)
		}
		if opts.SyncOutput {
			dst.WriteString(syncEnd)
		}
	}
}

func writeCUP(dst *bytes.Buffer, buf []byte, x, y int) {
	if x == 0 && y == 0 {
		dst.WriteString("\x1b[H")
		return
	}
	buf = append(buf, '\x1b', '[')
	buf = strconv.AppendInt(buf, int64(y+1), 10)
	buf = append(buf, ';')
	buf = strconv.AppendInt(buf, int64(x+1), 10)
	buf = append(buf, 'H')
	dst.Write(buf)
}

func appendSep(buf []byte, first *bool) []byte {
	if !*first {
		buf = append(buf, ';')
	}
	*first = false
	return buf
}

func writeSGRDiff(dst *bytes.Buffer, buf []byte, prev, next Style) {
	if next.IsZero() {
		dst.WriteString(sgrReset)
		return
	}

	buf = append(buf, '\x1b', '[')
	first := true

	off := prev.Attrs &^ next.Attrs
	on := next.Attrs &^ prev.Attrs

	// SGR 22 disables both bold and dim; re-enable whichever remains active.
	var reenableBold, reenableDim bool
	if off&(AttrBold|AttrDim) != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '2', '2')
		reenableBold = next.Attrs&AttrBold != 0
		reenableDim = next.Attrs&AttrDim != 0
	}
	if off&AttrItalic != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '2', '3')
	}
	if off&AttrUnderline != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '2', '4')
	}
	if off&AttrBlink != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '2', '5')
	}
	if off&AttrReverse != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '2', '7')
	}
	if off&AttrStrike != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '2', '9')
	}

	if on&AttrBold != 0 || reenableBold {
		buf = appendSep(buf, &first)
		buf = append(buf, '1')
	}
	if on&AttrDim != 0 || reenableDim {
		buf = appendSep(buf, &first)
		buf = append(buf, '2')
	}
	if on&AttrItalic != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '3')
	}
	if on&AttrUnderline != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '4')
	}
	if on&AttrBlink != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '5')
	}
	if on&AttrReverse != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '7')
	}
	if on&AttrStrike != 0 {
		buf = appendSep(buf, &first)
		buf = append(buf, '9')
	}

	if prev.Fg != next.Fg {
		buf = appendColorSGR(buf, &first, next.Fg, false)
	}
	if prev.Bg != next.Bg {
		buf = appendColorSGR(buf, &first, next.Bg, true)
	}

	if first {
		return
	}
	buf = append(buf, 'm')
	dst.Write(buf)
}

func appendColorSGR(buf []byte, first *bool, c Color, bg bool) []byte {
	buf = appendSep(buf, first)
	switch c.Kind {
	case ColorNone:
		if bg {
			return append(buf, '4', '9')
		}
		return append(buf, '3', '9')
	case ColorANSI16:
		idx := c.Index
		if idx > 15 {
			idx = 15
		}
		var code int64
		if idx < 8 {
			if bg {
				code = 40 + int64(idx)
			} else {
				code = 30 + int64(idx)
			}
		} else {
			if bg {
				code = 100 + int64(idx-8)
			} else {
				code = 90 + int64(idx-8)
			}
		}
		return strconv.AppendInt(buf, code, 10)
	case ColorANSI256:
		if bg {
			buf = append(buf, '4', '8', ';', '5', ';')
		} else {
			buf = append(buf, '3', '8', ';', '5', ';')
		}
		return strconv.AppendInt(buf, int64(c.Index), 10)
	case ColorRGB:
		if bg {
			buf = append(buf, '4', '8', ';', '2', ';')
		} else {
			buf = append(buf, '3', '8', ';', '2', ';')
		}
		buf = strconv.AppendInt(buf, int64(c.R), 10)
		buf = append(buf, ';')
		buf = strconv.AppendInt(buf, int64(c.G), 10)
		buf = append(buf, ';')
		buf = strconv.AppendInt(buf, int64(c.B), 10)
		return buf
	default:
		if bg {
			return append(buf, '4', '9')
		}
		return append(buf, '3', '9')
	}
}
