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

// Structure finds the packages of a project that are too large.
func Structure(project *coupling.Project) []Issue {
	var found []Issue
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		for _, issue := range []Issue{
			godPackage(pkg, traits),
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

// severityOfCount is the severity of a count before anything else is known, and none when the count is within its limit.
func severityOfCount(count, limit int) Severity {
	switch {
	case count <= limit:
		return 0
	case count-limit <= limit:
		return Medium
	default:
		return High
	}
}
