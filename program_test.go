package pulse

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

func TestFrameContextHelpers(t *testing.T) {
	t.Parallel()

	th := theme.Midnight()
	fcFull := FrameContext{
		Theme:  th,
		Caps:   term.Caps{IsTTY: true},
		Motion: term.MotionAuto,
	}
	if !fcFull.Animated() {
		t.Fatalf("expected Animated() == true for MotionAuto")
	}
	if c := fcFull.Color(th.Tokens.Primary); c.Kind != gfx.ColorRGB {
		t.Fatalf("expected ColorRGB, got %+v", c)
	}
	if c := fcFull.Color(theme.Color{}); c.Kind != gfx.ColorNone {
		t.Fatalf("expected ColorNone for unset theme.Color, got %+v", c)
	}
	st := fcFull.Style(th.Tokens.FgBase, th.Tokens.BgBase)
	if !st.Fg.IsSet() || !st.Bg.IsSet() {
		t.Fatalf("expected both Fg and Bg set in Style, got %+v", st)
	}

	fcNoColor := FrameContext{
		Theme:  th,
		Caps:   term.Caps{IsTTY: true, NoColor: true},
		Motion: term.MotionReduced,
	}
	if fcNoColor.Animated() {
		t.Fatalf("expected Animated() == false for MotionReduced")
	}
	if c := fcNoColor.Color(th.Tokens.Primary); c.Kind != gfx.ColorNone {
		t.Fatalf("expected ColorNone when Caps.NoColor is true, got %+v", c)
	}
}

type recordModel struct {
	mu           sync.Mutex
	msgs         []Msg
	contexts     []FrameContext
	initCmd      Cmd
	onUpdate     func(m *recordModel, msg Msg, ctx FrameContext) Cmd
	altScreen    bool
	mouseMode    term.MouseMode
	paste        bool
	cursor       bool
	liveClock    bool
	renderText   string
	panicOnKey   rune
	panicOnView  bool
}

func (m *recordModel) Init() Cmd {
	return m.initCmd
}

func (m *recordModel) Update(msg Msg, ctx FrameContext) (Model, Cmd) {
	m.mu.Lock()
	m.msgs = append(m.msgs, msg)
	m.contexts = append(m.contexts, ctx)
	panicKey := m.panicOnKey
	fn := m.onUpdate
	m.mu.Unlock()

	if km, ok := msg.(KeyMsg); ok && panicKey != 0 && km.Rune == panicKey {
		panic("model-update-boom")
	}
	if fn != nil {
		return m, fn(m, msg, ctx)
	}
	return m, nil
}

func (m *recordModel) View(ctx FrameContext) View {
	m.mu.Lock()
	panicView := m.panicOnView
	text := m.renderText
	alt := m.altScreen
	mouse := m.mouseMode
	paste := m.paste
	cursor := m.cursor
	live := m.liveClock
	m.mu.Unlock()

	if panicView {
		panic("model-view-boom")
	}

	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	if text != "" {
		buf.WriteString(0, 0, text, ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase))
	}
	return View{
		Root:           buf,
		AltScreen:      alt,
		MouseMode:      mouse,
		BracketedPaste: paste,
		CursorVisible:  cursor,
		Background:     ctx.Theme.Tokens.BgBase,
		LiveClock:      live,
	}
}

func TestProgramEndToEndModesResizeAndThemeEpochs(t *testing.T) {
	t.Parallel()

	mb := term.NewMemoryBackend(140, 40, term.Caps{IsTTY: true})
	var seenThemeEpochs []uint64
	var seenLayoutEpochs []int
	var seenCompacts []bool
	var initialCompact bool
	var initialChecked bool

	var prog *Program
	model := &recordModel{
		altScreen:  true,
		mouseMode:  term.MouseDrag,
		paste:      true,
		cursor:     false,
		renderText: "Hello Pulse",
		onUpdate: func(m *recordModel, msg Msg, ctx FrameContext) Cmd {
			seenThemeEpochs = append(seenThemeEpochs, ctx.ThemeEpoch)
			seenLayoutEpochs = append(seenLayoutEpochs, ctx.LayoutEpoch)
			seenCompacts = append(seenCompacts, ctx.Compact)

			switch msg := msg.(type) {
			case ResizeMsg:
				if msg.Width == 80 && msg.Height == 24 {
					// After crossing into compact, switch theme.
					prog.SetTheme(theme.Dawn())
				} else if msg.Width == 130 && msg.Height == 35 {
					return Quit()
				}
			case ThemeChangedMsg:
				// After ThemeEpoch bumps, resize back to wide.
				mb.Resize(130, 35)
			case string:
				if msg == "start" {
					initialChecked = true
					initialCompact = ctx.Compact
					// Now trigger live resize from 140x40 (wide) -> 80x24 (compact).
					mb.Resize(80, 24)
				}
			}
			return nil
		},
	}
	model.initCmd = func() Msg { return "start" }

	prog = NewProgram(
		model,
		WithBackend(mb),
		WithTheme(theme.Midnight()),
		WithBreakpoint(layout.Breakpoint{MinWidth: 120, MinHeight: 30}),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := prog.Run(ctx); err != nil {
		t.Fatalf("Program.Run error: %v", err)
	}

	if !initialChecked || initialCompact {
		t.Fatalf("expected initial 140x40 frame to be wide (Compact=false), checked=%v compact=%v", initialChecked, initialCompact)
	}

	// Rendered output must include synchronized output markers and our text.
	out := mb.OutputString()
	if !strings.Contains(out, "\x1b[?2026h") || !strings.Contains(out, "Hello Pulse") {
		t.Fatalf("expected sync output and rendered text in backend output, got %q", out)
	}

	// Verify Exit() restored backend modes cleanly.
	if mb.Entered() || mb.AltScreen() || mb.MouseMode() != term.MouseOff || mb.BracketedPaste() || !mb.CursorVisible() {
		t.Fatalf("backend modes were not cleanly restored on exit")
	}

	// Verify LayoutEpoch bumped twice (wide -> compact -> wide: 0 -> 1 -> 2).
	maxLayout := 0
	for _, ep := range seenLayoutEpochs {
		if ep > maxLayout {
			maxLayout = ep
		}
	}
	if maxLayout != 2 {
		t.Fatalf("expected LayoutEpoch to reach 2 across wide->compact->wide, got %v", seenLayoutEpochs)
	}

	var maxTheme uint64
	for _, ep := range seenThemeEpochs {
		if ep > maxTheme {
			maxTheme = ep
		}
	}
	if maxTheme < 2 {
		t.Fatalf("expected ThemeEpoch to bump on SetTheme, got %v", seenThemeEpochs)
	}

	foundCompact := false
	for _, c := range seenCompacts {
		if c {
			foundCompact = true
		}
	}
	if !foundCompact {
		t.Fatalf("expected Compact=true after resizing to 80x24, got %v", seenCompacts)
	}
}

func TestProgramCompositorLayersAndClockNow(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 6, 15, 9, 30, 0, 0, time.UTC)
	mb := term.NewMemoryBackend(40, 10, term.Caps{IsTTY: true})

	var sawNow time.Time
	model := &layerModel{
		onView: func(ctx FrameContext) { sawNow = ctx.Now },
	}
	mb.PushEvent(term.KeyEvent{Key: term.KeyRune, Rune: 'x'})

	prog := NewProgram(
		model,
		WithBackend(mb),
		WithClockNow(func() time.Time { return fixedNow }),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := prog.Run(ctx); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !sawNow.Equal(fixedNow) {
		t.Fatalf("FrameContext.Now = %v, want %v", sawNow, fixedNow)
	}
	out := mb.OutputString()
	if !strings.Contains(out, "MODAL") {
		t.Fatalf("expected composited overlay layer text in output, got %q", out)
	}
}

type layerModel struct {
	onView func(FrameContext)
}

func (m *layerModel) Init() Cmd { return nil }
func (m *layerModel) Update(msg Msg, ctx FrameContext) (Model, Cmd) {
	if km, ok := msg.(KeyMsg); ok && km.Rune == 'x' {
		return m, Quit()
	}
	return m, nil
}
func (m *layerModel) View(ctx FrameContext) View {
	if m.onView != nil {
		m.onView(ctx)
	}
	root := gfx.NewBuffer(ctx.Width, ctx.Height)
	root.WriteString(0, 0, "BACKGROUND", gfx.Style{})

	modal := gfx.NewBuffer(10, 3)
	modal.DrawBox(0, 0, 10, 3, gfx.BorderSingle, gfx.Style{})
	modal.WriteString(2, 1, "MODAL", gfx.Style{})

	return View{
		Root: root,
		Layers: []gfx.Layer{
			{Buf: modal, X: 5, Y: 2, Z: 10, DimBackdrop: true},
		},
	}
}

func TestProgramZeroIdleTickInvariantAndLiveClock(t *testing.T) {
	t.Parallel()

	t.Run("zero ticks when LiveClock is false", func(t *testing.T) {
		t.Parallel()

		mb := term.NewMemoryBackend(80, 24)
		var ticks atomic.Int32
		model := &recordModel{
			liveClock: false,
			onUpdate: func(m *recordModel, msg Msg, ctx FrameContext) Cmd {
				if _, ok := msg.(TickMsg); ok {
					ticks.Add(1)
				}
				return nil
			},
		}

		prog := NewProgram(model, WithBackend(mb))
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()

		err := prog.Run(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected DeadlineExceeded, got %v", err)
		}
		if got := ticks.Load(); got != 0 {
			t.Fatalf("no-idle-tick invariant violated: received %d ticks while LiveClock=false", got)
		}
	})

	t.Run("ticks fire when LiveClock is true and stop when toggled off", func(t *testing.T) {
		t.Parallel()

		mb := term.NewMemoryBackend(80, 24)
		var ticks atomic.Int32
		model := &recordModel{
			liveClock: true,
			onUpdate: func(m *recordModel, msg Msg, ctx FrameContext) Cmd {
				if _, ok := msg.(TickMsg); ok {
					if ticks.Add(1) >= 2 {
						m.mu.Lock()
						m.liveClock = false
						m.mu.Unlock()
						return Quit()
					}
				}
				return nil
			},
		}

		prog := NewProgram(model, WithBackend(mb))
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := prog.Run(ctx); err != nil {
			t.Fatalf("Run error: %v", err)
		}
		if ticks.Load() < 2 {
			t.Fatalf("expected at least 2 ticks when LiveClock=true, got %d", ticks.Load())
		}
	})
}

func TestProgramBatchSequenceAndStreaming(t *testing.T) {
	t.Parallel()

	t.Run("Sequence preserves strict order and Batch delivers all", func(t *testing.T) {
		t.Parallel()

		mb := term.NewMemoryBackend(80, 24)
		var seqOrder []string
		var batchSeen sync.Map
		batchCount := 0

		model := &recordModel{
			initCmd: Batch(
				nil,
				Sequence(
					func() Msg { return "step-1" },
					nil,
					func() Msg { return "step-2" },
					func() Msg { return "step-3" },
				),
				Batch(
					func() Msg { return "b-a" },
					func() Msg { return "b-b" },
				),
			),
			onUpdate: func(m *recordModel, msg Msg, ctx FrameContext) Cmd {
				s, ok := msg.(string)
				if !ok {
					return nil
				}
				if strings.HasPrefix(s, "step-") {
					seqOrder = append(seqOrder, s)
				} else if strings.HasPrefix(s, "b-") {
					batchSeen.Store(s, true)
					batchCount++
				}
				if len(seqOrder) == 3 && batchCount == 2 {
					return Quit()
				}
				return nil
			},
		}

		prog := NewProgram(model, WithBackend(mb))
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := prog.Run(ctx); err != nil {
			t.Fatalf("Run error: %v", err)
		}
		wantSeq := []string{"step-1", "step-2", "step-3"}
		if !reflect.DeepEqual(seqOrder, wantSeq) {
			t.Fatalf("sequence order = %v, want %v", seqOrder, wantSeq)
		}
		if _, ok := batchSeen.Load("b-a"); !ok {
			t.Fatalf("missing b-a from Batch")
		}
		if _, ok := batchSeen.Load("b-b"); !ok {
			t.Fatalf("missing b-b from Batch")
		}
	})

	t.Run("Stream delivers items and clean close", func(t *testing.T) {
		t.Parallel()

		mb := term.NewMemoryBackend(80, 24)
		ch := make(chan string, 3)
		ch <- "tok1"
		ch <- "tok2"
		ch <- "tok3"
		close(ch)

		streamCtx, streamCancel := context.WithCancel(context.Background())
		defer streamCancel()

		var got []string
		closed := false
		model := &recordModel{
			initCmd: Stream(streamCtx, ch),
			onUpdate: func(m *recordModel, msg Msg, ctx FrameContext) Cmd {
				sm, ok := msg.(StreamMsg[string])
				if !ok {
					return nil
				}
				if sm.Closed {
					closed = true
					return Quit()
				}
				got = append(got, sm.Value)
				return Stream(streamCtx, ch)
			},
		}

		prog := NewProgram(model, WithBackend(mb))
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		if err := prog.Run(ctx); err != nil {
			t.Fatalf("Run error: %v", err)
		}
		if !closed || !reflect.DeepEqual(got, []string{"tok1", "tok2", "tok3"}) {
			t.Fatalf("stream got=%v closed=%v", got, closed)
		}
	})

	t.Run("Stream respects context cancellation", func(t *testing.T) {
		t.Parallel()

		ch := make(chan int)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		msg := Stream(ctx, ch)()
		sm, ok := msg.(StreamMsg[int])
		if !ok || !sm.Closed || !errors.Is(sm.Err, context.Canceled) {
			t.Fatalf("Stream after cancel = %#v, want Closed+Canceled", msg)
		}
	})

	t.Run("CoalescedStream batches burst items cleanly", func(t *testing.T) {
		t.Parallel()

		ch := make(chan int, 10)
		for i := 1; i <= 5; i++ {
			ch <- i
		}
		close(ch)

		cs := NewCoalescedStream(ch, 20*time.Millisecond, 10)
		msg := cs.Next(context.Background())()
		sm, ok := msg.(StreamMsg[[]int])
		if !ok {
			t.Fatalf("unexpected msg type: %T", msg)
		}
		if !reflect.DeepEqual(sm.Value, []int{1, 2, 3, 4, 5}) || !sm.Closed || sm.Err != nil {
			t.Fatalf("CoalescedStream got %+v, want [1 2 3 4 5] Closed=true", sm)
		}
	})
}

func TestProgramPanicRestoresBackend(t *testing.T) {
	t.Parallel()

	mb := term.NewMemoryBackend(80, 24)
	model := &recordModel{
		altScreen:  true,
		mouseMode:  term.MouseClick,
		paste:      true,
		cursor:     false,
		panicOnKey: '!',
	}

	mb.PushEvent(term.KeyEvent{Key: term.KeyRune, Rune: '!'})
	prog := NewProgram(model, WithBackend(mb))

	var caught any
	func() {
		defer func() {
			caught = recover()
		}()
		_ = prog.Run(context.Background())
	}()

	if caught != "model-update-boom" {
		t.Fatalf("expected panic to propagate, got %v", caught)
	}
	if mb.Entered() || mb.AltScreen() || mb.MouseMode() != term.MouseOff || mb.BracketedPaste() || !mb.CursorVisible() {
		t.Fatalf("panic did not restore backend modes: entered=%v alt=%v mouse=%v paste=%v cursor=%v",
			mb.Entered(), mb.AltScreen(), mb.MouseMode(), mb.BracketedPaste(), mb.CursorVisible())
	}
}
