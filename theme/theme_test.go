package theme

import (
	"encoding/json"
	"math"
	"sync"
	"testing"
)

func TestColorParsingRGBAAndJSON(t *testing.T) {
	t.Parallel()

	c6, err := ParseHex("#7aa2f7")
	if err != nil {
		t.Fatalf("ParseHex(#7aa2f7) error: %v", err)
	}
	if !c6.Set || c6.R != 0x7a || c6.G != 0xa2 || c6.B != 0xf7 {
		t.Fatalf("unexpected RGB: %+v", c6)
	}
	if c6.Hex() != "#7aa2f7" || c6.String() != "#7aa2f7" {
		t.Fatalf("Hex() = %q, want #7aa2f7", c6.Hex())
	}

	c3, err := ParseHex("0fA")
	if err != nil {
		t.Fatalf("ParseHex(0fA) error: %v", err)
	}
	if c3 != RGB(0x00, 0xff, 0xaa) {
		t.Fatalf("ParseHex(0fA) = %+v, want #00ffaa", c3)
	}

	// Pure black is Set=true and distinct from unset zero Color{}.
	black := MustHex("#000000")
	if !black.Set {
		t.Fatal("#000000 must have Set=true")
	}
	r, g, b, a := black.RGBA()
	if r != 0 || g != 0 || b != 0 || a != 0xffff {
		t.Fatalf("black.RGBA() = (%x,%x,%x,%x), want (0,0,0,ffff)", r, g, b, a)
	}

	var unset Color
	r, g, b, a = unset.RGBA()
	if r != 0 || g != 0 || b != 0 || a != 0 || unset.Hex() != "" {
		t.Fatalf("unset Color unexpected RGBA/Hex: (%x,%x,%x,%x) %q", r, g, b, a, unset.Hex())
	}

	// Invalid hex strings fail cleanly.
	for _, bad := range []string{"", "#12", "#12345", "#1234567", "#zzzzzz", "#g00"} {
		if _, err := ParseHex(bad); err == nil {
			t.Fatalf("ParseHex(%q) expected error", bad)
		}
	}

	// JSON round-trip for set, black, and unset colors.
	type payload struct {
		A Color `json:"a"`
		B Color `json:"b"`
		C Color `json:"c"`
	}
	in := payload{A: MustHex("#123456"), B: black, C: Color{}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	var out payload
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if out != in {
		t.Fatalf("JSON round-trip mismatch: got %+v, want %+v", out, in)
	}
}

func TestContrastAndBadgeInk(t *testing.T) {
	t.Parallel()

	black := MustHex("#000000")
	white := MustHex("#ffffff")

	if lum := black.RelativeLuminance(); lum != 0 {
		t.Fatalf("black luminance = %v, want 0", lum)
	}
	if lum := white.RelativeLuminance(); math.Abs(lum-1.0) > 1e-9 {
		t.Fatalf("white luminance = %v, want 1", lum)
	}
	if cr := ContrastRatio(black, white); math.Abs(cr-21.0) > 1e-6 {
		t.Fatalf("ContrastRatio(black, white) = %v, want 21", cr)
	}
	if math.Abs(ContrastRatio(black, white)-ContrastRatio(white, black)) > 1e-9 {
		t.Fatal("ContrastRatio must be symmetric")
	}

	darkInk := MustHex("#0b1020")
	lightInk := MustHex("#ffffff")

	// Dark fill -> chooses light ink.
	if got := BadgeInk(darkInk, lightInk, MustHex("#1e293b")); got != lightInk {
		t.Fatalf("BadgeInk on dark fill = %v, want lightInk %v", got, lightInk)
	}
	// Bright yellow/cyan fill -> chooses dark ink.
	if got := BadgeInk(darkInk, lightInk, MustHex("#fde047")); got != darkInk {
		t.Fatalf("BadgeInk on bright fill = %v, want darkInk %v", got, darkInk)
	}
}

func TestBuiltinThemesCompleteAndHighContrast(t *testing.T) {
	t.Parallel()

	themes := BuiltinThemes()
	if len(themes) != 5 {
		t.Fatalf("len(BuiltinThemes()) = %d, want 5", len(themes))
	}

	for _, th := range themes {
		if missing := th.MissingTokens(); len(missing) != 0 {
			t.Fatalf("theme %q has missing tokens: %v", th.Name, missing)
		}
		if th.Epoch == 0 {
			t.Fatalf("theme %q has Epoch == 0", th.Name)
		}
		if cr := ContrastRatio(th.Tokens.FgBase, th.Tokens.BgBase); cr < 7.0 {
			t.Fatalf("theme %q FgBase/BgBase contrast = %.2f, want >= 7.0", th.Name, cr)
		}
		if cr := ContrastRatio(th.Tokens.OnPrimary, th.Tokens.Primary); cr < 4.5 {
			t.Fatalf("theme %q OnPrimary/Primary contrast = %.2f, want >= 4.5", th.Name, cr)
		}
		// Verify BadgeInk picks high-contrast ink on Primary and Error fills.
		for _, fill := range []Color{th.Tokens.Primary, th.Tokens.Error} {
			ink := BadgeInk(th.Overrides.BadgeDarkInk, th.Overrides.BadgeLightInk, fill)
			if cr := ContrastRatio(ink, fill); cr < 4.5 {
				t.Fatalf("theme %q BadgeInk contrast on %v = %.2f, want >= 4.5", th.Name, fill, cr)
			}
		}
	}

	if OLEDMono().Tokens.BgBase != MustHex("#000000") {
		t.Fatalf("oled-mono BgBase = %v, want #000000", OLEDMono().Tokens.BgBase)
	}
	if !Dawn().Light {
		t.Fatal("dawn must have Light=true")
	}
	if Midnight().Light || OLEDMono().Light || Halo().Light || Sumi().Light {
		t.Fatal("midnight, oled-mono, halo, and sumi must have Light=false")
	}

	// Verify exact Winmarchy Halo & Sumi anchor tokens.
	halo := Halo()
	if halo.Name != "halo" || halo.Label != "Winmarchy Halo" ||
		halo.Tokens.BgBase != MustHex("#090a0d") ||
		halo.Tokens.BgSurface != MustHex("#1f2b3d") ||
		halo.Tokens.Primary != MustHex("#9cc5f8") ||
		halo.Tokens.Accent != MustHex("#7ec4cf") {
		t.Fatalf("Halo() tokens mismatch: %+v", halo)
	}

	sumi := Sumi()
	if sumi.Name != "sumi" || sumi.Label != "Sumi Ink" ||
		sumi.Tokens.BgBase != MustHex("#020202") ||
		sumi.Tokens.BgSurface != MustHex("#2b3030") ||
		sumi.Tokens.Primary != MustHex("#a1cebc") ||
		sumi.Tokens.Error != MustHex("#fef9ea") {
		t.Fatalf("Sumi() tokens mismatch: %+v", sumi)
	}
	if ink := BadgeInk(sumi.Overrides.BadgeDarkInk, sumi.Overrides.BadgeLightInk, sumi.Tokens.Error); ink != sumi.Overrides.BadgeDarkInk {
		t.Fatalf("Sumi BadgeInk on bright Error = %v, want dark ink %v", ink, sumi.Overrides.BadgeDarkInk)
	}
}

func TestMissingTokens(t *testing.T) {
	t.Parallel()

	var empty Theme
	missing := empty.MissingTokens()
	if len(missing) != 28 {
		t.Fatalf("empty theme missing count = %d, want 28 (%v)", len(missing), missing)
	}

	partial := Midnight()
	partial.Tokens.BgBase = Color{}
	partial.Tokens.DiffDeleteGutterBg = Color{}
	missing = partial.MissingTokens()
	if len(missing) != 2 || missing[0] != "BgBase" || missing[1] != "DiffDeleteGutterBg" {
		t.Fatalf("partial missing = %v, want [BgBase DiffDeleteGutterBg]", missing)
	}
}

func TestParseJSONOverride(t *testing.T) {
	t.Parallel()

	base := Midnight()
	patchJSON := []byte(`{
		"name": "midnight-custom",
		"label": "Midnight Custom",
		"tokens": {
			"primary": "#ff00aa",
			"bg_base": "#000000"
		},
		"overrides": {
			"link_fg": "#00ffcc",
			"syntax": {
				"keyword": "#ffaa00"
			}
		}
	}`)

	derived, err := ParseJSONOverride(base, patchJSON)
	if err != nil {
		t.Fatalf("ParseJSONOverride error: %v", err)
	}
	if derived.Name != "midnight-custom" || derived.Label != "Midnight Custom" {
		t.Fatalf("unexpected name/label: %q / %q", derived.Name, derived.Label)
	}
	if derived.Epoch != base.Epoch+1 {
		t.Fatalf("Epoch = %d, want %d", derived.Epoch, base.Epoch+1)
	}
	if derived.Tokens.Primary != MustHex("#ff00aa") {
		t.Fatalf("Primary = %v, want #ff00aa", derived.Tokens.Primary)
	}
	if derived.Tokens.BgBase != MustHex("#000000") {
		t.Fatalf("BgBase = %v, want #000000", derived.Tokens.BgBase)
	}
	if derived.Tokens.FgBase != base.Tokens.FgBase {
		t.Fatalf("untouched token FgBase changed: %v != %v", derived.Tokens.FgBase, base.Tokens.FgBase)
	}
	if derived.Overrides.LinkFg != MustHex("#00ffcc") {
		t.Fatalf("LinkFg = %v, want #00ffcc", derived.Overrides.LinkFg)
	}
	if derived.Overrides.Syntax.Keyword != MustHex("#ffaa00") {
		t.Fatalf("Syntax.Keyword = %v, want #ffaa00", derived.Overrides.Syntax.Keyword)
	}
	if derived.Overrides.Syntax.String != base.Overrides.Syntax.String {
		t.Fatal("untouched syntax override should remain from base")
	}
	if missing := derived.MissingTokens(); len(missing) != 0 {
		t.Fatalf("derived theme missing tokens: %v", missing)
	}

	// Explicit light=true toggle works; base remains unchanged.
	lightCopy, err := ParseJSONOverride(base, []byte(`{"light": true}`))
	if err != nil {
		t.Fatalf("light override error: %v", err)
	}
	if !lightCopy.Light || base.Light {
		t.Fatalf("light override failed: lightCopy=%v base=%v", lightCopy.Light, base.Light)
	}

	// Error cases.
	for _, bad := range []string{"", "   ", "{bad json", `{"tokens":{"primary":"not-a-color"}}`} {
		if _, err := ParseJSONOverride(base, []byte(bad)); err == nil {
			t.Fatalf("ParseJSONOverride(%q) expected error", bad)
		}
	}
}

func TestRegistryIsolationAndConcurrency(t *testing.T) {
	t.Parallel()

	r1 := NewRegistry()
	r2 := NewRegistry()

	list := r1.List()
	if len(list) != 5 ||
		list[0].Name != "midnight" ||
		list[1].Name != "oled-mono" ||
		list[2].Name != "dawn" ||
		list[3].Name != "halo" ||
		list[4].Name != "sumi" {
		t.Fatalf("unexpected default registry list: %+v", list)
	}
	if got, ok := r1.Get("halo"); !ok || got.Label != "Winmarchy Halo" {
		t.Fatalf("Get(halo) = (%+v, %v)", got, ok)
	}
	if got, ok := r1.Get("sumi"); !ok || got.Label != "Sumi Ink" {
		t.Fatalf("Get(sumi) = (%+v, %v)", got, ok)
	}

	// Case-insensitive lookup.
	if got, ok := r1.Get("MIDNIGHT"); !ok || got.Name != "midnight" {
		t.Fatalf("Get(MIDNIGHT) = (%+v, %v)", got, ok)
	}
	if _, ok := r1.Get("nonexistent"); ok {
		t.Fatal("expected miss for nonexistent theme")
	}

	// Registering in r1 does not leak into r2 (zero global state).
	custom, err := ParseJSONOverride(Dawn(), []byte(`{"name":"solar","label":"Solar"}`))
	if err != nil {
		t.Fatalf("ParseJSONOverride error: %v", err)
	}
	if err := r1.Register(custom); err != nil {
		t.Fatalf("Register(custom) error: %v", err)
	}
	if _, ok := r1.Get("solar"); !ok {
		t.Fatal("r1 should contain solar")
	}
	if _, ok := r2.Get("solar"); ok {
		t.Fatal("r2 must NOT contain themes registered in r1")
	}

	// Validation errors.
	if err := r1.Register(Theme{}); err == nil {
		t.Fatal("Register(empty) expected error")
	}
	incomplete := Midnight()
	incomplete.Name = "broken"
	incomplete.Tokens.Primary = Color{}
	if err := r1.Register(incomplete); err == nil {
		t.Fatal("Register(incomplete) expected error")
	}

	// Concurrent safety under -race.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_, _ = r1.Get("midnight")
				_ = r1.List()
				th := Midnight()
				th.Name = "midnight"
				th.Epoch = uint64(id*100 + j + 1)
				_ = r1.Register(th)
			}
		}(i)
	}
	wg.Wait()
}
