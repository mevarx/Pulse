package widget

import (
	"strings"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
)

// HelpItem represents a single key-label shortcut pair rendered as a themed
// keycap pill paired with a concise description.
type HelpItem struct {
	Key      string
	Desc     string
	Disabled bool
}

// HelpGroup is a titled column of HelpItems for expanded cheat-sheet views.
type HelpGroup struct {
	Title string
	Items []HelpItem
}

// HelpBar renders crisp themed keycap help bars — compact single-line footers
// (with graceful right truncation and ellipsis) or multi-column cheat-sheets
// suitable for inline drawers or floating Liquid Glass modal overlays.
type HelpBar struct {
	Title    string
	Items    []HelpItem
	Groups   []HelpGroup
	Expanded bool
	Material gfx.Material

	// Separator between compact items (defaults to "  ").
	Separator string
	// Ellipsis shown when compact items exceed width (defaults to "…").
	Ellipsis string
}

var _ pulse.Component = (*HelpBar)(nil)

// NewHelpBar constructs a HelpBar with crisp keycap pills and Liquid Glass
// overlay support.
func NewHelpBar(items ...HelpItem) *HelpBar {
	return &HelpBar{
		Title:     "Keyboard Shortcuts",
		Items:     items,
		Material:  gfx.MaterialGlass,
		Separator: "  ",
		Ellipsis:  "…",
	}
}

// SetFromKeyMap populates HelpBar.Items from a *pulse.KeyMap context.
func (h *HelpBar) SetFromKeyMap(km *pulse.KeyMap, context string) {
	if km == nil {
		h.Items = nil
		return
	}
	bindings := km.HelpFor(context)
	items := make([]HelpItem, 0, len(bindings))
	for _, b := range bindings {
		if len(b.Keys) == 0 && b.Help == "" {
			continue
		}
		keyLabel := strings.Join(b.Keys, "/")
		desc := b.Help
		if desc == "" {
			desc = b.Action
		}
		items = append(items, HelpItem{Key: keyLabel, Desc: desc})
	}
	h.Items = items
}

// Toggle flips between compact single-line bar and expanded multi-column help.
func (h *HelpBar) Toggle() bool {
	h.Expanded = !h.Expanded
	return h.Expanded
}

// Update implements pulse.Component.
func (h *HelpBar) Update(_ pulse.Msg, _ pulse.FrameContext) pulse.Cmd { return nil }

// Render renders either the single-line keycap bar or the multi-column
// cheat-sheet into buf.
func (h *HelpBar) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}
	if h.Expanded && len(h.Groups) > 0 && buf.Height >= 3 {
		h.renderColumns(ctx, buf, ctx.Theme.Tokens.BgSubtle)
		return
	}
	h.renderCompact(ctx, buf, 0, buf.Width, ctx.Theme.Tokens.BgElevated)
}

// Layer returns a centered Liquid Glass modal cheat-sheet layer for OverlayStack
// / pulse.View.Layers compositing.
func (h *HelpBar) Layer(ctx pulse.FrameContext, canvasW, canvasH, z int) gfx.Layer {
	w := min(max(36, canvasW-4), 84)
	maxRows := 4
	for _, g := range h.Groups {
		rows := len(g.Items)
		if g.Title != "" {
			rows++
		}
		if rows > maxRows {
			maxRows = rows
		}
	}
	if len(h.Groups) == 0 && len(h.Items) > 0 {
		maxRows = (len(h.Items) + 1) / 2
	}
	mh := min(max(8, canvasH-4), maxRows+5)

	title := h.Title
	if title == "" {
		title = "Keyboard Shortcuts"
	}
	modal := NewModal(title, w, mh)
	modal.Material = h.Material
	modal.DimBackdrop = true

	return modal.Layer(ctx, canvasW, canvasH, z, func(ctx pulse.FrameContext, inner gfx.SubView) {
		tmp := gfx.NewBuffer(inner.Width, inner.Height)
		bg := ctx.Theme.Tokens.BgSubtle
		if modal.Material == gfx.MaterialSolid {
			bg = ctx.Theme.Tokens.BgElevated
		}
		tmp.Clear(ctx.Style(ctx.Theme.Tokens.FgBase, bg))
		h.renderColumnsTo(ctx, tmp, bg)
		for y := 0; y < inner.Height; y++ {
			for x := 0; x < inner.Width; x++ {
				c := tmp.At(x, y)
				if c.Width == 0 {
					continue
				}
				inner.Set(x, y, c.Rune, c.Style)
			}
		}
	})
}

func (h *HelpBar) renderCompact(ctx pulse.FrameContext, buf *gfx.Buffer, y, w int, bg theme.Color) {
	tok := ctx.Theme.Tokens
	buf.FillRect(0, y, w, 1, ' ', ctx.Style(tok.FgBase, bg))

	sep := h.Separator
	if sep == "" {
		sep = "  "
	}
	sepW := gfx.StringWidth(sep)
	ellipsis := h.Ellipsis
	if ellipsis == "" {
		ellipsis = "…"
	}
	ellW := gfx.StringWidth(ellipsis)

	keySt := ctx.Style(tok.Accent, tok.BgSurface).Bold()
	descSt := ctx.Style(tok.FgSubtle, bg)
	ellSt := ctx.Style(tok.FgMuted, bg)

	cx := 1
	first := true
	for _, it := range h.Items {
		if it.Disabled || it.Key == "" {
			continue
		}
		keyPill := " " + it.Key + " "
		descPart := ""
		if it.Desc != "" {
			descPart = " " + it.Desc
		}
		need := gfx.StringWidth(keyPill) + gfx.StringWidth(descPart)
		if !first {
			need += sepW
		}
		if cx+need > w-1 {
			if cx+ellW < w {
				buf.WriteString(cx, y, ellipsis, ellSt)
			}
			break
		}
		if !first {
			cx += sepW
		}
		cx += buf.WriteString(cx, y, keyPill, keySt)
		if descPart != "" {
			cx += buf.WriteString(cx, y, descPart, descSt)
		}
		first = false
	}
}

func (h *HelpBar) renderColumns(ctx pulse.FrameContext, buf *gfx.Buffer, bg theme.Color) {
	tok := ctx.Theme.Tokens
	buf.Clear(ctx.Style(tok.FgBase, bg))
	h.renderColumnsTo(ctx, buf, bg)
}

func (h *HelpBar) renderColumnsTo(ctx pulse.FrameContext, buf *gfx.Buffer, bg theme.Color) {
	tok := ctx.Theme.Tokens
	groups := h.Groups
	if len(groups) == 0 && len(h.Items) > 0 {
		mid := (len(h.Items) + 1) / 2
		groups = []HelpGroup{
			{Title: "Shortcuts", Items: h.Items[:mid]},
			{Title: "More", Items: h.Items[mid:]},
		}
	}
	if len(groups) == 0 {
		return
	}

	cols := len(groups)
	gap := 2
	colW := max(14, (buf.Width-gap*(cols-1)-2)/cols)
	titleSt := ctx.Style(tok.Primary, bg).Bold()
	keySt := ctx.Style(tok.Accent, tok.BgSurface).Bold()
	descSt := ctx.Style(tok.FgBase, bg)

	for gi, g := range groups {
		cx := 1 + gi*(colW+gap)
		if cx >= buf.Width-2 {
			break
		}
		effW := min(colW, buf.Width-cx-1)
		y := 0
		if g.Title != "" && y < buf.Height {
			buf.WriteString(cx, y, TruncateToWidth(strings.ToUpper(g.Title), effW), titleSt)
			y++
		}
		maxKeyW := 0
		for _, it := range g.Items {
			if it.Disabled {
				continue
			}
			if kw := gfx.StringWidth(it.Key) + 2; kw > maxKeyW {
				maxKeyW = kw
			}
		}
		maxKeyW = min(maxKeyW, max(4, effW/2))

		for _, it := range g.Items {
			if it.Disabled || y >= buf.Height {
				continue
			}
			keyPill := " " + it.Key + " "
			buf.WriteString(cx, y, TruncateToWidth(keyPill, maxKeyW), keySt)
			descX := cx + maxKeyW + 1
			if descX < cx+effW {
				buf.WriteString(descX, y, TruncateToWidth(it.Desc, cx+effW-descX), descSt)
			}
			y++
		}
	}
}
