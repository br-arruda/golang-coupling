package balance

import (
	"fmt"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// The numbers of ADR-005, for the days on which a whole package changed.
const (
	// minChangedPackages is how many packages have to change for a quartile of them to say something.
	minChangedPackages = 4
	// minAccidentalDays is the number below which no package changes often, whatever the others do.
	minAccidentalDays = 6
)

// changedPackage is a package that the history shows to have changed.
type changedPackage struct {
	coupling.Package
	evidence coupling.VolatilityEvidence
}

// AccidentalVolatilities finds the packages of a subdomain that should be stable and that keep changing: they are among
// the quarter of the project that changes on the most days. Many commits of one day are how a package was written, or
// rewritten, and not a sign that it keeps changing.
func AccidentalVolatilities(project *coupling.Project) []Issue {
	changed := changedPackages(project)
	if len(changed) < minChangedPackages {
		return nil
	}
	threshold := topQuartile(changed)
	var found []Issue
	for _, pkg := range changed {
		stable := pkg.evidence.Subdomain.Volatility() == coupling.LowVolatility
		if stable && pkg.evidence.Days >= threshold {
			found = append(found, accidentalVolatility(pkg, threshold))
		}
	}
	return found
}

func changedPackages(project *coupling.Project) []changedPackage {
	var changed []changedPackage
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		if evidence := traits.Volatility; evidence.HistoryRead && evidence.Commits > 0 {
			changed = append(changed, changedPackage{pkg, evidence})
		}
	}
	return changed
}

// topQuartile is the number of days from which a package is among those that change most.
func topQuartile(changed []changedPackage) int {
	days := make([]int, len(changed))
	for i, pkg := range changed {
		days[i] = pkg.evidence.Days
	}
	slices.Sort(days)
	return max(days[len(days)*3/4], minAccidentalDays)
}

func accidentalVolatility(pkg changedPackage, threshold int) Issue {
	return Issue{
		Kind:     AccidentalVolatility,
		Severity: Medium,
		Source:   pkg.ImportPath,
		Target:   pkg.ImportPath,
		Description: fmt.Sprintf(
			"The package is %s but changed on %s days, in %s commits (top-quartile threshold: %d days).",
			pkg.evidence.Subdomain, countOf(pkg.evidence.Days, pkg.evidence.HistoryCut), commitsOf(pkg.evidence), threshold),
		Action: "Separate volatile policy from stable supporting/generic implementation.",
		Score:  0.5,
	}
}
