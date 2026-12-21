package term

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMemoryBackendLifecycleAndEvents(t *testing.T) {
	t.Parallel()

	var _ Backend = (*MemoryBackend)(nil)

	caps := Caps{IsTTY: true, ReducedMotion: true}
	mb := NewMemoryBackend(100, 40, caps)

	if mb.Caps() != caps {
		t.Fatalf("Caps() = %+v, want %+v", mb.Caps(), caps)
	}
	w, h, err := mb.Size()
	if err != nil || w != 100 || h != 40 {
		t.Fatalf("Size() = (%d, %d, %v), want (100, 40, nil)", w, h, err)
	}

	if err := mb.Enter(); err != nil {
		t.Fatalf("Enter() error: %v", err)
	}
	if !mb.Entered() {
		t.Fatalf("expected Entered() == true")
	}

	if err := mb.SetAltScreen(true); err != nil {
		t.Fatalf("SetAltScreen: %v", err)
	}
	if err := mb.SetMouseMode(MouseDrag); err != nil {
		t.Fatalf("SetMouseMode: %v", err)
	}
	if err := mb.SetBracketedPaste(true); err != nil {
		t.Fatalf("SetBracketedPaste: %v", err)
	}
	if err := mb.SetCursorVisible(false); err != nil {
		t.Fatalf("SetCursorVisible: %v", err)
	}
	if !mb.AltScreen() || mb.MouseMode() != MouseDrag || !mb.BracketedPaste() || mb.CursorVisible() {
		t.Fatalf("mode flags mismatch: alt=%v mouse=%v paste=%v cursor=%v",
			mb.AltScreen(), mb.MouseMode(), mb.BracketedPaste(), mb.CursorVisible())
	}

	if n, err := mb.Write([]byte("hello pulse")); err != nil || n != 11 {
		t.Fatalf("Write() = (%d, %v), want (11, nil)", n, err)
	}
	if got := mb.OutputString(); got != "hello pulse" {
		t.Fatalf("OutputString() = %q, want %q", got, "hello pulse")
	}
	mb.ResetOutput()
	if got := mb.OutputString(); got != "" {
		t.Fatalf("OutputString() after reset = %q, want empty", got)
	}

	// Inject typed event, resize, and raw encoded input.
	mb.PushEvent(KeyEvent{Key: KeyEnter})
	mb.Resize(120, 50)
	mb.PushInput([]byte("\x1b[1;5A\x1b[200~clip\x1b[201~"))
	mb.Close()

	w, h, err = mb.Size()
	if err != nil || w != 120 || h != 50 {
		t.Fatalf("Size() after Resize = (%d, %d, %v), want (120, 50, nil)", w, h, err)
	}

	want := []Event{
		KeyEvent{Key: KeyEnter},
		ResizeEvent{Width: 120, Height: 50},
		KeyEvent{Key: KeyUp, Mod: ModCtrl},
		PasteEvent{Text: "clip"},
	}

	ctx := context.Background()
	for i, wEv := range want {
		got, err := mb.ReadEvent(ctx)
		if err != nil {
			t.Fatalf("ReadEvent[%d] unexpected err: %v", i, err)
		}
		if got != wEv {
			t.Fatalf("ReadEvent[%d] = %#v, want %#v", i, got, wEv)
		}
	}

	if _, err := mb.ReadEvent(ctx); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadEvent after Close = %v, want io.EOF", err)
	}

	// Exit resets state and is idempotent.
	if err := mb.Exit(); err != nil {
		t.Fatalf("Exit() err: %v", err)
	}
	if err := mb.Exit(); err != nil {
		t.Fatalf("second Exit() err: %v", err)
	}
	if mb.Entered() || mb.AltScreen() || mb.MouseMode() != MouseOff || mb.BracketedPaste() || !mb.CursorVisible() {
		t.Fatalf("Exit did not reset MemoryBackend modes")
	}
}

func TestMemoryBackendContextCancel(t *testing.T) {
	t.Parallel()

	mb := NewMemoryBackend(80, 24)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := mb.ReadEvent(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ReadEvent err = %v, want DeadlineExceeded", err)
	}
}

func TestMemoryBackendConcurrentPushRead(t *testing.T) {
	t.Parallel()

	mb := NewMemoryBackend(80, 24)
	const total = 200

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < total; i++ {
			mb.PushEvent(KeyEvent{Key: KeyRune, Rune: 'a'})
		}
		mb.Close()
	}()

	count := 0
	for {
		ev, err := mb.ReadEvent(context.Background())
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ev != (KeyEvent{Key: KeyRune, Rune: 'a'}) {
			t.Fatalf("unexpected event: %#v", ev)
		}
		count++
	}
	wg.Wait()
	if count != total {
		t.Fatalf("read %d events, want %d", count, total)
	}
}

func TestTTYBackendModesIdempotentExitAndInput(t *testing.T) {
	t.Parallel()

	var _ Backend = (*TTYBackend)(nil)

	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	var out bytes.Buffer
	b := NewTTYBackend(
		WithIO(pr, &out),
		WithEscapeTimeout(15*time.Millisecond),
		WithSignalRestore(false),
		WithCaps(Caps{IsTTY: true}),
	)

	if err := b.Enter(); err != nil {
		t.Fatalf("Enter() err: %v", err)
	}
	// Re-entering is a no-op.
	if err := b.Enter(); err != nil {
		t.Fatalf("second Enter() err: %v", err)
	}

	if err := b.SetAltScreen(true); err != nil {
		t.Fatalf("SetAltScreen: %v", err)
	}
	if err := b.SetMouseMode(MouseClick); err != nil {
		t.Fatalf("SetMouseMode: %v", err)
	}
	if err := b.SetBracketedPaste(true); err != nil {
		t.Fatalf("SetBracketedPaste: %v", err)
	}
	if err := b.SetCursorVisible(false); err != nil {
		t.Fatalf("SetCursorVisible: %v", err)
	}

	// Send split arrow + lone ESC to verify streaming pump + escape timeout.
	go func() {
		_, _ = pw.Write([]byte("\x1b["))
		time.Sleep(5 * time.Millisecond)
		_, _ = pw.Write([]byte("A"))
		_, _ = pw.Write([]byte("\x1b"))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	ev1, err := b.ReadEvent(ctx)
	if err != nil {
		t.Fatalf("ReadEvent 1 err: %v", err)
	}
	if ev1 != (KeyEvent{Key: KeyUp}) {
		t.Fatalf("ev1 = %#v, want KeyUp", ev1)
	}

	ev2, err := b.ReadEvent(ctx)
	if err != nil {
		t.Fatalf("ReadEvent 2 err: %v", err)
	}
	if ev2 != (KeyEvent{Key: KeyEscape}) {
		t.Fatalf("ev2 = %#v, want KeyEscape", ev2)
	}

	if err := b.Exit(); err != nil {
		t.Fatalf("Exit() err: %v", err)
	}
	// Idempotent second Exit writes no extra restore sequences.
	afterFirstExit := out.String()
	if err := b.Exit(); err != nil {
		t.Fatalf("second Exit() err: %v", err)
	}
	if out.String() != afterFirstExit {
		t.Fatalf("second Exit() wrote extra bytes: %q vs %q", out.String(), afterFirstExit)
	}

	// Verify restore sequences were emitted.
	for _, seq := range []string{seqBracketedPasteOff, seqMouseOff, seqCursorShow, seqAltScreenOff} {
		if !strings.Contains(afterFirstExit, seq) {
			t.Errorf("expected restore sequence %q in output %q", seq, afterFirstExit)
		}
	}
}

func TestTTYBackendRecoverRestoresOnPanic(t *testing.T) {
	t.Parallel()

	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()

	var out bytes.Buffer
	b := NewTTYBackend(
		WithIO(pr, &out),
		WithSignalRestore(false),
	)
	if err := b.Enter(); err != nil {
		t.Fatalf("Enter: %v", err)
	}
	_ = b.SetAltScreen(true)
	_ = b.SetCursorVisible(false)

	var caught any
	func() {
		defer func() {
			caught = recover()
		}()
		defer b.Recover()
		panic("boom")
	}()

	if caught != "boom" {
		t.Fatalf("expected panic to be re-panicked, got %v", caught)
	}
	if !strings.Contains(out.String(), seqAltScreenOff) || !strings.Contains(out.String(), seqCursorShow) {
		t.Fatalf("expected restore sequences after panic, got %q", out.String())
	}
}
