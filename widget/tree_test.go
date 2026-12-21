package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

func sampleTree() (*Tree, *TreeNode, *TreeNode, *TreeNode, *TreeNode) {
	a1 := &TreeNode{ID: "a1", Label: "a1"}
	a := &TreeNode{ID: "a", Label: "a", Children: []*TreeNode{a1}}
	b := &TreeNode{ID: "b", Label: "b", Detail: "leaf node"}
	root := &TreeNode{ID: "root", Label: "root", Expanded: true, Children: []*TreeNode{a, b}}
	return NewTree(root), root, a, a1, b
}

func TestTreeRenderGuidesAndGlyphs(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	tr, _, a, _, _ := sampleTree()

	buf := gfx.NewBuffer(30, 6)
	tr.Render(ctx, buf)
	lines := strings.Split(buf.PlainText(), "\n")
	if lines[0] != "▾ root" || lines[1] != "├─ ▸ a" || !strings.HasPrefix(lines[2], "└─ · b") {
		t.Fatalf("collapsed render:\n%s", buf.PlainText())
	}
	if !strings.Contains(lines[2], "leaf node") {
		t.Fatalf("detail missing: %q", lines[2])
	}

	tr.ExpandAll()
	tr.Render(ctx, buf)
	lines = strings.Split(buf.PlainText(), "\n")
	want := []string{"▾ root", "├─ ▾ a", "│  └─ · a1"}
	for i, w := range want {
		if lines[i] != w {
			t.Fatalf("expanded line %d = %q, want %q\n%s", i, lines[i], w, buf.PlainText())
		}
	}
	if !a.Expanded {
		t.Fatal("ExpandAll should expand nested nodes")
	}
	if tr.VisibleCount() != 4 {
		t.Fatalf("VisibleCount = %d, want 4", tr.VisibleCount())
	}

	// Selection highlight on the first row.
	if bg := buf.At(0, 0).Style.Bg; bg != ctx.Color(ctx.Theme.Tokens.BgSurface) {
		t.Fatalf("selected row bg = %+v", bg)
	}
}

func TestTreeKeyboardNavigationAndToggle(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	tr, root, a, a1, b := sampleTree()

	if tr.Selected() != root || tr.SelectedIndex() != 0 {
		t.Fatalf("initial selection = %v idx=%d", tr.Selected(), tr.SelectedIndex())
	}

	tr.Update(keySpecial(term.KeyDown), ctx)
	if tr.Selected() != a {
		t.Fatalf("Down selected %q, want a", tr.Selected().ID)
	}

	// Right expands collapsed a; Right again moves to its first child.
	tr.Update(keySpecial(term.KeyRight), ctx)
	if !a.Expanded || tr.Selected() != a {
		t.Fatalf("Right should expand a (expanded=%v sel=%s)", a.Expanded, tr.Selected().ID)
	}
	tr.Update(keyRune('l'), ctx)
	if tr.Selected() != a1 {
		t.Fatalf("second Right selected %q, want a1", tr.Selected().ID)
	}

	// Left on a leaf goes to its parent; Left on expanded parent collapses it.
	tr.Update(keySpecial(term.KeyLeft), ctx)
	if tr.Selected() != a {
		t.Fatalf("Left on leaf selected %q, want a", tr.Selected().ID)
	}
	tr.Update(keyRune('h'), ctx)
	if a.Expanded {
		t.Fatal("Left on expanded node should collapse it")
	}

	// Enter / Space toggle.
	tr.Update(keySpecial(term.KeyEnter), ctx)
	if !a.Expanded {
		t.Fatal("Enter should toggle expansion")
	}
	tr.Update(keyRune(' '), ctx)
	if a.Expanded {
		t.Fatal("Space should toggle expansion")
	}

	// j/k, End/Home and wheel navigation.
	tr.Update(keyRune('j'), ctx)
	if tr.Selected() != b {
		t.Fatalf("j selected %q, want b", tr.Selected().ID)
	}
	tr.Update(keySpecial(term.KeyHome), ctx)
	if tr.Selected() != root {
		t.Fatal("Home should select root")
	}
	tr.Update(keySpecial(term.KeyEnd), ctx)
	if tr.Selected() != b {
		t.Fatal("End should select last visible node")
	}
	tr.Update(wheel(term.MouseButtonWheelUp), ctx)
	if tr.Selected() != root {
		t.Fatalf("wheel up selected %q, want root", tr.Selected().ID)
	}

	// ToggleSelected on a leaf is a no-op that reports false.
	tr.Select(b)
	if tr.ToggleSelected() {
		t.Fatal("ToggleSelected on leaf should return false")
	}
}

func TestTreeCollapseAllRowAtYAndScrolling(t *testing.T) {
	t.Parallel()

	ctx := testCtx(time.Unix(1700000000, 0), true)
	tr, root, _, a1, _ := sampleTree()
	tr.ExpandAll()
	tr.Select(a1)

	tr.CollapseAll()
	if tr.Selected() != root {
		t.Fatalf("CollapseAll selection = %q, want root", tr.Selected().ID)
	}
	if tr.VisibleCount() != 1 {
		t.Fatalf("VisibleCount after CollapseAll = %d, want 1", tr.VisibleCount())
	}

	// A selection hidden by an external collapse falls back to the visible ancestor.
	tr.ExpandAll()
	tr.Select(a1)
	root.Children[0].Expanded = false
	if got := tr.Selected(); got == nil || got.ID != "a" {
		t.Fatalf("hidden selection fallback = %v, want a", got)
	}

	// RowAtY with scrolling: 3-row viewport over 4 visible rows.
	tr.ExpandAll()
	tr.Select(a1)
	buf := gfx.NewBuffer(20, 3)
	tr.Render(ctx, buf)
	if n, ok := tr.RowAtY(0); !ok || n.ID != "root" {
		// a1 is row index 2 -> fits without scrolling in a 3-row viewport.
		t.Fatalf("RowAtY(0) = %v,%v want root", n, ok)
	}
	tr.Select(root.Children[1]) // b is row index 3 -> forces offset 1
	tr.Render(ctx, buf)
	if n, ok := tr.RowAtY(0); !ok || n.ID != "a" {
		t.Fatalf("scrolled RowAtY(0) = %v,%v want a", n, ok)
	}
	if n, ok := tr.RowAtY(2); !ok || n.ID != "b" {
		t.Fatalf("scrolled RowAtY(2) = %v,%v want b", n, ok)
	}
	if _, ok := tr.RowAtY(3); ok {
		t.Fatal("RowAtY past visible rows should miss")
	}
	if _, ok := tr.RowAtY(-1); ok {
		t.Fatal("RowAtY(-1) should miss")
	}

	// Empty tree is safe.
	empty := NewTree()
	empty.Update(keySpecial(term.KeyDown), ctx)
	empty.Render(ctx, buf)
	if empty.Selected() != nil || empty.SelectedIndex() != -1 {
		t.Fatal("empty tree should have no selection")
	}
}
