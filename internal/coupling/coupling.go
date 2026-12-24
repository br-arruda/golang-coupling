// Package coupling is the model of the analysis: the packages of a Go project, the couplings between them, and the
// balance of their integration strength, distance and volatility, after Vlad Khononov's "Balancing Coupling in
// Software Design".
package coupling

import "strings"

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

// Coupling is one reference from a package to another.
type Coupling struct {
	Source   Package
	Target   Package
	Strength Strength
	Distance Distance
	// Volatility is that of the target.
	Volatility Volatility
	// File and Line are where the source makes the reference.
	File string
	Line int
}

// Internal reports whether the target belongs to the analyzed project.
func (c Coupling) Internal() bool { return c.Distance != ExternalModule }
