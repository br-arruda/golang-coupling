package output

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// dimensions gives the share of each level of the three dimensions.
func dimensions(couplings []coupling.Coupling) string {
	if len(couplings) == 0 {
		return ""
	}
	return section("3-Dimensional Analysis:",
		"Strength:   "+shares(couplings, []string{"Contract", "Model", "Functional", "Intrusive"},
			func(c coupling.Coupling) string { return string(c.Strength) }),
		"Distance:   "+shares(couplings, []string{"Adjacent", "Different", "External"},
			func(c coupling.Coupling) string { return distanceNames[c.Distance] }),
		"Volatility: "+shares(couplings, volatilityLevels(couplings),
			func(c coupling.Coupling) string { return string(c.Volatility) }),
	)
}

var distanceNames = map[coupling.Distance]string{
	coupling.AdjacentPackage:  "Adjacent",
	coupling.DifferentPackage: "Different",
	coupling.ExternalModule:   "External",
}

// volatilityLevels has the one that is not known only when a coupling has it.
func volatilityLevels(couplings []coupling.Coupling) []string {
	levels := []string{"Low", "Medium", "High"}
	if slices.ContainsFunc(couplings, func(c coupling.Coupling) bool { return !c.Volatility.Known() }) {
		levels = append(levels, string(coupling.UnknownVolatility))
	}
	return levels
}

func shares(couplings []coupling.Coupling, levels []string, levelOf func(coupling.Coupling) string) string {
	counts := countBy(couplings, levelOf)
	parts := make([]string, len(levels))
	for i, level := range levels {
		parts[i] = level + " " + percentage(counts[level], len(couplings))
	}
	return strings.Join(parts, " / ")
}

// The classifications, in the order in which a person reads them.
var classifications = []struct {
	symbol string
	is     coupling.Classification
	gloss  string
}{
	{"✅", coupling.HighCohesion, "strong+close"},
	{"✅", coupling.LooseCoupling, "weak+far"},
	{"🤔", coupling.Acceptable, "strong+far or weak+close, low/medium volatility"},
	{"❌", coupling.GlobalComplexity, "strong+far+volatile"},
	{"🔍", coupling.LocalComplexity, "weak+close+volatile"},
}

// balanceState counts the couplings of each classification that has any.
func balanceState(couplings []coupling.Coupling) string {
	counts := countBy(couplings, func(c coupling.Coupling) coupling.Classification { return c.ChangeProfile().Classification })
	var lines []string
	for _, each := range classifications {
		if count := counts[each.is]; count > 0 {
			lines = append(lines, fmt.Sprintf("%s %s (%s): %d (%s)",
				each.symbol, each.is, each.gloss, count, percentage(count, len(couplings))))
		}
	}
	return section("Balance State:", lines...)
}

func countBy[K comparable](couplings []coupling.Coupling, keyOf func(coupling.Coupling) K) map[K]int {
	counts := map[K]int{}
	for _, each := range couplings {
		counts[keyOf(each)]++
	}
	return counts
}

// percentage rounds to a whole number, and a half to the even one, as the original does.
func percentage(count, total int) string {
	return fmt.Sprintf("%.0f%%", float64(count)/float64(total)*100)
}
