package term

import "testing"

func mapLookup(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

func TestDetectCapsFromEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		isTTY     bool
		env       map[string]string
		want      Caps
		wantColor bool
	}{
		{
			name:      "default tty",
			isTTY:     true,
			env:       map[string]string{"TERM": "xterm-256color"},
			want:      Caps{IsTTY: true},
			wantColor: true,
		},
		{
			name:      "non-tty disables color by default",
			isTTY:     false,
			env:       map[string]string{"TERM": "xterm-256color"},
			want:      Caps{IsTTY: false},
			wantColor: false,
		},
		{
			name:      "dumb terminal",
			isTTY:     true,
			env:       map[string]string{"TERM": "dumb"},
			want:      Caps{IsTTY: true, Dumb: true},
			wantColor: false,
		},
		{
			name:      "dumb terminal case-insensitive with spaces",
			isTTY:     true,
			env:       map[string]string{"TERM": " DUMB "},
			want:      Caps{IsTTY: true, Dumb: true},
			wantColor: false,
		},
		{
			name:      "NO_COLOR set",
			isTTY:     true,
			env:       map[string]string{"NO_COLOR": "1"},
			want:      Caps{IsTTY: true, NoColor: true},
			wantColor: false,
		},
		{
			name:      "NO_COLOR empty string does not disable color per no-color.org",
			isTTY:     true,
			env:       map[string]string{"NO_COLOR": ""},
			want:      Caps{IsTTY: true},
			wantColor: true,
		},
		{
			name:      "CLICOLOR_FORCE enables color on non-tty",
			isTTY:     false,
			env:       map[string]string{"CLICOLOR_FORCE": "1"},
			want:      Caps{IsTTY: false, ForceColor: true},
			wantColor: true,
		},
		{
			name:      "CLICOLOR_FORCE zero does not force color",
			isTTY:     false,
			env:       map[string]string{"CLICOLOR_FORCE": "0"},
			want:      Caps{IsTTY: false, ForceColor: false},
			wantColor: false,
		},
		{
			name:  "NO_COLOR wins over CLICOLOR_FORCE",
			isTTY: true,
			env: map[string]string{
				"NO_COLOR":       "1",
				"CLICOLOR_FORCE": "1",
			},
			want:      Caps{IsTTY: true, NoColor: true, ForceColor: false},
			wantColor: false,
		},
		{
			name:  "NO_COLOR wins over CLICOLOR_FORCE even on non-tty",
			isTTY: false,
			env: map[string]string{
				"NO_COLOR":       "true",
				"CLICOLOR_FORCE": "1",
			},
			want:      Caps{IsTTY: false, NoColor: true, ForceColor: false},
			wantColor: false,
		},
		{
			name:      "PULSE_REDUCED_MOTION enables reduced motion",
			isTTY:     true,
			env:       map[string]string{"PULSE_REDUCED_MOTION": "1"},
			want:      Caps{IsTTY: true, ReducedMotion: true},
			wantColor: true,
		},
		{
			name:      "REDUCED_MOTION fallback enables reduced motion",
			isTTY:     true,
			env:       map[string]string{"REDUCED_MOTION": "true"},
			want:      Caps{IsTTY: true, ReducedMotion: true},
			wantColor: true,
		},
		{
			name:  "PULSE_REDUCED_MOTION explicit false overrides REDUCED_MOTION",
			isTTY: true,
			env: map[string]string{
				"PULSE_REDUCED_MOTION": "0",
				"REDUCED_MOTION":       "1",
			},
			want:      Caps{IsTTY: true, ReducedMotion: false},
			wantColor: true,
		},
		{
			name:      "nil lookup handled safely",
			isTTY:     true,
			env:       nil,
			want:      Caps{IsTTY: true},
			wantColor: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var lookup func(string) (string, bool)
			if tc.env != nil {
				lookup = mapLookup(tc.env)
			}
			got := DetectCapsFromEnv(tc.isTTY, lookup)
			if got != tc.want {
				t.Fatalf("DetectCapsFromEnv() = %+v, want %+v", got, tc.want)
			}
			if got.ColorEnabled() != tc.wantColor {
				t.Fatalf("ColorEnabled() = %v, want %v", got.ColorEnabled(), tc.wantColor)
			}
		})
	}
}

func TestResolveMotionPrecedence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		policy          MotionPolicy
		reducedBySystem bool
		want            MotionPolicy
	}{
		{"auto + normal", MotionAuto, false, MotionAuto},
		{"auto + reduced", MotionAuto, true, MotionReduced},
		{"reduced + normal", MotionReduced, false, MotionReduced},
		{"reduced + reduced", MotionReduced, true, MotionReduced},
		{"off + normal", MotionOff, false, MotionOff},
		{"off + reduced", MotionOff, true, MotionOff},
		{"unknown falls back to auto", MotionPolicy(99), false, MotionAuto},
		{"unknown + reduced", MotionPolicy(99), true, MotionReduced},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ResolveMotion(tc.policy, tc.reducedBySystem); got != tc.want {
				t.Fatalf("ResolveMotion(%v, %v) = %v, want %v", tc.policy, tc.reducedBySystem, got, tc.want)
			}
		})
	}
}

func TestMotionPolicyStringAndParse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want MotionPolicy
		ok   bool
		str  string
	}{
		{"auto", MotionAuto, true, "auto"},
		{"REDUCED", MotionReduced, true, "reduced"},
		{" off ", MotionOff, true, "off"},
		{"bogus", MotionAuto, false, "auto"},
	}

	for _, tc := range cases {
		got, ok := ParseMotionPolicy(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseMotionPolicy(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
		if got.String() != tc.str {
			t.Errorf("(%v).String() = %q, want %q", got, got.String(), tc.str)
		}
	}
}
