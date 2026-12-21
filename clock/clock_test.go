package clock

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestConstants(t *testing.T) {
	t.Parallel()

	if DefaultFPS != 20 {
		t.Fatalf("DefaultFPS = %d, want 20", DefaultFPS)
	}
	if DefaultInterval != 50*time.Millisecond {
		t.Fatalf("DefaultInterval = %v, want 50ms", DefaultInterval)
	}
	if StaticRefresh != time.Second {
		t.Fatalf("StaticRefresh = %v, want 1s", StaticRefresh)
	}
	if LostTickAfter != 2*time.Second {
		t.Fatalf("LostTickAfter = %v, want 2s", LostTickAfter)
	}
	if TickSlack != time.Microsecond {
		t.Fatalf("TickSlack = %v, want 1µs", TickSlack)
	}
}

func TestControllerNoIdleTick(t *testing.T) {
	t.Parallel()

	var ctrl Controller
	now := time.Unix(1700000000, 0)

	for _, animated := range []bool{false, true} {
		delay, tick, ok := ctrl.Arm(now, false, animated)
		if ok {
			t.Fatalf("Arm(live=false, animated=%v) returned ok=true (delay=%v, tick=%+v)", animated, delay, tick)
		}
		if ctrl.Armed {
			t.Fatalf("Controller.Armed should remain false when live=false")
		}
		if ctrl.Seq != 0 {
			t.Fatalf("Controller.Seq = %d, want 0 when idle", ctrl.Seq)
		}
	}
}

func TestControllerArmIntervalsAndAccept(t *testing.T) {
	t.Parallel()

	var ctrl Controller
	base := time.Unix(1700000000, 0)

	// Animated arming uses DefaultInterval (50ms).
	delay, tick, ok := ctrl.Arm(base, true, true)
	if !ok {
		t.Fatal("Arm(live=true, animated=true) returned ok=false")
	}
	if delay != DefaultInterval+TickSlack {
		t.Fatalf("animated delay = %v, want %v", delay, DefaultInterval+TickSlack)
	}
	if !ctrl.Armed || tick.Epoch != 0 || tick.Seq != 1 {
		t.Fatalf("unexpected armed state: ctrl=%+v tick=%+v", ctrl, tick)
	}

	// Second arm while younger than LostTickAfter is suppressed.
	if _, _, ok := ctrl.Arm(base.Add(100*time.Millisecond), true, true); ok {
		t.Fatal("second Arm while younger than LostTickAfter should return ok=false")
	}

	// Accepting stale seq/epoch fails.
	if ctrl.Accept(Tick{At: tick.At, Epoch: 1, Seq: tick.Seq}) {
		t.Fatal("Accept should drop stale epoch")
	}
	if ctrl.Accept(Tick{At: tick.At, Epoch: tick.Epoch, Seq: tick.Seq - 1}) {
		t.Fatal("Accept should drop stale seq")
	}
	if !ctrl.Armed {
		t.Fatal("failed Accept must not clear Armed")
	}

	// Valid accept succeeds and clears Armed.
	if !ctrl.Accept(tick) {
		t.Fatal("Accept should accept current tick")
	}
	if ctrl.Armed {
		t.Fatal("Accept should clear Armed")
	}
	if !ctrl.LastTickAt.Equal(tick.At) {
		t.Fatalf("LastTickAt = %v, want %v", ctrl.LastTickAt, tick.At)
	}

	// Duplicate delivery of the exact same tick is dropped.
	if ctrl.Accept(tick) {
		t.Fatal("duplicate Accept of already-accepted tick should return false")
	}

	// Non-animated live arming uses StaticRefresh (1s).
	delay, tick2, ok := ctrl.Arm(base, true, false)
	if !ok {
		t.Fatal("Arm(live=true, animated=false) returned ok=false")
	}
	if delay != StaticRefresh+TickSlack {
		t.Fatalf("static delay = %v, want %v", delay, StaticRefresh+TickSlack)
	}
	if tick2.Seq != 2 {
		t.Fatalf("tick2.Seq = %d, want 2", tick2.Seq)
	}
}

func TestControllerBumpEpochAndLostTickRecovery(t *testing.T) {
	t.Parallel()

	var ctrl Controller
	t0 := time.Unix(1700000000, 0)

	_, oldTick, ok := ctrl.Arm(t0, true, true)
	if !ok {
		t.Fatal("initial Arm failed")
	}

	// BumpEpoch invalidates oldTick and allows immediate re-arm.
	ctrl.BumpEpoch()
	if ctrl.Epoch != 1 {
		t.Fatalf("Epoch = %d, want 1", ctrl.Epoch)
	}
	if ctrl.Armed {
		t.Fatal("BumpEpoch should clear Armed")
	}

	_, epochTick, ok := ctrl.Arm(t0.Add(10*time.Millisecond), true, true)
	if !ok {
		t.Fatal("Arm after BumpEpoch failed")
	}
	if epochTick.Epoch != 1 {
		t.Fatalf("epochTick.Epoch = %d, want 1", epochTick.Epoch)
	}
	if ctrl.Accept(oldTick) {
		t.Fatal("old epoch tick must be rejected")
	}

	// Simulate lost tick: just before LostTickAfter, re-arm is still blocked.
	if _, _, ok := ctrl.Arm(t0.Add(10*time.Millisecond+LostTickAfter-time.Millisecond), true, true); ok {
		t.Fatal("Arm before LostTickAfter should return ok=false")
	}

	// At LostTickAfter, Arm supersedes Seq.
	_, recoveredTick, ok := ctrl.Arm(t0.Add(10*time.Millisecond+LostTickAfter), true, true)
	if !ok {
		t.Fatal("Arm at LostTickAfter should recover and return ok=true")
	}
	if recoveredTick.Seq <= epochTick.Seq {
		t.Fatalf("recovered Seq = %d, want > %d", recoveredTick.Seq, epochTick.Seq)
	}

	// Late arrival of the lost tick is dropped; recovered tick is accepted.
	if ctrl.Accept(epochTick) {
		t.Fatal("late lost tick must be dropped")
	}
	if !ctrl.Accept(recoveredTick) {
		t.Fatal("recovered tick should be accepted")
	}
}

func TestClockMath(t *testing.T) {
	t.Parallel()

	if got := NormalizeInterval(0); got != DefaultInterval {
		t.Fatalf("NormalizeInterval(0) = %v, want %v", got, DefaultInterval)
	}
	if got := NormalizeInterval(-5 * time.Millisecond); got != DefaultInterval {
		t.Fatalf("NormalizeInterval(-5ms) = %v, want %v", got, DefaultInterval)
	}
	if got := NormalizeInterval(250 * time.Millisecond); got != 250*time.Millisecond {
		t.Fatalf("NormalizeInterval(250ms) = %v, want 250ms", got)
	}

	iv := 50 * time.Millisecond
	times := []time.Time{
		time.Unix(0, 0),
		time.Unix(0, 1),
		time.Unix(0, int64(iv)-1),
		time.Unix(1750000000, 12345678),
		time.Unix(-1, 250000000),
	}
	for _, now := range times {
		idx := TickIndex(now, iv)
		delay := TickDelay(now, iv)
		if delay <= 0 || delay > iv+TickSlack {
			t.Fatalf("TickDelay(%v) = %v out of (0, %v]", now, delay, iv+TickSlack)
		}
		nextIdx := TickIndex(now.Add(delay), iv)
		if nextIdx != idx+1 {
			t.Fatalf("now=%v: TickIndex(now+delay) = %d, want %d", now, nextIdx, idx+1)
		}
	}

	if got := Frame(0, time.Unix(100, 0), iv); got != 0 {
		t.Fatalf("Frame(0) = %d, want 0", got)
	}
	if got := Frame(-3, time.Unix(100, 0), iv); got != 0 {
		t.Fatalf("Frame(-3) = %d, want 0", got)
	}
	for step := 0; step < 20; step++ {
		now := time.Unix(0, int64(step)*int64(iv))
		if got := Frame(7, now, iv); got != step%7 {
			t.Fatalf("Frame(7, step=%d) = %d, want %d", step, got, step%7)
		}
	}
	if got := Frame(7, time.Unix(-1, 0), iv); got < 0 || got >= 7 {
		t.Fatalf("Frame on negative time = %d, want in [0, 7)", got)
	}
}

func TestShimmer(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 21, 10, 45, 0, 0, time.UTC)

	if got := ShimmerTier(-1, 10, now); got != 0 {
		t.Fatalf("negative cell tier = %d, want 0", got)
	}
	if got := ShimmerTier(10, 10, now); got != 0 {
		t.Fatalf("out-of-range cell tier = %d, want 0", got)
	}
	if got := ShimmerTier(0, 0, now); got != 0 {
		t.Fatalf("zero length tier = %d, want 0", got)
	}

	// Sweep across a full period for a 20-cell label; all tiers 0, 1, 2 must appear.
	seen := [3]bool{}
	for ms := 0; ms < 2000; ms += 25 {
		ts := now.Add(time.Duration(ms) * time.Millisecond)
		for cell := 0; cell < 20; cell++ {
			tier := ShimmerTier(cell, 20, ts)
			if tier < 0 || tier > 2 {
				t.Fatalf("ShimmerTier out of [0,2]: %d", tier)
			}
			seen[tier] = true
		}
	}
	for tier, ok := range seen {
		if !ok {
			t.Fatalf("shimmer tier %d was never reached during sweep", tier)
		}
	}

	// ShimmerRuns handles empty, ASCII, and multi-byte UTF-8 faithfully.
	if runs := ShimmerRuns("", now); runs != nil {
		t.Fatalf("ShimmerRuns(\"\") = %v, want nil", runs)
	}

	label := "Thinking — 解析中 ✨"
	for ms := 0; ms < 1500; ms += 50 {
		ts := now.Add(time.Duration(ms) * time.Millisecond)
		runs := ShimmerRuns(label, ts)
		if len(runs) == 0 {
			t.Fatal("ShimmerRuns returned empty slice for non-empty label")
		}
		var b strings.Builder
		for i, run := range runs {
			if run.Tier < 0 || run.Tier > 2 {
				t.Fatalf("run %d invalid tier %d", i, run.Tier)
			}
			if run.Text == "" {
				t.Fatalf("run %d has empty text", i)
			}
			if i > 0 && runs[i-1].Tier == run.Tier {
				t.Fatalf("adjacent runs %d and %d share tier %d", i-1, i, run.Tier)
			}
			b.WriteString(run.Text)
		}
		if b.String() != label {
			t.Fatalf("reconstructed %q != %q", b.String(), label)
		}
	}
}

func TestScramble(t *testing.T) {
	t.Parallel()

	// Birth steps form a full bijection on [0, 20) because gcd(7, 20) == 1.
	seen := make([]bool, 20)
	for col := 0; col < 20; col++ {
		step := ScrambleBirthStep(col)
		if step < 0 || step >= 20 {
			t.Fatalf("ScrambleBirthStep(%d) = %d out of [0, 20)", col, step)
		}
		if seen[step] {
			t.Fatalf("duplicate birth step %d at col %d", step, col)
		}
		seen[step] = true
	}
	if step := ScrambleBirthStep(-1); step < 0 || step >= 20 {
		t.Fatalf("ScrambleBirthStep(-1) = %d out of [0, 20)", step)
	}

	// Verify all 10 pre-rendered frames match (13*c + 7*k) % len(scrambleCharset).
	n := len(scrambleCharset)
	for k := 0; k < scrambleFrameCount; k++ {
		got := scrambleFrame(k)
		if len(got) != n {
			t.Fatalf("frame %d length = %d, want %d", k, len(got), n)
		}
		for c := 0; c < n; c++ {
			want := scrambleCharset[(13*c+7*k)%n]
			if got[c] != want {
				t.Fatalf("frame %d col %d = %q, want %q", k, c, got[c], want)
			}
		}
	}

	if got := ScrambleRow(0, time.Time{}, time.Unix(0, 0), true); got != "" {
		t.Fatalf("ScrambleRow(width=0) = %q, want empty", got)
	}

	since := time.Unix(1700000000, 0)
	// Static fallback uses frame 0 regardless of time or birth state.
	staticA := ScrambleRow(60, since, since, false)
	staticB := ScrambleRow(60, since, since.Add(5*time.Second), false)
	if len(staticA) != 60 || staticA != staticB {
		t.Fatalf("static ScrambleRow not deterministic: len=%d equal=%v", len(staticA), staticA == staticB)
	}
	if strings.ContainsRune(staticA, scrambleBirthChar) {
		t.Fatalf("static ScrambleRow should not contain birth dots: %q", staticA)
	}

	// Animated at t=since: only columns with birth==0 are born; rest are '.'.
	rowStart := ScrambleRow(20, since, since, true)
	dotsStart := strings.Count(rowStart, ".")
	if dotsStart != 19 {
		t.Fatalf("at step 0 expected 19 birth dots in 20 cols, got %d (%q)", dotsStart, rowStart)
	}

	// Animated halfway through birth (step 9 -> 10 born [0..9], 10 dots [10..19]; step 10 -> 9 dots [11..19]).
	rowStep9 := ScrambleRow(20, since, since.Add(9*DefaultInterval), true)
	if dots9 := strings.Count(rowStep9, "."); dots9 != 10 {
		t.Fatalf("at step 9 expected 10 birth dots in 20 cols, got %d (%q)", dots9, rowStep9)
	}
	rowMid := ScrambleRow(20, since, since.Add(10*DefaultInterval), true)
	if dotsMid := strings.Count(rowMid, "."); dotsMid != 9 {
		t.Fatalf("at step 10 expected 9 birth dots in 20 cols, got %d (%q)", dotsMid, rowMid)
	}

	// Fully born after 20 ticks: zero birth dots and frame advances over time.
	rowBorn0 := ScrambleRow(40, since, since.Add(20*DefaultInterval), true)
	rowBorn1 := ScrambleRow(40, since, since.Add(21*DefaultInterval), true)
	if strings.ContainsRune(rowBorn0, scrambleBirthChar) {
		t.Fatalf("fully born row still contains '.': %q", rowBorn0)
	}
	if rowBorn0 == rowBorn1 {
		t.Fatalf("adjacent animated frames should differ: %q", rowBorn0)
	}
}

func TestEllipsis(t *testing.T) {
	t.Parallel()

	// Static mode always returns "...".
	for _, hasSuffix := range []bool{false, true} {
		for age := int64(-2); age <= 5; age++ {
			if got := Ellipsis(age, hasSuffix, false); got != "..." {
				t.Fatalf("Ellipsis(%d, %v, false) = %q, want \"...\"", age, hasSuffix, got)
			}
		}
	}

	// Animated without suffix: 0..3 dots, no trailing spaces.
	wantNoSuffix := []string{"", ".", "..", "..."}
	for age := int64(0); age < 8; age++ {
		if got := Ellipsis(age, false, true); got != wantNoSuffix[age%4] {
			t.Fatalf("Ellipsis(%d, false, true) = %q, want %q", age, got, wantNoSuffix[age%4])
		}
	}

	// Animated with suffix: fixed width 3 to prevent layout jitter.
	wantSuffix := []string{"   ", ".  ", ".. ", "..."}
	for age := int64(-4); age < 8; age++ {
		idx := ((age % 4) + 4) % 4
		got := Ellipsis(age, true, true)
		if got != wantSuffix[idx] || len(got) != 3 {
			t.Fatalf("Ellipsis(%d, true, true) = %q (len %d), want %q", age, got, len(got), wantSuffix[idx])
		}
	}
}

func TestRevealPacer(t *testing.T) {
	t.Parallel()

	cases := []struct {
		backlog int
		want    int
	}{
		{-5, 0},
		{0, 0},
		{1, 3},
		{10, 3},
		{24, 3},
		{25, 4},
		{80, 10},
		{81, 11},
	}
	for _, tc := range cases {
		if got := RevealStep(tc.backlog); got != tc.want {
			t.Fatalf("RevealStep(%d) = %d, want %d", tc.backlog, got, tc.want)
		}
	}

	target := "Hello, 世界 — streaming text!"
	total := utf8.RuneCountInString(target)

	// Inactive immediately snaps to full length.
	if got := AdvanceReveal(target, 0, false); got != total {
		t.Fatalf("AdvanceReveal(active=false) = %d, want %d", got, total)
	}

	// Active steps monotonically until complete and always produces valid UTF-8.
	shown := 0
	steps := 0
	for shown < total {
		next := AdvanceReveal(target, shown, true)
		if next <= shown || next > total {
			t.Fatalf("invalid progression from %d to %d (total %d)", shown, next, total)
		}
		prefix := RevealPrefix(target, next)
		if !utf8.ValidString(prefix) {
			t.Fatalf("RevealPrefix produced invalid UTF-8: %q", prefix)
		}
		if utf8.RuneCountInString(prefix) != next {
			t.Fatalf("RevealPrefix rune count = %d, want %d", utf8.RuneCountInString(prefix), next)
		}
		shown = next
		steps++
	}
	if steps < 2 {
		t.Fatalf("expected paced reveal over multiple steps, got %d", steps)
	}
	if got := AdvanceReveal(target, total, true); got != total {
		t.Fatalf("AdvanceReveal at end = %d, want %d", got, total)
	}
}

func TestFluentEasingAndTransition(t *testing.T) {
	t.Parallel()

	curves := []struct {
		name string
		c    Curve
	}{
		{"FluentOut", FluentOut},
		{"FluentInOut", FluentInOut},
		{"FluentSnap", FluentSnap},
		{"Linear", CubicBezier(0, 0, 1, 1)},
	}

	for _, tc := range curves {
		// Boundary clamping at <= 0 and >= 1.
		if got := tc.c.Eval(-0.5); got != 0 {
			t.Fatalf("%s.Eval(-0.5) = %v, want 0", tc.name, got)
		}
		if got := tc.c.Eval(0); got != 0 {
			t.Fatalf("%s.Eval(0) = %v, want 0", tc.name, got)
		}
		if got := tc.c.Eval(1); got != 1 {
			t.Fatalf("%s.Eval(1) = %v, want 1", tc.name, got)
		}
		if got := tc.c.Eval(1.5); got != 1 {
			t.Fatalf("%s.Eval(1.5) = %v, want 1", tc.name, got)
		}

		// Monotonically increasing across [0, 1].
		prev := 0.0
		for i := 1; i <= 100; i++ {
			v := tc.c.Eval(float64(i) / 100.0)
			if v < prev-1e-9 || v > 1.0+1e-9 {
				t.Fatalf("%s.Eval(%.2f) = %v not monotonic (prev=%v)", tc.name, float64(i)/100.0, v, prev)
			}
			prev = v
		}
	}

	// FluentOut and FluentSnap decelerate quickly (well above 0.5 at t=0.25).
	if v := FluentOut.Eval(0.25); v <= 0.65 {
		t.Fatalf("FluentOut.Eval(0.25) = %v, want > 0.65", v)
	}
	if v := FluentSnap.Eval(0.25); v <= 0.55 {
		t.Fatalf("FluentSnap.Eval(0.25) = %v, want > 0.55", v)
	}
	// FluentInOut starts slower than FluentOut at t=0.2.
	if FluentInOut.Eval(0.2) >= FluentOut.Eval(0.2) {
		t.Fatalf("expected FluentInOut(0.2) < FluentOut(0.2): %v vs %v", FluentInOut.Eval(0.2), FluentOut.Eval(0.2))
	}

	// Transition behavior with animated=true vs reduced motion (animated=false).
	var tr Transition
	t0 := time.Unix(1700000000, 0)
	if !tr.Done(t0, true) || tr.Value(t0, FluentOut, true) != 1.0 {
		t.Fatal("unstarted Transition should be Done with Value=1.0")
	}

	tr.Start(t0, 200*time.Millisecond)
	if tr.Done(t0, true) {
		t.Fatal("started Transition should not be Done at t0")
	}
	if v := tr.Value(t0, FluentOut, true); v != 0.0 {
		t.Fatalf("Value at t0 = %v, want 0", v)
	}
	if v := tr.Value(t0.Add(50*time.Millisecond), FluentOut, true); v <= 0 || v >= 1 {
		t.Fatalf("Value at 25%% = %v, want in (0, 1)", v)
	}
	if !tr.Done(t0.Add(200*time.Millisecond), true) || tr.Value(t0.Add(200*time.Millisecond), FluentOut, true) != 1.0 {
		t.Fatal("Transition should complete at t0+dur")
	}

	// Reduced motion (animated=false) snaps immediately to 1.0 and Done=true.
	if v := tr.Value(t0.Add(10*time.Millisecond), FluentOut, false); v != 1.0 {
		t.Fatalf("reduced-motion Value = %v, want 1.0", v)
	}
	if !tr.Done(t0.Add(10*time.Millisecond), false) {
		t.Fatal("reduced-motion Done should be true immediately")
	}
}

func BenchmarkCurveEval(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = FluentOut.Eval(0.37)
	}
}

func BenchmarkShimmerRuns(b *testing.B) {
	now := time.Date(2026, 12, 21, 10, 45, 0, 123456789, time.UTC)
	label := "Generating response with tool calls"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ShimmerRuns(label, now)
	}
}

func BenchmarkScrambleRow(b *testing.B) {
	since := time.Unix(1700000000, 0)
	now := since.Add(2 * time.Second)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = ScrambleRow(80, since, now, true)
	}
}

func BenchmarkTickDelay(b *testing.B) {
	now := time.Unix(1700000000, 12345678)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = TickDelay(now, DefaultInterval)
	}
}

func BenchmarkAdvanceReveal(b *testing.B) {
	target := strings.Repeat("Streaming agent output token ", 20)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = AdvanceReveal(target, 10, true)
	}
}
