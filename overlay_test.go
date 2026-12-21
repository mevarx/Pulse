package pulse

import (
	"reflect"
	"testing"
	"time"

	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
)

type stubOverlay struct {
	id       string
	prio     Priority
	onUpdate func(Msg, FrameContext) (Cmd, bool)
	seen     []Msg
}

func (o *stubOverlay) ID() string         { return o.id }
func (o *stubOverlay) Priority() Priority { return o.prio }
func (o *stubOverlay) Update(msg Msg, ctx FrameContext) (Cmd, bool) {
	o.seen = append(o.seen, msg)
	if o.onUpdate != nil {
		return o.onUpdate(msg, ctx)
	}
	return nil, true
}
func (o *stubOverlay) Render(FrameContext, *gfx.Buffer) {}

func TestOverlayStackPreemptionInvariants(t *testing.T) {
	t.Parallel()

	s := NewOverlayStack()
	if !s.Empty() || s.Len() != 0 {
		t.Fatalf("new stack should be empty")
	}
	if s.Push(nil) {
		t.Fatalf("Push(nil) must return false")
	}

	toast := &stubOverlay{id: "toast", prio: PriorityNormal}
	palette := &stubOverlay{id: "palette", prio: PriorityModal}
	if !s.Push(toast) || !s.Push(palette) {
		t.Fatalf("expected normal and modal push to succeed")
	}
	if s.Len() != 2 || !s.Has("toast") || !s.Has("palette") || !s.HasPriority(PriorityModal) {
		t.Fatalf("unexpected stack state after normal+modal push")
	}

	// Pushing PriorityPreempt clears ALL lower overlays.
	approval := &stubOverlay{id: "approval-1", prio: PriorityPreempt}
	if !s.Push(approval) {
		t.Fatalf("expected preempt push to succeed")
	}
	if s.Len() != 1 || s.Has("toast") || s.Has("palette") || !s.Has("approval-1") || !s.HasPriority(PriorityPreempt) {
		t.Fatalf("preempt push failed to clear lower overlays: len=%d all=%v", s.Len(), s.All())
	}

	// While PriorityPreempt is active, any non-preempt push MUST be blocked.
	if s.Push(&stubOverlay{id: "new-toast", prio: PriorityNormal}) {
		t.Fatalf("PriorityNormal push must be blocked while PriorityPreempt is active")
	}
	if s.Push(&stubOverlay{id: "new-modal", prio: PriorityModal}) {
		t.Fatalf("PriorityModal push must be blocked while PriorityPreempt is active")
	}
	if s.Len() != 1 {
		t.Fatalf("blocked pushes mutated stack len: %d", s.Len())
	}

	// Another PriorityPreempt overlay IS allowed.
	approval2 := &stubOverlay{id: "approval-2", prio: PriorityPreempt}
	if !s.Push(approval2) || s.Len() != 2 {
		t.Fatalf("second PriorityPreempt push should succeed")
	}
	top, ok := s.Top()
	if !ok || top.ID() != "approval-2" {
		t.Fatalf("Top() = (%v, %v), want approval-2", top, ok)
	}

	// PopID removes middle/specific overlay cleanly.
	popped, ok := s.PopID("approval-1")
	if !ok || popped.ID() != "approval-1" || s.Len() != 1 {
		t.Fatalf("PopID(approval-1) = (%v, %v), len=%d", popped, ok, s.Len())
	}

	// Pop remaining preempt overlay -> normal/modal pushes allowed again.
	popped, ok = s.Pop()
	if !ok || popped.ID() != "approval-2" || !s.Empty() {
		t.Fatalf("Pop() = (%v, %v), empty=%v", popped, ok, s.Empty())
	}
	if !s.Push(palette) {
		t.Fatalf("modal push should succeed after preempt cleared")
	}
}

func TestInputGraceTimingCapAndReopenSkip(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("quiet window expires cleanly without input", func(t *testing.T) {
		t.Parallel()
		var g InputGrace
		g.Open("approve-1", t0)

		if !g.Active(t0) {
			t.Fatalf("expected grace active at open")
		}
		if g.Absorb(t0.Add(DefaultQuietWindow)) {
			t.Fatalf("expected key at exact QuietWindow to pass through")
		}
		if g.Active(t0.Add(DefaultQuietWindow)) {
			t.Fatalf("expected grace inactive after expiration")
		}
	})

	t.Run("absorbed keys restart quiet window up to MaxCap", func(t *testing.T) {
		t.Parallel()
		var g InputGrace
		g.Open("approve-2", t0)

		// Keys every 300ms (< 425ms QuietWindow) keep extending until 1500ms MaxCap.
		for _, ms := range []time.Duration{300, 600, 900, 1200, 1499} {
			if !g.Absorb(t0.Add(ms * time.Millisecond)) {
				t.Fatalf("expected key at +%dms to be absorbed", ms)
			}
		}
		// At exact MaxCap (1500ms), grace MUST stop absorbing even though last key was 1ms ago!
		if g.Absorb(t0.Add(DefaultMaxCap)) {
			t.Fatalf("expected key at MaxCap (%v) NOT to be absorbed", DefaultMaxCap)
		}
		// Subsequent keys continue passing through.
		if g.Absorb(t0.Add(DefaultMaxCap + 10*time.Millisecond)) {
			t.Fatalf("expected subsequent key after MaxCap not to be absorbed")
		}
	})

	t.Run("reopen same ID within ReopenSkip skips grace", func(t *testing.T) {
		t.Parallel()
		var g InputGrace
		g.Open("approve-same", t0)
		g.Close(t0.Add(200 * time.Millisecond))

		// Reopen same ID 300ms later (<= 500ms ReopenSkip): grace skipped.
		reopenAt := t0.Add(500 * time.Millisecond)
		g.Open("approve-same", reopenAt)
		if g.Absorb(reopenAt.Add(10 * time.Millisecond)) {
			t.Fatalf("expected grace to be skipped on rapid reopen of same ID")
		}
	})

	t.Run("reopen different ID or after ReopenSkip arms grace", func(t *testing.T) {
		t.Parallel()
		var g InputGrace
		g.Open("approve-a", t0)
		g.Close(t0.Add(100 * time.Millisecond))

		// Different ID within 500ms still arms grace.
		g.Open("approve-b", t0.Add(200*time.Millisecond))
		if !g.Absorb(t0.Add(250 * time.Millisecond)) {
			t.Fatalf("expected grace to arm for different ID")
		}

		// Same ID after > 500ms arms grace again.
		g.Close(t0.Add(300 * time.Millisecond))
		g.Open("approve-b", t0.Add(900*time.Millisecond))
		if !g.Absorb(t0.Add(950 * time.Millisecond)) {
			t.Fatalf("expected grace to arm when reopened after ReopenSkip")
		}
	})
}

func TestKeyMapLookupHelpAndKeys(t *testing.T) {
	t.Parallel()

	km := NewKeyMap(
		Binding{Context: "global", Keys: []string{"ctrl+c", "q"}, Action: "quit", Help: "Quit"},
		Binding{Context: "global", Keys: []string{"?"}, Action: "help", Help: "Toggle help"},
		Binding{Context: "list", Keys: []string{"j", "down"}, Action: "next", Help: "Next item"},
		Binding{Context: "list", Keys: []string{"k", "up"}, Action: "prev", Help: "Previous item"},
	)

	b, ok := km.Lookup("global", "ctrl+c")
	if !ok || b.Action != "quit" || b.Help != "Quit" {
		t.Fatalf("Lookup(global, ctrl+c) = (%+v, %v)", b, ok)
	}
	if _, ok := km.Lookup("list", "ctrl+c"); ok {
		t.Fatalf("Lookup should not bleed across contexts")
	}

	help := km.HelpFor("list")
	if len(help) != 2 || help[0].Action != "next" || help[1].Action != "prev" {
		t.Fatalf("HelpFor(list) = %+v", help)
	}
	// Mutating returned slice must not mutate KeyMap.
	help[0].Keys[0] = "mutated"
	keys := km.KeysFor("list", "next")
	if !reflect.DeepEqual(keys, []string{"j", "down"}) {
		t.Fatalf("KeysFor(list, next) = %v, want [j down]", keys)
	}
}

func TestFocusRouterPrecedence(t *testing.T) {
	t.Parallel()

	overlays := NewOverlayStack()
	var grace InputGrace
	router := NewFocusRouter(overlays)
	router.SetPreemptGrace(&grace)

	var trace []string
	record := func(tag string) KeyHandler {
		return func(msg KeyMsg, ctx FrameContext) (Cmd, bool) {
			trace = append(trace, tag+":"+msg.String())
			return nil, true
		}
	}

	router.RegisterInvariant("ctrl+c", record("inv"))
	router.RegisterGlobal("?", record("global"))
	router.RegisterPane("chat", record("pane-chat"))
	router.RegisterPane("sidebar", record("pane-sidebar"))

	if router.Focus() != "chat" {
		t.Fatalf("initial focus = %q, want chat", router.Focus())
	}
	if got := router.Cycle(1); got != "sidebar" {
		t.Fatalf("Cycle(1) = %q, want sidebar", got)
	}
	if got := router.Cycle(-1); got != "chat" {
		t.Fatalf("Cycle(-1) = %q, want chat", got)
	}
	if router.SetFocus("nonexistent") {
		t.Fatalf("SetFocus(nonexistent) should return false")
	}

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	fc := func(now time.Time) FrameContext { return FrameContext{Now: now} }
	key := func(r rune, mod term.Mod) KeyMsg {
		return KeyMsg{KeyEvent: term.KeyEvent{Key: term.KeyRune, Rune: r, Mod: mod}}
	}

	// Tier 5: Focused pane receives ordinary keys.
	router.Route(key('a', 0), fc(t0))
	// Tier 3: Global shortcut preempts focused pane.
	router.Route(key('?', 0), fc(t0))
	// Tier 1: Invariant preempts everything when no preempt overlay is present.
	router.Route(key('c', term.ModCtrl), fc(t0))

	// Tier 4: Modal overlay intercepts pane keys, while global '?' still beats modal.
	modal := &stubOverlay{
		id:   "modal",
		prio: PriorityModal,
		onUpdate: func(m Msg, _ FrameContext) (Cmd, bool) {
			trace = append(trace, "modal:"+m.(KeyMsg).String())
			return nil, true
		},
	}
	overlays.Push(modal)
	router.Route(key('a', 0), fc(t0))
	router.Route(key('?', 0), fc(t0))

	// Tier 2: PriorityPreempt overlay beats global '?' and obeys InputGrace.
	preempt := &stubOverlay{
		id:   "approval",
		prio: PriorityPreempt,
		onUpdate: func(m Msg, _ FrameContext) (Cmd, bool) {
			trace = append(trace, "preempt:"+m.(KeyMsg).String())
			return nil, true
		},
	}
	overlays.Push(preempt)
	grace.Open("approval", t0)

	// Within grace window: 'y' and '?' are absorbed (never delivered to preempt or global!).
	router.Route(key('y', 0), fc(t0.Add(100*time.Millisecond)))
	router.Route(key('?', 0), fc(t0.Add(200*time.Millisecond)))

	// Tier 1 invariant ctrl+c STILL reaches preempt overlay immediately (bypasses grace!).
	router.Route(key('c', term.ModCtrl), fc(t0.Add(250*time.Millisecond)))

	// After QuietWindow passes (last absorbed key was at +200ms -> expires at +625ms):
	router.Route(key('y', 0), fc(t0.Add(700*time.Millisecond)))

	want := []string{
		"pane-chat:a",
		"global:?",
		"inv:ctrl+c",
		"modal:a",
		"global:?",
		"preempt:ctrl+c",
		"preempt:y",
	}
	if !reflect.DeepEqual(trace, want) {
		t.Fatalf("routing trace mismatch:\ngot:  %v\nwant: %v", trace, want)
	}
}
