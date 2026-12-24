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
