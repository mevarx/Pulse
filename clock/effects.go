package clock

import (
	"math"
	"time"
	"unicode/utf8"
)

const (
	shimmerSpeed     = 30.0 // cells per second
	shimmerHalfWidth = 6.0  // cosine bump half-width in cells
	shimmerPadding   = 10.0 // lead-in / lead-out padding off-screen in cells

	// scrambleCharset has length 29 (prime, so coprime with 13, 7, and 10)
	// and omits the birth glyph '.'.
	scrambleCharset    = "0123456789abcdef*+=-~^:;!?#$%"
	scrambleFrameCount = 10
	scrambleBirthMod   = 20
	scrambleBirthChar  = '.'
)

// ShimmerRun is a contiguous slice of text sharing the same shimmer intensity
// tier (0 = dim, 1 = mid, 2 = bright).
type ShimmerRun struct {
	Tier int
	Text string
}

// ShimmerTier computes the discrete intensity tier (0, 1, or 2) for a cell
// within a label of the given rune length at timestamp now.
//
// The highlight sweeps left-to-right at 30 cells/sec with a cosine bump of
// half-width 6 and off-screen padding of 10 cells on each side.
func ShimmerTier(cell, length int, now time.Time) int {
	if length <= 0 || cell < 0 || cell >= length {
		return 0
	}

	span := float64(length) + 2*shimmerPadding
	periodNs := int64(math.Round((span / shimmerSpeed) * 1e9))
	if periodNs <= 0 {
		return 0
	}

	rem := now.UnixNano() % periodNs
	if rem < 0 {
		rem += periodNs
	}

	pos := (float64(rem)/1e9)*shimmerSpeed - shimmerPadding
	dist := math.Abs(float64(cell) - pos)
	if dist >= shimmerHalfWidth {
		return 0
	}

	intensity := 0.5 * (1.0 + math.Cos(math.Pi*dist/shimmerHalfWidth))
	switch {
	case intensity >= 0.70:
		return 2
	case intensity >= 0.25:
		return 1
	default:
		return 0
	}
}

// ShimmerRuns partitions label into contiguous runs of runes sharing the same
// shimmer tier at timestamp now. Adjacent runs always have distinct tiers, and
// concatenating all run texts reproduces label verbatim.
func ShimmerRuns(label string, now time.Time) []ShimmerRun {
	if label == "" {
		return nil
	}

	length := utf8.RuneCountInString(label)
	runs := make([]ShimmerRun, 0, 5)

	runStart := 0
	runTier := -1
	cell := 0

	for i, r := range label {
		tier := ShimmerTier(cell, length, now)
		if runTier == -1 {
			runTier = tier
			runStart = i
		} else if tier != runTier {
			runs = append(runs, ShimmerRun{
				Tier: runTier,
				Text: label[runStart:i],
			})
			runTier = tier
			runStart = i
		}
		_ = r
		cell++
	}

	if runTier != -1 {
		runs = append(runs, ShimmerRun{
			Tier: runTier,
			Text: label[runStart:],
		})
	}
	return runs
}

// ScrambleBirthStep returns the birth step in [0, 20) at which column col
// transitions from the birth glyph '.' to an active scramble character.
func ScrambleBirthStep(col int) int {
	m := (7 * col) % scrambleBirthMod
	if m < 0 {
		m += scrambleBirthMod
	}
	return m
}

// scrambleFrame returns the pre-rendered period-29 pattern for frame k in
// [0, 10), where byte c equals scrambleCharset[(13*c + 7*k) % 29].
// Using compile-time string constants keeps the package free of mutable
// package-level state while avoiding per-call frame computation.
func scrambleFrame(k int) string {
	switch k {
	case 0:
		return "0d#a;7~4+1e$b!8^5=2f%c?9:6-3*"
	case 1:
		return "7~4+1e$b!8^5=2f%c?9:6-3*0d#a;"
	case 2:
		return "e$b!8^5=2f%c?9:6-3*0d#a;7~4+1"
	case 3:
		return "^5=2f%c?9:6-3*0d#a;7~4+1e$b!8"
	case 4:
		return "%c?9:6-3*0d#a;7~4+1e$b!8^5=2f"
	case 5:
		return "6-3*0d#a;7~4+1e$b!8^5=2f%c?9:"
	case 6:
		return "d#a;7~4+1e$b!8^5=2f%c?9:6-3*0"
	case 7:
		return "~4+1e$b!8^5=2f%c?9:6-3*0d#a;7"
	case 8:
		return "$b!8^5=2f%c?9:6-3*0d#a;7~4+1e"
	default:
		return "5=2f%c?9:6-3*0d#a;7~4+1e$b!8^"
	}
}

// ScrambleRow renders a width-cell scramble strip at timestamp now.
//
// When animated is false, it falls back deterministically to static frame 0
// with all columns born. When animated is true and since is non-zero, columns
// whose ScrambleBirthStep(c) exceeds the elapsed steps since `since` render
// as the birth glyph '.'.
func ScrambleRow(width int, since, now time.Time, animated bool) string {
	if width <= 0 {
		return ""
	}

	frameIdx := 0
	fullyBorn := !animated || since.IsZero()
	step := scrambleBirthMod

	if animated {
		frameIdx = Frame(scrambleFrameCount, now, DefaultInterval)
		if !since.IsZero() {
			elapsed := now.Sub(since)
			if elapsed < 0 {
				elapsed = 0
			}
			step = int(elapsed / DefaultInterval)
			if step >= scrambleBirthMod {
				fullyBorn = true
			}
		}
	}

	period := scrambleFrame(frameIdx)
	n := len(period)

	out := make([]byte, width)
	if fullyBorn {
		for c := 0; c < width; c++ {
			out[c] = period[c%n]
		}
		return string(out)
	}

	for c := 0; c < width; c++ {
		if step < ScrambleBirthStep(c) {
			out[c] = scrambleBirthChar
		} else {
			out[c] = period[c%n]
		}
	}
	return string(out)
}

// Ellipsis returns an animated or static ellipsis string for status labels.
//
// When animated is false, it returns "...". When animated is true, it cycles
// through 0..3 dots based on age%4. When hasSuffix is true, the result is
// right-padded with spaces to width 3 so a trailing suffix does not jitter.
func Ellipsis(age int64, hasSuffix, animated bool) string {
	if !animated {
		return "..."
	}
	phase := age % 4
	if phase < 0 {
		phase += 4
	}
	if hasSuffix {
		switch phase {
		case 0:
			return "   "
		case 1:
			return ".  "
		case 2:
			return ".. "
		default:
			return "..."
		}
	}
	switch phase {
	case 0:
		return ""
	case 1:
		return "."
	case 2:
		return ".."
	default:
		return "..."
	}
}

// RevealStep computes how many runes to advance on the next tick given the
// remaining backlog: max(3, (backlog+7)/8) for positive backlogs, and 0 when
// backlog <= 0.
func RevealStep(backlog int) int {
	if backlog <= 0 {
		return 0
	}
	step := (backlog + 7) / 8
	if step < 3 {
		return 3
	}
	return step
}

// AdvanceReveal advances the number of revealed runes in target from shown.
//
// When active is false (for example, when streaming has completed or motion is
// disabled), it immediately reveals all runes in target.
func AdvanceReveal(target string, shown int, active bool) int {
	total := utf8.RuneCountInString(target)
	if !active {
		return total
	}
	if shown < 0 {
		shown = 0
	}
	if shown >= total {
		return total
	}
	next := shown + RevealStep(total-shown)
	if next > total {
		return total
	}
	return next
}

// RevealPrefix returns the first shown runes of target without splitting
// multi-byte UTF-8 sequences.
func RevealPrefix(target string, shown int) string {
	if shown <= 0 || target == "" {
		return ""
	}
	count := 0
	for i := range target {
		if count == shown {
			return target[:i]
		}
		count++
	}
	return target
}
