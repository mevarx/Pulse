package gfx

import "unicode"

type runeRange struct {
	lo, hi rune
}

// zeroWidthRanges covers non-category zero-width code points such as
// Hangul Jamo medial vowels and trailing consonants.
var zeroWidthRanges = []runeRange{
	{0x1160, 0x11FF}, // Hangul Jamo medial/final
	{0xD7B0, 0xD7FF}, // Hangul Jamo Extended-B
}

// wideRanges covers East Asian Wide (W), Fullwidth (F), and common
// wide emoji presentation code points. Entries must remain strictly sorted
// and non-overlapping for binary search.
var wideRanges = []runeRange{
	{0x1100, 0x115F},   // Hangul Jamo initial consonants
	{0x231A, 0x231B},   // Watch, Hourglass
	{0x2329, 0x232A},   // Left/Right-pointing angle brackets
	{0x23E9, 0x23EC},   // Media fast-forward/rewind arrows
	{0x23F0, 0x23F0},   // Alarm clock
	{0x23F3, 0x23F3},   // Hourglass not done
	{0x25FD, 0x25FE},   // Medium small squares
	{0x2614, 0x2615},   // Umbrella, hot beverage
	{0x2648, 0x2653},   // Zodiac signs
	{0x267F, 0x267F},   // Wheelchair symbol
	{0x2693, 0x2693},   // Anchor
	{0x26A1, 0x26A1},   // High voltage
	{0x26AA, 0x26AB},   // White/Black circles
	{0x26BD, 0x26BE},   // Soccer ball, baseball
	{0x26C4, 0x26C5},   // Snowman, sun behind cloud
	{0x26CE, 0x26CE},   // Ophiuchus
	{0x26D4, 0x26D4},   // No entry
	{0x26EA, 0x26EA},   // Church
	{0x26F2, 0x26F3},   // Fountain, flag in hole
	{0x26F5, 0x26F5},   // Sailboat
	{0x26FA, 0x26FA},   // Tent
	{0x26FD, 0x26FD},   // Fuel pump
	{0x2705, 0x2705},   // Check mark button
	{0x270A, 0x270B},   // Raised fist/hand
	{0x2728, 0x2728},   // Sparkles
	{0x274C, 0x274C},   // Cross mark
	{0x274E, 0x274E},   // Cross mark button
	{0x2753, 0x2755},   // Question/exclamation ornaments
	{0x2757, 0x2757},   // Exclamation mark
	{0x2795, 0x2797},   // Plus, minus, divide
	{0x27B0, 0x27B0},   // Curly loop
	{0x27BF, 0x27BF},   // Double curly loop
	{0x2B1B, 0x2B1C},   // Large squares
	{0x2B50, 0x2B50},   // Star
	{0x2B55, 0x2B55},   // Hollow red circle
	{0x2E80, 0x303E},   // CJK Radicals .. CJK Symbols & Punctuation (excl. 0x303F)
	{0x3040, 0x3247},   // Hiragana, Katakana, Bopomofo, Hangul Compat, Kanbun, Enclosed CJK
	{0x3250, 0x4DBF},   // Enclosed CJK, CJK Compat, CJK Unified Ideographs Ext A
	{0x4E00, 0xA4CF},   // CJK Unified Ideographs, Yi Syllables & Radicals
	{0xA960, 0xA97C},   // Hangul Jamo Extended-A
	{0xAC00, 0xD7A3},   // Hangul Syllables
	{0xF900, 0xFAFF},   // CJK Compatibility Ideographs
	{0xFE10, 0xFE19},   // Vertical Forms
	{0xFE30, 0xFE6F},   // CJK Compatibility Forms & Small Form Variants
	{0xFF00, 0xFF60},   // Fullwidth Forms
	{0xFFE0, 0xFFE6},   // Fullwidth Symbols
	{0x16FE0, 0x16FE4}, // Ideographic Symbols and Punctuation
	{0x16FF0, 0x16FF1}, // Vietnamese alternate reading marks
	{0x17000, 0x187F7}, // Tangut
	{0x18800, 0x18CD5}, // Tangut Components & Khitan Small Script
	{0x18D00, 0x18D08}, // Tangut Supplement
	{0x1AFF0, 0x1B2FB}, // Kana Extended-B, Kana Supplement, Nushu
	{0x1F004, 0x1F004}, // Mahjong tile red dragon
	{0x1F0CF, 0x1F0CF}, // Playing card black joker
	{0x1F18E, 0x1F18E}, // Negative squared AB
	{0x1F191, 0x1F19A}, // Squared CL..VS
	{0x1F1E6, 0x1F1FF}, // Regional Indicator Symbols
	{0x1F200, 0x1F2FF}, // Enclosed Ideographic Supplement
	{0x1F300, 0x1F64F}, // Misc Symbols and Pictographs, Emoticons
	{0x1F680, 0x1F6FF}, // Transport and Map Symbols
	{0x1F7E0, 0x1F7EB}, // Colored geometric shapes
	{0x1F7F0, 0x1F7F0}, // Heavy equals sign
	{0x1F900, 0x1F9FF}, // Supplemental Symbols and Pictographs
	{0x1FA70, 0x1FAFF}, // Symbols and Pictographs Extended-A
	{0x20000, 0x2FFFD}, // CJK Unified Ideographs Extensions B-F & Compat Supp
	{0x30000, 0x3FFFD}, // CJK Unified Ideographs Extensions G-I
}

func inRanges(r rune, ranges []runeRange) bool {
	lo, hi := 0, len(ranges)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if r < ranges[mid].lo {
			hi = mid
		} else if r > ranges[mid].hi {
			lo = mid + 1
		} else {
			return true
		}
	}
	return false
}

// RuneWidth returns the terminal cell width of rune r:
//   - 0 for control characters, combining marks (Mn/Me), format characters (Cf),
//     and Hangul Jamo medial/final code points.
//   - 2 for East Asian Wide/Fullwidth characters and wide emoji.
//   - 1 for all other printable runes.
func RuneWidth(r rune) int {
	// Fast path for printable ASCII.
	if r >= 0x20 && r <= 0x7E {
		return 1
	}
	// C0 controls, DEL, and C1 controls.
	if r < 0x20 || (r >= 0x7F && r < 0xA0) {
		return 0
	}
	// Non-spacing marks, enclosing marks, and format controls (includes ZWJ,
	// variation selectors, soft hyphen, bidi marks).
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if inRanges(r, zeroWidthRanges) {
		return 0
	}
	if inRanges(r, wideRanges) {
		return 2
	}
	return 1
}

// StringWidth returns the total terminal display width of s in cells.
func StringWidth(s string) int {
	width := 0
	for _, r := range s {
		width += RuneWidth(r)
	}
	return width
}
