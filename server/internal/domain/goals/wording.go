package goals

import (
	"slices"
	"strconv"
)

// AmountText formats a number with its unit. Currency symbols go in front.
func AmountText(value float64, unit string) string {
	number := strconv.FormatFloat(value, 'f', -1, 64)
	switch {
	case unit == "":
		return number
	case slices.Contains([]string{"£", "€", "$"}, unit):
		return unit + number
	default:
		return number + " " + unit
	}
}

// TargetText describes what the goal asks for, for example "3 runs every week".
// It is empty for a one-off goal that is only done or not done.
func (g Goal) TargetText() string {
	noun := map[Cadence]string{Weekly: "week", Monthly: "month", Annual: "year"}[g.Cadence]
	every := ""
	if g.Repeating {
		every = " every " + noun
	}
	switch g.Measure {
	case Count:
		if every == "" {
			every = " in a " + noun
		}
		return AmountText(g.Target, g.Unit) + every
	case Value:
		return "aiming for " + AmountText(g.Target, g.Unit)
	case Milestones:
		if g.Target == 1 {
			return "1 step" + every
		}
		return AmountText(g.Target, "steps") + every
	case Done:
		fallthrough
	default:
		if g.Repeating {
			return "every " + noun
		}
		return ""
	}
}
