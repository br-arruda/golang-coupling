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
		modules[earlier.DisplayName(pkg)] = pkg.ModulePath
	}
	packages := map[ModuleChange]int{}
	for _, pkg := range p.packages {
		if was, isThere := modules[p.DisplayName(pkg)]; isThere && was != pkg.ModulePath {
			packages[ModuleChange{Was: was, Now: pkg.ModulePath}]++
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

// PackageMoves are those from an earlier form of the project, of the packages with the same import path in both, as when a
// module goes to another directory, by the directories of now.
func (p *Project) PackageMoves(earlier *Project) []PackageMove {
	before := earlier.DisplayNames()
	var moves []PackageMove
	for path, now := range p.DisplayNames() {
		if was, isThere := before[path]; isThere && was != now {
			moves = append(moves, PackageMove{Was: was, Now: now})
		}
	}
	slices.SortFunc(moves, func(a, b PackageMove) int { return cmp.Compare(a.Now, b.Now) })
	return moves
}
