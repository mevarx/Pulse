package widget

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
)

// DiffLineKind classifies a single line in a unified diff.
type DiffLineKind uint8

const (
	DiffContext DiffLineKind = iota
	DiffInsert
	DiffDelete
	DiffHeader
)

// DiffLine is a parsed line from a unified diff with line numbers.
type DiffLine struct {
	Kind    DiffLineKind
	OldLine int
	NewLine int
	Text    string
}

// ParseUnifiedDiff parses unified diff text into structured DiffLines.
func ParseUnifiedDiff(unified string) []DiffLine {
	if unified == "" {
		return nil
	}
	rawLines := strings.Split(strings.TrimRight(unified, "\n"), "\n")
	out := make([]DiffLine, 0, len(rawLines))
	oldNum, newNum := 0, 0

	for _, line := range rawLines {
		switch {
		case strings.HasPrefix(line, "@@"):
			oldNum, newNum = parseHunkHeader(line)
			out = append(out, DiffLine{Kind: DiffHeader, Text: line})
		case strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "diff "):
			out = append(out, DiffLine{Kind: DiffHeader, Text: line})
		case strings.HasPrefix(line, "+"):
			out = append(out, DiffLine{Kind: DiffInsert, NewLine: newNum, Text: line[1:]})
			if newNum > 0 {
				newNum++
			}
		case strings.HasPrefix(line, "-"):
			out = append(out, DiffLine{Kind: DiffDelete, OldLine: oldNum, Text: line[1:]})
			if oldNum > 0 {
				oldNum++
			}
		default:
			text := line
			if strings.HasPrefix(line, " ") {
				text = line[1:]
			}
			out = append(out, DiffLine{Kind: DiffContext, OldLine: oldNum, NewLine: newNum, Text: text})
			if oldNum > 0 {
				oldNum++
			}
			if newNum > 0 {
				newNum++
			}
		}
	}
	return out
}

func parseHunkHeader(line string) (oldStart, newStart int) {
	// Parse "@@ -a,b +c,d @@ ..."
	fields := strings.Fields(line)
	for _, f := range fields {
		if strings.HasPrefix(f, "-") && len(f) > 1 {
			oldStart = parseHunkNum(f[1:])
		} else if strings.HasPrefix(f, "+") && len(f) > 1 {
			newStart = parseHunkNum(f[1:])
		}
	}
	return oldStart, newStart
}

func parseHunkNum(s string) int {
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		s = s[:idx]
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// DiffView renders unified diff lines with two-band tinting: a distinct gutter
// tint (DiffInsertGutterBg / DiffDeleteGutterBg) and code body tint
// (DiffInsertBg / DiffDeleteBg).
type DiffView struct {
	lines []DiffLine
}

var _ pulse.Component = (*DiffView)(nil)

// NewDiffView constructs a DiffView from unified diff text.
func NewDiffView(unified string) *DiffView {
	return &DiffView{lines: ParseUnifiedDiff(unified)}
}

// SetDiff replaces the displayed diff from unified diff text.
func (d *DiffView) SetDiff(unified string) {
	d.lines = ParseUnifiedDiff(unified)
}

// SetLines replaces the displayed diff lines directly.
func (d *DiffView) SetLines(lines []DiffLine) {
	d.lines = make([]DiffLine, len(lines))
	copy(d.lines, lines)
}

// Lines returns a copy of the parsed diff lines.
func (d *DiffView) Lines() []DiffLine {
	if len(d.lines) == 0 {
		return nil
	}
	out := make([]DiffLine, len(d.lines))
	copy(out, d.lines)
	return out
}

// Height returns the number of rendered lines in the diff.
func (d *DiffView) Height() int {
	return len(d.lines)
}

// Update implements pulse.Component.
func (d *DiffView) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	return nil
}

// Render draws the unified diff lines into buf with two-band gutter/body tinting.
func (d *DiffView) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	const gutterW = 10 // " 123  123 +" or " 123      -"

	for y := 0; y < len(d.lines) && y < buf.Height; y++ {
		line := d.lines[y]

		if line.Kind == DiffHeader {
			hdrSt := ctx.Style(tok.Info, tok.BgElevated).Bold()
			buf.FillRect(0, y, buf.Width, 1, ' ', hdrSt)
			buf.WriteString(1, y, TruncateToWidth(line.Text, max(0, buf.Width-2)), hdrSt)
			continue
		}

		var gutterSt, bodySt gfx.Style
		var sign byte
		switch line.Kind {
		case DiffInsert:
			gutterSt = ctx.Style(tok.DiffInsertFg, tok.DiffInsertGutterBg).Bold()
			bodySt = ctx.Style(tok.DiffInsertFg, tok.DiffInsertBg)
			sign = '+'
		case DiffDelete:
			gutterSt = ctx.Style(tok.DiffDeleteFg, tok.DiffDeleteGutterBg).Bold()
			bodySt = ctx.Style(tok.DiffDeleteFg, tok.DiffDeleteBg)
			sign = '-'
		default:
			gutterSt = ctx.Style(tok.FgMuted, tok.BgSubtle)
			bodySt = ctx.Style(tok.FgBase, tok.BgBase)
			sign = ' '
		}

		gw := min(gutterW, buf.Width)
		buf.FillRect(0, y, gw, 1, ' ', gutterSt)
		if gw >= gutterW {
			gutter := fmt.Sprintf("%4s %4s%c", formatLineNum(line.OldLine), formatLineNum(line.NewLine), sign)
			buf.WriteString(0, y, gutter, gutterSt)
		} else if gw > 0 {
			buf.Set(0, y, rune(sign), gutterSt)
		}

		if buf.Width > gw {
			bodyW := buf.Width - gw
			buf.FillRect(gw, y, bodyW, 1, ' ', bodySt)
			if bodyW > 1 {
				code := TruncateToWidth(line.Text, bodyW-1)
				buf.WriteString(gw+1, y, code, bodySt)
			}
		}
	}
}

func formatLineNum(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}
