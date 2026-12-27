package discovery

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
	// MayBeOfAnother is a package that a module does not have here and that another one with its path has, where nothing tells of which of
	// the two the import is.
	MayBeOfAnother
	// BehindGoMod is a package that is there, and that a go.mod in its directory, or between it and the one of its module, takes out of that
	// module: Go finds nothing by its import path.
	BehindGoMod
)

// Import is an import of a package of the project, by what stands for what it names.
type Import struct {
	From coupling.Package
	Path string
}

// Unexplained is the code of the project that these imports ask for and that was not found, by directory. The function says of which of them
// nothing tells the module, among some with one path.
func (d *Discovery) Unexplained(imports map[Import]bool, isUndecided func(Import) bool) []Unread {
	requirements := d.Requirements()
	used, unused := d.NotParsed(nil)
	notParsed := slices.Concat(used, unused)
	var all []Unread
	for each := range imports {
		modulePath, isOfProject := d.ModuleWith(each.Path)
		if required, own := requirements.For(each.From, each.Path); !isOfProject || !own && len(required.Path) > len(d.Written(modulePath)) {
			continue
		}
		for _, module := range d.everyModuleAt(d.directoriesOf(modulePath, map[string]bool{each.From.ModulePath: true})) {
			lacks := Unread{Directory: placeIn(module.Dir, modulePath, each.Path), ImportPath: each.Path}
			isBehind := d.isBehindGoMod(lacks.Directory, module)
			if !isIn(d.Root, lacks.Directory) || !isBehind && d.explains(lacks.Directory) {
				continue
			}
			switch {
			case d.isClosed(lacks.Directory):
				lacks.Why = InClosed
			case isUndecided(each): // before what a go.mod requires: a version is of a path, and says nothing of which module with it is meant
				lacks.Why = MayBeOfAnother
			case requirements.arePublished(each.From, module):
				lacks.Why = Published
			case isBehind:
				lacks.Why = BehindGoMod
			}
			if isBehind && (lacks.Why != BehindGoMod || isBelowOneOf(notParsed, lacks.Directory, module)) {
				continue // it is not what the build takes, or the go.mod is told
			}
			all = append(all, lacks)
		}
	}
	for _, place := range d.placesOfModules(imports) {
		if _, isThere := d.modules[place]; isThere || !isIn(d.Root, place) || d.isInSubmodule(place) || slices.Contains(notParsed, filepath.Join(place, goModFile)) {
			continue
		}
		lacks := Unread{Directory: place, Why: ModuleNotFound}
		if d.isClosed(place) {
			lacks.Why = InClosed
		}
		all = append(all, lacks)
	}
	slices.SortFunc(all, Unread.Compare)
	return slices.Compact(all)
}

// Compare puts them in order, by directory.
func (u Unread) Compare(other Unread) int {
	return cmp.Or(cmp.Compare(u.Directory, other.Directory), cmp.Compare(u.Why, other.Why), cmp.Compare(u.ImportPath, other.ImportPath))
}

// isBehindGoMod says whether a directory has a package that a go.mod takes out of this module, which holds the directory.
func (d *Discovery) isBehindGoMod(directory string, module Module) bool {
	return slices.ContainsFunc(d.LeftOut, func(each LeftOut) bool {
		return each.Reason == OutsideModules && filepath.Dir(each.Path) == directory && mayDeclare(each.Path, isImportable)
	}) || slices.ContainsFunc(d.Packages, func(each Package) bool { return each.Dir == directory && each.Module.Dir != module.Dir })
}

// isBelowOneOf says whether one of these go.mod files is between a directory and the one of its module.
func isBelowOneOf(goMods []string, directory string, module Module) bool {
	return slices.ContainsFunc(goMods, func(file string) bool {
		at := filepath.Dir(file)
		return filepath.Base(file) == goModFile && at != module.Dir && isIn(module.Dir, at) && isIn(at, directory)
	})
}

// explains says whether the discovery has something of this directory by which there is no package with its path. The test files
// are no reason: they are no part of what another package imports.
func (d *Discovery) explains(directory string) bool {
	return d.isInSubmodule(directory) ||
		slices.ContainsFunc(d.LeftOut, func(each LeftOut) bool {
			return each.Reason != OutsideModules && filepath.Dir(each.Path) == directory && mayDeclare(each.Path, isImportable)
		}) ||
		slices.ContainsFunc(d.Mixed, func(each Mixed) bool { return each.Dir == directory }) ||
		slices.ContainsFunc(d.Packages, func(each Package) bool { return each.Dir == directory }) // of a module with another path
}

// ModuleWith is the path of the module of the project that an import path falls in, whether or not a package of that module was
// read. A module that is not there is of the project when a go.mod or a go.work puts a directory in its place.
func (d *Discovery) ModuleWith(importPath string) (modulePath string, isOfProject bool) {
	modules, written := d.everyModule(), d.Written(importPath)
	if module, holds := moduleOf(modules, importPath); holds && !isOfAnotherVersion(module, written) && len(placesOfPackage(modules, importPath)) > 0 {
		if written == importPath {
			return module.Declared(), true
		}
		return module.Path, true
	}
	for path := range d.replaced() {
		if isOfModule(path, written) && len(path) > len(modulePath) {
			modulePath, isOfProject = path, true
		}
	}
	return modulePath, isOfProject
}

func isOfModule(modulePath, importPath string) bool {
	return strings.HasPrefix(importPath+"/", modulePath+"/")
}

// everyModule has them by directory, also those with no package.
func (d *Discovery) everyModule() []Module {
	if d.modulesInOrder == nil {
		d.modulesInOrder = slices.SortedFunc(maps.Values(d.modules), func(a, b Module) int { return cmp.Compare(a.Dir, b.Dir) })
	}
	return d.modulesInOrder
}

// everyModuleAt are those of these directories. One that is not there has a place all the same, and is told as what is missing.
func (d *Discovery) everyModuleAt(directories []string) []Module {
	return slices.DeleteFunc(slices.Clone(d.everyModule()), func(each Module) bool { return !slices.Contains(directories, each.Dir) })
}

// placeIn is the directory of a package in that of its module.
func placeIn(directory, modulePath, importPath string) string {
	return filepath.Join(directory, filepath.FromSlash(strings.TrimPrefix(importPath, modulePath)))
}

// replaced are the directories that the project has in the place of a module, by the path of the module and by the go.mod or the
// go.work that puts each there.
func (d *Discovery) replaced() map[string]map[moduleFile]string {
	if d.replacedBy == nil {
		d.replacedBy = map[string]map[moduleFile]string{}
		for _, each := range d.modules {
			d.addReplaced(moduleFile{each.goMod, each.Dir}, d.replacementsOf(each))
		}
		for _, each := range d.workspaces {
			by := moduleFile{each.goWork, each.directory}
			d.addReplaced(by, by.replacements(d.requiredBy(each)))
		}
	}
	return d.replacedBy
}

// addReplaced adds the places of a file.
func (d *Discovery) addReplaced(by moduleFile, places []namedPlace) {
	for _, each := range places {
		if d.replacedBy[each.module] == nil {
			d.replacedBy[each.module] = map[moduleFile]string{}
		}
		d.replacedBy[each.module][by] = each.directory
	}
}

// MayBeAt are the directories where a package of the project may be, for those that import it from these modules, given by their paths.
func (d *Discovery) MayBeAt(pkg coupling.Package, importing map[string]bool) []string {
	var places []string
	for _, directory := range d.directoriesOf(pkg.ModulePath, importing) {
		places = append(places, placeIn(directory, pkg.ModulePath, pkg.ImportPath))
	}
	return places
}

// directoriesOf are where a module of the project is for the packages that import it from these modules: more than one when nothing
// says which. As in Go, the go.work that uses the module of a package decides before the go.mod of it does. Where neither says it,
// the module is where it was found or, when it was not, where another puts it.
func (d *Discovery) directoriesOf(modulePath string, importing map[string]bool) []string {
	replaced := d.replaced()[d.Written(modulePath)]
	var own, found []string
	for _, module := range d.everyModule() {
		if module.isKnownAs(modulePath) {
			found = append(found, module.Dir)
		}
		if !importing[module.Path] {
			continue
		}
		byWork := false
		for _, each := range d.workspaces {
			if directory, isPut := replaced[moduleFile{each.goWork, each.directory}]; isPut && each.uses(module) {
				own, byWork = append(own, directory), true
			}
		}
		if directory, isPut := replaced[moduleFile{module.goMod, module.Dir}]; isPut && !byWork {
			own = append(own, directory)
		}
	}
	for _, all := range [][]string{own, found, slices.Collect(maps.Values(replaced))} {
		if len(all) > 0 {
			return slices.Compact(slices.Sorted(slices.Values(all)))
		}
	}
	return nil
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
func (d *Discovery) placesOfModules(imports map[Import]bool) []string {
	var places []string
	for _, each := range d.namedPlaces() {
		isImported := func(one Import) bool { return isOfModule(each.module, one.Path) }
		if each.module == "" || each.isRequired || anyOf(imports, isImported) {
			places = append(places, each.directory)
		}
	}
	return places
}

func anyOf(imports map[Import]bool, is func(Import) bool) bool {
	for each := range imports {
		if is(each) {
			return true
		}
	}
	return false
}

// IsFromOutside says whether a package is built with a published version of a module of the project, by the path that ModuleWith gives, for
// what it names by this import path. It is so where Unexplained tells that as published, and not where one of the places of the module is what
// the build takes, or where the project puts a module that is not there.
func (r Requirements) IsFromOutside(by coupling.Package, modulePath, importPath string) bool {
	required, own := r.For(by, importPath)
	if !own && len(required.Path) > len(r.found.Written(modulePath)) {
		return !r.areInDirectory(by, required)
	}
	modules := r.found.everyModuleAt(r.found.directoriesOf(modulePath, map[string]bool{by.ModulePath: true}))
	isHere := func(module Module) bool { return !r.arePublished(by, module) }
	return len(modules) > 0 && !slices.ContainsFunc(modules, isHere)
}

// areInDirectory says whether the build takes from a directory what a package imports of a module that For told: by the go.mod of its
// module or, when that one says nothing of it, by those of the others.
func (r Requirements) areInDirectory(from coupling.Package, required coupling.Requirement) bool {
	if _, isOwn := r.byModule[from.ModulePath][required.Path]; isOwn {
		return r.inDirectory[from.ModulePath][required.Path]
	}
	return slices.ContainsFunc(slices.Collect(maps.Values(r.inDirectory)), func(each map[string]bool) bool { return each[required.Path] })
}

// arePublished says whether the build takes the packages of a module of the project from a published version, for the package that
// imports one: its go.mod requires the module, and no replace nor go.work of the project puts the module in its directory. A replace by a
// published module, or for a version that is not required, puts it in none. One that another module of the project puts there is of the
// project.
func (r Requirements) arePublished(from coupling.Package, module Module) bool {
	required := r.byModule[from.ModulePath][module.Declared()]
	return required.Path != "" && !r.inDirectory[from.ModulePath][module.Declared()] && from.ModulePath != module.Path &&
		!slices.Contains(slices.Collect(maps.Values(r.found.replaced()[module.Declared()])), module.Dir) &&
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
		if err != nil || failed != nil || module.importPathOf(each.Directory) != d.Written(each.ImportPath) {
			continue
		}
		taken := d.nearestDirectory(each.Directory)
		taken.path, taken.files = each.Directory, goFilesOf(each.Directory, entries)
		d.directories = append(d.directories, taken)
		d.addPackage(taken, module, excludes)
		isMore = true
	}
	if isMore {
		d.tellApart()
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
