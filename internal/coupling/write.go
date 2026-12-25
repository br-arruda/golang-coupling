package coupling

import (
	"cmp"
	"maps"
	"slices"
)

// WrittenType is a type of the project that a write of a variable goes through, or that what it writes is made of, or a
// declaration in whose text the type of the variable is.
type WrittenType struct {
	Package Package
	Name    string
	// Gives says what the declaration is that the variable is set from. It is empty for a type.
	Gives Giving
}

// Giving is a declaration that gives its type to a variable that is declared without one, as "var X = New()" is.
type Giving string

const (
	GivingFunction Giving = "function"
	GivingMethod   Giving = "method"
	GivingVariable Giving = "variable"
	GivingConstant Giving = "constant"
	// GivingUnfound is one that was not found in what was read, so that nothing tells what it is.
	GivingUnfound Giving = "declaration"
)

// Writes are what the source of a coupling writes of the target, and what the commits of the window did to it.
type Writes struct {
	Target Package
	// Variables are those of the target, and Types those of WrittenTypes whose commits tell how much they change. Of the
	// others CouplingEvidence has the packages.
	Variables []string
	Types     []WrittenType
	// Altered is the number of commits that changed the declaration of any of these, and MayAlter that of the others that may
	// have. MayAlterUnparsed are those of MayAlter that count because of a version of a file that could not be parsed.
	Altered, MayAlter, MayAlterUnparsed int
	// AlteredVariable says that one of the commits of Altered changed a variable, and AlteredTypes are the types that they
	// changed.
	AlteredVariable bool
	AlteredTypes    []WrittenType
}

// Writes are those of a coupling between two packages of the project.
func (p *Project) Writes(c Coupling) Writes {
	return p.writes(pair{c.Source, c.Target}, c.References, func(pkg Package) bool { return pkg == c.Target || p.isCountedByCommits(pkg) })
}

// writes looks only at the commits of the packages that count.
func (p *Project) writes(tied pair, references []Reference, counts func(Package) bool) Writes {
	target := tied.target
	found := Writes{Target: target, Variables: variablesWritten(references)}
	names := map[Package][]string{}
	if counts(target) {
		names[target] = found.Variables
	}
	for _, each := range p.typesWritten(tied) {
		if counts(each.Package) {
			found.Types = append(found.Types, each)
			names[each.Package] = append(slices.Clip(names[each.Package]), each.Name)
		}
	}
	type declaration struct {
		Package
		name string
	}
	commits, altered := map[commitOf]effect{}, map[declaration]bool{}
	for pkg, written := range names {
		for at, change := range p.traits[pkg].Used.Changes {
			commit := commitOf{number: change.Commit}
			if change.Commit == 0 {
				commit = commitOf{pkg.ImportPath, at}
			}
			for _, name := range written {
				if slices.Contains(change.Altered, name) {
					altered[declaration{pkg, name}] = true
				}
			}
			commits[commit] = commits[commit].with(change, written, p.doubted(tied, pkg, change, written))
		}
	}
	for _, each := range commits {
		switch {
		case each.altered:
			found.Altered++
		case each.mayAlterUnparsed:
			found.MayAlter++
			found.MayAlterUnparsed++
		case each.mayAlter:
			found.MayAlter++
		}
	}
	found.AlteredVariable = slices.ContainsFunc(found.Variables, func(name string) bool { return altered[declaration{target, name}] })
	found.AlteredTypes = slices.DeleteFunc(slices.Clone(found.Types), func(each WrittenType) bool { return !altered[declaration{each.Package, each.Name}] })
	return found
}

// doubted are those of these names of a package that a commit may have changed. One may rest on a type that was not found and
// that only the writes of another package go through, which says nothing of these.
func (p *Project) doubted(tied pair, pkg Package, change UseChange, names []string) []string {
	unfound := p.traits[pkg].Unfound
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		isDoubtful := slices.Contains(change.Doubtful, name)
		restsElsewhere := !change.Unparsed && !slices.Contains(unfound.Names, name) &&
			slices.Contains(unfound.Resting, name) && !p.isRestingOnTheWay(tied, pkg, name)
		return !isDoubtful || restsElsewhere
	})
}

func (p *Project) isRestingOnTheWay(tied pair, pkg Package, name string) bool {
	return slices.Contains(p.resting[tied], WrittenType{Package: pkg, Name: name})
}

// RestsOnTheWay says whether the writes of the coupling go through a type that was not found, by this declaration of a package.
func (p *Project) RestsOnTheWay(c Coupling, pkg Package, name string) bool {
	return p.isRestingOnTheWay(pair{c.Source, c.Target}, pkg, name)
}

// commitOf tells one commit from another: by its number, which is the same for each package that it changed, or by its place
// among those of the only package that it is known to have changed.
type commitOf struct {
	pkg    string
	number int
}

// effect is what one commit did to what is written.
type effect struct{ altered, mayAlter, mayAlterUnparsed bool }

// with adds what the commit did to these declarations of one package, some of which it may have changed.
func (e effect) with(change UseChange, names, doubted []string) effect {
	isDoubtful := len(doubted) > 0
	return effect{
		altered:          e.altered || change.altersAny(names),
		mayAlter:         e.mayAlter || isDoubtful,
		mayAlterUnparsed: e.mayAlterUnparsed || isDoubtful && change.Unparsed,
	}
}

// isCountedByCommits says whether the commits of a package tell how much its types change.
func (p *Project) isCountedByCommits(pkg Package) bool {
	traits := p.traits[pkg]
	return traits.Used.Read && !traits.Volatility.IsDeclared()
}

// AddWrittenTypes tells the types of the project that a write of a variable of the target goes through, from the one of the
// variable on, and those of what it writes.
func (p *Project) AddWrittenTypes(source, target Package, types ...WrittenType) {
	tied := pair{source, target}
	p.through[tied] = append(p.through[tied], types...)
}

// AddRestingWrite tells that a write of a variable of the target goes through a type that was not found, by this declaration
// of a package: the variable itself, or what has the type.
func (p *Project) AddRestingWrite(source, target, of Package, name string) {
	tied := pair{source, target}
	p.resting[tied] = append(p.resting[tied], WrittenType{Package: of, Name: name})
}

// AddUntoldWrite tells that a write of a variable of the target goes through something that was not found.
func (p *Project) AddUntoldWrite(source, target Package) { p.untold[pair{source, target}] = true }

// AddLackingWrite tells what a write of a variable of the target goes through that was not found: the names that nothing declares or, where
// nothing tells one, the variable. It may be a mistake of the code, so it weighs nothing by itself.
func (p *Project) AddLackingWrite(source, target Package, lacking ...WrittenType) {
	tied := pair{source, target}
	p.lacking[tied] = append(p.lacking[tied], lacking...)
}

// LackingOnTheWay is what was not found of what the writes of the coupling go through, each once, also where it is taken for a mistake.
func (p *Project) LackingOnTheWay(c Coupling) []WrittenType {
	tied, found := pair{c.Source, c.Target}, map[WrittenType]bool{}
	for _, each := range slices.Concat(p.lacking[tied], p.resting[tied]) {
		found[WrittenType{Package: each.Package, Name: each.Name}] = true
	}
	for _, name := range variablesWritten(c.References) {
		if each := (WrittenType{Package: c.Target, Name: name}); p.isUnfound(each) {
			found[each] = true
		}
	}
	for _, each := range p.typesWritten(tied) {
		if p.isUnfound(each) {
			found[WrittenType{Package: each.Package, Name: each.Name}] = true
		}
	}
	return slices.SortedFunc(maps.Keys(found), func(a, b WrittenType) int {
		return cmp.Or(comparePackages(a.Package, b.Package), cmp.Compare(a.Name, b.Name))
	})
}

// WrittenTypes are the types that the writes of a coupling go through and those of what they write, each once, the ones of the
// target first.
func (p *Project) WrittenTypes(c Coupling) []WrittenType {
	return p.typesWritten(pair{c.Source, c.Target})
}

func (p *Project) typesWritten(tied pair) []WrittenType {
	isOfAnother := func(each WrittenType) int {
		if each.Package == tied.target {
			return 0
		}
		return 1
	}
	return slices.Compact(slices.SortedFunc(slices.Values(p.through[tied]), func(a, b WrittenType) int {
		return cmp.Or(cmp.Compare(isOfAnother(a), isOfAnother(b)), comparePackages(a.Package, b.Package), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Gives, b.Gives))
	}))
}
