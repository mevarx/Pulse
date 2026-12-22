// Package main runs the Pulse Package & Build Pipeline showcase: a sleek
// concurrent package installer with 4 metric cards, CIELAB gradient progress
// bars, animated Braille throughput sparkline, and live timestamped build log.
//
// Inspired by Bubble Tea's package-manager, progress-animated, and spinner
// examples, upgraded into a rich concurrent pipeline with zero idle ticks on
// completion or pause.
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

type pkgStage int

const (
	stageQueued pkgStage = iota
	stageFetch
	stageVerify
	stageCompile
	stageDone
)

func (s pkgStage) Label() string {
	switch s {
	case stageFetch:
		return "FETCH"
	case stageVerify:
		return "SHA256"
	case stageCompile:
		return "BUILD"
	case stageDone:
		return "DONE"
	default:
		return "QUEUE"
	}
}

type pkgTask struct {
	Name     string
	Version  string
	SizeMB   float64
	Progress float64 // 0..1
	Speed    float64 // progress per tick
	Stage    pkgStage
	Elapsed  float64 // seconds
}

// PackagerModel implements pulse.Model for the concurrent build pipeline demo.
type PackagerModel struct {
	Paused    bool
	ThemeName string
	Tick      uint64
	Elapsed   float64
	Done      bool

	tasks    []pkgTask
	logs     []string
	speed    *widget.Sparkline
	spinner  *widget.Spinner
	themes   *theme.Registry
	themeIdx int
}

var brailleSpin = []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'}

// NewPackagerModel builds a seeded PackagerModel already mid-flight so the
// very first screenshot shows every stage (done, build, verify, fetch, queue).
func NewPackagerModel() *PackagerModel {
	sp := widget.NewSparkline()
	sp.MaxSamples = 64
	sp.UseBraille = true
	sp.Fill = true
	sp.Gradient = true

	m := &PackagerModel{
		ThemeName: "midnight",
		speed:     sp,
		spinner:   widget.NewSpinner(""),
		themes:    theme.NewRegistry(),
	}
	m.reset()
	// Advance 38 ticks so the pipeline showcases done, compiling, verifying,
	// fetching, and queued tasks simultaneously.
	for i := 0; i < 38; i++ {
		m.step()
	}
	return m
}

func (m *PackagerModel) reset() {
	m.Tick = 0
	m.Elapsed = 0
	m.Done = false
	m.Paused = false
	m.logs = []string{"00.0s  INFO  Resolved dependency graph (12 modules, 0 conflicts)"}
	m.speed.SetValues(nil)
	m.tasks = []pkgTask{
		{Name: "pulse/core", Version: "v2.4.0", SizeMB: 1.8, Speed: 0.055},
		{Name: "pulse/gfx-sextant", Version: "v2.4.0", SizeMB: 3.2, Speed: 0.042},
		{Name: "pulse/glass-blur", Version: "v2.4.0", SizeMB: 2.4, Speed: 0.048},
		{Name: "pulse/ascii-shape", Version: "v2.4.0", SizeMB: 4.1, Speed: 0.036},
		{Name: "pulse/clock-easing", Version: "v2.4.0", SizeMB: 0.9, Speed: 0.062},
		{Name: "pulse/dither-bn16", Version: "v2.4.0", SizeMB: 2.7, Speed: 0.034},
		{Name: "pulse/term-kitty", Version: "v2.4.0", SizeMB: 1.6, Speed: 0.031},
		{Name: "pulse/layout-flex", Version: "v2.4.0", SizeMB: 1.4, Speed: 0.040},
		{Name: "pulse/theme-wcag", Version: "v2.4.0", SizeMB: 1.1, Speed: 0.038},
		{Name: "pulse/widget-md", Version: "v2.4.0", SizeMB: 3.6, Speed: 0.029},
		{Name: "pulse/testkit", Version: "v2.4.0", SizeMB: 1.9, Speed: 0.033},
		{Name: "x/sys+term", Version: "v0.32.0", SizeMB: 2.8, Speed: 0.028},
	}
}

func (m *PackagerModel) Init() pulse.Cmd { return nil }

func (m *PackagerModel) addLog(msg string) {
	line := fmt.Sprintf("%04.1fs  %s", m.Elapsed, msg)
	m.logs = append(m.logs, line)
	if len(m.logs) > 40 {
		m.logs = m.logs[len(m.logs)-40:]
	}
}

func (m *PackagerModel) step() {
	if m.Done {
		return
	}
	m.Tick++
	m.Elapsed += 0.05

	active := 0
	const maxConcurrent = 5
	for i := range m.tasks {
		if m.tasks[i].Stage != stageQueued && m.tasks[i].Stage != stageDone {
			active++
		}
	}

	var throughput float64
	doneCount := 0
	for i := range m.tasks {
		t := &m.tasks[i]
		if t.Stage == stageDone {
			doneCount++
			continue
		}
		if t.Stage == stageQueued {
			if active < maxConcurrent {
				t.Stage = stageFetch
				active++
				m.addLog(fmt.Sprintf("GET   %s@%s (%.1f MB)", t.Name, t.Version, t.SizeMB))
			} else {
				continue
			}
		}

		t.Elapsed += 0.05
		prev := t.Stage
		t.Progress += t.Speed * (0.85 + 0.30*math.Abs(math.Sin(float64(m.Tick)*0.21+float64(i))))
		if t.Progress >= 1.0 {
			t.Progress = 1.0
			t.Stage = stageDone
			doneCount++
			active--
			m.addLog(fmt.Sprintf("OK    %s@%s built in %.1fs", t.Name, t.Version, t.Elapsed))
			continue
		}
		switch {
		case t.Progress >= 0.62:
			t.Stage = stageCompile
		case t.Progress >= 0.42:
			t.Stage = stageVerify
		default:
			t.Stage = stageFetch
		}
		if t.Stage != prev {
			m.addLog(fmt.Sprintf("%-5s %s@%s", t.Stage.Label(), t.Name, t.Version))
		}
		throughput += t.SizeMB * t.Speed * 20.0 * (0.9 + 0.25*math.Sin(float64(m.Tick)*0.33+float64(i)))
	}
	m.speed.Push(throughput)
	if doneCount == len(m.tasks) {
		m.Done = true
		m.addLog("DONE  All 12 packages verified & compiled with 0 warnings")
	}
}

func (m *PackagerModel) cycleTheme() pulse.Cmd {
	list := m.themes.List()
	if len(list) == 0 {
		return nil
	}
	m.themeIdx = (m.themeIdx + 1) % len(list)
	next := list[m.themeIdx]
	m.ThemeName = next.Name
	return func() pulse.Msg { return pulse.ThemeChangedMsg{Theme: next} }
}

func (m *PackagerModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.TickMsg:
		if !m.Paused && !m.Done && ctx.Animated() {
			m.step()
		}
	case pulse.KeyMsg:
		switch ev.String() {
		case "ctrl+c", "q":
			return m, pulse.Quit()
		case "space":
			m.Paused = !m.Paused
		case "r":
			m.reset()
		case "t":
			return m, m.cycleTheme()
		}
	}
	return m, nil
}

func (m *PackagerModel) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	buf.Clear(gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg})

	// Compute aggregate metrics.
	var totalPct, totalMB, doneMB float64
	doneCount := 0
	for _, t := range m.tasks {
		totalPct += t.Progress
		totalMB += t.SizeMB
		doneMB += t.SizeMB * t.Progress
		if t.Stage == stageDone {
			doneCount++
		}
	}
	overall := totalPct / float64(len(m.tasks))
	vals := m.speed.Values()
	curSpeed := 0.0
	if len(vals) > 0 {
		curSpeed = vals[len(vals)-1]
	}

	m.renderHeader(ctx, buf, doneCount, overall)

	// 4 summary KPI cards (rows 1..4).
	cardsRect := layout.Rect{X: 1, Y: 2, W: max(4, ctx.Width-2), H: 3}
	cardCols := layout.SplitRow(cardsRect, 1,
		layout.Flex(1), layout.Flex(1), layout.Flex(1), layout.Flex(1),
	)
	m.drawCard(ctx, buf, cardCols[0], "PACKAGES", fmt.Sprintf("%d / %d", doneCount, len(m.tasks)), tok.Primary)
	m.drawCard(ctx, buf, cardCols[1], "DOWNLOADED", fmt.Sprintf("%.1f / %.1f MB", doneMB, totalMB), tok.Secondary)
	m.drawCard(ctx, buf, cardCols[2], "THROUGHPUT", fmt.Sprintf("%.1f MB/s", curSpeed), tok.Accent)
	stateTxt := fmt.Sprintf("%.1fs · active", m.Elapsed)
	if m.Done {
		stateTxt = fmt.Sprintf("%.1fs · complete", m.Elapsed)
	} else if m.Paused {
		stateTxt = fmt.Sprintf("%.1fs · paused", m.Elapsed)
	}
	m.drawCard(ctx, buf, cardCols[3], "ELAPSED", stateTxt, tok.Success)

	// Overall progress bar row.
	barW := max(8, ctx.Width-24)
	buf.WriteString(2, 6, "TOTAL", gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg}.Bold())
	drawGradientBar(ctx, buf, 9, 6, barW, overall)
	buf.WriteString(10+barW, 6, fmt.Sprintf(" %5.1f%%", overall*100), gfx.Style{Fg: ctx.Color(tok.Accent), Bg: bg}.Bold())

	// Split main body into task list (left) and throughput+logs (right).
	body := layout.Rect{X: 1, Y: 8, W: max(8, ctx.Width-2), H: max(6, ctx.Height-9)}
	panes := layout.SplitRow(body, 1,
		layout.Flex(3).WithMin(36),
		layout.Flex(2).WithMin(28),
	)
	m.renderTasks(ctx, buf, panes[0])
	m.renderRightPane(ctx, buf, panes[1])
	m.renderFooter(ctx, buf, ctx.Height-1)

	return pulse.View{
		Root:       buf,
		AltScreen:  true,
		Background: tok.BgBase,
		LiveClock:  !m.Paused && !m.Done && ctx.Animated(),
	}
}

func (m *PackagerModel) renderHeader(ctx pulse.FrameContext, buf *gfx.Buffer, doneCount int, overall float64) {
	tok := ctx.Theme.Tokens
	barBg := ctx.Color(tok.BgSurface)
	buf.FillRect(0, 0, ctx.Width, 1, ' ', gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: barBg})

	ink := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, tok.Primary))
	buf.WriteString(1, 0, " PULSE PKG PIPELINE ", gfx.Style{Fg: ink, Bg: ctx.Color(tok.Primary)}.Bold())

	badge := " INSTALLING "
	bcol := tok.Accent
	if m.Done {
		badge = " COMPLETE · 0 TICKS "
		bcol = tok.Success
	} else if m.Paused {
		badge = " PAUSED · 0 TICKS "
		bcol = tok.Warning
	}
	bInk := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, bcol))
	buf.WriteString(22, 0, badge, gfx.Style{Fg: bInk, Bg: ctx.Color(bcol)}.Bold())

	meta := fmt.Sprintf("%d/%d targets · %.0f%% · theme: %s", doneCount, len(m.tasks), overall*100, m.ThemeName)
	mx := 22 + gfx.StringWidth(badge) + 2
	if mx < ctx.Width {
		buf.WriteString(mx, 0, widget.TruncateToWidth(meta, ctx.Width-mx-1), gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: barBg})
	}
}

func (m *PackagerModel) drawCard(ctx pulse.FrameContext, buf *gfx.Buffer, r layout.Rect, label, val string, accent theme.Color) {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgSurface)
	buf.FillRect(r.X, r.Y, r.W, r.H, ' ', gfx.Style{Bg: bg})
	buf.DrawBox(r.X, r.Y, r.W, r.H, gfx.BorderRounded, gfx.Style{Fg: ctx.Color(tok.Border), Bg: bg})
	buf.WriteString(r.X+2, r.Y, " "+label+" ", gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg})
	buf.WriteString(r.X+2, r.Y+1, widget.TruncateToWidth(val, max(1, r.W-4)), gfx.Style{Fg: ctx.Color(accent), Bg: bg}.Bold())
}

func (m *PackagerModel) renderTasks(ctx pulse.FrameContext, buf *gfx.Buffer, r layout.Rect) {
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	buf.DrawBox(r.X, r.Y, r.W, r.H, gfx.BorderRounded, gfx.Style{Fg: ctx.Color(tok.BorderFocused), Bg: bg})
	buf.WriteString(r.X+2, r.Y, " Build Targets (5× concurrent) ", gfx.Style{Fg: ctx.Color(tok.Primary), Bg: bg}.Bold())

	spin := brailleSpin[int(m.Tick)%len(brailleSpin)]
	maxRows := max(1, r.H-2)
	for i := 0; i < len(m.tasks) && i < maxRows; i++ {
		t := m.tasks[i]
		ry := r.Y + 1 + i
		var glyph rune
		var gcol theme.Color
		switch t.Stage {
		case stageDone:
			glyph = '✓'
			gcol = tok.Success
		case stageQueued:
			glyph = '○'
			gcol = tok.FgMuted
		default:
			glyph = spin
			gcol = tok.Accent
		}
		buf.Set(r.X+2, ry, glyph, gfx.Style{Fg: ctx.Color(gcol), Bg: bg}.Bold())

		nameTxt := fmt.Sprintf("%-18s", widget.TruncateToWidth(t.Name, 18))
		buf.WriteString(r.X+4, ry, nameTxt, gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg})

		stageSt := gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg}
		if t.Stage == stageDone {
			stageSt = gfx.Style{Fg: ctx.Color(tok.Success), Bg: bg}.Bold()
		} else if t.Stage != stageQueued {
			stageSt = gfx.Style{Fg: ctx.Color(tok.Primary), Bg: bg}.Bold()
		}
		buf.WriteString(r.X+23, ry, fmt.Sprintf("%-6s", t.Stage.Label()), stageSt)

		pctTxt := fmt.Sprintf(" %3.0f%%", t.Progress*100)
		barX := r.X + 30
		barW := max(6, r.X+r.W-barX-len(pctTxt)-2)
		if barX+barW+len(pctTxt) < r.X+r.W {
			drawGradientBar(ctx, buf, barX, ry, barW, t.Progress)
			buf.WriteString(barX+barW, ry, pctTxt, gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bg})
		}
	}
	if r.H >= len(m.tasks)+5 {
		var cDone, cBuild, cVerify, cFetch, cQueue int
		for _, t := range m.tasks {
			switch t.Stage {
			case stageDone:
				cDone++
			case stageCompile:
				cBuild++
			case stageVerify:
				cVerify++
			case stageFetch:
				cFetch++
			default:
				cQueue++
			}
		}
		sepY := r.Y + r.H - 3
		buf.FillRect(r.X+1, sepY, r.W-2, 1, '─', gfx.Style{Fg: ctx.Color(tok.Border), Bg: bg})
		summary := fmt.Sprintf("✓ %d done · %d build · %d verify · %d fetch · %d queued · 0 err",
			cDone, cBuild, cVerify, cFetch, cQueue)
		buf.WriteString(r.X+2, sepY+1, widget.TruncateToWidth(summary, max(1, r.W-4)), gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg})
	}
}

func (m *PackagerModel) renderRightPane(ctx pulse.FrameContext, buf *gfx.Buffer, r layout.Rect) {
	parts := layout.SplitCol(r, 0,
		layout.Fixed(7).WithMin(5),
		layout.Flex(1).WithMin(5),
	)
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)

	// Throughput sparkline box.
	sr := parts[0]
	buf.DrawBox(sr.X, sr.Y, sr.W, sr.H, gfx.BorderRounded, gfx.Style{Fg: ctx.Color(tok.Border), Bg: bg})
	buf.WriteString(sr.X+2, sr.Y, " Throughput (MB/s · Braille) ", gfx.Style{Fg: ctx.Color(tok.Accent), Bg: bg}.Bold())
	if sr.W > 2 && sr.H > 2 {
		spBuf := gfx.NewBuffer(sr.W-2, sr.H-2)
		m.speed.Render(ctx, spBuf)
		blitBuf(buf, spBuf, sr.X+1, sr.Y+1)
	}

	// Build event log box.
	lr := parts[1]
	buf.DrawBox(lr.X, lr.Y, lr.W, lr.H, gfx.BorderRounded, gfx.Style{Fg: ctx.Color(tok.Border), Bg: bg})
	buf.WriteString(lr.X+2, lr.Y, " Build Log ", gfx.Style{Fg: ctx.Color(tok.Secondary), Bg: bg}.Bold())
	maxLines := max(1, lr.H-2)
	start := max(0, len(m.logs)-maxLines)
	for i := 0; start+i < len(m.logs) && i < maxLines; i++ {
		line := widget.TruncateToWidth(m.logs[start+i], max(1, lr.W-4))
		st := gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: bg}
		if strings.Contains(line, "  OK ") || strings.Contains(line, "  DONE ") {
			st = gfx.Style{Fg: ctx.Color(tok.Success), Bg: bg}
		} else if strings.Contains(line, "  BUILD ") {
			st = gfx.Style{Fg: ctx.Color(tok.Primary), Bg: bg}
		}
		buf.WriteString(lr.X+2, lr.Y+1+i, line, st)
	}
}

func (m *PackagerModel) renderFooter(ctx pulse.FrameContext, buf *gfx.Buffer, y int) {
	tok := ctx.Theme.Tokens
	barBg := ctx.Color(tok.BgSurface)
	barSt := gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: barBg}
	buf.FillRect(0, y, ctx.Width, 1, ' ', barSt)

	keyInk := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, tok.Primary))
	keySt := gfx.Style{Fg: keyInk, Bg: ctx.Color(tok.Primary)}.Bold()
	hints := []struct{ k, label string }{
		{"space", "Pause"},
		{"r", "Replay"},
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
	right := fmt.Sprintf("%dx%d · %s · 0 B/op ", ctx.Width, ctx.Height, m.ThemeName)
	rx := ctx.Width - gfx.StringWidth(right)
	if rx > cx {
		buf.WriteString(rx, y, right, gfx.Style{Fg: ctx.Color(tok.Accent), Bg: barBg}.Bold())
	}
}

func drawGradientBar(ctx pulse.FrameContext, buf *gfx.Buffer, x, y, w int, frac float64) {
	if w <= 0 {
		return
	}
	frac = max(0, min(1, frac))
	tok := ctx.Theme.Tokens
	bg := ctx.Color(tok.BgBase)
	emptySt := gfx.Style{Fg: ctx.Color(tok.BgSurface), Bg: bg}
	filled := int(math.Round(frac * float64(w)))
	from := ctx.Color(tok.Primary)
	to := ctx.Color(tok.Accent)
	if frac >= 1.0 {
		from = ctx.Color(tok.Success)
		to = ctx.Color(tok.Accent)
	}
	for i := 0; i < w; i++ {
		if i < filled {
			t := float64(i) / float64(max(1, w-1))
			col := gfx.LerpLAB(from, to, t)
			buf.Set(x+i, y, '━', gfx.Style{Fg: col, Bg: bg})
		} else {
			buf.Set(x+i, y, '─', emptySt)
		}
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

func main() {
	prog := pulse.NewProgram(NewPackagerModel(), pulse.WithTheme(theme.Midnight()))
	if err := prog.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
