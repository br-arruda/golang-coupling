package discovery

import (
	"path/filepath"
	"slices"
)

// Submodule is one with nothing of it to read, so that nobody knows here what is in it.
type Submodule struct {
	// Dir is the absolute path of its directory.
	Dir string
	// IsExcluded says that the rule of the caller leaves it out, so that it would not be read either.
	IsExcluded bool
	// IsGone says that it is of a revision, and that the checkout of now has no such submodule.
	IsGone bool
	// IsUsed says that the project is built with what is there, by what was found.
	IsUsed bool
}

// TellSubmodules adds the submodules that were not read, but for those of a module that is not used: nothing would be read
// of them. The rule is the one that Find was given, and none is nil here.
func (d *Discovery) TellSubmodules(all []Submodule, excludes func(file string) bool) {
	if len(all) == 0 {
		return
	}
	if d.above == nil {
		d.above = workspaceAbove(d.Root)
		for _, each := range d.above {
			d.Inputs = append(d.Inputs, filepath.Join(each.directory, goWorkFile))
		}
	}
	places := d.usedPlaces(excludes)
	for _, each := range all {
		if slices.ContainsFunc(d.Unused, func(unused UnusedModule) bool { return isIn(unused.Dir, each.Dir) }) {
			continue
		}
		each.IsUsed = slices.ContainsFunc(places, func(place string) bool { return isIn(each.Dir, place) })
		d.Submodules = append(d.Submodules, each)
	}
}

// SubmodulesNotRead is how many of them have code that the analysis lacks.
func (d *Discovery) SubmodulesNotRead() int {
	count := 0
	for _, each := range d.Submodules {
		if each.IsUsed && !each.IsExcluded {
			count++
		}
	}
	return count
}
