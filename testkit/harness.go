// Package testkit provides a deterministic headless virtual-terminal test
// harness for driving and asserting on Pulse models without a real TTY.
package testkit

import (
	"bytes"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

const (
	pulseModulePkgPath = "github.com/mevarx/Pulse"
	syncCmdWait        = 5 * time.Millisecond
)

var (
	defaultStartTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cmdReflectType   = reflect.TypeOf((pulse.Cmd)(nil))
)

// Option configures a Harness.
type Option func(*Harness)

// WithTheme sets the initial theme for the Harness.
func WithTheme(th theme.Theme) Option {
	return func(h *Harness) {
		h.theme = th
	}
}

// WithMotionPolicy sets the motion policy resolved against terminal capabilities.
func WithMotionPolicy(policy term.MotionPolicy) Option {
	return func(h *Harness) {
		h.motionPolicy = policy
	}
}

// WithCaps sets the simulated terminal capabilities for the Harness.
func WithCaps(caps term.Caps) Option {
	return func(h *Harness) {
		h.caps = caps
	}
}

// WithBreakpoint sets the compact/wide responsive breakpoint tracked by the Harness.
func WithBreakpoint(bp layout.Breakpoint) Option {
	return func(h *Harness) {
		h.breakpoint = bp
	}
}

// WithStartTime sets the initial fake clock timestamp for the Harness.
func WithStartTime(t time.Time) Option {
	return func(h *Harness) {
		if !t.IsZero() {
			h.now = t
		}
	}
}

// WithSyncOutput toggles DEC synchronized output markers in diff capture.
func WithSyncOutput(enabled bool) Option {
	return func(h *Harness) {
		h.syncOutput = enabled
	}
}

// WithTrueColor toggles 24-bit RGB SGR codes in diff capture.
func WithTrueColor(enabled bool) Option {
	return func(h *Harness) {
		h.trueColor = enabled
	}
}

// Harness drives a pulse.Model deterministically in memory with a virtual cell
// screen, compositor, ANSI diff capture, fake controllable clock, and layout/theme
// epoch tracking.
type Harness struct {
	model         pulse.Model
	width         int
	height        int
	theme         theme.Theme
	themeEpoch    uint64
	motionPolicy  term.MotionPolicy
	motion        term.MotionPolicy
	caps          term.Caps
	breakpoint    layout.Breakpoint
	layoutTracker *layout.EpochTracker
	now           time.Time
	syncOutput    bool
	trueColor     bool

	clockCtrl      clock.Controller
	hasArmedTick   bool
	armedTick      clock.Tick
	nextTickAt     time.Time
	ticksDelivered int

	compositor gfx.Compositor
	prevBuf    *gfx.Buffer
	currBuf    *gfx.Buffer
	diffBuf    bytes.Buffer
	lastDiff   []byte
	lastView   pulse.View
	quit       bool

	asyncMu     sync.Mutex
	asyncQueue  []pulse.Msg
	asyncNotify chan struct{}
	pendingCmds atomic.Int64
}

// New creates a Harness for model at (width, height), executes model.Init(),
// and renders the initial frame synchronously.
func New(model pulse.Model, width, height int, opts ...Option) *Harness {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}

	h := &Harness{
		model:        model,
		width:        width,
		height:       height,
		theme:        theme.Midnight(),
		motionPolicy: term.MotionAuto,
		caps:         term.Caps{IsTTY: true},
		breakpoint:   layout.DefaultBreakpoint,
		now:          defaultStartTime,
		syncOutput:   true,
		trueColor:    true,
		asyncNotify:  make(chan struct{}, 1),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}

	if h.theme.Epoch == 0 {
		h.theme.Epoch = 1
	}
	h.themeEpoch = h.theme.Epoch
	h.motion = term.ResolveMotion(h.motionPolicy, h.caps.ReducedMotion)
	h.layoutTracker = layout.NewEpochTracker(h.breakpoint)
	h.layoutTracker.Update(h.width, h.height)

	if h.model != nil {
		initCmd := h.model.Init()
		h.renderAndArm()
		h.execCmd(initCmd)
	}
	return h
}

// Model returns the current pulse.Model held by the Harness.
func (h *Harness) Model() pulse.Model {
	return h.model
}

// Context returns the current immutable pulse.FrameContext.
func (h *Harness) Context() pulse.FrameContext {
	return pulse.FrameContext{
		Theme:       h.theme,
		Caps:        h.caps,
		Motion:      h.motion,
		Now:         h.now,
		Width:       h.width,
		Height:      h.height,
		Compact:     h.layoutTracker.Compact(),
		LayoutEpoch: h.layoutTracker.Epoch(),
		ThemeEpoch:  h.themeEpoch,
	}
}

// Buffer returns the most recently rendered virtual screen buffer.
func (h *Harness) Buffer() *gfx.Buffer {
	return h.prevBuf
}

// PlainText returns the trimmed newline-joined plain text of the rendered screen.
func (h *Harness) PlainText() string {
	if h.prevBuf == nil {
		return ""
	}
	return h.prevBuf.PlainText()
}

// LastDiffBytes returns a copy of the ANSI diff emitted by the most recent render.
func (h *Harness) LastDiffBytes() []byte {
	if len(h.lastDiff) == 0 {
		return nil
	}
	cp := make([]byte, len(h.lastDiff))
	copy(cp, h.lastDiff)
	return cp
}

// View returns the most recent pulse.View produced by model.View.
func (h *Harness) View() pulse.View {
	return h.lastView
}

// TicksDelivered returns the total number of accepted pulse.TickMsg events
// delivered to the model.
func (h *Harness) TicksDelivered() int {
	return h.ticksDelivered
}

// Quit reports whether the model has emitted or received a pulse.QuitMsg.
func (h *Harness) Quit() bool {
	return h.quit
}

// Send dispatches msg through the model's Update/View cycle and executes any
// resulting commands.
func (h *Harness) Send(msg pulse.Msg) {
	h.applyMsg(msg)
	h.drainImmediateAsync()
}

// SendKey dispatches a term.KeyEvent as a pulse.KeyMsg.
func (h *Harness) SendKey(ev term.KeyEvent) {
	h.Send(pulse.KeyMsg{KeyEvent: ev})
}

// PressKey dispatches a non-rune key with modifiers as a pulse.KeyMsg.
func (h *Harness) PressKey(key term.Key, mod term.Mod) {
	h.SendKey(term.KeyEvent{Key: key, Mod: mod})
}

// Type sends each rune in text sequentially as keyboard events.
// '\n' and '\r' map to term.KeyEnter, '\t' maps to term.KeyTab, and all other
// runes map to term.KeyRune.
func (h *Harness) Type(text string) {
	for _, r := range text {
		switch r {
		case '\n', '\r':
			h.PressKey(term.KeyEnter, 0)
		case '\t':
			h.PressKey(term.KeyTab, 0)
		default:
			h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: r})
		}
	}
}

// Paste dispatches text as a bracketed pulse.PasteMsg.
func (h *Harness) Paste(text string) {
	h.Send(pulse.PasteMsg{PasteEvent: term.PasteEvent{Text: text}})
}

// Resize updates the virtual terminal dimensions, updates the layout breakpoint
// epoch tracker, and dispatches pulse.ResizeMsg.
func (h *Harness) Resize(width, height int) {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	h.Send(pulse.ResizeMsg{Width: width, Height: height})
}

// SetTheme switches the active theme, bumping ThemeEpoch and dispatching
// pulse.ThemeChangedMsg.
func (h *Harness) SetTheme(th theme.Theme) {
	h.Send(pulse.ThemeChangedMsg{Theme: th})
}

// Advance moves the fake clock forward by d and delivers all due pulse.TickMsg
// events in chronological order. When the active View has LiveClock == false,
// zero ticks are delivered (enforcing the zero-idle-tick invariant).
func (h *Harness) Advance(d time.Duration) {
	if d <= 0 {
		return
	}
	target := h.now.Add(d)

	for {
		if h.quit || !h.hasArmedTick || h.nextTickAt.After(target) {
			h.now = target
			return
		}
		h.now = h.nextTickAt
		tick := h.armedTick
		h.hasArmedTick = false
		h.applyMsg(pulse.TickMsg{Tick: tick})
		h.drainImmediateAsync()
	}
}

// DrainCmds waits up to timeout for queued or in-flight asynchronous commands
// to deliver their messages, applying each message and re-rendering. It returns
// the number of messages processed.
func (h *Harness) DrainCmds(timeout time.Duration) int {
	processed := 0
	deadline := time.Now().Add(timeout)

	for {
		if msg, ok := h.popAsync(); ok {
			h.handleCmdResult(msg)
			processed++
			continue
		}
		if h.pendingCmds.Load() == 0 {
			// Re-check queue after observing pending == 0: pushAsync happens-before
			// pendingCmds.Add(-1), so any item pushed by a just-finished cmd is visible here.
			if msg, ok := h.popAsync(); ok {
				h.handleCmdResult(msg)
				processed++
				continue
			}
			return processed
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			return processed
		}
		timer := time.NewTimer(rem)
		select {
		case <-h.asyncNotify:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		case <-timer.C:
			return processed
		}
	}
}

// AssertContains fails t if substr does not appear in h.PlainText().
func (h *Harness) AssertContains(t testing.TB, substr string) {
	t.Helper()
	got := h.PlainText()
	if !strings.Contains(got, substr) {
		t.Fatalf("screen does not contain %q\n--- screen (%dx%d) ---\n%s\n--- end ---",
			substr, h.width, h.height, got)
	}
}

// AssertNotContains fails t if substr appears in h.PlainText().
func (h *Harness) AssertNotContains(t testing.TB, substr string) {
	t.Helper()
	got := h.PlainText()
	if strings.Contains(got, substr) {
		t.Fatalf("screen unexpectedly contains %q\n--- screen (%dx%d) ---\n%s\n--- end ---",
			substr, h.width, h.height, got)
	}
}

func (h *Harness) applyMsg(msg pulse.Msg) {
	if h.model == nil || msg == nil {
		return
	}
	switch m := msg.(type) {
	case pulse.QuitMsg:
		h.quit = true
		h.hasArmedTick = false
		return
	case pulse.ResizeMsg:
		if m.Width >= 0 && m.Height >= 0 {
			h.width = m.Width
			h.height = m.Height
			h.layoutTracker.Update(m.Width, m.Height)
		}
	case pulse.ThemeChangedMsg:
		next := m.Theme
		if next.Epoch > h.themeEpoch {
			h.themeEpoch = next.Epoch
		} else {
			h.themeEpoch++
			next.Epoch = h.themeEpoch
		}
		h.theme = next
		msg = pulse.ThemeChangedMsg{Theme: next}
	case pulse.TickMsg:
		if !h.clockCtrl.Accept(m.Tick) {
			return
		}
		h.ticksDelivered++
	}

	fc := h.Context()
	nextModel, cmd := h.model.Update(msg, fc)
	if nextModel != nil {
		h.model = nextModel
	}
	h.renderAndArm()
	h.execCmd(cmd)
}

func (h *Harness) renderAndArm() {
	if h.model == nil {
		return
	}
	fc := h.Context()
	view := h.model.View(fc)
	h.lastView = view

	if h.width > 0 && h.height > 0 {
		if h.currBuf == nil || h.currBuf.Width != h.width || h.currBuf.Height != h.height {
			h.currBuf = gfx.NewBuffer(h.width, h.height)
		}
		h.currBuf.Clear(gfx.Style{Bg: fc.Color(view.Background)})

		h.compositor.Reset()
		if view.Root != nil {
			h.compositor.Add(gfx.Layer{Buf: view.Root, X: 0, Y: 0, Z: 0})
		}
		for _, layer := range view.Layers {
			h.compositor.Add(layer)
		}
		h.compositor.Compose(h.currBuf)

		diffOpts := gfx.DiffOpts{
			SyncOutput: h.syncOutput,
			TrueColor:  h.trueColor,
			NoColor:    !h.caps.ColorEnabled(),
		}
		h.diffBuf.Reset()
		gfx.Diff(h.prevBuf, h.currBuf, &h.diffBuf, diffOpts)
		h.lastDiff = append(h.lastDiff[:0], h.diffBuf.Bytes()...)

		h.prevBuf, h.currBuf = h.currBuf, h.prevBuf
	} else {
		h.lastDiff = h.lastDiff[:0]
	}

	if h.quit || !view.LiveClock {
		h.hasArmedTick = false
		if h.clockCtrl.Armed {
			h.clockCtrl.BumpEpoch()
		}
		return
	}

	delay, tick, ok := h.clockCtrl.Arm(fc.Now, true, fc.Animated())
	if ok {
		h.hasArmedTick = true
		h.armedTick = tick
		h.nextTickAt = fc.Now.Add(delay)
	}
}

type cmdSlot struct {
	mu      sync.Mutex
	claimed bool
	ready   chan pulse.Msg
}

func (h *Harness) execCmd(cmd pulse.Cmd) {
	if cmd == nil {
		return
	}

	msg, completed := h.runLeafCmd(cmd)
	if !completed || msg == nil {
		return
	}
	h.handleCmdResult(msg)
}

func (h *Harness) handleCmdResult(msg pulse.Msg) {
	if msg == nil {
		return
	}
	if subCmds, kind := unpackCompoundCmdMsg(msg); kind != "" {
		switch kind {
		case "batchMsg":
			for _, sub := range subCmds {
				h.execCmd(sub)
			}
		case "sequenceMsg":
			for _, sub := range subCmds {
				if h.quit {
					return
				}
				h.execCmd(sub)
			}
		}
		return
	}
	h.applyMsg(msg)
}

func (h *Harness) runLeafCmd(cmd pulse.Cmd) (pulse.Msg, bool) {
	slot := &cmdSlot{ready: make(chan pulse.Msg, 1)}
	h.pendingCmds.Add(1)

	go func() {
		defer func() {
			h.pendingCmds.Add(-1)
			h.signalAsync()
		}()
		msg := cmd()

		slot.mu.Lock()
		if !slot.claimed {
			slot.ready <- msg
			slot.mu.Unlock()
			return
		}
		slot.mu.Unlock()

		if msg != nil {
			h.pushAsync(msg)
		}
	}()

	timer := time.NewTimer(syncCmdWait)
	defer func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	}()

	select {
	case msg := <-slot.ready:
		return msg, true
	case <-timer.C:
		slot.mu.Lock()
		select {
		case msg := <-slot.ready:
			slot.mu.Unlock()
			return msg, true
		default:
			slot.claimed = true
			slot.mu.Unlock()
			return nil, false
		}
	}
}

func unpackCompoundCmdMsg(msg pulse.Msg) ([]pulse.Cmd, string) {
	rv := reflect.ValueOf(msg)
	if !rv.IsValid() || rv.Kind() != reflect.Slice {
		return nil, ""
	}
	rt := rv.Type()
	if rt.PkgPath() != pulseModulePkgPath || rt.Elem() != cmdReflectType {
		return nil, ""
	}
	name := rt.Name()
	if name != "batchMsg" && name != "sequenceMsg" {
		return nil, ""
	}
	out := make([]pulse.Cmd, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		if fn, ok := rv.Index(i).Interface().(pulse.Cmd); ok {
			out[i] = fn
		}
	}
	return out, name
}

func (h *Harness) pushAsync(msg pulse.Msg) {
	h.asyncMu.Lock()
	h.asyncQueue = append(h.asyncQueue, msg)
	h.asyncMu.Unlock()
	h.signalAsync()
}

func (h *Harness) popAsync() (pulse.Msg, bool) {
	h.asyncMu.Lock()
	defer h.asyncMu.Unlock()
	if len(h.asyncQueue) == 0 {
		return nil, false
	}
	msg := h.asyncQueue[0]
	copy(h.asyncQueue, h.asyncQueue[1:])
	h.asyncQueue[len(h.asyncQueue)-1] = nil
	h.asyncQueue = h.asyncQueue[:len(h.asyncQueue)-1]
	return msg, true
}

func (h *Harness) drainImmediateAsync() {
	for {
		msg, ok := h.popAsync()
		if !ok {
			return
		}
		h.handleCmdResult(msg)
	}
}

func (h *Harness) signalAsync() {
	select {
	case h.asyncNotify <- struct{}{}:
	default:
	}
}
