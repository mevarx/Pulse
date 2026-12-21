package pulse

import "github.com/mevarx/Pulse/gfx"

// Priority ranks an Overlay's preemption and focus-capture level.
type Priority uint8

const (
	// PriorityNormal is a standard non-blocking overlay (e.g., tooltip, toast).
	PriorityNormal Priority = iota
	// PriorityModal is a modal dialog that captures input above panes.
	PriorityModal
	// PriorityPreempt is a security/approval overlay that clears lower overlays
	// and blocks any non-preempt overlay from being pushed while active.
	PriorityPreempt
)

// Overlay represents a stacked UI surface rendered above the base view.
type Overlay interface {
	ID() string
	Priority() Priority
	Update(msg Msg, ctx FrameContext) (Cmd, bool)
	Render(ctx FrameContext, buf *gfx.Buffer)
}

// OverlayStack maintains a deterministic Z-ordered stack of overlays with
// PriorityPreempt security preemption invariants.
//
// Its zero value is ready for use.
type OverlayStack struct {
	items []Overlay
}

// NewOverlayStack constructs an empty OverlayStack.
func NewOverlayStack() *OverlayStack {
	return &OverlayStack{}
}

// Push adds o to the top of the stack.
//
// Security invariant:
//   - If o has PriorityPreempt, all existing overlays with priority < PriorityPreempt
//     are immediately cleared before pushing o.
//   - While any PriorityPreempt overlay is on the stack, pushing any overlay with
//     priority < PriorityPreempt is blocked and returns false.
//
// If an overlay with the same non-empty ID already exists in the stack, it is
// moved to the top and replaced with o.
func (s *OverlayStack) Push(o Overlay) bool {
	if o == nil {
		return false
	}

	if o.Priority() == PriorityPreempt {
		// Clear all lower-priority overlays.
		kept := s.items[:0]
		for _, existing := range s.items {
			if existing.Priority() == PriorityPreempt && (o.ID() == "" || existing.ID() != o.ID()) {
				kept = append(kept, existing)
			}
		}
		// Nil trailing references for GC.
		clear(s.items[len(kept):])
		s.items = append(kept, o)
		return true
	}

	// Block lower-priority overlays while any PriorityPreempt overlay is active.
	if s.HasPriority(PriorityPreempt) {
		return false
	}

	// Deduplicate by ID so pushing an already-open overlay raises/replaces it.
	if id := o.ID(); id != "" {
		for i, existing := range s.items {
			if existing.ID() == id {
				copy(s.items[i:], s.items[i+1:])
				s.items[len(s.items)-1] = nil
				s.items = s.items[:len(s.items)-1]
				break
			}
		}
	}

	s.items = append(s.items, o)
	return true
}

// Pop removes and returns the topmost overlay, or (nil, false) if empty.
func (s *OverlayStack) Pop() (Overlay, bool) {
	if len(s.items) == 0 {
		return nil, false
	}
	idx := len(s.items) - 1
	top := s.items[idx]
	s.items[idx] = nil
	s.items = s.items[:idx]
	return top, true
}

// PopID removes and returns the topmost overlay matching id, or (nil, false).
func (s *OverlayStack) PopID(id string) (Overlay, bool) {
	for i := len(s.items) - 1; i >= 0; i-- {
		if s.items[i].ID() == id {
			found := s.items[i]
			copy(s.items[i:], s.items[i+1:])
			s.items[len(s.items)-1] = nil
			s.items = s.items[:len(s.items)-1]
			return found, true
		}
	}
	return nil, false
}

// Has reports whether an overlay with the given ID is currently on the stack.
func (s *OverlayStack) Has(id string) bool {
	for _, o := range s.items {
		if o.ID() == id {
			return true
		}
	}
	return false
}

// HasPriority reports whether any overlay on the stack has priority p.
func (s *OverlayStack) HasPriority(p Priority) bool {
	for _, o := range s.items {
		if o.Priority() == p {
			return true
		}
	}
	return false
}

// Top returns the topmost overlay without removing it, or (nil, false) if empty.
func (s *OverlayStack) Top() (Overlay, bool) {
	if len(s.items) == 0 {
		return nil, false
	}
	return s.items[len(s.items)-1], true
}

// Empty reports whether the stack contains no overlays.
func (s *OverlayStack) Empty() bool {
	return len(s.items) == 0
}

// Len returns the number of overlays on the stack.
func (s *OverlayStack) Len() int {
	return len(s.items)
}

// All returns a copy of all overlays in bottom-to-top render order.
func (s *OverlayStack) All() []Overlay {
	if len(s.items) == 0 {
		return nil
	}
	out := make([]Overlay, len(s.items))
	copy(out, s.items)
	return out
}
