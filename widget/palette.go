package widget

import (
	"fmt"
	"sort"
	"strings"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// PaletteCommand is one action listed in a CommandPalette. Run is invoked when
// the command is chosen; when nil, CommandPalette.OnRun is used as fallback.
type PaletteCommand struct {
	ID          string
	Title       string
	Description string
	Category    string
	KeyHint     string
	Keywords    []string
	Disabled    bool
	Run         func() pulse.Cmd
}

// CommandPalette is a reusable fuzzy-searchable command launcher with keyboard
// navigation, key-hint pills, matched-character highlighting, disabled-command
// skipping, and a Liquid Glass modal Layer. It implements pulse.Component for
// inline rendering and Layer for OverlayStack composition.
type CommandPalette struct {
	Title      string
	Input      *TextInput
	Commands   []PaletteCommand
	Material   gfx.Material
	MaxVisible int

	// OnRun fires for a chosen command that has no Run callback.
	OnRun func(cmd PaletteCommand) pulse.Cmd
	// OnClose fires when the palette is dismissed with Esc or after a command
	// runs, allowing the caller to pop its overlay.
	OnClose func() pulse.Cmd

	matches  []paletteMatch
	selected int
	offset   int
	pageSize int
}

type paletteMatch struct {
	index     int
	score     int
	positions []int
}

var _ pulse.Component = (*CommandPalette)(nil)

// NewCommandPalette constructs a focused, focused-input CommandPalette with
// Liquid Glass styling and fuzzy matching enabled.
func NewCommandPalette(commands ...PaletteCommand) *CommandPalette {
	in := NewTextInput()
	in.Prompt = "❯ "
	in.Placeholder = "Type a command..."
	in.Focus()
	p := &CommandPalette{
		Title:      "Command Palette",
		Input:      in,
		Commands:   append([]PaletteCommand(nil), commands...),
		Material:   gfx.MaterialGlass,
		MaxVisible: 8,
	}
	p.applyFilter()
	return p
}

// SetCommands replaces the palette commands and reapplies the active query.
func (p *CommandPalette) SetCommands(commands []PaletteCommand) {
	p.Commands = append([]PaletteCommand(nil), commands...)
	p.offset = 0
	p.applyFilter()
	p.selectFirstEnabled()
}

// Reset clears the query and resets selection to the first enabled command.
func (p *CommandPalette) Reset() {
	p.Input.SetValue("")
	p.selected = 0
	p.offset = 0
	p.applyFilter()
	p.selectFirstEnabled()
}

// Filtered returns a copy of the currently matching commands in display
// order.
func (p *CommandPalette) Filtered() []PaletteCommand {
	out := make([]PaletteCommand, 0, len(p.matches))
	for _, m := range p.matches {
		out = append(out, p.Commands[m.index])
	}
	return out
}

// Selected returns the currently highlighted command, if any.
func (p *CommandPalette) Selected() (PaletteCommand, bool) {
	if p.selected < 0 || p.selected >= len(p.matches) {
		return PaletteCommand{}, false
	}
	return p.Commands[p.matches[p.selected].index], true
}

// SelectedIndex returns the 0-based highlight position within Filtered(), or
// -1 when no commands match.
func (p *CommandPalette) SelectedIndex() int {
	if len(p.matches) == 0 {
		return -1
	}
	return p.selected
}

// Update handles query editing, fuzzy filtering, navigation, run, and dismiss.
func (p *CommandPalette) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	switch m := msg.(type) {
	case pulse.PasteMsg:
		prev := p.Input.Value()
		p.Input.Update(m, ctx)
		if p.Input.Value() != prev {
			p.onQueryChanged()
		}
		return nil
	case pulse.MouseMsg:
		switch m.Button {
		case term.MouseButtonWheelUp:
			p.move(-3)
		case term.MouseButtonWheelDown:
			p.move(3)
		}
		return nil
	case pulse.KeyMsg:
		switch m.String() {
		case "up", "ctrl+p":
			p.move(-1)
			return nil
		case "down", "ctrl+n":
			p.move(1)
			return nil
		case "pgup":
			p.move(-max(1, p.visibleRows()))
			return nil
		case "pgdn":
			p.move(max(1, p.visibleRows()))
			return nil
		case "esc":
			if p.OnClose != nil {
				return p.OnClose()
			}
			return nil
		case "enter":
			return p.activate()
		}
		prev := p.Input.Value()
		p.Input.Update(msg, ctx)
		if p.Input.Value() != prev {
			p.onQueryChanged()
		}
		return nil
	}
	return nil
}

func (p *CommandPalette) activate() pulse.Cmd {
	cmd, ok := p.Selected()
	if !ok || cmd.Disabled {
		return nil
	}
	var run pulse.Cmd
	if cmd.Run != nil {
		run = cmd.Run()
	} else if p.OnRun != nil {
		run = p.OnRun(cmd)
	}
	var closeCmd pulse.Cmd
	if p.OnClose != nil {
		closeCmd = p.OnClose()
	}
	return pulse.Sequence(closeCmd, run)
}

func (p *CommandPalette) onQueryChanged() {
	p.selected = 0
	p.offset = 0
	p.applyFilter()
	p.selectFirstEnabled()
}

func (p *CommandPalette) commandAt(matchPos int) PaletteCommand {
	return p.Commands[p.matches[matchPos].index]
}

func (p *CommandPalette) selectFirstEnabled() {
	if len(p.matches) == 0 {
		p.selected = 0
		return
	}
	for i := range p.matches {
		if !p.commandAt(i).Disabled {
			p.selected = i
			return
		}
	}
	p.selected = 0
}

func paletteDisplayTitle(c PaletteCommand) string {
	if c.Title != "" {
		return c.Title
	}
	return c.ID
}

func paletteSearchText(c PaletteCommand) string {
	parts := []string{paletteDisplayTitle(c)}
	if c.Category != "" {
		parts = append(parts, c.Category)
	}
	if len(c.Keywords) > 0 {
		parts = append(parts, strings.Join(c.Keywords, " "))
	}
	if c.Description != "" {
		parts = append(parts, c.Description)
	}
	return strings.Join(parts, " ")
}

func (p *CommandPalette) applyFilter() {
	query := strings.TrimSpace(p.Input.Value())
	p.matches = p.matches[:0]
	if query == "" {
		for i := range p.Commands {
			p.matches = append(p.matches, paletteMatch{index: i})
		}
	} else {
		for i := range p.Commands {
			score, pos, ok := FuzzyMatch(query, paletteSearchText(p.Commands[i]))
			if ok {
				p.matches = append(p.matches, paletteMatch{index: i, score: score, positions: pos})
			}
		}
		sort.SliceStable(p.matches, func(a, b int) bool {
			return p.matches[a].score > p.matches[b].score
		})
	}
	p.clampWindow()
}

func (p *CommandPalette) move(delta int) {
	if len(p.matches) == 0 || delta == 0 {
		return
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	remaining := delta
	if remaining < 0 {
		remaining = -remaining
	}
	pos := p.selected
	for remaining > 0 {
		nxt := pos + step
		if nxt < 0 || nxt >= len(p.matches) {
			break
		}
		pos = nxt
		if p.commandAt(pos).Disabled {
			continue
		}
		remaining--
	}
	if pos < 0 || pos >= len(p.matches) || p.commandAt(pos).Disabled {
		return
	}
	p.selected = pos
	p.clampWindow()
}

func (p *CommandPalette) visibleRows() int {
	rows := p.pageSize
	if rows <= 0 {
		rows = p.MaxVisible
	}
	if rows <= 0 {
		rows = 8
	}
	return rows
}

func (p *CommandPalette) clampWindow() {
	n := len(p.matches)
	if n == 0 {
		p.selected = 0
		p.offset = 0
		return
	}
	if p.selected >= n {
		p.selected = n - 1
	}
	if p.selected < 0 {
		p.selected = 0
	}
	vis := p.visibleRows()
	if p.selected < p.offset {
		p.offset = p.selected
	}
	if p.selected >= p.offset+vis {
		p.offset = p.selected - vis + 1
	}
	maxOff := max(0, n-vis)
	if p.offset > maxOff {
		p.offset = maxOff
	}
	if p.offset < 0 {
		p.offset = 0
	}
}

// Render draws the search input, command list, and key-hint footer into buf.
func (p *CommandPalette) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgBase
	buf.Clear(ctx.Style(tok.FgBase, bg))

	inBuf := gfx.NewBuffer(buf.Width, 1)
	p.Input.Render(ctx, inBuf)
	copyRow(buf, 0, inBuf, 0, 0)

	if buf.Height < 2 {
		return
	}
	lineSt := ctx.Style(tok.Separator, bg)
	for x := 0; x < buf.Width; x++ {
		buf.Set(x, 1, '─', lineSt)
	}

	listTop := 2
	footerY := -1
	if buf.Height >= 5 {
		footerY = buf.Height - 1
	}
	listH := buf.Height - listTop
	if footerY >= 0 {
		listH--
	}
	if listH <= 0 {
		return
	}
	p.pageSize = listH
	p.clampWindow()

	if len(p.matches) == 0 {
		buf.WriteString(2, listTop, TruncateToWidth("No matching commands", max(0, buf.Width-3)), ctx.Style(tok.FgMuted, bg))
		p.renderFooter(ctx, buf, footerY)
		return
	}

	for row := 0; row < listH; row++ {
		idx := p.offset + row
		if idx >= len(p.matches) {
			break
		}
		y := listTop + row
		m := p.matches[idx]
		cmd := p.Commands[m.index]
		isSel := idx == p.selected

		rowBg := bg
		titleStyle := ctx.Style(tok.FgBase, bg)
		descStyle := ctx.Style(tok.FgMuted, bg)
		markerStyle := ctx.Style(tok.Border, bg)
		if isSel {
			rowBg = tok.BgElevated
			buf.FillRect(0, y, buf.Width, 1, ' ', ctx.Style(tok.FgBase, rowBg))
			titleStyle = ctx.Style(tok.FgBase, rowBg).Bold()
			descStyle = ctx.Style(tok.FgSubtle, rowBg)
			markerStyle = ctx.Style(tok.Primary, rowBg).Bold()
		}
		if cmd.Disabled {
			titleStyle = ctx.Style(tok.FgMuted, rowBg)
			descStyle = ctx.Style(tok.FgMuted, rowBg)
		}

		marker := "  "
		if isSel {
			marker = "▌ "
		}
		cx := buf.WriteString(0, y, marker, markerStyle)

		contentEnd := buf.Width - 1
		keyHint := cmd.KeyHint
		khW := 0
		if keyHint != "" {
			khW = gfx.StringWidth(keyHint) + 2
			if khW+12 <= buf.Width {
				contentEnd = buf.Width - khW - 1
			} else {
				keyHint = ""
			}
		}

		title := paletteDisplayTitle(cmd)
		hlStyle := ctx.Style(tok.Primary, rowBg).Bold()
		if cmd.Disabled {
			hlStyle = ctx.Style(tok.FgMuted, rowBg).Bold()
		}
		cx = renderPaletteTitle(buf, cx, y, contentEnd-cx, title, m.positions, titleStyle, hlStyle)

		if cmd.Description != "" && cx+3 < contentEnd {
			cx += buf.WriteString(cx, y, "  ", descStyle)
			buf.WriteString(cx, y, TruncateToWidth(cmd.Description, contentEnd-cx), descStyle)
		}

		if keyHint != "" {
			kx := buf.Width - khW - 1
			kSt := ctx.Style(tok.Accent, tok.BgSurface).Bold()
			if isSel {
				kSt = ctx.Style(tok.OnPrimary, tok.Primary).Bold()
			}
			buf.WriteString(kx, y, " "+keyHint+" ", kSt)
		}
	}

	p.renderFooter(ctx, buf, footerY)
}

func renderPaletteTitle(buf *gfx.Buffer, x, y, maxW int, title string, positions []int, base, hl gfx.Style) int {
	if maxW <= 0 {
		return x
	}
	col := x
	pi := 0
	runi := 0
	for _, r := range title {
		rw := gfx.RuneWidth(r)
		if rw <= 0 {
			runi++
			continue
		}
		if col-x+rw > maxW {
			break
		}
		st := base
		for pi < len(positions) && positions[pi] < runi {
			pi++
		}
		if pi < len(positions) && positions[pi] == runi {
			st = hl
			pi++
		}
		buf.Set(col, y, r, st)
		col += rw
		runi++
	}
	return col
}

func (p *CommandPalette) renderFooter(ctx pulse.FrameContext, buf *gfx.Buffer, y int) {
	if y < 0 || y >= buf.Height {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgBase
	buf.FillRect(0, y, buf.Width, 1, ' ', ctx.Style(tok.FgMuted, bg))

	right := ""
	if len(p.matches) > 0 {
		right = fmt.Sprintf(" %d / %d ", p.SelectedIndex()+1, len(p.matches))
	}
	rw := gfx.StringWidth(right)
	hint := " ↑↓ navigate · Enter run · Esc close"
	left := TruncateToWidth(hint, max(0, buf.Width-rw))
	buf.WriteString(0, y, left, ctx.Style(tok.FgMuted, bg))
	if right != "" && buf.Width > rw {
		buf.WriteString(buf.Width-rw, y, right, ctx.Style(tok.FgSubtle, bg))
	}
}

// Layer returns a centered Liquid Glass modal layer rendering the palette,
// suitable for pulse.View.Layers or OverlayStack composition.
func (p *CommandPalette) Layer(ctx pulse.FrameContext, canvasW, canvasH, z int) gfx.Layer {
	maxVis := p.MaxVisible
	if maxVis <= 0 {
		maxVis = 8
	}
	rows := min(max(1, len(p.matches)), maxVis)
	if rows < 2 {
		rows = 2
	}
	mh := rows + 5

	mw := min(max(44, canvasW-8), 72)
	if canvasW > 0 {
		mw = min(mw, canvasW)
	}
	modal := NewModal(p.Title, mw, mh)
	modal.Material = p.Material
	modal.DimBackdrop = true

	tok := ctx.Theme.Tokens
	translucent := p.Material != gfx.MaterialSolid && !ctx.Caps.NoColor
	baseBg := ctx.Color(tok.BgBase)
	return modal.Layer(ctx, canvasW, canvasH, z, func(ctx pulse.FrameContext, inner gfx.SubView) {
		if inner.Width <= 0 || inner.Height <= 0 {
			return
		}
		body := gfx.NewBuffer(inner.Width, inner.Height)
		p.Render(ctx, body)
		for y := 0; y < inner.Height; y++ {
			for x := 0; x < inner.Width; x++ {
				c := body.At(x, y)
				if c.Width == 0 {
					continue
				}
				st := c.Style
				if translucent && st.Bg == baseBg {
					st.Bg = gfx.NoColor()
				}
				inner.Set(x, y, c.Rune, st)
			}
		}
	})
}
