package source

import (
	"maps"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// unread is a package of the project of which nothing was read.
type unread struct {
	pkg coupling.Package
	// types are the names of those that the writes of variables go through, and written the packages of these variables.
	types   map[string]bool
	written map[coupling.Package]bool
}

// unreadAt is the package of the project with this import path when nothing of it was read, nil when it was and when it is of
// no module of the project.
func (r *reader) unreadAt(importPath string) *unread {
	found, isKnown := r.unread[importPath]
	if !isKnown {
		if modulePath, isOfProject := r.found.ModuleWith(importPath); isOfProject && r.byPath[importPath] == nil {
			found = &unread{coupling.Package{ImportPath: importPath, ModulePath: modulePath}, map[string]bool{}, map[coupling.Package]bool{}}
		}
		r.unread[importPath] = found
	}
	return found
}

// unreadFor is unreadAt for a package that another one imports, and nil when that one is built with a published version of the
// module: the code is then from outside the project, whatever the project has of the module.
func (r *reader) unreadFor(by *unit, importPath string) *unread {
	found := r.unreadAt(importPath)
	if found == nil || r.required().IsFromOutside(by.Identity(), found.pkg.ModulePath, importPath) {
		return nil
	}
	return found
}

// required is what the go.mod files of the project ask for, read once.
func (r *reader) required() *discovery.Requirements {
	if r.requirements == nil {
		all := r.found.Requirements()
		r.requirements = &all
	}
	return r.requirements
}

// describeUnread tells the project the packages of which nothing was read and that a write of a variable goes through.
func (r *reader) describeUnread() {
	for _, each := range r.unread {
		if each != nil && len(each.types) > 0 {
			traits := coupling.Traits{Unfound: coupling.Unfound{Names: slices.Sorted(maps.Keys(each.types))}}
			traits.Candidates = r.found.MayBeAt(each.pkg, r.importing(each))
			if len(traits.Candidates) == 1 {
				traits.Directory, traits.Candidates = traits.Candidates[0], nil
			}
			r.project.DescribeNotRead(each.pkg, traits)
		}
	}
}

// importing are the modules of the packages through which the writes come to a package that was not read: those of the variables,
// or all that import it when one of them does not.
func (r *reader) importing(of *unread) map[string]bool {
	modules, isAll := map[string]bool{}, false
	for each := range of.written {
		modules[each.ModulePath] = true
		isAll = isAll || !r.asked[discovery.Import{From: each, Path: of.pkg.ImportPath}]
	}
	if isAll {
		clear(modules)
		for each := range r.asked {
			if each.Path == of.pkg.ImportPath {
				modules[each.From.ModulePath] = true
			}
		}
	}
	return modules
}
