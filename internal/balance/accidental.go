package balance

import (
	"fmt"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// The numbers of ADR-005, for the commits of a whole package.
const (
	// minChangedPackages is how many packages have to change for a quartile of them to say something.
	minChangedPackages = 4
	// minAccidentalCommits is the number below which no package changes often, whatever the others do.
	minAccidentalCommits = 6
)

// changedPackage is a package that the history shows to have changed.
type changedPackage struct {
	coupling.Package
	evidence coupling.VolatilityEvidence
}

// AccidentalVolatilities finds the packages of a subdomain that should be stable and that keep changing: they are among
// the quarter of the project that changes most.
func AccidentalVolatilities(project *coupling.Project) []Issue {
	changed := changedPackages(project)
	if len(changed) < minChangedPackages {
		return nil
	}
	threshold := topQuartile(changed)
	var found []Issue
	for _, pkg := range changed {
		subdomain := pkg.evidence.Subdomain
		stable := subdomain == coupling.Supporting || subdomain == coupling.Generic
		if stable && pkg.evidence.Commits >= threshold {
			found = append(found, accidentalVolatility(pkg, project.DisplayName(pkg.Package), threshold))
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

// topQuartile is the number of commits from which a package is among those that change most.
func topQuartile(changed []changedPackage) int {
	commits := make([]int, len(changed))
	for i, pkg := range changed {
		commits[i] = pkg.evidence.Commits
	}
	slices.Sort(commits)
	return max(commits[len(commits)*3/4], minAccidentalCommits)
}

func accidentalVolatility(pkg changedPackage, name string, threshold int) Issue {
	return Issue{
		Kind:     AccidentalVolatility,
		Severity: Medium,
		Source:   pkg.ImportPath,
		Target:   pkg.ImportPath,
		Description: fmt.Sprintf(
			"Accidental volatility: %s is %s but changed in %d commits (top-quartile threshold: %d)",
			name, pkg.evidence.Subdomain, pkg.evidence.Commits, threshold),
		Action: "Separate volatile policy from stable supporting/generic implementation",
		Score:  0.5,
	}
}
