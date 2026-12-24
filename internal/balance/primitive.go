package balance

import (
	"fmt"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// The numbers from which a function takes too many basic types (ADR-005).
const (
	minBasicParameters = 3
	minBasicPercentage = 60
)

// PrimitiveObsessions finds the functions and methods of a project that take mostly parameters of basic types. Each is Low:
// only a person can say whether the values have a meaning that their types hide.
func PrimitiveObsessions(project *coupling.Project) []Issue {
	var found []Issue
	for _, pkg := range project.Packages() {
		traits, _ := project.Traits(pkg)
		for _, function := range traits.Signatures {
			if isMostlyBasic(function) {
				found = append(found, primitiveObsession(pkg, function))
			}
		}
	}
	return found
}

func isMostlyBasic(function coupling.Signature) bool {
	return function.Basic >= minBasicParameters && 100*function.Basic >= minBasicPercentage*function.Parameters
}

func primitiveObsession(pkg coupling.Package, function coupling.Signature) Issue {
	return Issue{
		Kind:     PrimitiveObsession,
		Severity: Low,
		Source:   pkg.ImportPath,
		Target:   fmt.Sprintf("%s: %d of %d parameters", function.Name, function.Basic, function.Parameters),
		Description: fmt.Sprintf("The function %s at %s:%d has %d parameters, %d of them of basic types.",
			function.Name, function.File, function.Line, function.Parameters, function.Basic),
		Action: "Consider a defined type for each value that has a meaning of its own, as time.Duration in place of an int of " +
			"seconds, or a struct for those that travel together, as net.TCPAddr for an address and its port.",
		Score:      0.7,
		TimesLimit: timesLimit(function.Basic, minBasicParameters),
	}
}
