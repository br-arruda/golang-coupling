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
		Action:   actionOnStrong(project, c),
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
	issue.Description = fmt.Sprintf("%s to the distant package %s: %s (%s)",
		opening, project.DisplayName(c.Target), whatIsStrong(c), note)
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

func actionOnStrong(project *coupling.Project, c coupling.Coupling) string {
	source, target := project.DisplayName(c.Source), project.DisplayName(c.Target)
	if c.Strength == coupling.Functional {
		return fmt.Sprintf("If %s has to change this state, consider a function of %s that sets it, "+
			"so that %s alone changes its state", source, target, target)
	}
	return fmt.Sprintf("If %s needs what it reaches in %s, consider exporting it from %s, "+
		"or moving the code next to what it reaches", source, target, target)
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
