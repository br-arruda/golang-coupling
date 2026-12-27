package output

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// dimensions tells how many couplings there are and, of those inside the project, the share of each level of the three
// dimensions. Nothing is known of a package outside the project, so its couplings are only counted.
func dimensions(inside []coupling.Coupling, outside int) string {
	const title = "3-Dimensional Analysis:"
	counts := fmt.Sprintf("Couplings:  %d between packages of the project / %d to packages outside it", len(inside), outside)
	switch {
	case len(inside) > 0:
		return section(title,
			counts+", not in the shares below",
			"Strength:   "+strengths.shares(inside),
			"Distance:   "+distances.shares(inside),
			"Volatility: "+volatilities(inside).shares(inside),
		)
	case outside > 0:
		return section(title, counts)
	default:
		return ""
	}
}

// dimension is one of the three, with its levels in the order in which a person reads them.
type dimension struct {
	levels  []string
	levelOf func(coupling.Coupling) string
}

var (
	strengths = dimension{[]string{"Contract", "Model", "Functional", "Intrusive"},
		func(c coupling.Coupling) string { return string(c.Strength) }}
	distances = dimension{[]string{"Adjacent", "Different"},
		func(c coupling.Coupling) string { return distanceNames[c.Distance] }}
)

var distanceNames = map[coupling.Distance]string{
	coupling.AdjacentPackage:  "Adjacent",
	coupling.DifferentPackage: "Different",
}

// volatilities has the level that is not known only when a coupling has it.
func volatilities(couplings []coupling.Coupling) dimension {
	levels := []string{"Low", "Medium", "High"}
	if slices.ContainsFunc(couplings, func(c coupling.Coupling) bool { return !c.Volatility.Known() }) {
		levels = append(levels, string(coupling.UnknownVolatility))
	}
	return dimension{levels, func(c coupling.Coupling) string { return string(c.Volatility) }}
}

func (d dimension) shares(couplings []coupling.Coupling) string {
	counts := countBy(couplings, d.levelOf)
	parts := make([]string, len(d.levels))
	for i, level := range d.levels {
		parts[i] = level + " " + percentage(counts[level], len(couplings))
	}
	return strings.Join(parts, " / ")
}

type classification struct {
	is coupling.Classification
	// painful is of a target that is known to be volatile, with the high maintenance effort of the profile.
	painful bool
	name    string
	// dimensions are those that make it.
	dimensions string
}

// The classifications, in the order in which a person reads them. The global complexities whose target is volatile are
// apart, with the name of the original, so that those that take the whole score are not counted with those that take half.
var classifications = []classification{
	{coupling.HighCohesion, false, "✅ High Cohesion", "(strong+close)"},
	{coupling.LooseCoupling, false, "✅ Loose Coupling", "(weak)"},
	{coupling.Acceptable, false, "🤔 Acceptable", "(strong+far, low volatility)"},
	{coupling.GlobalComplexity, false, "🔍 Global Complexity", "(strong+far, medium volatility)"},
	{coupling.GlobalComplexity, true, "❌ Pain Zone", "(strong+far+volatile)"},
	{coupling.NotClassified, false, "❔ Not Classified", "(strong+far, volatility unknown)"},
}

// balanceState counts the couplings of each classification that has any.
func balanceState(couplings []coupling.Coupling) string {
	counts := countBy(couplings, classificationOf)
	var lines []string
	for _, each := range classifications {
		if count := counts[each]; count > 0 {
			lines = append(lines, fmt.Sprintf("%s %s: %d (%s)", each.name, each.dimensions, count, percentage(count, len(couplings))))
		}
	}
	return section("Balance State:", lines...)
}

// classificationOf is the one of the list above that the coupling has.
func classificationOf(c coupling.Coupling) classification {
	profile := c.ChangeProfile()
	return classifications[slices.IndexFunc(classifications, func(each classification) bool {
		return each.is == profile.Classification && each.painful == profile.HighMaintenanceEffort
	})]
}

func countBy[K comparable](couplings []coupling.Coupling, keyOf func(coupling.Coupling) K) map[K]int {
	counts := map[K]int{}
	for _, each := range couplings {
		counts[keyOf(each)]++
	}
	return counts
}

// percentage rounds to a whole number, and a half to the even one, as the original does. What is not zero is never shown
// as zero, and what is not the whole never as the whole.
func percentage(count, total int) string {
	rounded := fmt.Sprintf("%.0f%%", float64(count)/float64(total)*100)
	switch {
	case rounded == "0%" && count > 0:
		return "<1%"
	case rounded == "100%" && count < total:
		return ">99%"
	}
	return rounded
}
