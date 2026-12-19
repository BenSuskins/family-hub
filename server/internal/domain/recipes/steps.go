package recipes

import (
	"regexp"
	"strconv"
	"strings"
)

// Recipes created before the steps column store their method in Recipe.Instructions.
// The JSON API uses this fallback to preserve iOS cook mode for those recipes.
func SplitIntoSteps(text string) []string {
	var steps []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			steps = append(steps, line)
		}
	}
	return steps
}

// Bare "m" and "s" are excluded because they often collide with ordinary recipe prose.
var durationPattern = regexp.MustCompile(
	`(?i)\b(\d+(?:\.\d+)?)\s*(?:-|–|to)?\s*(?:\d+(?:\.\d+)?)?\s*(hours?|hrs?|h|minutes?|mins?|seconds?|secs?)\b`,
)

var unitSeconds = map[string]int{
	"h": 3600, "hr": 3600, "hrs": 3600, "hour": 3600, "hours": 3600,
	"min": 60, "mins": 60, "minute": 60, "minutes": 60,
	"sec": 1, "secs": 1, "second": 1, "seconds": 1,
}

// joinPattern matches the only text allowed to sit between the two halves of a
// compound duration such as "1 hr 30 mins".
var joinPattern = regexp.MustCompile(`^[\s,]*(and\s+)?$`)

// ParseStepDuration finds a timer-worthy duration in a recipe step and returns
// it in seconds, or nil when the step has no recognisable timing.
//
// It takes the *first* duration in the step, so "bake 20 minutes, then rest 10
// minutes" yields 20 minutes rather than 30 — the step's own timer should fire
// at the first thing the cook is waiting for. A range ("10-12 minutes") yields
// its lower bound for the same reason: better to check early than to burn it.
// A compound duration written as adjacent units ("1 hr 30 mins") is summed.
func ParseStepDuration(step string) *int {
	matches := durationPattern.FindAllStringSubmatchIndex(step, -1)
	if len(matches) == 0 {
		return nil
	}

	seconds, ok := matchSeconds(step, matches[0])
	if !ok {
		return nil
	}

	if len(matches) > 1 {
		gap := step[matches[0][1]:matches[1][0]]
		if joinPattern.MatchString(gap) {
			if next, ok := matchSeconds(step, matches[1]); ok && next < seconds {
				seconds += next
			}
		}
	}

	if seconds <= 0 {
		return nil
	}
	return &seconds
}

func matchSeconds(step string, match []int) (int, bool) {
	quantity, err := strconv.ParseFloat(step[match[2]:match[3]], 64)
	if err != nil {
		return 0, false
	}
	unit, ok := unitSeconds[strings.ToLower(step[match[4]:match[5]])]
	if !ok {
		return 0, false
	}
	return int(quantity * float64(unit)), true
}

// A nil entry means "no timer for this step". An empty step list returns nil
// so the field is omitted when serialised.
func StepDurations(steps []string) []*int {
	if len(steps) == 0 {
		return nil
	}
	durations := make([]*int, len(steps))
	for i, step := range steps {
		durations[i] = ParseStepDuration(step)
	}
	return durations
}
