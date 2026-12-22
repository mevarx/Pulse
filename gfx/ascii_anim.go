package gfx

import (
	"image"
	"image/draw"
	"image/gif"
	"io"
	"math"
	"os"
	"time"
)

// ASCIIFrame holds one composited frame of an ASCII animation together with its
// display duration.
type ASCIIFrame struct {
	Image    image.Image
	Duration time.Duration
}

// ASCIIAnimation holds a sequence of composited frames with total loop duration
// and deterministic timestamp lookup. Supports animated GIF decoding using only
// the Go standard library (image/gif + image/draw).
type ASCIIAnimation struct {
	Frames []ASCIIFrame
	Width  int
	Height int
	Total  time.Duration
}

// DecodeGIFAnimation reads an animated (or single-frame) GIF from r and
// composites every frame honoring exact GIF disposal methods
// (DisposalNone, DisposalBackground, DisposalPrevious).
func DecodeGIFAnimation(r io.Reader) (*ASCIIAnimation, error) {
	g, err := gif.DecodeAll(r)
	if err != nil {
		return nil, err
	}
	return AnimationFromGIF(g), nil
}

// LoadGIFAnimation opens path and decodes it via DecodeGIFAnimation.
func LoadGIFAnimation(path string) (*ASCIIAnimation, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return DecodeGIFAnimation(f)
}

// AnimationFromGIF converts a decoded *gif.GIF into a composited ASCIIAnimation.
func AnimationFromGIF(g *gif.GIF) *ASCIIAnimation {
	if g == nil || len(g.Image) == 0 {
		return &ASCIIAnimation{}
	}
	w := g.Config.Width
	h := g.Config.Height
	if w <= 0 || h <= 0 {
		b := g.Image[0].Bounds()
		w, h = b.Dx(), b.Dy()
	}

	bounds := image.Rect(0, 0, w, h)
	canvas := image.NewRGBA(bounds)
	var prevBackup *image.RGBA

	frames := make([]ASCIIFrame, 0, len(g.Image))
	var total time.Duration

	for i, src := range g.Image {
		var disposal byte = gif.DisposalNone
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			prevBackup = cloneRGBA(canvas)
		}

		draw.Draw(canvas, src.Bounds(), src, src.Bounds().Min, draw.Over)
		snap := cloneRGBA(canvas)

		delayCS := 10 // default 100ms when GIF delay is 0
		if i < len(g.Delay) && g.Delay[i] > 0 {
			delayCS = g.Delay[i]
		}
		dur := time.Duration(delayCS) * 10 * time.Millisecond
		frames = append(frames, ASCIIFrame{
			Image:    snap,
			Duration: dur,
		})
		total += dur

		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, src.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if prevBackup != nil {
				copy(canvas.Pix, prevBackup.Pix)
			}
		}
	}

	return &ASCIIAnimation{
		Frames: frames,
		Width:  w,
		Height: h,
		Total:  total,
	}
}

// FrameIndexAt returns the active frame index at elapsed time t (looping cleanly
// when loop is true, clamping to the last frame when loop is false).
func (a *ASCIIAnimation) FrameIndexAt(t time.Duration, loop bool) int {
	if a == nil || len(a.Frames) == 0 {
		return 0
	}
	if len(a.Frames) == 1 || a.Total <= 0 {
		return 0
	}
	if t <= 0 {
		return 0
	}
	if !loop && t >= a.Total {
		return len(a.Frames) - 1
	}
	pos := t % a.Total
	var acc time.Duration
	for i, f := range a.Frames {
		acc += f.Duration
		if pos < acc {
			return i
		}
	}
	return len(a.Frames) - 1
}

// FrameAt returns the active frame at elapsed time t.
func (a *ASCIIAnimation) FrameAt(t time.Duration, loop bool) ASCIIFrame {
	if a == nil || len(a.Frames) == 0 {
		return ASCIIFrame{}
	}
	return a.Frames[a.FrameIndexAt(t, loop)]
}

// RenderFrameAt renders the animation frame at elapsed time t into (x, y, w, h)
// of dst using the 6D+10D shape-matching ASCII engine.
func (a *ASCIIAnimation) RenderFrameAt(dst *Buffer, x, y, w, h int, t time.Duration, loop bool, opts ShapeASCIIOpts) {
	if a == nil || len(a.Frames) == 0 {
		return
	}
	fr := a.FrameAt(t, loop)
	if fr.Image == nil {
		return
	}
	RenderImageShapeASCII(dst, x, y, w, h, fr.Image, opts)
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	cp := image.NewRGBA(src.Rect)
	copy(cp.Pix, src.Pix)
	return cp
}

// DrawMetaballsShapeASCII renders animated high-contrast glossy liquid
// metaballs through the 6D+10D shape-matching ASCII engine — showcasing razor
// crisp silhouettes, internal specular shading, and organic motion.
func DrawMetaballsShapeASCII(dst *Buffer, x, y, w, h int, phase float64, opts ShapeASCIIOpts) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	const subX = 2
	const subY = 4
	pw, ph := w*subX, h*subY
	grid := NewPixelGrid(pw, ph)

	type ball struct {
		cx, cy, r float64
	}
	balls := [5]ball{
		{0.50 + 0.24*math.Cos(phase*0.85), 0.50 + 0.20*math.Sin(phase*1.12), 0.19},
		{0.50 + 0.28*math.Sin(phase*0.64+1.3), 0.50 + 0.22*math.Cos(phase*0.92+0.5), 0.16},
		{0.50 + 0.22*math.Cos(phase*1.08+2.6), 0.50 + 0.26*math.Sin(phase*0.74+2.1), 0.15},
		{0.50 + 0.30*math.Sin(phase*0.52+3.9), 0.50 + 0.18*math.Sin(phase*1.28+0.4), 0.13},
		{0.50 + 0.18*math.Cos(phase*0.77+4.8), 0.50 + 0.24*math.Cos(phase*0.82+3.2), 0.14},
	}

	aspect := float64(pw) / float64(ph)
	invW := 1.0 / float64(max(1, pw-1))
	invH := 1.0 / float64(max(1, ph-1))

	// Directional key light for sculpted monochrome/color sheen.
	lx, ly, lz := -0.45, -0.58, 0.68

	for py := 0; py < ph; py++ {
		ny := float64(py) * invH
		rowOff := py * pw
		for px := 0; px < pw; px++ {
			nx := float64(px) * invW

			var field, gx, gy float64
			for i := range balls {
				dx := (nx - balls[i].cx) * aspect
				dy := ny - balls[i].cy
				d2 := dx*dx + dy*dy + 0.0025
				r2 := balls[i].r * balls[i].r
				contrib := r2 / d2
				field += contrib
				gx += -2.0 * contrib * dx / d2
				gy += -2.0 * contrib * dy / d2
			}

			// Crisp thresholded metaball surface with sculpted Lambertian + rim light.
			edge := field - 1.15
			if edge <= -0.14 {
				grid.Pixels[rowOff+px] = RGB(0, 0, 0)
				continue
			}
			mask := clamp01((edge + 0.14) / 0.30)
			// Pseudo-normal from scalar field gradient.
			nLen := math.Sqrt(gx*gx + gy*gy + 16.0)
			snx, sny, snz := -gx/nLen, -gy/nLen, 4.0/nLen
			ndotl := max(0.0, snx*lx+sny*ly+snz*lz)
			rim := math.Pow(1.0-clamp01(snz), 2.4) * 0.42
			spec := math.Pow(max(0.0, snz*0.72-snx*0.38-sny*0.56), 14.0) * 0.55
			shade := clamp01((0.18 + 0.72*ndotl + rim + spec) * mask)

			if opts.ColorMode == ShapeMono {
				v := uint8(math.Round(shade * 255.0))
				grid.Pixels[rowOff+px] = RGB(v, v, v)
			} else {
				// Subtle pearlescent cyan->violet->white ramp for truecolor ASCII animation.
				t := clamp01(0.5 + 0.35*math.Sin(nx*3.5+phase*0.4) + 0.20*math.Cos(ny*3.0-phase*0.3))
				col := LerpLAB(RGB(78, 178, 255), RGB(196, 134, 255), t)
				col = LerpLAB(col, RGB(255, 255, 255), clamp01(spec*1.2))
				r8, g8, b8 := col.ToRGB()
				grid.Pixels[rowOff+px] = RGB(
					uint8(math.Round(float64(r8)*shade)),
					uint8(math.Round(float64(g8)*shade)),
					uint8(math.Round(float64(b8)*shade)),
				)
			}
		}
	}

	renderSupersampledShapeASCII(dst, x, y, w, h, grid, subX, subY, normalizeShapeOpts(opts))
}

// DrawSilhouetteSceneShapeASCII renders a dramatic animated backlit mountain,
// rising sun/orb, and drifting cloud ridge through the 6D+10D shape-matching
// ASCII engine — delivering iconic high-contrast monochrome or color ASCII art.
func DrawSilhouetteSceneShapeASCII(dst *Buffer, x, y, w, h int, phase float64, opts ShapeASCIIOpts) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	const subX = 2
	const subY = 4
	pw, ph := w*subX, h*subY
	grid := NewPixelGrid(pw, ph)

	invW := 1.0 / float64(max(1, pw-1))
	invH := 1.0 / float64(max(1, ph-1))
	aspect := float64(pw) / float64(ph)

	sunX := 0.50 + 0.14*math.Sin(phase*0.35)
	sunY := 0.42 + 0.05*math.Cos(phase*0.50)

	for py := 0; py < ph; py++ {
		ny := float64(py) * invH
		rowOff := py * pw
		for px := 0; px < pw; px++ {
			nx := float64(px) * invW

			// Crisp glowing sky disc + atmospheric corona.
			dx := (nx - sunX) * aspect
			dy := ny - sunY
			dist := math.Hypot(dx, dy)
			sun := clamp01((0.24 - dist) / 0.025)
			corona := math.Exp(-dist*dist*6.5) * 0.72

			// Drifting sculpted cloud bands in upper sky.
			drift := nx*3.8 + phase*0.28
			cField := 0.55*math.Sin(drift+math.Cos(ny*9.0)*0.6) +
				0.35*math.Cos(drift*2.1-ny*6.0+0.8) +
				0.20*math.Sin(drift*3.4+ny*11.0)
			cloudBand := math.Exp(-math.Pow((ny-0.22)/0.16, 2.0))
			cloud := clamp01((cField*cloudBand - 0.12) * 2.2)

			skyLum := clamp01(max(sun, corona*0.85) + cloud*0.85)

			// Layered backlit mountain silhouettes.
			farRidge := 0.62 - 0.12*math.Sin(nx*5.2+0.6) - 0.05*math.Sin(nx*13.0+1.4)
			nearRidge := 0.76 - 0.14*math.Cos(nx*4.1-0.4) - 0.06*math.Sin(nx*11.5+phase*0.02)

			// Gentle misty glow hugging the far ridge horizon.
			mist := math.Exp(-math.Pow((ny-farRidge)/0.08, 2.0)) * 0.45
			lum := skyLum + mist
			if ny > farRidge {
				lum = 0.24 + 0.18*math.Exp(-(ny-farRidge)*12.0)
			}
			if ny > nearRidge {
				lum = 0.0
			}
			lum = clamp01(lum)

			if opts.ColorMode == ShapeMono {
				v := uint8(math.Round(lum * 255.0))
				grid.Pixels[rowOff+px] = RGB(v, v, v)
			} else {
				// Cinematic amber/indigo horizon palette.
				col := LerpLAB(RGB(40, 74, 152), RGB(255, 198, 138), clamp01(1.0-ny*1.25))
				col = LerpLAB(col, RGB(255, 248, 232), sun)
				r8, g8, b8 := col.ToRGB()
				grid.Pixels[rowOff+px] = RGB(
					uint8(math.Round(float64(r8)*lum)),
					uint8(math.Round(float64(g8)*lum)),
					uint8(math.Round(float64(b8)*lum)),
				)
			}
		}
	}

	renderSupersampledShapeASCII(dst, x, y, w, h, grid, subX, subY, normalizeShapeOpts(opts))
}
