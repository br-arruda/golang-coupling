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
	name = filepath.ToSlash(name)
	fromTheRoot := strings.HasPrefix(name, "./")
	name = path.Clean(name)
	var whole, ending []Package
	for _, pkg := range p.Packages() {
		shown := path.Clean(p.DisplayName(pkg))
		switch {
		case name == shown || name == pkg.ImportPath:
			whole = append(whole, pkg)
		case strings.HasSuffix(shown, "/"+name) || strings.HasSuffix(pkg.ImportPath, "/"+name):
			ending = append(ending, pkg)
		}
	}
	if len(whole) > 0 || fromTheRoot {
		return whole
	}
	return ending
}
