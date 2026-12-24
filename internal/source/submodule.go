package source

import (
	"path/filepath"
	"slices"
	"strings"
)

// Submodule is one with nothing of it to read, so that nobody knows here what is in it.
type Submodule struct {
	// Dir is the absolute path of its directory.
	Dir string
	// IsExcluded says that the rule of the caller leaves it out, so that it would not be read either.
	IsExcluded bool
	// IsGone says that it is of a revision, and that the checkout of now has no such submodule.
	IsGone bool
}

// submodulesOfTheProject is how many of the submodules that were not read have Go code that the project is built with,
// by what was read: a go.mod or a go.work puts a module in one, or a package that was not found, given by its import path,
// would be in one. A version of a module that a go.mod requires is built from what was published of it, wherever its
// repository is checked out, so it says nothing of a submodule (ADR-005).
func (d *Discovery) submodulesOfTheProject(notFound map[string]bool) int {
	if len(d.Submodules) == 0 {
		return 0
	}
	modules := slices.Clone(d.Modules)
	if d.Enclosing.Dir != "" {
		modules = append(modules, d.Enclosing) // of which there may be no package
	}
	var places []string
	for _, each := range modules {
		places = append(places, replacements(each.goMod, each.Dir)...)
	}
	for _, each := range d.workspaces {
		places = append(places, replacements(each.goWork, each.directory)...)
		for _, words := range directives(each.goWork, "use") {
			if len(words) > 0 {
				places = append(places, each.at(words[0]))
			}
		}
	}
	for importPath := range notFound {
		if place, isKnown := placeOfPackage(modules, importPath); isKnown {
			places = append(places, place)
		}
	}
	count := 0
	for _, submodule := range d.Submodules {
		if !submodule.IsExcluded && slices.ContainsFunc(places, func(place string) bool { return isIn(submodule.Dir, place) }) {
			count++
		}
	}
	return count
}

// replacements are the directories that a go.mod or a go.work of this directory puts in the place of a module. One starts with
// "./" or "../", or is absolute: any other is the path of a module.
func replacements(file, directory string) []string {
	var places []string
	for _, words := range directives(file, "replace") {
		to := slices.Index(words, "=>") + 1
		if to == 0 || to == len(words) {
			continue
		}
		if path := words[to]; strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") || filepath.IsAbs(filepath.FromSlash(path)) {
			places = append(places, placeFrom(directory, path))
		}
	}
	return places
}

// placeOfPackage is where a package would be in the nearest of these modules, false when it is of none of them: also when that
// one asks for another module that has it.
func placeOfPackage(modules []Module, importPath string) (string, bool) {
	module, isOfOne := moduleOf(modules, importPath)
	if !isOfOne || len(longest(requirementsOf(module.goMod), importPath).Path) > len(module.Path) {
		return "", false
	}
	return filepath.Join(module.Dir, filepath.FromSlash(strings.TrimPrefix(importPath, module.Path))), true
}

// isIn says whether a path is this directory or below it.
func isIn(directory, path string) bool {
	inside, err := filepath.Rel(directory, path)
	return err == nil && filepath.IsLocal(inside)
}
