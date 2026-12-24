package coupling

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// Project is the set of modules that are analyzed together: one module, or the modules of a workspace.
type Project struct {
	// root is the analyzed directory, empty when the project was not told which one it is.
	root       string
	modules    map[string]bool
	packages   map[string]Package
	references map[pair][]Reference
	traits     map[Package]Traits
	// The other packages of the project that each package refers to, and those that refer to it.
	dependencies, dependents neighbours
	// The other packages of the project that the tests of each package import.
	testImports neighbours
	// What each package declares, by name.
	declarations map[Package][]Declaration
}

type neighbours map[Package]map[Package]bool

func (n neighbours) add(pkg, neighbour Package) {
	if n[pkg] == nil {
		n[pkg] = map[Package]bool{}
	}
	n[pkg][neighbour] = true
}

func (n neighbours) of(pkg Package) []Package {
	return slices.SortedFunc(maps.Keys(n[pkg]), comparePackages)
}

// pair is what a coupling ties.
type pair struct{ source, target Package }

// NewProject makes a project of the modules with these paths.
func NewProject(modulePaths ...string) *Project {
	project := &Project{
		modules:      map[string]bool{},
		packages:     map[string]Package{},
		references:   map[pair][]Reference{},
		traits:       map[Package]Traits{},
		dependencies: neighbours{},
		dependents:   neighbours{},
		testImports:  neighbours{},
		declarations: map[Package][]Declaration{},
	}
	for _, path := range modulePaths {
		project.modules[path] = true
	}
	return project
}

// SetRoot tells the project which directory is analyzed, by its absolute path. A person reads the packages from there.
func (p *Project) SetRoot(directory string) { p.root = directory }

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

// DisplayName is the name a person reads: the directory of a package of the project from the analyzed one, with "/" on
// every system, and the import path of any other package, so that the two never read alike. A package whose directory is
// not known, or not in the analyzed one, reads as its import path too.
func (p *Project) DisplayName(pkg Package) string {
	inside, err := filepath.Rel(p.root, p.traits[pkg].Directory)
	switch {
	case p.root == "" || err != nil || !filepath.IsLocal(inside):
		return pkg.ImportPath
	default:
		return DirectoryName(filepath.ToSlash(inside))
	}
}

// DirectoryName is the name that a person reads for a directory, given by its path from the analyzed one, with "/".
func DirectoryName(inside string) string {
	if inside == "." {
		return inside
	}
	return "./" + inside
}

// DisplayNames has the DisplayName of each package of the project by its import path.
func (p *Project) DisplayNames() map[string]string {
	names := make(map[string]string, len(p.packages))
	for path, pkg := range p.packages {
		names[path] = p.DisplayName(pkg)
	}
	return names
}

// AddPackage puts a package of its modules in the project. Adding it again changes nothing.
func (p *Project) AddPackage(pkg Package) { p.packages[pkg.ImportPath] = pkg }

// Describe keeps what was learned of a package, in place of what the project knew of it. Of a package outside the project
// nothing is kept.
func (p *Project) Describe(pkg Package, traits Traits) {
	if p.contains(pkg) {
		p.traits[pkg] = traits
	}
}

// Traits is what was learned of a package; false when it was not described.
func (p *Project) Traits(pkg Package) (Traits, bool) {
	traits, described := p.traits[pkg]
	return traits, described
}

// Packages lists the packages by import path.
func (p *Project) Packages() []Package {
	return slices.SortedFunc(maps.Values(p.packages), comparePackages)
}

// AddReference puts in the project a reference that one of its packages makes to another package, of the project or not.
// What a package refers to inside itself is no coupling, and is not kept.
func (p *Project) AddReference(source, target Package, reference Reference) {
	if source.ImportPath == target.ImportPath {
		return
	}
	tied := pair{source, target}
	p.references[tied] = append(p.references[tied], reference)
	if p.contains(target) {
		p.dependencies.add(source, target)
		p.dependents.add(target, source)
	}
}

// AddTestImport tells that a test file of a package of the project imports another package. It shows that the two are tied,
// and is no reference: it makes no coupling and no dependency. An import from outside the project is not kept.
func (p *Project) AddTestImport(source, target Package) {
	if source.ImportPath != target.ImportPath && p.contains(target) {
		p.testImports.add(source, target)
	}
}

// Couplings lists the couplings by source and target, each with its references by file and line.
func (p *Project) Couplings() []Coupling {
	couplings := make([]Coupling, 0, len(p.references))
	for tied, references := range p.references {
		couplings = append(couplings, Coupling{
			Source:     tied.source,
			Target:     tied.target,
			Strength:   strongest(references),
			Distance:   p.Distance(tied.source, tied.target),
			Volatility: p.evidence(tied, references).Volatility(),
			References: slices.SortedFunc(slices.Values(references), compareReferences),
		})
	}
	slices.SortFunc(couplings, func(a, b Coupling) int {
		return cmp.Or(comparePackages(a.Source, b.Source), comparePackages(a.Target, b.Target))
	})
	return couplings
}

// CouplingEvidence is what the volatility of a coupling rests on.
type CouplingEvidence struct {
	// Target is the evidence of the target.
	Target VolatilityEvidence
	// OfVariables says that the commits of Target are only those that changed a variable that the source writes, or may have.
	OfVariables bool
	// Source is the evidence of the source, nil where it does not count.
	Source *VolatilityEvidence
}

// Volatility is the higher of the two that count.
func (e CouplingEvidence) Volatility() Volatility {
	if e.Source == nil {
		return e.Target.Volatility()
	}
	return higher(e.Target.Volatility(), e.Source.Volatility())
}

// Evidence is what the volatility of a coupling between two packages of the project rests on.
func (p *Project) Evidence(c Coupling) CouplingEvidence {
	return p.evidence(pair{c.Source, c.Target}, c.References)
}

// evidence is the one of the target. When the source writes a variable of the target the two share a state, and a change of
// either reaches the other: the evidence of the source counts too, whatever else ties them.
//
// When nothing stronger ties them, the state that they share is only the variables. So where the history says which commits
// changed these, it is those that count, and no other commit of the two packages (ADR-005). What the project declared of
// either decides as for any other write.
func (p *Project) evidence(tied pair, references []Reference) CouplingEvidence {
	source, target := p.traits[tied.source], p.traits[tied.target]
	written := variablesWritten(references)
	switch {
	case len(written) == 0:
		return CouplingEvidence{Target: target.Volatility}
	case !target.Used.Read || strongest(references) != VariableWrite.Strength():
		return CouplingEvidence{Target: target.VolatilityForWriters(), Source: &source.Volatility}
	}
	found := CouplingEvidence{Target: target.VolatilityOfVariables(written...)}
	found.OfVariables = found.Target.Basis() == HistoryBasis
	if source.Volatility.IsDeclared() {
		found.Source = &source.Volatility
	}
	return found
}

// variablesWritten has the name of each variable that the references write, once.
func variablesWritten(references []Reference) []string {
	var names []string
	for _, reference := range references {
		if reference.Kind == VariableWrite && !slices.Contains(names, reference.Name) {
			names = append(names, reference.Name)
		}
	}
	return names
}

// Dependencies lists by import path the other packages of the project that the package refers to.
func (p *Project) Dependencies(pkg Package) []Package { return p.dependencies.of(pkg) }

// Dependents lists by import path the other packages of the project that refer to the package.
func (p *Project) Dependents(pkg Package) []Package { return p.dependents.of(pkg) }

// TestImports lists by import path the other packages of the project that the test files of the package import.
func (p *Project) TestImports(pkg Package) []Package { return p.testImports.of(pkg) }

// IsEntrypoint says whether the package is where a program starts: a command, or a package that only commands refer to,
// as the main of a Go program is often thin and leaves the wiring to a package that it calls.
func (p *Project) IsEntrypoint(pkg Package) bool {
	if p.traits[pkg].Command {
		return true
	}
	for dependent := range p.dependents[pkg] {
		if !p.traits[dependent].Command {
			return false
		}
	}
	return len(p.dependents[pkg]) > 0
}
