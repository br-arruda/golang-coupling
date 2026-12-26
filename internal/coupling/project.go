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
	// through are the types that the writes of a package to the variables of another go through.
	through map[pair][]WrittenType
	// resting are the declarations by which the writes go through a type that was not found, and untold the writes with
	// something on the way that was not found.
	resting map[pair][]WrittenType
	untold  map[pair]bool
	// lacking are what the writes go through that was not found, also where it is taken for a mistake of the code.
	lacking map[pair][]WrittenType
	// notRead are the packages of the project that were described and of which nothing was read.
	notRead map[Package]bool
	// testSupport are the packages that were read as test files are, in the order in which they were added.
	testSupport []Package
	traits      map[Package]Traits
	// The other packages of the project that each package refers to, and those that refer to it.
	dependencies, dependents neighbours
	// The other packages of the project that the tests of each package import.
	testImports neighbours
	// The other packages of the project that the generated files of each package import, and those whose generated files import it.
	generatedImports, generatedImporters neighbours
	// choices are those that nothing decides, and undecided the places among them of the one that each written path is imported by, by the
	// path of the module that imports it.
	choices   []Choice
	undecided map[string]map[string]int
	// What each package declares, by name.
	declarations map[Package][]Declaration
	// The functions and the types that the size of each package counts.
	counted map[Package][]Declaration
	// notCheckedOut is how many Go files a sparse checkout leaves out.
	notCheckedOut int
	// submodulesNotRead is how many submodules with code of the project were not read.
	submodulesNotRead int
	// packagesNotRead is how many packages of the project are used and were not read.
	packagesNotRead int
	// packagesOfAnother is how many more a module lacks and another one with its path has, where nothing tells which of the two is used.
	packagesOfAnother int
	// packagesNotChecked is how many packages of it have code whose types could not be checked.
	packagesNotChecked int
	// isSparseNotAsked and sparseNotAskedBelow are what SetSparseNotAsked told.
	isSparseNotAsked    bool
	sparseNotAskedBelow int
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

// without is those of a package that are not among its others.
func (n neighbours) without(others neighbours, pkg Package) []Package {
	return slices.DeleteFunc(n.of(pkg), func(each Package) bool { return others[pkg][each] })
}

// pair is what a coupling ties.
type pair struct{ source, target Package }

// NewProject makes a project of the modules with these paths.
func NewProject(modulePaths ...string) *Project {
	project := &Project{
		modules:      map[string]bool{},
		packages:     map[string]Package{},
		references:   map[pair][]Reference{},
		through:      map[pair][]WrittenType{},
		resting:      map[pair][]WrittenType{},
		untold:       map[pair]bool{},
		lacking:      map[pair][]WrittenType{},
		notRead:      map[Package]bool{},
		traits:       map[Package]Traits{},
		dependencies: neighbours{},
		dependents:   neighbours{},
		testImports:  neighbours{},

		generatedImports:   neighbours{},
		generatedImporters: neighbours{},

		undecided:    map[string]map[string]int{},
		declarations: map[Package][]Declaration{},
		counted:      map[Package][]Declaration{},
	}
	for _, path := range modulePaths {
		project.modules[path] = true
	}
	return project
}

// SetRoot tells the project which directory is analyzed, by its absolute path. A person reads the packages from there.
func (p *Project) SetRoot(directory string) { p.root = directory }

// SetNotCheckedOut tells the project how many of its Go files a sparse checkout leaves out, so that nothing is known of them.
func (p *Project) SetNotCheckedOut(files int) { p.notCheckedOut = files }

// NotCheckedOut is that number, 0 when it was not told.
func (p *Project) NotCheckedOut() int { return p.notCheckedOut }

// SetSubmodulesNotRead tells the project how many submodules have code of it that was not read.
func (p *Project) SetSubmodulesNotRead(submodules int) { p.submodulesNotRead = submodules }

// SubmodulesNotRead is that number, 0 when it was not told.
func (p *Project) SubmodulesNotRead() int { return p.submodulesNotRead }

// SetPackagesNotRead tells the project how many packages of it are imported by what was read, and have no file that was found; and how many
// more a module lacks of which another one with its path has a file, where nothing tells of which of the two the import is.
func (p *Project) SetPackagesNotRead(packages, ofAnother int) {
	p.packagesNotRead, p.packagesOfAnother = packages, ofAnother
}

// PackagesNotRead are the two numbers, 0 when they were not told.
func (p *Project) PackagesNotRead() (packages, ofAnother int) {
	return p.packagesNotRead, p.packagesOfAnother
}

// SetPackagesNotChecked tells the project how many packages of it have code whose types could not be checked.
func (p *Project) SetPackagesNotChecked(packages int) { p.packagesNotChecked = packages }

// PackagesNotChecked is that number, 0 when it was not told.
func (p *Project) PackagesNotChecked() int { return p.packagesNotChecked }

// SetSparseNotAsked tells the project of the sparse checkouts that git could not be asked about, so that nobody knows which files
// they leave out: whether the one of the analyzed directory is, and how many of the repositories below it are.
func (p *Project) SetSparseNotAsked(isRoot bool, below int) {
	p.isSparseNotAsked, p.sparseNotAskedBelow = isRoot, below
}

// SparseNotAsked is that, false and 0 when it was not told.
func (p *Project) SparseNotAsked() (isRoot bool, below int) {
	return p.isSparseNotAsked, p.sparseNotAskedBelow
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

// DisplayName is the name a person reads: the directory of a package of the project from the analyzed one, with "/" on
// every system, and the import path of any other package, so that the two never read alike. A package whose directory is
// not known, or not in the analyzed one, reads as its import path too.
func (p *Project) DisplayName(pkg Package) string {
	return cmp.Or(p.nameOf(p.traits[pkg].Directory), pkg.ImportPath)
}

// nameOf is the DirectoryName of an absolute path, empty for one that is not in the analyzed directory.
func (p *Project) nameOf(directory string) string {
	inside, err := filepath.Rel(p.root, directory)
	if p.root == "" || err != nil || !filepath.IsLocal(inside) {
		return ""
	}
	return DirectoryName(filepath.ToSlash(inside))
}

// CandidateNames are what a person reads for the directories of which one is that of the package, none when it is known.
func (p *Project) CandidateNames(pkg Package) []string {
	var names []string
	for _, each := range p.traits[pkg].Candidates {
		names = append(names, cmp.Or(p.nameOf(each), filepath.ToSlash(each)))
	}
	return names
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

// DescribeNotRead keeps what is known of a package of the project of which nothing was read, and which is none of its Packages.
func (p *Project) DescribeNotRead(pkg Package, traits Traits) {
	p.notRead[pkg], p.traits[pkg] = true, traits
}

// AddTestSupport keeps the name and the directory of a package that is read as test files are, and which is none of its Packages.
func (p *Project) AddTestSupport(pkg Package, directory string) {
	p.testSupport, p.traits[pkg] = append(p.testSupport, pkg), Traits{Directory: directory}
}

// TestSupport lists the packages that were so added.
func (p *Project) TestSupport() []Package { return slices.Clone(p.testSupport) }

// NotRead lists by import path the packages that were so described.
func (p *Project) NotRead() []Package {
	return slices.SortedFunc(maps.Keys(p.notRead), comparePackages)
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

// AddGeneratedImport tells that a generated file of a package of the project imports another package. It is no reference, and
// makes no coupling and no dependency. An import from outside the project is not kept.
func (p *Project) AddGeneratedImport(source, target Package) {
	if source.ImportPath != target.ImportPath && p.contains(target) {
		p.generatedImports.add(source, target)
		p.generatedImporters.add(target, source)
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

// CouplingEvidence is what the volatility of a coupling rests on, nil for each part that does not count.
type CouplingEvidence struct {
	// Target and Source are the evidence of the two packages.
	Target, Source *VolatilityEvidence
	// Variables is the evidence of the variables of the target that the source writes and of the types that the writes go
	// through: its commits are only those that changed one of them, or may have. They are the ones of Counted. What the project
	// declared of a package stands in for its commits, which are not among them.
	Variables *VolatilityEvidence
	Counted   Writes
	// Types is the evidence of the other packages that declare one of these types and whose commits do not count one by one:
	// the project declared how volatile they are, or nobody looked at what their commits changed.
	Types []TypeEvidence
	// Untold says that something on the way of the writes was not found: a variable, a type, or what goes on behind one. The
	// two packages count then, whatever the commits did to what was found.
	Untold bool
}

// TypeEvidence is the evidence of a package for the first of its types that a write goes through.
type TypeEvidence struct {
	WrittenType
	VolatilityEvidence
}

// Volatility is the highest of those that count.
func (e CouplingEvidence) Volatility() Volatility {
	highest := LowVolatility
	for _, each := range []*VolatilityEvidence{e.Target, e.Source, e.Variables} {
		if each != nil {
			highest = higher(highest, each.Volatility())
		}
	}
	for _, each := range e.Types {
		highest = higher(highest, each.Volatility())
	}
	return highest
}

// Evidence is what the volatility of a coupling between two packages of the project rests on.
func (p *Project) Evidence(c Coupling) CouplingEvidence {
	return p.evidence(pair{c.Source, c.Target}, c.References)
}

// evidence is the one of the target. When the source writes a variable of the target the two share a state, and a change of
// either reaches the other: the evidence of the source counts too, whatever else ties them.
//
// Each package that declares something on the way of the writes, a variable or a type, gives what is known of it: what the
// project declared of it or, where it declared nothing, the commits that changed what is on the way, each once for all of these
// packages. The highest of them counts.
//
// When nothing stronger ties the two packages, the state that they share is only what is on the way (ADR-005). So where all of
// it was found, and the history says that no commit changed it, no commit of the two packages counts. Where one did, those of
// the two packages count too, and may only raise what the others give. What was not found may lead to more, which nobody can
// follow: the two packages count then as well, and the commits of what was found may only raise what they give.
func (p *Project) evidence(tied pair, references []Reference) CouplingEvidence {
	source, target := p.traits[tied.source], p.traits[tied.target]
	if len(variablesWritten(references)) == 0 {
		return CouplingEvidence{Target: &target.Volatility}
	}
	ofTarget := target.VolatilityForWriters()
	found := CouplingEvidence{Target: &ofTarget, Source: &source.Volatility, Types: p.evidenceOfTypes(tied), Untold: p.isUntold(tied, references)}
	if strongest(references) != VariableWrite.Strength() {
		return found
	}
	written := p.writes(tied, references, func(pkg Package) bool { return pkg == tied.target || p.isCountedByCommits(pkg) })
	found.Counted = p.writes(tied, references, p.isCountedByCommits)
	if p.isCountedByCommits(tied.target) || len(found.Counted.Types) > 0 {
		found.Variables = &VolatilityEvidence{
			HistoryRead: true, HistoryCut: p.isCutFor(tied), Commits: found.Counted.Altered + found.Counted.MayAlter,
		}
	}
	if !target.Used.Read || found.Untold || written.Altered+written.MayAlter > 0 {
		return found
	}
	if !target.Volatility.IsDeclared() {
		found.Target = nil
	}
	if !source.Volatility.IsDeclared() {
		found.Source = nil
	}
	return found
}

// isCutFor says whether the history lacks commits of one of the packages with something on the way of the writes.
func (p *Project) isCutFor(tied pair) bool {
	return p.traits[tied.target].Volatility.HistoryCut ||
		slices.ContainsFunc(p.typesWritten(tied), func(each WrittenType) bool { return p.traits[each.Package].Volatility.HistoryCut })
}

// isUntold says whether something on the way of the writes was not found.
func (p *Project) isUntold(tied pair, references []Reference) bool {
	return p.untold[tied] || len(p.resting[tied]) > 0 || isAnyOf(variablesWritten(references), p.traits[tied.target].Unfound.Names) ||
		slices.ContainsFunc(p.typesWritten(tied), p.isUnfound)
}

func (p *Project) isUnfound(each WrittenType) bool {
	return slices.Contains(p.traits[each.Package].Unfound.Names, each.Name)
}

// evidenceOfTypes is the one of each package but the target whose commits do not tell how much its types change.
func (p *Project) evidenceOfTypes(tied pair) []TypeEvidence {
	var found []TypeEvidence
	for _, each := range p.typesWritten(tied) {
		isOfLast := len(found) > 0 && found[len(found)-1].Package == each.Package
		if each.Package == tied.target || p.isCountedByCommits(each.Package) || isOfLast {
			continue
		}
		evidence := p.traits[each.Package].Volatility
		if len(p.traits[each.Package].Candidates) > 0 {
			found = append(found, TypeEvidence{each, evidence}) // the two packages count for a type, and not for where it is
			continue
		}
		if !evidence.IsDeclared() && p.isUnfound(each) {
			continue // the two packages count for it
		}
		if !evidence.IsDeclared() {
			evidence.HistoryRead = false // the number of its commits says nothing of the type
		}
		found = append(found, TypeEvidence{each, evidence})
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

// OnlyGeneratedDependencies lists by import path the other packages of the project that only generated files of the package
// import, so that they are none of its dependencies.
func (p *Project) OnlyGeneratedDependencies(pkg Package) []Package {
	return p.generatedImports.without(p.dependencies, pkg)
}

// OnlyGeneratedDependents lists by import path the other packages of the project of which only generated files import the
// package, so that they are none of its dependents.
func (p *Project) OnlyGeneratedDependents(pkg Package) []Package {
	return p.generatedImporters.without(p.dependents, pkg)
}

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
