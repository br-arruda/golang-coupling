package coupling

import (
	"maps"
	"slices"
)

// Choice is a module that imports from another one, where nothing tells which of some with one path that is: what tells it tells it for all
// that the module imports from there. Both are known by their paths, as the packages have them.
type Choice struct {
	By    string
	Among []string
}

// TakeForAny tells that nothing decides this choice, by which the module imports a package by this written path. The model has the
// module coupled with each that it may be. They are all one coupling where couplings are counted.
func (p *Project) TakeForAny(choice Choice, written string) {
	choice.Among = sortedOnce(choice.Among, nil)
	at := slices.IndexFunc(p.choices, func(each Choice) bool { return each.By == choice.By && slices.Equal(each.Among, choice.Among) })
	if at < 0 {
		at, p.choices = len(p.choices), append(p.choices, choice)
	}
	if p.undecided[choice.By] == nil {
		p.undecided[choice.By] = map[string]int{}
	}
	p.undecided[choice.By][written] = at
}

// Choices are those that nothing decides.
func (p *Project) Choices() []Choice { return p.choices }

// ChoiceOf is the place among the Choices of the one that this coupling rests on, false when it rests on none: that of the import of the
// target or, for what the source reaches through another package, that of any package of the same module.
func (p *Project) ChoiceOf(source, target Package) (int, bool) {
	if at, isImported := p.undecided[source.ModulePath][WrittenPath(target.ImportPath)]; isImported {
		return at, true
	}
	at := slices.IndexFunc(p.choices, func(each Choice) bool {
		return each.By == source.ModulePath && slices.Contains(each.Among, target.ModulePath)
	})
	return at, at >= 0
}

// countedAs is what the target of a coupling is counted as: the same for each that one import may be of.
func (p *Project) countedAs(source, target Package) string {
	if _, isUndecided := p.ChoiceOf(source, target); isUndecided {
		return WrittenPath(target.ImportPath)
	}
	return target.ImportPath
}

// ends are the source of a coupling and what its target is counted as.
type ends struct {
	source Package
	target string
}

// CountedCouplings are the couplings between packages of the project as they are counted, those that one import may be of together: only one of
// them is there. The first of each is the worst that it may be.
func (p *Project) CountedCouplings() [][]Coupling {
	places, counted := map[ends]int{}, [][]Coupling{}
	for _, each := range p.Couplings() {
		if !each.Internal() {
			continue
		}
		at := ends{each.Source, p.countedAs(each.Source, each.Target)}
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

// CountedOutside are the couplings to packages outside the project as they are counted: one that may be of a package of the project, which
// another module with the path has, is counted with that one.
func (p *Project) CountedOutside() []Coupling {
	isCounted, outside := map[ends]bool{}, []Coupling{}
	all := p.Couplings()
	for _, each := range all {
		if each.Internal() {
			isCounted[ends{each.Source, p.countedAs(each.Source, each.Target)}] = true
		}
	}
	for _, each := range all {
		if at := (ends{each.Source, p.countedAs(each.Source, each.Target)}); !each.Internal() && !isCounted[at] {
			isCounted[at] = true
			outside = append(outside, each)
		}
	}
	return outside
}

// DependencyCount is the number of the Dependencies. Of those that an undecided import may give, it has as many as the module that gives
// the most.
func (p *Project) DependencyCount(pkg Package) int {
	decided, given := 0, map[int]map[string]int{}
	for each := range p.dependencies[pkg] {
		at, isUndecided := p.ChoiceOf(pkg, each)
		if !isUndecided {
			decided++
			continue
		}
		if given[at] == nil {
			given[at] = map[string]int{}
		}
		given[at][each.ModulePath]++
	}
	for _, each := range given {
		decided += slices.Max(slices.Collect(maps.Values(each)))
	}
	return decided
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
	for tied, lacking := range other.lacking {
		p.lacking[tied] = withMore(p.lacking[tied], lacking)
	}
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
