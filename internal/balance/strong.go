package balance

import (
	"fmt"
	"slices"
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
		Action:   actionOnStrong(c.Strength),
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
	issue.Description = fmt.Sprintf("%s to a distant package: %s (%s).", opening, whatIsStrong(c), note)
	return issue
}

// whatIsStrong names the first of the references that give the coupling its strength, with its place, and counts the
// strong ones.
func whatIsStrong(c coupling.Coupling) string {
	first := c.References[slices.IndexFunc(c.References, func(reference coupling.Reference) bool {
		return reference.Kind.Strength() == c.Strength
	})]
	named := fmt.Sprintf("%s %s at %s:%d", strongUses[first.Kind], first.Name, first.File, first.Line)
	strong := 0
	for _, reference := range c.References {
		if isStrong(reference.Kind.Strength()) {
			strong++
		}
	}
	if strong > 1 {
		named += fmt.Sprintf(", one of %d strong references", strong)
	}
	return named
}

// strongUses says what a reference of each strong kind does to what it names.
var strongUses = map[coupling.Kind]string{
	coupling.VariableWrite:    "writes the variable",
	coupling.Linkname:         "a //go:linkname to",
	coupling.UnsafeConversion: "a conversion through unsafe of",
}

func actionOnStrong(strength coupling.Strength) string {
	if strength == coupling.Functional {
		return "If the package has to change this state, consider a function of the other package that sets it, " +
			"so that only its owner changes it."
	}
	return "If the package needs what it reaches in the other package, consider exporting it there, " +
		"or moving the code next to what it reaches."
}

// originsOfVolatility says on what evidence the volatility of the coupling is High, so that the reader can judge whether
// to act now.
func originsOfVolatility(project *coupling.Project, c coupling.Coupling) string {
	source, _ := project.Traits(c.Source)
	target, _ := project.Traits(c.Target)
	ofSource := originOfVolatility("the package", source.Volatility)
	ofTarget := originOfVolatility("the other package", target.Volatility)
	switch {
	case target.Volatility.Volatility() != coupling.HighVolatility:
		return ofSource
	case c.Strength == coupling.Functional && source.Volatility.Volatility() == coupling.HighVolatility:
		return "both packages are volatile; " + ofTarget + "; " + ofSource
	default:
		return ofTarget
	}
}

func originOfVolatility(name string, evidence coupling.VolatilityEvidence) string {
	switch evidence.Basis() {
	case coupling.SubdomainBasis:
		return fmt.Sprintf("essential volatility: %s is of a Core subdomain, which genuinely evolves", name)
	case coupling.OverrideBasis:
		return fmt.Sprintf("declared volatility: the project declares that %s changes often", name)
	default:
		return fmt.Sprintf("volatility from the history: %d commits in the window; the project did not classify %s",
			evidence.Commits, name)
	}
}
