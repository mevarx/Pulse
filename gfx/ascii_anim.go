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
// metaballs through the 4×8 supersampled 6D+10D shape-matching ASCII engine —
// showcasing razor crisp silhouettes, glowing specular crescents, and zero clutter.
func DrawMetaballsShapeASCII(dst *Buffer, x, y, w, h int, phase float64, opts ShapeASCIIOpts) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	const subX = 4
	const subY = 8
	pw, ph := w*subX, h*subY
	grid := NewPixelGrid(pw, ph)

	type ball struct {
		cx, cy, r float64
	}
	balls := [6]ball{
		{0.50 + 0.25*math.Cos(phase*0.85), 0.50 + 0.21*math.Sin(phase*1.12), 0.20},
		{0.50 + 0.29*math.Sin(phase*0.64+1.3), 0.50 + 0.22*math.Cos(phase*0.92+0.5), 0.17},
		{0.50 + 0.21*math.Cos(phase*1.08+2.6), 0.50 + 0.26*math.Sin(phase*0.74+2.1), 0.16},
		{0.50 + 0.32*math.Sin(phase*0.52+3.9), 0.50 + 0.18*math.Sin(phase*1.28+0.4), 0.14},
		{0.50 + 0.17*math.Cos(phase*0.77+4.8), 0.50 + 0.25*math.Cos(phase*0.82+3.2), 0.15},
		{0.50 + 0.12*math.Sin(phase*1.22+1.9), 0.50 + 0.10*math.Cos(phase*1.04+2.7), 0.13},
	}

	aspect := float64(pw) / float64(ph)
	invW := 1.0 / float64(max(1, pw-1))
	invH := 1.0 / float64(max(1, ph-1))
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
				d2 := dx*dx + dy*dy + 0.0022
				r2 := balls[i].r * balls[i].r
				contrib := r2 / d2
				field += contrib
				gx += -2.0 * contrib * dx / d2
				gy += -2.0 * contrib * dy / d2
			}

			edge := field - 1.12
			if edge <= -0.22 {
				grid.Pixels[rowOff+px] = RGB(0, 0, 0)
				continue
			}
			// Soft atmospheric corona hugs the outer surface for delicate dot/tick edges.
			if edge <= 0 {
				halo := math.Pow(clamp01((edge+0.22)/0.22), 2.4) * 0.32
				if opts.ColorMode == ShapeMono {
					v := uint8(math.Round(halo * 255.0))
					grid.Pixels[rowOff+px] = RGB(v, v, v)
				} else {
					grid.Pixels[rowOff+px] = RGB(uint8(halo*95), uint8(halo*165), uint8(halo*255))
				}
				continue
			}

			mask := clamp01(0.35 + edge*2.2)
			nLen := math.Sqrt(gx*gx + gy*gy + 14.0)
			snx, sny, snz := -gx/nLen, -gy/nLen, 3.74/nLen
			ndotl := max(0.0, snx*lx+sny*ly+snz*lz)
			rim := math.Pow(1.0-clamp01(snz), 2.2) * 0.48
			spec := math.Pow(max(0.0, snz*0.72-snx*0.38-sny*0.56), 12.0) * 0.65
			shade := clamp01((0.20 + 0.72*ndotl + rim + spec) * mask)

			if opts.ColorMode == ShapeMono {
				v := uint8(math.Round(shade * 255.0))
				grid.Pixels[rowOff+px] = RGB(v, v, v)
			} else {
				t := clamp01(0.5 + 0.38*math.Sin(nx*3.8+phase*0.4) + 0.22*math.Cos(ny*3.2-phase*0.3))
				col := LerpLAB(RGB(82, 186, 255), RGB(204, 138, 255), t)
				col = LerpLAB(col, RGB(255, 255, 255), clamp01(spec*1.25))
				r8, g8, b8 := col.ToRGB()
				grid.Pixels[rowOff+px] = RGB(
					uint8(math.Round(float64(r8)*shade)),
					uint8(math.Round(float64(g8)*shade)),
					uint8(math.Round(float64(b8)*shade)),
				)
			}
		}
	}

	opts.Frame = uint64(math.Round(math.Abs(phase) * 10.0))
	renderSupersampledShapeASCII(dst, x, y, w, h, grid, subX, subY, normalizeShapeOpts(opts))
}

// DrawSilhouetteSceneShapeASCII renders a cinematic animated night landscape:
// twinkling starfield, backlit moon with diagonal god-rays, drifting sculpted
// clouds, layered mountain ridges with pine silhouettes, and shimmering lake
// reflection ripples through the 4×8 supersampled 6D+10D ASCII engine.
func DrawSilhouetteSceneShapeASCII(dst *Buffer, x, y, w, h int, phase float64, opts ShapeASCIIOpts) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	const subX = 4
	const subY = 8
	pw, ph := w*subX, h*subY
	grid := NewPixelGrid(pw, ph)

	invW := 1.0 / float64(max(1, pw-1))
	invH := 1.0 / float64(max(1, ph-1))
	aspect := float64(pw) / float64(ph)

	moonX := 0.52 + 0.08*math.Sin(phase*0.25)
	moonY := 0.30 + 0.03*math.Cos(phase*0.35)
	waterY := 0.78

	for py := 0; py < ph; py++ {
		ny := float64(py) * invH
		rowOff := py * pw
		for px := 0; px < pw; px++ {
			nx := float64(px) * invW

			// Mirror coordinates vertically below the lake horizon with gentle wave distortion.
			sampleY := ny
			sampleX := nx
			isWater := ny > waterY
			ripple := 0.0
			if isWater {
				depth := (ny - waterY) / max(0.01, 1.0-waterY)
				wave := math.Sin(ny*165.0-phase*4.2+nx*18.0)*0.008*(0.3+depth) +
					math.Cos(ny*95.0+phase*2.8)*0.004
				sampleX = nx + wave
				sampleY = waterY - (ny-waterY)*1.05
				ripple = 0.5 + 0.5*math.Sin(ny*130.0-phase*5.0)
			}

			dx := (sampleX - moonX) * aspect
			dy := sampleY - moonY
			dist := math.Hypot(dx, dy)
			ang := math.Atan2(dy, dx)

			// Crisp luminous moon + subtle surface shading + diagonal god-rays.
			moon := clamp01((0.165 - dist) / 0.016)
			crater := 1.0 - 0.14*clamp01(math.Sin(dx*28.0+1.1)*math.Cos(dy*26.0-0.6))
			moon *= crater
			corona := math.Exp(-dist*dist*9.5) * 0.65
			rays := math.Pow(0.5+0.5*math.Sin(ang*9.0+phase*0.3), 4.0) * math.Exp(-dist*2.8) * 0.42

			// Twinkling starfield in upper sky.
			stars := 0.0
			if sampleY < 0.58 && !isWater {
				h1 := hash12(float64(px/3), float64(py/4))
				if h1 > 0.992 {
					twinkle := 0.45 + 0.55*math.Sin(phase*3.2+h1*120.0)
					stars = twinkle * (1.0 - sampleY/0.58)
				}
			}

			// Drifting sculpted clouds with bright lower rims near the moon.
			drift := sampleX*4.2 + phase*0.24
			cField := 0.55*math.Sin(drift+math.Cos(sampleY*10.0)*0.55) +
				0.32*math.Cos(drift*2.3-sampleY*7.5+0.8) +
				0.18*math.Sin(drift*3.9+sampleY*13.0)
			cloudMask := math.Exp(-math.Pow((sampleY-0.38)/0.14, 2.0))
			cloud := clamp01((cField*cloudMask - 0.08) * 2.4)
			cloudRim := cloud * math.Exp(-dist*dist*4.0) * 0.65

			skyLum := clamp01(max(moon, max(corona*0.85+rays, stars)) + cloud*0.62 + cloudRim)

			// Atmospheric mountain ridges.
			farRidge := 0.60 - 0.11*math.Sin(sampleX*5.4+0.5) - 0.05*math.Sin(sampleX*14.0+1.4) - 0.02*math.Cos(sampleX*29.0)
			midRidge := 0.70 - 0.10*math.Cos(sampleX*4.5-0.8) - 0.045*math.Sin(sampleX*11.5+0.3)
			// Fine pine-tree silhouette spires along the near shoreline ridge.
			pine := 0.022 * math.Abs(math.Sin(sampleX*95.0)) * (0.4 + 0.6*math.Abs(math.Cos(sampleX*27.0)))
			nearRidge := waterY - 0.015 - 0.06*math.Pow(math.Sin(sampleX*math.Pi*2.0+0.9), 2.0) - pine

			mist := math.Exp(-math.Pow((sampleY-farRidge)/0.075, 2.0)) * 0.42
			lum := skyLum + mist
			if sampleY > farRidge {
				lum = 0.28 + 0.18*math.Exp(-(sampleY-farRidge)*14.0)
			}
			if sampleY > midRidge {
				lum = 0.08 + 0.12*math.Exp(-(sampleY-midRidge)*18.0)
			}
			if sampleY > nearRidge && !isWater {
				lum = 0.0
			}

			if isWater {
				depth := (ny - waterY) / max(0.01, 1.0-waterY)
				glint := math.Exp(-math.Pow((sampleX-moonX)*aspect/(0.08+0.14*depth), 2.0))
				lum = clamp01(lum*0.48*(0.55+0.45*ripple) + glint*0.72*ripple*(1.0-0.3*depth))
			} else if math.Abs(ny-waterY) < 0.004 {
				lum = max(lum, 0.52)
			}
			lum = clamp01(lum)

			if opts.ColorMode == ShapeMono {
				v := uint8(math.Round(lum * 255.0))
				grid.Pixels[rowOff+px] = RGB(v, v, v)
			} else {
				col := LerpLAB(RGB(44, 82, 168), RGB(255, 206, 146), clamp01(1.0-sampleY*1.3))
				col = LerpLAB(col, RGB(255, 250, 236), moon)
				r8, g8, b8 := col.ToRGB()
				grid.Pixels[rowOff+px] = RGB(
					uint8(math.Round(float64(r8)*lum)),
					uint8(math.Round(float64(g8)*lum)),
					uint8(math.Round(float64(b8)*lum)),
				)
			}
		}
	}

	opts.Frame = uint64(math.Round(math.Abs(phase) * 10.0))
	renderSupersampledShapeASCII(dst, x, y, w, h, grid, subX, subY, normalizeShapeOpts(opts))
}
