// Package coupling is the model of the analysis: the packages of a Go project, the couplings between them, and the
// balance of their integration strength, distance and volatility, after Vlad Khononov's "Balancing Coupling in
// Software Design".
package coupling

import (
	"cmp"
	"strings"
)

// Package is a Go package. Its import path is its identity: where two modules of the project share a path, each has its directory in
// brackets after it, as "example.com/a(web)/store", for which WrittenPath gives what files write.
type Package struct {
	ImportPath string
	// ModulePath is the path that the go.mod of its module declares, with that directory. A package of the standard library has none.
	ModulePath string
}

// WrittenPath is the import path that files write for what is known by this one. No path that Go takes has a bracket in it.
func WrittenPath(importPath string) string {
	declared, rest, _ := strings.Cut(importPath, "(")
	_, inside, _ := strings.Cut(rest, ")")
	return declared + inside
}

// PathsBeside gives, for the packages of one form of a project, by what to look for each in another form of it. Both forms are given by
// the directories of their packages, by import path. A package that is in the same directory in both, with the same path, is itself:
// it is looked for by its directory, and any other by the path that files write, as when its module went to another directory.
func PathsBeside(places, others map[string]string) map[string]string {
	writtenAt, paths := map[string]string{}, map[string]string{}
	for importPath, place := range others {
		writtenAt[place] = WrittenPath(importPath)
	}
	for importPath, place := range places {
		if paths[importPath] = WrittenPath(importPath); writtenAt[place] == paths[importPath] {
			paths[importPath] = place
		}
	}
	return paths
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
	// Volatility is the one of the target or, when a reference writes a variable of the target, of the state that the two
	// share: Project.Evidence says what it rests on. It may be not known.
	Volatility Volatility
	References []Reference
}

// VariablesWritten has the name of each variable of the target that the source writes, once.
func (c Coupling) VariablesWritten() []string { return variablesWritten(c.References) }

// Internal reports whether the target belongs to the analyzed project.
func (c Coupling) Internal() bool { return c.Distance != ExternalModule }
