package coupling

import (
	"maps"
	"slices"
)

// TakeForAny tells that nothing says which of some packages with this written path a package imports by it. The model has it coupled with
// each that it may be. They are all one coupling where couplings are counted.
func (p *Project) TakeForAny(source Package, written string) {
	if p.undecided[source] == nil {
		p.undecided[source] = map[string]bool{}
	}
	p.undecided[source][written] = true
}

// CountedAs is what the target of a coupling is counted as: the same for each that one import may be of.
func (p *Project) CountedAs(source, target Package) string {
	if written := WrittenPath(target.ImportPath); p.undecided[source][written] {
		return written
	}
	return target.ImportPath
}

// CountedCouplings are the couplings between packages of the project as they are counted, those that one import may be of together: only one of
// them is there. The first of each is the worst that it may be.
func (p *Project) CountedCouplings() [][]Coupling {
	type ends struct {
		source Package
		target string
	}
	places, counted := map[ends]int{}, [][]Coupling{}
	for _, each := range p.Couplings() {
		if !each.Internal() {
			continue
		}
		at := ends{each.Source, p.CountedAs(each.Source, each.Target)}
		place, isThere := places[at]
		if !isThere {
			place = len(counted)
			places[at], counted = place, append(counted, nil)
		}
		if counted[place] = append(counted[place], each); each.Score() < counted[place][0].Score() {
			last := len(counted[place]) - 1
			counted[place][0], counted[place][last] = counted[place][last], counted[place][0]
		}
	}
	return counted
}

// DependencyCount is the number of the Dependencies, with those that one import may be of as one.
func (p *Project) DependencyCount(pkg Package) int {
	counted := map[string]bool{}
	for each := range p.dependencies[pkg] {
		counted[p.CountedAs(pkg, each)] = true
	}
	return len(counted)
}

// Join adds what another reading of the same packages found: one in which an import that may be of more than one package was taken for
// another of them. What both found is there once.
func (p *Project) Join(other *Project) {
	for tied, references := range other.references {
		p.references[tied] = withMore(p.references[tied], references)
	}
	for tied, types := range other.through {
		p.through[tied] = withMore(p.through[tied], types)
	}
	for tied, types := range other.resting {
		p.resting[tied] = withMore(p.resting[tied], types)
	}
	maps.Copy(p.untold, other.untold)
	maps.Copy(p.mistaken, other.mistaken)
	for _, each := range []struct{ of, more neighbours }{
		{p.dependencies, other.dependencies}, {p.dependents, other.dependents}, {p.testImports, other.testImports},
		{p.generatedImports, other.generatedImports}, {p.generatedImporters, other.generatedImporters},
	} {
		for pkg, all := range each.more {
			for neighbour := range all {
				each.of.add(pkg, neighbour)
			}
		}
	}
	for pkg, traits := range other.traits {
		if own, isKnown := p.traits[pkg]; isKnown {
			traits = own.with(traits)
		}
		p.traits[pkg] = traits
	}
	maps.Copy(p.notRead, other.notRead)
}

// withMore are the first ones with those of the others that they lack, each as many times as the list that has it more often.
func withMore[T comparable](own, others []T) []T {
	left := map[T]int{}
	for _, each := range own {
		left[each]++
	}
	all := slices.Clone(own)
	for _, each := range others {
		if left[each]--; left[each] < 0 {
			all = append(all, each)
		}
	}
	return all
}

// with adds what is not known by either, and has the more basic of the types of each parameter.
func (t Traits) with(other Traits) Traits {
	t.Unfound = Unfound{
		Names:   sortedOnce(t.Unfound.Names, other.Unfound.Names),
		Resting: sortedOnce(t.Unfound.Resting, other.Unfound.Resting),
		Files:   max(t.Unfound.Files, other.Unfound.Files),
	}
	t.Signatures = slices.Clone(t.Signatures)
	for i := range t.Signatures {
		if i < len(other.Signatures) && t.Signatures[i].Name == other.Signatures[i].Name {
			t.Signatures[i].Basic = max(t.Signatures[i].Basic, other.Signatures[i].Basic)
		}
	}
	return t
}

func sortedOnce(one, other []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(one, other))))
}
