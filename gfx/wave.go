package gfx

import (
	"math"
)

const (
	// MaxWaveTrail is the maximum number of smoothed pointer trail samples.
	MaxWaveTrail = 16
	// MaxWaveRipples is the maximum number of simultaneous click ripples.
	MaxWaveRipples = 4
	// WaveIntroSeconds is the duration of the radial smoothstep intro reveal.
	WaveIntroSeconds = 1.8
	// WaveRippleSeconds is the lifetime of a click ripple pulse.
	WaveRippleSeconds = 1.6
)

// WaveEffect selects how pointer movement interacts with the Perlin FBM dither wave.
type WaveEffect uint8

const (
	// WaveErase carves dark troughs along the pointer trail.
	WaveErase WaveEffect = iota
	// WaveReveal illuminates bright crests along the pointer trail.
	WaveReveal
	// WaveRipple displaces the noise field with sinusoidal ripples around the pointer.
	WaveRipple
)

// String returns the canonical lowercase name of WaveEffect.
func (e WaveEffect) String() string {
	switch e {
	case WaveErase:
		return "erase"
	case WaveReveal:
		return "reveal"
	case WaveRipple:
		return "ripple"
	default:
		return "erase"
	}
}

// DitherWaveOpts configures the domain-warped Perlin FBM dither wave renderer.
// It reproduces the WebGL2 ordered-dither wave aesthetic (abs-value ridged FBM,
// domain warping, shadow toe-crush, linear-light quantization, interactive
// trails/ripples) and extends it with Blue Noise, error-diffusion kernels,
// double domain warping, multi-stop CIELAB palettes, and sub-cell terminal
// rendering (Braille, Sextant, HalfBlock, ASCII).
type DitherWaveOpts struct {
	WaveSpeed     float64
	WaveFrequency float64
	WaveAmplitude float64
	Scale         float64
	Contrast      float64
	Brightness    float64
	ShadowCrush   float64
	ColorNum      float64
	Octaves       int
	DoubleWarp    bool

	Dither        DitherMode
	AnimateDither bool
	LinearDither  bool

	WaveColor  Color
	Background Color
	Palette    []Color

	Effect        WaveEffect
	MouseRadius   float64
	MouseStrength float64
	Trail         float64
	Intro         bool
}

// DefaultDitherWaveOpts returns crisp monochrome Bayer 8×8 wave defaults.
func DefaultDitherWaveOpts() DitherWaveOpts {
	return DitherWaveOpts{
		WaveSpeed:     0.05,
		WaveFrequency: 3.0,
		WaveAmplitude: 0.3,
		Scale:         1.0,
		Contrast:      1.0,
		Brightness:    0.0,
		ShadowCrush:   0.2,
		ColorNum:      4.0,
		Octaves:       4,
		Dither:        DitherBayer8,
		LinearDither:  true,
		WaveColor:     RGB(186, 186, 186),
		Background:    RGB(12, 12, 12),
		Effect:        WaveErase,
		MouseRadius:   0.45,
		MouseStrength: 1.0,
		Trail:         0.5,
		Intro:         true,
	}
}

func normalizeWaveOpts(o DitherWaveOpts) DitherWaveOpts {
	if o.WaveFrequency <= 0 {
		o.WaveFrequency = 3.0
	}
	if o.WaveAmplitude <= 0 {
		o.WaveAmplitude = 0.3
	}
	if o.Scale < 0.05 {
		o.Scale = 1.0
	}
	if o.Contrast == 0 {
		o.Contrast = 1.0
	}
	if o.ShadowCrush < 0 {
		o.ShadowCrush = 0
	} else if o.ShadowCrush > 0.6 {
		o.ShadowCrush = 0.6
	}
	if o.ColorNum < 2 {
		o.ColorNum = 4.0
	}
	if o.Octaves <= 0 {
		o.Octaves = 4
	} else if o.Octaves > 6 {
		o.Octaves = 6
	}
	if o.MouseRadius < 0.001 {
		o.MouseRadius = 0.45
	}
	if o.MouseStrength < 0 {
		o.MouseStrength = 0
	}
	if o.Trail < 0 {
		o.Trail = 0
	} else if o.Trail > 1 {
		o.Trail = 1
	}
	if !o.WaveColor.IsSet() {
		o.WaveColor = RGB(186, 186, 186)
	}
	if !o.Background.IsSet() {
		o.Background = RGB(12, 12, 12)
	}
	return o
}

type waveTrailPoint struct {
	x, y   float64
	weight float64
}

type waveRipple struct {
	x, y     float64
	age      float64
	strength float64
}

// DitherWaveState tracks time, smoothed pointer trails, click ripples, and the
// radial intro reveal for interactive dither-wave rendering. Its zero value is
// ready to use with reveal starting at 1.0 (fully visible).
type DitherWaveState struct {
	Time   float64
	Reveal float64

	revealInit bool
	aspect     float64

	pointerX, pointerY float64
	pointerInside      bool
	pointerSet         bool
	headX, headY       float64
	presence           float64

	trail       [MaxWaveTrail]waveTrailPoint
	trailCount  int
	ripples     [MaxWaveRipples]waveRipple
	rippleCount int
}

// NewDitherWaveState returns an initialized DitherWaveState. When intro is true
// the radial smoothstep reveal starts from 0.0.
func NewDitherWaveState(intro bool) *DitherWaveState {
	reveal := 1.0
	if intro {
		reveal = 0.0
	}
	return &DitherWaveState{
		Reveal:     reveal,
		revealInit: true,
		aspect:     1.0,
	}
}

// SetPointer updates the pointer position in normalized UV viewport space
// where x, y are in [0, 1] relative to the wave rectangle.
func (s *DitherWaveState) SetPointer(nx, ny float64, inside bool) {
	if s == nil {
		return
	}
	aspect := s.aspect
	if aspect <= 0 {
		aspect = 1.0
	}
	ux := (nx - 0.5) * aspect
	uy := -(ny - 0.5)
	s.pointerX = ux
	s.pointerY = uy
	s.pointerInside = inside
	if inside && !s.pointerSet {
		s.headX = ux
		s.headY = uy
		s.pointerSet = true
	}
}

// Leave marks the pointer as having exited the wave viewport so trails fade out.
func (s *DitherWaveState) Leave() {
	if s == nil {
		return
	}
	s.pointerInside = false
}

// AddRipple spawns an expanding Gaussian ripple pulse at normalized viewport
// coordinate (nx, ny) in [0, 1].
func (s *DitherWaveState) AddRipple(nx, ny float64) {
	if s == nil {
		return
	}
	aspect := s.aspect
	if aspect <= 0 {
		aspect = 1.0
	}
	ux := (nx - 0.5) * aspect
	uy := -(ny - 0.5)
	if s.rippleCount < MaxWaveRipples {
		s.ripples[s.rippleCount] = waveRipple{x: ux, y: uy, age: 0, strength: 1.0}
		s.rippleCount++
		return
	}
	copy(s.ripples[:], s.ripples[1:])
	s.ripples[MaxWaveRipples-1] = waveRipple{x: ux, y: uy, age: 0, strength: 1.0}
}

// ResetIntro replays the radial smoothstep reveal from 0.0.
func (s *DitherWaveState) ResetIntro() {
	if s == nil {
		return
	}
	s.Reveal = 0.0
	s.revealInit = true
}

// Step advances simulation time, pointer smoothing, trail decay, ripple aging,
// and intro reveal by dt seconds.
func (s *DitherWaveState) Step(dt float64, opts DitherWaveOpts, animate bool) {
	if s == nil {
		return
	}
	opts = normalizeWaveOpts(opts)
	if !s.revealInit {
		s.revealInit = true
		if opts.Intro && animate {
			s.Reveal = 0.0
		} else {
			s.Reveal = 1.0
		}
	}
	if dt < 0.0005 {
		dt = 0.0005
	} else if dt > 0.05 {
		dt = 0.05
	}
	if animate {
		s.Time += dt
	}

	engaged := s.pointerInside && animate
	tau := 0.35
	target := 0.0
	if engaged {
		tau = 0.12
		target = 1.0
	}
	s.presence += (target - s.presence) * (1.0 - math.Exp(-dt/tau))

	if s.pointerSet {
		follow := 1.0 - math.Exp(-dt/0.06)
		moved := math.Hypot(s.pointerX-s.headX, s.pointerY-s.headY)
		s.headX += (s.pointerX - s.headX) * follow
		s.headY += (s.pointerY - s.headY) * follow
		decay := math.Exp(-dt / (0.08 + opts.Trail*0.7))
		for i := 0; i < s.trailCount; i++ {
			s.trail[i].weight *= decay
		}
		if s.trailCount == 0 || math.Hypot(s.trail[0].x-s.headX, s.trail[0].y-s.headY) > 0.012 || moved > 0.012 {
			if s.trailCount < MaxWaveTrail {
				s.trailCount++
			}
			for i := s.trailCount - 1; i > 0; i-- {
				s.trail[i] = s.trail[i-1]
			}
		}
		s.trail[0] = waveTrailPoint{x: s.headX, y: s.headY, weight: s.presence}
		if opts.Trail <= 0.001 && s.trailCount > 1 {
			s.trailCount = 1
		}
		for s.trailCount > 1 && s.trail[s.trailCount-1].weight < 0.01 {
			s.trailCount--
		}
	}

	writeIdx := 0
	for i := 0; i < s.rippleCount; i++ {
		r := s.ripples[i]
		r.age += dt
		if r.age < WaveRippleSeconds {
			s.ripples[writeIdx] = r
			writeIdx++
		}
	}
	s.rippleCount = writeIdx

	if !opts.Intro || !animate {
		s.Reveal = 1.0
	} else if s.Reveal < 1.0 {
		s.Reveal = min(1.0, s.Reveal+dt/WaveIntroSeconds)
	}
}

// Busy reports whether intro reveal, click ripples, or pointer trails are still
// actively settling.
func (s *DitherWaveState) Busy() bool {
	if s == nil {
		return false
	}
	if s.revealInit && s.Reveal < 1.0 {
		return true
	}
	if s.rippleCount > 0 || s.presence > 0.002 {
		return true
	}
	for i := 0; i < s.trailCount; i++ {
		if s.trail[i].weight > 0.01 {
			return true
		}
	}
	return false
}

// --- Classic 2D Perlin Noise (Gustavson) — 0 allocations ---

func mod289f(x float64) float64 {
	return x - math.Floor(x*(1.0/289.0))*289.0
}

func permutef(x float64) float64 {
	return mod289f(((x * 34.0) + 1.0) * x)
}

func taylorInvSqrtf(r float64) float64 {
	return 1.79284291400159 - 0.85373472095314*r
}

func fadef(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func smoothstepf(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

// PerlinNoise2D evaluates Stefan Gustavson's classic 2D Perlin gradient noise.
func PerlinNoise2D(px, py float64) float64 {
	pi0x := mod289f(math.Floor(px))
	pi0y := mod289f(math.Floor(py))
	pi1x := mod289f(math.Floor(px) + 1.0)
	pi1y := mod289f(math.Floor(py) + 1.0)

	pf0x := px - math.Floor(px)
	pf0y := py - math.Floor(py)
	pf1x := pf0x - 1.0
	pf1y := pf0y - 1.0

	p0 := permutef(pi0x)
	p1 := permutef(pi1x)

	i00 := permutef(p0 + pi0y)
	i10 := permutef(p1 + pi0y)
	i01 := permutef(p0 + pi1y)
	i11 := permutef(p1 + pi1y)

	gx00 := fract(i00*(1.0/41.0))*2.0 - 1.0
	gx10 := fract(i10*(1.0/41.0))*2.0 - 1.0
	gx01 := fract(i01*(1.0/41.0))*2.0 - 1.0
	gx11 := fract(i11*(1.0/41.0))*2.0 - 1.0

	gy00 := math.Abs(gx00) - 0.5
	gy10 := math.Abs(gx10) - 0.5
	gy01 := math.Abs(gx01) - 0.5
	gy11 := math.Abs(gx11) - 0.5

	gx00 -= math.Floor(gx00 + 0.5)
	gx10 -= math.Floor(gx10 + 0.5)
	gx01 -= math.Floor(gx01 + 0.5)
	gx11 -= math.Floor(gx11 + 0.5)

	n00 := taylorInvSqrtf(gx00*gx00 + gy00*gy00)
	n01 := taylorInvSqrtf(gx01*gx01 + gy01*gy01)
	n10 := taylorInvSqrtf(gx10*gx10 + gy10*gy10)
	n11 := taylorInvSqrtf(gx11*gx11 + gy11*gy11)

	gx00 *= n00
	gy00 *= n00
	gx01 *= n01
	gy01 *= n01
	gx10 *= n10
	gy10 *= n10
	gx11 *= n11
	gy11 *= n11

	d00 := gx00*pf0x + gy00*pf0y
	d10 := gx10*pf1x + gy10*pf0y
	d01 := gx01*pf0x + gy01*pf1y
	d11 := gx11*pf1x + gy11*pf1y

	fx := fadef(pf0x)
	fy := fadef(pf0y)

	nx0 := d00 + (d10-d00)*fx
	nx1 := d01 + (d11-d01)*fx
	return 2.3 * (nx0 + (nx1-nx0)*fy)
}

func ridgedFBM(px, py, freq, ampMul float64, octaves int) float64 {
	value := 0.0
	amp := 1.0
	for i := 0; i < octaves; i++ {
		value += amp * math.Abs(PerlinNoise2D(px, py))
		px *= freq
		py *= freq
		amp *= ampMul
	}
	return value
}

func waveFieldSample(ux, uy float64, t float64, opts DitherWaveOpts, state *DitherWaveState, introEased, reach float64) float64 {
	touch := 0.0
	wx, wy := 0.0, 0.0
	ring := 0.0

	if state != nil {
		for i := 0; i < state.trailCount; i++ {
			pt := state.trail[i]
			if pt.weight <= 0.01 {
				continue
			}
			r := opts.MouseRadius * (0.55 + 0.45*pt.weight)
			d := math.Hypot(ux-pt.x, uy-pt.y)
			v := pt.weight * (1.0 - smoothstepf(0.0, r, d))
			if v > touch {
				touch = v
			}
		}

		for i := 0; i < state.rippleCount; i++ {
			rp := state.ripples[i]
			dx := ux - rp.x
			dy := uy - rp.y
			dist := math.Hypot(dx, dy)
			life := clamp01(rp.age / WaveRippleSeconds)
			env := (dist - rp.age*0.9) / 0.07
			wave := math.Exp(-env*env) * (1.0 - life) * (1.0 - life) * rp.strength
			if dist > 0.0001 {
				wx += (dx / dist) * wave * 0.035
				wy += (dy / dist) * wave * 0.035
			}
			ring += wave
		}

		if opts.Effect == WaveRipple && touch > 0 && state.trailCount > 0 {
			head := state.trail[0]
			dx := ux - head.x
			dy := uy - head.y
			dist := math.Hypot(dx, dy)
			if dist > 0.0001 {
				disp := math.Sin(dist/max(opts.MouseRadius, 0.001)*16.0-t*7.0) * 0.04 * touch * opts.MouseStrength
				wx += (dx / dist) * disp
				wy += (dy / dist) * disp
			}
		}
	}

	px := (ux + wx) / opts.Scale
	py := (uy + wy) / opts.Scale
	shift := t * opts.WaveSpeed
	warp := ridgedFBM(px-shift, py-shift, opts.WaveFrequency, opts.WaveAmplitude, opts.Octaves)
	if opts.DoubleWarp {
		warp2 := ridgedFBM(px+warp*0.65+shift*0.45, py-warp*0.55-shift*0.35, opts.WaveFrequency, opts.WaveAmplitude, opts.Octaves)
		warp = 0.65*warp + 0.35*warp2
	}
	f := ridgedFBM(px+warp, py+warp, opts.WaveFrequency, opts.WaveAmplitude, opts.Octaves)

	if opts.Effect == WaveErase {
		f -= 0.5 * touch * opts.MouseStrength
	} else if opts.Effect == WaveReveal {
		f += 0.5 * touch * opts.MouseStrength
	}
	f += ring * 0.55
	f = (f-0.5)*opts.Contrast + 0.5 + opts.Brightness

	if opts.Intro && state != nil && introEased < 1.0 {
		dist := math.Hypot(ux, uy)
		show := clamp01((introEased*reach - dist) / 0.45)
		f = clamp01(f) * show * show * (3.0 - 2.0*show)
	}
	return clamp01(f)
}

func linToSrgb(c float64) uint8 {
	c = clamp01(c)
	var s float64
	if c <= 0.0031308 {
		s = c * 12.92
	} else {
		s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(clamp01(s) * 255.0))
}

func toLinearRGB(col Color) [3]float64 {
	r, g, b := col.ToRGB()
	return [3]float64{float64(srgbToLinLUT[r]), float64(srgbToLinLUT[g]), float64(srgbToLinLUT[b])}
}

func quantizeWaveColor(f float64, t float64, opts DitherWaveOpts, bgLin, waveLin [3]float64, bgLum float64, rising bool, lower, upper float64) Color {
	if len(opts.Palette) > 1 {
		n := float64(len(opts.Palette))
		v := f + t/(n-1.0)
		crush := opts.ShadowCrush * (1.0 - smoothstepf(0.45, 0.8, v))
		v = clamp01(v - crush)
		idx := int(math.Floor(v*(n-1.0) + 0.5))
		if idx < 0 {
			idx = 0
		} else if idx >= len(opts.Palette) {
			idx = len(opts.Palette) - 1
		}
		return opts.Palette[idx]
	}

	levels := max(opts.ColorNum, 1.01) - 1.0
	delta := t / levels
	or := (waveLin[0]-bgLum)*f + delta
	og := (waveLin[1]-bgLum)*f + delta
	ob := (waveLin[2]-bgLum)*f + delta

	lum := 0.2126*(bgLin[0]+or) + 0.7152*(bgLin[1]+og) + 0.0722*(bgLin[2]+ob)
	crush := opts.ShadowCrush * (1.0 - smoothstepf(0.45, 0.8, lum))
	or -= crush
	og -= crush
	ob -= crush

	or = math.Floor(clampRange(or, lower, upper)*levels+0.5) / levels
	og = math.Floor(clampRange(og, lower, upper)*levels+0.5) / levels
	ob = math.Floor(clampRange(ob, lower, upper)*levels+0.5) / levels

	return RGB(linToSrgb(bgLin[0]+or), linToSrgb(bgLin[1]+og), linToSrgb(bgLin[2]+ob))
}

func clampRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func waveBounds(bgLin, waveLin [3]float64) (bgLum float64, rising bool, lower, upper float64) {
	bgLum = 0.2126*bgLin[0] + 0.7152*bgLin[1] + 0.0722*bgLin[2]
	waveLum := 0.2126*waveLin[0] + 0.7152*waveLin[1] + 0.0722*waveLin[2]
	rising = waveLum >= bgLum
	if rising {
		lower = 0.0
		upper = 1.0 - min(bgLin[0], min(bgLin[1], bgLin[2]))
	} else {
		lower = -max(bgLin[0], max(bgLin[1], bgLin[2]))
		upper = 0.0
	}
	return bgLum, rising, lower, upper
}

// RenderDitherWaveGrid evaluates the domain-warped Perlin FBM dither wave into
// a w × h PixelGrid (pixel-exact, useful for tests, image export, or custom
// compositing).
func RenderDitherWaveGrid(w, h int, t float64, opts DitherWaveOpts, state *DitherWaveState) *PixelGrid {
	grid := NewPixelGrid(w, h)
	if w <= 0 || h <= 0 {
		return grid
	}
	RenderDitherWaveGridInto(grid, t, opts, state)
	return grid
}

// RenderDitherWaveGridInto writes the domain-warped Perlin FBM dither wave
// directly into dst, reusing dst.Pixels with zero allocations for ordered modes.
func RenderDitherWaveGridInto(dst *PixelGrid, t float64, opts DitherWaveOpts, state *DitherWaveState) {
	if dst == nil || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	w, h := dst.Width, dst.Height
	if len(dst.Pixels) < w*h {
		dst.Pixels = make([]Color, w*h)
	}
	opts = normalizeWaveOpts(opts)
	aspect := float64(w) / float64(h)
	if state != nil {
		state.aspect = aspect
	}
	introEased := 1.0
	if opts.Intro && state != nil && state.revealInit && state.Reveal < 1.0 {
		r := clamp01(state.Reveal)
		introEased = r * r * (3.0 - 2.0*r)
	}
	reach := 0.5*math.Hypot(aspect, 1.0) + 0.45

	bgLin := toLinearRGB(opts.Background)
	waveLin := toLinearRGB(opts.WaveColor)
	bgLum, rising, lower, upper := waveBounds(bgLin, waveLin)
	frame := uint64(math.Round(math.Abs(t) * 14.0))

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	if opts.Dither.IsErrorDiffusion() {
		const maxStackW = 512
		var stackErr [3][maxStackW]float32
		var r0, r1, r2 []float32
		if w <= maxStackW {
			r0, r1, r2 = stackErr[0][:w], stackErr[1][:w], stackErr[2][:w]
		} else {
			r0, r1, r2 = make([]float32, w), make([]float32, w), make([]float32, w)
		}
		levels := max(opts.ColorNum, 1.01) - 1.0
		if len(opts.Palette) > 1 {
			levels = float64(len(opts.Palette) - 1)
		}
		for py := 0; py < h; py++ {
			uy := 0.5 - (float64(py)+0.5)*invH
			off := py * w
			xStart, xEnd, step := 0, w, 1
			if opts.Dither != DitherAtkinson && py&1 == 1 {
				xStart, xEnd, step = w-1, -1, -1
			}
			for px := xStart; px != xEnd; px += step {
				ux := ((float64(px)+0.5)*invW - 0.5) * aspect
				f := waveFieldSample(ux, uy, t, opts, state, introEased, reach)
				crush := opts.ShadowCrush * (1.0 - smoothstepf(0.45, 0.8, f))
				val := clamp01(f - crush + float64(r0[px]))
				q := math.Floor(val*levels+0.5) / levels
				spreadScalarErrMode(r0, r1, r2, px, py, w, h, step, float32(val-q), opts.Dither)
				dst.Pixels[off+px] = quantizeWaveColor(q, 0, DitherWaveOpts{
					ShadowCrush: 0,
					ColorNum:    opts.ColorNum,
					Palette:     opts.Palette,
					WaveColor:   opts.WaveColor,
					Background:  opts.Background,
				}, bgLin, waveLin, bgLum, rising, lower, upper)
			}
			r0, r1, r2 = r1, r2, r0
			clear(r2)
		}
		return
	}

	for py := 0; py < h; py++ {
		uy := 0.5 - (float64(py)+0.5)*invH
		off := py * w
		for px := 0; px < w; px++ {
			ux := ((float64(px)+0.5)*invW - 0.5) * aspect
			f := waveFieldSample(ux, uy, t, opts, state, introEased, reach)
			var th float64
			if opts.Dither == DitherNone {
				th = 0.0
			} else if opts.AnimateDither {
				th = OrderedThresholdAnimated(px, py, frame, opts.Dither) - 0.25
			} else {
				th = OrderedThreshold(px, py, opts.Dither) - 0.25
			}
			dst.Pixels[off+px] = quantizeWaveColor(f, th, opts, bgLin, waveLin, bgLum, rising, lower, upper)
		}
	}
}

// DrawDitherWave renders the domain-warped Perlin FBM dither wave into (x, y, w, h)
// of dst using renderMode (Braille 2W×4H, Sextant 2W×3H, HalfBlock W×2H, ASCII,
// EdgeASCII, or Blocks). Ordered HalfBlock rendering runs with 0 heap allocations.
func DrawDitherWave(dst *Buffer, x, y, w, h int, t float64, opts DitherWaveOpts, renderMode ArtRenderMode, state *DitherWaveState) {
	if dst == nil || w <= 0 || h <= 0 || dst.Width <= 0 || dst.Height <= 0 {
		return
	}
	opts = normalizeWaveOpts(opts)

	if renderMode == ArtModeAuto {
		renderMode = ArtModeBraille
	}

	// Zero-allocation fast path for ordered HalfBlock waves.
	if renderMode == ArtModeHalfBlock && !opts.Dither.IsErrorDiffusion() {
		drawDitherWaveHalfBlockOrdered(dst, x, y, w, h, t, opts, state)
		return
	}

	pw, ph := w, h
	switch renderMode {
	case ArtModeBraille:
		pw, ph = w*2, h*4
	case ArtModeSextant:
		pw, ph = w*2, h*3
	case ArtModeHalfBlock:
		pw, ph = w, h*2
	case ArtModeASCII, ArtModeEdgeASCII:
		pw, ph = w*4, h*8
	}

	grid := RenderDitherWaveGrid(pw, ph, t, opts, state)

	switch renderMode {
	case ArtModeBraille:
		cxStart := max(0, -x)
		cyStart := max(0, -y)
		cxEnd := min(w, dst.Width-x)
		cyEnd := min(h, dst.Height-y)
		for cy := cyStart; cy < cyEnd; cy++ {
			dy := y + cy
			for cx := cxStart; cx < cxEnd; cx++ {
				r, st := packBrailleOnBg(grid.Pixels, pw, cx*2, cy*4, opts.Background)
				dst.setCellWithWidth(x+cx, dy, r, 1, st)
			}
		}

	case ArtModeSextant:
		sc := &SextantCanvas{CellW: w, CellH: h, Width: pw, Height: ph, Pixels: grid.Pixels}
		sc.Render(dst, x, y)

	case ArtModeHalfBlock:
		hc := &HalfBlockCanvas{CellW: w, CellH: h, Width: pw, Height: ph, Pixels: grid.Pixels}
		hc.Render(dst, x, y)

	case ArtModeASCII, ArtModeEdgeASCII:
		sopts := DefaultShapeASCIIOpts()
		sopts.Charset = ShapeCharsetPro
		sopts.ColorMode = ShapeTrueColor
		sopts.BgColor = opts.Background
		sopts.Dither = opts.Dither
		if opts.AnimateDither {
			sopts.Frame = uint64(math.Round(math.Abs(t) * 14.0))
		}
		renderSupersampledShapeASCII(dst, x, y, w, h, grid, 4, 8, normalizeShapeOpts(sopts))

	case ArtModeBlocks:
		RenderGridASCII(dst, x, y, grid, ImageOpts{
			Dither:   opts.Dither,
			Ramp:     RampBlocks,
			Colorize: true,
		})
		for row := max(0, y); row < min(dst.Height, y+h); row++ {
			base := row * dst.Width
			for col := max(0, x); col < min(dst.Width, x+w); col++ {
				if !dst.Cells[base+col].Style.Bg.IsSet() {
					dst.Cells[base+col].Style.Bg = opts.Background
				}
			}
		}
	}
}

func packBrailleOnBg(pixels []Color, stride, px0, py0 int, bg Color) (rune, Style) {
	var mask uint8
	var fr, fg, fb, fn uint32
	for row := 0; row < 4; row++ {
		base := (py0+row)*stride + px0
		for col := 0; col < 2; col++ {
			c := pixels[base+col]
			if c == bg {
				continue
			}
			mask |= brailleBits[row][col]
			r8, g8, b8 := c.ToRGB()
			fr += uint32(r8)
			fg += uint32(g8)
			fb += uint32(b8)
			fn++
		}
	}
	if fn == 0 {
		return ' ', Style{Bg: bg}
	}
	fgCol := RGB(uint8((fr+fn/2)/fn), uint8((fg+fn/2)/fn), uint8((fb+fn/2)/fn))
	return rune(0x2800) | rune(mask), Style{Fg: fgCol, Bg: bg}
}

func drawDitherWaveHalfBlockOrdered(dst *Buffer, x, y, w, h int, t float64, opts DitherWaveOpts, state *DitherWaveState) {
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(dst.Width, x+w)
	y1 := min(dst.Height, y+h)
	if x0 >= x1 || y0 >= y1 {
		return
	}

	pw, ph := w, h*2
	aspect := float64(pw) / float64(ph)
	if state != nil {
		state.aspect = aspect
	}
	introEased := 1.0
	if opts.Intro && state != nil && state.revealInit && state.Reveal < 1.0 {
		r := clamp01(state.Reveal)
		introEased = r * r * (3.0 - 2.0*r)
	}
	reach := 0.5*math.Hypot(aspect, 1.0) + 0.45

	bgLin := toLinearRGB(opts.Background)
	waveLin := toLinearRGB(opts.WaveColor)
	bgLum, rising, lower, upper := waveBounds(bgLin, waveLin)
	frame := uint64(math.Round(math.Abs(t) * 14.0))
	invW := 1.0 / float64(pw)
	invH := 1.0 / float64(ph)

	sample := func(px, py int) Color {
		ux := ((float64(px)+0.5)*invW - 0.5) * aspect
		uy := 0.5 - (float64(py)+0.5)*invH
		f := waveFieldSample(ux, uy, t, opts, state, introEased, reach)
		var th float64
		if opts.Dither == DitherNone {
			th = 0.0
		} else if opts.AnimateDither {
			th = OrderedThresholdAnimated(px, py, frame, opts.Dither) - 0.25
		} else {
			th = OrderedThreshold(px, py, opts.Dither) - 0.25
		}
		return quantizeWaveColor(f, th, opts, bgLin, waveLin, bgLum, rising, lower, upper)
	}

	for row := y0; row < y1; row++ {
		pyTop := (row - y) * 2
		pyBot := pyTop + 1
		for col := x0; col < x1; col++ {
			px := col - x
			cTop := sample(px, pyTop)
			cBot := sample(px, pyBot)
			if cTop == cBot {
				dst.setCellWithWidth(col, row, ' ', 1, Style{Bg: cTop})
			} else {
				dst.setCellWithWidth(col, row, '▀', 1, Style{Fg: cTop, Bg: cBot})
			}
		}
	}
}
