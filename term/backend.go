package term

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"time"
)

// ErrClosed is returned by ReadEvent after a backend has exited or been closed.
var ErrClosed = errors.New("term: backend closed")

// MouseMode configures terminal mouse event reporting.
type MouseMode uint8

const (
	// MouseOff disables mouse event reporting.
	MouseOff MouseMode = iota
	// MouseClick reports button presses, releases, and wheel events (SGR 1000+1006).
	MouseClick
	// MouseDrag reports clicks, wheel events, and motion while a button is held (SGR 1002+1006).
	MouseDrag
	// MouseAll reports all mouse events including hover motion (SGR 1003+1006).
	MouseAll
)

const (
	seqAltScreenOn       = "\x1b[?1049h"
	seqAltScreenOff      = "\x1b[?1049l"
	seqMouseOff          = "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l"
	seqMouseClick        = "\x1b[?1002l\x1b[?1003l\x1b[?1000h\x1b[?1006h"
	seqMouseDrag         = "\x1b[?1000l\x1b[?1003l\x1b[?1002h\x1b[?1006h"
	seqMouseAll          = "\x1b[?1000l\x1b[?1002l\x1b[?1003h\x1b[?1006h"
	seqBracketedPasteOn  = "\x1b[?2004h"
	seqBracketedPasteOff = "\x1b[?2004l"
	seqCursorShow        = "\x1b[?25h"
	seqCursorHide        = "\x1b[?25l"

	defaultEscapeTimeout = 25 * time.Millisecond
)

// Backend abstracts terminal I/O, modes, sizing, and decoded input events.
type Backend interface {
	Enter() error
	Exit() error
	Size() (int, int, error)
	ReadEvent(ctx context.Context) (Event, error)
	Write(p []byte) (int, error)
	SetAltScreen(bool) error
	SetMouseMode(MouseMode) error
	SetBracketedPaste(bool) error
	SetCursorVisible(bool) error
	Caps() Caps
}

// TTYOption configures a TTYBackend.
type TTYOption func(*TTYBackend)

// WithIO overrides the input reader and output writer used by a TTYBackend.
// When non-*os.File readers/writers are supplied, raw-mode syscalls are skipped
// while escape sequences and input decoding still operate normally.
func WithIO(in io.Reader, out io.Writer) TTYOption {
	return func(b *TTYBackend) {
		b.in = in
		b.out = out
	}
}

// WithEscapeTimeout overrides the duration the input pump waits before flushing
// a lone ESC byte as KeyEscape.
func WithEscapeTimeout(d time.Duration) TTYOption {
	return func(b *TTYBackend) {
		if d > 0 {
			b.escTimeout = d
		}
	}
}

// WithSignalRestore enables or disables automatic terminal restoration on SIGINT.
// It is enabled by default.
func WithSignalRestore(enabled bool) TTYOption {
	return func(b *TTYBackend) {
		b.signalRestore = enabled
	}
}

// WithCaps overrides automatic environment capability detection.
func WithCaps(c Caps) TTYOption {
	return func(b *TTYBackend) {
		b.capsOverride = &c
	}
}

type readChunk struct {
	data []byte
	err  error
}

// TTYBackend is a clean-room terminal backend backed by OS raw mode,
// streaming input decoding, resize notifications, and idempotent restore.
type TTYBackend struct {
	in            io.Reader
	out           io.Writer
	platform      *platformTTY
	caps          Caps
	capsOverride  *Caps
	escTimeout    time.Duration
	signalRestore bool

	mu             sync.Mutex
	writeMu        sync.Mutex
	entered        bool
	altScreen      bool
	mouseMode      MouseMode
	bracketedPaste bool
	cursorHidden   bool

	done     chan struct{}
	eventsCh chan Event
	readErr  error
	sigCh    chan os.Signal
}

// NewTTYBackend constructs a TTYBackend attached to os.Stdin and os.Stdout
// unless overridden via TTYOption.
func NewTTYBackend(opts ...TTYOption) *TTYBackend {
	b := &TTYBackend{
		in:            os.Stdin,
		out:           os.Stdout,
		escTimeout:    defaultEscapeTimeout,
		signalRestore: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(b)
		}
	}

	inFile, _ := b.in.(*os.File)
	outFile, _ := b.out.(*os.File)
	b.platform = newPlatformTTY(inFile, outFile)

	if b.capsOverride != nil {
		b.caps = *b.capsOverride
	} else {
		b.caps = DetectCaps(b.platform.isTTY())
	}
	return b
}

// Caps returns the terminal's detected capabilities.
func (b *TTYBackend) Caps() Caps {
	return b.caps
}

// Enter puts the terminal into raw mode, starts input decoding and resize
// notifications, and arms SIGINT restore. Calling Enter when already entered
// is a no-op.
func (b *TTYBackend) Enter() error {
	b.mu.Lock()
	if b.entered {
		b.mu.Unlock()
		return nil
	}

	if err := b.platform.enterRaw(); err != nil {
		b.mu.Unlock()
		return err
	}

	done := make(chan struct{})
	eventsCh := make(chan Event, 64)
	b.done = done
	b.eventsCh = eventsCh
	b.readErr = nil
	b.entered = true

	if b.signalRestore {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt)
		b.sigCh = sigCh
		go b.watchSignals(sigCh, done)
	}
	b.mu.Unlock()

	rawCh := make(chan readChunk, 8)
	if b.in != nil {
		go b.readLoop(rawCh, done)
	} else {
		close(rawCh)
	}

	resizeCh := make(chan ResizeEvent, 4)
	b.platform.watchResize(func(ev ResizeEvent) {
		select {
		case resizeCh <- ev:
		case <-done:
		default:
			// Drop stale queued resize and keep the latest.
			select {
			case <-resizeCh:
			default:
			}
			select {
			case resizeCh <- ev:
			case <-done:
			default:
			}
		}
	}, done)

	go b.pumpEvents(rawCh, resizeCh, eventsCh, done)
	return nil
}

// Exit idempotently restores terminal modes (bracketed paste, mouse, cursor,
// alt screen) and raw mode, and stops background listeners.
func (b *TTYBackend) Exit() error {
	b.mu.Lock()
	if !b.entered {
		b.mu.Unlock()
		return nil
	}
	b.entered = false

	altScreen := b.altScreen
	mouseMode := b.mouseMode
	bracketedPaste := b.bracketedPaste
	cursorHidden := b.cursorHidden

	b.altScreen = false
	b.mouseMode = MouseOff
	b.bracketedPaste = false
	b.cursorHidden = false

	done := b.done
	sigCh := b.sigCh
	b.sigCh = nil
	b.mu.Unlock()

	if sigCh != nil {
		signal.Stop(sigCh)
	}
	if done != nil {
		close(done)
	}

	var restoreSeq bytes.Buffer
	if bracketedPaste {
		restoreSeq.WriteString(seqBracketedPasteOff)
	}
	if mouseMode != MouseOff {
		restoreSeq.WriteString(seqMouseOff)
	}
	if cursorHidden {
		restoreSeq.WriteString(seqCursorShow)
	}
	if altScreen {
		restoreSeq.WriteString(seqAltScreenOff)
	}

	var writeErr error
	if restoreSeq.Len() > 0 && b.out != nil {
		_, writeErr = b.Write(restoreSeq.Bytes())
	}

	rawErr := b.platform.restore()
	return errors.Join(writeErr, rawErr)
}

// Recover restores the terminal if a panic is in flight and re-panics so the
// stack trace prints cleanly on the restored terminal.
// Usage: defer backend.Recover()
func (b *TTYBackend) Recover() {
	if r := recover(); r != nil {
		_ = b.Exit()
		panic(r)
	}
}

// Size returns the current terminal dimensions in columns and rows.
func (b *TTYBackend) Size() (int, int, error) {
	return b.platform.size()
}

// Write writes raw bytes to the terminal output stream.
func (b *TTYBackend) Write(p []byte) (int, error) {
	if b.out == nil {
		return 0, ErrClosed
	}
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	return b.out.Write(p)
}

// SetAltScreen enables or disables the alternate screen buffer.
func (b *TTYBackend) SetAltScreen(on bool) error {
	b.mu.Lock()
	prev := b.altScreen
	b.altScreen = on
	b.mu.Unlock()

	if prev == on {
		return nil
	}
	seq := seqAltScreenOff
	if on {
		seq = seqAltScreenOn
	}
	_, err := b.Write([]byte(seq))
	return err
}

// SetMouseMode enables or disables SGR mouse reporting.
func (b *TTYBackend) SetMouseMode(mode MouseMode) error {
	b.mu.Lock()
	prev := b.mouseMode
	b.mouseMode = mode
	b.mu.Unlock()

	if prev == mode {
		return nil
	}
	var seq string
	switch mode {
	case MouseClick:
		seq = seqMouseClick
	case MouseDrag:
		seq = seqMouseDrag
	case MouseAll:
		seq = seqMouseAll
	default:
		seq = seqMouseOff
	}
	_, err := b.Write([]byte(seq))
	return err
}

// SetBracketedPaste enables or disables bracketed paste mode.
func (b *TTYBackend) SetBracketedPaste(on bool) error {
	b.mu.Lock()
	prev := b.bracketedPaste
	b.bracketedPaste = on
	b.mu.Unlock()

	if prev == on {
		return nil
	}
	seq := seqBracketedPasteOff
	if on {
		seq = seqBracketedPasteOn
	}
	_, err := b.Write([]byte(seq))
	return err
}

// SetCursorVisible shows or hides the terminal cursor.
func (b *TTYBackend) SetCursorVisible(visible bool) error {
	hidden := !visible
	b.mu.Lock()
	prev := b.cursorHidden
	b.cursorHidden = hidden
	b.mu.Unlock()

	if prev == hidden {
		return nil
	}
	seq := seqCursorShow
	if hidden {
		seq = seqCursorHide
	}
	_, err := b.Write([]byte(seq))
	return err
}

// ReadEvent blocks until the next decoded Event arrives, ctx is canceled,
// or the backend closes.
func (b *TTYBackend) ReadEvent(ctx context.Context) (Event, error) {
	b.mu.Lock()
	eventsCh := b.eventsCh
	entered := b.entered
	b.mu.Unlock()

	if eventsCh == nil {
		if !entered {
			return nil, ErrClosed
		}
		return nil, ErrClosed
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case ev, ok := <-eventsCh:
		if !ok {
			b.mu.Lock()
			err := b.readErr
			b.mu.Unlock()
			if err != nil {
				return nil, err
			}
			return nil, ErrClosed
		}
		return ev, nil
	}
}

func (b *TTYBackend) watchSignals(sigCh <-chan os.Signal, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-sigCh:
		_ = b.Exit()
	}
}

func (b *TTYBackend) readLoop(rawCh chan<- readChunk, done <-chan struct{}) {
	defer close(rawCh)
	var tmp [256]byte
	for {
		n, err := b.in.Read(tmp[:])
		if n > 0 {
			cp := make([]byte, n)
			copy(cp, tmp[:n])
			select {
			case rawCh <- readChunk{data: cp}:
			case <-done:
				return
			}
		}
		if err != nil {
			select {
			case rawCh <- readChunk{err: err}:
			case <-done:
			}
			return
		}
	}
}

func (b *TTYBackend) pumpEvents(
	rawCh <-chan readChunk,
	resizeCh <-chan ResizeEvent,
	eventsCh chan<- Event,
	done <-chan struct{},
) {
	defer close(eventsCh)

	dec := NewInputDecoder()
	var escTimer *time.Timer
	var escC <-chan time.Time

	stopTimer := func() {
		if escTimer != nil {
			if !escTimer.Stop() {
				select {
				case <-escTimer.C:
				default:
				}
			}
			escC = nil
		}
	}
	defer stopTimer()

	resetTimer := func() {
		if escTimer == nil {
			escTimer = time.NewTimer(b.escTimeout)
		} else {
			if !escTimer.Stop() {
				select {
				case <-escTimer.C:
				default:
				}
			}
			escTimer.Reset(b.escTimeout)
		}
		escC = escTimer.C
	}

	emit := func(evs []Event) bool {
		for _, ev := range evs {
			select {
			case eventsCh <- ev:
			case <-done:
				return false
			}
		}
		return true
	}

	for {
		select {
		case <-done:
			return

		case rev := <-resizeCh:
			select {
			case eventsCh <- rev:
			case <-done:
				return
			}

		case <-escC:
			escC = nil
			if !emit(dec.Flush()) {
				return
			}

		case chunk, ok := <-rawCh:
			if !ok {
				emit(dec.Flush())
				return
			}
			if len(chunk.data) > 0 {
				if !emit(dec.Feed(chunk.data)) {
					return
				}
				if dec.Pending() {
					resetTimer()
				} else {
					stopTimer()
				}
			}
			if chunk.err != nil {
				stopTimer()
				emit(dec.Flush())
				b.mu.Lock()
				b.readErr = chunk.err
				b.mu.Unlock()
				return
			}
		}
	}
}

// MemoryBackend is a deterministic headless Backend for unit and integration tests.
// It supports injectable events, simulated resizes, and output capture.
type MemoryBackend struct {
	mu             sync.Mutex
	width          int
	height         int
	caps           Caps
	entered        bool
	closed         bool
	altScreen      bool
	mouseMode      MouseMode
	bracketedPaste bool
	cursorVisible  bool

	out    bytes.Buffer
	queue  []Event
	notify chan struct{}
}

// NewMemoryBackend creates a MemoryBackend with the given initial dimensions.
// If no Caps argument is provided, Caps{IsTTY: true} is used.
func NewMemoryBackend(width, height int, caps ...Caps) *MemoryBackend {
	c := Caps{IsTTY: true}
	if len(caps) > 0 {
		c = caps[0]
	}
	return &MemoryBackend{
		width:         width,
		height:        height,
		caps:          c,
		cursorVisible: true,
		notify:        make(chan struct{}, 1),
	}
}

// Enter marks the headless backend as entered.
func (m *MemoryBackend) Enter() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entered = true
	m.closed = false
	return nil
}

// Exit idempotently resets terminal modes and marks the backend as exited.
func (m *MemoryBackend) Exit() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entered = false
	m.altScreen = false
	m.mouseMode = MouseOff
	m.bracketedPaste = false
	m.cursorVisible = true
	return nil
}

// Close closes the event stream so ReadEvent returns io.EOF once queued events drain.
func (m *MemoryBackend) Close() {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.signal()
}

// Size returns the current simulated terminal width and height.
func (m *MemoryBackend) Size() (int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.width, m.height, nil
}

// Resize updates the simulated dimensions and enqueues a ResizeEvent.
func (m *MemoryBackend) Resize(width, height int) {
	m.mu.Lock()
	m.width = width
	m.height = height
	m.queue = append(m.queue, ResizeEvent{Width: width, Height: height})
	m.mu.Unlock()
	m.signal()
}

// PushEvent appends a single event to the backend's input queue.
func (m *MemoryBackend) PushEvent(ev Event) {
	if ev == nil {
		return
	}
	m.mu.Lock()
	m.queue = append(m.queue, ev)
	m.mu.Unlock()
	m.signal()
}

// PushEvents appends multiple events to the backend's input queue.
func (m *MemoryBackend) PushEvents(evs ...Event) {
	if len(evs) == 0 {
		return
	}
	m.mu.Lock()
	for _, ev := range evs {
		if ev != nil {
			m.queue = append(m.queue, ev)
		}
	}
	m.mu.Unlock()
	m.signal()
}

// PushInput decodes raw terminal input bytes using InputDecoder and enqueues
// all resulting events (including flushing any trailing sequence).
func (m *MemoryBackend) PushInput(p []byte) {
	dec := NewInputDecoder()
	evs := dec.Feed(p)
	evs = append(evs, dec.Flush()...)
	m.PushEvents(evs...)
}

// ReadEvent dequeues the next injected Event, or waits until one arrives,
// ctx is canceled, or Close is called.
func (m *MemoryBackend) ReadEvent(ctx context.Context) (Event, error) {
	for {
		m.mu.Lock()
		if len(m.queue) > 0 {
			ev := m.queue[0]
			copy(m.queue, m.queue[1:])
			m.queue[len(m.queue)-1] = nil
			m.queue = m.queue[:len(m.queue)-1]
			m.mu.Unlock()
			return ev, nil
		}
		closed := m.closed
		m.mu.Unlock()

		if closed {
			return nil, io.EOF
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.notify:
		}
	}
}

// Write appends p to the captured output buffer.
func (m *MemoryBackend) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.out.Write(p)
}

// SetAltScreen records the alt-screen state.
func (m *MemoryBackend) SetAltScreen(on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.altScreen = on
	return nil
}

// SetMouseMode records the mouse reporting mode.
func (m *MemoryBackend) SetMouseMode(mode MouseMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mouseMode = mode
	return nil
}

// SetBracketedPaste records bracketed paste mode.
func (m *MemoryBackend) SetBracketedPaste(on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bracketedPaste = on
	return nil
}

// SetCursorVisible records cursor visibility.
func (m *MemoryBackend) SetCursorVisible(visible bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cursorVisible = visible
	return nil
}

// Caps returns the backend's configured capabilities.
func (m *MemoryBackend) Caps() Caps {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.caps
}

// SetCaps updates the backend's capabilities.
func (m *MemoryBackend) SetCaps(c Caps) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.caps = c
}

// Output returns a copy of all bytes written to the backend.
func (m *MemoryBackend) Output() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, m.out.Len())
	copy(cp, m.out.Bytes())
	return cp
}

// OutputString returns all captured output as a string.
func (m *MemoryBackend) OutputString() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.out.String()
}

// ResetOutput clears the captured output buffer.
func (m *MemoryBackend) ResetOutput() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.out.Reset()
}

// Entered reports whether Enter has been called without a subsequent Exit.
func (m *MemoryBackend) Entered() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.entered
}

// AltScreen reports the recorded alternate screen state.
func (m *MemoryBackend) AltScreen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.altScreen
}

// MouseMode reports the recorded mouse mode.
func (m *MemoryBackend) MouseMode() MouseMode {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mouseMode
}

// BracketedPaste reports the recorded bracketed paste state.
func (m *MemoryBackend) BracketedPaste() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bracketedPaste
}

// CursorVisible reports the recorded cursor visibility state.
func (m *MemoryBackend) CursorVisible() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cursorVisible
}

func (m *MemoryBackend) signal() {
	select {
	case m.notify <- struct{}{}:
	default:
	}
}
