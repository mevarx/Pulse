package pulse

// Binding maps one or more canonical key names within a context to an action
// and human-readable help label.
type Binding struct {
	Context string
	Keys    []string
	Action  string
	Help    string
}

type keyLookup struct {
	ctx string
	key string
}

// KeyMap is an immutable, data-driven keybinding table indexed for O(1) lookup
// and ordered help generation.
type KeyMap struct {
	bindings []Binding
	byKey    map[keyLookup]int
}

// NewKeyMap constructs a KeyMap from bindings. Later bindings for the same
// (Context, Key) pair override earlier lookup entries while preserving
// registration order in HelpFor.
func NewKeyMap(bindings ...Binding) *KeyMap {
	km := &KeyMap{
		bindings: make([]Binding, 0, len(bindings)),
		byKey:    make(map[keyLookup]int, len(bindings)*2),
	}
	for _, b := range bindings {
		cp := Binding{
			Context: b.Context,
			Action:  b.Action,
			Help:    b.Help,
		}
		if len(b.Keys) > 0 {
			cp.Keys = make([]string, len(b.Keys))
			copy(cp.Keys, b.Keys)
		}
		idx := len(km.bindings)
		km.bindings = append(km.bindings, cp)
		for _, k := range cp.Keys {
			km.byKey[keyLookup{ctx: cp.Context, key: k}] = idx
		}
	}
	return km
}

// Lookup returns the Binding registered for (ctx, key), or (Binding{}, false).
func (km *KeyMap) Lookup(ctx, key string) (Binding, bool) {
	if km == nil {
		return Binding{}, false
	}
	idx, ok := km.byKey[keyLookup{ctx: ctx, key: key}]
	if !ok {
		return Binding{}, false
	}
	return cloneBinding(km.bindings[idx]), true
}

// HelpFor returns all bindings registered for ctx in registration order.
func (km *KeyMap) HelpFor(ctx string) []Binding {
	if km == nil {
		return nil
	}
	var out []Binding
	for _, b := range km.bindings {
		if b.Context == ctx {
			out = append(out, cloneBinding(b))
		}
	}
	return out
}

// KeysFor returns all canonical key strings bound to (ctx, action) in order.
func (km *KeyMap) KeysFor(ctx, action string) []string {
	if km == nil {
		return nil
	}
	var out []string
	for _, b := range km.bindings {
		if b.Context == ctx && b.Action == action {
			out = append(out, b.Keys...)
		}
	}
	return out
}

func cloneBinding(b Binding) Binding {
	cp := b
	if len(b.Keys) > 0 {
		cp.Keys = make([]string, len(b.Keys))
		copy(cp.Keys, b.Keys)
	}
	return cp
}
