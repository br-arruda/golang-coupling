package source

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Declared is the path of the module that its go.mod declares, by which others import its packages. Its Path is another one when a module
// of the project has the same, or a package with the import path of one of its own.
func (m Module) Declared() string { return cmp.Or(m.declared, m.Path) }

// Written is the import path by which a file names the package.
func (p Package) Written() string { return p.Module.holds(p.ImportPath) }

// inMark writes a directory so that nothing in it ends the mark.
var inMark = strings.NewReplacer("%", "%25", "(", "%28", ")", "%29")

// tellApart gives a path of its own to each module that has the path of another one of the project, or a package with the import path of
// one of another. Go knows a package by its import path inside one build, and the project may have more than one. The path is the declared
// one and the directory of the module, as "example.com/a(web)", which is the import path of nothing: each package is then itself for
// all that knows it by its path. When no path is shared, all have those that they declare.
func (d *Discovery) tellApart() {
	directories, packages := map[string][]string{}, slices.Concat(d.Packages, d.TestSupport)
	for _, each := range packages {
		module, written := each.Module, each.Written()
		directories[written] = append(directories[written], module.Dir)
		if at := "module " + module.Declared(); !slices.Contains(directories[at], module.Dir) {
			directories[at] = append(directories[at], module.Dir)
		}
	}
	d.sharing, d.holders = map[string]bool{}, map[string][]Module{}
	for _, with := range directories {
		if len(with) > 1 {
			for _, each := range with {
				d.sharing[each] = true
			}
		}
	}
	d.Enclosing = d.told(d.Enclosing)
	for i := range d.Modules {
		d.Modules[i] = d.told(d.Modules[i])
	}
	modules := map[string]Module{}
	for home, each := range d.modules {
		modules[home] = d.told(each)
	}
	d.modules, d.modulesInOrder = modules, nil
	for _, list := range [][]Package{d.Packages, d.TestSupport} {
		for i := range list {
			written := list[i].Written()
			list[i].Module = d.told(list[i].Module)
			list[i].ImportPath = list[i].Module.holding(written)
			if len(d.sharing) > 0 {
				d.holders[written] = append(d.holders[written], list[i].Module)
			}
		}
	}
}

// told is the module with the path that tells it from the others.
func (d *Discovery) told(module Module) Module {
	declared := module.Declared()
	if module.Dir == "" || !d.sharing[module.Dir] {
		return Module{Path: declared, Dir: module.Dir, goMod: module.goMod, language: module.language, notParsed: module.notParsed}
	}
	inside, err := filepath.Rel(d.Root, module.Dir)
	if err != nil {
		inside = module.Dir
	}
	return Module{Path: declared + "(" + inMark.Replace(filepath.ToSlash(inside)) + ")", Dir: module.Dir, goMod: module.goMod, language: module.language, notParsed: module.notParsed, declared: declared}
}

// holding is what stands for a package of the module, by the import path that files write.
func (m Module) holding(written string) string {
	return m.Path + strings.TrimPrefix(written, m.Declared())
}

// holds is the import path by which files name what this one stands for in the module.
func (m Module) holds(importPath string) string {
	if isOfModule(m.Path, importPath) {
		return m.Declared() + strings.TrimPrefix(importPath, m.Path)
	}
	return importPath
}

// isKnownAs says whether a path is that of the module or, of one that shares it, the one that it declares: this is then the path of
// each that shares it, for what nothing tells of which it is.
func (m Module) isKnownAs(path string) bool { return path == m.Path || path == m.Declared() }

// written is the import path by which files name what this one stands for.
func (d *Discovery) written(importPath string) string {
	if len(d.sharing) > 0 {
		for _, each := range d.modules {
			if isOfModule(each.Path, importPath) && each.declared != "" {
				return each.holds(importPath)
			}
		}
	}
	return importPath
}

// AsNow gives, by their import paths here, those by which files write now the packages that are in the same directory with another path,
// as after their module got another one. One whose path is of another package now stays as it is.
func (d *Discovery) AsNow() map[string]string {
	as := map[string]string{}
	if d.Now == nil {
		return as
	}
	at, isNow := map[string]string{}, map[string]bool{}
	for _, each := range d.Now.Packages {
		at[d.Now.fromRoot(each.Dir)], isNow[each.Written()] = each.Written(), true
	}
	for _, each := range d.Packages {
		if written := at[d.fromRoot(each.Dir)]; written != "" && written != each.Written() && !isNow[each.Written()] {
			as[each.ImportPath] = written
		}
	}
	return as
}

// AbsentAsNow does it for one import path of which there is no package here, as of one that a tool writes and git ignores: a module that is in
// the same directory with another path has it below that one. A path of no such module stays as files write it, and so does one that a
// file of this module may mean of more than one, as nothing tells whether the one that it is of has another path now.
func (d *Discovery) AbsentAsNow(by Module, importPath string) string {
	written := d.written(importPath)
	if d.Now == nil {
		return written
	}
	module, _ := d.ModuleOf(importPath)
	if len(d.sharing) > 0 && written == importPath {
		modules := d.modulesFor(by, written)
		if len(modules) != 1 {
			return written
		}
		module = modules[0]
	}
	at := slices.IndexFunc(d.Now.Modules, func(each Module) bool { return d.Now.fromRoot(each.Dir) == d.fromRoot(module.Dir) })
	if at < 0 || d.Now.Modules[at].Declared() == module.Declared() {
		return written
	}
	if _, isOwn := d.Requirements().For(coupling.Package{}, importPath); !isOwn {
		return written
	}
	return d.Now.Modules[at].Declared() + strings.TrimPrefix(written, module.Declared())
}

// fromRoot is the path of a directory from the analyzed one.
func (d *Discovery) fromRoot(directory string) string {
	inside, err := filepath.Rel(d.Root, directory)
	if err != nil {
		return directory
	}
	return inside
}

// inTexts is the import path that stands for a package in the texts of types and of formulas, which a review compares: the one of now. So
// nothing in these texts, as the order of some parts or what a long one is cut to, comes from a path that only this side has.
func (r *reader) inTexts(importPath string) string {
	if as, isAnother := r.asNow[importPath]; isAnother {
		return as
	}
	if r.byPath[importPath] != nil {
		return r.found.written(importPath)
	}
	return r.found.AbsentAsNow(Module{}, importPath) // what resolve gives says of which module it is, where the one that imports it tells
}

// importedBy is an import path that a file of a module has.
type importedBy struct{ module, written string }

// choice is an import of which nothing tells the module: the path of the one that has the import, and those that it may be of.
type choice struct {
	by    string
	among []Module
}

// resolve is that of the discovery, which is asked once for each import path of a module.
func (r *reader) resolve(by Module, written string) string {
	at := importedBy{by.Dir, written}
	found, isKnown := r.resolved[at]
	if !isKnown {
		var among []Module
		found, among = r.found.resolve(by, written, r.preferred)
		if len(among) > 0 {
			r.undecided[at] = choice{by.Path, among}
		}
		r.resolved[at] = found
	}
	return found
}

// isUndecided says whether nothing tells of which of some modules with one path this import is, at least one of which has the package.
func (r *reader) isUndecided(of asked) bool {
	written := r.found.written(of.importPath)
	for at, each := range r.undecided {
		if at.written == written && each.by == of.from.ModulePath {
			return true
		}
	}
	return false
}

// resolve gives what stands for the package that a file of a module names by an import path, and the modules that it may be of where nothing
// tells which: it is then that of the preferred one, given by its path, or else of the first. Where none of them was read, it is that path
// itself, which then has more than one place.
func (d *Discovery) resolve(by Module, written, preferred string) (importPath string, undecided []Module) {
	if len(d.sharing) == 0 {
		return written, nil
	}
	modules := d.modulesFor(by, written)
	switch {
	case len(modules) == 1:
		return modules[0].holding(written), nil
	case len(modules) > 1 && slices.Contains(d.holders[written], modules[0]):
		return modules[max(0, slices.IndexFunc(modules, func(each Module) bool { return each.Path == preferred }))].holding(written), modules
	default:
		return written, nil
	}
}

// PlacesOf are the directories of the packages that an import path may name in a file of a module, more than one when nothing tells which.
// It gives none when no two packages of the project share their path, which then tells it.
func (d *Discovery) PlacesOf(by Module, written string) []string {
	if len(d.sharing) == 0 {
		return nil
	}
	var places []string
	for _, each := range d.modulesFor(by, written) {
		places = append(places, placeIn(each.Dir, each.Declared(), written))
	}
	return places
}

// ModuleFor is the module of the project that holds what a file of another one names by an import path, false when none does.
func (d *Discovery) ModuleFor(by Module, written string) (Module, bool) {
	if len(d.sharing) == 0 {
		return d.ModuleOf(written)
	}
	for _, each := range d.modulesFor(by, written) {
		return each, true
	}
	return Module{}, false
}

// modulesFor are the modules of the project from which the build of one may take the package that a file writes so, those that have it
// first: another one with the path of these may be the one that is meant, whatever it lacks, as a tool may write the package there and only a
// go.work that is not read may name it. As in Go, one that has the path of the module that imports is no part of its build. There is none
// for what is from outside.
func (d *Discovery) modulesFor(by Module, written string) []Module {
	var modules []Module
	for _, each := range d.holders[written] {
		if each == by {
			return []Module{by}
		}
		if each.Declared() != by.Declared() {
			modules = append(modules, each)
		}
	}
	if len(modules) == 0 {
		modules = d.modulesHolding(written)
		if slices.Contains(modules, by) {
			return []Module{by}
		}
		if len(modules) > 0 && len(longest(requirementsOf(by.goMod), written).Path) > len(modules[0].Declared()) {
			return nil
		}
	}
	for _, each := range d.everyModule() {
		isOne := func(one Module) bool { return one.Declared() == each.Declared() }
		if slices.ContainsFunc(modules, isOne) && !slices.Contains(modules, each) {
			modules = append(modules, each)
		}
	}
	return d.takenBy(by, modules)
}

// modulesHolding are those with the longest path that starts this import path, but for one that asks for another module with it.
func (d *Discovery) modulesHolding(written string) []Module {
	var modules []Module
	for _, each := range d.everyModule() {
		isOfAnother := len(longest(requirementsOf(each.goMod), written).Path) > len(each.Declared())
		if !isOfModule(each.Declared(), written) || isOfAnother || isOfAnotherVersion(each, written) {
			continue
		}
		if len(modules) > 0 && len(each.Declared()) > len(modules[0].Declared()) {
			modules = nil
		}
		if len(modules) == 0 || len(each.Declared()) == len(modules[0].Declared()) {
			modules = append(modules, each)
		}
	}
	return modules
}

// takenBy are those of the modules that the build of another one takes, and all of them when nothing tells: the ones that a go.work uses
// together with it, those that its go.work or its go.mod puts in the place of what it requires, those that it requires, or those that one of
// the two files puts in the place of what it does not require. Go builds nothing of the last ones, and says that the requirement is what is
// lacking of the module that is in that place, so no other is meant.
func (d *Discovery) takenBy(by Module, modules []Module) []Module {
	own := requirementsOf(by.goMod)
	places := d.placesFor(by, own)
	for _, isTaken := range []func(Module) bool{
		func(each Module) bool {
			return slices.ContainsFunc(d.workspaces, func(work workspace) bool { return work.uses(by) && work.uses(each) })
		},
		func(each Module) bool { return places[each.Declared()] == each.Dir },
		func(each Module) bool { return own[each.Declared()].Path != "" },
		func(each Module) bool { return d.isPutFor(by, each) },
	} {
		if taken := slices.DeleteFunc(slices.Clone(modules), func(each Module) bool { return !isTaken(each) }); len(taken) > 0 {
			return taken
		}
	}
	return modules
}

// placesFor are the directories that the go.work files which use a module, or else its go.mod, put in the place of what it requires, by path. One
// is empty for the path of a published module.
func (d *Discovery) placesFor(by Module, required map[string]coupling.Requirement) map[string]string {
	places := map[string]string{}
	for _, each := range d.workspaces {
		if each.uses(by) {
			for path, place := range replacesOf(each.goWork, required) {
				places[path] = placeOfDirectory(each.directory, place)
			}
		}
	}
	for path, place := range replacesOf(by.goMod, required) {
		if _, isPut := places[path]; !isPut {
			places[path] = placeOfDirectory(by.Dir, place)
		}
	}
	return places
}

// publishedFor are the directories of the modules of the project of which the build of another one takes the published version, and not the one
// that is here.
func (d *Discovery) publishedFor(by Module) map[string]bool {
	published, required := map[string]bool{}, requirementsOf(by.goMod)
	places, works := d.placesFor(by, required), slices.Concat(d.workspaces, d.above)
	works = slices.DeleteFunc(works, func(work workspace) bool { return !work.uses(by) })
	for _, each := range d.everyModule() {
		path := each.Declared()
		if required[path].Path != "" && places[path] != each.Dir && !slices.ContainsFunc(works, func(work workspace) bool { return work.uses(each) }) {
			published[each.Dir] = true
		}
	}
	return published
}

// isPutFor says whether the go.work that uses a module or, when none says it, its go.mod, puts this one in the place of what has its path.
func (d *Discovery) isPutFor(by, module Module) bool {
	places := d.replaced()[module.Declared()]
	isSaid := false
	for _, each := range d.workspaces {
		if place, isPut := places[moduleFile{each.goWork, each.directory}]; isPut && each.uses(by) {
			if place == module.Dir {
				return true
			}
			isSaid = true
		}
	}
	return !isSaid && places[moduleFile{by.goMod, by.Dir}] == module.Dir
}

// placeOfDirectory is the directory that a file in another one names, empty for the path of a published module.
func placeOfDirectory(from, place string) string {
	if !isDirectoryPath(place) {
		return ""
	}
	return placeFrom(from, place)
}
