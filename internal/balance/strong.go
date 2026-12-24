package balance

import (
	"fmt"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// StrongCouplings finds the strong couplings to a distant package of the project. How much each one weighs follows its
// volatility, and one that is not known is not a stable one (ADR-005).
func StrongCouplings(project *coupling.Project) []Issue {
	var found []Issue
	for _, c := range project.Couplings() {
		if isStrong(c.Strength) && c.Distance == coupling.DifferentPackage {
			found = append(found, strongCoupling(project, c))
		}
	}
	return found
}

// isStrong is the cut of ADR-007.
func isStrong(strength coupling.Strength) bool {
	return strength == coupling.Functional || strength == coupling.Intrusive
}

func strongCoupling(project *coupling.Project, c coupling.Coupling) Issue {
	issue := Issue{
		Kind:     GlobalComplexity,
		Severity: Medium,
		Source:   c.Source.ImportPath,
		Target:   c.Target.ImportPath,
		Score:    c.Score(),
	}
	opening, note := string(c.Strength)+" coupling", "volatility not known"
	switch c.Volatility {
	case coupling.HighVolatility:
		issue.Kind, issue.Severity = CascadingChangeRisk, High
		note = originsOfVolatility(project, c)
	case coupling.MediumVolatility:
		note = "medium volatility"
	case coupling.LowVolatility:
		issue.Severity = Low
		opening = "Acceptable: " + strings.ToLower(opening)
		note = "low volatility neutralizes the distance"
	}
	issue.Description = fmt.Sprintf("%s to the distant package %s (%s)", opening, project.DisplayName(c.Target), note)
	return issue
}

// originsOfVolatility says on what evidence each package that makes the coupling volatile is High, so that the reader can
// judge whether to act now.
func originsOfVolatility(project *coupling.Project, c coupling.Coupling) string {
	upstream := []coupling.Package{c.Target}
	if c.Strength == coupling.Functional {
		upstream = append(upstream, c.Source)
	}
	var origins []string
	for _, pkg := range upstream {
		traits, _ := project.Traits(pkg)
		if traits.Volatility.Volatility() == coupling.HighVolatility {
			origins = append(origins, originOfVolatility(project.DisplayName(pkg), traits.Volatility))
		}
	}
	return strings.Join(origins, "; ")
}

func originOfVolatility(name string, evidence coupling.VolatilityEvidence) string {
	switch evidence.Basis() {
	case coupling.SubdomainBasis:
		return fmt.Sprintf("essential volatility: %s is of a Core subdomain, which genuinely evolves", name)
	case coupling.OverrideBasis:
		return fmt.Sprintf("declared volatility: the project declares that %s changes often", name)
	default:
		return fmt.Sprintf("accidental volatility: driven by recent churn, %d commits of %s, "+
			"and may settle as development stabilizes", evidence.Commits, name)
	}
}
