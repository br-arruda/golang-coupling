package analysis

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// absent is what a tree does not have and its repository does, by the paths from the analyzed directory, with "/".
type absent struct {
	// files are those that a sparse checkout leaves out.
	files []string
	// submodules are those that are not checked out.
	submodules []string
	// gone are, of a revision, those that were not read and that the checkout has no more.
	gone []string
	// isIndexNotRead says that git could not read the index of a repository, so that there may be more.
	isIndexNotRead bool
	// refused are the repositories of which git tells nothing.
	refused []refused
}

// refused is a repository of which git tells nothing, by its path from the analyzed directory, with "/".
type refused struct {
	place string
	churn.Refusal
}

// isMoreThanSubmodules says whether something besides the submodules that are not checked out is known to be absent, or may be.
func (a absent) isMoreThanSubmodules() bool {
	return len(a.files)+len(a.gone)+len(a.refused) > 0 || a.isIndexNotRead
}

// told is what is known to be absent, whatever is found.
func (a absent) told(*source.Discovery) absent { return a }

// notCheckedOut is what the checkout does not have at or below the analyzed directory: that of its repository, and that of each
// repository below it with code of the project, which may be sparse when the one above is not. It is empty where git does not
// tell it, as the note of the history does.
func notCheckedOut(analyzed *churn.Place, found *source.Discovery) absent {
	var all absent
	for _, directory := range append([]string{found.Root}, found.Repositories()...) {
		read := analyzed.NotCheckedOut
		if directory != found.Root {
			read = func() (string, churn.Absent, error) { return churn.NotCheckedOut(directory) }
		}
		root, lacks, err := read()
		all.isIndexNotRead = all.isIndexNotRead || err != nil && root != ""
		if err != nil || directory != found.Root && !isSame(root, directory) { // what has the mark of a repository may be none
			if err == nil {
				err = churn.ErrNoRepository // git answers for the one above
			}
			refusalOf := churn.RefusalOf
			if directory == found.Root {
				refusalOf = churn.RefusalAt
			}
			if refusal, isRefused := refusalOf(directory, err); isRefused {
				all.refused = append(all.refused, refused{pathFrom(found.Root, directory), refusal})
			}
			continue
		}
		all.files = append(all.files, fromAnalyzed(root, found.Root, lacks.Files)...)
		all.submodules = append(all.submodules, fromAnalyzed(root, found.Root, lacks.Submodules)...)
	}
	slices.Sort(all.submodules) // those of a submodule are told also by the one above it
	all.submodules = slices.Compact(all.submodules)
	return all
}

// notCheckedOutOf is notCheckedOut for what is found in the analyzed directory.
func notCheckedOutOf(analyzed *churn.Place) lacks {
	return func(found *source.Discovery) absent { return notCheckedOut(analyzed, found) }
}

func isSame(one, other string) bool {
	a, errOfOne := os.Stat(one)
	b, errOfOther := os.Stat(other)
	return errOfOne == nil && errOfOther == nil && os.SameFile(a, b)
}

// fromAnalyzed gives the paths from the analyzed directory of those from the root of its repository, with "/".
func fromAnalyzed(repository, analyzed string, paths []string) []string {
	all := make([]string, len(paths))
	for i, each := range paths {
		all[i] = pathFrom(analyzed, filepath.Join(repository, filepath.FromSlash(each)))
	}
	return all
}

// lacks tells what the tree that was found does not have.
type lacks func(found *source.Discovery) absent

// leaveOut puts among the files that are left out those of the absent ones that would be read, and in the discovery the
// submodules. What the configuration leaves out is told as such, as in a checkout that has it.
func leaveOut(found *source.Discovery, absent absent, settings rules) {
	for _, each := range absent.files {
		file := source.LeftOut{Path: filepath.Join(found.Root, filepath.FromSlash(each)), Reason: source.NotCheckedOut}
		if !strings.HasSuffix(each, ".go") || isNeverRead(each) || found.IsUnused(file.Path) {
			continue
		}
		if settings.Excludes(file.Path) {
			file.Reason = source.Excluded
		}
		found.LeftOut = append(found.LeftOut, file)
	}
	var submodules []source.Submodule
	take := func(places []string, isGone bool) {
		for _, each := range places {
			if each != "." && isNeverRead(each) {
				continue
			}
			directory := filepath.Join(found.Root, filepath.FromSlash(each))
			submodules = append(submodules, source.Submodule{
				Dir: directory, IsExcluded: settings.Excludes(filepath.Join(directory, "any.go")), IsGone: isGone,
			})
		}
	}
	take(absent.submodules, false)
	take(absent.gone, true)
	found.IndexNotRead = absent.isIndexNotRead
	for _, each := range absent.refused {
		directory := filepath.Join(found.Root, filepath.FromSlash(each.place))
		if directory == found.Root || !settings.Excludes(filepath.Join(directory, "any.go")) && !found.IsAllUnused(directory) {
			found.Refused = append(found.Refused, source.RefusedRepository{
				Dir: directory, IsOfAnotherOwner: each.IsOfAnotherOwner, Words: each.Words, Remedy: each.Remedy, IsSparse: each.IsSparse, Unasked: string(each.Unasked),
			})
		}
	}
	found.TellSubmodules(submodules, settings.Excludes)
}
