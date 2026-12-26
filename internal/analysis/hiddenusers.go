package analysis

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/regular"
	"github.com/br-arruda/golang-coupling/internal/review"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// hiddenUsers are the files of now in which no use of a name is looked for, but for those of the tests, with the packages that they import.
type hiddenUsers struct {
	root string
	// sides are now and, when it was read, the revision.
	sides []whole
	// written are the directories of both sides by the import path that files write.
	written map[string][]string
	files   []review.UnreadUser
	// declaring are the files with a changed name that others may use, by the directory of their package.
	declaring map[string][]string
}

func (a *Analysis) hiddenUsers(change *review.Review, then *Analysis) *hiddenUsers {
	of := &hiddenUsers{root: a.Root, sides: []whole{wholeOf(a.found, a.absent, a.reading)}, written: map[string][]string{}, declaring: map[string][]string{}}
	if then != nil {
		of.sides = append(of.sides, wholeOf(then.found, then.absent, then.reading))
	}
	for _, side := range of.sides {
		for _, each := range slices.Concat(side.found.Packages, side.found.TestSupport) {
			if directory := pathFrom(side.found.Root, each.Dir); !slices.Contains(of.written[each.Written()], directory) {
				of.written[each.Written()] = append(of.written[each.Written()], directory)
			}
		}
	}
	for _, pkg := range change.Packages {
		for _, each := range pkg.Declarations {
			if each.Uses != nil && !slices.Contains(of.declaring[pkg.Directory], each.File) {
				of.declaring[pkg.Directory] = append(of.declaring[pkg.Directory], each.File)
			}
		}
	}
	add := func(file string) {
		inside := pathFrom(a.found.Root, file)
		if imported, isRead := of.importsOf(inside); isRead && len(imported) > 0 {
			of.files = append(of.files, review.UnreadUser{File: inside, Directories: imported})
		}
	}
	for _, each := range a.found.LeftOut {
		if each.Reason != source.TestFile {
			add(each.Path)
		}
	}
	for _, pkg := range a.found.Packages {
		for _, each := range pkg.Files {
			if each.Generated {
				add(each.Path)
			}
		}
	}
	slices.SortFunc(of.files, func(a, b review.UnreadUser) int { return cmp.Compare(a.File, b.File) })
	return of
}

// importsOf are the packages of the project that a file names in its imports. It is false when nobody can read them, as for a file that is
// there no more.
func (h *hiddenUsers) importsOf(file string) (imported []string, isRead bool) {
	files, err := goFilesAt(filepath.Join(h.root, filepath.FromSlash(file)))
	if err != nil || len(files) == 0 {
		return nil, false
	}
	for _, each := range files {
		text, err := regular.Read(each)
		if err != nil {
			return nil, false
		}
		_, imports, err := source.ImportsIn(string(text))
		if err != nil {
			return nil, false
		}
		for _, written := range imports {
			imported = append(imported, h.written[written]...)
		}
	}
	return imported, true
}

// reach is where a use may be that a changed file has or declares the name of: the package of the file, those that use it, and those with a
// changed name that the file imports, or all of these when nobody knows what it imports.
func (h *hiddenUsers) reach(file string) (directories []string, isKnown bool) {
	if info, err := os.Stat(filepath.Join(h.root, filepath.FromSlash(file))); err == nil && info.IsDir() { // a submodule, with packages of its own
		return nil, false
	}
	own := path.Dir(file)
	directories = append(directories, own)
	imported, isRead := h.importsOf(file)
	for changed := range h.declaring {
		if !isRead || slices.Contains(imported, changed) {
			directories = append(directories, changed)
		}
	}
	for _, side := range h.sides {
		pkg := side.packageIn(own)
		for _, each := range slices.Concat(side.Project.Dependents(pkg), side.Project.OnlyGeneratedDependents(pkg)) {
			directories = append(directories, side.neighbour(each).Directory)
		}
	}
	for _, each := range h.files {
		if slices.Contains(each.Directories, own) {
			directories = append(directories, path.Dir(each.File))
		}
	}
	return directories, true
}

// of are those that import a package with a changed name and whose owners are not known to be the ones of the file that declares it.
func (h *hiddenUsers) of(owners *ownership.Told) []review.UnreadUser {
	var all []review.UnreadUser
	for _, each := range h.files {
		own := path.Dir(each.File)
		crossed := []string{own}
		for _, directory := range each.Directories {
			if directory != own && slices.ContainsFunc(h.declaring[directory], func(file string) bool { return owners.MayCross(each.File, file) }) {
				crossed = append(crossed, directory)
			}
		}
		if len(crossed) > 1 {
			all = append(all, review.UnreadUser{File: each.File, Directories: crossed})
		}
	}
	return all
}
