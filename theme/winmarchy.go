package theme

// Halo returns the Winmarchy Halo dark theme using exact palette values from
// winmarchy-halo/colors.toml.
func Halo() Theme {
	return Theme{
		Name:  "halo",
		Label: "Winmarchy Halo",
		Light: false,
		Epoch: 1,
		Tokens: Tokens{
			BgBase:     MustHex("#090a0d"),
			BgSubtle:   MustHex("#050608"),
			BgElevated: MustHex("#151820"),
			BgSurface:  MustHex("#1f2b3d"),

			FgBase:   MustHex("#e4e7ee"),
			FgSubtle: MustHex("#828997"),
			FgMuted:  MustHex("#5c6370"),

			Primary:   MustHex("#9cc5f8"),
			Secondary: MustHex("#8ab4f8"),
			Accent:    MustHex("#7ec4cf"),
			OnPrimary: MustHex("#090a0d"),

			Info:        MustHex("#8ab4f8"),
			Success:     MustHex("#8fb996"),
			Warning:     MustHex("#d8c49a"),
			Error:       MustHex("#e06c75"),
			Destructive: MustHex("#f28b93"),

			Separator:     MustHex("#1c2230"),
			Border:        MustHex("#283144"),
			BorderFocused: MustHex("#9cc5f8"),

			ShimmerDim:    MustHex("#5c6370"),
			ShimmerMid:    MustHex("#9cc5f8"),
			ShimmerBright: MustHex("#e4e7ee"),

			DiffInsertFg:       MustHex("#8fb996"),
			DiffInsertBg:       MustHex("#101d15"),
			DiffInsertGutterBg: MustHex("#172b1f"),
			DiffDeleteFg:       MustHex("#f28b93"),
			DiffDeleteBg:       MustHex("#241216"),
			DiffDeleteGutterBg: MustHex("#351a20"),
		},
		Overrides: Overrides{
			InlineCodeFg:  MustHex("#7ec4cf"),
			InlineCodeBg:  MustHex("#151820"),
			LinkFg:        MustHex("#8ab4f8"),
			PromptBorder:  MustHex("#9cc5f8"),
			PromptBg:      MustHex("#151820"),
			PromptFg:      MustHex("#e4e7ee"),
			BadgeDarkInk:  MustHex("#090a0d"),
			BadgeLightInk: MustHex("#e4e7ee"),
			Syntax: SyntaxColors{
				Keyword:  MustHex("#9cc5f8"),
				String:   MustHex("#8fb996"),
				Number:   MustHex("#d8c49a"),
				Comment:  MustHex("#5c6370"),
				Function: MustHex("#8ab4f8"),
				Type:     MustHex("#7ec4cf"),
				Operator: MustHex("#828997"),
				Constant: MustHex("#f28b93"),
			},
		},
	}
}

// Sumi returns the Winmarchy Sumi Ink dark theme using exact palette values
// from sumi/colors.toml.
func Sumi() Theme {
	return Theme{
		Name:  "sumi",
		Label: "Sumi Ink",
		Light: false,
		Epoch: 1,
		Tokens: Tokens{
			BgBase:     MustHex("#020202"),
			BgSubtle:   MustHex("#010101"),
			BgElevated: MustHex("#101415"),
			BgSurface:  MustHex("#2b3030"),

			FgBase:   MustHex("#d5dad9"),
			FgSubtle: MustHex("#b9c2c0"),
			FgMuted:  MustHex("#7f908c"),

			Primary:   MustHex("#a1cebc"),
			Secondary: MustHex("#9fb4c6"),
			Accent:    MustHex("#c4d0d3"),
			OnPrimary: MustHex("#020202"),

			Info:        MustHex("#89c2bd"),
			Success:     MustHex("#a1cebc"),
			Warning:     MustHex("#c7bdad"),
			Error:       MustHex("#fef9ea"),
			Destructive: MustHex("#fef9ea"),

			Separator:     MustHex("#1a1f20"),
			Border:        MustHex("#2b3030"),
			BorderFocused: MustHex("#a1cebc"),

			ShimmerDim:    MustHex("#7f908c"),
			ShimmerMid:    MustHex("#a1cebc"),
			ShimmerBright: MustHex("#fef9ea"),

			DiffInsertFg:       MustHex("#a1cebc"),
			DiffInsertBg:       MustHex("#0b1813"),
			DiffInsertGutterBg: MustHex("#132921"),
			DiffDeleteFg:       MustHex("#fef9ea"),
			DiffDeleteBg:       MustHex("#231d19"),
			DiffDeleteGutterBg: MustHex("#352c26"),
		},
		Overrides: Overrides{
			InlineCodeFg:  MustHex("#c4d0d3"),
			InlineCodeBg:  MustHex("#101415"),
			LinkFg:        MustHex("#89c2bd"),
			PromptBorder:  MustHex("#a1cebc"),
			PromptBg:      MustHex("#101415"),
			PromptFg:      MustHex("#d5dad9"),
			BadgeDarkInk:  MustHex("#020202"),
			BadgeLightInk: MustHex("#fef9ea"),
			Syntax: SyntaxColors{
				Keyword:  MustHex("#a1cebc"),
				String:   MustHex("#89c2bd"),
				Number:   MustHex("#c7bdad"),
				Comment:  MustHex("#7f908c"),
				Function: MustHex("#9fb4c6"),
				Type:     MustHex("#c4d0d3"),
				Operator: MustHex("#b9c2c0"),
				Constant: MustHex("#fef9ea"),
			},
		},
	}
}
