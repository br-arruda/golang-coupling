package analysis

import (
	"cmp"
	"errors"
	"path"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// findMoves keeps, in the analysis of a revision, which packages of now came from another directory: those of which more than half of the
// files were in one other package at the revision, by the moves of its repository. Git is asked only when there may be one, which is when
// most of the files of a package are not at the revision and some of the revision are no more. The files of the revision were read below
// this root, in place of that of the repository.
func (a *Analysis) findMoves(at churn.Revision, root string, now *source.Discovery, known churn.History) {
	isThen, isNow := readFilesOf(a.found, root), readFilesOf(now, at.Root)
	isGone := false
	for file := range isThen {
		isGone = isGone || !isNow[file]
	}
	mayHaveMoved := func(pkg source.Package) bool {
		stayed := 0
		for _, file := range pkg.Files {
			if isThen[pathFrom(at.Root, file.Path)] {
				stayed++
			}
		}
		return isGone && 2*stayed < len(pkg.Files)
	}
	var packages []source.Package
	for _, each := range slices.Concat(now.Packages, now.TestSupport) {
		if mayHaveMoved(each) {
			packages = append(packages, each)
		}
	}
	if len(packages) == 0 {
		return
	}
	moves, err := at.Moves(known)
	if err != nil {
		a.movesNotRead = noteOfMoves(now.Root, packages, err)
		return
	}
	for _, each := range packages {
		from := map[string]int{}
		for _, file := range each.Files {
			inside := pathFrom(at.Root, file.Path)
			if was := cmp.Or(moves[inside], inside); isThen[was] {
				from[path.Dir(was)]++
			}
		}
		for directory, files := range from {
			if directory != pathFrom(at.Root, each.Dir) && 2*files > len(each.Files) {
				a.Moves = append(a.Moves, coupling.PackageMove{
					Was: directoryName(now.Root, filepath.Join(at.Root, filepath.FromSlash(directory))), Now: directoryName(now.Root, each.Dir),
				})
			}
		}
	}
	slices.SortFunc(a.Moves, func(a, b coupling.PackageMove) int { return cmp.Compare(a.Now, b.Now) })
}

// readFilesOf are the files of the packages, and of what is test support, by their paths from this root.
func readFilesOf(found *source.Discovery, root string) map[string]bool {
	files := map[string]bool{}
	for _, pkg := range slices.Concat(found.Packages, found.TestSupport) {
		for _, file := range pkg.Files {
			files[pathFrom(root, file.Path)] = true
		}
	}
	return files
}

// noteOfMoves says of these packages that nobody knows whether they moved, and why.
func noteOfMoves(root string, packages []source.Package, err error) []manifest.Note {
	reason := string(manifest.GitFailed)
	if partial, isPartial := errors.AsType[churn.Partial](err); isPartial {
		reason = partial.Reason()
	} else if errors.Is(err, churn.ErrCutSince) {
		reason = err.Error()
	}
	var names []string
	for _, each := range packages {
		names = append(names, directoryName(root, each.Dir))
	}
	slices.Sort(names)
	return []manifest.Note{manifest.NoteOf("moves-not-read", func(in manifest.Naming) string {
		return "Whether " + counted(len(names), "package", "packages") + " with files that are not at the revision (" + source.FirstNames(in.All(names)) +
			") came from another directory is not known, because " + reason + ". An issue of one that did is told as new, and as resolved where it was."
	})}
}

// directoriesOfNow are the names of the directories where the packages of this analysis, which is of a revision, are now, by their import
// paths there: those of the revision but for a package that is no more and whose files went to another directory.
func (a *Analysis) directoriesOfNow(now *Analysis) map[string]string {
	names, isThere := a.directories(), map[string]bool{}
	for _, name := range now.directories() {
		isThere[name] = true
	}
	for importPath, name := range names {
		if went := slices.IndexFunc(a.Moves, func(each coupling.PackageMove) bool { return each.Was == name }); went >= 0 && !isThere[name] {
			names[importPath] = a.Moves[went].Now
		}
	}
	return names
}
