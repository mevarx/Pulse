package widget

import (
	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// TreeNode is one node of a Tree. Nodes are mutable; set Expanded to show
// Children.
type TreeNode struct {
	ID       string
	Label    string
	Detail   string
	Children []*TreeNode
	Expanded bool
}

type treeRow struct {
	node   *TreeNode
	prefix string
}

// Tree is a collapsible tree view with box-drawing guides, disclosure glyphs,
// keyboard/mouse navigation, and selection highlight.
type Tree struct {
	roots    []*TreeNode
	sel      *TreeNode
	offset   int
	pageSize int
}

var _ pulse.Component = (*Tree)(nil)

// NewTree constructs a Tree with the given root nodes.
func NewTree(roots ...*TreeNode) *Tree {
	t := &Tree{pageSize: 10}
	t.SetRoots(roots...)
	return t
}

// SetRoots replaces the root nodes, keeping the selection when still present.
func (t *Tree) SetRoots(roots ...*TreeNode) {
	t.roots = append([]*TreeNode(nil), roots...)
	if t.sel != nil && len(t.findPath(t.sel)) == 0 {
		t.sel = nil
	}
	t.ensureSelection(t.visibleRows())
}

// Roots returns a copy of the root node slice.
func (t *Tree) Roots() []*TreeNode {
	return append([]*TreeNode(nil), t.roots...)
}

func flattenTree(nodes []*TreeNode, guides string, depth int, out *[]treeRow) {
	for i, n := range nodes {
		if n == nil {
			continue
		}
		last := i == len(nodes)-1
		prefix := ""
		if depth > 0 {
			if last {
				prefix = guides + "└─ "
			} else {
				prefix = guides + "├─ "
			}
		}
		*out = append(*out, treeRow{node: n, prefix: prefix})
		if n.Expanded && len(n.Children) > 0 {
			childGuides := guides
			if depth > 0 {
				if last {
					childGuides += "   "
				} else {
					childGuides += "│  "
				}
			}
			flattenTree(n.Children, childGuides, depth+1, out)
		}
	}
}

func (t *Tree) visibleRows() []treeRow {
	var rows []treeRow
	flattenTree(t.roots, "", 0, &rows)
	return rows
}

// findPath returns the chain of nodes from a root down to target (inclusive),
// or nil if target is not in the tree.
func (t *Tree) findPath(target *TreeNode) []*TreeNode {
	var walk func(nodes []*TreeNode, path []*TreeNode) []*TreeNode
	walk = func(nodes []*TreeNode, path []*TreeNode) []*TreeNode {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			next := append(path, n)
			if n == target {
				return append([]*TreeNode(nil), next...)
			}
			if got := walk(n.Children, next); got != nil {
				return got
			}
		}
		return nil
	}
	return walk(t.roots, nil)
}

func indexOfNode(rows []treeRow, n *TreeNode) int {
	for i, r := range rows {
		if r.node == n {
			return i
		}
	}
	return -1
}

// ensureSelection guarantees t.sel is a visible node (falling back to the
// nearest visible ancestor, then the first row).
func (t *Tree) ensureSelection(rows []treeRow) int {
	if len(rows) == 0 {
		t.sel = nil
		return -1
	}
	if t.sel != nil {
		if idx := indexOfNode(rows, t.sel); idx >= 0 {
			return idx
		}
		path := t.findPath(t.sel)
		for i := len(path) - 2; i >= 0; i-- {
			if idx := indexOfNode(rows, path[i]); idx >= 0 {
				t.sel = path[i]
				return idx
			}
		}
	}
	t.sel = rows[0].node
	return 0
}

// Selected returns the currently selected node, or nil for an empty tree.
func (t *Tree) Selected() *TreeNode {
	t.ensureSelection(t.visibleRows())
	return t.sel
}

// SelectedIndex returns the selected node's index among visible rows (-1 if empty).
func (t *Tree) SelectedIndex() int {
	return t.ensureSelection(t.visibleRows())
}

// VisibleCount returns the number of currently visible rows.
func (t *Tree) VisibleCount() int {
	return len(t.visibleRows())
}

// ToggleSelected expands or collapses the selected node (if it has children)
// and reports whether it is now expanded.
func (t *Tree) ToggleSelected() bool {
	n := t.Selected()
	if n == nil || len(n.Children) == 0 {
		return false
	}
	n.Expanded = !n.Expanded
	t.clampWindow()
	return n.Expanded
}

func setExpanded(nodes []*TreeNode, expanded bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		n.Expanded = expanded
		setExpanded(n.Children, expanded)
	}
}

// ExpandAll expands every node.
func (t *Tree) ExpandAll() {
	setExpanded(t.roots, true)
}

// CollapseAll collapses every node; the selection moves to its root ancestor.
func (t *Tree) CollapseAll() {
	var root *TreeNode
	if t.sel != nil {
		if path := t.findPath(t.sel); len(path) > 0 {
			root = path[0]
		}
	}
	setExpanded(t.roots, false)
	if root != nil {
		t.sel = root
	}
	t.clampWindow()
}

// RowAtY maps a y offset local to the rendered buffer to a visible node.
func (t *Tree) RowAtY(localY int) (*TreeNode, bool) {
	if localY < 0 {
		return nil, false
	}
	rows := t.visibleRows()
	idx := t.offset + localY
	if idx >= len(rows) {
		return nil, false
	}
	return rows[idx].node, true
}

// Select selects node n if it is currently visible.
func (t *Tree) Select(n *TreeNode) bool {
	if indexOfNode(t.visibleRows(), n) < 0 {
		return false
	}
	t.sel = n
	t.clampWindow()
	return true
}

// Update handles navigation, expand/collapse, and mouse-wheel scrolling.
func (t *Tree) Update(msg pulse.Msg, _ pulse.FrameContext) pulse.Cmd {
	switch m := msg.(type) {
	case pulse.MouseMsg:
		switch m.Button {
		case term.MouseButtonWheelUp:
			t.move(-3)
		case term.MouseButtonWheelDown:
			t.move(3)
		}
	case pulse.KeyMsg:
		switch m.String() {
		case "up", "k":
			t.move(-1)
		case "down", "j":
			t.move(1)
		case "pgup":
			t.move(-max(1, t.pageSize))
		case "pgdn":
			t.move(max(1, t.pageSize))
		case "home":
			t.moveTo(0)
		case "end":
			t.moveTo(t.VisibleCount() - 1)
		case "left", "h":
			t.collapseOrParent()
		case "right", "l":
			t.expandOrChild()
		case "enter", "space":
			t.ToggleSelected()
		}
	}
	return nil
}

func (t *Tree) move(delta int) {
	rows := t.visibleRows()
	idx := t.ensureSelection(rows)
	if idx < 0 {
		return
	}
	t.moveTo(idx + delta)
}

func (t *Tree) moveTo(idx int) {
	rows := t.visibleRows()
	if len(rows) == 0 {
		return
	}
	idx = max(0, min(idx, len(rows)-1))
	t.sel = rows[idx].node
	t.clampWindow()
}

func (t *Tree) collapseOrParent() {
	n := t.Selected()
	if n == nil {
		return
	}
	if n.Expanded && len(n.Children) > 0 {
		n.Expanded = false
		t.clampWindow()
		return
	}
	if path := t.findPath(n); len(path) >= 2 {
		t.sel = path[len(path)-2]
		t.clampWindow()
	}
}

func (t *Tree) expandOrChild() {
	n := t.Selected()
	if n == nil || len(n.Children) == 0 {
		return
	}
	if !n.Expanded {
		n.Expanded = true
		t.clampWindow()
		return
	}
	for _, c := range n.Children {
		if c != nil {
			t.sel = c
			t.clampWindow()
			return
		}
	}
}

func (t *Tree) clampWindow() {
	rows := t.visibleRows()
	idx := t.ensureSelection(rows)
	vis := max(1, t.pageSize)
	if idx >= 0 {
		if idx < t.offset {
			t.offset = idx
		}
		if idx >= t.offset+vis {
			t.offset = idx - vis + 1
		}
	}
	if maxOff := max(0, len(rows)-vis); t.offset > maxOff {
		t.offset = maxOff
	}
	if t.offset < 0 {
		t.offset = 0
	}
}

// Render draws visible nodes with guides, disclosure glyphs, and selection.
func (t *Tree) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return
	}

	tok := ctx.Theme.Tokens
	t.pageSize = buf.Height
	t.clampWindow()
	rows := t.visibleRows()
	selIdx := t.ensureSelection(rows)

	buf.FillRect(0, 0, buf.Width, buf.Height, ' ', ctx.Style(tok.FgBase, tok.BgBase))

	for y := 0; y < buf.Height; y++ {
		idx := t.offset + y
		if idx >= len(rows) {
			break
		}
		row := rows[idx]
		n := row.node
		isSel := idx == selIdx

		bg := tok.BgBase
		labelSt := ctx.Style(tok.FgBase, bg)
		guideSt := ctx.Style(tok.FgMuted, bg)
		glyphSt := ctx.Style(tok.Accent, bg)
		detailSt := ctx.Style(tok.FgMuted, bg)
		if len(n.Children) > 0 {
			labelSt = labelSt.Bold()
		}
		if isSel {
			bg = tok.BgSurface
			labelSt = ctx.Style(tok.Primary, bg).Bold()
			guideSt = ctx.Style(tok.FgMuted, bg)
			glyphSt = ctx.Style(tok.Primary, bg)
			detailSt = ctx.Style(tok.FgSubtle, bg)
			buf.FillRect(0, y, buf.Width, 1, ' ', labelSt)
		}

		col := 0
		if row.prefix != "" {
			col += buf.WriteString(col, y, TruncateToWidth(row.prefix, buf.Width-col), guideSt)
		}
		if col >= buf.Width {
			continue
		}
		glyph := "· "
		if len(n.Children) > 0 {
			if n.Expanded {
				glyph = "▾ "
			} else {
				glyph = "▸ "
			}
		}
		col += buf.WriteString(col, y, glyph, glyphSt)
		if col >= buf.Width {
			continue
		}
		label := TruncateToWidth(n.Label, buf.Width-col)
		col += buf.WriteString(col, y, label, labelSt)
		if n.Detail != "" && col+3 < buf.Width {
			col += buf.WriteString(col, y, "  ", detailSt)
			buf.WriteString(col, y, TruncateToWidth(n.Detail, buf.Width-col), detailSt)
		}
	}
}
