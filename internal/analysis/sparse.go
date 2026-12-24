package analysis

import (
	"path/filepath"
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
}

// notCheckedOut is what the checkout does not have at or below the analyzed directory. It is empty where git does not tell
// it, as the note of the history does.
func notCheckedOut(analyzed string) absent {
	root, found, err := churn.NotCheckedOut(analyzed)
	if err != nil {
		return absent{}
	}
	return absent{files: fromAnalyzed(root, analyzed, found.Files), submodules: fromAnalyzed(root, analyzed, found.Submodules)}
}

// fromAnalyzed gives the paths from the analyzed directory of those from the root of its repository, with "/".
func fromAnalyzed(repository, analyzed string, paths []string) []string {
	all := make([]string, len(paths))
	for i, each := range paths {
		all[i] = pathFrom(analyzed, filepath.Join(repository, filepath.FromSlash(each)))
	}
	return all
}

// leaveOut puts among the files that are left out those of the absent ones that would be read, and with the discovery the
// submodules that would be. A file that the configuration leaves out is told as such, as in a checkout that has it, and a
// submodule is not told.
func leaveOut(found *source.Discovery, absent absent, settings rules) {
	for _, each := range absent.files {
		if !strings.HasSuffix(each, ".go") || isNeverRead(each) {
			continue
		}
		file := source.LeftOut{Path: filepath.Join(found.Root, filepath.FromSlash(each)), Reason: source.NotCheckedOut}
		if settings.Excludes(file.Path) {
			file.Reason = source.Excluded
		}
		found.LeftOut = append(found.LeftOut, file)
	}
	found.Submodules = wouldBeRead(found.Root, absent.submodules, settings)
	found.GoneSubmodules = wouldBeRead(found.Root, absent.gone, settings)
}

// wouldBeRead gives the absolute paths of those of these directories, given from the root, that an analysis reads.
func wouldBeRead(root string, directories []string, settings rules) []string {
	var all []string
	for _, each := range directories {
		directory := filepath.Join(root, filepath.FromSlash(each))
		if (each == "." || !isNeverRead(each)) && !settings.Excludes(filepath.Join(directory, "any.go")) {
			all = append(all, directory)
		}
	}
	return all
}
