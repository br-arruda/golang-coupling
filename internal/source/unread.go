package source

import (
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
