package pulse

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

// ErrNilModel is returned by Run if Program was constructed with a nil Model.
var ErrNilModel = errors.New("pulse: nil model")

// ErrAlreadyRunning is returned if Run is called concurrently on the same Program.
var ErrAlreadyRunning = errors.New("pulse: program already running")

// Option configures a Program.
type Option func(*Program)

// WithBackend supplies a custom term.Backend (e.g., term.MemoryBackend in tests
// or an external backend implementation).
func WithBackend(b term.Backend) Option {
	return func(p *Program) {
		p.backend = b
	}
}

// WithTheme sets the initial theme for the Program.
func WithTheme(t theme.Theme) Option {
	return func(p *Program) {
		p.theme = t
		p.themeSet = true
	}
}

// WithMotionPolicy sets the user/application MotionPolicy resolved against
// terminal capabilities.
func WithMotionPolicy(policy term.MotionPolicy) Option {
	return func(p *Program) {
		p.motionPolicy = policy
	}
}

// WithBreakpoint configures the compact/wide layout breakpoint tracked in FrameContext.
func WithBreakpoint(bp layout.Breakpoint) Option {
	return func(p *Program) {
		p.breakpoint = bp
	}
}

// WithClockNow overrides the clock source used to populate FrameContext.Now
// and arm animation ticks, enabling deterministic tests.
func WithClockNow(fn func() time.Time) Option {
	return func(p *Program) {
		if fn != nil {
			p.nowFn = fn
		}
	}
}

// WithSyncOutput toggles DEC synchronized output markers (\x1b[?2026h..l) in gfx.Diff.
// Enabled by default.
func WithSyncOutput(enabled bool) Option {
	return func(p *Program) {
		p.syncOutput = enabled
	}
}

// WithTrueColor toggles 24-bit RGB SGR emission in gfx.Diff (downgrading to
// ANSI256 when false). Enabled by default.
func WithTrueColor(enabled bool) Option {
	return func(p *Program) {
		p.trueColor = enabled
	}
}

type backendErrMsg struct {
	err error
}

// Program runs an Elm/MVU Model against a term.Backend with diff rendering,
// compositor layering, epoch-tracked layout/theme changes, zero-idle-tick clock
// scheduling, and panic-safe terminal restoration.
type Program struct {
	model        Model
	backend      term.Backend
	theme        theme.Theme
	themeSet     bool
	themeEpoch   uint64
	motionPolicy term.MotionPolicy
	breakpoint   layout.Breakpoint
	nowFn        func() time.Time
	syncOutput   bool
	trueColor    bool

	mu      sync.Mutex
	running bool
	msgCh   chan Msg
	doneCh  chan struct{}
	closed  bool

	// Loop-owned rendering and runtime state.
	width          int
	height         int
	caps           term.Caps
	motion         term.MotionPolicy
	layoutTracker  *layout.EpochTracker
	clockCtrl      clock.Controller
	compositor     gfx.Compositor
	prevBuf        *gfx.Buffer
	currBuf        *gfx.Buffer
	diffBuf        bytes.Buffer
	altScreen      bool
	mouseMode      term.MouseMode
	bracketedPaste bool
	cursorVisible  bool
}

// NewProgram constructs a Program for model configured by opts.
func NewProgram(model Model, opts ...Option) *Program {
	p := &Program{
		model:         model,
		theme:         theme.Midnight(),
		motionPolicy:  term.MotionAuto,
		breakpoint:    layout.DefaultBreakpoint,
		nowFn:         time.Now,
		syncOutput:    true,
		trueColor:     true,
		msgCh:         make(chan Msg, 128),
		doneCh:        make(chan struct{}),
		cursorVisible: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}
	if p.theme.Epoch == 0 {
		p.theme.Epoch = 1
	}
	p.themeEpoch = p.theme.Epoch
	return p
}

// Send injects msg into the running Program's event loop from any goroutine.
// Calls after the Program has exited are ignored safely without blocking.
func (p *Program) Send(msg Msg) {
	if msg == nil {
		return
	}
	p.mu.Lock()
	done := p.doneCh
	msgCh := p.msgCh
	p.mu.Unlock()

	select {
	case <-done:
	case msgCh <- msg:
	}
}

// SetTheme switches the Program's active theme, bumping ThemeEpoch and
// delivering ThemeChangedMsg to the Model.
func (p *Program) SetTheme(t theme.Theme) {
	p.Send(ThemeChangedMsg{Theme: t})
}

// Run enters the terminal backend, executes the MVU event loop until QuitMsg,
// input EOF, or context cancellation, and guarantees terminal restoration
// (including on panic).
func (p *Program) Run(ctx context.Context) (runErr error) {
	if p.model == nil {
		return ErrNilModel
	}
	if ctx == nil {
		ctx = context.Background()
	}

	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return ErrAlreadyRunning
	}
	p.running = true
	if p.closed {
		p.doneCh = make(chan struct{})
		p.msgCh = make(chan Msg, 128)
		p.closed = false
	}
	msgCh := p.msgCh
	p.mu.Unlock()

	if p.backend == nil {
		p.backend = term.NewTTYBackend()
	}

	if err := p.backend.Enter(); err != nil {
		p.finishRun()
		return err
	}

	runCtx, cancel := context.WithCancel(ctx)

	var tickTimerMu sync.Mutex
	var tickTimer *time.Timer
	stopTickTimer := func() {
		tickTimerMu.Lock()
		if tickTimer != nil {
			tickTimer.Stop()
			tickTimer = nil
		}
		tickTimerMu.Unlock()
	}

	defer func() {
		stopTickTimer()
		cancel()
		p.finishRun()
		if r := recover(); r != nil {
			_ = p.backend.Exit()
			panic(r)
		}
		if exitErr := p.backend.Exit(); exitErr != nil {
			runErr = errors.Join(runErr, exitErr)
		}
	}()

	// Initialize geometry, capabilities, and epochs.
	w, h, err := p.backend.Size()
	if err != nil || w <= 0 || h <= 0 {
		w, h = 80, 24
	}
	p.width = w
	p.height = h
	p.caps = p.backend.Caps()
	p.motion = term.ResolveMotion(p.motionPolicy, p.caps.ReducedMotion)
	p.layoutTracker = layout.NewEpochTracker(p.breakpoint)
	p.layoutTracker.Update(w, h)
	p.clockCtrl = clock.Controller{}
	p.prevBuf = nil
	p.currBuf = nil
	p.altScreen = false
	p.mouseMode = term.MouseOff
	p.bracketedPaste = false
	p.cursorVisible = true

	// Start backend input reader goroutine.
	eventCh := make(chan Msg, 64)
	go p.readBackendEvents(runCtx, eventCh)

	tickCh := make(chan clock.Tick, 4)

	armTick := func(view View, fc FrameContext) {
		if !view.LiveClock {
			stopTickTimer()
			if p.clockCtrl.Armed {
				p.clockCtrl.BumpEpoch()
			}
			return
		}
		delay, tick, ok := p.clockCtrl.Arm(fc.Now, true, fc.Animated())
		if !ok {
			return
		}
		stopTickTimer()
		tickTimerMu.Lock()
		tickTimer = time.AfterFunc(delay, func() {
			select {
			case tickCh <- tick:
			case <-runCtx.Done():
			}
		})
		tickTimerMu.Unlock()
	}

	// Execute Init() command and render the initial frame.
	p.execCmd(runCtx, msgCh, p.model.Init())
	if err := p.renderAndArm(armTick); err != nil {
		return err
	}

	// Process a single message; returns (quit, error).
	handleMsg := func(msg Msg) (bool, error) {
		switch m := msg.(type) {
		case nil:
			return false, nil
		case backendErrMsg:
			return false, m.err
		case QuitMsg:
			return true, nil
		case ResizeMsg:
			if m.Width > 0 && m.Height > 0 {
				p.width = m.Width
				p.height = m.Height
				p.layoutTracker.Update(m.Width, m.Height)
			}
		case ThemeChangedMsg:
			next := m.Theme
			if next.Epoch > p.themeEpoch {
				p.themeEpoch = next.Epoch
			} else {
				p.themeEpoch++
				next.Epoch = p.themeEpoch
			}
			p.theme = next
			msg = ThemeChangedMsg{Theme: next}
		case TickMsg:
			if !p.clockCtrl.Accept(m.Tick) {
				// Stale epoch/seq or clock no longer live: drop without re-rendering.
				return false, nil
			}
		}

		fc := p.frameContext()
		nextModel, cmd := p.model.Update(msg, fc)
		if nextModel != nil {
			p.model = nextModel
		}
		p.execCmd(runCtx, msgCh, cmd)

		if err := p.renderAndArm(armTick); err != nil {
			return false, err
		}
		return false, nil
	}

	for {
		select {
		case <-runCtx.Done():
			return runCtx.Err()

		case msg := <-msgCh:
			quit, err := handleMsg(msg)
			if err != nil {
				return err
			}
			if quit {
				return nil
			}

		case ev, ok := <-eventCh:
			if !ok {
				// Input stream closed (e.g., MemoryBackend.Close). Drain any
				// already-queued messages on msgCh before exiting cleanly.
				for {
					select {
					case msg := <-msgCh:
						quit, err := handleMsg(msg)
						if err != nil {
							return err
						}
						if quit {
							return nil
						}
					default:
						return nil
					}
				}
			}
			quit, err := handleMsg(ev)
			if err != nil {
				return err
			}
			if quit {
				return nil
			}

		case tick := <-tickCh:
			quit, err := handleMsg(TickMsg{Tick: tick})
			if err != nil {
				return err
			}
			if quit {
				return nil
			}
		}
	}
}

func (p *Program) finishRun() {
	p.mu.Lock()
	if !p.closed {
		close(p.doneCh)
		p.closed = true
	}
	p.running = false
	p.mu.Unlock()
}

func (p *Program) frameContext() FrameContext {
	return FrameContext{
		Theme:       p.theme,
		Caps:        p.caps,
		Motion:      p.motion,
		Now:         p.nowFn(),
		Width:       p.width,
		Height:      p.height,
		Compact:     p.layoutTracker.Compact(),
		LayoutEpoch: p.layoutTracker.Epoch(),
		ThemeEpoch:  p.themeEpoch,
	}
}

func (p *Program) renderAndArm(armTick func(View, FrameContext)) error {
	fc := p.frameContext()
	view := p.model.View(fc)

	if err := p.applyModes(view); err != nil {
		return err
	}

	if p.width > 0 && p.height > 0 {
		if p.currBuf == nil || p.currBuf.Width != p.width || p.currBuf.Height != p.height {
			p.currBuf = gfx.NewBuffer(p.width, p.height)
		}
		p.currBuf.Clear(gfx.Style{Bg: fc.Color(view.Background)})

		p.compositor.Reset()
		if view.Root != nil {
			p.compositor.Add(gfx.Layer{Buf: view.Root, X: 0, Y: 0, Z: 0})
		}
		for _, layer := range view.Layers {
			p.compositor.Add(layer)
		}
		p.compositor.Compose(p.currBuf)

		diffOpts := gfx.DiffOpts{
			SyncOutput: p.syncOutput,
			TrueColor:  p.trueColor,
			NoColor:    !p.caps.ColorEnabled(),
		}
		p.diffBuf.Reset()
		gfx.Diff(p.prevBuf, p.currBuf, &p.diffBuf, diffOpts)
		if p.diffBuf.Len() > 0 {
			if _, err := p.backend.Write(p.diffBuf.Bytes()); err != nil {
				return err
			}
		}

		// Swap buffers so prevBuf retains the exact rendered frame for next diff.
		p.prevBuf, p.currBuf = p.currBuf, p.prevBuf
	}

	armTick(view, fc)
	return nil
}

func (p *Program) applyModes(view View) error {
	if view.AltScreen != p.altScreen {
		if err := p.backend.SetAltScreen(view.AltScreen); err != nil {
			return err
		}
		p.altScreen = view.AltScreen
	}
	if view.MouseMode != p.mouseMode {
		if err := p.backend.SetMouseMode(view.MouseMode); err != nil {
			return err
		}
		p.mouseMode = view.MouseMode
	}
	if view.BracketedPaste != p.bracketedPaste {
		if err := p.backend.SetBracketedPaste(view.BracketedPaste); err != nil {
			return err
		}
		p.bracketedPaste = view.BracketedPaste
	}
	if view.CursorVisible != p.cursorVisible {
		if err := p.backend.SetCursorVisible(view.CursorVisible); err != nil {
			return err
		}
		p.cursorVisible = view.CursorVisible
	}
	return nil
}

func (p *Program) readBackendEvents(ctx context.Context, out chan<- Msg) {
	defer close(out)
	for {
		ev, err := p.backend.ReadEvent(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, term.ErrClosed) || ctx.Err() != nil {
				return
			}
			select {
			case out <- backendErrMsg{err: err}:
			case <-ctx.Done():
			}
			return
		}
		msg := translateEvent(ev)
		if msg == nil {
			continue
		}
		select {
		case out <- msg:
		case <-ctx.Done():
			return
		}
	}
}

func translateEvent(ev term.Event) Msg {
	switch e := ev.(type) {
	case term.KeyEvent:
		return KeyMsg{KeyEvent: e}
	case term.MouseEvent:
		return MouseMsg{MouseEvent: e}
	case term.PasteEvent:
		return PasteMsg{PasteEvent: e}
	case term.ResizeEvent:
		return ResizeMsg{Width: e.Width, Height: e.Height}
	case term.FocusEvent:
		return FocusMsg{Focused: e.Focused}
	default:
		return nil
	}
}

func (p *Program) execCmd(ctx context.Context, msgCh chan<- Msg, cmd Cmd) {
	if cmd == nil {
		return
	}
	go p.runCmd(ctx, msgCh, cmd)
}

func (p *Program) runCmd(ctx context.Context, msgCh chan<- Msg, cmd Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	switch m := msg.(type) {
	case batchMsg:
		for _, sub := range m {
			if sub != nil {
				go p.runCmd(ctx, msgCh, sub)
			}
		}
	case sequenceMsg:
		for _, sub := range m {
			if ctx.Err() != nil {
				return
			}
			p.runCmdSync(ctx, msgCh, sub)
		}
	default:
		select {
		case msgCh <- msg:
		case <-ctx.Done():
		}
	}
}

func (p *Program) runCmdSync(ctx context.Context, msgCh chan<- Msg, cmd Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	switch m := msg.(type) {
	case batchMsg:
		var wg sync.WaitGroup
		for _, sub := range m {
			if sub != nil {
				wg.Add(1)
				go func(c Cmd) {
					defer wg.Done()
					p.runCmdSync(ctx, msgCh, c)
				}(sub)
			}
		}
		wg.Wait()
	case sequenceMsg:
		for _, sub := range m {
			if ctx.Err() != nil {
				return
			}
			p.runCmdSync(ctx, msgCh, sub)
		}
	default:
		select {
		case msgCh <- msg:
		case <-ctx.Done():
		}
	}
}
