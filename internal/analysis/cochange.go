package analysis

import (
	"path"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// sourceFile is a file that a person wrote in a package of the project.
type sourceFile struct {
	pkg coupling.Package
	// path is the one from the analyzed directory, with "/".
	path string
}

// pairOfFiles is two source files of the project that changed together, with the pair as the history names it.
type pairOfFiles struct {
	balance.CoChange
	files churn.Pair
}

func coChangesOf(pairs []pairOfFiles) []balance.CoChange {
	var together []balance.CoChange
	for _, each := range pairs {
		together = append(together, each.CoChange)
	}
	return together
}

// coChanges are the pairs of files that changed together and that are sources of two packages of the project. A generated
// file changes when a tool runs, which says nothing of the code that people write.
// A history that is no evidence gives none.
func coChanges(found *discovery.Discovery, history churn.History) []pairOfFiles {
	if !isEvidence(history) {
		return nil
	}
	sources := sourcesIn(history.Root, found)
	var together []pairOfFiles
	for _, pair := range history.Pairs {
		first, isFirst := sources[pair.First]
		second, isSecond := sources[pair.Second]
		if isFirst && isSecond && first.pkg != second.pkg {
			together = append(together, pairOfFiles{balance.CoChange{
				First: first.pkg, Second: second.pkg,
				FirstFile: first.path, SecondFile: second.path,
				Commits: pair.Commits, HistoryCut: history.IsCut(), Ratio: pair.Ratio,
			}, pair})
		}
	}
	return together
}

// sourcesIn are the source files of the project under the name that the history of this repository gives them.
func sourcesIn(repository string, found *discovery.Discovery) map[string]sourceFile {
	sources := map[string]sourceFile{}
	for _, each := range found.Packages {
		place, covered := placeIn(repository, each.Dir)
		if !covered {
			continue
		}
		pkg := coupling.Package{ImportPath: each.ImportPath, ModulePath: each.Module.Path}
		for _, file := range each.Files {
			if !file.Generated {
				sources[path.Join(place, filepath.Base(file.Path))] = sourceFile{pkg, pathFrom(found.Root, file.Path)}
			}
		}
	}
	return sources
}

// pathFrom is how a report shows a file or a directory: its path from the analyzed directory, with "/". One that cannot
// be reached from there, as another volume of Windows, keeps its absolute path.
func pathFrom(root, file string) string {
	if relative, err := filepath.Rel(root, file); err == nil {
		file = relative
	}
	return filepath.ToSlash(file)
}
