package coupling

import "slices"

// Reach is what a change of a package may reach: the packages of the project that depend on it, directly or through others.
type Reach struct {
	// Paths has, for each package that is reached, the first of the shortest paths to it. Each starts at the package that
	// changes and ends at the one reached, and those with fewer steps come first.
	Paths [][]Package
	// Cut says that the search stopped before it found every package, so that there are more than these.
	Cut bool
}

// Reach follows the dependents of a package that changes, step by step, up to this number of steps; with 0, up to the end.
func (p *Project) Reach(changed Package, maxSteps int) Reach {
	var reach Reach
	seen := map[Package]bool{changed: true}
	last := [][]Package{{changed}}
	for step := 1; len(last) > 0; step++ {
		last = p.oneStepFrom(last, seen)
		if maxSteps > 0 && step > maxSteps {
			reach.Cut = len(last) > 0
			break
		}
		reach.Paths = append(reach.Paths, last...)
	}
	return reach
}

// oneStepFrom takes each path to the dependents of its end that were not seen yet.
func (p *Project) oneStepFrom(paths [][]Package, seen map[Package]bool) [][]Package {
	var next [][]Package
	for _, path := range paths {
		for _, dependent := range p.Dependents(path[len(path)-1]) {
			if !seen[dependent] {
				seen[dependent] = true
				next = append(next, append(slices.Clone(path), dependent))
			}
		}
	}
	return next
}

// At lists by import path the packages at this number of steps from the one that changes: at 1 are its direct dependents.
func (r Reach) At(steps int) []Package {
	var found []Package
	for _, path := range r.Paths {
		if len(path) == steps+1 {
			found = append(found, path[steps])
		}
	}
	slices.SortFunc(found, comparePackages)
	return found
}
