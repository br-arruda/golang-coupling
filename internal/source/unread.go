package source

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// asked is an import that no package of the project that was read explains.
type asked struct {
	from       coupling.Package
	importPath string
}

// unreadIn are the directories where the packages would be that were asked for, that are of the project, and of which nothing
// was found to read: code that is generated, or that is of a submodule in a copy with no repository. They are sorted. What is
// already told as not read is not among them.
func (r *reader) unreadIn(found *Discovery) []string {
	requirements := found.Requirements()
	var directories []string
	for each := range r.asked {
		if _, own := requirements.For(each.from, each.importPath); !own {
			continue
		}
		module, _ := found.ModuleOf(each.importPath)
		directory := filepath.Join(module.Dir, filepath.FromSlash(strings.TrimPrefix(each.importPath, module.Path)))
		if !found.tells(directory) {
			directories = append(directories, directory)
		}
	}
	slices.Sort(directories)
	return slices.Compact(directories)
}

// tells says whether the discovery has why there is no package with the path of this directory. The test files are no
// reason: they are no part of what another package imports.
func (d *Discovery) tells(directory string) bool {
	return !isIn(d.Root, directory) || // it is of the part of a module that is above
		slices.ContainsFunc(d.LeftOut, func(each LeftOut) bool { return each.Reason != TestFile && filepath.Dir(each.Path) == directory }) ||
		slices.ContainsFunc(d.Mixed, func(each Mixed) bool { return each.Dir == directory }) ||
		slices.ContainsFunc(d.Closed, func(each string) bool {
			return isIn(strings.TrimSuffix(each, string(filepath.Separator)+goModFile), directory)
		}) ||
		slices.ContainsFunc(d.Submodules, func(each Submodule) bool { return isIn(each.Dir, directory) }) ||
		slices.ContainsFunc(d.Packages, func(each Package) bool { return each.Dir == directory }) // of a module with another path
}

// unread is a package of the project of which nothing was read.
type unread struct {
	pkg       coupling.Package
	directory string
	// types are the names of those that the writes of variables go through.
	types map[string]bool
}

// unreadAt is the package of the project with this import path when nothing of it was read, nil when it was and when it is of
// no module of the project.
func (r *reader) unreadAt(importPath string) *unread {
	found, isKnown := r.unread[importPath]
	if !isKnown {
		if modulePath, directory, isOfProject := r.found.placeOf(importPath); isOfProject && r.byPath[importPath] == nil {
			found = &unread{coupling.Package{ImportPath: importPath, ModulePath: modulePath}, directory, map[string]bool{}}
		}
		r.unread[importPath] = found
	}
	return found
}

// placeOf is the module of the project that an import path falls in, whether or not a package of that module was read, with
// the directory of the package. A module that is not there is of the project when a go.mod or a go.work puts a directory in its
// place.
func (d *Discovery) placeOf(importPath string) (modulePath, directory string, isOfProject bool) {
	modules := slices.Collect(maps.Values(d.modules))
	if module, holds := moduleOf(modules, importPath); holds && !isOfAnotherVersion(module, importPath) {
		if directory, isOfProject := placeOfPackage(modules, importPath); isOfProject {
			return module.Path, directory, true
		}
	}
	for path, place := range d.replaced() {
		if inside, isBelow := strings.CutPrefix(importPath+"/", path+"/"); isBelow && len(path) > len(modulePath) {
			modulePath, directory, isOfProject = path, filepath.Join(place, filepath.FromSlash(inside)), true
		}
	}
	return modulePath, directory, isOfProject
}

// replaced are the directories that the project has in the place of a module, by the path of the module.
func (d *Discovery) replaced() map[string]string {
	if d.replacedBy == nil {
		d.replacedBy = map[string]string{}
		for _, each := range d.modules {
			maps.Copy(d.replacedBy, replacements(each.goMod, each.Dir))
		}
		for _, each := range d.workspaces {
			maps.Copy(d.replacedBy, replacements(each.goWork, each.directory))
		}
	}
	return d.replacedBy
}

// describeUnread tells the project the packages of which nothing was read and that a write of a variable goes through.
func (r *reader) describeUnread() {
	for _, each := range r.unread {
		if each != nil && len(each.types) > 0 {
			r.project.DescribeNotRead(each.pkg, coupling.Traits{Directory: each.directory, Unfound: coupling.Unfound{Names: slices.Sorted(maps.Keys(each.types))}})
		}
	}
}
