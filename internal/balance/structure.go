package balance

import (
	"fmt"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// The numbers above which a package is large (ADR-005).
const (
	maxFunctions = 120
	maxTypes     = 60
)

const splitByResponsibility = "If its responsibilities evolve independently, consider a package for each, named after what " +
	"it provides, as net/http leaves cookies to net/http/cookiejar."

// Limits are the numbers above which a package has too many couplings.
type Limits struct {
	// Dependencies is for the packages that one depends on.
	Dependencies uint
	// Dependents is for the packages that depend on one.
	Dependents uint
}

// Structure finds the packages of a project that are too large, that depend on too many others, or that too many others
// depend on.
func Structure(project *coupling.Project, limits Limits) []Issue {
	var found []Issue
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		for _, issue := range []Issue{
			godPackage(pkg, traits),
			highEfferentCoupling(pkg, len(project.Dependencies(pkg)), limits.Dependencies, project.IsEntrypoint(pkg)),
			highAfferentCoupling(pkg, len(project.Dependents(pkg)), limits.Dependents, traits.Prelude),
		} {
			if issue.Severity > 0 {
				found = append(found, issue)
			}
		}
	}
	return found
}

func godPackage(pkg coupling.Package, traits coupling.Traits) Issue {
	return Issue{
		Kind:     GodPackage,
		Severity: max(severityOfCount(traits.Functions, maxFunctions), severityOfCount(traits.Types, maxTypes)),
		Source:   pkg.ImportPath,
		Target:   fmt.Sprintf("%d functions, %d types", traits.Functions, traits.Types),
		Description: fmt.Sprintf("The package is large (functions: %d/%d, types: %d/%d).",
			traits.Functions, maxFunctions, traits.Types, maxTypes),
		Action: splitByResponsibility,
		Score:  0.5,
	}
}

func highEfferentCoupling(pkg coupling.Package, count int, limit uint, entrypoint bool) Issue {
	issue := Issue{
		Kind:        HighEfferentCoupling,
		Severity:    severityOfCount(count, limit),
		Source:      pkg.ImportPath,
		Target:      fmt.Sprintf("%d dependencies", count),
		Description: fmt.Sprintf("The package depends on %d other packages of the project (threshold: %d).", count, limit),
		Action:      splitByResponsibility,
		Score:       scoreOfCount(count, limit),
	}
	if entrypoint {
		issue.Severity = min(issue.Severity, Low)
		issue.Description = fmt.Sprintf("The entrypoint wires %d packages of the project (threshold: %d): "+
			"expected where a program starts, not a defect.", count, limit)
		issue.Action = "No action needed: an entrypoint is expected to depend on many packages."
	}
	return issue
}

func highAfferentCoupling(pkg coupling.Package, count int, limit uint, prelude bool) Issue {
	if prelude {
		return Issue{}
	}
	return Issue{
		Kind:        HighAfferentCoupling,
		Severity:    severityOfCount(count, limit),
		Source:      fmt.Sprintf("%d dependents", count),
		Target:      pkg.ImportPath,
		Description: fmt.Sprintf("%d other packages of the project depend on this one (threshold: %d).", count, limit),
		Action:      "If it hides volatile knowledge, consider a small interface that offers only what its dependents use.",
		Score:       scoreOfCount(count, limit),
	}
}

// severityOfCount is the severity of a count before anything else is known, and none when the count is within its limit.
func severityOfCount(count int, limit uint) Severity {
	switch counted := uint(count); {
	case counted <= limit:
		return 0
	case counted-limit <= limit:
		return Medium
	default:
		return High
	}
}

// scoreOfCount falls from 1 with no coupling to 0 at three times the limit.
func scoreOfCount(count int, limit uint) float64 {
	return max(0, 1-float64(count)/(3*float64(limit)))
}
