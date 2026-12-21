package gfx

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// applyANSI replays ANSI CUP/SGR/sync output emitted by Diff onto a Buffer
// so tests can verify exact visual and style reconstruction.
func applyANSI(t *testing.T, buf *Buffer, data []byte) (syncStarts, syncEnds int) {
	t.Helper()
	cx, cy := 0, 0
	var st Style

	i := 0
	for i < len(data) {
		if data[i] == '\x1b' && i+1 < len(data) && data[i+1] == '[' {
			// Parse CSI sequence.
			j := i + 2
			for j < len(data) && (data[j] < 0x40 || data[j] > 0x7E) {
				j++
			}
			if j >= len(data) {
				t.Fatalf("unterminated CSI sequence at offset %d", i)
			}
			params := string(data[i+2 : j])
			final := data[j]
			i = j + 1

			switch final {
			case 'h':
				if params == "?2026" {
					syncStarts++
				}
			case 'l':
				if params == "?2026" {
					syncEnds++
				}
			case 'H':
				if params == "" {
					cx, cy = 0, 0
				} else {
					parts := strings.Split(params, ";")
					if len(parts) != 2 {
						t.Fatalf("unexpected CUP params %q", params)
					}
					row, err1 := strconv.Atoi(parts[0])
					col, err2 := strconv.Atoi(parts[1])
					if err1 != nil || err2 != nil {
						t.Fatalf("invalid CUP params %q", params)
					}
					cy = row - 1
					cx = col - 1
				}
			case 'm':
				st = applySGR(t, st, params)
			default:
				t.Fatalf("unexpected CSI final byte %q with params %q", final, params)
			}
			continue
		}

		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			t.Fatalf("invalid UTF-8 byte at offset %d", i)
		}
		i += size
		buf.Set(cx, cy, r, st)
		cx += RuneWidth(r)
	}
	return syncStarts, syncEnds
}

func applySGR(t *testing.T, st Style, params string) Style {
	t.Helper()
	if params == "" || params == "0" {
		return Style{}
	}
	parts := strings.Split(params, ";")
	nums := make([]int, len(parts))
	for i, p := range parts {
		if p == "" {
			nums[i] = 0
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			t.Fatalf("invalid SGR param %q in %q", p, params)
		}
		nums[i] = n
	}

	for i := 0; i < len(nums); i++ {
		n := nums[i]
		switch {
		case n == 0:
			st = Style{}
		case n == 1:
			st.Attrs |= AttrBold
		case n == 2:
			st.Attrs |= AttrDim
		case n == 3:
			st.Attrs |= AttrItalic
		case n == 4:
			st.Attrs |= AttrUnderline
		case n == 5:
			st.Attrs |= AttrBlink
		case n == 7:
			st.Attrs |= AttrReverse
		case n == 9:
			st.Attrs |= AttrStrike
		case n == 22:
			st.Attrs &^= AttrBold | AttrDim
		case n == 23:
			st.Attrs &^= AttrItalic
		case n == 24:
			st.Attrs &^= AttrUnderline
		case n == 25:
			st.Attrs &^= AttrBlink
		case n == 27:
			st.Attrs &^= AttrReverse
		case n == 29:
			st.Attrs &^= AttrStrike
		case n >= 30 && n <= 37:
			st.Fg = ANSI16(uint8(n - 30))
		case n >= 90 && n <= 97:
			st.Fg = ANSI16(uint8(n - 90 + 8))
		case n == 39:
			st.Fg = Color{}
		case n >= 40 && n <= 47:
			st.Bg = ANSI16(uint8(n - 40))
		case n >= 100 && n <= 107:
			st.Bg = ANSI16(uint8(n - 100 + 8))
		case n == 49:
			st.Bg = Color{}
		case n == 38 || n == 48:
			isBg := n == 48
			if i+1 >= len(nums) {
				t.Fatalf("truncated extended color SGR in %q", params)
			}
			var c Color
			switch nums[i+1] {
			case 5:
				if i+2 >= len(nums) {
					t.Fatalf("truncated 256-color SGR in %q", params)
				}
				c = ANSI256(uint8(nums[i+2]))
				i += 2
			case 2:
				if i+4 >= len(nums) {
					t.Fatalf("truncated RGB SGR in %q", params)
				}
				c = RGB(uint8(nums[i+2]), uint8(nums[i+3]), uint8(nums[i+4]))
				i += 4
			default:
				t.Fatalf("unknown extended color mode %d in %q", nums[i+1], params)
			}
			if isBg {
				st.Bg = c
			} else {
				st.Fg = c
			}
		default:
			t.Fatalf("unhandled SGR code %d in %q", n, params)
		}
	}
	return st
}

func assertBuffersEqual(t *testing.T, got, want *Buffer) {
	t.Helper()
	if got.Width != want.Width || got.Height != want.Height {
		t.Fatalf("size mismatch: got %dx%d, want %dx%d", got.Width, got.Height, want.Width, want.Height)
	}
	for y := 0; y < want.Height; y++ {
		for x := 0; x < want.Width; x++ {
			gc := got.At(x, y)
			wc := want.At(x, y)
			if gc != wc {
				t.Fatalf("cell (%d,%d) mismatch:\n got: %+v\nwant: %+v", x, y, gc, wc)
			}
		}
	}
}

func TestDiffFullFrameAndIncrementalReconstruction(t *testing.T) {
	t.Parallel()

	opts := DiffOpts{SyncOutput: true, TrueColor: true}

	// Frame 1: mixed styles, ANSI16, ANSI256, RGB, CJK, emoji.
	f1 := NewBuffer(16, 4)
	f1.DrawBox(0, 0, 16, 4, BorderRounded, Style{Fg: ANSI16(14)})
	f1.WriteString(2, 1, "Pulse 日本語", Style{Fg: RGB(120, 200, 255), Bg: RGB(18, 22, 30)}.Bold())
	f1.WriteString(2, 2, "🚀 ready!", Style{Fg: ANSI256(114)}.Italic().Underline())

	var out bytes.Buffer
	Diff(nil, f1, &out, opts)

	screen := NewBuffer(16, 4)
	starts, ends := applyANSI(t, screen, out.Bytes())
	if starts != 1 || ends != 1 {
		t.Fatalf("sync markers = (%d, %d), want (1, 1)", starts, ends)
	}
	assertBuffersEqual(t, screen, f1)

	// Identical frame produces zero bytes (even with SyncOutput: true).
	out.Reset()
	Diff(f1, f1.Clone(), &out, opts)
	if out.Len() != 0 {
		t.Fatalf("identical diff produced %d bytes (%q), want 0", out.Len(), out.String())
	}

	// Frame 2: overwrite wide runes with narrow, narrow with wide, toggle bold/dim, reset color.
	f2 := f1.Clone()
	f2.WriteString(8, 1, "Go!   ", Style{Fg: RGB(120, 200, 255), Bg: RGB(18, 22, 30)}.Dim())
	f2.WriteString(2, 2, "OK", Style{}.Reverse().Strike())
	f2.Set(5, 2, '✨', Style{Fg: ANSI16(3), Bg: ANSI16(4)})
	f2.DimRect(0, 0, 16, 1)

	out.Reset()
	Diff(f1, f2, &out, opts)
	starts, ends = applyANSI(t, screen, out.Bytes())
	if starts != 1 || ends != 1 {
		t.Fatalf("incremental sync markers = (%d, %d), want (1, 1)", starts, ends)
	}
	assertBuffersEqual(t, screen, f2)

	// Frame 3: resized buffer triggers a full repaint cleanly.
	f3 := NewBuffer(10, 3)
	f3.WriteString(1, 1, "resized!", Style{Fg: RGB(80, 240, 160)})
	out.Reset()
	Diff(f2, f3, &out, opts)
	screen3 := NewBuffer(10, 3)
	starts, ends = applyANSI(t, screen3, out.Bytes())
	if starts != 1 || ends != 1 {
		t.Fatalf("resized sync markers = (%d, %d), want (1, 1)", starts, ends)
	}
	assertBuffersEqual(t, screen3, f3)
}

func TestDiffMinimalOutputAndCursorSkipping(t *testing.T) {
	t.Parallel()

	prev := NewBuffer(20, 5)
	curr := prev.Clone()
	// Single cell edit at (7, 2) with default style.
	curr.Set(7, 2, 'X', Style{})

	var out bytes.Buffer
	Diff(prev, curr, &out, DiffOpts{TrueColor: true})
	want := "\x1b[3;8HX"
	if got := out.String(); got != want {
		t.Errorf("single-cell diff = %q, want %q", got, want)
	}

	// Contiguous horizontal run skips redundant CUP moves.
	curr2 := prev.Clone()
	curr2.WriteString(4, 1, "hello", Style{Fg: ANSI16(2)}.Bold())
	out.Reset()
	Diff(prev, curr2, &out, DiffOpts{TrueColor: true})
	got := out.String()
	if strings.Count(got, "H") != 1 {
		t.Errorf("expected exactly 1 CUP for contiguous run, got %q", got)
	}
	if !strings.Contains(got, "hello") {
		t.Errorf("expected contiguous text 'hello' in %q", got)
	}

	// Bold -> Dim transition uses 22;2 without re-emitting unchanged Fg.
	prev3 := NewBuffer(4, 1)
	curr3 := NewBuffer(4, 1)
	stBold := Style{Fg: RGB(10, 20, 30)}.Bold()
	stDim := Style{Fg: RGB(10, 20, 30)}.Dim()
	curr3.Set(0, 0, 'A', stBold)
	curr3.Set(1, 0, 'B', stDim)
	out.Reset()
	Diff(prev3, curr3, &out, DiffOpts{TrueColor: true})
	got = out.String()
	if !strings.Contains(got, "\x1b[22;2mB") {
		t.Errorf("expected minimal Bold->Dim delta '\\x1b[22;2mB', got %q", got)
	}
}

func TestDiffNoColorAndANSI256Downgrade(t *testing.T) {
	t.Parallel()

	b1 := NewBuffer(10, 1)
	b1.WriteString(0, 0, "hello", Style{Fg: RGB(255, 80, 40), Bg: RGB(10, 20, 30)}.Bold())
	b1.WriteString(5, 0, "world", Style{Fg: ANSI16(1), Bg: ANSI256(200)})

	// NoColor strips all color SGR codes while retaining AttrBold.
	var out bytes.Buffer
	Diff(nil, b1, &out, DiffOpts{NoColor: true, TrueColor: true})
	s := out.String()
	for _, forbidden := range []string{"38;", "48;", ";31", "[31", ";39", "[39"} {
		if strings.Contains(s, forbidden) {
			t.Errorf("NoColor output unexpectedly contained %q in %q", forbidden, s)
		}
	}
	if !strings.Contains(s, "\x1b[1m") {
		t.Errorf("NoColor output should preserve AttrBold, got %q", s)
	}

	// Color-only change in NoColor mode emits zero bytes!
	b2 := b1.Clone()
	b2.Set(5, 0, 'w', Style{Fg: RGB(0, 255, 0), Bg: RGB(0, 0, 255)})
	out.Reset()
	Diff(b1, b2, &out, DiffOpts{NoColor: true, TrueColor: true})
	if out.Len() != 0 {
		t.Errorf("color-only diff in NoColor mode emitted %q, want empty", out.String())
	}

	// TrueColor: false downgrades RGB to ANSI256 (38;5; / 48;5;).
	out.Reset()
	Diff(nil, b1, &out, DiffOpts{TrueColor: false})
	s = out.String()
	if strings.Contains(s, "38;2;") || strings.Contains(s, "48;2;") {
		t.Errorf("TrueColor=false emitted 24-bit RGB SGR: %q", s)
	}
	if !strings.Contains(s, "38;5;") || !strings.Contains(s, "48;5;") {
		t.Errorf("TrueColor=false did not downgrade RGB to ANSI256: %q", s)
	}
}

func BenchmarkDiffSingleCell(b *testing.B) {
	prev := NewBuffer(120, 40)
	prev.FillRect(0, 0, 120, 40, '.', Style{Fg: RGB(150, 150, 160), Bg: RGB(15, 17, 23)})
	curr := prev.Clone()
	curr.Set(60, 20, 'X', Style{Fg: RGB(255, 200, 50), Bg: RGB(15, 17, 23)}.Bold())

	var dst bytes.Buffer
	dst.Grow(256)
	opts := DiffOpts{SyncOutput: true, TrueColor: true}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst.Reset()
		Diff(prev, curr, &dst, opts)
	}
}

func BenchmarkDiffFullFrame(b *testing.B) {
	curr := NewBuffer(120, 40)
	bg := RGB(15, 17, 23)
	fg1 := RGB(220, 225, 235)
	fg2 := RGB(120, 180, 255)
	for y := 0; y < 40; y++ {
		st := Style{Fg: fg1, Bg: bg}
		if y%2 == 0 {
			st = Style{Fg: fg2, Bg: bg}.Bold()
		}
		curr.WriteString(0, y, strings.Repeat("pulse-frame ", 10), st)
	}

	var dst bytes.Buffer
	dst.Grow(64 * 1024)
	opts := DiffOpts{SyncOutput: true, TrueColor: true}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst.Reset()
		Diff(nil, curr, &dst, opts)
	}
}
