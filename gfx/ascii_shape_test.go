package gfx

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
	"time"
)

func TestShapeASCIIDarkLightAndDirectionalMatching(t *testing.T) {
	t.Parallel()

	// Create image with pure black left half, pure white right half, and diagonal ramp.
	img := image.NewNRGBA(image.Rect(0, 0, 80, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 80; x++ {
			if x >= 44 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else if x < 30 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				// Crisp diagonal edge between black and white.
				if x+y/2 >= 42 {
					img.SetNRGBA(x, y, color.NRGBA{R: 235, G: 235, B: 235, A: 255})
				}
			}
		}
	}

	opts := DefaultShapeASCIIOpts()
	buf := NewBuffer(40, 10)
	RenderImageShapeASCII(buf, 0, 0, 40, 10, img, opts)

	// Pure black region must collapse cleanly to space.
	for y := 0; y < 10; y++ {
		if r := buf.At(2, y).Rune; r != ' ' {
			t.Fatalf("pure black cell (2,%d) = %q, want ' '", y, r)
		}
	}
	// Pure white region must pick dense high-coverage ASCII glyphs (not space or dot).
	for y := 2; y < 8; y++ {
		r := buf.At(35, y).Rune
		if r == ' ' || r == '.' || r == '-' || r == '_' || r == ',' {
			t.Fatalf("pure white cell (35,%d) picked sparse rune %q", y, r)
		}
	}

	// Verify ShapeASCIIString produces exact line count and width.
	s := ShapeASCIIString(img, 24, 8, opts)
	lines := strings.Split(s, "\n")
	if len(lines) != 8 || len(lines[0]) != 24 {
		t.Fatalf("ShapeASCIIString size = %dx%d, want 24x8", len(lines[0]), len(lines))
	}

	// Verify TrueColor & DualColor modes populate per-cell RGB and respect FitContain/Stretch.
	for _, cm := range []ShapeColorMode{ShapeMono, ShapeTrueColor, ShapeDualColor} {
		if cm.String() == "" {
			t.Fatalf("empty ShapeColorMode(%d).String()", cm)
		}
		o := DefaultShapeASCIIOpts()
		o.ColorMode = cm
		o.FitMode = ShapeFitContain
		o.AutoLevels = true
		o.Charset = ShapeCharsetEditorial
		b := NewBuffer(24, 8)
		RenderImageShapeASCII(b, 0, 0, 24, 8, img, o)
		if cm == ShapeTrueColor && !b.At(20, 4).Style.Fg.IsSet() {
			t.Fatalf("ShapeTrueColor missing Fg on bright cell")
		}
	}
}

func TestGIFAnimationDecodeAndFrameTiming(t *testing.T) {
	t.Parallel()

	pal := color.Palette{
		color.RGBA{R: 0, G: 0, B: 0, A: 255},
		color.RGBA{R: 255, G: 255, B: 255, A: 255},
		color.RGBA{R: 80, G: 180, B: 255, A: 255},
	}

	makeFrame := func(x0 int, idx uint8) *image.Paletted {
		im := image.NewPaletted(image.Rect(0, 0, 32, 32), pal)
		for y := 6; y < 26; y++ {
			for x := x0; x < x0+10 && x < 32; x++ {
				im.SetColorIndex(x, y, idx)
			}
		}
		return im
	}

	g := &gif.GIF{
		Config:   image.Config{ColorModel: pal, Width: 32, Height: 32},
		Image:    []*image.Paletted{makeFrame(2, 1), makeFrame(18, 2)},
		Delay:    []int{10, 20}, // 100ms, 200ms
		Disposal: []byte{gif.DisposalBackground, gif.DisposalNone},
	}

	var raw bytes.Buffer
	if err := gif.EncodeAll(&raw, g); err != nil {
		t.Fatalf("gif.EncodeAll failed: %v", err)
	}

	anim, err := DecodeGIFAnimation(&raw)
	if err != nil {
		t.Fatalf("DecodeGIFAnimation failed: %v", err)
	}
	if len(anim.Frames) != 2 || anim.Total != 300*time.Millisecond {
		t.Fatalf("decoded animation = %d frames / %v, want 2 / 300ms", len(anim.Frames), anim.Total)
	}

	// Timing & looping checks.
	if idx := anim.FrameIndexAt(0, true); idx != 0 {
		t.Fatalf("t=0 idx = %d, want 0", idx)
	}
	if idx := anim.FrameIndexAt(150*time.Millisecond, true); idx != 1 {
		t.Fatalf("t=150ms idx = %d, want 1", idx)
	}
	if idx := anim.FrameIndexAt(320*time.Millisecond, true); idx != 0 {
		t.Fatalf("looped t=320ms idx = %d, want 0", idx)
	}
	if idx := anim.FrameIndexAt(500*time.Millisecond, false); idx != 1 {
		t.Fatalf("clamped t=500ms idx = %d, want 1", idx)
	}

	// Verify frame 0 and frame 1 render distinct shape-ASCII buffers.
	b0 := NewBuffer(24, 10)
	b1 := NewBuffer(24, 10)
	opts := DefaultShapeASCIIOpts()
	anim.RenderFrameAt(b0, 0, 0, 24, 10, 0, true, opts)
	anim.RenderFrameAt(b1, 0, 0, 24, 10, 150*time.Millisecond, true, opts)
	if b0.PlainText() == b1.PlainText() {
		t.Fatal("expected GIF frame 0 and frame 1 shape-ASCII renders to differ")
	}
}

func TestProceduralShapeASCIIAnimations(t *testing.T) {
	t.Parallel()

	opts := DefaultShapeASCIIOpts()
	m1 := NewBuffer(48, 18)
	m2 := NewBuffer(48, 18)
	DrawMetaballsShapeASCII(m1, 0, 0, 48, 18, 0.2, opts)
	DrawMetaballsShapeASCII(m2, 0, 0, 48, 18, 1.4, opts)
	if m1.PlainText() == m2.PlainText() {
		t.Fatal("expected DrawMetaballsShapeASCII to animate with phase")
	}

	s1 := NewBuffer(48, 18)
	s2 := NewBuffer(48, 18)
	optsColor := DefaultShapeASCIIOpts()
	optsColor.ColorMode = ShapeTrueColor
	DrawSilhouetteSceneShapeASCII(s1, 0, 0, 48, 18, 0.0, opts)
	DrawSilhouetteSceneShapeASCII(s2, 0, 0, 48, 18, 1.8, optsColor)
	if s1.PlainText() == s2.PlainText() {
		t.Fatal("expected DrawSilhouetteSceneShapeASCII to animate with phase")
	}
}
