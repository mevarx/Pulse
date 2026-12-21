package pulse

// FocusID uniquely identifies a focusable pane.
type FocusID string

// KeyHandler handles a routed KeyMsg and reports whether it consumed the key.
type KeyHandler func(msg KeyMsg, ctx FrameContext) (Cmd, bool)

// FocusRouter implements deterministic 5-tier keyboard dispatch precedence:
//  1. Invariant keys (e.g. "ctrl+c"): routed to active PriorityPreempt overlay
//     first (bypassing InputGrace), else the invariant handler.
//  2. PriorityPreempt overlay (with optional InputGrace absorption).
//  3. Always-global shortcuts.
//  4. Top overlay on the OverlayStack (modal overlays trap unhandled keys).
//  5. Currently focused pane.
type FocusRouter struct {
	overlays      *OverlayStack
	grace         *InputGrace
	panes         []FocusID
	paneHandlers  map[FocusID]KeyHandler
	focused       FocusID
	invariants    map[string]KeyHandler
	globals       map[string]KeyHandler
	globalHandler KeyHandler
}

// NewFocusRouter creates a FocusRouter wired to an optional OverlayStack.
func NewFocusRouter(overlays *OverlayStack) *FocusRouter {
	return &FocusRouter{
		overlays:     overlays,
		paneHandlers: make(map[FocusID]KeyHandler),
		invariants:   make(map[string]KeyHandler),
		globals:      make(map[string]KeyHandler),
	}
}

// SetOverlays attaches or replaces the OverlayStack consulted during routing.
func (r *FocusRouter) SetOverlays(overlays *OverlayStack) {
	r.overlays = overlays
}

// SetPreemptGrace attaches an optional InputGrace checked before forwarding
// non-invariant keys to a PriorityPreempt overlay.
func (r *FocusRouter) SetPreemptGrace(grace *InputGrace) {
	r.grace = grace
}

// RegisterInvariant registers a handler for an invariant key (such as "ctrl+c").
func (r *FocusRouter) RegisterInvariant(key string, handler KeyHandler) {
	if r.invariants == nil {
		r.invariants = make(map[string]KeyHandler)
	}
	r.invariants[key] = handler
}

// RegisterGlobal registers an always-global shortcut handler for key.
func (r *FocusRouter) RegisterGlobal(key string, handler KeyHandler) {
	if r.globals == nil {
		r.globals = make(map[string]KeyHandler)
	}
	r.globals[key] = handler
}

// SetGlobalHandler registers a fallback global shortcut handler evaluated
// whenever no exact RegisterGlobal entry matches.
func (r *FocusRouter) SetGlobalHandler(handler KeyHandler) {
	r.globalHandler = handler
}

// RegisterPane registers a focusable pane with an optional KeyHandler.
// If no pane is currently focused, the newly registered pane becomes focused.
func (r *FocusRouter) RegisterPane(id FocusID, handler ...KeyHandler) {
	if r.paneHandlers == nil {
		r.paneHandlers = make(map[FocusID]KeyHandler)
	}
	exists := false
	for _, p := range r.panes {
		if p == id {
			exists = true
			break
		}
	}
	if !exists {
		r.panes = append(r.panes, id)
	}
	if len(handler) > 0 && handler[0] != nil {
		r.paneHandlers[id] = handler[0]
	}
	if r.focused == "" {
		r.focused = id
	}
}

// UnregisterPane removes id from the router. If id was focused, focus shifts
// to the next remaining pane (or "" if none remain).
func (r *FocusRouter) UnregisterPane(id FocusID) {
	idx := -1
	for i, p := range r.panes {
		if p == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	r.panes = append(r.panes[:idx], r.panes[idx+1:]...)
	delete(r.paneHandlers, id)
	if r.focused == id {
		if len(r.panes) == 0 {
			r.focused = ""
		} else {
			if idx >= len(r.panes) {
				idx = 0
			}
			r.focused = r.panes[idx]
		}
	}
}

// Focus returns the currently focused pane ID.
func (r *FocusRouter) Focus() FocusID {
	return r.focused
}

// SetFocus focuses id if it is registered, returning true on success.
func (r *FocusRouter) SetFocus(id FocusID) bool {
	for _, p := range r.panes {
		if p == id {
			r.focused = id
			return true
		}
	}
	return false
}

// Cycle moves focus forward (delta > 0) or backward (delta < 0) across
// registered panes with wrap-around and returns the newly focused pane ID.
func (r *FocusRouter) Cycle(delta int) FocusID {
	n := len(r.panes)
	if n == 0 {
		r.focused = ""
		return ""
	}
	cur := 0
	for i, p := range r.panes {
		if p == r.focused {
			cur = i
			break
		}
	}
	next := (cur + delta) % n
	if next < 0 {
		next += n
	}
	r.focused = r.panes[next]
	return r.focused
}

// Panes returns a copy of all registered pane IDs in cycle order.
func (r *FocusRouter) Panes() []FocusID {
	if len(r.panes) == 0 {
		return nil
	}
	out := make([]FocusID, len(r.panes))
	copy(out, r.panes)
	return out
}

// Route dispatches a KeyMsg according to deterministic 5-tier precedence.
func (r *FocusRouter) Route(msg KeyMsg, ctx FrameContext) (Cmd, bool) {
	keyStr := msg.String()

	// Tier 1: Invariant keys (e.g., ctrl+c).
	if inv, ok := r.invariants[keyStr]; ok {
		if r.overlays != nil && r.overlays.HasPriority(PriorityPreempt) {
			if top, hasTop := r.overlays.Top(); hasTop {
				if cmd, handled := top.Update(msg, ctx); handled {
					return cmd, true
				}
			}
		}
		if inv != nil {
			return inv(msg, ctx)
		}
		return nil, false
	}

	// Tier 2: PriorityPreempt overlay (captures all non-invariant input; respects InputGrace).
	if r.overlays != nil && r.overlays.HasPriority(PriorityPreempt) {
		if r.grace != nil && r.grace.Absorb(ctx.Now) {
			return nil, true
		}
		if top, hasTop := r.overlays.Top(); hasTop {
			cmd, _ := top.Update(msg, ctx)
			return cmd, true
		}
		return nil, true
	}

	// Tier 3: Always-global shortcuts.
	if gh, ok := r.globals[keyStr]; ok && gh != nil {
		if cmd, handled := gh(msg, ctx); handled {
			return cmd, true
		}
	}
	if r.globalHandler != nil {
		if cmd, handled := r.globalHandler(msg, ctx); handled {
			return cmd, true
		}
	}

	// Tier 4: Top overlay on OverlayStack.
	if r.overlays != nil {
		if top, hasTop := r.overlays.Top(); hasTop {
			cmd, handled := top.Update(msg, ctx)
			if handled || top.Priority() >= PriorityModal {
				return cmd, true
			}
		}
	}

	// Tier 5: Focused pane.
	if r.focused != "" {
		if ph, ok := r.paneHandlers[r.focused]; ok && ph != nil {
			return ph(msg, ctx)
		}
	}

	return nil, false
}
