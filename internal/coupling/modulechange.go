package coupling

import (
	"cmp"
	"slices"
)

// ModuleChange is the path of a module that some packages of a project have in place of the one that they had before.
type ModuleChange struct {
	Was, Now string
	// Packages is how many they are, 1 or more.
	Packages int
}

// ModuleChanges are those from an earlier form of the project, of the packages that are in the same directories in both, by
// the paths of now.
func (p *Project) ModuleChanges(earlier *Project) []ModuleChange {
	modules := map[string]string{}
	for _, pkg := range earlier.packages {
		modules[earlier.DisplayName(pkg)] = WrittenPath(pkg.ModulePath)
	}
	packages := map[ModuleChange]int{}
	for _, pkg := range p.packages {
		if was, isThere := modules[p.DisplayName(pkg)]; isThere && was != WrittenPath(pkg.ModulePath) {
			packages[ModuleChange{Was: was, Now: WrittenPath(pkg.ModulePath)}]++
		}
	}
	var changes []ModuleChange
	for change, count := range packages {
		change.Packages = count
		changes = append(changes, change)
	}
	slices.SortFunc(changes, func(a, b ModuleChange) int { return cmp.Or(cmp.Compare(a.Now, b.Now), cmp.Compare(a.Was, b.Was)) })
	return changes
}

// PackageMove is a directory where a package is, as its DisplayName, in place of the one where it was before.
type PackageMove struct{ Was, Now string }

// InferredMove is a package that was in another directory by what it declares: nothing says so.
type InferredMove struct {
	PackageMove
	Resemblance
}

// InferredMoves are the packages of a project that are elsewhere than in an earlier form of it.
type InferredMoves struct {
	// Packages are those of now that came from another directory, each once.
	Packages []InferredMove
	// Joined are the packages that are no more and that are in one of now that has more than them: it was there already, or it is the one that
	// another package became.
	Joined []InferredMove
}

// Pairs are the packages of now that came from another directory, as nothing but moves.
func (m InferredMoves) Pairs() []PackageMove {
	var pairs []PackageMove
	for _, each := range m.Packages {
		pairs = append(pairs, each.PackageMove)
	}
	return pairs
}

// Resemblance is what two packages declare alike, but for what a tool wrote.
type Resemblance struct {
	// Had and Has are how many declarations each of the two has.
	Had, Has int
	// Both are those with the same kind and name in the two, and Same those of them that have the same text too, comments and layout aside.
	Both, Same int
}

// PackageMoves are those from an earlier form of the project, of the packages with the same import path in both, as when a
// module goes to another directory, by the directories of now.
func (p *Project) PackageMoves(earlier *Project) []PackageMove {
	places, was := p.DisplayNames(), earlier.DisplayNames()
	before := placesByPath(was, places)
	var moves []PackageMove
	for path, now := range placesByPath(places, was) {
		if len(before[path]) != len(now) {
			continue // nobody knows which of them is which
		}
		for i, place := range now {
			if place != before[path][i] {
				moves = append(moves, PackageMove{Was: before[path][i], Now: place})
			}
		}
	}
	slices.SortFunc(moves, func(a, b PackageMove) int { return cmp.Compare(a.Now, b.Now) })
	return moves
}

// placesByPath are the directories of the packages of one form of a project by what each is looked for in another one, in order: some
// that share their path may have gone to other directories together.
func placesByPath(places, others map[string]string) map[string][]string {
	byPath := map[string][]string{}
	for importPath, path := range PathsBeside(places, others) {
		byPath[path] = append(byPath[path], places[importPath])
	}
	for _, each := range byPath {
		slices.Sort(each)
	}
	return byPath
}
