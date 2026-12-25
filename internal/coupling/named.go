package coupling

import (
	"path"
	"path/filepath"
	"strings"
)

// Named lists by import path the packages of the project that a person may mean by this name. The whole of what DisplayName
// shows, with its "./" or without it, or the whole of an import path means that package alone. Any other name means each
// package of which one of the two ends with it, from a "/" on. A name that starts with "./" is always whole. The import path is also the
// one that files write, which may be that of more than one.
func (p *Project) Named(name string) []Package { return p.named(name, p.Packages()) }

// TestSupportNamed lists in the same way the packages that were read as test files are.
func (p *Project) TestSupportNamed(name string) []Package { return p.named(name, p.testSupport) }

func (p *Project) named(name string, packages []Package) []Package {
	name = filepath.ToSlash(name)
	fromTheRoot := strings.HasPrefix(name, "./")
	name = path.Clean(name)
	var whole, ending []Package
	for _, pkg := range packages {
		shown, written := path.Clean(p.DisplayName(pkg)), WrittenPath(pkg.ImportPath)
		switch {
		case name == shown || name == pkg.ImportPath || name == written:
			whole = append(whole, pkg)
		case strings.HasSuffix(shown, "/"+name) || strings.HasSuffix(written, "/"+name):
			ending = append(ending, pkg)
		}
	}
	if len(whole) > 0 || fromTheRoot {
		return whole
	}
	return ending
}
