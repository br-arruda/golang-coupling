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
		if c.Strength.IsStrong() && c.Distance == coupling.DifferentPackage {
			found = append(found, strongCoupling(project, c))
		}
	}
	return found
}

func strongCoupling(project *coupling.Project, c coupling.Coupling) Issue {
	named := strongestReference(c)
	issue := Issue{
		Kind:     GlobalComplexity,
		Severity: Medium,
		Source:   c.Source.ImportPath,
		Target:   c.Target.ImportPath,
		Action:   strongKinds[named.Kind].action,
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
	issue.Description = fmt.Sprintf("%s to a distant package: %s (%s).", opening, whatIsStrong(c, named), note)
	return issue
}

// strongestReference is the first of the references that give the coupling its strength.
func strongestReference(c coupling.Coupling) coupling.Reference {
	return c.References[slices.IndexFunc(c.References, func(reference coupling.Reference) bool {
		return reference.Kind.Strength() == c.Strength
	})]
}

// whatIsStrong names a reference with its place, and counts the strong ones of the coupling.
func whatIsStrong(c coupling.Coupling, named coupling.Reference) string {
	text := fmt.Sprintf("%s %s at %s:%d", strongKinds[named.Kind].use, named.Name, named.File, named.Line)
	strong := 0
	for _, reference := range c.References {
		if reference.Kind.Strength().IsStrong() {
			strong++
		}
	}
	if strong > 1 {
		text += fmt.Sprintf(", one of %d strong references", strong)
	}
	return text
}

// strongKinds says of each strong kind what such a reference does to what it names, and what to do about it.
var strongKinds = map[coupling.Kind]struct{ use, action string }{
	coupling.VariableWrite: {
		use: "writes the variable",
		action: "If the package has to change this state, consider a function of the other package that sets it, " +
			"so that only its owner changes it.",
	},
	coupling.Linkname: {
		use: "a //go:linkname to",
		action: "If the package needs what it reaches in the other package, consider exporting it there, " +
			"or moving the code next to what it reaches.",
	},
	// Such a conversion depends on how the memory of the type is laid out (ADR-007), which no compiler checks.
	coupling.UnsafeConversion: {
		use: "a conversion through unsafe of",
		action: "If the two types stand for the same data, consider a function that converts one into the other " +
			"field by field, offered by the package that owns one of them, so that a change that breaks the conversion " +
			"fails to compile instead of going unseen.",
	},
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
	return fmt.Sprintf("high volatility of %s, %s", name, basisOf(evidence))
}
