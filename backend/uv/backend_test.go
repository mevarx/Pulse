package uv

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/colorprofile"
	ultraviolet "github.com/charmbracelet/ultraviolet"
	xansi "github.com/charmbracelet/x/ansi"
	xterm "github.com/charmbracelet/x/term"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

// Compile-time assertion in test package as well.
var _ term.Backend = (*UVBackend)(nil)

// mockConsole implements ultraviolet.Console backed by in-memory pipes/buffers
// so UVBackend lifecycle and ReadEvent can be tested deterministically without a TTY.
type mockConsole struct {
	pr *io.PipeReader
	pw *io.PipeWriter

	mu       sync.Mutex
	out      bytes.Buffer
	env      []string
	w, h     int
	rawCount int
	restores int
}

func newMockConsole(w, h int, env []string) *mockConsole {
	pr, pw := io.Pipe()
	return &mockConsole{
		pr:  pr,
		pw:  pw,
		env: env,
		w:   w,
		h:   h,
	}
}

func (m *mockConsole) Read(p []byte) (int, error) { return m.pr.Read(p) }
func (m *mockConsole) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.out.Write(p)
}
func (m *mockConsole) Close() error {
	_ = m.pw.Close()
	return m.pr.Close()
}
func (m *mockConsole) Environ() []string { return m.env }
func (m *mockConsole) Getenv(key string) string {
	v, _ := m.LookupEnv(key)
	return v
}
func (m *mockConsole) LookupEnv(key string) (string, bool) {
	prefix := key + "="
	for _, kv := range m.env {
		if strings.HasPrefix(kv, prefix) {
			return kv[len(prefix):], true
		}
	}
	return "", false
}
func (m *mockConsole) Reader() io.Reader { return m.pr }
func (m *mockConsole) Writer() io.Writer { return m }
func (m *mockConsole) MakeRaw() (*xterm.State, error) {
	m.mu.Lock()
	m.rawCount++
	m.mu.Unlock()
	return nil, nil
}
func (m *mockConsole) Restore() error {
	m.mu.Lock()
	m.restores++
	m.mu.Unlock()
	return nil
}
func (m *mockConsole) GetSize() (int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.w, m.h, nil
}
func (m *mockConsole) GetWinsize() (*ultraviolet.Winsize, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return &ultraviolet.Winsize{Col: uint16(m.w), Row: uint16(m.h)}, nil
}
func (m *mockConsole) OutputString() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.out.String()
}

func TestTranslateKeyPressEvents(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		in      ultraviolet.KeyPressEvent
		want    term.KeyEvent
		wantStr string
	}{
		{
			name:    "plain_rune",
			in:      ultraviolet.KeyPressEvent{Code: 'a', Text: "a"},
			want:    term.KeyEvent{Key: term.KeyRune, Rune: 'a'},
			wantStr: "a",
		},
		{
			name:    "shifted_uppercase",
			in:      ultraviolet.KeyPressEvent{Code: 'a', ShiftedCode: 'A', Text: "A", Mod: ultraviolet.ModShift},
			want:    term.KeyEvent{Key: term.KeyRune, Rune: 'A'},
			wantStr: "A",
		},
		{
			name:    "space",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeySpace, Text: " "},
			want:    term.KeyEvent{Key: term.KeyRune, Rune: ' '},
			wantStr: "space",
		},
		{
			name:    "ctrl_c",
			in:      ultraviolet.KeyPressEvent{Code: 'c', Mod: ultraviolet.ModCtrl},
			want:    term.KeyEvent{Key: term.KeyRune, Rune: 'c', Mod: term.ModCtrl},
			wantStr: "ctrl+c",
		},
		{
			name:    "alt_p",
			in:      ultraviolet.KeyPressEvent{Code: 'p', Mod: ultraviolet.ModAlt},
			want:    term.KeyEvent{Key: term.KeyRune, Rune: 'p', Mod: term.ModAlt},
			wantStr: "alt+p",
		},
		{
			name:    "ctrl_alt_shift_k",
			in:      ultraviolet.KeyPressEvent{Code: 'k', Mod: ultraviolet.ModCtrl | ultraviolet.ModAlt | ultraviolet.ModShift},
			want:    term.KeyEvent{Key: term.KeyRune, Rune: 'k', Mod: term.ModCtrl | term.ModAlt | term.ModShift},
			wantStr: "ctrl+alt+shift+k",
		},
		{
			name:    "enter",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnter},
			want:    term.KeyEvent{Key: term.KeyEnter},
			wantStr: "enter",
		},
		{
			name:    "tab",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyTab},
			want:    term.KeyEvent{Key: term.KeyTab},
			wantStr: "tab",
		},
		{
			name:    "shift_tab_backtab",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyTab, Mod: ultraviolet.ModShift},
			want:    term.KeyEvent{Key: term.KeyBackTab, Mod: term.ModShift},
			wantStr: "shift+tab",
		},
		{
			name:    "backspace",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyBackspace},
			want:    term.KeyEvent{Key: term.KeyBackspace},
			wantStr: "backspace",
		},
		{
			name:    "escape",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEscape},
			want:    term.KeyEvent{Key: term.KeyEscape},
			wantStr: "esc",
		},
		{
			name:    "arrows_and_nav",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyPgUp, Mod: ultraviolet.ModCtrl},
			want:    term.KeyEvent{Key: term.KeyPgUp, Mod: term.ModCtrl},
			wantStr: "ctrl+pgup",
		},
		{
			name:    "up",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyUp},
			want:    term.KeyEvent{Key: term.KeyUp},
			wantStr: "up",
		},
		{
			name:    "down",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyDown},
			want:    term.KeyEvent{Key: term.KeyDown},
			wantStr: "down",
		},
		{
			name:    "left",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyLeft},
			want:    term.KeyEvent{Key: term.KeyLeft},
			wantStr: "left",
		},
		{
			name:    "right",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyRight},
			want:    term.KeyEvent{Key: term.KeyRight},
			wantStr: "right",
		},
		{
			name:    "home",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyHome},
			want:    term.KeyEvent{Key: term.KeyHome},
			wantStr: "home",
		},
		{
			name:    "end",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyEnd},
			want:    term.KeyEvent{Key: term.KeyEnd},
			wantStr: "end",
		},
		{
			name:    "pgdn",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyPgDown},
			want:    term.KeyEvent{Key: term.KeyPgDn},
			wantStr: "pgdn",
		},
		{
			name:    "insert",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyInsert},
			want:    term.KeyEvent{Key: term.KeyInsert},
			wantStr: "insert",
		},
		{
			name:    "delete",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyDelete},
			want:    term.KeyEvent{Key: term.KeyDelete},
			wantStr: "delete",
		},
		{
			name:    "f1",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyF1},
			want:    term.KeyEvent{Key: term.KeyF1},
			wantStr: "f1",
		},
		{
			name:    "f12_alt",
			in:      ultraviolet.KeyPressEvent{Code: ultraviolet.KeyF12, Mod: ultraviolet.ModAlt},
			want:    term.KeyEvent{Key: term.KeyF12, Mod: term.ModAlt},
			wantStr: "alt+f12",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ev, ok := TranslateEvent(tc.in)
			if !ok {
				t.Fatalf("TranslateEvent(%+v) returned ok=false", tc.in)
			}
			got, ok := ev.(term.KeyEvent)
			if !ok {
				t.Fatalf("expected term.KeyEvent, got %T", ev)
			}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if got.String() != tc.wantStr {
				t.Errorf("String() = %q, want %q", got.String(), tc.wantStr)
			}
		})
	}
}

func TestTranslateMousePasteResizeFocus(t *testing.T) {
	t.Parallel()

	t.Run("mouse_click", func(t *testing.T) {
		t.Parallel()
		ev, ok := TranslateEvent(ultraviolet.MouseClickEvent{
			X: 12, Y: 5, Button: ultraviolet.MouseLeft, Mod: ultraviolet.ModCtrl,
		})
		if !ok {
			t.Fatal("expected ok=true")
		}
		want := term.MouseEvent{
			X: 12, Y: 5, Button: term.MouseButtonLeft, Action: term.MouseActionPress, Mod: term.ModCtrl,
		}
		if ev != want {
			t.Errorf("got %+v, want %+v", ev, want)
		}
	})

	t.Run("mouse_release", func(t *testing.T) {
		t.Parallel()
		ev, ok := TranslateEvent(ultraviolet.MouseReleaseEvent{
			X: 3, Y: 4, Button: ultraviolet.MouseRight,
		})
		if !ok {
			t.Fatal("expected ok=true")
		}
		want := term.MouseEvent{
			X: 3, Y: 4, Button: term.MouseButtonRight, Action: term.MouseActionRelease,
		}
		if ev != want {
			t.Errorf("got %+v, want %+v", ev, want)
		}
	})

	t.Run("mouse_wheel", func(t *testing.T) {
		t.Parallel()
		ev, ok := TranslateEvent(ultraviolet.MouseWheelEvent{
			X: 8, Y: 9, Button: ultraviolet.MouseWheelDown,
		})
		if !ok {
			t.Fatal("expected ok=true")
		}
		want := term.MouseEvent{
			X: 8, Y: 9, Button: term.MouseButtonWheelDown, Action: term.MouseActionWheel,
		}
		if ev != want {
			t.Errorf("got %+v, want %+v", ev, want)
		}
	})

	t.Run("mouse_move_vs_drag", func(t *testing.T) {
		t.Parallel()
		moveEv, ok := TranslateEvent(ultraviolet.MouseMotionEvent{X: 1, Y: 2, Button: ultraviolet.MouseNone})
		if !ok || moveEv != (term.MouseEvent{X: 1, Y: 2, Button: term.MouseButtonNone, Action: term.MouseActionMove}) {
			t.Errorf("move mismatch: %+v ok=%v", moveEv, ok)
		}
		dragEv, ok := TranslateEvent(ultraviolet.MouseMotionEvent{X: 4, Y: 5, Button: ultraviolet.MouseLeft})
		if !ok || dragEv != (term.MouseEvent{X: 4, Y: 5, Button: term.MouseButtonLeft, Action: term.MouseActionDrag}) {
			t.Errorf("drag mismatch: %+v ok=%v", dragEv, ok)
		}
	})

	t.Run("paste", func(t *testing.T) {
		t.Parallel()
		ev, ok := TranslateEvent(ultraviolet.PasteEvent{Content: "hello\nworld"})
		if !ok || ev != (term.PasteEvent{Text: "hello\nworld"}) {
			t.Errorf("paste mismatch: %+v ok=%v", ev, ok)
		}
	})

	t.Run("resize", func(t *testing.T) {
		t.Parallel()
		ev, ok := TranslateEvent(ultraviolet.WindowSizeEvent{Width: 120, Height: 40})
		if !ok || ev != (term.ResizeEvent{Width: 120, Height: 40}) {
			t.Errorf("resize mismatch: %+v ok=%v", ev, ok)
		}
	})

	t.Run("focus_and_blur", func(t *testing.T) {
		t.Parallel()
		foc, ok := TranslateEvent(ultraviolet.FocusEvent{})
		if !ok || foc != (term.FocusEvent{Focused: true}) {
			t.Errorf("focus mismatch: %+v ok=%v", foc, ok)
		}
		blur, ok := TranslateEvent(ultraviolet.BlurEvent{})
		if !ok || blur != (term.FocusEvent{Focused: false}) {
			t.Errorf("blur mismatch: %+v ok=%v", blur, ok)
		}
	})

	t.Run("multi_event_and_ignored", func(t *testing.T) {
		t.Parallel()
		if ev, ok := TranslateEvent(ultraviolet.KeyReleaseEvent{Code: 'a'}); ok || ev != nil {
			t.Errorf("KeyReleaseEvent should be ignored, got %+v ok=%v", ev, ok)
		}
		evs := TranslateEvents(ultraviolet.MultiEvent{
			ultraviolet.FocusEvent{},
			ultraviolet.KeyReleaseEvent{Code: 'x'},
			ultraviolet.WindowSizeEvent{Width: 80, Height: 24},
		})
		if len(evs) != 2 {
			t.Fatalf("len(evs) = %d, want 2: %+v", len(evs), evs)
		}
		if evs[0] != (term.FocusEvent{Focused: true}) || evs[1] != (term.ResizeEvent{Width: 80, Height: 24}) {
			t.Errorf("unexpected MultiEvent output: %+v", evs)
		}
	})
}

func TestUVBackendLifecycleAndReadEvent(t *testing.T) {
	t.Parallel()

	con := newMockConsole(100, 30, []string{"TERM=xterm-256color", "NO_COLOR=1"})
	defer con.Close()

	b := New(WithConsole(con))
	if !b.Caps().NoColor {
		t.Error("expected Caps().NoColor == true from mock console env")
	}

	// ReadEvent before Enter returns term.ErrClosed.
	if _, err := b.ReadEvent(context.Background()); !errors.Is(err, term.ErrClosed) {
		t.Fatalf("ReadEvent before Enter = %v, want term.ErrClosed", err)
	}

	if err := b.Enter(); err != nil {
		t.Fatalf("Enter failed: %v", err)
	}
	// Second Enter is idempotent.
	if err := b.Enter(); err != nil {
		t.Fatalf("second Enter failed: %v", err)
	}

	w, h, err := b.Size()
	if err != nil || w != 100 || h != 30 {
		t.Fatalf("Size() = (%d, %d, %v), want (100, 30, nil)", w, h, err)
	}

	// Mode toggles emit sequences cleanly and are idempotent on repeat calls.
	if err := b.SetAltScreen(true); err != nil {
		t.Fatalf("SetAltScreen(true): %v", err)
	}
	if err := b.SetMouseMode(term.MouseDrag); err != nil {
		t.Fatalf("SetMouseMode(MouseDrag): %v", err)
	}
	if err := b.SetBracketedPaste(true); err != nil {
		t.Fatalf("SetBracketedPaste(true): %v", err)
	}
	if err := b.SetCursorVisible(false); err != nil {
		t.Fatalf("SetCursorVisible(false): %v", err)
	}
	if _, err := b.Write([]byte("ping")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out := con.OutputString()
	if !strings.Contains(out, "ping") {
		t.Errorf("expected written payload in output, got %q", out)
	}

	// Initial WindowSizeEvent is emitted by UV Start(); drain until we receive it or our injected key.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Inject a UV key press directly onto the terminal event channel.
	go func() {
		b.Terminal().SendEvent(ultraviolet.KeyPressEvent{Code: 'q', Text: "q"})
	}()

	var sawResize, sawKey bool
	for !(sawResize && sawKey) {
		ev, err := b.ReadEvent(ctx)
		if err != nil {
			t.Fatalf("ReadEvent failed before receiving expected events: %v", err)
		}
		switch e := ev.(type) {
		case term.ResizeEvent:
			if e.Width == 100 && e.Height == 30 {
				sawResize = true
			}
		case term.KeyEvent:
			if e.String() == "q" {
				sawKey = true
			}
		}
	}

	// Context cancellation on ReadEvent returns context.Canceled promptly.
	cancelCtx, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if _, err := b.ReadEvent(cancelCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ReadEvent = %v, want context.Canceled", err)
	}

	// Exit is idempotent and unblocks subsequent ReadEvent calls.
	if err := b.Exit(); err != nil {
		t.Fatalf("Exit failed: %v", err)
	}
	if err := b.Exit(); err != nil {
		t.Fatalf("second Exit failed: %v", err)
	}
	if _, err := b.ReadEvent(context.Background()); !errors.Is(err, term.ErrClosed) {
		t.Fatalf("ReadEvent after Exit = %v, want term.ErrClosed", err)
	}
}

// buildParityBuffers builds identical 80x24 styled frames in both Pulse's gfx.Buffer
// and Ultraviolet's RenderBuffer for parity testing and benchmarking.
func buildParityBuffers() (*gfx.Buffer, *ultraviolet.RenderBuffer) {
	const w, h = 80, 24

	gbuf := gfx.NewBuffer(w, h)
	ubuf := ultraviolet.NewRenderBuffer(w, h)

	bgGfx := gfx.RGB(15, 17, 23)
	bgCol := color.RGBA{R: 15, G: 17, B: 23, A: 255}
	fgHdrGfx := gfx.RGB(120, 180, 255)
	fgHdrCol := color.RGBA{R: 120, G: 180, B: 255, A: 255}
	fgBodyGfx := gfx.RGB(220, 225, 235)
	fgBodyCol := color.RGBA{R: 220, G: 225, B: 235, A: 255}

	lineText := strings.Repeat("pulse-vs-uv ", 6) + "01234567" // 80 ASCII chars
	for y := 0; y < h; y++ {
		gst := gfx.Style{Fg: fgBodyGfx, Bg: bgGfx}
		ust := ultraviolet.Style{Fg: fgBodyCol, Bg: bgCol}
		if y == 0 || y%4 == 0 {
			gst = gfx.Style{Fg: fgHdrGfx, Bg: bgGfx}.Bold()
			ust = ultraviolet.Style{Fg: fgHdrCol, Bg: bgCol, Attrs: ultraviolet.AttrBold}
		}
		gbuf.WriteString(0, y, lineText, gst)
		for x := 0; x < w; x++ {
			ubuf.SetCell(x, y, &ultraviolet.Cell{
				Content: lineText[x : x+1],
				Width:   1,
				Style:   ust,
			})
		}
	}
	return gbuf, ubuf
}

func TestGfxVsUVRenderParity80x24(t *testing.T) {
	t.Parallel()

	gbuf, ubuf := buildParityBuffers()

	var gfxOut bytes.Buffer
	gfx.Diff(nil, gbuf, &gfxOut, gfx.DiffOpts{TrueColor: true})

	var uvOut bytes.Buffer
	rend := ultraviolet.NewTerminalRenderer(&uvOut, []string{"TERM=xterm-256color", "COLORTERM=truecolor"})
	rend.SetColorProfile(colorprofile.TrueColor)
	rend.SetFullscreen(true)
	rend.SetRelativeCursor(false)
	rend.SetWidthMethod(xansi.WcWidth)
	rend.Resize(80, 24)
	rend.Render(ubuf)
	if err := rend.Flush(); err != nil {
		t.Fatalf("uv Flush failed: %v", err)
	}

	if gfxOut.Len() == 0 {
		t.Fatal("gfx.Diff produced empty output for 80x24 frame")
	}
	if uvOut.Len() == 0 {
		t.Fatal("uv TerminalRenderer produced empty output for 80x24 frame")
	}
	if !bytes.Contains(gfxOut.Bytes(), []byte("pulse-vs-uv")) {
		t.Error("gfx.Diff output missing frame text")
	}
	if !bytes.Contains(uvOut.Bytes(), []byte("pulse-vs-uv")) {
		t.Error("uv TerminalRenderer output missing frame text")
	}
}

func BenchmarkGfxDiff80x24Full(b *testing.B) {
	gbuf, _ := buildParityBuffers()
	var dst bytes.Buffer
	dst.Grow(32 * 1024)
	opts := gfx.DiffOpts{TrueColor: true}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst.Reset()
		gfx.Diff(nil, gbuf, &dst, opts)
	}
}

func BenchmarkUVRender80x24Full(b *testing.B) {
	_, ubuf := buildParityBuffers()
	var dst bytes.Buffer
	dst.Grow(32 * 1024)
	rend := ultraviolet.NewTerminalRenderer(&dst, []string{"TERM=xterm-256color", "COLORTERM=truecolor"})
	rend.SetColorProfile(colorprofile.TrueColor)
	rend.SetFullscreen(true)
	rend.SetRelativeCursor(false)
	rend.Resize(80, 24)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst.Reset()
		rend.Erase()
		rend.Render(ubuf)
		_ = rend.Flush()
	}
}

func BenchmarkGfxDiff80x24SingleCell(b *testing.B) {
	prev, _ := buildParityBuffers()
	curr := prev.Clone()
	curr.Set(40, 12, 'X', gfx.Style{Fg: gfx.RGB(255, 220, 40), Bg: gfx.RGB(15, 17, 23)}.Bold())

	var dst bytes.Buffer
	dst.Grow(256)
	opts := gfx.DiffOpts{TrueColor: true}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst.Reset()
		gfx.Diff(prev, curr, &dst, opts)
	}
}

func BenchmarkUVRender80x24SingleCell(b *testing.B) {
	_, ubuf := buildParityBuffers()
	var dst bytes.Buffer
	dst.Grow(32 * 1024)
	rend := ultraviolet.NewTerminalRenderer(&dst, []string{"TERM=xterm-256color", "COLORTERM=truecolor"})
	rend.SetColorProfile(colorprofile.TrueColor)
	rend.SetFullscreen(true)
	rend.SetRelativeCursor(false)
	rend.Resize(80, 24)
	// Prime the renderer with the initial frame so the benchmark measures a 1-cell diff.
	rend.Render(ubuf)
	_ = rend.Flush()

	cellA := &ultraviolet.Cell{
		Content: "X",
		Width:   1,
		Style:   ultraviolet.Style{Fg: color.RGBA{R: 255, G: 220, B: 40, A: 255}, Bg: color.RGBA{R: 15, G: 17, B: 23, A: 255}, Attrs: ultraviolet.AttrBold},
	}
	cellB := &ultraviolet.Cell{
		Content: "Y",
		Width:   1,
		Style:   ultraviolet.Style{Fg: color.RGBA{R: 255, G: 220, B: 40, A: 255}, Bg: color.RGBA{R: 15, G: 17, B: 23, A: 255}, Attrs: ultraviolet.AttrBold},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dst.Reset()
		if i%2 == 0 {
			ubuf.SetCell(40, 12, cellA)
		} else {
			ubuf.SetCell(40, 12, cellB)
		}
		rend.Render(ubuf)
		_ = rend.Flush()
	}
}
