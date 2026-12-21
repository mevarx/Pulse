package gfx

import "testing"

func TestCompositorZOrderAndDimBackdrop(t *testing.T) {
	t.Parallel()

	canvas := NewBuffer(12, 6)

	base := NewBuffer(12, 6)
	base.FillRect(0, 0, 12, 6, '.', Style{Fg: RGB(200, 200, 200)})

	// Two layers with the same Z=1 to verify stable ordering (first added below second).
	panelA := NewBuffer(4, 2)
	panelA.FillRect(0, 0, 4, 2, 'A', Style{Fg: RGB(100, 200, 100)})

	panelB := NewBuffer(4, 2)
	panelB.FillRect(0, 0, 4, 2, 'B', Style{Fg: RGB(100, 100, 255)})

	modal := NewBuffer(6, 3)
	modal.DrawBox(0, 0, 6, 3, BorderSingle, Style{Fg: RGB(255, 255, 255)})
	modal.WriteString(1, 1, " OK ", Style{Fg: RGB(255, 220, 0)}.Bold())

	comp := NewCompositor()
	// Add deliberately out of Z order.
	comp.Add(Layer{Buf: modal, X: 3, Y: 2, Z: 10, DimBackdrop: true})
	comp.Add(Layer{Buf: panelA, X: 1, Y: 1, Z: 1})
	comp.Add(Layer{Buf: panelB, X: 2, Y: 1, Z: 1})
	comp.Add(Layer{Buf: base, X: 0, Y: 0, Z: 0})

	comp.Compose(canvas)

	// Base cell outside panels/modal is dimmed by modal's DimBackdrop.
	if c := canvas.At(0, 0); c.Rune != '.' || c.Style.Attrs&AttrDim == 0 {
		t.Errorf("backdrop (0,0) = %+v, want dimmed '.'", c)
	}
	// Panel A visible at (1,1) and dimmed; Panel B overwrote Panel A at (2,1) (stable Z=1) and is dimmed.
	if c := canvas.At(1, 1); c.Rune != 'A' || c.Style.Attrs&AttrDim == 0 {
		t.Errorf("panelA (1,1) = %+v, want dimmed 'A'", c)
	}
	if c := canvas.At(2, 1); c.Rune != 'B' || c.Style.Attrs&AttrDim == 0 {
		t.Errorf("panelB (2,1) = %+v, want dimmed 'B'", c)
	}
	// Modal itself is NOT dimmed!
	if c := canvas.At(3, 2); c.Rune != '┌' || c.Style.Attrs&AttrDim != 0 {
		t.Errorf("modal corner (3,2) = %+v, want undimmed '┌'", c)
	}
	if c := canvas.At(5, 3); c.Rune != 'O' || c.Style.Attrs&AttrDim != 0 || c.Style.Attrs&AttrBold == 0 {
		t.Errorf("modal text (5,3) = %+v, want bold undimmed 'O'", c)
	}
}

func TestCompositorClippingAndWideRunes(t *testing.T) {
	t.Parallel()

	canvas := NewBuffer(6, 3)
	canvas.FillRect(0, 0, 6, 3, '.', Style{})

	// Layer containing wide runes placed partially off left and right edges.
	layer := NewBuffer(8, 2)
	layer.WriteString(0, 0, "日本語!", Style{Fg: RGB(255, 128, 0)})
	layer.WriteString(0, 1, "ABCDEFGH", Style{Fg: RGB(0, 255, 128)})

	comp := NewCompositor()
	// Offset X = -1 clips the lead half of '日' (src x=0); src x=1 is continuation of '日' -> dst x=0 becomes space!
	// src x=2..3 is '本' -> dst x=1..2
	// src x=4..5 is '語' -> dst x=3..4
	// src x=6 is '!' -> dst x=5
	comp.Add(Layer{Buf: layer, X: -1, Y: 0, Z: 1})
	comp.Compose(canvas)

	if got := canvas.At(0, 0); got.Rune != ' ' || got.Width != 1 {
		t.Errorf("left-clipped wide rune at (0,0) = %+v, want space width 1", got)
	}
	if got := canvas.PlainText(); got != " 本語!\nBCDEFG\n......" {
		t.Errorf("PlainText() =\n%q\nwant:\n%q", got, " 本語!\nBCDEFG\n......")
	}

	// Verify right-edge clipping of a wide rune does not leave broken cell.
	comp.Reset()
	canvas.Clear(Style{})
	comp.Add(Layer{Buf: layer, X: 5, Y: 0, Z: 1}) // '日' at dst x=5 (right edge)
	comp.Compose(canvas)
	if got := canvas.At(5, 0); got.Rune != ' ' || got.Width != 1 {
		t.Errorf("right-clipped wide rune at (5,0) = %+v, want space width 1", got)
	}
}

func TestCenterRect(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name                         string
		cw, ch, mw, mh               int
		wantX, wantY, wantW, wantH   int
	}{
		{"normal_even", 80, 24, 40, 10, 20, 7, 40, 10},
		{"normal_odd", 81, 25, 40, 10, 20, 7, 40, 10},
		{"oversized_both", 40, 20, 80, 30, 0, 0, 40, 20},
		{"oversized_width_only", 30, 24, 50, 10, 0, 7, 30, 10},
		{"oversized_height_only", 80, 10, 40, 20, 20, 0, 40, 10},
		{"exact_fit", 40, 20, 40, 20, 0, 0, 40, 20},
		{"zero_canvas", 0, 0, 40, 20, 0, 0, 0, 0},
		{"negative_inputs", -5, 10, -2, 20, 0, 0, 0, 10},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			x, y, w, h := CenterRect(tc.cw, tc.ch, tc.mw, tc.mh)
			if x != tc.wantX || y != tc.wantY || w != tc.wantW || h != tc.wantH {
				t.Errorf("CenterRect(%d,%d,%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d)",
					tc.cw, tc.ch, tc.mw, tc.mh, x, y, w, h,
					tc.wantX, tc.wantY, tc.wantW, tc.wantH)
			}
		})
	}
}

func BenchmarkCompositor(b *testing.B) {
	canvas := NewBuffer(120, 40)

	bg := NewBuffer(120, 40)
	bg.FillRect(0, 0, 120, 40, ' ', Style{Fg: RGB(200, 200, 210), Bg: RGB(15, 17, 23)})
	for y := 0; y < 40; y++ {
		bg.WriteString(2, y, "transcript line with some text content", Style{Fg: RGB(210, 215, 225), Bg: RGB(15, 17, 23)})
	}

	sidebar := NewBuffer(32, 40)
	sidebar.DrawBox(0, 0, 32, 40, BorderSingle, Style{Fg: RGB(90, 100, 120), Bg: RGB(20, 22, 30)})

	mx, my, mw, mh := CenterRect(120, 40, 56, 16)
	modal := NewBuffer(mw, mh)
	modal.Clear(Style{Fg: RGB(240, 240, 250), Bg: RGB(28, 32, 44)})
	modal.DrawBox(0, 0, mw, mh, BorderRounded, Style{Fg: RGB(120, 180, 255), Bg: RGB(28, 32, 44)})
	modal.WriteString(2, 2, "Command Palette", Style{Fg: RGB(255, 255, 255), Bg: RGB(28, 32, 44)}.Bold())

	comp := NewCompositor()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		comp.Reset()
		comp.Add(Layer{Buf: bg, X: 0, Y: 0, Z: 0})
		comp.Add(Layer{Buf: sidebar, X: 88, Y: 0, Z: 1})
		comp.Add(Layer{Buf: modal, X: mx, Y: my, Z: 10, DimBackdrop: true})
		comp.Compose(canvas)
	}
}
