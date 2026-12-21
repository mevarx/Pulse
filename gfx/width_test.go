package gfx

import "testing"

func TestRuneWidth(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		r    rune
		want int
	}{
		{"space", ' ', 1},
		{"ascii_letter", 'A', 1},
		{"ascii_tilde", '~', 1},
		{"nul", 0x00, 0},
		{"tab", '\t', 0},
		{"newline", '\n', 0},
		{"esc", 0x1B, 0},
		{"del", 0x7F, 0},
		{"c1_nel", 0x85, 0},
		{"c1_csi", 0x9B, 0},
		{"combining_acute", '\u0301', 0},
		{"enclosing_circle", '\u20DD', 0},
		{"zwj", '\u200D', 0},
		{"vs16", '\uFE0F', 0},
		{"soft_hyphen", '\u00AD', 0},
		{"hangul_medial", '\u1161', 0},
		{"latin_accented", 'é', 1},
		{"box_drawing", '─', 1},
		{"halfwidth_katakana", 'ｱ', 1},
		{"cjk_han", '中', 2},
		{"hiragana", 'あ', 2},
		{"katakana", 'ア', 2},
		{"hangul_syllable", '한', 2},
		{"fullwidth_A", 'Ａ', 2},
		{"ideographic_space", '\u3000', 2},
		{"emoji_rocket", '🚀', 2},
		{"emoji_sparkles", '✨', 2},
		{"emoji_fire", '🔥', 2},
		{"emoji_party", '🎉', 2},
		{"emoji_watch", '⌚', 2},
		{"emoji_zap", '⚡', 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := RuneWidth(tc.r); got != tc.want {
				t.Errorf("RuneWidth(%U) = %d, want %d", tc.r, got, tc.want)
			}
		})
	}
}

func TestStringWidth(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		s    string
		want int
	}{
		{"empty", "", 0},
		{"ascii", "hello, world!", 13},
		{"combining", "e\u0301clair", 6},
		{"cjk", "日本語", 6},
		{"mixed", "Go语言🚀!", 9},
		{"controls_ignored", "\x1b[31mhi\n", 6},
		{"halfwidth_vs_fullwidth", "ｱＡ", 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := StringWidth(tc.s); got != tc.want {
				t.Errorf("StringWidth(%q) = %d, want %d", tc.s, got, tc.want)
			}
		})
	}
}

func TestWidthTablesSorted(t *testing.T) {
	t.Parallel()

	check := func(name string, ranges []runeRange) {
		for i, rg := range ranges {
			if rg.lo > rg.hi {
				t.Errorf("%s[%d]: lo (%U) > hi (%U)", name, i, rg.lo, rg.hi)
			}
			if i > 0 && ranges[i-1].hi >= rg.lo {
				t.Errorf("%s[%d]: overlaps or unsorted with previous (%U..%U vs %U..%U)",
					name, i, ranges[i-1].lo, ranges[i-1].hi, rg.lo, rg.hi)
			}
		}
	}
	check("zeroWidthRanges", zeroWidthRanges)
	check("wideRanges", wideRanges)
}
