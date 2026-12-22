package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

type tabKind uint8

const (
	tabProgress tabKind = iota
	tabFiles
	tabClocks
	tabPages
)

var tabNames = [4]string{"1 Progress", "2 Files", "3 Timers", "4 Pages"}
var themeOrder = []string{"midnight", "oled-mono", "dawn"}

var catalogItems = []struct{ name, desc string }{
	{"ProgressBar", "8-level fractional blocks + Fluent cubic-bezier easing"},
	{"HelpBar", "Themed keycap footer + Liquid Glass cheat-sheet modal"},
	{"Paginator", "Dots, arabic badge, and mini sub-cell progress rail"},
	{"Stopwatch", "Deterministic elapsed clock with pause and lap history"},
	{"Timer", "Countdown with urgency color shift + single-shot timeout"},
	{"FilePicker", "Pure-stdlib browser with live / filter and . hidden toggle"},
	{"TextArea", "Multiline wrapped editor with focus & submit shortcut"},
	{"FilterList", "Fuzzy filtered selection list with keyboard navigation"},
	{"Table", "Aligned multi-column sortable data table with selection"},
	{"Tree", "Collapsible hierarchy with row hit-testing support"},
	{"Markdown", "Cached syntax-highlighted Markdown card renderer"},
	{"DiffView", "Two-band unified diff preview with crisp semantic tint"},
	{"Modal", "Liquid Glass floating surface with directional corner light"},
	{"Sparkline", "Dual-row Braille or block bar telemetry chart"},
}

type timeoutMsg struct{}

// WidgetsModel demonstrates Pulse's Bubbles-replacing everyday UI kit built
// with zero external deps, zero globals, crisp themes, and zero idle ticks.
type WidgetsModel struct {
	registry *theme.Registry
	themeIdx int
	tab      tabKind

	keyMap *pulse.KeyMap
	help   *widget.HelpBar

	bars [4]*widget.ProgressBar

	picker    *widget.FilePicker
	extFilter int

	stopwatch *widget.Stopwatch
	timer     *widget.Timer
	paginator *widget.Paginator
	toast     *widget.Toast
}

// NewWidgetsModel constructs a fresh WidgetsModel rooted at dir.
func NewWidgetsModel(dir string) *WidgetsModel {
	if dir == "" {
		dir = "."
	}

	b0 := widget.NewProgressBar()
	b0.Label = "Smooth   "
	b0.Style = widget.ProgressSmooth
	b0.Detail = "8-level ▏▎▍▌▋▊▉█"
	b0.SetPercent(0.72)

	b1 := widget.NewProgressBar()
	b1.Label = "HalfBlock"
	b1.Style = widget.ProgressHalfBlock
	b1.Detail = "2-level ▌█"
	b1.SetPercent(0.56)

	b2 := widget.NewProgressBar()
	b2.Label = "Line Rail"
	b2.Style = widget.ProgressLine
	b2.Detail = "thin ━─"
	b2.SetPercent(0.84)

	b3 := widget.NewProgressBar()
	b3.Label = "Shimmer  "
	b3.Style = widget.ProgressLine
	b3.Indeterminate = true
	b3.Detail = "unknown ETA"

	fp := widget.NewFilePicker(dir)

	tm := widget.NewTimer("Deploy", 30*time.Second)
	tm.ShowTent = true
	tm.OnTimeout = func() pulse.Cmd {
		return func() pulse.Msg { return timeoutMsg{} }
	}

	pg := widget.NewPaginator(5)
	pg.SetTotalItems(len(catalogItems))

	km := pulse.NewKeyMap(
		pulse.Binding{Context: "global", Keys: []string{"tab"}, Action: "next-tab", Help: "Tab"},
		pulse.Binding{Context: "global", Keys: []string{"?"}, Action: "help", Help: "Help"},
		pulse.Binding{Context: "global", Keys: []string{"t"}, Action: "theme", Help: "Theme"},
		pulse.Binding{Context: "global", Keys: []string{"q"}, Action: "quit", Help: "Quit"},
	)
	hb := widget.NewHelpBar()
	hb.Title = "Pulse Widget Workbench"
	hb.SetFromKeyMap(km, "global")
	hb.Groups = []widget.HelpGroup{
		{
			Title: "Navigation",
			Items: []widget.HelpItem{
				{Key: "1-4 / tab", Desc: "Switch workbench tab"},
				{Key: "?", Desc: "Toggle Glass help sheet"},
				{Key: "t", Desc: "Cycle theme"},
				{Key: "q", Desc: "Quit"},
			},
		},
		{
			Title: "Progress & Timers",
			Items: []widget.HelpItem{
				{Key: "+ / -", Desc: "Step progress ±15%"},
				{Key: "i", Desc: "Toggle shimmer mode"},
				{Key: "s / l", Desc: "Stopwatch run / lap"},
				{Key: "d / r", Desc: "Timer run / reset 30s"},
			},
		},
		{
			Title: "Files & Pages",
			Items: []widget.HelpItem{
				{Key: "/ / esc", Desc: "Live filter files"},
				{Key: ".", Desc: "Toggle hidden files"},
				{Key: "e", Desc: "Cycle extension filter"},
				{Key: "h / l / p", Desc: "Page prev / next / style"},
			},
		},
	}

	m := &WidgetsModel{
		registry:  theme.NewRegistry(),
		keyMap:    km,
		help:      hb,
		bars:      [4]*widget.ProgressBar{b0, b1, b2, b3},
		picker:    fp,
		stopwatch: widget.NewStopwatch("Session"),
		timer:     tm,
		paginator: pg,
		toast:     widget.NewToast(),
	}
	fp.OnSelect = func(path string, _ widget.FileEntry) pulse.Cmd {
		m.toast.Show(widget.ToastOK, "Selected "+filepath.Base(path), time.Time{}, 2*time.Second)
		return nil
	}
	return m
}

func (m *WidgetsModel) Init() pulse.Cmd { return nil }

func (m *WidgetsModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.TickMsg:
		m.toast.Tick(ctx.Now)
		for _, b := range m.bars {
			b.Update(ev, ctx)
		}
		m.stopwatch.Update(ev, ctx)
		cmd := m.timer.Update(ev, ctx)
		return m, cmd

	case timeoutMsg:
		m.toast.Show(widget.ToastWarning, "Timer finished!", ctx.Now, 3*time.Second)
		return m, nil

	case pulse.ThemeChangedMsg:
		for i, name := range themeOrder {
			if name == ev.Theme.Name {
				m.themeIdx = i
				break
			}
		}
		m.toast.Show(widget.ToastOK, "Theme: "+ev.Theme.Label, ctx.Now, 2*time.Second)
		return m, nil

	case pulse.KeyMsg:
		m.toast.Tick(ctx.Now)
		k := ev.String()

		// Let inline FilePicker search capture typed keys first.
		if m.tab == tabFiles && m.picker.Filtering() && !m.help.Expanded {
			return m, m.picker.Update(ev, ctx)
		}

		if m.help.Expanded && (k == "esc" || k == "?" || k == "enter") {
			m.help.Expanded = false
			return m, nil
		}

		switch k {
		case "ctrl+c", "q":
			return m, pulse.Quit()
		case "?":
			m.help.Toggle()
			return m, nil
		case "t":
			return m, m.cycleTheme(ctx)
		case "1":
			m.tab = tabProgress
			return m, nil
		case "2":
			m.tab = tabFiles
			return m, nil
		case "3":
			m.tab = tabClocks
			return m, nil
		case "4":
			m.tab = tabPages
			return m, nil
		case "tab":
			m.tab = (m.tab + 1) % 4
			return m, nil
		}

		switch m.tab {
		case tabProgress:
			switch k {
			case "+", "=", "up", "k", "right", "l":
				for i := 0; i < 3; i++ {
					m.bars[i].Increment(0.15, ctx.Now, ctx.Animated())
				}
			case "-", "_", "down", "j", "left", "h":
				for i := 0; i < 3; i++ {
					m.bars[i].Increment(-0.15, ctx.Now, ctx.Animated())
				}
			case "r":
				m.bars[0].AnimateTo(0.72, ctx.Now, ctx.Animated())
				m.bars[1].AnimateTo(0.56, ctx.Now, ctx.Animated())
				m.bars[2].AnimateTo(0.84, ctx.Now, ctx.Animated())
			case "i":
				m.bars[3].Indeterminate = !m.bars[3].Indeterminate
				if !m.bars[3].Indeterminate {
					m.bars[3].SetPercent(0.45)
				}
			}

		case tabFiles:
			if k == "e" {
				filters := [][]string{nil, {".go"}, {".md", ".yml"}}
				m.extFilter = (m.extFilter + 1) % len(filters)
				m.picker.SetAllowedTypes(filters[m.extFilter]...)
				lbl := "all files"
				if len(filters[m.extFilter]) > 0 {
					lbl = fmt.Sprintf("filter %v", filters[m.extFilter])
				}
				m.toast.Show(widget.ToastInfo, lbl, ctx.Now, 2*time.Second)
				return m, nil
			}
			return m, m.picker.Update(ev, ctx)

		case tabClocks:
			switch k {
			case "s", " ":
				running := m.stopwatch.Toggle(ctx.Now)
				if running {
					m.toast.Show(widget.ToastOK, "Stopwatch started", ctx.Now, 1500*time.Millisecond)
				} else {
					m.toast.Show(widget.ToastInfo, "Stopwatch paused", ctx.Now, 1500*time.Millisecond)
				}
			case "l":
				d := m.stopwatch.Lap(ctx.Now)
				m.toast.Show(widget.ToastInfo, "Lap "+widget.FormatDuration(d, true), ctx.Now, 1500*time.Millisecond)
			case "x":
				m.stopwatch.Reset(ctx.Now)
				m.toast.Show(widget.ToastInfo, "Stopwatch reset", ctx.Now, 1500*time.Millisecond)
			case "d":
				m.timer.Toggle(ctx.Now)
			case "r":
				m.timer.Reset(ctx.Now)
				m.toast.Show(widget.ToastInfo, "Timer reset to 00:30", ctx.Now, 1500*time.Millisecond)
			}

		case tabPages:
			if k == "p" {
				m.paginator.Style = (m.paginator.Style + 1) % 3
				m.toast.Show(widget.ToastInfo, "Paginator: "+m.paginator.Style.String(), ctx.Now, 1500*time.Millisecond)
				return m, nil
			}
			m.paginator.Update(ev, ctx)
		}
	}
	return m, nil
}

func (m *WidgetsModel) needsLiveClock() bool {
	if m.stopwatch.NeedsTick() || m.timer.NeedsTick() {
		return true
	}
	if m.tab == tabProgress {
		for _, b := range m.bars {
			if b.NeedsTick() {
				return true
			}
		}
	}
	return false
}

func (m *WidgetsModel) View(ctx pulse.FrameContext) pulse.View {
	w := max(ctx.Width, 1)
	h := max(ctx.Height, 1)
	tok := ctx.Theme.Tokens

	root := gfx.NewBuffer(w, h)
	root.Clear(ctx.Style(tok.FgBase, tok.BgBase))

	rows := layout.SplitCol(layout.Rect{W: w, H: h}, 0,
		layout.Fixed(2),
		layout.Flex(1),
		layout.Fixed(1),
	)
	hdr, body, ftr := rows[0], rows[1], rows[2]

	// Header with brand pill + interactive tab pills + clock badge.
	root.FillRect(hdr.X, hdr.Y, hdr.W, hdr.H, ' ', ctx.Style(tok.FgBase, tok.BgSubtle))
	cx := 1
	cx += root.WriteString(cx, 0, " PULSE WIDGETS ", ctx.Style(tok.OnPrimary, tok.Primary).Bold())
	cx += 2
	for i, name := range tabNames {
		st := ctx.Style(tok.FgSubtle, tok.BgSubtle)
		if tabKind(i) == m.tab {
			st = ctx.Style(tok.Accent, tok.BgElevated).Bold()
		}
		cx += root.WriteString(cx, 0, " "+name+" ", st) + 1
	}
	live := m.needsLiveClock()
	badge := " 0 TICKS "
	bFg, bBg := tok.FgMuted, tok.BgElevated
	if live {
		badge = " 20 FPS "
		bFg = tok.Success
	}
	if w > gfx.StringWidth(badge)+cx+1 {
		root.WriteString(w-gfx.StringWidth(badge)-1, 0, badge, ctx.Style(bFg, bBg).Bold())
	}
	for x := 0; x < w; x++ {
		root.Set(x, 1, '─', ctx.Style(tok.Separator, tok.BgSubtle))
	}

	// Body view for active tab.
	if !body.Empty() {
		inner := layout.Rect{X: body.X + 2, Y: body.Y + 1, W: max(1, body.W-4), H: max(1, body.H-2)}
		switch m.tab {
		case tabProgress:
			m.renderProgressTab(ctx, root, inner)
		case tabFiles:
			fpBuf := gfx.NewBuffer(inner.W, inner.H)
			m.picker.Render(ctx, fpBuf)
			blit(root, fpBuf, inner.X, inner.Y)
		case tabClocks:
			m.renderClocksTab(ctx, root, inner)
		case tabPages:
			m.renderPagesTab(ctx, root, inner)
		}
	}

	// Bottom themed keycap HelpBar.
	hbBuf := gfx.NewBuffer(ftr.W, 1)
	m.help.Render(ctx, hbBuf)
	blit(root, hbBuf, ftr.X, ftr.Y)

	var layers []gfx.Layer
	if m.help.Expanded {
		layers = append(layers, m.help.Layer(ctx, w, h, 50))
	}
	if m.toast.Active() && w >= 20 {
		tw := min(w-4, gfx.StringWidth(m.toast.Text())+10)
		tb := gfx.NewBuffer(tw, 1)
		m.toast.Render(ctx, tb)
		layers = append(layers, gfx.Layer{Buf: tb, X: max(0, w-tw-2), Y: 2, Z: 100})
	}

	return pulse.View{
		Root:           root,
		Layers:         layers,
		AltScreen:      true,
		MouseMode:      term.MouseClick,
		BracketedPaste: true,
		CursorVisible:  false,
		Background:     tok.BgBase,
		LiveClock:      live,
	}
}

func (m *WidgetsModel) renderProgressTab(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	root.WriteString(r.X, r.Y, "SUB-CELL PROGRESS BARS  ·  Fluent cubic-bezier easing, 0 external deps", ctx.Style(tok.Primary, tok.BgBase).Bold())
	for i, bar := range m.bars {
		y := r.Y + 2 + i*3
		if y >= r.Y+r.H {
			break
		}
		buf := gfx.NewBuffer(r.W, 1)
		bar.Render(ctx, buf)
		blit(root, buf, r.X, y)
	}
	hintY := r.Y + r.H - 1
	if hintY > r.Y+12 {
		root.WriteString(r.X, hintY, "Keys:  +/- adjust ±15%  ·  r reset  ·  i toggle shimmer", ctx.Style(tok.FgSubtle, tok.BgBase))
	}
}

func (m *WidgetsModel) renderClocksTab(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	y := r.Y
	root.WriteString(r.X, y, "STOPWATCH  ·  deterministic FrameContext.Now, 0 leaked tickers", ctx.Style(tok.Primary, tok.BgBase).Bold())
	y += 2
	swBuf := gfx.NewBuffer(r.W, 1)
	m.stopwatch.Render(ctx, swBuf)
	blit(root, swBuf, r.X, y)
	y += 2
	laps := m.stopwatch.Laps()
	if len(laps) > 0 && y < r.Y+r.H-6 {
		root.WriteString(r.X, y, "Laps:", ctx.Style(tok.FgSubtle, tok.BgBase))
		y++
		for i := len(laps) - 1; i >= 0 && y < r.Y+r.H-5; i-- {
			line := fmt.Sprintf("  #%d  %s", i+1, widget.FormatDuration(laps[i], true))
			root.WriteString(r.X, y, line, ctx.Style(tok.Accent, tok.BgBase))
			y++
		}
		y++
	}
	if y+3 < r.Y+r.H {
		root.WriteString(r.X, y, "COUNTDOWN TIMER  ·  urgency color shift + single-shot timeout", ctx.Style(tok.Primary, tok.BgBase).Bold())
		y += 2
		tmBuf := gfx.NewBuffer(r.W, 1)
		m.timer.Render(ctx, tmBuf)
		blit(root, tmBuf, r.X, y)
	}
	hintY := r.Y + r.H - 1
	if hintY > y+1 {
		root.WriteString(r.X, hintY, "Keys:  s stopwatch run/pause  ·  l lap  ·  x reset  ·  d timer run/pause  ·  r reset 30s", ctx.Style(tok.FgSubtle, tok.BgBase))
	}
}

func (m *WidgetsModel) renderPagesTab(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	root.WriteString(r.X, r.Y, "PULSE UI KIT CATALOG  ·  "+m.paginator.Style.String()+" paginator", ctx.Style(tok.Primary, tok.BgBase).Bold())

	start, end := m.paginator.GetSliceBounds(len(catalogItems))
	y := r.Y + 2
	for i := start; i < end && y+1 < r.Y+r.H-2; i++ {
		it := catalogItems[i]
		root.FillRect(r.X, y, r.W, 1, ' ', ctx.Style(tok.FgBase, tok.BgSubtle))
		name := fmt.Sprintf(" %-12s ", it.name)
		root.WriteString(r.X, y, name, ctx.Style(tok.Accent, tok.BgElevated).Bold())
		root.WriteString(r.X+gfx.StringWidth(name)+1, y, widget.TruncateToWidth(it.desc, max(0, r.W-gfx.StringWidth(name)-2)), ctx.Style(tok.FgBase, tok.BgSubtle))
		y += 2
	}

	pgY := r.Y + r.H - 2
	if pgY > r.Y+2 {
		pw := min(28, r.W)
		pgBuf := gfx.NewBuffer(pw, 1)
		m.paginator.Render(ctx, pgBuf)
		blit(root, pgBuf, r.X, pgY)
		root.WriteString(r.X+pw+2, pgY, widget.TruncateToWidth("h/l page · p style", max(0, r.W-pw-2)), ctx.Style(tok.FgSubtle, tok.BgBase))
	}
}

func (m *WidgetsModel) cycleTheme(ctx pulse.FrameContext) pulse.Cmd {
	nextIdx := (m.themeIdx + 1) % len(themeOrder)
	next, ok := m.registry.Get(themeOrder[nextIdx])
	if !ok {
		next = theme.Midnight()
	}
	m.themeIdx = nextIdx
	return func() pulse.Msg { return pulse.ThemeChangedMsg{Theme: next} }
}

func blit(dst, src *gfx.Buffer, x, y int) {
	if dst == nil || src == nil {
		return
	}
	var comp gfx.Compositor
	comp.Add(gfx.Layer{Buf: src, X: x, Y: y, Z: 0})
	comp.Compose(dst)
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	p := pulse.NewProgram(NewWidgetsModel(dir), pulse.WithTheme(theme.Midnight()))
	if err := p.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
