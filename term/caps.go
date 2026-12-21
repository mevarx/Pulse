package term

import (
	"os"
	"strings"
)

// Caps describes terminal capabilities detected purely from environment
// variables and TTY checks, without performing any terminal queries.
type Caps struct {
	NoColor       bool
	ForceColor    bool
	IsTTY         bool
	Dumb          bool
	ReducedMotion bool
}

// ColorEnabled reports whether ANSI color output should be enabled for these
// capabilities. NO_COLOR always disables color, even when CLICOLOR_FORCE is set.
func (c Caps) ColorEnabled() bool {
	if c.NoColor {
		return false
	}
	if c.ForceColor {
		return true
	}
	return c.IsTTY && !c.Dumb
}

// DetectCaps detects terminal capabilities from the current process environment.
func DetectCaps(isTTY bool) Caps {
	return DetectCapsFromEnv(isTTY, os.LookupEnv)
}

// DetectCapsFromEnv detects terminal capabilities using the supplied environment
// lookup function. It performs no I/O and no terminal queries.
func DetectCapsFromEnv(isTTY bool, lookup func(string) (string, bool)) Caps {
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}

	var caps Caps
	caps.IsTTY = isTTY

	if termVal, ok := lookup("TERM"); ok {
		caps.Dumb = strings.EqualFold(strings.TrimSpace(termVal), "dumb")
	}

	// Per https://no-color.org, a non-empty NO_COLOR disables color and takes
	// precedence over CLICOLOR_FORCE.
	if v, ok := lookup("NO_COLOR"); ok && v != "" {
		caps.NoColor = true
	} else if v, ok := lookup("CLICOLOR_FORCE"); ok && isForceColor(v) {
		caps.ForceColor = true
	}

	// PULSE_REDUCED_MOTION overrides REDUCED_MOTION when set and non-empty.
	if v, ok := lookup("PULSE_REDUCED_MOTION"); ok && strings.TrimSpace(v) != "" {
		caps.ReducedMotion = parseEnvBool(v)
	} else if v, ok := lookup("REDUCED_MOTION"); ok && strings.TrimSpace(v) != "" {
		caps.ReducedMotion = parseEnvBool(v)
	}

	return caps
}

func isForceColor(v string) bool {
	s := strings.TrimSpace(v)
	return s != "" && s != "0" && !strings.EqualFold(s, "false")
}

func parseEnvBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// MotionPolicy controls animation and motion fidelity.
// Precedence is MotionOff > MotionReduced > MotionAuto.
type MotionPolicy uint8

const (
	// MotionAuto enables full motion unless reduced by system preferences.
	MotionAuto MotionPolicy = iota
	// MotionReduced simplifies or slows motion while preserving feedback.
	MotionReduced
	// MotionOff disables all non-essential motion and animations.
	MotionOff
)

// String returns the canonical lowercase name of the motion policy.
func (p MotionPolicy) String() string {
	switch p {
	case MotionAuto:
		return "auto"
	case MotionReduced:
		return "reduced"
	case MotionOff:
		return "off"
	default:
		return "auto"
	}
}

// ParseMotionPolicy parses a case-insensitive policy name ("auto", "reduced", "off").
func ParseMotionPolicy(s string) (MotionPolicy, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto":
		return MotionAuto, true
	case "reduced":
		return MotionReduced, true
	case "off":
		return MotionOff, true
	default:
		return MotionAuto, false
	}
}

// ResolveMotion resolves the effective MotionPolicy given an explicit user/app
// policy and a system reduced-motion hint, enforcing off > reduced > auto.
func ResolveMotion(policy MotionPolicy, reducedBySystem bool) MotionPolicy {
	switch policy {
	case MotionOff:
		return MotionOff
	case MotionReduced:
		return MotionReduced
	default:
		if reducedBySystem {
			return MotionReduced
		}
		return MotionAuto
	}
}
