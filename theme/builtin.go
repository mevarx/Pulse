package theme

// BuiltinThemes returns fresh copies of all built-in themes in display order.
func BuiltinThemes() []Theme {
	return []Theme{
		Midnight(),
		OLEDMono(),
		Dawn(),
	}
}

// Midnight returns the default dark theme: true obsidian black surfaces paired
// with restrained zinc neutrals and warm coral, gold, orchid, and emerald accents.
func Midnight() Theme {
	return Theme{
		Name:  "midnight",
		Label: "Midnight",
		Light: false,
		Epoch: 1,
		Tokens: Tokens{
			BgBase:     MustHex("#050505"),
			BgSubtle:   MustHex("#0b0b0c"),
			BgElevated: MustHex("#141416"),
			BgSurface:  MustHex("#1f1f22"),

			FgBase:   MustHex("#f4f4f5"),
			FgSubtle: MustHex("#a1a1aa"),
			FgMuted:  MustHex("#626269"),

			Primary:   MustHex("#ff7b54"),
			Secondary: MustHex("#c084fc"),
			Accent:    MustHex("#fbbf24"),
			OnPrimary: MustHex("#09090b"),

			Info:        MustHex("#a1a1aa"),
			Success:     MustHex("#4ade80"),
			Warning:     MustHex("#fbbf24"),
			Error:       MustHex("#fb7185"),
			Destructive: MustHex("#f43f5e"),

			Separator:     MustHex("#1f1f22"),
			Border:        MustHex("#2c2c31"),
			BorderFocused: MustHex("#ff7b54"),

			ShimmerDim:    MustHex("#52525b"),
			ShimmerMid:    MustHex("#a1a1aa"),
			ShimmerBright: MustHex("#ffffff"),

			DiffInsertFg:       MustHex("#86efac"),
			DiffInsertBg:       MustHex("#071a0e"),
			DiffInsertGutterBg: MustHex("#0d2b18"),
			DiffDeleteFg:       MustHex("#fda4af"),
			DiffDeleteBg:       MustHex("#1f090e"),
			DiffDeleteGutterBg: MustHex("#301018"),
		},
		Overrides: Overrides{
			InlineCodeFg:  MustHex("#fbbf24"),
			InlineCodeBg:  MustHex("#141416"),
			LinkFg:        MustHex("#ff7b54"),
			PromptBorder:  MustHex("#ff7b54"),
			PromptBg:      MustHex("#0b0b0c"),
			PromptFg:      MustHex("#f4f4f5"),
			BadgeDarkInk:  MustHex("#09090b"),
			BadgeLightInk: MustHex("#f4f4f5"),
			Syntax: SyntaxColors{
				Keyword:  MustHex("#c084fc"),
				String:   MustHex("#4ade80"),
				Number:   MustHex("#fbbf24"),
				Comment:  MustHex("#626269"),
				Function: MustHex("#ff7b54"),
				Type:     MustHex("#e4e4e7"),
				Operator: MustHex("#a1a1aa"),
				Constant: MustHex("#fb7185"),
			},
		},
	}
}

// OLEDMono returns a pure-black monochrome dark theme tailored for OLED
// displays.
func OLEDMono() Theme {
	return Theme{
		Name:  "oled-mono",
		Label: "OLED Mono",
		Light: false,
		Epoch: 1,
		Tokens: Tokens{
			BgBase:     MustHex("#000000"),
			BgSubtle:   MustHex("#0a0a0a"),
			BgElevated: MustHex("#141414"),
			BgSurface:  MustHex("#1e1e1e"),

			FgBase:   MustHex("#f5f5f5"),
			FgSubtle: MustHex("#b8b8b8"),
			FgMuted:  MustHex("#737373"),

			Primary:   MustHex("#ffffff"),
			Secondary: MustHex("#d4d4d4"),
			Accent:    MustHex("#a3a3a3"),
			OnPrimary: MustHex("#000000"),

			Info:        MustHex("#d4d4d4"),
			Success:     MustHex("#86efac"),
			Warning:     MustHex("#fde047"),
			Error:       MustHex("#fca5a5"),
			Destructive: MustHex("#f87171"),

			Separator:     MustHex("#262626"),
			Border:        MustHex("#333333"),
			BorderFocused: MustHex("#ffffff"),

			ShimmerDim:    MustHex("#525252"),
			ShimmerMid:    MustHex("#a3a3a3"),
			ShimmerBright: MustHex("#ffffff"),

			DiffInsertFg:       MustHex("#86efac"),
			DiffInsertBg:       MustHex("#071a0e"),
			DiffInsertGutterBg: MustHex("#0d2b18"),
			DiffDeleteFg:       MustHex("#fca5a5"),
			DiffDeleteBg:       MustHex("#1f0909"),
			DiffDeleteGutterBg: MustHex("#331010"),
		},
		Overrides: Overrides{
			InlineCodeFg:  MustHex("#ffffff"),
			InlineCodeBg:  MustHex("#141414"),
			LinkFg:        MustHex("#e5e5e5"),
			PromptBorder:  MustHex("#ffffff"),
			PromptBg:      MustHex("#0a0a0a"),
			PromptFg:      MustHex("#f5f5f5"),
			BadgeDarkInk:  MustHex("#000000"),
			BadgeLightInk: MustHex("#ffffff"),
			Syntax: SyntaxColors{
				Keyword:  MustHex("#ffffff"),
				String:   MustHex("#d4d4d4"),
				Number:   MustHex("#e5e5e5"),
				Comment:  MustHex("#737373"),
				Function: MustHex("#f5f5f5"),
				Type:     MustHex("#a3a3a3"),
				Operator: MustHex("#b8b8b8"),
				Constant: MustHex("#e5e5e5"),
			},
		},
	}
}

// Dawn returns an explicit light theme with high-contrast ink on warm paper
// surfaces.
func Dawn() Theme {
	return Theme{
		Name:  "dawn",
		Label: "Dawn",
		Light: true,
		Epoch: 1,
		Tokens: Tokens{
			BgBase:     MustHex("#faf8f5"),
			BgSubtle:   MustHex("#f2efe9"),
			BgElevated: MustHex("#e8e4dc"),
			BgSurface:  MustHex("#ffffff"),

			FgBase:   MustHex("#1e2028"),
			FgSubtle: MustHex("#4b5162"),
			FgMuted:  MustHex("#767d8f"),

			Primary:   MustHex("#2563eb"),
			Secondary: MustHex("#7c3aed"),
			Accent:    MustHex("#0e7490"),
			OnPrimary: MustHex("#ffffff"),

			Info:        MustHex("#0284c7"),
			Success:     MustHex("#15803d"),
			Warning:     MustHex("#b45309"),
			Error:       MustHex("#dc2626"),
			Destructive: MustHex("#b91c1c"),

			Separator:     MustHex("#dcd7ce"),
			Border:        MustHex("#c8c2b7"),
			BorderFocused: MustHex("#2563eb"),

			ShimmerDim:    MustHex("#767d8f"),
			ShimmerMid:    MustHex("#4b5162"),
			ShimmerBright: MustHex("#111318"),

			DiffInsertFg:       MustHex("#14532d"),
			DiffInsertBg:       MustHex("#dcfce7"),
			DiffInsertGutterBg: MustHex("#bbf7d0"),
			DiffDeleteFg:       MustHex("#7f1d1d"),
			DiffDeleteBg:       MustHex("#fee2e2"),
			DiffDeleteGutterBg: MustHex("#fecaca"),
		},
		Overrides: Overrides{
			InlineCodeFg:  MustHex("#0e7490"),
			InlineCodeBg:  MustHex("#e8e4dc"),
			LinkFg:        MustHex("#2563eb"),
			PromptBorder:  MustHex("#2563eb"),
			PromptBg:      MustHex("#ffffff"),
			PromptFg:      MustHex("#1e2028"),
			BadgeDarkInk:  MustHex("#111318"),
			BadgeLightInk: MustHex("#ffffff"),
			Syntax: SyntaxColors{
				Keyword:  MustHex("#7c3aed"),
				String:   MustHex("#15803d"),
				Number:   MustHex("#b45309"),
				Comment:  MustHex("#767d8f"),
				Function: MustHex("#2563eb"),
				Type:     MustHex("#0e7490"),
				Operator: MustHex("#4b5162"),
				Constant: MustHex("#be185d"),
			},
		},
	}
}
