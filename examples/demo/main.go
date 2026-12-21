package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/cache"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

const (
	paneTranscript pulse.FocusID = "transcript"
	paneComposer   pulse.FocusID = "composer"
	paneSidebar    pulse.FocusID = "sidebar"

	hitTranscript = "transcript"
	hitComposer   = "composer"
	hitSidebar    = "sidebar"
	hitTree       = "tree"
	hitPalette    = "palette"
	hitApproval   = "approval"

	overlayPalette = "command-palette"
	overlayApprove = "approval-modal"
	groupExplore   = "explore"
)

var themeOrder = []string{"halo", "sumi", "midnight", "oled-mono", "dawn"}

var materialOrder = []gfx.Material{
	gfx.MaterialGlass,
	gfx.MaterialBlurred,
	gfx.MaterialClear,
	gfx.MaterialSolid,
}

var sampleDiff = strings.Join([]string{
	"--- a/gfx/diff.go",
	"+++ b/gfx/diff.go",
	"@@ -62,6 +62,8 @@ func Diff(prev, curr *Buffer, dst *bytes.Buffer, opts DiffOpts) {",
	" \t\t\tif c.Width == 0 { continue }",
	"-\t\t\tif !fullPaint && prev.Cells[rowOff+x] == c {",
	"+\t\t\tif !fullPaint && cellsEqualEffective(prev.Cells[rowOff+x], c, opts) {",
	" \t\t\t\tcontinue",
	" \t\t\t}",
	"+\t\t\t// Emit minimal CUP + SGR transitions with zero allocations.",
}, "\n")

var sampleMarkdown = strings.Join([]string{
	"## Zero-Alloc Render Summary",
	"Verified `gfx.Diff` and `ApplyGlassRect` stay at **0 B/op** across *120x40* frames:",
	"```go",
	"opts := gfx.DefaultGlassOpts(gfx.MaterialGlass, tint, accent, dark)",
	"comp.Add(gfx.Layer{Buf: modal, X: x, Y: y, Z: 10, Glass: &opts})",
	"```",
}, "\n")

var sampleStreamTokens = []string{
	"Analyzing ", "diff renderer ", "hot path... ",
	"Verified 0 B/op across ", "DiffSingleCell, ", "DiffFullFrame, ",
	"and Compositor. ", "All invariants green.",
}

// transcriptKey is a comparable cache key for Viewport[transcriptKey].
type transcriptKey struct {
	ID      string
	Version int
	TextLen int
}

// commandActionMsg is emitted when a command is picked from the Command Palette.
type commandActionMsg struct {
	ID string
}

// approvalResolvedMsg is emitted when the ApprovalModal resolves.
type approvalResolvedMsg struct {
	Decision widget.ApprovalDecision
}

// composerSubmittedMsg is emitted when the multiline TextArea submits.
type composerSubmittedMsg struct {
	Text string
}

// paletteOverlay wraps widget.FilterList inside a widget.Modal as a PriorityNormal overlay.
type paletteOverlay struct {
	modal    widget.Modal
	list     *widget.FilterList
	onSelect func(item widget.ListItem) pulse.Cmd
	onClose  func()
}

var _ pulse.Overlay = (*paletteOverlay)(nil)

func newPaletteOverlay(mat gfx.Material, onSelect func(widget.ListItem) pulse.Cmd, onClose func()) *paletteOverlay {
	items := []widget.ListItem{
		{ID: "toggle-sidebar", Title: "Toggle Sidebar", Description: "Show/hide 32-col sidebar (Ctrl+B)", FilterValue: "toggle-sidebar sidebar layout"},
		{ID: "switch-theme", Title: "Switch Theme", Description: "Cycle halo -> sumi -> midnight -> oled-mono -> dawn (Ctrl+T)", FilterValue: "switch-theme theme color halo sumi dawn"},
		{ID: "cycle-material", Title: "Cycle Surface Material", Description: "Cycle glass -> blurred -> clear -> solid (Ctrl+G)", FilterValue: "cycle-material surface material glass blurred clear solid"},
		{ID: "copy-summary", Title: "Copy Summary (OSC 52)", Description: "Copy session summary to clipboard (Ctrl+Y)", FilterValue: "copy-summary clipboard osc52 yank"},
		{ID: "simulate-stream", Title: "Simulate Stream", Description: "Stream tokens at 20 fps with live shimmer (Ctrl+S)", FilterValue: "simulate-stream stream tokens"},
		{ID: "trigger-approval", Title: "Trigger Approval", Description: "Open PriorityPreempt approval modal (Ctrl+A)", FilterValue: "trigger-approval approval modal danger"},
		{ID: "quit", Title: "Quit Demo", Description: "Exit Pulse demo cleanly (Ctrl+C)", FilterValue: "quit exit"},
	}
	fl := widget.NewFilterList(items)
	fl.FilterInput.Placeholder = "Type a command..."
	modal := widget.NewModal("Command Palette", 66, 15)
	modal.Material = mat
	return &paletteOverlay{
		modal:    modal,
		list:     fl,
		onSelect: onSelect,
		onClose:  onClose,
	}
}

func (p *paletteOverlay) ID() string              { return overlayPalette }
func (p *paletteOverlay) Priority() pulse.Priority { return pulse.PriorityNormal }

func (p *paletteOverlay) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
	k, ok := msg.(pulse.KeyMsg)
	if !ok {
		return nil, false
	}
	switch k.String() {
	case "esc":
		if p.onClose != nil {
			p.onClose()
		}
		return nil, true
	case "enter":
		item, has := p.list.Selected()
		if p.onClose != nil {
			p.onClose()
		}
		if has && p.onSelect != nil {
			return p.onSelect(item), true
		}
		return nil, true
	default:
		cmd := p.list.Update(msg, ctx)
		return cmd, true
	}
}

func (p *paletteOverlay) Render(ctx pulse.FrameContext, buf *gfx.Buffer) {
	if buf == nil {
		return
	}
	layer := p.Layer(ctx, buf.Width, buf.Height, 50)
	var comp gfx.Compositor
	comp.Add(layer)
	comp.Compose(buf)
}

func (p *paletteOverlay) Layer(ctx pulse.FrameContext, canvasW, canvasH, z int) gfx.Layer {
	translucent := p.modal.Material != gfx.MaterialSolid && !ctx.Caps.NoColor
	baseBg := ctx.Color(ctx.Theme.Tokens.BgBase)
	return p.modal.Layer(ctx, canvasW, canvasH, z, func(ctx pulse.FrameContext, inner gfx.SubView) {
		bodyBuf := gfx.NewBuffer(inner.Width, inner.Height)
		p.list.Render(ctx, bodyBuf)
		for y := 0; y < inner.Height; y++ {
			for x := 0; x < inner.Width; x++ {
				c := bodyBuf.At(x, y)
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

func defaultWorkspaceTree() []*widget.TreeNode {
	return []*widget.TreeNode{
		{
			ID:       "root-pulse",
			Label:    "Pulse",
			Detail:   "go 1.24",
			Expanded: true,
			Children: []*widget.TreeNode{
				{
					ID:       "dir-gfx",
					Label:    "gfx/",
					Detail:   "0 alloc",
					Expanded: true,
					Children: []*widget.TreeNode{
						{ID: "file-glass", Label: "glass.go", Detail: "Tahoe"},
						{ID: "file-diff", Label: "diff.go", Detail: "2026"},
					},
				},
				{
					ID:       "dir-widget",
					Label:    "widget/",
					Detail:   "12 comps",
					Expanded: false,
					Children: []*widget.TreeNode{
						{ID: "file-textarea", Label: "textarea.go"},
						{ID: "file-markdown", Label: "markdown.go"},
						{ID: "file-tree", Label: "tree.go"},
					},
				},
				{
					ID:       "dir-term",
					Label:    "term/",
					Detail:   "OSC 52",
					Expanded: false,
					Children: []*widget.TreeNode{
						{ID: "file-clipboard", Label: "clipboard.go"},
						{ID: "file-input", Label: "input.go"},
					},
				},
			},
		},
	}
}

// DemoModel is a Perrin-inspired agent harness slice built on Pulse.
type DemoModel struct {
	registry    *theme.Registry
	themeIdx    int
	materialIdx int
	sidebarOpen bool

	overlays *pulse.OverlayStack
	router   *pulse.FocusRouter
	hitMap   *pulse.HitMap

	viewport  *widget.Viewport[transcriptKey]
	diffView  *widget.DiffView
	markdown  *widget.Markdown
	composer  *widget.TextArea
	tree      *widget.Tree
	statusBar *widget.StatusBar
	toast     *widget.Toast
	coalescer cache.Coalescer

	// Interactive layout rects recorded during View for HitMap click translation.
	composerRect layout.Rect
	treeRect     layout.Rect

	// Clipboard sink (defaults to io.Discard in headless tests unless overridden).
	clipboardOut     io.Writer
	lastClipboardSeq string

	// Submitted user prompts appended to transcript.
	submittedPrompts []string

	// Streaming state.
	streaming     bool
	streamStep    time.Duration
	streamText    string
	streamCh      <-chan string
	streamCtx     context.Context
	streamCancel  context.CancelFunc
	streamVersion int
	streamRuns    int
	lastDecision  widget.ApprovalDecision
}

// DemoOption configures a DemoModel.
type DemoOption func(*DemoModel)

// WithStreamDelay overrides the per-token delay for simulated streaming (useful in tests).
func WithStreamDelay(d time.Duration) DemoOption {
	return func(m *DemoModel) {
		m.streamStep = d
	}
}

// WithClipboardWriter sets the writer receiving OSC 52 clipboard escape sequences.
func WithClipboardWriter(w io.Writer) DemoOption {
	return func(m *DemoModel) {
		m.clipboardOut = w
	}
}

// NewDemoModel constructs a fresh DemoModel with zero package-level mutable state.
func NewDemoModel(opts ...DemoOption) *DemoModel {
	composer := widget.NewTextArea()
	composer.Prompt = "❯ "
	composer.Placeholder = "Ask Pulse... (Enter newline · Ctrl+Enter send · Click to focus)"
	composer.MaxHeight = 3
	composer.Wrap = true

	m := &DemoModel{
		registry:     theme.NewRegistry(),
		themeIdx:     0,
		sidebarOpen:  true,
		overlays:     pulse.NewOverlayStack(),
		hitMap:       pulse.NewHitMap(),
		viewport:     widget.NewViewport[transcriptKey](),
		diffView:     widget.NewDiffView(sampleDiff),
		markdown:     widget.NewMarkdown(sampleMarkdown),
		composer:     composer,
		tree:         widget.NewTree(defaultWorkspaceTree()...),
		statusBar:    widget.NewStatusBar("Idle", "pulse-agent", "Pulse"),
		toast:        widget.NewToast(),
		streamStep:   90 * time.Millisecond,
		clipboardOut: io.Discard,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}

	m.composer.OnSubmit = func(val string) pulse.Cmd {
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return nil
		}
		return func() pulse.Msg { return composerSubmittedMsg{Text: trimmed} }
	}

	m.viewport.SetGroupRenderer(func(ctx pulse.FrameContext, groupID string, items []widget.ViewportItem[transcriptKey], width int) *gfx.Buffer {
		tok := ctx.Theme.Tokens
		buf := gfx.NewBuffer(width, 1)
		st := ctx.Style(tok.Info, tok.BgSubtle).Bold()
		buf.FillRect(0, 0, width, 1, ' ', st)
		label := fmt.Sprintf(" ▸ Exploration (%d tool steps collapsed) — press Space to expand", len(items))
		buf.WriteString(0, 0, widget.TruncateToWidth(label, width), st)
		return buf
	})

	m.router = pulse.NewFocusRouter(m.overlays)
	m.router.RegisterInvariant("ctrl+c", func(_ pulse.KeyMsg, _ pulse.FrameContext) (pulse.Cmd, bool) {
		m.stopStream()
		return pulse.Quit(), true
	})
	m.router.RegisterGlobal("ctrl+b", func(_ pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		m.sidebarOpen = !m.sidebarOpen
		if !m.sidebarOpen && m.router.Focus() == paneSidebar {
			m.setFocus(paneTranscript)
		}
		state := "shown"
		if !m.sidebarOpen {
			state = "hidden"
		}
		m.toast.Show(widget.ToastInfo, "Sidebar "+state, ctx.Now, 3*time.Second)
		return nil, true
	})
	m.router.RegisterGlobal("ctrl+p", func(_ pulse.KeyMsg, _ pulse.FrameContext) (pulse.Cmd, bool) {
		m.openPalette()
		return nil, true
	})
	m.router.RegisterGlobal("ctrl+k", func(_ pulse.KeyMsg, _ pulse.FrameContext) (pulse.Cmd, bool) {
		m.openPalette()
		return nil, true
	})
	m.router.RegisterGlobal("ctrl+t", func(_ pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		return m.cycleTheme(ctx), true
	})
	m.router.RegisterGlobal("ctrl+g", func(_ pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		m.cycleMaterial(ctx)
		return nil, true
	})
	m.router.RegisterGlobal("ctrl+y", func(_ pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		m.copySummary(ctx)
		return nil, true
	})
	m.router.RegisterGlobal("ctrl+a", func(_ pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		m.openApproval(ctx.Now)
		return nil, true
	})
	m.router.RegisterGlobal("ctrl+s", func(_ pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		return m.startStream(ctx), true
	})

	// Pane 1 (default focus): Transcript viewport.
	m.router.RegisterPane(paneTranscript, func(msg pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		switch msg.String() {
		case "tab":
			m.cyclePaneFocus(ctx, 1)
			return nil, true
		case "shift+tab":
			m.cyclePaneFocus(ctx, -1)
			return nil, true
		case "space":
			collapsed := m.viewport.ToggleGroup(groupExplore)
			if collapsed {
				m.toast.Show(widget.ToastInfo, "Collapsed exploration group", ctx.Now, 2*time.Second)
			} else {
				m.toast.Show(widget.ToastInfo, "Expanded exploration group", ctx.Now, 2*time.Second)
			}
			return nil, true
		default:
			cmd := m.viewport.Update(msg, ctx)
			return cmd, true
		}
	})

	// Pane 2: Multiline TextArea composer.
	m.router.RegisterPane(paneComposer, func(msg pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		switch msg.String() {
		case "tab":
			m.cyclePaneFocus(ctx, 1)
			return nil, true
		case "shift+tab":
			m.cyclePaneFocus(ctx, -1)
			return nil, true
		case "esc":
			m.setFocus(paneTranscript)
			return nil, true
		default:
			cmd := m.composer.Update(msg, ctx)
			return cmd, true
		}
	})

	// Pane 3: Sidebar workspace Tree.
	m.router.RegisterPane(paneSidebar, func(msg pulse.KeyMsg, ctx pulse.FrameContext) (pulse.Cmd, bool) {
		switch msg.String() {
		case "tab":
			m.cyclePaneFocus(ctx, 1)
			return nil, true
		case "shift+tab":
			m.cyclePaneFocus(ctx, -1)
			return nil, true
		case "esc":
			m.setFocus(paneTranscript)
			return nil, true
		default:
			cmd := m.tree.Update(msg, ctx)
			return cmd, true
		}
	})

	m.rebuildItems()
	return m
}

func (m *DemoModel) setFocus(id pulse.FocusID) {
	m.router.SetFocus(id)
	if id == paneComposer {
		m.composer.Focus()
	} else {
		m.composer.Blur()
	}
}

func (m *DemoModel) cyclePaneFocus(ctx pulse.FrameContext, delta int) {
	next := m.router.Cycle(delta)
	if next == paneSidebar && (ctx.Compact || !m.sidebarOpen) {
		next = m.router.Cycle(delta)
	}
	m.setFocus(next)
}

func (m *DemoModel) Init() pulse.Cmd {
	return nil
}

func (m *DemoModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.KeyMsg:
		cmd, _ := m.router.Route(ev, ctx)
		m.toast.Tick(ctx.Now)
		return m, cmd

	case pulse.PasteMsg:
		if m.overlays.Empty() && m.router.Focus() == paneComposer {
			return m, m.composer.Update(ev, ctx)
		}
		return m, nil

	case pulse.MouseMsg:
		return m, m.handleMouse(ev, ctx)

	case pulse.TickMsg:
		m.toast.Tick(ctx.Now)
		m.statusBar.Update(ev, ctx)
		m.coalescer.Flush(m.rebuildItems)
		return m, nil

	case pulse.ThemeChangedMsg:
		m.syncThemeIndex(ev.Theme.Name)
		m.toast.Show(widget.ToastOK, "Theme: "+ev.Theme.Label, ctx.Now, 3*time.Second)
		return m, nil

	case commandActionMsg:
		return m, m.runCommand(ev.ID, ctx)

	case composerSubmittedMsg:
		m.submittedPrompts = append(m.submittedPrompts, ev.Text)
		m.rebuildItems()
		m.viewport.GotoBottom()
		m.toast.Show(widget.ToastOK, "Sent multiline prompt", ctx.Now, 3*time.Second)
		return m, nil

	case approvalResolvedMsg:
		m.lastDecision = ev.Decision
		m.overlays.PopID(overlayApprove)
		switch ev.Decision {
		case widget.DecisionApprove:
			m.toast.Show(widget.ToastOK, "Approved command once", ctx.Now, 3*time.Second)
		case widget.DecisionApproveAlways:
			m.toast.Show(widget.ToastWarning, "Approved command always", ctx.Now, 3*time.Second)
		default:
			m.toast.Show(widget.ToastInfo, "Denied command (safe default)", ctx.Now, 3*time.Second)
		}
		return m, nil

	case pulse.StreamMsg[string]:
		if !m.streaming {
			return m, nil
		}
		if ev.Value != "" {
			m.streamText += ev.Value
			m.coalescer.MarkDirty()
			m.coalescer.Flush(m.rebuildItems)
		}
		if ev.Closed {
			m.stopStream()
			m.statusBar.Working = false
			m.statusBar.Status = "Idle"
			m.toast.Show(widget.ToastOK, "Stream complete", ctx.Now, 3*time.Second)
			return m, nil
		}
		return m, pulse.Stream(m.streamCtx, m.streamCh)
	}

	return m, nil
}

func (m *DemoModel) handleMouse(ev pulse.MouseMsg, ctx pulse.FrameContext) pulse.Cmd {
	if ev.Action == term.MouseActionPress && ev.Button == term.MouseButtonLeft {
		id, ok := m.hitMap.HitTest(ev.X, ev.Y)
		if !ok {
			return nil
		}
		switch id {
		case hitApproval, hitPalette:
			return nil
		case hitComposer:
			m.setFocus(paneComposer)
			m.composer.ClickAt(ev.X-m.composerRect.X, ev.Y-m.composerRect.Y)
			return nil
		case hitTree:
			m.setFocus(paneSidebar)
			if node, found := m.tree.RowAtY(ev.Y - m.treeRect.Y); found && node != nil {
				m.tree.Select(node)
				if len(node.Children) > 0 {
					m.tree.ToggleSelected()
				}
			}
			return nil
		case hitSidebar:
			m.setFocus(paneSidebar)
			return nil
		case hitTranscript:
			m.setFocus(paneTranscript)
			return nil
		}
		return nil
	}

	if !m.overlays.Empty() {
		return nil
	}
	if id, ok := m.hitMap.HitTest(ev.X, ev.Y); ok && (id == hitTree || id == hitSidebar) {
		return m.tree.Update(ev, ctx)
	}
	return m.viewport.Update(ev, ctx)
}

func (m *DemoModel) View(ctx pulse.FrameContext) pulse.View {
	w := max(ctx.Width, 1)
	h := max(ctx.Height, 1)
	tok := ctx.Theme.Tokens

	m.hitMap.Reset()
	m.composerRect = layout.Rect{}
	m.treeRect = layout.Rect{}

	root := gfx.NewBuffer(w, h)
	root.Clear(ctx.Style(tok.FgBase, tok.BgBase))

	rows := layout.SplitCol(layout.Rect{W: w, H: h}, 0,
		layout.Fixed(1),
		layout.Flex(1),
		layout.Fixed(1),
	)
	headerRect := rows[0]
	bodyRect := rows[1]
	statusRect := rows[2]

	// 1. Header bar.
	m.renderHeader(ctx, root, headerRect)

	// 2. Responsive body: wide shows 32-col sidebar when open; compact (<120x30) hides sidebar.
	showSidebar := !ctx.Compact && m.sidebarOpen && bodyRect.W >= 48
	var mainCol layout.Rect
	if showSidebar {
		cols := layout.SplitRow(bodyRect, 1, layout.Flex(1), layout.Fixed(32))
		mainCol = cols[0]
		sepX := cols[0].X + cols[0].W
		sepCol := tok.Separator
		if m.router.Focus() == paneSidebar {
			sepCol = tok.BorderFocused
		}
		for y := bodyRect.Y; y < bodyRect.Y+bodyRect.H; y++ {
			root.Set(sepX, y, '│', ctx.Style(sepCol, tok.BgBase))
		}
		m.hitMap.Register(hitSidebar, cols[1], 1)
		m.renderSidebar(ctx, root, cols[1])
	} else {
		mainCol = bodyRect
	}

	// Split main column into Transcript Viewport + Divider + Multiline TextArea Composer.
	if mainCol.H >= 8 {
		mainRows := layout.SplitCol(mainCol, 0, layout.Flex(1), layout.Fixed(1), layout.Fixed(3))
		m.hitMap.Register(hitTranscript, mainRows[0], 1)
		m.renderTranscript(ctx, root, mainRows[0])
		m.renderComposerDivider(ctx, root, mainRows[1])
		m.composerRect = mainRows[2]
		m.hitMap.Register(hitComposer, mainRows[2], 1)
		m.renderComposer(ctx, root, mainRows[2])
	} else {
		m.hitMap.Register(hitTranscript, mainCol, 1)
		m.renderTranscript(ctx, root, mainCol)
	}

	// 3. Status bar.
	m.statusBar.Metrics = fmt.Sprintf("%dx%d | theme:%s(e%d) | mat:%s | focus:%s | layout:e%d",
		w, h, ctx.Theme.Name, ctx.ThemeEpoch, m.material().String(), m.router.Focus(), ctx.LayoutEpoch)
	if statusRect.H > 0 {
		sbBuf := gfx.NewBuffer(statusRect.W, statusRect.H)
		m.statusBar.Render(ctx, sbBuf)
		blitBuffer(root, sbBuf, statusRect.X, statusRect.Y)
	}

	// 4. Overlay & toast layers (registered into HitMap at higher Z).
	var layers []gfx.Layer
	mat := m.material()
	for i, ov := range m.overlays.All() {
		z := 10 + i*10
		switch o := ov.(type) {
		case *paletteOverlay:
			o.modal.Material = mat
			layer := o.Layer(ctx, w, h, z)
			layers = append(layers, layer)
			if layer.Buf != nil {
				m.hitMap.Register(hitPalette, layout.Rect{X: layer.X, Y: layer.Y, W: layer.Buf.Width, H: layer.Buf.Height}, z)
			}
		case *widget.ApprovalModal:
			o.Material = mat
			layer := o.Layer(ctx, w, h, z+100)
			layers = append(layers, layer)
			if layer.Buf != nil {
				m.hitMap.Register(hitApproval, layout.Rect{X: layer.X, Y: layer.Y, W: layer.Buf.Width, H: layer.Buf.Height}, z+100)
			}
		default:
			ovBuf := gfx.NewBuffer(w, h)
			ov.Render(ctx, ovBuf)
			layers = append(layers, gfx.Layer{Buf: ovBuf, X: 0, Y: 0, Z: z})
		}
	}

	if m.toast.Active() && h >= 3 && w >= 12 {
		tw := min(w-4, gfx.StringWidth(m.toast.Text())+10)
		toastBuf := gfx.NewBuffer(tw, 1)
		m.toast.Render(ctx, toastBuf)
		layers = append(layers, gfx.Layer{
			Buf: toastBuf,
			X:   max(0, w-tw-1),
			Y:   1,
			Z:   200,
		})
	}

	return pulse.View{
		Root:           root,
		Layers:         layers,
		AltScreen:      true,
		MouseMode:      term.MouseClick,
		BracketedPaste: true,
		CursorVisible:  false,
		Background:     tok.BgBase,
		LiveClock:      m.streaming,
	}
}

func (m *DemoModel) renderHeader(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgElevated
	root.FillRect(r.X, r.Y, r.W, r.H, ' ', ctx.Style(tok.FgBase, bg))

	title := " PULSE HARNESS "
	titleSt := ctx.Style(tok.OnPrimary, tok.Primary).Bold()
	x := r.X
	x += root.WriteString(x, r.Y, title, titleSt)

	mode := "WIDE"
	if ctx.Compact {
		mode = "COMPACT"
	}
	meta := fmt.Sprintf("  [%s] [%s]  Ctrl+P Palette · Ctrl+A Approve · Ctrl+G Material · Ctrl+T Theme · Ctrl+Y Copy · Ctrl+S Stream", mode, m.material().String())
	root.WriteString(x, r.Y, widget.TruncateToWidth(meta, max(0, r.X+r.W-x)), ctx.Style(tok.FgSubtle, bg))
}

func (m *DemoModel) renderTranscript(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	vpBuf := gfx.NewBuffer(r.W, r.H)
	m.viewport.Render(ctx, vpBuf)
	blitBuffer(root, vpBuf, r.X, r.Y)
}

func (m *DemoModel) renderComposerDivider(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	lineCol := tok.Separator
	labelCol := tok.FgMuted
	label := " COMPOSER (Tab or Click) "
	if m.router.Focus() == paneComposer {
		lineCol = tok.BorderFocused
		labelCol = tok.Primary
		label = " COMPOSER ● FOCUSED (Enter newline · Ctrl+Enter send) "
	}
	root.FillRect(r.X, r.Y, r.W, 1, '─', ctx.Style(lineCol, tok.BgBase))
	root.WriteString(r.X+1, r.Y, widget.TruncateToWidth(label, max(0, r.W-2)), ctx.Style(labelCol, tok.BgBase).Bold())
}

func (m *DemoModel) renderComposer(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgSubtle
	if m.router.Focus() == paneComposer {
		bg = tok.BgElevated
	}
	root.FillRect(r.X, r.Y, r.W, r.H, ' ', ctx.Style(tok.FgBase, bg))
	taBuf := gfx.NewBuffer(r.W, r.H)
	taBuf.Clear(ctx.Style(tok.FgBase, bg))
	m.composer.Render(ctx, taBuf)
	blitBuffer(root, taBuf, r.X, r.Y)
}

func (m *DemoModel) renderSidebar(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgSubtle
	root.FillRect(r.X, r.Y, r.W, r.H, ' ', ctx.Style(tok.FgBase, bg))
	sv := root.Sub(r.X, r.Y, r.W, r.H)

	hdrSt := ctx.Style(tok.Primary, bg).Bold()
	keySt := ctx.Style(tok.Accent, bg).Bold()
	valSt := ctx.Style(tok.FgBase, bg)
	dimSt := ctx.Style(tok.FgMuted, bg)

	y := 0
	sv.WriteString(1, y, "SESSION SIDEBAR", hdrSt)
	y++

	lines := []struct{ k, v string }{
		{"Theme:", fmt.Sprintf("%s (e%d)", ctx.Theme.Name, ctx.ThemeEpoch)},
		{"Surface:", m.material().String()},
		{"Layout:", fmt.Sprintf("wide (e%d)", ctx.LayoutEpoch)},
		{"Cache:", fmt.Sprintf("%d renders", m.viewport.Renders())},
		{"Stream:", map[bool]string{true: "active (20fps)", false: "idle (0 ticks)"}[m.streaming]},
	}
	for _, ln := range lines {
		if y >= r.H {
			break
		}
		sv.WriteString(1, y, ln.k, keySt)
		sv.WriteString(10, y, widget.TruncateToWidth(ln.v, max(0, r.W-11)), valSt)
		y++
	}

	// Workspace Tree section.
	y++
	if y < r.H {
		treeHdr := "WORKSPACE TREE"
		if m.router.Focus() == paneSidebar {
			treeHdr = "WORKSPACE TREE ●"
		}
		sv.WriteString(1, y, treeHdr, hdrSt)
		y++
	}

	// Reserve space at bottom for compact shortcuts.
	const shortcutLines = 8
	treeH := max(0, min(10, r.H-y-shortcutLines-1))
	if treeH > 0 {
		m.treeRect = layout.Rect{X: r.X + 1, Y: r.Y + y, W: max(1, r.W-2), H: treeH}
		m.hitMap.Register(hitTree, m.treeRect, 2)
		treeBuf := gfx.NewBuffer(m.treeRect.W, m.treeRect.H)
		treeBuf.Clear(ctx.Style(tok.FgBase, bg))
		m.tree.Render(ctx, treeBuf)
		blitBuffer(root, treeBuf, m.treeRect.X, m.treeRect.Y)
		y += treeH
	}

	y++
	if y < r.H {
		sv.WriteString(1, y, "SHORTCUTS", hdrSt)
		y++
	}
	hints := []string{
		"Ctrl+P  Command Palette",
		"Ctrl+A  Approval Modal",
		"Ctrl+G  Cycle Material",
		"Ctrl+T  Cycle Theme",
		"Ctrl+Y  Copy (OSC 52)",
		"Ctrl+S  Simulate Stream",
		"Tab     Cycle Focus",
	}
	for _, h := range hints {
		if y >= r.H {
			break
		}
		sv.WriteString(1, y, widget.TruncateToWidth(h, max(0, r.W-2)), dimSt)
		y++
	}
}

func (m *DemoModel) material() gfx.Material {
	if m.materialIdx < 0 || m.materialIdx >= len(materialOrder) {
		return gfx.MaterialGlass
	}
	return materialOrder[m.materialIdx]
}

func (m *DemoModel) cycleMaterial(ctx pulse.FrameContext) {
	m.materialIdx = (m.materialIdx + 1) % len(materialOrder)
	mat := m.material()
	for _, ov := range m.overlays.All() {
		switch o := ov.(type) {
		case *paletteOverlay:
			o.modal.Material = mat
		case *widget.ApprovalModal:
			o.Material = mat
		}
	}
	m.toast.Show(widget.ToastInfo, "Material: "+mat.String(), ctx.Now, 3*time.Second)
}

func (m *DemoModel) copySummary(ctx pulse.FrameContext) {
	summary := fmt.Sprintf("Pulse Harness | theme=%s material=%s renders=%d",
		ctx.Theme.Name, m.material().String(), m.viewport.Renders())
	m.lastClipboardSeq = term.ClipboardWriteSeq(summary)
	if m.clipboardOut != nil {
		_ = term.WriteClipboard(m.clipboardOut, ctx.Caps, summary)
	}
	m.toast.Show(widget.ToastOK, "Copied summary via OSC 52", ctx.Now, 3*time.Second)
}

func (m *DemoModel) openPalette() {
	if m.overlays.Has(overlayPalette) {
		m.overlays.PopID(overlayPalette)
		return
	}
	p := newPaletteOverlay(
		m.material(),
		func(item widget.ListItem) pulse.Cmd {
			id := item.ID
			return func() pulse.Msg { return commandActionMsg{ID: id} }
		},
		func() {
			m.overlays.PopID(overlayPalette)
		},
	)
	m.overlays.Push(p)
}

func (m *DemoModel) openApproval(now time.Time) {
	modal := widget.NewApprovalModal(
		overlayApprove,
		"Approve Destructive Action",
		"Command: rm -rf ./build-cache\nThis action clears cached build artifacts.\nPress y (approve), a (always), or n/esc (deny).",
		now,
	)
	modal.Material = m.material()
	modal.OnDecision = func(d widget.ApprovalDecision) pulse.Cmd {
		return func() pulse.Msg { return approvalResolvedMsg{Decision: d} }
	}
	m.overlays.Push(modal)
}

func (m *DemoModel) cycleTheme(ctx pulse.FrameContext) pulse.Cmd {
	m.syncThemeIndex(ctx.Theme.Name)
	nextIdx := (m.themeIdx + 1) % len(themeOrder)
	nextName := themeOrder[nextIdx]
	nextTheme, ok := m.registry.Get(nextName)
	if !ok {
		nextTheme = theme.Halo()
	}
	m.themeIdx = nextIdx
	return func() pulse.Msg {
		return pulse.ThemeChangedMsg{Theme: nextTheme}
	}
}

func (m *DemoModel) syncThemeIndex(name string) {
	for i, n := range themeOrder {
		if n == name {
			m.themeIdx = i
			return
		}
	}
}

func (m *DemoModel) startStream(ctx pulse.FrameContext) pulse.Cmd {
	m.stopStream()
	m.streaming = true
	m.streamRuns++
	m.streamVersion++
	m.streamText = ""
	m.statusBar.Working = true
	m.statusBar.Status = "Streaming"
	m.statusBar.WorkingLabel = "Streaming tokens"
	m.statusBar.WorkingSince = ctx.Now

	streamCtx, cancel := context.WithCancel(context.Background())
	m.streamCtx = streamCtx
	m.streamCancel = cancel
	ch := make(chan string, len(sampleStreamTokens))
	m.streamCh = ch
	delay := m.streamStep

	go func() {
		defer close(ch)
		for _, tok := range sampleStreamTokens {
			if delay > 0 {
				t := time.NewTimer(delay)
				select {
				case <-streamCtx.Done():
					t.Stop()
					return
				case <-t.C:
				}
			}
			select {
			case <-streamCtx.Done():
				return
			case ch <- tok:
			}
		}
	}()

	m.rebuildItems()
	m.toast.Show(widget.ToastInfo, "Streaming started", ctx.Now, 2*time.Second)
	return pulse.Stream(streamCtx, ch)
}

func (m *DemoModel) stopStream() {
	if m.streamCancel != nil {
		m.streamCancel()
		m.streamCancel = nil
	}
	m.streamCtx = nil
	m.streaming = false
	m.streamCh = nil
}

func (m *DemoModel) runCommand(id string, ctx pulse.FrameContext) pulse.Cmd {
	switch id {
	case "toggle-sidebar":
		m.sidebarOpen = !m.sidebarOpen
		return nil
	case "switch-theme":
		return m.cycleTheme(ctx)
	case "cycle-material":
		m.cycleMaterial(ctx)
		return nil
	case "copy-summary":
		m.copySummary(ctx)
		return nil
	case "simulate-stream":
		return m.startStream(ctx)
	case "trigger-approval":
		m.openApproval(ctx.Now)
		return nil
	case "quit":
		m.stopStream()
		return pulse.Quit()
	default:
		return nil
	}
}

func (m *DemoModel) rebuildItems() {
	diffView := m.diffView
	md := m.markdown
	streamText := m.streamText
	streaming := m.streaming

	items := []widget.ViewportItem[transcriptKey]{
		{
			Key: transcriptKey{ID: "prompt", Version: 1},
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				tok := ctx.Theme.Tokens
				lines := widget.WrapText("User: Audit Pulse's diff renderer, verify zero allocations, and show the patch.", max(1, width-2))
				buf := gfx.NewBuffer(width, len(lines)+2)
				buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
				buf.WriteString(1, 0, "PROMPT", ctx.Style(tok.Primary, tok.BgBase).Bold())
				for i, ln := range lines {
					buf.WriteString(1, i+1, ln, ctx.Style(tok.FgBase, tok.BgBase))
				}
				return buf
			},
		},
		{
			Key:     transcriptKey{ID: "tool-1", Version: 1},
			GroupID: groupExplore,
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				return renderToolRow(ctx, width, "▾ [read_file] gfx/diff.go (268 lines)")
			},
		},
		{
			Key:     transcriptKey{ID: "tool-2", Version: 1},
			GroupID: groupExplore,
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				return renderToolRow(ctx, width, "  [grep]      FocusRouter & OverlayStack invariants")
			},
		},
		{
			Key:     transcriptKey{ID: "tool-3", Version: 1},
			GroupID: groupExplore,
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				return renderToolRow(ctx, width, "  [test]      go test -race -bench=. ./gfx/... -> 0 allocs/op")
			},
		},
		{
			Key: transcriptKey{ID: "diff-card", Version: 1},
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				tok := ctx.Theme.Tokens
				h := diffView.Height() + 2
				buf := gfx.NewBuffer(width, h)
				buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
				buf.WriteString(1, 0, "DIFF PREVIEW (gfx/diff.go)", ctx.Style(tok.Accent, tok.BgBase).Bold())
				dBuf := gfx.NewBuffer(max(1, width-2), diffView.Height())
				diffView.Render(ctx, dBuf)
				blitBuffer(buf, dBuf, 1, 1)
				return buf
			},
		},
		{
			Key: transcriptKey{ID: "markdown-card", Version: 1},
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				tok := ctx.Theme.Tokens
				innerW := max(1, width-2)
				mdBuf := md.Buffer(ctx, innerW)
				buf := gfx.NewBuffer(width, mdBuf.Height+1)
				buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
				blitBuffer(buf, mdBuf, 1, 0)
				return buf
			},
		},
	}

	for i, p := range m.submittedPrompts {
		promptText := p
		idx := i
		items = append(items, widget.ViewportItem[transcriptKey]{
			Key: transcriptKey{ID: fmt.Sprintf("user-%d", idx), Version: 1, TextLen: len(promptText)},
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				tok := ctx.Theme.Tokens
				lines := widget.WrapText(promptText, max(1, width-2))
				buf := gfx.NewBuffer(width, len(lines)+2)
				buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
				buf.WriteString(1, 0, "USER PROMPT", ctx.Style(tok.Primary, tok.BgBase).Bold())
				for row, ln := range lines {
					buf.WriteString(1, row+1, ln, ctx.Style(tok.FgBase, tok.BgBase))
				}
				return buf
			},
		})
	}

	if streamText != "" || streaming {
		display := streamText
		if display == "" {
			display = "Waiting for tokens..."
		}
		items = append(items, widget.ViewportItem[transcriptKey]{
			Key: transcriptKey{ID: "stream", Version: m.streamVersion, TextLen: len(streamText)},
			Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
				tok := ctx.Theme.Tokens
				lines := widget.WrapText(display, max(1, width-2))
				buf := gfx.NewBuffer(width, len(lines)+2)
				buf.Clear(ctx.Style(tok.FgBase, tok.BgBase))
				hdr := "ASSISTANT RESPONSE"
				if streaming {
					hdr = "ASSISTANT (STREAMING)"
				}
				buf.WriteString(1, 0, hdr, ctx.Style(tok.Success, tok.BgBase).Bold())
				for i, ln := range lines {
					buf.WriteString(1, i+1, ln, ctx.Style(tok.FgBase, tok.BgBase))
				}
				return buf
			},
		})
	}

	m.viewport.SetItems(items)
}

func renderToolRow(ctx pulse.FrameContext, width int, text string) *gfx.Buffer {
	tok := ctx.Theme.Tokens
	buf := gfx.NewBuffer(width, 1)
	st := ctx.Style(tok.FgSubtle, tok.BgSubtle)
	buf.FillRect(0, 0, width, 1, ' ', st)
	buf.WriteString(1, 0, widget.TruncateToWidth(text, max(0, width-2)), st)
	return buf
}

func blitBuffer(dst, src *gfx.Buffer, x, y int) {
	if dst == nil || src == nil {
		return
	}
	var comp gfx.Compositor
	comp.Add(gfx.Layer{Buf: src, X: x, Y: y, Z: 0})
	comp.Compose(dst)
}

func main() {
	model := NewDemoModel(WithClipboardWriter(os.Stdout))
	p := pulse.NewProgram(model, pulse.WithTheme(theme.Halo()))
	if err := p.Run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "pulse demo error: %v\n", err)
		log.Fatal(err)
	}
}
