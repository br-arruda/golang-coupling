package discovery

import (
	"maps"
	"path/filepath"
	"slices"
	"sync"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// UnusedModule is a module that is below the analyzed directory in a repository of its own, as a submodule is, and with which
// the project is not built.
type UnusedModule struct {
	// Dir is the absolute path of its directory.
	Dir string
	// HasPackages says that there is a package in it that an analysis would read.
	HasPackages bool
	// Inputs are, as those of a Discovery, the files that would be read of it.
	Inputs []string
}

// takeTheProject shares out these directories, which are in these modules by their home. A module of the repository of the
// analyzed directory is of the project, whoever asks for a published version of it. One of another repository is only when the
// build takes it from here, by a place where it looks for code; a module that is taken may have others to take (ADR-006).
func (d *Discovery) takeTheProject(directories []directory, homes map[string]Module, excludes func(file string) bool) {
	d.modules, d.modulesInOrder = map[string]Module{}, nil
	undecided := map[string]bool{}
	for _, each := range directories {
		if _, isModule := homes[each.home]; isModule && each.home == each.path && each.isOfAnother {
			undecided[each.home] = true
		}
	}
	for home, module := range homes {
		if !undecided[home] {
			d.modules[home] = module
		}
	}
	if len(undecided) > 0 {
		d.above = workspaceAbove(d.Root)
	}
	for isDone := false; !isDone; {
		d.directories = slices.DeleteFunc(slices.Clone(directories), func(each directory) bool { return undecided[each.home] })
		d.workspaces = workspacesOf(d.directories)
		if len(undecided) == 0 {
			return
		}
		isDone = true
		for _, place := range d.usedPlaces(excludes) {
			if home := homeOf(homes, place); undecided[home] {
				delete(undecided, home)
				d.modules[home], d.modulesInOrder = homes[home], nil
				isDone = false
			}
		}
	}
	for _, each := range directories {
		if undecided[each.path] {
			d.leaveUnused(each.path, directories, homes, excludes)
		}
	}
}

// leaveUnused tells a module of these with which the project is not built.
func (d *Discovery) leaveUnused(home string, directories []directory, homes map[string]Module, excludes func(file string) bool) {
	unused := &Discovery{Root: d.Root, modules: homes}
	unused.directories = slices.DeleteFunc(slices.Clone(directories), func(each directory) bool { return each.home != home })
	unused.addAll(excludes)
	d.Unused = append(d.Unused, UnusedModule{Dir: home, HasPackages: len(unused.Packages) > 0, Inputs: unused.Inputs})
	d.Closed = slices.DeleteFunc(d.Closed, func(closed string) bool { return isIn(home, closed) })
}

// Repositories are the directories of the repositories below the analyzed directory that hold a directory of the project, as a
// submodule and a clone inside a clone do. They are in the order of the walk.
func (d *Discovery) Repositories() []string {
	var all []string
	for _, each := range d.directories {
		if each.repository != "" && !slices.Contains(all, each.repository) {
			all = append(all, each.repository)
		}
	}
	return all
}

// IsUnused says whether a path would be in one of the modules with which the project is not built.
func (d *Discovery) IsUnused(path string) bool {
	nearest, isUnused := homeOf(d.modules, path), false
	for _, each := range d.Unused {
		if isIn(each.Dir, path) && len(each.Dir) > len(nearest) {
			nearest, isUnused = each.Dir, true
		}
	}
	return isUnused
}

// IsAllUnused says whether a directory is in one of those modules and has no other one in it that is of the project.
func (d *Discovery) IsAllUnused(place string) bool {
	return d.IsUnused(filepath.Join(place, "any.go")) &&
		!slices.ContainsFunc(d.directories, func(each directory) bool { return isIn(place, each.path) })
}

// homeOf is the home of the nearest module at or above a place, empty when that one is above the analyzed directory.
func homeOf(homes map[string]Module, place string) string {
	nearest := ""
	for home := range homes {
		if home != "" && isIn(home, place) && len(home) > len(nearest) {
			nearest = home
		}
	}
	return nearest
}

// usedPlaces are where the build of the project looks for code by its name: the directories that a go.mod or a go.work puts in
// the place of a module, those that a go.work uses, and those that the packages would have, by their import paths, in the
// modules of the project. A version of a module that a go.mod requires is built from what was published of it, wherever its
// repository is checked out, so it gives no place.
func (d *Discovery) usedPlaces(excludes func(file string) bool) []string {
	var places []string
	for _, each := range d.namedPlaces() {
		places = append(places, each.directory)
	}
	return append(places, d.placesImportedBy(excludes, func(directory) bool { return true })...)
}

// placesImportedBy are the directories that the packages imported by the files of some directories would have in the modules of the project.
func (d *Discovery) placesImportedBy(excludes func(file string) bool, isAsked func(directory) bool) []string {
	var places []string
	modules := d.everyModule()
	for importPath := range d.imports(excludes, isAsked) {
		places = append(places, placesOfPackage(modules, importPath)...)
	}
	return places
}

// namedPlace is a directory that a go.mod or a go.work of the project names for a module.
type namedPlace struct {
	directory string
	// module is the path of the one that the directory takes the place of, empty for a directory that a go.work uses.
	module string
	// isRequired says that a go.mod for which it does so requires that module.
	isRequired bool
}

// namedPlaces are those that the build of the project heeds.
func (d *Discovery) namedPlaces() []namedPlace {
	var places []namedPlace
	isJoined := map[string]bool{} // the modules that a go.work uses
	for _, each := range slices.Concat(d.above, d.workspaces) {
		if each.isOfAnother {
			continue
		}
		for _, directory := range each.used() {
			places = append(places, namedPlace{directory: directory})
			isJoined[directory] = true
		}
		places = append(places, moduleFile{each.goWork, each.directory}.replacements(d.requiredBy(each))...)
	}
	isOfAnother := map[string]bool{}
	for _, each := range d.directories {
		isOfAnother[each.path] = each.isOfAnother
	}
	for _, each := range d.modules {
		// The build of the project does not heed what the go.mod of a module of another replaces, unless a go.work joins them.
		if !isOfAnother[each.Dir] || isJoined[each.Dir] {
			places = append(places, d.replacementsOf(each)...)
		}
	}
	return places
}

// imports are the import paths of the files to read of the project and of its tests, in the directories that are asked for.
func (d *Discovery) imports(excludes func(file string) bool, isAsked func(directory) bool) map[string]bool {
	all := map[string]bool{}
	for _, directory := range d.directories {
		if _, isInModule := d.modules[directory.home]; !isInModule || !isAsked(directory) {
			continue
		}
		for _, name := range directory.files {
			if _, reason := readFile(directory.path, name, excludes); reason != "" && reason != TestFile {
				continue
			}
			paths, err := pathsIn(filepath.Join(directory.path, name))
			if err != nil {
				continue
			}
			for _, each := range paths {
				all[each] = true
			}
		}
	}
	return all
}

// moduleFile is a go.mod or a go.work, and the directory that it is in.
type moduleFile struct{ text, directory string }

// requiredBy are the go.mod of the modules that a go.work uses.
func (d *Discovery) requiredBy(work workspace) []string {
	var required []string
	for _, directory := range work.used() {
		required = append(required, d.modules[directory].goMod)
	}
	return required
}

// replacements are the directories that the file puts in the place of a module, for these go.mod: none that is for another version than
// each of them requires.
func (f moduleFile) replacements(requiring []string) []namedPlace {
	var places []namedPlace
	type asking struct {
		required map[string]coupling.Requirement
		places   map[string]string
	}
	every := sync.OnceValue(func() (all []asking) { // most of the files replace nothing
		for _, goMod := range requiring {
			required := requirementsOf(goMod)
			all = append(all, asking{required, replacesOf(f.text, required)})
		}
		return all
	})
	for _, words := range directives(f.text, "replace") {
		to := slices.Index(words, "=>") + 1
		if to == 0 || to == len(words) {
			continue
		}
		path := words[to]
		if !isDirectoryPath(path) {
			continue
		}
		isAsked, isUsed := false, false
		for _, each := range every() {
			_, isRequired := each.required[words[0]]
			isAsked = isAsked || isRequired
			isUsed = isUsed || isRequired && each.places[words[0]] == path
		}
		if isUsed || !isAsked {
			places = append(places, namedPlace{placeFrom(f.directory, path), words[0], isUsed})
		}
	}
	return places
}

// replacementsOf are those of the go.mod of a module that its build takes: none of what a go.work that uses the module replaces, nor of
// what the go.mod takes from a published version.
func (d *Discovery) replacementsOf(module Module) []namedPlace {
	places := moduleFile{module.goMod, module.Dir}.replacements([]string{module.goMod})
	if len(places) == 0 {
		return nil
	}
	required := requirementsOf(module.goMod)
	taken := replacesOf(module.goMod, required)
	maps.DeleteFunc(taken, func(_, place string) bool { return isDirectoryPath(place) })
	for _, each := range d.workspaces {
		if each.uses(module) {
			maps.Copy(taken, replacesOf(each.goWork, required))
		}
	}
	return slices.DeleteFunc(places, func(each namedPlace) bool { return taken[each.module] != "" })
}

// placesOfPackage are where a package would be in the nearest of these modules, more than one when some have the same path. One that
// asks for another module that has the package is no such place.
func placesOfPackage(modules []Module, importPath string) []string {
	nearest, _ := moduleOf(modules, importPath)
	of, written := nearest.Path, nearest.holds(importPath)
	if written == importPath {
		of = nearest.Declared()
	}
	var places []string
	for _, each := range modules {
		if nearest.Path != "" && each.isKnownAs(of) && len(longest(requirementsOf(each.goMod), written).Path) <= len(each.Declared()) {
			places = append(places, placeIn(each.Dir, each.Declared(), written))
		}
	}
	return places
}

// isIn says whether a path is this directory or below it.
func isIn(directory, path string) bool {
	inside, err := filepath.Rel(directory, path)
	return err == nil && filepath.IsLocal(inside)
}
