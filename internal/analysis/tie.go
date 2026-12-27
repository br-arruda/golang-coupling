package analysis

import (
	"bytes"
	"cmp"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/regular"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// ties find the modules of now among those of a revision, for a file of now that is taken into the copy of the revision to
// mean there what it means now: it is put where its module was, and imports the packages by the paths that they had.
type ties struct {
	repository string
	now        *discovery.Discovery
	// ofNoRevision are the absolute paths of the files of now that no revision has.
	ofNoRevision map[string]bool
	// copied is what stands for the repository in the copy.
	copied string
	// byPath are the directories of the modules of the copy, by the paths of the modules, and byModule those of the modules of now,
	// each of one at most. The unknown ones are those that may have been at a place of which nobody knows whose it is.
	byPath   map[string][]string
	byModule map[discovery.Module]string
	unknown  map[discovery.Module]bool
}

func newTies(repository string, now *discovery.Discovery, ofNoRevision map[string]bool, made revisionCopy) (*ties, error) {
	found := &ties{repository: repository, now: now, ofNoRevision: ofNoRevision, copied: made.root, byPath: map[string][]string{},
		byModule: map[discovery.Module]string{}, unknown: map[discovery.Module]bool{}}
	err := filepath.WalkDir(made.root, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() && file != made.root && discovery.IsNoPartOfAProject(entry.Name()) {
			return filepath.SkipDir
		}
		if err != nil || entry.Name() != "go.mod" {
			return err
		}
		if module, err := discovery.NearestModule(filepath.Dir(file)); err == nil {
			found.byPath[module.Path] = append(found.byPath[module.Path], module.Dir)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	found.tieAll()
	return found, nil
}

// directoryOf is where a module of now is in the copy, false when it is not known to be there.
func (t *ties) directoryOf(module discovery.Module) (string, bool) {
	place, isTied := t.byModule[module]
	return place, isTied
}

// claim is that a module of now was at a place of the copy.
type claim struct {
	module discovery.Module
	place  string
	// packages is how many of the packages of the module have a directory there, and files how many of its files have the same
	// text there: it is -1 until it is asked for, as it takes to read them.
	packages, files int
	// hasPath says that the module there has the same path, and stayed that the place is the one of now, and had a module or
	// something of this one.
	hasPath, stayed bool
}

// tieAll gives each module of now its place, and each place to one module: of the claims to the same place and of those of the
// same module, the strongest one wins, and then every other claim to that place and of that module falls. Where none of them is
// stronger than each of the others, nobody knows which module was there: the place is given to none, and every module with a
// claim that falls with it is not known, unless it has another place.
func (t *ties) tieAll() {
	var open []*claim
	for _, module := range t.now.Modules {
		open = append(open, t.claimsOf(module)...)
	}
	for len(open) > 0 {
		var given, unsure []*claim
		for _, each := range open {
			switch t.standing(each, open) {
			case 1:
				given = append(given, each)
			case 0:
				unsure = append(unsure, each)
			}
		}
		for _, each := range given {
			t.byModule[each.module] = each.place
		}
		isKnown := len(given) > 0
		if !isKnown {
			given = unsure
		}
		open = slices.DeleteFunc(open, func(one *claim) bool {
			falls := slices.ContainsFunc(given, one.isAgainst)
			if falls && !isKnown {
				t.unknown[one.module] = true
			}
			return falls
		})
	}
}

// isAgainst says whether two claims cannot both be right. Each is against itself.
func (c *claim) isAgainst(other *claim) bool {
	return c.module == other.module || c.place == other.place
}

// standing is 1 for a claim that is stronger than any that is against it, 0 for one that is as strong as the strongest, and -1.
func (t *ties) standing(one *claim, among []*claim) int {
	standing := 1
	for _, other := range among {
		if other != one && one.isAgainst(other) {
			standing = min(standing, t.compare(one, other))
		}
	}
	return standing
}

// compare is 1 when the first claim is the stronger one, -1 when it is the weaker and 0 when nobody can say. The files that are the
// same are observed, and come first. The others are only signs, which tell nothing when they contradict one another: the packages
// by their names, the path, as that is what names a module for Go, and the directory that the module did not leave.
func (t *ties) compare(one, other *claim) int {
	if by := cmp.Compare(t.filesOf(one), t.filesOf(other)); by != 0 {
		return by
	}
	signs := []int{cmp.Compare(one.packages, other.packages), compareBool(one.hasPath, other.hasPath), compareBool(one.stayed, other.stayed)}
	ahead, behind := slices.Max(signs), slices.Min(signs)
	return max(ahead, 0) + min(behind, 0)
}

func compareBool(one, other bool) int {
	switch {
	case one == other:
		return 0
	case one:
		return 1
	default:
		return -1
	}
}

// claimsOf are those of a module: to the place of each module of the copy with its path, and to the place that it has now.
func (t *ties) claimsOf(module discovery.Module) []*claim {
	here := t.placeOf(module.Dir)
	places := slices.Clone(t.byPath[module.Declared()])
	hasPath := len(places)
	if !slices.Contains(places, here) && isDirectory(here) {
		places = append(places, here)
	}
	var claims []*claim
	for i, each := range places {
		packages := t.packagesAt(module, each)
		_, noModule := os.Lstat(filepath.Join(each, "go.mod"))
		claims = append(claims, &claim{
			module: module, place: each, packages: packages, files: -1, hasPath: i < hasPath,
			stayed: each == here && (packages > 0 || noModule == nil),
		})
	}
	return claims
}

func (t *ties) filesOf(one *claim) int {
	if one.files < 0 {
		one.files = t.filesAt(one.module, one.place)
	}
	return one.files
}

// placeOf is the same place in the copy.
func (t *ties) placeOf(directory string) string {
	inside, err := filepath.Rel(t.repository, directory)
	if err != nil {
		return ""
	}
	return filepath.Join(t.copied, inside)
}

// packagesAt is how many packages of the module have a directory in this one of the copy. One with only files that no revision
// has says nothing of where the module was: the directory that the copy has with its name is of something else.
func (t *ties) packagesAt(module discovery.Module, directory string) int {
	count := 0
	for _, each := range t.now.Packages {
		isOfNone := !slices.ContainsFunc(each.Files, func(file discovery.File) bool { return !t.ofNoRevision[file.Path] })
		if each.Module == module && !isOfNone && isDirectory(filepath.Join(directory, strings.TrimPrefix(each.Dir, module.Dir))) {
			count++
		}
	}
	return count
}

// filesAt is how many Go files of the module this directory of the copy has with the same text, whatever they import: another
// path of a module changes the imports of its files.
func (t *ties) filesAt(module discovery.Module, directory string) int {
	count := 0
	for _, pkg := range t.now.Packages {
		if pkg.Module != module {
			continue
		}
		for _, file := range pkg.Files {
			was, err := regular.Read(filepath.Join(directory, strings.TrimPrefix(file.Path, module.Dir)))
			if err != nil {
				continue
			}
			if is, err := regular.Read(file.Path); err == nil && bytes.Equal(withoutImports(is), withoutImports(was)) {
				count++
			}
		}
	}
	return count
}

func withoutImports(text []byte) []byte {
	return source.WithImports(text, func(string) string { return "" })
}

// tie is what is known of a module of now.
type tie int

const (
	// tied is one that has its place in the copy.
	tied tie = iota
	// apart is one that the revision did not have.
	apart
	// unsure is one that may be more than one of those of the revision, or that was where another one may have been.
	unsure
)

func (t *ties) tieOf(module discovery.Module) tie {
	if _, isTied := t.byModule[module]; isTied {
		return tied
	}
	if t.unknown[module] {
		return unsure
	}
	return apart
}

// place is where a file of now goes in the copy, by its path from the root, empty when its module has no place there.
func (t *ties) place(file string) (string, tie) {
	own, isOfOne := t.now.ModuleAt(file)
	if !isOfOne {
		return pathIn(t.repository, file), tied
	}
	directory, isTied := t.directoryOf(own)
	if !isTied {
		return "", t.tieOf(own)
	}
	return pathIn(t.copied, filepath.Join(directory, strings.TrimPrefix(file, own.Dir))), tied
}

// pathIn is the path of a file from a directory that it is in.
func pathIn(directory, file string) string {
	return strings.TrimPrefix(strings.TrimPrefix(file, directory), string(filepath.Separator))
}

// importPath is the one that a package which a file of now names had at the revision, and the one of now when its module has no place there.
func (t *ties) importPath(file, now string) (string, tie) {
	by, _ := t.now.ModuleAt(file)
	module, isOfProject := t.now.ModuleFor(by, now)
	if !isOfProject {
		return now, tied
	}
	directory, isTied := t.directoryOf(module)
	if !isTied {
		return now, t.tieOf(module)
	}
	directory = filepath.Join(directory, filepath.FromSlash(strings.TrimPrefix(now, module.Declared())))
	holds, err := discovery.NearestModule(directory)
	if err != nil {
		return now, apart
	}
	return path.Join(holds.Path, filepath.ToSlash(pathIn(holds.Dir, directory))), tied
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
