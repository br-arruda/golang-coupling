package source

import (
	"cmp"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Unread is code that the project is built with, by what was read, and that was not read. What a file that was left out or a
// submodule explains is told with that, and is not here.
type Unread struct {
	// Directory is the absolute path of the one where it would be.
	Directory string
	// ImportPath is the one of the package, empty for a module.
	ImportPath string
	Why        UnreadReason
}

// UnreadReason is why code was not read.
type UnreadReason int

const (
	// NotFound is a package with no Go file that could declare it, as one that is generated.
	NotFound UnreadReason = iota
	// ModuleNotFound is a directory with no go.mod to read where a go.mod or a go.work says that a module is.
	ModuleNotFound
	// InClosed is what is in a directory that cannot be read, or in the module of a go.mod that cannot.
	InClosed
	// Published is a package that a module of the project does not have here, and that is imported from the version of that module
	// that a go.mod requires: the build takes it from there, as any code from outside.
	Published
)

// asked is an import that no package of the project that was read explains.
type asked struct {
	from       coupling.Package
	importPath string
}

// unreadIn is the code of the project that was asked for and that was not read, by directory.
func (r *reader) unreadIn(found *Discovery) []Unread {
	requirements := found.Requirements()
	var all []Unread
	for each := range r.asked {
		if _, own := requirements.For(each.from, each.importPath); !own {
			continue
		}
		module, _ := found.ModuleOf(each.importPath)
		lacks := Unread{Directory: filepath.Join(module.Dir, filepath.FromSlash(strings.TrimPrefix(each.importPath, module.Path))), ImportPath: each.importPath}
		switch {
		case !isIn(found.Root, lacks.Directory), found.explains(lacks.Directory):
			continue
		case found.isClosed(lacks.Directory):
			lacks.Why = InClosed
		case requirements.arePublished(each.from, module):
			lacks.Why = Published
		}
		all = append(all, lacks)
	}
	for _, place := range found.placesOfModules(r.asked) {
		if _, isThere := found.modules[place]; isThere || !isIn(found.Root, place) || found.isInSubmodule(place) {
			continue
		}
		lacks := Unread{Directory: place, Why: ModuleNotFound}
		if found.isClosed(place) {
			lacks.Why = InClosed
		}
		all = append(all, lacks)
	}
	slices.SortFunc(all, func(a, b Unread) int { return cmp.Or(cmp.Compare(a.Directory, b.Directory), cmp.Compare(a.Why, b.Why)) })
	return slices.Compact(all)
}

// explains says whether the discovery has something of this directory by which there is no package with its path. The test files
// are no reason: they are no part of what another package imports.
func (d *Discovery) explains(directory string) bool {
	return d.isInSubmodule(directory) ||
		slices.ContainsFunc(d.LeftOut, func(each LeftOut) bool {
			return each.Reason != TestFile && filepath.Dir(each.Path) == directory && mayDeclare(each.Path, isImportable)
		}) ||
		slices.ContainsFunc(d.Mixed, func(each Mixed) bool { return each.Dir == directory }) ||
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

// unreadFor is unreadAt for a package that another one imports, and nil when that one is built with a published version of the
// module: the code is then from outside the project, whatever the project has of the module.
func (r *reader) unreadFor(by *unit, importPath string) *unread {
	found := r.unreadAt(importPath)
	if found == nil {
		return nil
	}
	if r.requirements == nil {
		all := r.found.Requirements()
		r.requirements = &all
	}
	required, own := r.requirements.For(by.identity(), importPath)
	if module, _ := r.found.ModuleOf(importPath); own && r.requirements.arePublished(by.identity(), module) || required.Path != "" && !required.Replaced {
		return nil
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
			d.addReplaced(moduleFile{each.goMod, each.Dir})
		}
		for _, each := range d.workspaces {
			d.addReplaced(moduleFile{each.goWork, each.directory})
		}
	}
	return d.replacedBy
}

func (d *Discovery) addReplaced(by moduleFile) {
	for _, each := range by.replacements(nil) {
		d.replacedBy[each.module] = each.directory
	}
}

// describeUnread tells the project the packages of which nothing was read and that a write of a variable goes through.
func (r *reader) describeUnread() {
	for _, each := range r.unread {
		if each != nil && len(each.types) > 0 {
			r.project.DescribeNotRead(each.pkg, coupling.Traits{Directory: each.directory, Unfound: coupling.Unfound{Names: slices.Sorted(maps.Keys(each.types))}})
		}
	}
}

// isImportable says whether another package can import one with this name.
func isImportable(name string) bool { return name != "main" && name != notAPackage }

func (d *Discovery) isInSubmodule(directory string) bool {
	return slices.ContainsFunc(d.Submodules, func(each Submodule) bool { return isIn(each.Dir, directory) })
}

func (d *Discovery) isClosed(directory string) bool {
	return slices.ContainsFunc(d.Closed, func(each string) bool {
		return isIn(strings.TrimSuffix(each, string(filepath.Separator)+goModFile), directory)
	})
}

// placesOfModules are the directories where a go.mod or a go.work of the project puts a module with which it is built: one that a
// go.work uses, and one that takes the place of a module that is required or imported.
func (d *Discovery) placesOfModules(imports map[asked]bool) []string {
	var places []string
	for _, each := range d.namedPlaces() {
		isImported := func(one asked) bool { return strings.HasPrefix(one.importPath+"/", each.module+"/") }
		if each.module == "" || each.isRequired || anyOf(imports, isImported) {
			places = append(places, each.directory)
		}
	}
	return places
}

func anyOf(imports map[asked]bool, is func(asked) bool) bool {
	for each := range imports {
		if is(each) {
			return true
		}
	}
	return false
}

// arePublished says whether the build takes the packages of a module of the project from a published version, for the package that
// imports one: its go.mod requires the module, and neither a replace nor a go.work puts the directory in its place.
func (r Requirements) arePublished(from coupling.Package, module Module) bool {
	required := r.byModule[from.ModulePath][module.Path]
	return required.Path != "" && !required.Replaced && from.ModulePath != module.Path &&
		!slices.ContainsFunc(r.found.namedPlaces(), func(each namedPlace) bool { return each.module == "" && each.directory == module.Dir })
}

// TakeImported adds to the packages those of the unread ones that are in a directory that the search passes over and that Go reads
// when an import names it, as one below testdata. It says whether there was any: the project is then to be read again. The rule is
// the one that Find was given.
func (d *Discovery) TakeImported(unread []Unread, excludes func(file string) bool) bool {
	isMore := false
	for _, each := range unread {
		if each.Why != NotFound || d.isAnyDirectory(each.Directory) || IsNeverImported(d.Root, each.Directory) {
			continue
		}
		module, err := NearestModule(each.Directory)
		entries, failed := os.ReadDir(each.Directory)
		if err != nil || failed != nil || module.importPathOf(each.Directory) != each.ImportPath {
			continue
		}
		taken := d.nearestDirectory(each.Directory)
		taken.path, taken.files = each.Directory, goFilesOf(each.Directory, entries)
		d.directories = append(d.directories, taken)
		d.addPackage(taken, module, excludes)
		isMore = true
	}
	return isMore
}

func (d *Discovery) isAnyDirectory(path string) bool {
	return slices.ContainsFunc(d.directories, func(each directory) bool { return each.path == path })
}

// nearestDirectory is the one of the project that holds this path.
func (d *Discovery) nearestDirectory(path string) directory {
	var nearest directory
	for _, each := range d.directories {
		if isIn(each.path, path) && len(each.path) > len(nearest.path) {
			nearest = each
		}
	}
	return nearest
}

// IsNeverImported says whether nothing below a directory is read there, for a part of the path from it: a link to a directory, by
// which a package would have two places, and the names with which Go lets no import name a package.
func IsNeverImported(root, directory string) bool {
	return isBehind(root, directory, func(name string) bool { return name == "vendor" || strings.HasPrefix(name, ".") })
}

// IsNeverSearched says the same of a module, for which the search is all there is.
func IsNeverSearched(root, directory string) bool {
	return isBehind(root, directory, IsNoPartOfAProject)
}

func isBehind(root, directory string, is func(name string) bool) bool {
	for at := directory; at != root && at != filepath.Dir(at); at = filepath.Dir(at) {
		if is(filepath.Base(at)) {
			return true
		}
		if info, err := os.Lstat(at); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}
