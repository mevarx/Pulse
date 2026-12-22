// Package main runs the Pulse DOOM Fire showcase: an interactive PS1-style
// fire simulation rendered with 2W×3H Unicode 13 sextants, 2W×4H dual-color
// Braille HD, or 4×8 shape-matching ASCII, complete with perceptual CIELAB
// heat palettes, wind control, and a toggleable Liquid Glass HUD overlay.
//
// Inspired by Bubble Tea's doom-fire example, elevated with sub-cell
// resolution, zero-global deterministic simulation, and zero-idle-tick pausing.
package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"strings"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

// FireMode selects the sub-cell rendering mode for the fire buffer.
type FireMode int

const (
	FireModeSextant FireMode = iota
	FireModeBrailleHD
	FireModeShapeASCII
	fireModeCount
)

func (m FireMode) String() string {
	switch m {
	case FireModeSextant:
		return "2W×3H Sextant"
	case FireModeBrailleHD:
		return "2W×4H Braille HD"
	case FireModeShapeASCII:
		return "4×8 Shape ASCII"
	default:
		return "2W×3H Sextant"
	}
}

// FirePalette selects a perceptual 37-step CIELAB fire ramp.
type FirePalette int

const (
	PaletteClassic FirePalette = iota
	PalettePlasma
	PaletteEmerald
	firePaletteCount
)

func (p FirePalette) Name() string {
	switch p {
	case PaletteClassic:
		return "inferno"
	case PalettePlasma:
		return "plasma"
	case PaletteEmerald:
		return "emerald"
	default:
		return "inferno"
	}
}

const fireLevels = 37

func buildFirePalette(p FirePalette) [fireLevels]gfx.Color {
	var stops []gfx.Color
	switch p {
	case PalettePlasma:
		stops = []gfx.Color{
			gfx.RGB(8, 8, 16),
			gfx.RGB(36, 12, 74),
			gfx.RGB(108, 28, 152),
			gfx.RGB(214, 58, 168),
			gfx.RGB(112, 198, 255),
			gfx.RGB(246, 252, 255),
		}
	case PaletteEmerald:
		stops = []gfx.Color{
			gfx.RGB(6, 10, 12),
			gfx.RGB(12, 52, 34),
			gfx.RGB(20, 118, 66),
			gfx.RGB(62, 206, 114),
			gfx.RGB(186, 250, 154),
			gfx.RGB(248, 255, 246),
		}
	default:
		stops = []gfx.Color{
			gfx.RGB(10, 7, 10),
			gfx.RGB(58, 14, 10),
			gfx.RGB(142, 28, 12),
			gfx.RGB(214, 78, 16),
			gfx.RGB(244, 158, 32),
			gfx.RGB(252, 224, 96),
			gfx.RGB(255, 252, 240),
		}
	}

	var out [fireLevels]gfx.Color
	segs := len(stops) - 1
	for i := 0; i < fireLevels; i++ {
		pos := float64(i) * float64(segs) / float64(fireLevels-1)
		seg := int(pos)
		if seg >= segs {
			out[i] = stops[segs]
		} else {
			out[i] = gfx.LerpLAB(stops[seg], stops[seg+1], pos-float64(seg))
		}
	}
	return out
}

// xorshift64 provides fast, deterministic, allocation-free randomness without
// touching package-level global state.
type xorshift64 struct {
	state uint64
}

func (r *xorshift64) next() uint64 {
	x := r.state
	if x == 0 {
		x = 0x9e3779b97f4a7c15
	}
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *xorshift64) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.next() % uint64(n))
}

// DoomFireModel implements pulse.Model for the interactive DOOM Fire showcase.
type DoomFireModel struct {
	Mode      FireMode
	Palette   FirePalette
	Wind      int // -3 .. +3
	Cooling   int // 1 (tall raging flames) .. 5 (short embers)
	ShowHUD   bool
	Paused    bool
	Material  gfx.Material
	Frame     uint64
	ThemeName string

	themes   *theme.Registry
	themeIdx int
	rng      xorshift64

	fireW   int
	fireH   int
	heat    []uint8
	img     *image.RGBA
	palLUT  [fireLevels]gfx.Color
	spark   *widget.Sparkline
	matList []gfx.Material
	matIdx  int
}

// NewDoomFireModel constructs a ready-to-run DoomFireModel seeded for crisp
// flames immediately after warmup.
func NewDoomFireModel() *DoomFireModel {
	reg := theme.NewRegistry()
	spark := widget.NewSparkline()
	spark.MaxSamples = 48
	spark.UseBraille = true
	spark.Fill = true
	spark.Gradient = true

	m := &DoomFireModel{
		Mode:      FireModeSextant,
		Palette:   PaletteClassic,
		Wind:      0,
		Cooling:   2,
		ShowHUD:   true,
		Material:  gfx.MaterialGlass,
		ThemeName: "midnight",
		themes:    reg,
		rng:       xorshift64{state: 0xD00DF12ECAFEBABE},
		palLUT:    buildFirePalette(PaletteClassic),
		spark:     spark,
		matList:   []gfx.Material{gfx.MaterialGlass, gfx.MaterialBlurred, gfx.MaterialClear, gfx.MaterialSolid},
	}
	// Pre-populate a 120×32 viewport (footer=2 rows) and warm up so the very
	// first rendered frame shows dramatic full-height tongues of flame.
	m.ensureBuffer(120, 30)
	for i := 0; i < 110; i++ {
		m.step()
	}
	return m
}

func (m *DoomFireModel) Init() pulse.Cmd { return nil }

func (m *DoomFireModel) ensureBuffer(cellW, cellH int) {
	if cellW < 10 {
		cellW = 10
	}
	if cellH < 6 {
		cellH = 6
	}
	// Fixed simulation width/height per mode keeps flames lush and aspect-true.
	fw, fh := cellW*2, cellH*3
	if m.Mode == FireModeBrailleHD {
		fw, fh = cellW*2, cellH*4
	} else if m.Mode == FireModeShapeASCII {
		fw, fh = cellW*2, cellH*3
	}
	if fw == m.fireW && fh == m.fireH && len(m.heat) == fw*fh && m.img != nil {
		return
	}
	m.fireW, m.fireH = fw, fh
	m.heat = make([]uint8, fw*fh)
	m.img = image.NewRGBA(image.Rect(0, 0, fw, fh))
	m.igniteFloor()
	// Warm up freshly resized grid so resize never flashes black.
	for i := 0; i < fh+12; i++ {
		m.step()
	}
}

func (m *DoomFireModel) igniteFloor() {
	if m.fireW <= 0 || m.fireH <= 0 || len(m.heat) != m.fireW*m.fireH {
		return
	}
	base := (m.fireH - 1) * m.fireW
	base2 := max(0, (m.fireH-2)*m.fireW)
	for x := 0; x < m.fireW; x++ {
		m.heat[base+x] = fireLevels - 1
		if m.fireH >= 2 {
			// Subtle undulating ember bed on second-to-last row.
			v := uint8(fireLevels - 1 - m.rng.intn(3))
			m.heat[base2+x] = v
		}
	}
}

func (m *DoomFireModel) step() {
	w, h := m.fireW, m.fireH
	if w <= 0 || h <= 2 {
		return
	}
	m.igniteFloor()
	coolRange := m.Cooling + 1
	if coolRange < 2 {
		coolRange = 2
	}
	var sumHeat float64
	for y := 1; y < h; y++ {
		srcRow := y * w
		for x := 0; x < w; x++ {
			pixel := m.heat[srcRow+x]
			if pixel == 0 {
				m.heat[(y-1)*w+x] = 0
				continue
			}
			// Occasional flare creates organic licking tongues of flame.
			decay := m.rng.intn(coolRange)
			if m.rng.intn(18) == 0 && pixel > 6 {
				decay = 0
			}
			drift := m.rng.intn(3) - 1 + m.Wind
			dstX := x + drift
			if dstX < 0 {
				dstX = 0
			} else if dstX >= w {
				dstX = w - 1
			}
			// Higher pixels occasionally leap 2 rows for dynamic wispy tips.
			dstY := y - 1
			if y > 4 && m.rng.intn(11) == 0 && pixel < 24 {
				dstY = y - 2
			}
			var next uint8
			if int(pixel) > decay {
				next = uint8(int(pixel) - decay)
			}
			m.heat[dstY*w+dstX] = next
			sumHeat += float64(next)
		}
	}
	// Inject subtle hot spark embers rising near the center.
	if m.rng.intn(3) == 0 {
		sx := w/4 + m.rng.intn(max(1, w/2))
		sy := h - 3 - m.rng.intn(max(1, h/3))
		if sy >= 0 && sy < h && sx >= 0 && sx < w {
			m.heat[sy*w+sx] = uint8(min(fireLevels-1, 28+m.rng.intn(9)))
		}
	}
	m.Frame++
	avg := sumHeat / float64(w*h*(fireLevels-1))
	m.spark.Push(avg * 100.0)
}

func (m *DoomFireModel) syncRGBA() {
	w, h := m.fireW, m.fireH
	pix := m.img.Pix
	stride := m.img.Stride
	for y := 0; y < h; y++ {
		off := y * stride
		row := y * w
		for x := 0; x < w; x++ {
			c := m.palLUT[m.heat[row+x]]
			p := off + x*4
			pix[p+0] = c.R
			pix[p+1] = c.G
			pix[p+2] = c.B
			pix[p+3] = 255
		}
	}
}

func (m *DoomFireModel) cycleTheme() pulse.Cmd {
	list := m.themes.List()
	if len(list) == 0 {
		return nil
	}
	m.themeIdx = (m.themeIdx + 1) % len(list)
	next := list[m.themeIdx]
	m.ThemeName = next.Name
	return func() pulse.Msg { return pulse.ThemeChangedMsg{Theme: next} }
}

func (m *DoomFireModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.TickMsg:
		if !m.Paused && ctx.Animated() {
			m.ensureBuffer(ctx.Width, max(6, ctx.Height-1))
			m.step()
		}
	case pulse.KeyMsg:
		switch ev.String() {
		case "ctrl+c", "q":
			return m, pulse.Quit()
		case "space":
			m.Paused = !m.Paused
		case "v":
			m.Mode = (m.Mode + 1) % fireModeCount
			m.ensureBuffer(ctx.Width, max(6, ctx.Height-1))
		case "p":
			m.Palette = (m.Palette + 1) % firePaletteCount
			m.palLUT = buildFirePalette(m.Palette)
		case "left", "h":
			if m.Wind > -3 {
				m.Wind--
			}
		case "right", "l":
			if m.Wind < 3 {
				m.Wind++
			}
		case "up", "k":
			if m.Cooling > 1 {
				m.Cooling--
			}
		case "down", "j":
			if m.Cooling < 5 {
				m.Cooling++
			}
		case "i":
			m.ShowHUD = !m.ShowHUD
		case "g":
			m.matIdx = (m.matIdx + 1) % len(m.matList)
			m.Material = m.matList[m.matIdx]
		case "t":
			return m, m.cycleTheme()
		case "r":
			m.heat = nil
			m.ensureBuffer(ctx.Width, max(6, ctx.Height-1))
		}
	}
	return m, nil
}

func (m *DoomFireModel) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	tok := ctx.Theme.Tokens
	bgCol := ctx.Color(tok.BgBase)
	buf.Clear(gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: bgCol})

	fireH := max(1, ctx.Height-1)
	m.ensureBuffer(ctx.Width, fireH)
	m.syncRGBA()

	switch m.Mode {
	case FireModeBrailleHD:
		gfx.RenderImageBrailleDual(buf, 0, 0, ctx.Width, fireH, m.img, gfx.ImageOpts{
			Dither: gfx.DitherNone,
		})
	case FireModeShapeASCII:
		opts := gfx.DefaultShapeASCIIOpts()
		opts.Charset = gfx.ShapeCharsetPro
		opts.ColorMode = gfx.ShapeTrueColor
		opts.BgColor = m.palLUT[0]
		opts.AutoLevels = false
		opts.Gamma = 0.92
		opts.BlackPoint = 0.04
		opts.WhitePoint = 0.96
		opts.Frame = m.Frame
		gfx.RenderImageShapeASCII(buf, 0, 0, ctx.Width, fireH, m.img, opts)
	default:
		gfx.RenderImageSextant(buf, 0, 0, ctx.Width, fireH, m.img, gfx.ImageOpts{
			Dither: gfx.DitherNone,
		})
	}

	// Render subtle glowing title in top-left corner if HUD is hidden.
	var layers []gfx.Layer
	if m.ShowHUD && ctx.Width >= 40 && fireH >= 11 {
		hudW := 36
		hudH := 10
		hudX := 2
		hudY := 1
		hud := gfx.NewBuffer(hudW, hudH)
		accent := m.palLUT[fireLevels-10]
		if ctx.Caps.NoColor {
			accent = gfx.NoColor()
		}
		var glass *gfx.GlassOpts
		if m.Material != gfx.MaterialSolid && !ctx.Caps.NoColor {
			goOpts := gfx.DefaultGlassOpts(m.Material, gfx.RGB(18, 14, 22), accent, true)
			goOpts.Border = gfx.BorderRounded
			goOpts.Shadow = true
			glass = &goOpts
		} else {
			hud.Clear(gfx.Style{Fg: ctx.Color(tok.FgBase), Bg: ctx.Color(tok.BgElevated)})
			hud.DrawBox(0, 0, hudW, hudH, gfx.BorderRounded, gfx.Style{Fg: accent, Bg: ctx.Color(tok.BgElevated)})
		}

		// Transparent fg text cells let frosted fire glow right through the glass.
		labelSt := gfx.Style{Fg: gfx.RGB(246, 236, 226)}.Bold()
		dimSt := gfx.Style{Fg: gfx.RGB(190, 178, 176)}
		valSt := gfx.Style{Fg: m.palLUT[fireLevels-5]}.Bold()
		if ctx.Caps.NoColor {
			labelSt = gfx.Style{}.Bold()
			dimSt = gfx.Style{}
			valSt = gfx.Style{}.Bold()
		}
		hud.WriteString(2, 0, " DOOM FIRE · PULSE ", labelSt)
		hud.WriteString(2, 1, "MODE    ", dimSt)
		hud.WriteString(10, 1, m.Mode.String(), valSt)
		hud.WriteString(2, 2, "PALETTE ", dimSt)
		hud.WriteString(10, 2, m.Palette.Name(), valSt)
		hud.WriteString(2, 3, "WIND    ", dimSt)
		hud.WriteString(10, 3, formatWind(m.Wind), valSt)
		hud.WriteString(2, 4, "HEAT    ", dimSt)
		hud.WriteString(10, 4, fmt.Sprintf("level %d/5", 6-m.Cooling), valSt)
		hud.WriteString(2, 5, "STATE   ", dimSt)
		state := "20 FPS · live"
		if m.Paused || !ctx.Animated() {
			state = "PAUSED · 0 ticks"
		}
		hud.WriteString(10, 5, state, valSt)

		// Mini ember heat sparkline inside the glass HUD.
		hud.WriteString(2, 7, "EMBER", dimSt)
		spBuf := gfx.NewBuffer(hudW-10, 2)
		m.spark.Render(ctx, spBuf)
		for sy := 0; sy < spBuf.Height; sy++ {
			for sx := 0; sx < spBuf.Width; sx++ {
				c := spBuf.At(sx, sy)
				if c.Rune != 0 && c.Rune != ' ' {
					hud.Set(8+sx, 7+sy, c.Rune, gfx.Style{Fg: m.palLUT[fireLevels-7]})
				}
			}
		}

		layers = append(layers, gfx.Layer{
			Buf:   hud,
			X:     hudX,
			Y:     hudY,
			Z:     10,
			Glass: glass,
		})
	}

	// Render crisp bottom keycap bar.
	m.renderFooter(ctx, buf, ctx.Height-1)

	return pulse.View{
		Root:           buf,
		Layers:         layers,
		AltScreen:      true,
		BracketedPaste: false,
		Background:     tok.BgBase,
		LiveClock:      !m.Paused && ctx.Animated(),
	}
}

func (m *DoomFireModel) renderFooter(ctx pulse.FrameContext, buf *gfx.Buffer, y int) {
	tok := ctx.Theme.Tokens
	barBg := ctx.Color(tok.BgSurface)
	barSt := gfx.Style{Fg: ctx.Color(tok.FgMuted), Bg: barBg}
	buf.FillRect(0, y, ctx.Width, 1, ' ', barSt)

	keyInk := ctx.Color(theme.BadgeInk(theme.Color{R: 12, G: 14, B: 20, Set: true}, theme.Color{R: 245, G: 247, B: 250, Set: true}, tok.Primary))
	keySt := gfx.Style{Fg: keyInk, Bg: ctx.Color(tok.Primary)}.Bold()
	hints := []struct{ k, label string }{
		{"v", "Mode"},
		{"p", "Palette"},
		{"←→", "Wind"},
		{"↑↓", "Heat"},
		{"i", "HUD"},
		{"g", "Glass"},
		{"space", "Pause"},
		{"t", "Theme"},
		{"q", "Quit"},
	}
	cx := 1
	for _, h := range hints {
		if cx+len(h.k)+len(h.label)+4 >= ctx.Width-18 {
			break
		}
		buf.WriteString(cx, y, " "+h.k+" ", keySt)
		cx += len([]rune(h.k)) + 2
		buf.WriteString(cx, y, " "+h.label+" ", barSt)
		cx += len(h.label) + 2
	}
	right := fmt.Sprintf("%dx%d · %s · %s ", ctx.Width, ctx.Height, m.Palette.Name(), strings.ToLower(m.Mode.String()))
	rx := ctx.Width - gfx.StringWidth(right)
	if rx > cx {
		buf.WriteString(rx, y, right, gfx.Style{Fg: ctx.Color(tok.Accent), Bg: barBg}.Bold())
	}
}

func formatWind(w int) string {
	switch {
	case w < 0:
		return fmt.Sprintf("← left (%d)", w)
	case w > 0:
		return fmt.Sprintf("→ right (+%d)", w)
	default:
		return "↑ calm (0)"
	}
}

func main() {
	prog := pulse.NewProgram(NewDoomFireModel(), pulse.WithTheme(theme.Midnight()))
	if err := prog.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
