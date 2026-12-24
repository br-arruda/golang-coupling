package analysis

import (
	"path/filepath"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// notCheckedOut are the files at or below the analyzed directory that a sparse checkout leaves out, by their paths from it. It
// is empty where git does not tell them, as the note of the history does.
func notCheckedOut(analyzed string) []string {
	root, files, err := churn.NotCheckedOut(analyzed)
	if err != nil {
		return nil
	}
	return fromAnalyzed(root, analyzed, files)
}

// fromAnalyzed gives the paths from the analyzed directory of those from the root of its repository, with "/".
func fromAnalyzed(repository, analyzed string, paths []string) []string {
	all := make([]string, len(paths))
	for i, each := range paths {
		all[i] = pathFrom(analyzed, filepath.Join(repository, filepath.FromSlash(each)))
	}
	return all
}

// leaveOut puts among the files that are left out those of the ones absent from the checkout that would be read. One that the
// configuration leaves out is told as such, as in a checkout that has it.
func leaveOut(found *source.Discovery, absent []string, settings rules) {
	for _, each := range absent {
		if !strings.HasSuffix(each, ".go") || isNeverRead(each) {
			continue
		}
		file := source.LeftOut{Path: filepath.Join(found.Root, filepath.FromSlash(each)), Reason: source.NotCheckedOut}
		if settings.Excludes(file.Path) {
			file.Reason = source.Excluded
		}
		found.LeftOut = append(found.LeftOut, file)
	}
}
