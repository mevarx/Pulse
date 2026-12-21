package pulse

import "github.com/mevarx/Pulse/layout"

// HitRegion associates an interactive region ID with its screen-space Rect and
// compositor Z-order.
type HitRegion struct {
	ID   string
	Rect layout.Rect
	Z    int
}

// HitMap is a zero-global mouse hit-testing registry populated during layout
// or rendering and queried on MouseMsg coordinates.
//
// Its zero value is ready to use and reuses internal storage across frames
// when cleared via Reset.
type HitMap struct {
	regions []HitRegion
}

// NewHitMap constructs an empty HitMap.
func NewHitMap() *HitMap {
	return &HitMap{}
}

// Reset clears all registered hit regions while retaining backing capacity.
func (h *HitMap) Reset() {
	if h == nil {
		return
	}
	clear(h.regions)
	h.regions = h.regions[:0]
}

// Register records a clickable/interactive region. Empty rects are ignored.
func (h *HitMap) Register(id string, rect layout.Rect, z int) {
	if h == nil || rect.Empty() {
		return
	}
	h.regions = append(h.regions, HitRegion{
		ID:   id,
		Rect: rect,
		Z:    z,
	})
}

// HitTest returns the ID of the topmost region containing (x, y).
// Regions with higher Z win; ties at the same Z are broken in favor of the
// last registered region (topmost painter wins).
func (h *HitMap) HitTest(x, y int) (string, bool) {
	if h == nil || len(h.regions) == 0 {
		return "", false
	}
	found := false
	bestZ := 0
	bestID := ""
	for _, r := range h.regions {
		if !r.Rect.Contains(x, y) {
			continue
		}
		if !found || r.Z >= bestZ {
			found = true
			bestZ = r.Z
			bestID = r.ID
		}
	}
	return bestID, found
}

// Regions returns a copy of all currently registered HitRegions in
// registration order.
func (h *HitMap) Regions() []HitRegion {
	if h == nil || len(h.regions) == 0 {
		return nil
	}
	out := make([]HitRegion, len(h.regions))
	copy(out, h.regions)
	return out
}
