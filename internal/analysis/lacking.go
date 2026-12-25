package analysis

import (
	"path/filepath"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// tellLacking tells of each package, when something that others use of it was not found, whether the history has what was not
// read of it: the files that were left out, and at least one of a package of which nothing was read. Code that is generated
// and is not committed is in none of the two.
func tellLacking(project *coupling.Project, found *source.Discovery, history churn.History) {
	leftOut := map[string][]string{}
	for _, each := range found.LeftOut {
		if each.Reason != source.TestFile {
			directory, name := filepath.Split(each.Path)
			directory = filepath.Clean(directory)
			leftOut[directory] = append(leftOut[directory], name)
		}
	}
	past := history.Past()
	defer past.Close()
	lacks := func(pkg coupling.Package, has func(files map[string]churn.Version, leftOut []string) bool) {
		traits, _ := project.Traits(pkg)
		if !traits.Unfound.Any() {
			return
		}
		place, covered := placeOf(project, pkg, history.Root)
		files, err := past.Files(history.Last(), place)
		traits.Used.LacksSome = !covered || err != nil || !has(files, leftOut[traits.Directory])
		describe(project, pkg, traits)
	}
	for _, each := range project.Packages() {
		lacks(each, hasEach)
	}
	for _, each := range project.NotRead() {
		lacks(each, func(files map[string]churn.Version, leftOut []string) bool {
			return hasEach(files, leftOut) && hasCode(files)
		})
	}
}

func hasEach(files map[string]churn.Version, names []string) bool {
	for _, name := range names {
		if files[name] == "" {
			return false
		}
	}
	return true
}

func hasCode(files map[string]churn.Version) bool {
	for name := range files {
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			return true
		}
	}
	return false
}
