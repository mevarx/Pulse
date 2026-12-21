package widget

import (
	"strings"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// ListItem represents a selectable entry in a FilterList.
type ListItem struct {
	ID          string
	Title       string
	Description string
	FilterValue string
}

func (li ListItem) matchText() string {
	if li.FilterValue != "" {
		return li.FilterValue
	}
	if li.Description != "" {
		return li.Title + " " + li.Description
	}
	return li.Title
}

// FilterList is a filterable, scrollable list widget with live search input,
// keyboard navigation (up/down/j/k/pgup/pgdn), selection highlight, and scroll
// window clamping.
type FilterList struct {
	FilterInput *TextInput
	ShowFilter  bool

	items    []ListItem
	filtered []ListItem
	selected int
	offset   int
	pageSize int
}

var _ pulse.Component = (*FilterList)(nil)

// NewFilterList constructs a FilterList with live filtering enabled and focused.
func NewFilterList(items []ListItem) *FilterList {
	fi := NewTextInput()
	fi.Prompt = "/ "
	fi.Placeholder = "Filter..."
	fi.Focus()

	fl := &FilterList{
		FilterInput: fi,
		ShowFilter:  true,
		pageSize:    10,
	}
	fl.SetItems(items)
	return fl
}

// SetItems replaces the list's source items and reapplies the active filter.
func (fl *FilterList) SetItems(items []ListItem) {
	fl.items = make([]ListItem, len(items))
	copy(fl.items, items)
	fl.applyFilter()
}

// SetFilter updates the filter query and refreshes the filtered view.
func (fl *FilterList) SetFilter(query string) {
	fl.FilterInput.SetValue(query)
	fl.applyFilter()
}

// Filter returns the current filter query string.
func (fl *FilterList) Filter() string {
	return fl.FilterInput.Value()
}

// FocusFilter directs printable keystrokes into the live filter input.
func (fl *FilterList) FocusFilter() {
	fl.FilterInput.Focus()
}

// BlurFilter unfocuses the filter input so j/k keys navigate the list directly.
func (fl *FilterList) BlurFilter() {
	fl.FilterInput.Blur()
}

// FilterFocused reports whether the live filter input currently captures typing.
func (fl *FilterList) FilterFocused() bool {
	return fl.FilterInput.Focused()
}

// Filtered returns a copy of the currently matching items.
func (fl *FilterList) Filtered() []ListItem {
	if len(fl.filtered) == 0 {
		return nil
	}
	out := make([]ListItem, len(fl.filtered))
	copy(out, fl.filtered)
	return out
}

// SelectedIndex returns the 0-based index of the selected item in Filtered(),
// or -1 when no items match.
func (fl *FilterList) SelectedIndex() int {
	if len(fl.filtered) == 0 {
		return -1
	}
	return fl.selected
}

// Selected returns the currently highlighted ListItem, if any.
func (fl *FilterList) Selected() (ListItem, bool) {
	if len(fl.filtered) == 0 || fl.selected < 0 || fl.selected >= len(fl.filtered) {
		return ListItem{}, false
	}
	return fl.filtered[fl.selected], true
}

// Update handles list navigation and live filter input updates.
func (fl *FilterList) Update(msg pulse.Msg, ctx pulse.FrameContext) pulse.Cmd {
	switch m := msg.(type) {
	case pulse.PasteMsg:
		if fl.ShowFilter && fl.FilterInput.Focused() {
			prev := fl.FilterInput.Value()
			fl.FilterInput.Update(m, ctx)
			if fl.FilterInput.Value() != prev {
				fl.applyFilter()
			}
		}
	case pulse.MouseMsg:
		switch m.Button {
		case term.MouseButtonWheelUp:
			fl.move(-3)
		case term.MouseButtonWheelDown:
			fl.move(3)
		}
	case pulse.KeyMsg:
		switch m.String() {
		case "up", "ctrl+p":
			fl.move(-1)
			return nil
		case "down", "ctrl+n":
			fl.move(1)
			return nil
		case "pgup":
			fl.move(-max(1, fl.pageSize))
			return nil
		case "pgdn":
			fl.move(max(1, fl.pageSize))
			return nil
		}

		// When the filter input is not actively capturing runes, support vim j/k and '/'.
		if !fl.ShowFilter || !fl.FilterInput.Focused() {
			switch m.String() {
			case "j":
				fl.move(1)
				return nil
			case "k":
				fl.move(-1)
				return nil
			case "home":
				fl.selectIndex(0)
				return nil
			case "end":
				fl.selectIndex(len(fl.filtered) - 1)
				return nil
			case "/":
				if fl.ShowFilter {
					fl.FilterInput.Focus()
				}
				return nil
			}
			return nil
		}

		// Forward typing to the live filter input and refilter on change.
		prev := fl.FilterInput.Value()
		fl.FilterInput.Update(m, ctx)
		if fl.FilterInput.Value() != prev {
			fl.applyFilter()
		}
	}
	return nil
}

func (fl *FilterList) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(fl.FilterInput.Value()))
	fl.filtered = fl.filtered[:0]
	for _, it := range fl.items {
		if query == "" || strings.Contains(strings.ToLower(it.matchText()), query) {
			fl.filtered = append(fl.filtered, it)
		}
	}
	fl.clampSelection()
}

func (fl *FilterList) move(delta int) {
	if len(fl.filtered) == 0 {
		fl.selected = 0
		fl.offset = 0
		return
	}
	fl.selectIndex(fl.selected + delta)
}

func (fl *FilterList) selectIndex(idx int) {
	if len(fl.filtered) == 0 {
		fl.selected = 0
		fl.offset = 0
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(fl.filtered) {
		idx = len(fl.filtered) - 1
	}
	fl.selected = idx
	fl.clampWindow()
}

func (fl *FilterList) clampSelection() {
	if len(fl.filtered) == 0 {
		fl.selected = 0
		fl.offset = 0
		return
	}
	if fl.selected >= len(fl.filtered) {
		fl.selected = len(fl.filtered) - 1
	}
	if fl.selected < 0 {
		fl.selected = 0
	}
	fl.clampWindow()
}

func (fl *FilterList) clampWindow() {
	vis := fl.pageSize
	if vis <= 0 {
		vis = 1
	}
	if fl.selected < fl.offset {
		fl.offset = fl.selected
	}
	if fl.selected >= fl.offset+vis {
		fl.offset = fl.selected - vis + 1
	}
	maxOff := max(0, len(fl.filtered)-vis)
	if fl.offset > maxOff {
		fl.offset = maxOff
	}
	if fl.offset < 0 {
		fl.offset = 0
	}
}

// Render draws the filter input (when ShowFilter is true) and visible items
// into buf.
func (fl *FilterList) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	startY := 0

	if fl.ShowFilter {
		filterBuf := gfx.NewBuffer(buf.Width, 1)
		fl.FilterInput.Render(ctx, filterBuf)
		copyRow(buf, 0, filterBuf, 0, 0)
		startY = 1
	}

	listH := buf.Height - startY
	if listH <= 0 {
		return
	}
	fl.pageSize = listH
	fl.clampSelection()

	if len(fl.filtered) == 0 {
		buf.WriteString(1, startY, TruncateToWidth("No matching items", buf.Width-1), ctx.Style(tok.FgMuted, tok.BgElevated))
		return
	}

	for row := 0; row < listH; row++ {
		idx := fl.offset + row
		if idx >= len(fl.filtered) {
			break
		}
		item := fl.filtered[idx]
		y := startY + row
		isSel := idx == fl.selected

		bg := tok.BgBase
		titleSt := ctx.Style(tok.FgBase, bg)
		descSt := ctx.Style(tok.FgMuted, bg)
		prefix := "  "

		if isSel {
			bg = tok.BgSurface
			titleSt = ctx.Style(tok.Primary, bg).Bold()
			descSt = ctx.Style(tok.FgSubtle, bg)
			prefix = "▸ "
			buf.FillRect(0, y, buf.Width, 1, ' ', titleSt)
		}

		col := buf.WriteString(0, y, prefix, titleSt)
		if col >= buf.Width {
			continue
		}
		title := TruncateToWidth(item.Title, buf.Width-col)
		col += buf.WriteString(col, y, title, titleSt)

		if item.Description != "" && col+3 < buf.Width {
			col += buf.WriteString(col, y, " — ", descSt)
			desc := TruncateToWidth(item.Description, buf.Width-col)
			buf.WriteString(col, y, desc, descSt)
		}
	}
}

func copyRow(dst *gfx.Buffer, dstY int, src *gfx.Buffer, srcY, hOffset int) {
	if dst == nil || src == nil || dstY < 0 || dstY >= dst.Height || srcY < 0 || srcY >= src.Height {
		return
	}
	if hOffset < 0 {
		hOffset = 0
	}
	srcOff := srcY * src.Width
	for dx := 0; dx < dst.Width; dx++ {
		sx := dx + hOffset
		if sx >= src.Width {
			break
		}
		cell := src.Cells[srcOff+sx]
		if cell.Width == 0 {
			// Leading half was scrolled off the left edge; clear cleanly.
			if dx == 0 {
				dst.Set(dx, dstY, ' ', cell.Style)
			}
			continue
		}
		r := cell.Rune
		if r == 0 {
			r = ' '
		}
		if cell.Width == 2 && dx+1 >= dst.Width {
			dst.Set(dx, dstY, ' ', cell.Style)
			break
		}
		dst.Set(dx, dstY, r, cell.Style)
	}
}
