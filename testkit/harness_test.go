package testkit

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/layout"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

type demoTestModel struct {
	text        string
	pasted      string
	liveClock   bool
	ticks       int
	seqTrace    []string
	streamItems []string
	streamCh    <-chan string
	streamCtx   context.Context
	initCmd     pulse.Cmd
}

func (m *demoTestModel) Init() pulse.Cmd {
	if m.initCmd != nil {
		return m.initCmd
	}
	if m.streamCh != nil {
		return pulse.Stream(m.streamCtx, m.streamCh)
	}
	return nil
}

func (m *demoTestModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	switch ev := msg.(type) {
	case pulse.KeyMsg:
		switch ev.String() {
		case "ctrl+c":
			return m, pulse.Quit()
		case "enter":
			m.text += "\n"
		case "backspace":
			if len(m.text) > 0 {
				m.text = m.text[:len(m.text)-1]
			}
		default:
			if ev.Key == term.KeyRune {
				m.text += string(ev.Rune)
			}
		}
	case pulse.PasteMsg:
		m.pasted = ev.Text
	case pulse.TickMsg:
		m.ticks++
	case string:
		m.seqTrace = append(m.seqTrace, ev)
	case pulse.StreamMsg[string]:
		if !ev.Closed {
			m.streamItems = append(m.streamItems, ev.Value)
			return m, pulse.Stream(m.streamCtx, m.streamCh)
		}
	}
	return m, nil
}

func (m *demoTestModel) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	st := ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase)
	mode := "WIDE"
	if ctx.Compact {
		mode = "COMPACT"
	}
	header := fmt.Sprintf("theme=%s ep=%d layout=%s(%d) ticks=%d",
		ctx.Theme.Name, ctx.ThemeEpoch, mode, ctx.LayoutEpoch, m.ticks)
	buf.WriteString(0, 0, header, st)
	buf.WriteString(0, 1, "text="+strings.ReplaceAll(m.text, "\n", "<CR>"), st)
	if m.pasted != "" {
		buf.WriteString(0, 2, "paste="+m.pasted, st)
	}
	if len(m.streamItems) > 0 {
		buf.WriteString(0, 3, "stream="+strings.Join(m.streamItems, ","), st)
	}
	return pulse.View{
		Root:       buf,
		Background: ctx.Theme.Tokens.BgBase,
		LiveClock:  m.liveClock,
	}
}

func TestHarnessTypingPasteAndQuit(t *testing.T) {
	t.Parallel()

	m := &demoTestModel{}
	h := New(m, 80, 10)

	// Initial render produces non-empty diff.
	if len(h.LastDiffBytes()) == 0 {
		t.Fatalf("expected non-empty initial diff bytes")
	}

	h.Type("hello\n")
	h.AssertContains(t, "text=hello<CR>")
	h.AssertNotContains(t, "paste=")

	h.PressKey(term.KeyBackspace, 0)
	h.AssertContains(t, "text=hello")
	h.AssertNotContains(t, "<CR>")

	h.Paste("pasted-block")
	h.AssertContains(t, "paste=pasted-block")

	// No-op re-send of unrecognized key should produce zero diff bytes.
	h.PressKey(term.KeyF12, 0)
	if diff := h.LastDiffBytes(); len(diff) != 0 {
		t.Fatalf("expected 0 diff bytes on unchanged frame, got %d bytes", len(diff))
	}

	if h.Quit() {
		t.Fatalf("expected Quit() == false before ctrl+c")
	}
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'c', Mod: term.ModCtrl})
	if !h.Quit() {
		t.Fatalf("expected Quit() == true after ctrl+c")
	}
}

func TestHarnessResizeAndThemeEpochs(t *testing.T) {
	t.Parallel()

	m := &demoTestModel{}
	h := New(
		m,
		140, 40,
		WithTheme(theme.Midnight()),
		WithBreakpoint(layout.Breakpoint{MinWidth: 120, MinHeight: 30}),
	)

	h.AssertContains(t, "theme=midnight ep=1 layout=WIDE(0)")
	if h.Context().Compact || h.Context().LayoutEpoch != 0 || h.Context().ThemeEpoch != 1 {
		t.Fatalf("unexpected initial context: %+v", h.Context())
	}

	// Cross breakpoint into compact.
	h.Resize(80, 24)
	h.AssertContains(t, "layout=COMPACT(1)")
	if !h.Context().Compact || h.Context().LayoutEpoch != 1 {
		t.Fatalf("expected compact + epoch 1, got %+v", h.Context())
	}

	// Switch theme: ThemeEpoch bumps from 1 -> 2.
	h.SetTheme(theme.Dawn())
	h.AssertContains(t, "theme=dawn ep=2 layout=COMPACT(1)")
	if h.Context().ThemeEpoch != 2 || h.Context().Theme.Name != "dawn" {
		t.Fatalf("expected dawn + theme epoch 2, got %+v", h.Context())
	}

	// Cross back to wide: LayoutEpoch bumps to 2.
	h.Resize(130, 35)
	h.AssertContains(t, "layout=WIDE(2)")
	if h.Context().Compact || h.Context().LayoutEpoch != 2 {
		t.Fatalf("expected wide + epoch 2, got %+v", h.Context())
	}
}

func TestHarnessFakeClockAndZeroIdleTickInvariant(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

	t.Run("zero ticks when LiveClock is false", func(t *testing.T) {
		t.Parallel()

		m := &demoTestModel{liveClock: false}
		h := New(m, 80, 10, WithStartTime(start))
		h.Advance(5 * time.Second)

		if h.TicksDelivered() != 0 || m.ticks != 0 {
			t.Fatalf("expected 0 ticks while idle, got delivered=%d model=%d", h.TicksDelivered(), m.ticks)
		}
		if !h.Context().Now.Equal(start.Add(5 * time.Second)) {
			t.Fatalf("fake clock Now = %v, want %v", h.Context().Now, start.Add(5*time.Second))
		}
	})

	t.Run("20fps ticks when LiveClock is true and animated", func(t *testing.T) {
		t.Parallel()

		m := &demoTestModel{liveClock: true}
		h := New(m, 80, 10, WithStartTime(start), WithMotionPolicy(term.MotionAuto))

		h.Advance(250 * time.Millisecond)
		if h.TicksDelivered() < 4 || h.TicksDelivered() > 6 {
			t.Fatalf("expected ~5 ticks over 250ms at 20fps, got %d", h.TicksDelivered())
		}
		h.AssertContains(t, fmt.Sprintf("ticks=%d", h.TicksDelivered()))
	})

	t.Run("1fps static refresh ticks when reduced motion", func(t *testing.T) {
		t.Parallel()

		m := &demoTestModel{liveClock: true}
		h := New(m, 80, 10, WithStartTime(start), WithMotionPolicy(term.MotionReduced))

		h.Advance(3500 * time.Millisecond)
		if h.TicksDelivered() != 3 {
			t.Fatalf("expected 3 static ticks over 3.5s, got %d", h.TicksDelivered())
		}
	})
}

func TestHarnessBatchSequenceAndAsyncDrainCmds(t *testing.T) {
	t.Parallel()

	t.Run("Sequence and Batch cmds execute cleanly", func(t *testing.T) {
		t.Parallel()

		m := &demoTestModel{
			initCmd: pulse.Sequence(
				func() pulse.Msg { return "one" },
				func() pulse.Msg { return "two" },
				pulse.Batch(
					func() pulse.Msg { return "three" },
				),
			),
		}
		h := New(m, 80, 10)
		if h.Buffer() == nil {
			t.Fatalf("expected non-nil rendered buffer")
		}
		want := []string{"one", "two", "three"}
		if !reflect.DeepEqual(m.seqTrace, want) {
			t.Fatalf("seqTrace = %v, want %v", m.seqTrace, want)
		}
	})

	t.Run("DrainCmds collects async streaming commands", func(t *testing.T) {
		t.Parallel()

		ch := make(chan string, 2)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		m := &demoTestModel{streamCh: ch, streamCtx: ctx}
		h := New(m, 80, 10)

		// Channel is initially empty so New returned without blocking.
		h.AssertNotContains(t, "stream=")

		ch <- "alpha"
		ch <- "beta"
		close(ch)

		n := h.DrainCmds(500 * time.Millisecond)
		if n == 0 {
			t.Fatalf("expected DrainCmds to process streamed messages")
		}
		h.AssertContains(t, "stream=alpha,beta")
	})
}
