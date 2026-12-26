package widget

import "unicode"

// FuzzyMatch reports whether query matches target as a case-insensitive
// subsequence and returns a relevance score plus the ascending rune indices of
// the best alignment within target.
//
// Matches at word boundaries, camelCase humps, and consecutive runs score
// higher than scattered interior matches; leading and intervening gaps are
// penalized. An empty query matches every target with score 0 and no
// positions. Dynamic programming keeps the chosen alignment deterministic and
// prefers the earliest position on ties.
func FuzzyMatch(query, target string) (score int, positions []int, ok bool) {
	qr := []rune(query)
	if len(qr) == 0 {
		return 0, nil, true
	}
	tr := []rune(target)
	if len(qr) > len(tr) {
		return 0, nil, false
	}
	ql := make([]rune, len(qr))
	for i, r := range qr {
		ql[i] = unicode.ToLower(r)
	}
	tl := make([]rune, len(tr))
	for i, r := range tr {
		tl[i] = unicode.ToLower(r)
	}

	const neg = -1 << 30
	best := make([][]int, len(qr))
	prev := make([][]int, len(qr))
	for i := range best {
		best[i] = make([]int, len(tr))
		prev[i] = make([]int, len(tr))
		for j := range best[i] {
			best[i][j] = neg
			prev[i][j] = -1
		}
	}

	for j := 0; j < len(tr); j++ {
		if tl[j] != ql[0] {
			continue
		}
		best[0][j] = charBonus(tr, j) - min(j, 6)
	}

	for i := 1; i < len(qr); i++ {
		for j := i; j < len(tr); j++ {
			if tl[j] != ql[i] {
				continue
			}
			bonus := charBonus(tr, j)
			cur := neg
			bestP := -1
			for p := i - 1; p < j; p++ {
				if best[i-1][p] == neg {
					continue
				}
				gap := j - p - 1
				add := bonus
				if gap == 0 {
					add += 12
				} else {
					add -= min(gap, 5)
				}
				if cand := best[i-1][p] + add; cand > cur {
					cur = cand
					bestP = p
				}
			}
			best[i][j] = cur
			prev[i][j] = bestP
		}
	}

	last := len(qr) - 1
	end := -1
	top := neg
	for j := last; j < len(tr); j++ {
		if best[last][j] > top {
			top = best[last][j]
			end = j
		}
	}
	if end == -1 || top == neg {
		return 0, nil, false
	}

	pos := make([]int, len(qr))
	curJ := end
	for i := last; i >= 0; i-- {
		pos[i] = curJ
		curJ = prev[i][curJ]
	}
	return top, pos, true
}

func charBonus(target []rune, j int) int {
	const base = 10
	if j == 0 || isWordSeparator(target[j-1]) {
		return base + 15
	}
	if unicode.IsUpper(target[j]) && unicode.IsLower(target[j-1]) {
		return base + 8
	}
	return base
}

func isWordSeparator(r rune) bool {
	switch r {
	case ' ', '\t', '-', '_', '/', '\\', '.', ':', '|', '(', '[', '{', ',':
		return true
	}
	return false
}
