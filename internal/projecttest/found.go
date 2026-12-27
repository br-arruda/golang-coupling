package projecttest

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// Find is what the search finds in a directory, with a rule that leaves out nothing.
func Find(t testing.TB, path string) *discovery.Discovery {
	t.Helper()
	project, err := discovery.Find(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

// LeftOut are the files that were left out, each with its reason.
func LeftOut(t testing.TB, root string, project *discovery.Discovery) []string {
	t.Helper()
	var lines []string
	for _, each := range project.LeftOut {
		lines = append(lines, From(t, root, each.Path)+": "+string(each.Reason))
	}
	return lines
}

// LeavingOut is the rule of a caller that leaves out each file with one of these names.
func LeavingOut(names ...string) func(file string) bool {
	return func(file string) bool {
		return slices.Contains(names, file[strings.LastIndexAny(file, `/\`)+1:])
	}
}
