package theme

// BuiltinThemes returns fresh copies of all built-in themes in display order.
func BuiltinThemes() []Theme {
	return []Theme{
		Midnight(),
		OLEDMono(),
		Dawn(),
		Halo(),
		Sumi(),
	}
}

// Midnight returns the default dark theme.
func Midnight() Theme {
	return Theme{
		Name:  "midnight",
		Label: "Midnight",
		Light: false,
		Epoch: 1,
		Tokens: Tokens{
			BgBase:     MustHex("#0f111a"),
			BgSubtle:   MustHex("#161926"),
			BgElevated: MustHex("#1e2235"),
			BgSurface:  MustHex("#252a40"),

			FgBase:   MustHex("#e6edf3"),
			FgSubtle: MustHex("#a9b4c8"),
			FgMuted:  MustHex("#6b768f"),

			Primary:   MustHex("#7aa2f7"),
			Secondary: MustHex("#bb9af7"),
			Accent:    MustHex("#7dcfff"),
			OnPrimary: MustHex("#0b1020"),

			Info:        MustHex("#63b3ed"),
			Success:     MustHex("#73daca"),
			Warning:     MustHex("#e0af68"),
			Error:       MustHex("#f7768e"),
			Destructive: MustHex("#ff5c7c"),

			Separator:     MustHex("#292e42"),
			Border:        MustHex("#333a56"),
			BorderFocused: MustHex("#7aa2f7"),

			ShimmerDim:    MustHex("#6b768f"),
			ShimmerMid:    MustHex("#a9b4c8"),
			ShimmerBright: MustHex("#f0f6fc"),

			DiffInsertFg:       MustHex("#8ce99a"),
			DiffInsertBg:       MustHex("#13281d"),
			DiffInsertGutterBg: MustHex("#1a3828"),
			DiffDeleteFg:       MustHex("#ff8fa3"),
			DiffDeleteBg:       MustHex("#2d161e"),
			DiffDeleteGutterBg: MustHex("#3f1d28"),
		},
		Overrides: Overrides{
			InlineCodeFg:  MustHex("#7dcfff"),
			InlineCodeBg:  MustHex("#1e2235"),
			LinkFg:        MustHex("#7aa2f7"),
			PromptBorder:  MustHex("#7aa2f7"),
			PromptBg:      MustHex("#161926"),
			PromptFg:      MustHex("#e6edf3"),
			BadgeDarkInk:  MustHex("#0b1020"),
			BadgeLightInk: MustHex("#f0f6fc"),
			Syntax: SyntaxColors{
				Keyword:  MustHex("#bb9af7"),
				String:   MustHex("#9ece6a"),
				Number:   MustHex("#ff9e64"),
				Comment:  MustHex("#6b768f"),
				Function: MustHex("#7aa2f7"),
				Type:     MustHex("#2ac3de"),
				Operator: MustHex("#89ddff"),
				Constant: MustHex("#e0af68"),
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
