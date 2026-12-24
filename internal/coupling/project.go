package coupling

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Project is the set of modules that are analyzed together: one module, or the modules of a workspace.
type Project struct {
	modules   map[string]bool
	packages  map[string]Package
	couplings []Coupling
	// By import path: the other packages of the project that each package refers to, and those that refer to it.
	dependencies, dependents neighbours
}

type neighbours map[string]map[string]bool

func (n neighbours) add(pkg, neighbour Package) {
	if n[pkg.ImportPath] == nil {
		n[pkg.ImportPath] = map[string]bool{}
	}
	n[pkg.ImportPath][neighbour.ImportPath] = true
}

// NewProject makes a project of the modules with these paths.
func NewProject(modulePaths ...string) *Project {
	project := &Project{
		modules:      map[string]bool{},
		packages:     map[string]Package{},
		dependencies: neighbours{},
		dependents:   neighbours{},
	}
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

// adjacent compares two directories of one module by the rule of ADR-003, in which the root is no ancestor.
func adjacent(one, other string) bool {
	if one == other {
		return true
	}
	a, b := withoutLayout(one), withoutLayout(other)
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(a) == 0 {
		return false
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
// the import path of any other package, so that the two never read alike. In a workspace of several modules, which may
// have the same directories, it is the import path of every package.
func (p *Project) DisplayName(pkg Package) string {
	switch {
	case len(p.modules) > 1 || !p.contains(pkg):
		return pkg.ImportPath
	case pkg.directory() == "":
		return "."
	default:
		return "./" + pkg.directory()
	}
}

// AddPackage puts a package of its modules in the project. Adding it again changes nothing.
func (p *Project) AddPackage(pkg Package) { p.packages[pkg.ImportPath] = pkg }

// Packages lists the packages by import path.
func (p *Project) Packages() []Package {
	return slices.SortedFunc(maps.Values(p.packages), func(a, b Package) int {
		return cmp.Compare(a.ImportPath, b.ImportPath)
	})
}

// AddCoupling puts in the project a coupling whose source is one of its packages.
func (p *Project) AddCoupling(c Coupling) {
	p.couplings = append(p.couplings, c)
	if c.Internal() && c.Source.ImportPath != c.Target.ImportPath {
		p.dependencies.add(c.Source, c.Target)
		p.dependents.add(c.Target, c.Source)
	}
}

// Couplings lists the couplings by source, target, file and line.
func (p *Project) Couplings() []Coupling {
	return slices.SortedFunc(slices.Values(p.couplings), compareCouplings)
}

// compareCouplings leaves no tie between two couplings that differ, so that the order in which they were added never
// shows.
func compareCouplings(a, b Coupling) int {
	return cmp.Or(
		cmp.Compare(a.Source.ImportPath, b.Source.ImportPath),
		cmp.Compare(a.Target.ImportPath, b.Target.ImportPath),
		cmp.Compare(a.File, b.File),
		cmp.Compare(a.Line, b.Line),
		cmp.Compare(a.Strength, b.Strength),
		cmp.Compare(a.Distance, b.Distance),
		cmp.Compare(a.Volatility, b.Volatility),
	)
}

// DependencyCount is the number of other packages of the project that the package refers to.
func (p *Project) DependencyCount(pkg Package) int { return len(p.dependencies[pkg.ImportPath]) }

// DependentCount is the number of other packages of the project that refer to the package.
func (p *Project) DependentCount(pkg Package) int { return len(p.dependents[pkg.ImportPath]) }
