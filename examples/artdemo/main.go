package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
	"github.com/mevarx/Pulse/widget"
)

var artOrder = []widget.ArtKind{
	widget.ArtPlasma,
	widget.ArtSphere,
	widget.ArtContour,
	widget.ArtWave,
	widget.ArtDitherGradient,
}

var ditherOrder = []gfx.DitherMode{
	gfx.DitherBayer8,
	gfx.DitherAtkinson,
	gfx.DitherFloydSteinberg,
	gfx.DitherBayer4,
	gfx.DitherBayer2,
	gfx.DitherIGN,
	gfx.DitherNone,
}

var materialOrder = []gfx.Material{
	gfx.MaterialGlass,
	gfx.MaterialBlurred,
	gfx.MaterialClear,
	gfx.MaterialSolid,
}

var themeOrder = []string{"midnight", "oled-mono", "dawn"}

var imageModeOrder = []widget.ImageMode{
	widget.ImageHalfBlock,
	widget.ImageBraille,
	widget.ImageASCII,
}

// ArtDemoModel is an interactive TUI Art, Sub-Cell Canvas, and Dithering
// gallery showcasing Pulse's procedural art, error-diffusion/ordered dithers,
// Liquid Glass overlays, Braille sparklines, and zero-idle-tick scheduling.
type ArtDemoModel struct {
	registry    *theme.Registry
	themeIdx    int
	artIdx      int
	ditherIdx   int
	materialIdx int
	imgModeIdx  int

	paused        bool
	showInspector bool
	sampleStep    int

	banner    *widget.Banner
	art       *widget.ArtBox
	imgView   *widget.ImageView
	sparkline *widget.Sparkline
	toast     *widget.Toast
}

// NewArtDemoModel constructs a fresh ArtDemoModel with zero package-level
// mutable state.
func NewArtDemoModel() *ArtDemoModel {
	art := widget.NewArtBox(artOrder[0])
	art.Dither = ditherOrder[0]
	art.Phase = 0.65
	art.Speed = 0.14

	img := buildSyntheticRingsImage(64, 64)
	iv := widget.NewImageView(img)
	iv.Mode = imageModeOrder[0]
	iv.Dither = ditherOrder[0]
	iv.Colorize = true

	sp := widget.NewSparkline()
	sp.MaxSamples = 120
	sp.UseBraille = true
	sp.Gradient = true

	m := &ArtDemoModel{
		registry:      theme.NewRegistry(),
		showInspector: true,
		banner:        widget.NewBanner("PULSE"),
		art:           art,
		imgView:       iv,
		sparkline:     sp,
		toast:         widget.NewToast(),
	}
	// Pre-seed sparkline with a smooth multi-harmonic wave so frame 0 looks crisp.
	for i := 0; i < 96; i++ {
		m.sparkline.Push(sparkSample(i))
		m.sampleStep = i + 1
	}
	return m
}

func sparkSample(step int) float64 {
	t := float64(step) * 0.18
	return 0.5 + 0.30*math.Sin(t) + 0.14*math.Cos(t*2.3+0.7) + 0.06*math.Sin(t*4.1)
}

func buildSyntheticRingsImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx := float64(w-1) * 0.5
	cy := float64(h-1) * 0.5
	maxR := math.Hypot(cx, cy)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			r := math.Hypot(dx, dy) / maxR
			ang := math.Atan2(dy, dx)

			ring := 0.5 + 0.5*math.Cos(r*18.0-0.6)
			glow := math.Exp(-r * r * 2.4)
			swirl := 0.5 + 0.5*math.Sin(ang*2.0+r*6.0)

			rf := clamp01(0.14 + 0.58*glow + 0.28*ring*swirl)
			gf := clamp01(0.18 + 0.45*ring + 0.32*glow)
			bf := clamp01(0.32 + 0.60*(1.0-r*0.65) + 0.18*ring)

			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(rf * 255),
				G: uint8(gf * 255),
				B: uint8(bf * 255),
				A: 255,
			})
		}
	}
	return img
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (m *ArtDemoModel) Init() pulse.Cmd { return nil }

func (m *ArtDemoModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.TickMsg:
		m.toast.Tick(ctx.Now)
		if !m.paused {
			m.art.Update(ev, ctx)
			if ctx.Animated() {
				m.sparkline.Push(sparkSample(m.sampleStep))
				m.sampleStep++
			}
		}
		return m, nil

	case pulse.ThemeChangedMsg:
		m.syncThemeIndex(ev.Theme.Name)
		m.toast.Show(widget.ToastOK, "Theme: "+ev.Theme.Label, ctx.Now, 2500*time.Millisecond)
		return m, nil

	case pulse.KeyMsg:
		m.toast.Tick(ctx.Now)
		switch ev.String() {
		case "ctrl+c", "q":
			return m, pulse.Quit()

		case "a", "tab":
			m.artIdx = (m.artIdx + 1) % len(artOrder)
			m.art.Kind = artOrder[m.artIdx]
			m.toast.Show(widget.ToastInfo, "Art: "+m.art.Kind.String(), ctx.Now, 2*time.Second)

		case "d", "ctrl+d":
			m.ditherIdx = (m.ditherIdx + 1) % len(ditherOrder)
			mode := ditherOrder[m.ditherIdx]
			m.art.Dither = mode
			m.imgView.Dither = mode
			m.toast.Show(widget.ToastInfo, "Dither: "+mode.String(), ctx.Now, 2*time.Second)

		case "i", "ctrl+i":
			m.showInspector = !m.showInspector
			state := "shown"
			if !m.showInspector {
				state = "hidden"
			}
			m.toast.Show(widget.ToastInfo, "Glass inspector "+state, ctx.Now, 2*time.Second)

		case "g", "ctrl+g":
			m.materialIdx = (m.materialIdx + 1) % len(materialOrder)
			m.toast.Show(widget.ToastInfo, "Material: "+m.material().String(), ctx.Now, 2*time.Second)

		case "m":
			m.imgModeIdx = (m.imgModeIdx + 1) % len(imageModeOrder)
			m.imgView.Mode = imageModeOrder[m.imgModeIdx]
			m.toast.Show(widget.ToastInfo, "Preview: "+m.imgView.Mode.String(), ctx.Now, 2*time.Second)

		case "b":
			m.sparkline.UseBraille = !m.sparkline.UseBraille
			mode := "braille"
			if !m.sparkline.UseBraille {
				mode = "blocks"
			}
			m.toast.Show(widget.ToastInfo, "Sparkline: "+mode, ctx.Now, 2*time.Second)

		case "space":
			m.paused = !m.paused
			m.art.Paused = m.paused
			if m.paused {
				m.toast.Show(widget.ToastWarning, "Paused (0 idle ticks)", ctx.Now, 2*time.Second)
			} else {
				m.toast.Show(widget.ToastOK, "Resumed (20 fps)", ctx.Now, 2*time.Second)
			}

		case "t", "ctrl+t":
			return m, m.cycleTheme(ctx)
		}
	}
	return m, nil
}

func (m *ArtDemoModel) View(ctx pulse.FrameContext) pulse.View {
	w := max(ctx.Width, 1)
	h := max(ctx.Height, 1)
	tok := ctx.Theme.Tokens

	root := gfx.NewBuffer(w, h)
	root.Clear(ctx.Style(tok.FgBase, tok.BgBase))

	headerH := 6
	sparkH := 2
	if h < 16 {
		headerH = 1
		sparkH = 1
	}

	rows := layout.SplitCol(layout.Rect{W: w, H: h}, 0,
		layout.Fixed(headerH),
		layout.Flex(1),
		layout.Fixed(sparkH),
		layout.Fixed(1),
	)
	headerRect := rows[0]
	artRect := rows[1]
	sparkRect := rows[2]
	footerRect := rows[3]

	// 1. Header with gradient PULSE banner + live metadata.
	m.renderHeader(ctx, root, headerRect)

	// 2. Main procedural art viewport.
	if !artRect.Empty() {
		artBuf := gfx.NewBuffer(artRect.W, artRect.H)
		m.art.Render(ctx, artBuf)
		blitBuffer(root, artBuf, artRect.X, artRect.Y)
	}

	// 3. Bottom Sparkline strip.
	if !sparkRect.Empty() {
		spBuf := gfx.NewBuffer(sparkRect.W, sparkRect.H)
		m.sparkline.Render(ctx, spBuf)
		blitBuffer(root, spBuf, sparkRect.X, sparkRect.Y)
	}

	// 4. Keybinding footer bar.
	m.renderFooter(ctx, root, footerRect)

	// 5. Floating Liquid Glass inspector overlay + toast.
	var layers []gfx.Layer
	if m.showInspector && artRect.W >= 34 && artRect.H >= 10 {
		layers = append(layers, m.inspectorLayer(ctx, w, h, artRect))
	}

	if m.toast.Active() && h >= 4 && w >= 16 {
		tw := min(w-4, gfx.StringWidth(m.toast.Text())+10)
		toastBuf := gfx.NewBuffer(tw, 1)
		m.toast.Render(ctx, toastBuf)
		layers = append(layers, gfx.Layer{
			Buf: toastBuf,
			X:   max(0, w-tw-2),
			Y:   1,
			Z:   200,
		})
	}

	return pulse.View{
		Root:           root,
		Layers:         layers,
		AltScreen:      true,
		MouseMode:      term.MouseClick,
		BracketedPaste: false,
		CursorVisible:  false,
		Background:     tok.BgBase,
		LiveClock:      !m.paused,
	}
}

func (m *ArtDemoModel) renderHeader(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgSubtle
	root.FillRect(r.X, r.Y, r.W, r.H, ' ', ctx.Style(tok.FgBase, bg))

	if r.H < 6 {
		line := fmt.Sprintf(" PULSE ART  ·  art:%s  dither:%s  mat:%s  theme:%s",
			m.art.Kind.String(), m.art.Dither.String(), m.material().String(), ctx.Theme.Name)
		root.WriteString(r.X, r.Y, widget.TruncateToWidth(line, r.W), ctx.Style(tok.Primary, bg).Bold())
		return
	}

	// Left: 5-row gradient PULSE banner.
	m.banner.Bg = bg
	bw := min(m.banner.Width(), max(0, r.W-2))
	if bw > 0 {
		bBuf := gfx.NewBuffer(bw, m.banner.Height())
		bBuf.Clear(ctx.Style(tok.FgBase, bg))
		m.banner.Render(ctx, bBuf)
		blitBuffer(root, bBuf, r.X+2, r.Y)
	}

	// Right of banner: title badge + live art/dither/theme/material metadata.
	metaX := r.X + bw + 5
	metaW := r.X + r.W - metaX - 1
	if metaW >= 24 {
		badge := " TUI ART & DITHER GALLERY "
		root.WriteString(metaX, r.Y, widget.TruncateToWidth(badge, metaW), ctx.Style(tok.OnPrimary, tok.Primary).Bold())

		clockLabel := "live 20 fps"
		if m.paused {
			clockLabel = "paused (0 idle ticks)"
		} else if !ctx.Animated() {
			clockLabel = "reduced motion (1 fps)"
		}

		keySt := ctx.Style(tok.Accent, bg).Bold()
		valSt := ctx.Style(tok.FgBase, bg)
		dimSt := ctx.Style(tok.FgSubtle, bg)

		rows := []struct{ k, v string }{
			{"Art:", fmt.Sprintf("%s  (%s)", m.art.Kind.String(), m.artCanvasSummary())},
			{"Dither:", fmt.Sprintf("%s  (%s)", m.art.Dither.String(), ditherDescription(m.art.Dither))},
			{"Theme:", fmt.Sprintf("%s (e%d)  ·  Material: %s", ctx.Theme.Name, ctx.ThemeEpoch, m.material().String())},
			{"Clock:", clockLabel},
		}
		for i, row := range rows {
			y := r.Y + 1 + i
			if y >= r.Y+r.H-1 {
				break
			}
			root.WriteString(metaX, y, row.k, keySt)
			st := valSt
			if i == 3 && m.paused {
				st = ctx.Style(tok.Warning, bg).Bold()
			} else if i == 2 {
				st = dimSt
			}
			root.WriteString(metaX+9, y, widget.TruncateToWidth(row.v, max(0, metaW-9)), st)
		}
	}

	// Bottom hairline separator.
	sepY := r.Y + r.H - 1
	sepSt := ctx.Style(tok.Separator, bg)
	for x := r.X; x < r.X+r.W; x++ {
		root.Set(x, sepY, '─', sepSt)
	}
}

func (m *ArtDemoModel) renderFooter(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgElevated
	root.FillRect(r.X, r.Y, r.W, r.H, ' ', ctx.Style(tok.FgBase, bg))

	sparkLabel := "braille"
	if !m.sparkline.UseBraille {
		sparkLabel = "blocks"
	}
	pauseLabel := "pause"
	if m.paused {
		pauseLabel = "resume"
	}

	left := fmt.Sprintf(" a art · d dither · i glass · g material · t theme · b %s · space %s · q quit",
		sparkLabel, pauseLabel)
	right := fmt.Sprintf("%dx%d · %s · %s ", ctx.Width, ctx.Height, m.art.Kind.String(), m.art.Dither.String())

	rw := gfx.StringWidth(right)
	maxLeft := max(0, r.W-rw-1)
	root.WriteString(r.X, r.Y, widget.TruncateToWidth(left, maxLeft), ctx.Style(tok.FgSubtle, bg))
	if r.W > rw {
		root.WriteString(r.X+r.W-rw, r.Y, right, ctx.Style(tok.Accent, bg).Bold())
	}
}

func (m *ArtDemoModel) inspectorLayer(ctx pulse.FrameContext, canvasW, canvasH int, artRect layout.Rect) gfx.Layer {
	modalW := min(58, max(36, artRect.W-8))
	modalH := min(13, max(10, artRect.H-4))

	modal := widget.NewModal("Liquid Glass · Dither Inspector", modalW, modalH)
	modal.Material = m.material()
	modal.DimBackdrop = true

	layer := modal.Layer(ctx, canvasW, canvasH, 50, func(ctx pulse.FrameContext, inner gfx.SubView) {
		tok := ctx.Theme.Tokens
		var bg theme.Color
		if modal.Material == gfx.MaterialSolid {
			bg = tok.BgElevated
		}
		keySt := ctx.Style(tok.Accent, bg).Bold()
		valSt := ctx.Style(tok.FgBase, bg)
		dimSt := ctx.Style(tok.FgSubtle, bg)

		// Split interior: left info column, right live dithered ImageView preview.
		innerRect := layout.Rect{W: inner.Width, H: inner.Height}
		previewW := min(22, max(12, inner.Width*42/100))
		cols := layout.SplitRow(innerRect, 2, layout.Flex(1), layout.Fixed(previewW))
		leftCol := cols[0]
		rightCol := cols[1]

		lines := []struct{ k, v string }{
			{"Art:", m.art.Kind.String()},
			{"Subcell:", m.artCanvasSummary()},
			{"Dither:", m.art.Dither.String()},
			{"Kernel:", ditherDescription(m.art.Dither)},
			{"Surface:", m.material().String()},
			{"Preview:", m.imgView.Mode.String() + " (m)"},
		}
		for i, ln := range lines {
			y := i
			if y >= leftCol.H {
				break
			}
			inner.WriteString(leftCol.X+1, y, ln.k, keySt)
			inner.WriteString(leftCol.X+10, y, widget.TruncateToWidth(ln.v, max(0, leftCol.W-10)), valSt)
		}
		if leftCol.H >= 8 {
			hint := "0 B/op · pure stdlib"
			inner.WriteString(leftCol.X+1, leftCol.H-1, widget.TruncateToWidth(hint, max(0, leftCol.W-1)), dimSt)
		}

		// Right column: live dithered synthetic rings preview via widget.ImageView.
		if rightCol.W >= 6 && rightCol.H >= 4 {
			inner.WriteString(rightCol.X, 0, widget.TruncateToWidth("Radial Rings (64×64)", rightCol.W), dimSt)
			imgH := rightCol.H - 1
			imgBuf := gfx.NewBuffer(rightCol.W, imgH)
			m.imgView.Render(ctx, imgBuf)
			for y := 0; y < imgH; y++ {
				for x := 0; x < rightCol.W; x++ {
					c := imgBuf.At(x, y)
					if c.Width == 0 {
						continue
					}
					inner.Set(rightCol.X+x, y+1, c.Rune, c.Style)
				}
			}
		}
	})

	// Center the inspector card inside the art viewport rather than over the header.
	layer.X = artRect.X + max(0, (artRect.W-layer.Buf.Width)/2)
	layer.Y = artRect.Y + max(0, (artRect.H-layer.Buf.Height)/2)
	return layer
}

func (m *ArtDemoModel) material() gfx.Material {
	if m.materialIdx < 0 || m.materialIdx >= len(materialOrder) {
		return gfx.MaterialGlass
	}
	return materialOrder[m.materialIdx]
}

func (m *ArtDemoModel) artCanvasSummary() string {
	switch m.art.Kind {
	case widget.ArtPlasma, widget.ArtSphere:
		return "W×2H HalfBlock"
	case widget.ArtContour, widget.ArtWave:
		return "2W×4H Braille"
	case widget.ArtDitherGradient:
		return "Shade Ramp"
	default:
		return "HalfBlock"
	}
}

func ditherDescription(mode gfx.DitherMode) string {
	switch mode {
	case gfx.DitherBayer8:
		return "8×8 ordered"
	case gfx.DitherBayer4:
		return "4×4 ordered"
	case gfx.DitherBayer2:
		return "2×2 ordered"
	case gfx.DitherIGN:
		return "interleaved noise"
	case gfx.DitherFloydSteinberg:
		return "7/3/5/1 serpentine"
	case gfx.DitherAtkinson:
		return "1/8×6 retro crisp"
	case gfx.DitherNone:
		return "nearest color"
	default:
		return mode.String()
	}
}

func (m *ArtDemoModel) cycleTheme(ctx pulse.FrameContext) pulse.Cmd {
	m.syncThemeIndex(ctx.Theme.Name)
	nextIdx := (m.themeIdx + 1) % len(themeOrder)
	nextTheme, ok := m.registry.Get(themeOrder[nextIdx])
	if !ok {
		nextTheme = theme.Midnight()
	}
	m.themeIdx = nextIdx
	return func() pulse.Msg {
		return pulse.ThemeChangedMsg{Theme: nextTheme}
	}
}

func (m *ArtDemoModel) syncThemeIndex(name string) {
	for i, n := range themeOrder {
		if n == name {
			m.themeIdx = i
			return
		}
	}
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
	model := NewArtDemoModel()
	p := pulse.NewProgram(model, pulse.WithTheme(theme.Midnight()))
	if err := p.Run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "pulse artdemo error: %v\n", err)
		log.Fatal(err)
	}
}
