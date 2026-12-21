package gfx

import (
	"image"
	"image/color"
	"testing"
)

func TestHalfBlockCanvas(t *testing.T) {
	t.Parallel()

	c := NewHalfBlockCanvas(4, 2) // 4x4 pixels
	if c.Width != 4 || c.Height != 4 {
		t.Fatalf("dimensions = %dx%d, want 4x4", c.Width, c.Height)
	}

	topCol := RGB(255, 80, 40)
	botCol := RGB(20, 40, 120)
	sameCol := RGB(50, 180, 90)

	c.Clear(botCol)
	c.Set(0, 0, topCol)  // cell (0,0): top=topCol, bot=botCol -> '▀'
	c.Set(1, 0, sameCol) // cell (1,0): both=sameCol -> ' '
	c.Set(1, 1, sameCol)
	c.DrawLine(0, 3, 3, 3, topCol)
	c.FillRect(2, 0, 2, 2, sameCol)
	c.FillCircle(2, 2, 1, topCol)

	if got := c.At(0, 0); got != topCol {
		t.Errorf("At(0,0) = %+v, want %+v", got, topCol)
	}
	if got := c.At(-1, 0); got.IsSet() {
		t.Errorf("At(-1,0) should be unset, got %+v", got)
	}

	buf := NewBuffer(6, 4)
	c.Render(buf, 1, 1)

	// Cell (1,1) maps to canvas (0,0): top=topCol, bot=botCol -> '▀'.
	cell0 := buf.At(1, 1)
	if cell0.Rune != '▀' || cell0.Style.Fg != topCol || cell0.Style.Bg != botCol {
		t.Errorf("half-block cell (1,1) = %+v, want '▀' Fg=%+v Bg=%+v", cell0, topCol, botCol)
	}
	// Cell (2,1) maps to canvas (1,0): top==bot==sameCol -> ' ' with Bg=sameCol.
	cell1 := buf.At(2, 1)
	if cell1.Rune != ' ' || cell1.Style.Bg != sameCol {
		t.Errorf("solid cell (2,1) = %+v, want ' ' Bg=%+v", cell1, sameCol)
	}

	// Clipping with negative offset does not panic and clips cleanly.
	small := NewBuffer(2, 1)
	c.Render(small, -1, -1)
	if small.At(0, 0).Rune == 0 {
		t.Error("expected clipped render to write valid rune at (0,0)")
	}

	// Resize preserves top-left pixel.
	c.Resize(6, 3)
	if c.Width != 6 || c.Height != 6 || c.At(0, 0) != topCol {
		t.Errorf("Resize failed: %dx%d At(0,0)=%+v", c.Width, c.Height, c.At(0, 0))
	}
}

func TestBrailleCanvasDotBitsAndPrimitives(t *testing.T) {
	t.Parallel()

	// Verify exact Unicode Braille dot bitmask for every sub-cell position.
	dotCases := []struct {
		px, py int
		want   rune
	}{
		{0, 0, 0x2800 | 0x01},
		{0, 1, 0x2800 | 0x02},
		{0, 2, 0x2800 | 0x04},
		{1, 0, 0x2800 | 0x08},
		{1, 1, 0x2800 | 0x10},
		{1, 2, 0x2800 | 0x20},
		{0, 3, 0x2800 | 0x40},
		{1, 3, 0x2800 | 0x80},
	}

	bc := NewBrailleCanvas(1, 1)
	buf := NewBuffer(1, 1)
	for _, tc := range dotCases {
		bc.Clear()
		bc.Set(tc.px, tc.py, true)
		if !bc.At(tc.px, tc.py) {
			t.Errorf("At(%d,%d) = false after Set(true)", tc.px, tc.py)
		}
		bc.Render(buf, 0, 0, Style{})
		if got := buf.At(0, 0).Rune; got != tc.want {
			t.Errorf("Braille dot (%d,%d) = %U, want %U", tc.px, tc.py, got, tc.want)
		}
	}

	// All 8 dots enabled -> 0x28FF ('⣿').
	bc.Clear()
	for py := 0; py < 4; py++ {
		for px := 0; px < 2; px++ {
			bc.Set(px, py, true)
		}
	}
	bc.Render(buf, 0, 0, Style{})
	if got := buf.At(0, 0).Rune; got != 0x28FF {
		t.Errorf("all 8 dots = %U, want U+28FF", got)
	}

	// Test DrawLine, DrawCircle, DrawPolyline, SetColor, Resize, and clipping.
	bc2 := NewBrailleCanvas(10, 6) // 20x24 dots
	accent := RGB(120, 200, 255)
	bc2.DrawLine(0, 0, 19, 23)
	bc2.DrawCircle(10, 12, 5)
	bc2.DrawPolyline([][2]int{{0, 12}, {6, 4}, {14, 18}, {19, 12}})
	bc2.SetColor(0, 0, accent)

	if !bc2.At(0, 0) || !bc2.At(19, 23) || !bc2.At(15, 12) {
		t.Error("expected endpoints/circle dots to be set")
	}

	out := NewBuffer(8, 5)
	bc2.Render(out, 1, 1, Style{Fg: RGB(200, 200, 200)})
	if got := out.At(1, 1).Style.Fg; got != accent {
		t.Errorf("SetColor cell Fg = %+v, want %+v", got, accent)
	}

	bc2.Resize(4, 3)
	if bc2.Width != 8 || bc2.Height != 12 || !bc2.At(0, 0) {
		t.Errorf("Braille Resize failed: %dx%d At(0,0)=%v", bc2.Width, bc2.Height, bc2.At(0, 0))
	}
}

func TestQuadCanvasAll16Quadrants(t *testing.T) {
	t.Parallel()

	wantRunes := []rune(" ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█")
	q := NewQuadCanvas(1, 1)
	buf := NewBuffer(1, 1)

	for mask := 0; mask < 16; mask++ {
		q.Clear()
		q.Set(0, 0, mask&1 != 0)
		q.Set(1, 0, mask&2 != 0)
		q.Set(0, 1, mask&4 != 0)
		q.Set(1, 1, mask&8 != 0)
		q.Render(buf, 0, 0, Style{Fg: RGB(240, 240, 240)})
		if got := buf.At(0, 0).Rune; got != wantRunes[mask] {
			t.Errorf("quad mask %04b = %q (%U), want %q (%U)", mask, got, got, wantRunes[mask], wantRunes[mask])
		}
	}
}

func TestPixelGridFromImage(t *testing.T) {
	t.Parallel()

	// 4x4 synthetic image: left half red, right half blue.
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if x < 2 {
				img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
			}
		}
	}

	// Downsample 4x4 -> 2x2 (area averaging).
	down := FromImage(img, 2, 2)
	if down.At(0, 0) != RGB(200, 0, 0) || down.At(1, 0) != RGB(0, 0, 200) {
		t.Errorf("downsampled colors = %+v, %+v", down.At(0, 0), down.At(1, 0))
	}

	// Downsample 4x4 -> 1x1 -> averages red + blue to (100, 0, 100).
	avg := FromImage(img, 1, 1)
	if got := avg.At(0, 0); got != RGB(100, 0, 100) {
		t.Errorf("1x1 area average = %+v, want RGB(100,0,100)", got)
	}

	// Upsample 4x4 -> 8x8 (bilinear).
	up := FromImage(img, 8, 8)
	if up.Width != 8 || up.Height != 8 {
		t.Fatalf("upsampled size = %dx%d, want 8x8", up.Width, up.Height)
	}
	if up.At(0, 0).R < 180 || up.At(7, 7).B < 180 {
		t.Errorf("upsampled endpoints wrong: TL=%+v BR=%+v", up.At(0, 0), up.At(7, 7))
	}
}

func BenchmarkHalfBlockRender(b *testing.B) {
	c := NewHalfBlockCanvas(80, 24)
	for py := 0; py < c.Height; py++ {
		for px := 0; px < c.Width; px++ {
			c.Set(px, py, RGB(uint8(px*3), uint8(py*5), 140))
		}
	}
	dst := NewBuffer(80, 24)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Render(dst, 0, 0)
	}
}

func BenchmarkBrailleRender(b *testing.B) {
	bc := NewBrailleCanvas(80, 24)
	bc.DrawCircle(80, 48, 36)
	bc.DrawLine(0, 0, 159, 95)
	dst := NewBuffer(80, 24)
	st := Style{Fg: RGB(140, 210, 255), Bg: RGB(12, 16, 24)}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bc.Render(dst, 0, 0, st)
	}
}
