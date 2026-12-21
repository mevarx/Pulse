// Package theme provides an immutable, token-based color theme system with
// WCAG contrast selection, JSON user theme overlays, and an instance-scoped
// registry (zero package-level mutable state).
package theme

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"
)

// Color is a lightweight 24-bit RGB color with explicit presence tracking so
// pure black (#000000) is distinguishable from an unset token. It implements
// image/color.Color.
type Color struct {
	R, G, B uint8
	Set     bool
}

// Compile-time check that Color implements image/color.Color.
var _ color.Color = Color{}

// RGB constructs a set Color from 8-bit RGB components.
func RGB(r, g, b uint8) Color {
	return Color{R: r, G: g, B: b, Set: true}
}

// ParseHex parses a 3-digit or 6-digit hex color string (with or without a
// leading '#').
func ParseHex(s string) (Color, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")

	switch len(raw) {
	case 3:
		r, err := parseHexNibble(raw[0])
		if err != nil {
			return Color{}, fmt.Errorf("theme: invalid hex color %q: %w", s, err)
		}
		g, err := parseHexNibble(raw[1])
		if err != nil {
			return Color{}, fmt.Errorf("theme: invalid hex color %q: %w", s, err)
		}
		b, err := parseHexNibble(raw[2])
		if err != nil {
			return Color{}, fmt.Errorf("theme: invalid hex color %q: %w", s, err)
		}
		return RGB(r*17, g*17, b*17), nil
	case 6:
		v, err := strconv.ParseUint(raw, 16, 32)
		if err != nil {
			return Color{}, fmt.Errorf("theme: invalid hex color %q: %w", s, err)
		}
		return RGB(uint8(v>>16), uint8(v>>8), uint8(v)), nil
	default:
		return Color{}, fmt.Errorf("theme: invalid hex color %q: expected 3 or 6 hex digits", s)
	}
}

func parseHexNibble(b byte) (uint8, error) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', nil
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, nil
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, nil
	default:
		return 0, fmt.Errorf("invalid hex digit %q", b)
	}
}

// MustHex parses s with ParseHex and panics on error.
func MustHex(s string) Color {
	c, err := ParseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// RGBA implements image/color.Color. Unset colors return transparent black.
func (c Color) RGBA() (r, g, b, a uint32) {
	if !c.Set {
		return 0, 0, 0, 0
	}
	r = uint32(c.R)
	r |= r << 8
	g = uint32(c.G)
	g |= g << 8
	b = uint32(c.B)
	b |= b << 8
	return r, g, b, 0xffff
}

// Hex formats c as "#rrggbb", or "" if unset.
func (c Color) Hex() string {
	if !c.Set {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// String returns c.Hex().
func (c Color) String() string {
	return c.Hex()
}

// MarshalJSON encodes c as a hex string or JSON null when unset.
func (c Color) MarshalJSON() ([]byte, error) {
	if !c.Set {
		return []byte("null"), nil
	}
	return json.Marshal(c.Hex())
}

// UnmarshalJSON decodes a hex color string, empty string, or JSON null.
func (c *Color) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == `""` {
		*c = Color{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("theme: color must be a hex string: %w", err)
	}
	if strings.TrimSpace(s) == "" {
		*c = Color{}
		return nil
	}
	parsed, err := ParseHex(s)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// RelativeLuminance returns the WCAG 2.1 relative luminance of c in [0, 1].
func (c Color) RelativeLuminance() float64 {
	r := linearizeSRGB(c.R)
	g := linearizeSRGB(c.G)
	b := linearizeSRGB(c.B)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func linearizeSRGB(channel uint8) float64 {
	v := float64(channel) / 255.0
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// ContrastRatio computes the WCAG 2.1 contrast ratio between a and b in [1, 21].
func ContrastRatio(a, b Color) float64 {
	l1 := a.RelativeLuminance()
	l2 := b.RelativeLuminance()
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// BadgeInk selects whichever of darkInk or lightInk achieves the higher WCAG
// contrast ratio against fill.
func BadgeInk(darkInk, lightInk, fill Color) Color {
	if ContrastRatio(darkInk, fill) >= ContrastRatio(lightInk, fill) {
		return darkInk
	}
	return lightInk
}

// Tokens defines the complete set of semantic color roles for a Pulse theme.
type Tokens struct {
	BgBase     Color `json:"bg_base,omitempty"`
	BgSubtle   Color `json:"bg_subtle,omitempty"`
	BgElevated Color `json:"bg_elevated,omitempty"`
	BgSurface  Color `json:"bg_surface,omitempty"`

	FgBase   Color `json:"fg_base,omitempty"`
	FgSubtle Color `json:"fg_subtle,omitempty"`
	FgMuted  Color `json:"fg_muted,omitempty"`

	Primary   Color `json:"primary,omitempty"`
	Secondary Color `json:"secondary,omitempty"`
	Accent    Color `json:"accent,omitempty"`
	OnPrimary Color `json:"on_primary,omitempty"`

	Info        Color `json:"info,omitempty"`
	Success     Color `json:"success,omitempty"`
	Warning     Color `json:"warning,omitempty"`
	Error       Color `json:"error,omitempty"`
	Destructive Color `json:"destructive,omitempty"`

	Separator     Color `json:"separator,omitempty"`
	Border        Color `json:"border,omitempty"`
	BorderFocused Color `json:"border_focused,omitempty"`

	ShimmerDim    Color `json:"shimmer_dim,omitempty"`
	ShimmerMid    Color `json:"shimmer_mid,omitempty"`
	ShimmerBright Color `json:"shimmer_bright,omitempty"`

	DiffInsertFg       Color `json:"diff_insert_fg,omitempty"`
	DiffInsertBg       Color `json:"diff_insert_bg,omitempty"`
	DiffInsertGutterBg Color `json:"diff_insert_gutter_bg,omitempty"`
	DiffDeleteFg       Color `json:"diff_delete_fg,omitempty"`
	DiffDeleteBg       Color `json:"diff_delete_bg,omitempty"`
	DiffDeleteGutterBg Color `json:"diff_delete_gutter_bg,omitempty"`
}

// SyntaxColors holds optional syntax highlighting overrides.
type SyntaxColors struct {
	Keyword  Color `json:"keyword,omitempty"`
	String   Color `json:"string,omitempty"`
	Number   Color `json:"number,omitempty"`
	Comment  Color `json:"comment,omitempty"`
	Function Color `json:"function,omitempty"`
	Type     Color `json:"type,omitempty"`
	Operator Color `json:"operator,omitempty"`
	Constant Color `json:"constant,omitempty"`
}

// Overrides holds optional component-specific color overrides derived from
// Tokens when not explicitly set.
type Overrides struct {
	InlineCodeFg  Color        `json:"inline_code_fg,omitempty"`
	InlineCodeBg  Color        `json:"inline_code_bg,omitempty"`
	LinkFg        Color        `json:"link_fg,omitempty"`
	PromptBorder  Color        `json:"prompt_border,omitempty"`
	PromptBg      Color        `json:"prompt_bg,omitempty"`
	PromptFg      Color        `json:"prompt_fg,omitempty"`
	BadgeDarkInk  Color        `json:"badge_dark_ink,omitempty"`
	BadgeLightInk Color        `json:"badge_light_ink,omitempty"`
	Syntax        SyntaxColors `json:"syntax,omitempty"`
}

// Theme is an immutable, fully resolved color theme value.
type Theme struct {
	Name      string    `json:"name,omitempty"`
	Label     string    `json:"label,omitempty"`
	Light     bool      `json:"light,omitempty"`
	Epoch     uint64    `json:"epoch,omitempty"`
	Tokens    Tokens    `json:"tokens,omitempty"`
	Overrides Overrides `json:"overrides,omitempty"`
}

// MissingTokens returns the names of any required semantic tokens in t.Tokens
// that are unset, in deterministic order. A complete theme returns nil.
func (t Theme) MissingTokens() []string {
	type check struct {
		name string
		c    Color
	}
	checks := []check{
		{"BgBase", t.Tokens.BgBase},
		{"BgSubtle", t.Tokens.BgSubtle},
		{"BgElevated", t.Tokens.BgElevated},
		{"BgSurface", t.Tokens.BgSurface},
		{"FgBase", t.Tokens.FgBase},
		{"FgSubtle", t.Tokens.FgSubtle},
		{"FgMuted", t.Tokens.FgMuted},
		{"Primary", t.Tokens.Primary},
		{"Secondary", t.Tokens.Secondary},
		{"Accent", t.Tokens.Accent},
		{"OnPrimary", t.Tokens.OnPrimary},
		{"Info", t.Tokens.Info},
		{"Success", t.Tokens.Success},
		{"Warning", t.Tokens.Warning},
		{"Error", t.Tokens.Error},
		{"Destructive", t.Tokens.Destructive},
		{"Separator", t.Tokens.Separator},
		{"Border", t.Tokens.Border},
		{"BorderFocused", t.Tokens.BorderFocused},
		{"ShimmerDim", t.Tokens.ShimmerDim},
		{"ShimmerMid", t.Tokens.ShimmerMid},
		{"ShimmerBright", t.Tokens.ShimmerBright},
		{"DiffInsertFg", t.Tokens.DiffInsertFg},
		{"DiffInsertBg", t.Tokens.DiffInsertBg},
		{"DiffInsertGutterBg", t.Tokens.DiffInsertGutterBg},
		{"DiffDeleteFg", t.Tokens.DiffDeleteFg},
		{"DiffDeleteBg", t.Tokens.DiffDeleteBg},
		{"DiffDeleteGutterBg", t.Tokens.DiffDeleteGutterBg},
	}

	var missing []string
	for _, ch := range checks {
		if !ch.c.Set {
			missing = append(missing, ch.name)
		}
	}
	return missing
}

// Resolve returns a copy of t with any unset Overrides derived from t.Tokens.
func (t Theme) Resolve() Theme {
	tok := t.Tokens
	ov := &t.Overrides

	if !ov.InlineCodeFg.Set {
		ov.InlineCodeFg = tok.Accent
	}
	if !ov.InlineCodeBg.Set {
		ov.InlineCodeBg = tok.BgElevated
	}
	if !ov.LinkFg.Set {
		ov.LinkFg = tok.Info
	}
	if !ov.PromptBorder.Set {
		ov.PromptBorder = tok.BorderFocused
	}
	if !ov.PromptBg.Set {
		ov.PromptBg = tok.BgSurface
	}
	if !ov.PromptFg.Set {
		ov.PromptFg = tok.FgBase
	}
	if !ov.BadgeDarkInk.Set {
		if t.Light {
			ov.BadgeDarkInk = tok.FgBase
		} else {
			ov.BadgeDarkInk = tok.BgBase
		}
	}
	if !ov.BadgeLightInk.Set {
		if t.Light {
			ov.BadgeLightInk = tok.BgBase
		} else {
			ov.BadgeLightInk = tok.FgBase
		}
	}

	syn := &ov.Syntax
	if !syn.Keyword.Set {
		syn.Keyword = tok.Primary
	}
	if !syn.String.Set {
		syn.String = tok.Success
	}
	if !syn.Number.Set {
		syn.Number = tok.Warning
	}
	if !syn.Comment.Set {
		syn.Comment = tok.FgMuted
	}
	if !syn.Function.Set {
		syn.Function = tok.Info
	}
	if !syn.Type.Set {
		syn.Type = tok.Secondary
	}
	if !syn.Operator.Set {
		syn.Operator = tok.FgSubtle
	}
	if !syn.Constant.Set {
		syn.Constant = tok.Accent
	}
	return t
}

type jsonOverridePatch struct {
	Name      *string    `json:"name"`
	Label     *string    `json:"label"`
	Light     *bool      `json:"light"`
	Tokens    *Tokens    `json:"tokens"`
	Overrides *Overrides `json:"overrides"`
}

// ParseJSONOverride overlays a JSON user theme definition onto base and bumps
// Epoch by 1. Only explicitly provided fields replace base values.
func ParseJSONOverride(base Theme, data []byte) (Theme, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return Theme{}, errors.New("theme: empty JSON override")
	}

	var patch jsonOverridePatch
	if err := json.Unmarshal(data, &patch); err != nil {
		return Theme{}, fmt.Errorf("theme: parse JSON override: %w", err)
	}

	out := base
	if patch.Name != nil && strings.TrimSpace(*patch.Name) != "" {
		out.Name = strings.TrimSpace(*patch.Name)
	}
	if patch.Label != nil && strings.TrimSpace(*patch.Label) != "" {
		out.Label = strings.TrimSpace(*patch.Label)
	}
	if patch.Light != nil {
		out.Light = *patch.Light
	}
	if patch.Tokens != nil {
		mergeTokens(&out.Tokens, *patch.Tokens)
	}
	if patch.Overrides != nil {
		mergeOverrides(&out.Overrides, *patch.Overrides)
	}

	out.Epoch = base.Epoch + 1
	return out.Resolve(), nil
}

func mergeColor(dst *Color, src Color) {
	if src.Set {
		*dst = src
	}
}

func mergeTokens(dst *Tokens, src Tokens) {
	mergeColor(&dst.BgBase, src.BgBase)
	mergeColor(&dst.BgSubtle, src.BgSubtle)
	mergeColor(&dst.BgElevated, src.BgElevated)
	mergeColor(&dst.BgSurface, src.BgSurface)
	mergeColor(&dst.FgBase, src.FgBase)
	mergeColor(&dst.FgSubtle, src.FgSubtle)
	mergeColor(&dst.FgMuted, src.FgMuted)
	mergeColor(&dst.Primary, src.Primary)
	mergeColor(&dst.Secondary, src.Secondary)
	mergeColor(&dst.Accent, src.Accent)
	mergeColor(&dst.OnPrimary, src.OnPrimary)
	mergeColor(&dst.Info, src.Info)
	mergeColor(&dst.Success, src.Success)
	mergeColor(&dst.Warning, src.Warning)
	mergeColor(&dst.Error, src.Error)
	mergeColor(&dst.Destructive, src.Destructive)
	mergeColor(&dst.Separator, src.Separator)
	mergeColor(&dst.Border, src.Border)
	mergeColor(&dst.BorderFocused, src.BorderFocused)
	mergeColor(&dst.ShimmerDim, src.ShimmerDim)
	mergeColor(&dst.ShimmerMid, src.ShimmerMid)
	mergeColor(&dst.ShimmerBright, src.ShimmerBright)
	mergeColor(&dst.DiffInsertFg, src.DiffInsertFg)
	mergeColor(&dst.DiffInsertBg, src.DiffInsertBg)
	mergeColor(&dst.DiffInsertGutterBg, src.DiffInsertGutterBg)
	mergeColor(&dst.DiffDeleteFg, src.DiffDeleteFg)
	mergeColor(&dst.DiffDeleteBg, src.DiffDeleteBg)
	mergeColor(&dst.DiffDeleteGutterBg, src.DiffDeleteGutterBg)
}

func mergeOverrides(dst *Overrides, src Overrides) {
	mergeColor(&dst.InlineCodeFg, src.InlineCodeFg)
	mergeColor(&dst.InlineCodeBg, src.InlineCodeBg)
	mergeColor(&dst.LinkFg, src.LinkFg)
	mergeColor(&dst.PromptBorder, src.PromptBorder)
	mergeColor(&dst.PromptBg, src.PromptBg)
	mergeColor(&dst.PromptFg, src.PromptFg)
	mergeColor(&dst.BadgeDarkInk, src.BadgeDarkInk)
	mergeColor(&dst.BadgeLightInk, src.BadgeLightInk)
	mergeColor(&dst.Syntax.Keyword, src.Syntax.Keyword)
	mergeColor(&dst.Syntax.String, src.Syntax.String)
	mergeColor(&dst.Syntax.Number, src.Syntax.Number)
	mergeColor(&dst.Syntax.Comment, src.Syntax.Comment)
	mergeColor(&dst.Syntax.Function, src.Syntax.Function)
	mergeColor(&dst.Syntax.Type, src.Syntax.Type)
	mergeColor(&dst.Syntax.Operator, src.Syntax.Operator)
	mergeColor(&dst.Syntax.Constant, src.Syntax.Constant)
}

// Registry is an instance-scoped collection of built-in and user themes.
// It is safe for concurrent use and stores no package-level mutable state.
type Registry struct {
	mu     sync.RWMutex
	themes map[string]Theme
	order  []string
}

// NewRegistry returns a new Registry pre-populated with the built-in themes
// (midnight, oled-mono, dawn, halo, sumi).
func NewRegistry() *Registry {
	builtins := BuiltinThemes()
	r := &Registry{
		themes: make(map[string]Theme, len(builtins)),
		order:  make([]string, 0, len(builtins)),
	}
	for _, t := range builtins {
		_ = r.Register(t)
	}
	return r
}

// Get retrieves a registered theme by name (case-insensitive).
func (r *Registry) Get(name string) (Theme, bool) {
	key := normalizeName(name)
	r.mu.RLock()
	t, ok := r.themes[key]
	r.mu.RUnlock()
	return t, ok
}

// List returns all registered themes in registration order.
func (r *Registry) List() []Theme {
	r.mu.RLock()
	out := make([]Theme, 0, len(r.order))
	for _, k := range r.order {
		out = append(out, r.themes[k])
	}
	r.mu.RUnlock()
	return out
}

// Register validates and stores t in the registry. If a theme with the same
// name already exists, it is replaced in place.
func (r *Registry) Register(t Theme) error {
	key := normalizeName(t.Name)
	if key == "" {
		return errors.New("theme: cannot register theme with empty name")
	}
	if missing := t.MissingTokens(); len(missing) > 0 {
		return fmt.Errorf("theme: %q is missing required tokens: %s", t.Name, strings.Join(missing, ", "))
	}
	resolved := t.Resolve()
	if resolved.Epoch == 0 {
		resolved.Epoch = 1
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.themes == nil {
		r.themes = make(map[string]Theme)
	}
	if _, exists := r.themes[key]; !exists {
		r.order = append(r.order, key)
	}
	r.themes[key] = resolved
	return nil
}

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
