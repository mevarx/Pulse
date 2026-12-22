// Package main runs the Pulse System Monitor showcase: a live btop/htop-style
// telemetry dashboard featuring CIELAB heat-colored CPU core meters, dual-row
// Braille sparklines, a sortable/selectable process table, and a floating
// Liquid Glass process inspector modal.
//
// Inspired by Bubble Tea's realtime, table, table-resize, and timer examples,
// rebuilt natively on Pulse's deterministic MVU runtime and zero-idle-tick clock.
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

type sortKey int

const (
	sortByCPU sortKey = iota
	sortByMem
	sortByPID
)

func (s sortKey) String() string {
	switch s {
	case sortByMem:
		return "MEM"
	case sortByPID:
		return "PID"
	default:
		return "CPU"
	}
}

type procEntry struct {
	PID     int
	Name    string
	User    string
	State   string
	CPU     float64
	MemPct  float64
	RSSMB   int
	Threads int
	Cmd     string
}

// SysMonModel implements pulse.Model for the live telemetry dashboard.
type SysMonModel struct {
	Paused    bool
	SortBy    sortKey
	Inspector bool
	Material  gfx.Material
	ThemeName string

	Tick       uint64
	Cores      [12]float64
	CPUHist    *widget.Sparkline
	MemHist    *widget.Sparkline
	NetRXHist  *widget.Sparkline
	NetTXHist  *widget.Sparkline
	DiskHist   *widget.Sparkline
	Table      *widget.Table
	MemUsedGB  float64
	MemTotalGB float64
	SwapUsedGB float64
	NetRXMBs   float64
	NetTXMBs   float64
	DiskMBs    float64

	procs    []procEntry
	themes   *theme.Registry
	themeIdx int
	matList  []gfx.Material
	matIdx   int
}

// NewSysMonModel creates a pre-seeded SysMonModel so frame 0 renders rich
// telemetry waves immediately.
func NewSysMonModel() *SysMonModel {
	newSpark := func(maxN int) *widget.Sparkline {
		s := widget.NewSparkline()
		s.MaxSamples = maxN
		s.UseBraille = true
		s.Fill = true
		s.Gradient = true
		return s
	}

	m := &SysMonModel{
		Material:   gfx.MaterialGlass,
		ThemeName:  "midnight",
		CPUHist:    newSpark(96),
		MemHist:    newSpark(96),
		NetRXHist:  newSpark(64),
		NetTXHist:  newSpark(64),
		DiskHist:   newSpark(64),
		MemTotalGB: 32.0,
		MemUsedGB:  14.8,
		SwapUsedGB: 0.4,
		themes:     theme.NewRegistry(),
		matList:    []gfx.Material{gfx.MaterialGlass, gfx.MaterialBlurred, gfx.MaterialClear, gfx.MaterialSolid},
		procs: []procEntry{
			{PID: 4821, Name: "pulse-render", User: "varx", State: "R", CPU: 28.4, MemPct: 4.2, RSSMB: 1344, Threads: 12, Cmd: "go run ./examples/artdemo"},
			{PID: 1904, Name: "gopls", User: "varx", State: "S", CPU: 14.2, MemPct: 11.8, RSSMB: 3776, Threads: 16, Cmd: "gopls serve -rpc.trace"},
			{PID: 812, Name: "containerd", User: "root", State: "S", CPU: 6.1, MemPct: 3.4, RSSMB: 1088, Threads: 18, Cmd: "/usr/bin/containerd --config /etc/containerd/config.toml"},
			{PID: 5112, Name: "node-vite", User: "varx", State: "R", CPU: 11.7, MemPct: 6.9, RSSMB: 2208, Threads: 11, Cmd: "node node_modules/.bin/vite --port 5173"},
			{PID: 3340, Name: "postgres", User: "pg", State: "S", CPU: 5.3, MemPct: 8.6, RSSMB: 2752, Threads: 8, Cmd: "postgres: writer process"},
			{PID: 2298, Name: "tmux-server", User: "varx", State: "S", CPU: 2.1, MemPct: 0.8, RSSMB: 256, Threads: 2, Cmd: "tmux: server (/tmp/tmux-1000/default)"},
			{PID: 6041, Name: "rustc-worker", User: "varx", State: "R", CPU: 22.8, MemPct: 5.1, RSSMB: 1632, Threads: 8, Cmd: "rustc --edition=2021 src/lib.rs"},
			{PID: 118, Name: "systemd-jrn", User: "root", State: "S", CPU: 0.9, MemPct: 0.6, RSSMB: 192, Threads: 1, Cmd: "/lib/systemd/systemd-journald"},
			{PID: 7190, Name: "redis-srv", User: "redis", State: "S", CPU: 3.4, MemPct: 2.1, RSSMB: 672, Threads: 4, Cmd: "redis-server 127.0.0.1:6379"},
			{PID: 992, Name: "sshd", User: "root", State: "S", CPU: 0.4, MemPct: 0.2, RSSMB: 64, Threads: 1, Cmd: "sshd: /usr/sbin/sshd -D"},
		},
	}

	cols := []widget.TableColumn{
		{Title: "PID", Width: 7, Align: widget.AlignRight},
		{Title: "PROCESS", Flex: 2},
		{Title: "USER", Width: 7},
		{Title: "ST", Width: 3, Align: widget.AlignCenter},
		{Title: "CPU%", Width: 8, Align: widget.AlignRight},
		{Title: "MEM%", Width: 7, Align: widget.AlignRight},
		{Title: "RSS", Width: 9, Align: widget.AlignRight},
		{Title: "THR", Width: 5, Align: widget.AlignRight},
		{Title: "COMMAND", Flex: 3},
	}
	m.Table = widget.NewTable(cols, nil)

	// Warm up 64 samples so charts look alive immediately.
	for i := 0; i < 64; i++ {
		m.sample()
	}
	m.refreshTable()
	return m
}

func (m *SysMonModel) Init() pulse.Cmd { return nil }

func (m *SysMonModel) sample() {
	m.Tick++
	t := float64(m.Tick) * 0.14
	var total float64
	for i := range m.Cores {
		fi := float64(i)
		base := 26.0 + 20.0*math.Sin(t*0.7+fi*0.65) + 14.0*math.Cos(t*1.5-fi*0.9)
		spike := 18.0 * math.Pow(max(0, math.Sin(t*0.35+fi*1.7)), 4.0)
		v := max(3.0, min(98.0, base+spike))
		m.Cores[i] = v
		total += v
	}
	avgCPU := total / float64(len(m.Cores))
	m.CPUHist.Push(avgCPU)

	m.MemUsedGB = max(10.0, min(28.5, 16.2+2.6*math.Sin(t*0.22)+0.9*math.Cos(t*0.81)))
	m.MemHist.Push(m.MemUsedGB / m.MemTotalGB * 100.0)
	m.SwapUsedGB = 0.4 + 0.15*max(0, math.Sin(t*0.18))

	m.NetRXMBs = max(0.8, 38.0+26.0*math.Sin(t*0.9)+14.0*math.Sin(t*2.3))
	m.NetTXMBs = max(0.4, 16.0+11.0*math.Cos(t*0.75)+7.0*math.Sin(t*1.9))
	m.NetRXHist.Push(m.NetRXMBs)
	m.NetTXHist.Push(m.NetTXMBs)

	m.DiskMBs = max(4.0, 95.0+72.0*math.Pow(max(0, math.Sin(t*0.55+0.4)), 2.0)+18.0*math.Cos(t*1.7))
	m.DiskHist.Push(m.DiskMBs)

	for i := range m.procs {
		fi := float64(i)
		delta := 1.6 * math.Sin(t*1.1+fi*1.3)
		if m.procs[i].State == "R" {
			delta *= 2.4
		}
		m.procs[i].CPU = max(0.1, min(96.0, m.procs[i].CPU*0.86+(m.procs[i].CPU+delta)*0.14+0.35*math.Cos(t*0.6+fi)))
	}
}

func (m *SysMonModel) sortedProcs() []procEntry {
	out := make([]procEntry, len(m.procs))
	copy(out, m.procs)
	sort.Slice(out, func(i, j int) bool {
		switch m.SortBy {
		case sortByMem:
			if out[i].MemPct != out[j].MemPct {
				return out[i].MemPct > out[j].MemPct
			}
		case sortByPID:
			return out[i].PID < out[j].PID
		default:
			if out[i].CPU != out[j].CPU {
				return out[i].CPU > out[j].CPU
			}
		}
		return out[i].PID < out[j].PID
	})
	return out
}

func (m *SysMonModel) refreshTable() {
	list := m.sortedProcs()
	rows := make([][]string, len(list))
	for i, p := range list {
		rows[i] = []string{
			fmt.Sprintf("%d", p.PID),
			p.Name,
			p.User,
			p.State,
			fmt.Sprintf("%.1f%%", p.CPU),
			fmt.Sprintf("%.1f%%", p.MemPct),
			fmt.Sprintf("%d MB", p.RSSMB),
			fmt.Sprintf("%d", p.Threads),
			p.Cmd,
		}
	}
	m.Table.SetRows(rows)
}

func (m *SysMonModel) cycleTheme() pulse.Cmd {
	list := m.themes.List()
	if len(list) == 0 {
		return nil
	}
	m.themeIdx = (m.themeIdx + 1) % len(list)
	next := list[m.themeIdx]
	m.ThemeName = next.Name
	return func() pulse.Msg { return pulse.ThemeChangedMsg{Theme: next} }
}

func (m *SysMonModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.TickMsg:
		if !m.Paused && ctx.Animated() {
			m.sample()
			m.refreshTable()
		}
	case pulse.KeyMsg:
		switch ev.String() {
		case "ctrl+c", "q":
			return m, pulse.Quit()
		case "esc":
			if m.Inspector {
				m.Inspector = false
				return m, nil
			}
		case "enter":
			m.Inspector = !m.Inspector
			return m, nil
		case "space":
			m.Paused = !m.Paused
			return m, nil
		case "s":
			m.SortBy = (m.SortBy + 1) % 3
			m.refreshTable()
			return m, nil
		case "g":
			m.matIdx = (m.matIdx + 1) % len(m.matList)
			m.Material = m.matList[m.matIdx]
			return m, nil
		case "t":
			return m, m.cycleTheme()
		}
		if !m.Inspector {
			return m, m.Table.Update(msg, ctx)
		}
	}
	return m, nil
}

func (m *SysMonModel) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	buf.Clear(gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg})

	// Header bar.
	m.renderHeader(ctx, buf)

	// Main layout: top metrics (12 rows) + process table (flex) + footer (1 row).
	body := layout.Rect{X: 0, Y: 1, W: ctx.Width, H: max(1, ctx.Height-2)}
	rows := layout.SplitCol(body, 0,
		layout.Fixed(11).WithMin(8),
		layout.Flex(1).WithMin(6),
	)
	topRect, procRect := rows[0], rows[1]

	topCols := layout.SplitRow(topRect, 1,
		layout.Flex(3).WithMin(32),
		layout.Flex(2).WithMin(24),
	)
	m.renderCPUPanel(ctx, buf, topCols[0])
	m.renderIOPanel(ctx, buf, topCols[1])
	m.renderProcPanel(ctx, buf, procRect)
	m.renderFooter(ctx, buf, ctx.Height-1)

	var layers []gfx.Layer
	if m.Inspector {
		list := m.sortedProcs()
		idx := m.Table.SelectedIndex()
		if idx >= 0 && idx < len(list) {
			p := list[idx]
			modal := widget.NewModal(fmt.Sprintf("Process Inspector · PID %d", p.PID), 58, 12)
			modal.Material = m.Material
			modal.DimBackdrop = true
			layer := modal.Layer(ctx, ctx.Width, ctx.Height, 60, func(ctx pulse.FrameContext, inner gfx.SubView) {
				fg := gfx.Style{Fg: ctx.Color(tok.FgBase)}
				dim := gfx.Style{Fg: ctx.Color(tok.FgMuted)}
				acc := gfx.Style{Fg: ctx.Color(tok.Accent)}.Bold()
				inner.WriteString(1, 0, "NAME     ", dim)
				inner.WriteString(10, 0, p.Name, acc)
				inner.WriteString(1, 1, "USER     ", dim)
				inner.WriteString(10, 1, fmt.Sprintf("%s   STATE %s   THREADS %d", p.User, p.State, p.Threads), fg)
				inner.WriteString(1, 2, "CPU      ", dim)
				inner.WriteString(10, 2, fmt.Sprintf("%.1f%%", p.CPU), acc)
				inner.WriteString(1, 3, "MEMORY   ", dim)
				inner.WriteString(10, 3, fmt.Sprintf("%.1f%%  (%d MB RSS)", p.MemPct, p.RSSMB), fg)
				inner.WriteString(1, 5, "COMMAND", dim)
				inner.WriteString(1, 6, widget.TruncateToWidth(p.Cmd, max(1, inner.Width-2)), fg)
				inner.WriteString(1, 8, "Press Enter or Esc to close", dim)
			})
			layers = append(layers, layer)
		}
	}

	return pulse.View{
		Root:           buf,
		Layers:         layers,
		AltScreen:      true,
		BracketedPaste: false,
		Background:     tok.BgBase,
		LiveClock:      !m.Paused && ctx.Animated(),
	}
}

func (m *SysMonModel) renderHeader(ctx pulse.FrameContext, buf *gfx.Buffer) {
	tok := ctx.Theme.Tokens
	barBg := ctx.Color(tok.BgSurface)
	buf.FillRect(0, 0, ctx.Width, 1, ' ', gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: barBg})

	badgeInk := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, tok.Primary))
	buf.WriteString(1, 0, " PULSE SYSMON ", gfx.Style{Fg: badgeInk, Bg: ctx.Color(tok.Primary)}.Bold())

	status := " 20 FPS "
	statusBg := ctx.Color(tok.Success)
	if m.Paused || !ctx.Animated() {
		status = " PAUSED · 0 TICKS "
		statusBg = ctx.Color(tok.Warning)
	}
	statusInk := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, tok.Success))
	buf.WriteString(16, 0, status, gfx.Style{Fg: statusInk, Bg: statusBg}.Bold())

	info := fmt.Sprintf("host: pulse-devbox  ·  load: 1.84 1.62 1.41  ·  up: 4d 11h  ·  theme: %s", m.ThemeName)
	ix := 16 + gfx.StringWidth(status) + 2
	if ix < ctx.Width {
		buf.WriteString(ix, 0, widget.TruncateToWidth(info, ctx.Width-ix-1), gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: barBg})
	}
}

func (m *SysMonModel) renderCPUPanel(ctx pulse.FrameContext, buf *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	borderSt := gfx.Style{Fg: ctx.Color(tok.BorderFocused), Bg: bg}
	buf.DrawBox(r.X, r.Y, r.W, r.H, gfx.BorderRounded, borderSt)

	avg := 0.0
	for _, c := range m.Cores {
		avg += c
	}
	avg /= float64(len(m.Cores))
	title := fmt.Sprintf(" CPU · %.1f%% avg · 12 cores ", avg)
	buf.WriteString(r.X+2, r.Y, title, gfx.Style{Fg: ctx.Color(tok.Primary), Bg: bg}.Bold())

	// Top half: high-res Braille sparkline.
	innerW := max(1, r.W-2)
	spH := max(2, r.H-6)
	spBuf := gfx.NewBuffer(innerW, spH)
	m.CPUHist.Render(ctx, spBuf)
	blitBuf(buf, spBuf, r.X+1, r.Y+1)

	// Bottom 4 rows: 3 columns × 4 rows of core heat meters.
	meterY := r.Y + 1 + spH
	cols := 3
	colW := innerW / cols
	for i, pct := range m.Cores {
		c := i % cols
		row := i / cols
		if meterY+row >= r.Y+r.H-1 {
			break
		}
		mx := r.X + 1 + c*colW
		label := fmt.Sprintf("C%02d ", i)
		pctTxt := fmt.Sprintf(" %4.0f%%", pct)
		barW := max(3, colW-len(label)-len(pctTxt)-1)
		buf.WriteString(mx, meterY+row, label, gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg})
		drawHeatBar(ctx, buf, mx+len(label), meterY+row, barW, pct/100.0)
		buf.WriteString(mx+len(label)+barW, meterY+row, pctTxt, gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg})
	}
}

func (m *SysMonModel) renderIOPanel(ctx pulse.FrameContext, buf *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	buf.DrawBox(r.X, r.Y, r.W, r.H, gfx.BorderRounded, gfx.Style{Fg: ctx.Color(tok.Border), Bg: bg})
	buf.WriteString(r.X+2, r.Y, " Memory · Network · Disk ", gfx.Style{Fg: ctx.Color(tok.Secondary), Bg: bg}.Bold())

	innerW := max(1, r.W-2)
	memPct := m.MemUsedGB / m.MemTotalGB
	buf.WriteString(r.X+2, r.Y+1, fmt.Sprintf("MEM  %.1f / %.0f GB (%.0f%%)", m.MemUsedGB, m.MemTotalGB, memPct*100), gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg}.Bold())
	drawHeatBar(ctx, buf, r.X+2, r.Y+2, max(4, innerW-2), memPct)
	buf.WriteString(r.X+2, r.Y+3, fmt.Sprintf("SWP  %.2f / 8.0 GB", m.SwapUsedGB), gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg})

	if r.H >= 8 {
		buf.WriteString(r.X+2, r.Y+4, fmt.Sprintf("NET  ↓ %.1f MB/s   ↑ %.1f MB/s", m.NetRXMBs, m.NetTXMBs), gfx.Style{Fg: ctx.Color(tok.Accent), Bg: bg}.Bold())
		sp := gfx.NewBuffer(max(1, innerW-2), 2)
		m.NetRXHist.Render(ctx, sp)
		blitBuf(buf, sp, r.X+2, r.Y+5)
	}
	if r.H >= 10 {
		buf.WriteString(r.X+2, r.Y+7, fmt.Sprintf("DISK %.0f MB/s  NVMe0n1p2", m.DiskMBs), gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg}.Bold())
		sp := gfx.NewBuffer(max(1, innerW-2), max(1, r.H-9))
		m.DiskHist.Render(ctx, sp)
		blitBuf(buf, sp, r.X+2, r.Y+8)
	}
}

func (m *SysMonModel) renderProcPanel(ctx pulse.FrameContext, buf *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	buf.DrawBox(r.X, r.Y, r.W, r.H, gfx.BorderRounded, gfx.Style{Fg: ctx.Color(tok.Border), Bg: bg})
	title := fmt.Sprintf(" Processes (%d) · sort: %s ", len(m.procs), m.SortBy.String())
	buf.WriteString(r.X+2, r.Y, title, gfx.Style{Fg: ctx.Color(tok.Accent), Bg: bg}.Bold())

	if r.W > 2 && r.H > 2 {
		tblBuf := gfx.NewBuffer(r.W-2, r.H-2)
		m.Table.Render(ctx, tblBuf)
		blitBuf(buf, tblBuf, r.X+1, r.Y+1)
	}
}

func blitBuf(dst, src *gfx.Buffer, x, y int) {
	for sy := 0; sy < src.Height; sy++ {
		dy := y + sy
		if dy < 0 || dy >= dst.Height {
			continue
		}
		for sx := 0; sx < src.Width; sx++ {
			dx := x + sx
			if dx < 0 || dx >= dst.Width {
				continue
			}
			c := src.At(sx, sy)
			if c.Width == 0 {
				continue
			}
			r := c.Rune
			if r == 0 {
				r = ' '
			}
			dst.Set(dx, dy, r, c.Style)
		}
	}
}

func (m *SysMonModel) renderFooter(ctx pulse.FrameContext, buf *gfx.Buffer, y int) {
	tok := ctx.Theme.Tokens
	barBg := ctx.Color(tok.BgSurface)
	barSt := gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: barBg}
	buf.FillRect(0, y, ctx.Width, 1, ' ', barSt)

	keyInk := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, tok.Primary))
	keySt := gfx.Style{Fg: keyInk, Bg: ctx.Color(tok.Primary)}.Bold()
	hints := []struct{ k, label string }{
		{"↑↓", "Select"},
		{"enter", "Inspect"},
		{"s", "Sort"},
		{"g", "Glass"},
		{"space", "Pause"},
		{"t", "Theme"},
		{"q", "Quit"},
	}
	cx := 1
	for _, h := range hints {
		buf.WriteString(cx, y, " "+h.k+" ", keySt)
		cx += len([]rune(h.k)) + 2
		buf.WriteString(cx, y, " "+h.label+" ", barSt)
		cx += len(h.label) + 2
	}
	right := fmt.Sprintf("%dx%d · %s · sort:%s ", ctx.Width, ctx.Height, strings.ToLower(m.Material.String()), m.SortBy.String())
	rx := ctx.Width - gfx.StringWidth(right)
	if rx > cx {
		buf.WriteString(rx, y, right, gfx.Style{Fg: ctx.Color(tok.Accent), Bg: barBg}.Bold())
	}
}

func drawHeatBar(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, w int, frac float64) {
	if w <= 0 {
		return
	}
	frac = max(0, min(1, frac))
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	empty := gfx.Style{Fg: ctx.Color(tok.BgSurface), Bg: bg}
	filled := int(math.Round(frac * float64(w)))
	start := ctx.Color(tok.Primary)
	mid := ctx.Color(tok.Accent)
	hot := ctx.Color(tok.Warning)
	if frac > 0.80 {
		hot = ctx.Color(tok.Error)
	}
	for i := 0; i < w; i++ {
		if i < filled {
			t := float64(i) / float64(max(1, w-1))
			col := gfx.LerpLAB(start, mid, t*2)
			if t > 0.5 {
				col = gfx.LerpLAB(mid, hot, (t-0.5)*2)
			}
			buf.Set(x+i, y, '━', gfx.Style{Fg: col, Bg: bg})
		} else {
			buf.Set(x+i, y, '─', empty)
		}
	}
}

func main() {
	prog := pulse.NewProgram(NewSysMonModel(), pulse.WithTheme(theme.Midnight()))
	if err := prog.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
