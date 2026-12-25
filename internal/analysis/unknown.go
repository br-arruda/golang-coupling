package analysis

import (
	"fmt"
	"maps"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// lack is a use of a package of the project by another one, by their import paths, of which something was not found.
type lack struct {
	source, target string
	// name is what the package does not declare, empty when there is no package.
	name string
}

// lacksIn are those of a reading.
func lacksIn(reading *source.Reading) map[lack]bool {
	lacks := map[lack]bool{}
	for _, each := range reading.Lost {
		lacks[lack{each.Source.ImportPath, each.Target.ImportPath, each.Reference.Name}] = true
	}
	isUnread := map[string]bool{}
	for _, each := range reading.Unread {
		isUnread[each.ImportPath] = each.ImportPath != ""
	}
	for _, each := range reading.Project.Couplings() {
		if isUnread[each.Target.ImportPath] {
			lacks[lack{source: each.Source.ImportPath, target: each.Target.ImportPath}] = true
		}
	}
	return lacks
}

// tellUnknown keeps, in the analysis of a revision, the couplings of now of which nobody knows whether the revision had them, as
// its code uses there what was not found and the package of now has a file that no revision has: what is there is not what the
// revision was built with. It tells these packages, and gives their names.
func (a *Analysis) tellUnknown(now *Analysis) []string {
	places := a.directories()
	nowAt, nowBy := map[string]string{}, map[string]string{} // the import paths of now by directory, and the names by import path
	for importPath, name := range now.directories() {
		nowAt[name], nowBy[importPath] = importPath, name
	}
	names := map[string]bool{}
	for each := range a.lacks {
		if now.lacks[each] {
			continue
		}
		for _, both := range []balance.Ends{{Source: each.source, Target: each.target}, {Source: nowAt[places[each.source]], Target: nowAt[places[each.target]]}} {
			if a.ofNoRevision[both.Target] && nowBy[both.Source] != "" {
				a.Unsure.Couplings[both] = true
				names[nowBy[both.Target]] = true
			}
		}
	}
	told := slices.Sorted(maps.Keys(names))
	if len(told) == 0 {
		return nil
	}
	words := "%s with such a file (%s) does not have there what the code of the revision uses of it, so its couplings with that code are not compared: "
	if len(told) > 1 {
		words = "%s with such files (%s) do not have there what the code of the revision uses of them, so their couplings with that code are not compared: "
	}
	text := fmt.Sprintf(words+"an issue about them is told apart, and fails no gate.", counted(len(told), "package", "packages"), source.FirstNames(told))
	at := slices.IndexFunc(a.Manifest.Notes, func(each manifest.Note) bool { return each.Name == ofNoRevision })
	a.Manifest.Notes[at].Text += " " + text
	return told
}

// directories are the names of the directories of the packages, by import path, with those of the packages that were not read.
func (a *Analysis) directories() map[string]string {
	names := maps.Clone(a.unread)
	for _, each := range a.found.Packages {
		names[each.ImportPath] = directoryName(a.found.Root, each.Dir)
	}
	return names
}
