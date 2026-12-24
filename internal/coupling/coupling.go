// Package coupling is the model of the analysis: the packages of a Go project, the couplings between them, and the
// balance of their integration strength, distance and volatility, after Vlad Khononov's "Balancing Coupling in
// Software Design".
package coupling

import (
	"cmp"
	"strings"
)

// Package is a Go package. Its import path is its identity.
type Package struct {
	ImportPath string
	// ModulePath is the path that the go.mod of its module declares. A package of the standard library has none.
	ModulePath string
}

// directory is where the package is from the root of its module, empty at the root.
func (p Package) directory() string {
	return strings.TrimPrefix(strings.TrimPrefix(p.ImportPath, p.ModulePath), "/")
}

func comparePackages(a, b Package) int { return cmp.Compare(a.ImportPath, b.ImportPath) }

// Coupling is what ties a package to another: all the references that it makes to it.
type Coupling struct {
	Source Package
	Target Package
	// Strength is the strongest among the references.
	Strength Strength
	Distance Distance
	// Volatility is the one of the target or, when a reference writes a variable of the target, the higher of the two
	// packages. It may be not known.
	Volatility Volatility
	// UnchangedVariables is how many variables of the target the source writes, when that no commit changed any of them is
	// what makes the volatility Medium, and the commits of the packages alone would make it High. It is 0 for any other.
	UnchangedVariables int
	References         []Reference
}

// VariablesWritten has the name of each variable of the target that the source writes, once.
func (c Coupling) VariablesWritten() []string { return variablesWritten(c.References) }

// Internal reports whether the target belongs to the analyzed project.
func (c Coupling) Internal() bool { return c.Distance != ExternalModule }
