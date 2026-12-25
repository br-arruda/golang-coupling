package source

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
	d.modules = map[string]Module{}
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
				d.modules[home] = homes[home]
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
	modules := d.everyModule()
	for importPath := range d.imports(excludes) {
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
		var required []string
		for _, words := range directives(each.goWork, "use") {
			if len(words) > 0 {
				places = append(places, namedPlace{directory: each.at(words[0])})
				isJoined[each.at(words[0])] = true
				required = append(required, d.modules[each.at(words[0])].goMod)
			}
		}
		places = append(places, moduleFile{each.goWork, each.directory}.replacements(required)...)
	}
	isOfAnother := map[string]bool{}
	for _, each := range d.directories {
		isOfAnother[each.path] = each.isOfAnother
	}
	for _, each := range d.modules {
		// The build of the project does not heed what the go.mod of a module of another replaces, unless a go.work joins them.
		if !isOfAnother[each.Dir] || isJoined[each.Dir] {
			places = append(places, moduleFile{each.goMod, each.Dir}.replacements([]string{each.goMod})...)
		}
	}
	return places
}

// imports are the import paths of the files to read of the project and of its tests.
func (d *Discovery) imports(excludes func(file string) bool) map[string]bool {
	all := map[string]bool{}
	positions := token.NewFileSet()
	for _, directory := range d.directories {
		if _, isInModule := d.modules[directory.home]; !isInModule {
			continue
		}
		for _, name := range directory.files {
			if _, reason := readFile(directory.path, name, excludes); reason != "" && reason != TestFile {
				continue
			}
			tree, err := parser.ParseFile(positions, filepath.Join(directory.path, name), nil, parser.ImportsOnly|parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			for _, each := range tree.Imports {
				if importPath, err := strconv.Unquote(each.Path.Value); err == nil {
					all[importPath] = true
				}
			}
		}
	}
	return all
}

// moduleFile is a go.mod or a go.work, and the directory that it is in.
type moduleFile struct{ text, directory string }

// replacements are the directories that the file puts in the place of a module, for these go.mod.
func (f moduleFile) replacements(requiring []string) []namedPlace {
	var places []namedPlace
	required := sync.OnceValue(func() (all []map[string]coupling.Requirement) { // most of the files replace nothing
		for _, goMod := range requiring {
			all = append(all, requirementsOf(goMod))
		}
		return all
	})
	for _, words := range directives(f.text, "replace") {
		to := slices.Index(words, "=>") + 1
		if to == 0 || to == len(words) {
			continue
		}
		if path := words[to]; isDirectoryPath(path) {
			places = append(places, namedPlace{placeFrom(f.directory, path), words[0], slices.ContainsFunc(required(), func(all map[string]coupling.Requirement) bool {
				one, isRequired := all[words[0]]
				return isRequired && (to == 2 || words[1] == one.Version)
			})})
		}
	}
	return places
}

// placesOfPackage are where a package would be in the nearest of these modules, more than one when some have the same path. One that
// asks for another module that has the package is no such place.
func placesOfPackage(modules []Module, importPath string) []string {
	nearest, _ := moduleOf(modules, importPath)
	var places []string
	for _, each := range modules {
		if nearest.Path != "" && each.Path == nearest.Path && len(longest(requirementsOf(each.goMod), importPath).Path) <= len(each.Path) {
			places = append(places, filepath.Join(each.Dir, filepath.FromSlash(strings.TrimPrefix(importPath, each.Path))))
		}
	}
	return places
}

// isIn says whether a path is this directory or below it.
func isIn(directory, path string) bool {
	inside, err := filepath.Rel(directory, path)
	return err == nil && filepath.IsLocal(inside)
}
