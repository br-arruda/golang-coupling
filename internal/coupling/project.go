package coupling

import (
	"slices"
	"strings"
)

// Project is the set of modules that are analyzed together: one module, or the modules of a workspace.
type Project struct {
	modules map[string]bool
}

// NewProject makes a project of the modules with these paths.
func NewProject(modulePaths ...string) *Project {
	project := &Project{modules: map[string]bool{}}
	for _, path := range modulePaths {
		project.modules[path] = true
	}
	return project
}

// Distance is how far the target is from the source, a package of the project.
func (p *Project) Distance(source, target Package) Distance {
	switch {
	case !p.contains(target):
		return ExternalModule
	case source.ModulePath == target.ModulePath && adjacent(source.directory(), target.directory()):
		return AdjacentPackage
	default:
		return DifferentPackage
	}
}

func (p *Project) contains(pkg Package) bool { return p.modules[pkg.ModulePath] }

// adjacent compares two directories of one module by the rule of ADR-003.
func adjacent(one, other string) bool {
	a, b := withoutLayout(one), withoutLayout(other)
	if len(a) > len(b) {
		a, b = b, a
	}
	if slices.Equal(a, b[:len(a)]) {
		return true
	}
	parent := len(a) - 1
	return len(a) == len(b) && parent > 0 && slices.Equal(a[:parent], b[:parent])
}

// withoutLayout splits a directory in its elements and leaves out those that only follow the usual layout of a module.
func withoutLayout(directory string) []string {
	return slices.DeleteFunc(strings.Split(directory, "/"), func(element string) bool {
		return element == "" || element == "internal" || element == "pkg" || element == "cmd"
	})
}

// DisplayName is the name a person reads: the directory of a package of the project from the root of its module, and
// the import path of any other package, so that the two never read alike.
func (p *Project) DisplayName(pkg Package) string {
	switch {
	case !p.contains(pkg):
		return pkg.ImportPath
	case pkg.directory() == "":
		return "."
	default:
		return "./" + pkg.directory()
	}
}
