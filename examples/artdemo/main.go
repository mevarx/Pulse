package main

import (
	"context"
	"flag"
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
	widget.ArtDitherWave,
	widget.ArtShapeSilhouette,
	widget.ArtShapeMetaballs,
	widget.ArtTorus,
	widget.ArtSphere,
	widget.ArtFlowField,
	widget.ArtDitherCompare,
	widget.ArtContour,
	widget.ArtWave,
	widget.ArtDitherGradient,
}

var ditherOrder = []gfx.DitherMode{
	gfx.DitherBlueNoise,
	gfx.DitherJarvis,
	gfx.DitherStucki,
	gfx.DitherAtkinson,
	gfx.DitherFloydSteinberg,
	gfx.DitherBayer8,
	gfx.DitherBayer4,
	gfx.DitherBayer2,
	gfx.DitherHalftone,
	gfx.DitherLines,
	gfx.DitherCrosshatch,
	gfx.DitherIGN,
	gfx.DitherNone,
}

var renderModeOrder = []gfx.ArtRenderMode{
	gfx.ArtModeAuto,
	gfx.ArtModeBraille,
	gfx.ArtModeSextant,
	gfx.ArtModeEdgeASCII,
	gfx.ArtModeASCII,
	gfx.ArtModeHalfBlock,
	gfx.ArtModeBlocks,
}

var bannerStyleOrder = []gfx.BannerStyle{
	gfx.BannerShadow,
	gfx.BannerBlock,
	gfx.BannerHalfBlock,
	gfx.BannerASCII,
}

var materialOrder = []gfx.Material{
	gfx.MaterialGlass,
	gfx.MaterialBlurred,
	gfx.MaterialClear,
	gfx.MaterialSolid,
}

var themeOrder = []string{"midnight", "oled-mono", "dawn"}

var imageModeOrder = []widget.ImageMode{
	widget.ImageBrailleDual,
	widget.ImageSextant,
	widget.ImageHalfBlock,
	widget.ImageShapeASCII,
	widget.ImageEdgeASCII,
	widget.ImageASCII,
	widget.ImageBraille,
	widget.ImageQuad,
}

var shapeColorOrder = []gfx.ShapeColorMode{
	gfx.ShapeMono,
	gfx.ShapeTrueColor,
	gfx.ShapeDualColor,
}

var shapeCharsetOrder = []struct {
	name  string
	chars string
}{
	{"pro", gfx.ShapeCharsetPro},
	{"editorial", gfx.ShapeCharsetEditorial},
	{"clean", gfx.ShapeCharsetClean},
	{"minimal", gfx.ShapeCharsetMinimal},
	{"full", gfx.ShapeCharsetFull},
}

// ArtDemoModel is an interactive TUI Art, ASCII, Sub-Cell Canvas, and Dithering
// gallery showcasing Pulse's 6D+10D shape-matching ASCII engine (including GIF
// animations and any JPEG/PNG image), blue-noise & linear-light error
// diffusion, Z-buffered 3D torus, curl vector flow field, styled 3D shadow
// banners, true blurred Liquid Glass overlays, and zero-idle-tick scheduling.
type ArtDemoModel struct {
	registry       *theme.Registry
	themeIdx       int
	artIdx         int
	ditherIdx      int
	renderModeIdx  int
	bannerStyleIdx int
	materialIdx    int
	imgModeIdx     int
	shapeColorIdx  int
	shapeCharIdx   int

	paused        bool
	showInspector bool
	linearDither  bool
	hasMedia      bool
	mediaName     string
	sampleStep    int

	banner    *widget.Banner
	art       *widget.ArtBox
	artRect   layout.Rect
	imgView   *widget.ImageView
	player    *widget.ASCIIPlayer
	sparkline *widget.Sparkline
	toast     *widget.Toast
}

// NewArtDemoModel constructs a fresh ArtDemoModel with zero package-level
// mutable state.
func NewArtDemoModel() *ArtDemoModel {
	art := widget.NewArtBox(artOrder[0])
	art.Dither = ditherOrder[0]
	art.RenderMode = renderModeOrder[0]
	art.LinearDither = true
	art.Phase = 0.65
	art.Speed = 0.12

	img := buildSyntheticRingsImage(64, 64)
	iv := widget.NewImageView(img)
	iv.Mode = imageModeOrder[0]
	iv.Dither = ditherOrder[0]
	iv.UseThemePalette = true
	iv.LinearDither = true
	iv.Colorize = true
	iv.Contrast = 1.15

	sp := widget.NewSparkline()
	sp.MaxSamples = 128
	sp.UseBraille = true
	sp.Gradient = true
	sp.Fill = true

	b := widget.NewBanner("PULSE")
	b.Style = bannerStyleOrder[0]

	pl := widget.NewASCIIPlayer()
	pl.Opts.ColorMode = shapeColorOrder[0]
	pl.Opts.Charset = shapeCharsetOrder[0].chars

	m := &ArtDemoModel{
		registry:      theme.NewRegistry(),
		showInspector: true,
		linearDither:  true,
		banner:        b,
		art:           art,
		imgView:       iv,
		player:        pl,
		sparkline:     sp,
		toast:         widget.NewToast(),
	}
	// Pre-seed sparkline with a smooth multi-harmonic wave so frame 0 looks crisp.
	for i := 0; i < 112; i++ {
		m.sparkline.Push(sparkSample(i))
		m.sampleStep = i + 1
	}
	return m
}

func sparkSample(step int) float64 {
	t := float64(step) * 0.16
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

			ring := 0.5 + 0.5*math.Cos(r*17.0-0.6)
			glow := math.Exp(-r * r * 2.1)
			swirl := 0.5 + 0.5*math.Sin(ang*2.0+r*6.5)

			rf := clamp01(0.10 + 0.62*glow + 0.28*ring*swirl)
			gf := clamp01(0.16 + 0.44*ring + 0.34*glow)
			bf := clamp01(0.28 + 0.64*(1.0-r*0.60) + 0.20*ring)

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
			if m.hasMedia {
				m.player.Update(ev, ctx)
			}
			if ctx.Animated() {
				m.sparkline.Push(sparkSample(m.sampleStep))
				m.sampleStep++
			}
		}
		return m, nil

	case pulse.MouseMsg:
		if m.art.Kind == widget.ArtDitherWave && !m.artRect.Empty() {
			if m.art.WaveState == nil {
				m.art.WaveState = gfx.NewDitherWaveState(false)
			}
			nx := float64(ev.X-m.artRect.X) / float64(max(1, m.artRect.W))
			ny := float64(ev.Y-m.artRect.Y) / float64(max(1, m.artRect.H))
			inside := nx >= 0 && nx <= 1 && ny >= 0 && ny <= 1
			m.art.WaveState.SetPointer(nx, ny, inside)
			if inside && ev.Action == term.MouseActionPress && ev.Button == term.MouseButtonLeft {
				m.art.WaveState.AddRipple(nx, ny)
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

		case "v":
			m.renderModeIdx = (m.renderModeIdx + 1) % len(renderModeOrder)
			rm := renderModeOrder[m.renderModeIdx]
			m.art.RenderMode = rm
			m.toast.Show(widget.ToastInfo, "View: "+rm.String(), ctx.Now, 2*time.Second)

		case "f":
			m.bannerStyleIdx = (m.bannerStyleIdx + 1) % len(bannerStyleOrder)
			bs := bannerStyleOrder[m.bannerStyleIdx]
			m.banner.Style = bs
			m.toast.Show(widget.ToastInfo, "Banner: "+bs.String(), ctx.Now, 2*time.Second)

		case "l":
			m.linearDither = !m.linearDither
			m.art.LinearDither = m.linearDither
			m.imgView.LinearDither = m.linearDither
			space := "sRGB"
			if m.linearDither {
				space = "linear-light"
			}
			m.toast.Show(widget.ToastInfo, "Dither space: "+space, ctx.Now, 2*time.Second)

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

		case "c":
			m.shapeColorIdx = (m.shapeColorIdx + 1) % len(shapeColorOrder)
			cm := shapeColorOrder[m.shapeColorIdx]
			m.player.Opts.ColorMode = cm
			m.toast.Show(widget.ToastInfo, "ASCII color: "+cm.String(), ctx.Now, 2*time.Second)

		case "s":
			m.shapeCharIdx = (m.shapeCharIdx + 1) % len(shapeCharsetOrder)
			cs := shapeCharsetOrder[m.shapeCharIdx]
			m.player.Opts.Charset = cs.chars
			m.toast.Show(widget.ToastInfo, "Charset: "+cs.name, ctx.Now, 2*time.Second)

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
			m.player.Paused = m.paused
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

	headerH := 7
	sparkH := 2
	if h < 18 {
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
	m.artRect = artRect
	sparkRect := rows[2]
	footerRect := rows[3]

	// 1. Header with styled 3D shadow/ASCII/block PULSE banner + badges + live dither swatch.
	m.renderHeader(ctx, root, headerRect)

	// 2. Main procedural art / shape-matched ASCII / loaded image or GIF viewport.
	if !artRect.Empty() {
		artBuf := gfx.NewBuffer(artRect.W, artRect.H)
		if m.hasMedia {
			m.player.Opts.Dither = m.art.Dither
			m.player.Render(ctx, artBuf)
		} else {
			m.art.Render(ctx, artBuf)
		}
		blitBuffer(root, artBuf, artRect.X, artRect.Y)
	}

	// 3. Bottom Sparkline strip with area fill.
	if !sparkRect.Empty() {
		spBuf := gfx.NewBuffer(sparkRect.W, sparkRect.H)
		m.sparkline.Render(ctx, spBuf)
		// Subtle live telemetry eyebrow pill in top-left of sparkline strip.
		if sparkRect.W >= 32 && sparkRect.H >= 2 {
			sparkKind := "BRAILLE"
			if !m.sparkline.UseBraille {
				sparkKind = "BLOCKS"
			}
			label := " " + sparkKind + " "
			spBuf.WriteString(0, 0, label, ctx.Style(tok.Accent, tok.BgSubtle).Bold())
		}
		blitBuffer(root, spBuf, sparkRect.X, sparkRect.Y)
	}

	// 4. Styled keycap footer bar.
	m.renderFooter(ctx, root, footerRect)

	// 5. Floating Liquid Glass inspector overlay + toast.
	var layers []gfx.Layer
	if m.showInspector && artRect.W >= 38 && artRect.H >= 11 {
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
		line := fmt.Sprintf(" PULSE ART  ·  art:%s  view:%s  dither:%s  mat:%s  theme:%s",
			m.art.Kind.String(), m.art.RenderMode.String(), m.art.Dither.String(), m.material().String(), ctx.Theme.Name)
		root.WriteString(r.X, r.Y, widget.TruncateToWidth(line, r.W), ctx.Style(tok.Primary, bg).Bold())
		return
	}

	// Left: styled PULSE banner vertically centered inside the 6 usable header rows.
	m.banner.Bg = bg
	bw := min(m.banner.Width(), max(0, r.W-2))
	bh := min(m.banner.Height(), max(1, r.H-1))
	by := r.Y + max(0, (r.H-1-bh)/2)
	if bw > 0 {
		bBuf := gfx.NewBuffer(bw, bh)
		bBuf.Clear(ctx.Style(tok.FgBase, bg))
		m.banner.Render(ctx, bBuf)
		blitBuffer(root, bBuf, r.X+2, by)
	}

	// Subtle hairline vertical divider separating brand mark from live controls telemetry.
	divX := r.X + bw + 4
	if divX < r.X+r.W-28 {
		divSt := ctx.Style(tok.Border, bg)
		for y := r.Y + 1; y < r.Y+r.H-2; y++ {
			root.Set(divX, y, '│', divSt)
		}
	}

	// Right of divider: crisp pill badge row + aligned telemetry + live dither swatch strip.
	metaX := divX + 2
	metaW := r.X + r.W - metaX - 2
	if metaW >= 26 {
		cx := metaX
		cx = drawPill(root, cx, r.Y+0, " ART & DITHER STUDIO ", tok.OnPrimary, tok.Primary, ctx)
		cx++
		if m.paused {
			cx = drawPill(root, cx, r.Y+0, " PAUSED ", tok.BgBase, tok.Warning, ctx)
		} else if !ctx.Animated() {
			cx = drawPill(root, cx, r.Y+0, " REDUCED ", tok.BgBase, tok.Warning, ctx)
		} else {
			cx = drawPill(root, cx, r.Y+0, " 20 FPS ", tok.Success, tok.BgElevated, ctx)
		}
		cx++
		if m.linearDither && cx+10 < r.X+r.W {
			cx = drawPill(root, cx, r.Y+0, " LINEAR ", tok.Accent, tok.BgElevated, ctx)
		} else if cx+8 < r.X+r.W {
			cx = drawPill(root, cx, r.Y+0, " sRGB ", tok.FgSubtle, tok.BgElevated, ctx)
		}
		cx++
		if cx+10 < r.X+r.W {
			drawPill(root, cx, r.Y+0, " 0 B/op ", tok.FgSubtle, tok.BgElevated, ctx)
		}

		keySt := ctx.Style(tok.Accent, bg).Bold()
		valSt := ctx.Style(tok.FgBase, bg)
		dimSt := ctx.Style(tok.FgSubtle, bg)

		rows := []struct{ k, v string }{
			{"SCENE", fmt.Sprintf("%s  ·  %s", m.art.Kind.String(), m.artCanvasSummary())},
			{"DITHER", fmt.Sprintf("%s  ·  %s", m.art.Dither.String(), ditherDescription(m.art.Dither))},
			{"THEME", fmt.Sprintf("%s (e%d)  ·  Material: %s  ·  Font: %s", ctx.Theme.Name, ctx.ThemeEpoch, m.material().String(), m.banner.Style.String())},
		}
		for i, row := range rows {
			y := r.Y + 2 + i
			if y >= r.Y+r.H-2 {
				break
			}
			root.WriteString(metaX, y, row.k, keySt)
			st := valSt
			if i == 2 {
				st = dimSt
			}
			root.WriteString(metaX+8, y, widget.TruncateToWidth(row.v, max(0, metaW-8)), st)
		}

		// Live animated dither kernel texture swatch bar on row r.Y+5.
		swatchY := r.Y + r.H - 2
		if swatchY >= r.Y+4 && metaW >= 24 {
			root.WriteString(metaX, swatchY, "SWATCH", dimSt)
			sx := metaX + 8
			sw := min(metaW-8, 48)
			frame := uint64(0)
			if !m.paused && ctx.Animated() {
				frame = uint64(math.Round(math.Abs(m.art.Phase) * 14.0))
			}
			if sw >= 8 && !ctx.Caps.NoColor {
				gfx.DitherGradientRectAnimated(root, sx, swatchY, sw, 1, ctx.Color(tok.BgBase), ctx.Color(tok.Primary), false, m.art.Dither, "", frame)
				half := sw / 2
				gfx.DitherGradientRectAnimated(root, sx+half, swatchY, sw-half, 1, ctx.Color(tok.Primary), ctx.Color(tok.Accent), false, m.art.Dither, "", frame)
			} else if sw >= 8 {
				gfx.DitherGradientRect(root, sx, swatchY, sw, 1, gfx.NoColor(), gfx.NoColor(), false, m.art.Dither, gfx.RampASCII)
			}
		}
	}

	// Bottom hairline separator.
	sepY := r.Y + r.H - 1
	sepSt := ctx.Style(tok.Separator, bg)
	for x := r.X; x < r.X+r.W; x++ {
		root.Set(x, sepY, '─', sepSt)
	}
}

func drawPill(dst *gfx.Buffer, x, y int, text string, fg, bg theme.Color, ctx pulse.FrameContext) int {
	if dst == nil || x >= dst.Width || y < 0 || y >= dst.Height {
		return x
	}
	avail := dst.Width - x
	if avail <= 0 {
		return x
	}
	label := widget.TruncateToWidth(text, avail)
	dst.WriteString(x, y, label, ctx.Style(fg, bg).Bold())
	return x + gfx.StringWidth(label)
}

func (m *ArtDemoModel) renderFooter(ctx pulse.FrameContext, root *gfx.Buffer, r layout.Rect) {
	if r.Empty() {
		return
	}
	tok := ctx.Theme.Tokens
	bg := tok.BgElevated
	root.FillRect(r.X, r.Y, r.W, r.H, ' ', ctx.Style(tok.FgBase, bg))

	pauseLabel := "Pause"
	if m.paused {
		pauseLabel = "Play"
	}

	right := fmt.Sprintf(" %dx%d · %s · %s ", ctx.Width, ctx.Height, m.art.Kind.String(), m.art.Dither.String())
	rw := gfx.StringWidth(right)
	maxLeftX := r.X + max(0, r.W-rw-1)

	type keycap struct {
		k, label string
	}
	caps := []keycap{
		{"a", "Art"},
		{"v", "View"},
		{"d", "Dither"},
		{"f", "Font"},
		{"l", "Lin"},
		{"m", "Img"},
		{"g", "Glass"},
		{"t", "Theme"},
		{"b", "Spark"},
		{"i", "HUD"},
		{"␣", pauseLabel},
		{"q", "Quit"},
	}

	cx := r.X + 1
	kSt := ctx.Style(tok.Accent, tok.BgSurface).Bold()
	lSt := ctx.Style(tok.FgSubtle, bg)
	for _, kc := range caps {
		need := gfx.StringWidth(kc.k) + 2 + 1 + gfx.StringWidth(kc.label) + 1
		if cx+need > maxLeftX {
			break
		}
		keyText := " " + kc.k + " "
		root.WriteString(cx, r.Y, keyText, kSt)
		cx += gfx.StringWidth(keyText)
		root.WriteString(cx, r.Y, " "+kc.label+" ", lSt)
		cx += gfx.StringWidth(kc.label) + 2
	}

	if r.W > rw {
		root.WriteString(r.X+r.W-rw, r.Y, right, ctx.Style(tok.Primary, tok.BgSurface).Bold())
	}
}

func (m *ArtDemoModel) inspectorLayer(ctx pulse.FrameContext, canvasW, canvasH int, artRect layout.Rect) gfx.Layer {
	modalW := min(62, max(38, artRect.W-6))
	modalH := min(14, max(11, artRect.H-3))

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

		// Split interior: left specs + mini dither ramp, right live quantized ImageView preview.
		innerRect := layout.Rect{W: inner.Width, H: inner.Height}
		previewW := min(24, max(14, inner.Width*42/100))
		cols := layout.SplitRow(innerRect, 2, layout.Flex(1), layout.Fixed(previewW))
		leftCol := cols[0]
		rightCol := cols[1]

		// Vertical hairline separator between info column and preview.
		sepX := rightCol.X - 1
		if sepX > leftCol.X && sepX < inner.Width {
			sepSt := ctx.Style(tok.Border, bg)
			for y := 0; y < inner.Height; y++ {
				inner.Set(sepX, y, '│', sepSt)
			}
		}

		spaceStr := "sRGB"
		if m.linearDither {
			spaceStr = "linear-light (l)"
		}
		lines := []struct{ k, v string }{
			{"SCENE", m.art.Kind.String()},
			{"MODE", m.artCanvasSummary()},
			{"DITHER", m.art.Dither.String()},
			{"KERNEL", ditherDescription(m.art.Dither)},
			{"SPACE", spaceStr},
			{"GLASS", m.material().String() + " (g)"},
			{"IMG", m.imgView.Mode.String() + " (m)"},
		}
		for i, ln := range lines {
			y := i
			if y >= leftCol.H-2 {
				break
			}
			inner.WriteString(leftCol.X+1, y, ln.k, keySt)
			inner.WriteString(leftCol.X+9, y, widget.TruncateToWidth(ln.v, max(0, leftCol.W-9)), valSt)
		}

		// Live animated dither ramp bar inside inspector showing active kernel grain.
		if leftCol.H >= 9 && leftCol.W >= 14 {
			rampY := leftCol.H - 3
			inner.WriteString(leftCol.X+1, rampY, "RAMP", dimSt)
			rw := max(4, leftCol.W-9)
			tmp := gfx.NewBuffer(rw, 1)
			frame := uint64(0)
			if !m.paused && ctx.Animated() {
				frame = uint64(math.Round(math.Abs(m.art.Phase) * 14.0))
			}
			if !ctx.Caps.NoColor {
				gfx.DitherGradientRectAnimated(tmp, 0, 0, rw, 1, ctx.Color(tok.BgBase), ctx.Color(tok.Accent), false, m.art.Dither, "", frame)
			} else {
				gfx.DitherGradientRect(tmp, 0, 0, rw, 1, gfx.NoColor(), gfx.NoColor(), false, m.art.Dither, gfx.RampASCII)
			}
			for x := 0; x < rw; x++ {
				c := tmp.At(x, 0)
				inner.Set(leftCol.X+8+x, rampY, c.Rune, c.Style)
			}
		}

		if leftCol.H >= 10 {
			hint := "3×3 blur · 0 B/op · pure stdlib"
			inner.WriteString(leftCol.X+1, leftCol.H-1, widget.TruncateToWidth(hint, max(0, leftCol.W-1)), dimSt)
		}

		// Right column: live theme-quantized / Edge-ASCII radial rings preview.
		if rightCol.W >= 6 && rightCol.H >= 4 {
			title := fmt.Sprintf("Rings · %s", m.imgView.Mode.String())
			inner.WriteString(rightCol.X, 0, widget.TruncateToWidth(title, rightCol.W), dimSt)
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
	if m.hasMedia {
		if m.player.IsAnimated() {
			return fmt.Sprintf("4×8 Shape ASCII · %d frames", m.player.FrameCount())
		}
		return "4×8 Shape ASCII · " + m.mediaName
	}
	rm := m.art.RenderMode
	if rm != gfx.ArtModeAuto {
		return rm.String()
	}
	switch m.art.Kind {
	case widget.ArtPlasma:
		return "2W×3H Sextant"
	case widget.ArtDitherWave:
		return "Perlin FBM · 2W×4H"
	case widget.ArtSphere, widget.ArtTorus:
		return "2W×4H Braille HD"
	case widget.ArtShapeMetaballs, widget.ArtShapeSilhouette:
		return "4×8 Shape ASCII"
	case widget.ArtFlowField:
		return "Directional ASCII"
	case widget.ArtDitherCompare:
		return "2W×4H Animated Braille"
	case widget.ArtContour, widget.ArtWave:
		return "2W×4H Braille"
	case widget.ArtDitherGradient:
		return "Animated Dither Ramp"
	default:
		return "2W×3H Sextant"
	}
}

func ditherDescription(mode gfx.DitherMode) string {
	switch mode {
	case gfx.DitherBlueNoise:
		return "16×16 void-cluster"
	case gfx.DitherJarvis:
		return "12-tap JJN ÷48"
	case gfx.DitherStucki:
		return "12-tap Stucki ÷42"
	case gfx.DitherBayer8:
		return "8×8 ordered"
	case gfx.DitherBayer4:
		return "4×4 ordered"
	case gfx.DitherBayer2:
		return "2×2 ordered"
	case gfx.DitherHalftone:
		return "45° halftone dots"
	case gfx.DitherLines:
		return "scanline screen"
	case gfx.DitherCrosshatch:
		return "diagonal hatch"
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
	imgPath := flag.String("image", "", "path to a JPEG, PNG, or animated GIF to render with 6D+10D shape-matching ASCII")
	colorFlag := flag.String("color", "mono", "shape-ASCII color mode: mono, truecolor, or dualcolor")
	charsetFlag := flag.String("charset", "full", "shape-ASCII charset: full, editorial, clean, or minimal")
	fitFlag := flag.String("fit", "cover", "image fit mode: cover, contain, or stretch")
	autoLevels := flag.Bool("auto-levels", false, "stretch image luminance automatically via percentiles")
	flag.Parse()

	model := NewArtDemoModel()
	if *imgPath != "" {
		if err := model.player.LoadFile(*imgPath); err != nil {
			fmt.Fprintf(os.Stderr, "pulse artdemo: failed to load %s: %v\n", *imgPath, err)
			os.Exit(1)
		}
		model.hasMedia = true
		model.mediaName = *imgPath
		model.showInspector = false
		switch *colorFlag {
		case "truecolor":
			model.player.Opts.ColorMode = gfx.ShapeTrueColor
			model.shapeColorIdx = 1
		case "dualcolor":
			model.player.Opts.ColorMode = gfx.ShapeDualColor
			model.shapeColorIdx = 2
		default:
			model.player.Opts.ColorMode = gfx.ShapeMono
			model.shapeColorIdx = 0
		}
		for i, cs := range shapeCharsetOrder {
			if cs.name == *charsetFlag {
				model.player.Opts.Charset = cs.chars
				model.shapeCharIdx = i
				break
			}
		}
		switch *fitFlag {
		case "contain":
			model.player.Opts.FitMode = gfx.ShapeFitContain
		case "stretch":
			model.player.Opts.FitMode = gfx.ShapeFitStretch
		default:
			model.player.Opts.FitMode = gfx.ShapeFitCover
		}
		model.player.Opts.AutoLevels = *autoLevels
		if !model.player.IsAnimated() {
			model.paused = true
			model.art.Paused = true
		}
	}

	p := pulse.NewProgram(model, pulse.WithTheme(theme.Midnight()))
	if err := p.Run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "pulse artdemo error: %v\n", err)
		log.Fatal(err)
	}
}
