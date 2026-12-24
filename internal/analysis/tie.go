package analysis

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// ties find the modules of now among those of a revision, for a file of now that is taken into the copy of the revision to
// mean there what it means now: it is put where its module was, and imports the packages by the paths that they had.
type ties struct {
	repository string
	now        *source.Discovery
	// copied is what stands for the repository in the copy.
	copied string
	// byPath are the directories of the modules of the copy, by the paths of the modules, and byModule those found for the
	// modules of now, empty for one that nothing ties.
	byPath   map[string][]string
	byModule map[source.Module]string
}

func newTies(repository string, now *source.Discovery, made revisionCopy) (*ties, error) {
	found := &ties{repository: repository, now: now, copied: made.root, byPath: map[string][]string{}, byModule: map[source.Module]string{}}
	err := filepath.WalkDir(made.root, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() && file != made.root && source.IsNoPartOfAProject(entry.Name()) {
			return filepath.SkipDir
		}
		if err != nil || entry.Name() != "go.mod" {
			return err
		}
		if module, err := source.NearestModule(filepath.Dir(file)); err == nil {
			found.byPath[module.Path] = append(found.byPath[module.Path], module.Dir)
		}
		return nil
	})
	return found, err
}

// directoryOf is where a module of now is in the copy, false when it is not there: the directory of the module with the same
// path or the same directory, whichever has more of its packages. A module gets another path or goes to another directory, and
// two may change places. With as many packages it is the one with more of its files, and only then the one with its path.
func (t *ties) directoryOf(module source.Module) (string, bool) {
	if found, isKnown := t.byModule[module]; isKnown {
		return found, found != ""
	}
	best := mostOf(t.candidates(module), func(each string) int { return t.packagesAt(module, each) })
	if len(best) > 1 {
		best = mostOf(best, func(each string) int { return t.filesAt(module, each) })
	}
	t.byModule[module] = append(best, "")[0]
	return t.byModule[module], len(best) > 0
}

// candidates are the directories of the copy where the module may be, each once: that of the module with the same path, of many
// with it the one that did not move first, and the same directory.
func (t *ties) candidates(module source.Module) []string {
	here := t.placeOf(module.Dir)
	all := slices.Clone(t.byPath[module.Path])
	if at := slices.Index(all, here); at >= 0 {
		return slices.Insert(slices.Delete(all, at, at+1), 0, here)
	}
	if isDirectory(here) {
		all = append(all, here)
	}
	return all
}

// mostOf are those with the highest count, in their order.
func mostOf(places []string, count func(place string) int) []string {
	var best []string
	most := -1
	for _, each := range places {
		switch counted := count(each); {
		case counted > most:
			best, most = []string{each}, counted
		case counted == most:
			best = append(best, each)
		}
	}
	return best
}

// placeOf is the same place in the copy.
func (t *ties) placeOf(directory string) string {
	inside, err := filepath.Rel(t.repository, directory)
	if err != nil {
		return ""
	}
	return filepath.Join(t.copied, inside)
}

// packagesAt is how many packages of the module have a directory in this one of the copy.
func (t *ties) packagesAt(module source.Module, directory string) int {
	count := 0
	for _, each := range t.now.Packages {
		if each.Module == module && isDirectory(filepath.Join(directory, strings.TrimPrefix(each.Dir, module.Dir))) {
			count++
		}
	}
	return count
}

// filesAt is how many Go files of the module this directory of the copy has with the same text, whatever they import: another
// path of a module changes the imports of its files.
func (t *ties) filesAt(module source.Module, directory string) int {
	count := 0
	for _, pkg := range t.now.Packages {
		if pkg.Module != module {
			continue
		}
		for _, file := range pkg.Files {
			was, err := os.ReadFile(filepath.Join(directory, strings.TrimPrefix(file.Path, module.Dir)))
			if err != nil {
				continue
			}
			if is, err := os.ReadFile(file.Path); err == nil && bytes.Equal(withoutImports(is), withoutImports(was)) {
				count++
			}
		}
	}
	return count
}

func withoutImports(text []byte) []byte {
	return source.WithImports(text, func(string) string { return "" })
}

// place is where a file of now goes in the copy, by its path from the root, false when nothing ties its module.
func (t *ties) place(file string) (string, bool) {
	var own source.Module
	for _, each := range t.now.Modules {
		if inside, err := filepath.Rel(each.Dir, file); err == nil && filepath.IsLocal(inside) && len(each.Dir) > len(own.Dir) {
			own = each
		}
	}
	if own.Dir == "" { // no module of the project has it
		place, err := filepath.Rel(t.repository, file)
		return place, err == nil
	}
	directory, isTied := t.directoryOf(own)
	if !isTied {
		return "", false
	}
	place, err := filepath.Rel(t.copied, filepath.Join(directory, strings.TrimPrefix(file, own.Dir)))
	return place, err == nil
}

// importPath is the one that a package had at the revision, false when it is of a module of now that nothing ties.
func (t *ties) importPath(now string) (string, bool) {
	module, isOfProject := t.now.ModuleOf(now)
	if !isOfProject {
		return now, true
	}
	directory, isTied := t.directoryOf(module)
	if !isTied {
		return now, false
	}
	directory = filepath.Join(directory, filepath.FromSlash(strings.TrimPrefix(now, module.Path)))
	holds, err := source.NearestModule(directory)
	if err != nil {
		return now, false
	}
	inside, err := filepath.Rel(holds.Dir, directory)
	return path.Join(holds.Path, filepath.ToSlash(inside)), err == nil
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
