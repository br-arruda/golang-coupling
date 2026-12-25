package coupling

import (
	"path"
	"path/filepath"
	"strings"
)

// Named lists by import path the packages of the project that a person may mean by this name. The whole of what DisplayName
// shows, with its "./" or without it, or the whole of an import path means that package alone. Any other name means each
// package of which one of the two ends with it, from a "/" on. A name that starts with "./" is always whole.
func (p *Project) Named(name string) []Package {
	return named(name, p.Packages(), Package.path, p.DisplayName)
}

// TestSupportNamed gives what a person reads for the packages that were read as test files are, of those that the name means so.
func (p *Project) TestSupportNamed(name string) []string {
	var names []string
	for _, each := range named(name, p.testSupport, func(each supportPackage) string { return each.ImportPath }, p.nameOfSupport) {
		names = append(names, p.nameOfSupport(each))
	}
	return names
}

func (p Package) path() string { return p.ImportPath }

func named[P any](name string, packages []P, pathOf, nameOf func(P) string) []P {
	name = filepath.ToSlash(name)
	fromTheRoot := strings.HasPrefix(name, "./")
	name = path.Clean(name)
	var whole, ending []P
	for _, pkg := range packages {
		shown, importPath := path.Clean(nameOf(pkg)), pathOf(pkg)
		switch {
		case name == shown || name == importPath:
			whole = append(whole, pkg)
		case strings.HasSuffix(shown, "/"+name) || strings.HasSuffix(importPath, "/"+name):
			ending = append(ending, pkg)
		}
	}
	if len(whole) > 0 || fromTheRoot {
		return whole
	}
	return ending
}
