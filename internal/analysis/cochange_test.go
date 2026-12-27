package analysis

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// The detector of hidden couplings leaves out two files of one package too, so only here does it show that it never gets
// them.
func TestTwoFilesOfOnePackageAreNoPairOfPackages(t *testing.T) {
	t.Parallel()
	root := rootWithNoLink(t)
	files := []discovery.File{{Path: filepath.Join(root, "a.go")}, {Path: filepath.Join(root, "b.go")}}
	pkg := coupling.Package{ImportPath: "example.com/shop", ModulePath: "example.com/shop"}
	found := &discovery.Discovery{Root: root, Packages: []discovery.Package{
		{ImportPath: pkg.ImportPath, Dir: root, Module: discovery.Module{Path: pkg.ModulePath, Dir: root}, Files: files},
	}}
	history := churn.History{Root: root, Pairs: []churn.Pair{{First: "a.go", Second: "b.go", Commits: 9, Ratio: 1}}}

	if got := coChanges(found, history); len(got) != 0 {
		t.Errorf("two files of one package give %+v, want nothing", got)
	}
}

func TestAPairOfPackagesSaysWhetherTheHistoryIsCut(t *testing.T) {
	found := twoPackages(t)
	for edges, want := range map[int]bool{0: false, 1: true} {
		history := changedTogether(found.Root)
		history.Edges = edges

		if got := coChanges(found, history); len(got) != 1 || got[0].HistoryCut != want {
			t.Errorf("with %d commits at the edge of the clone, the pairs are %+v, want one with a cut history: %t", edges, got, want)
		}
	}
}

func TestAHistoryMadeMostlyOfWideCommitsGivesNoPairOfPackages(t *testing.T) {
	found := twoPackages(t)
	for wide, want := range map[int]int{9: 1, 10: 0} {
		history := changedTogether(found.Root)
		history.Wide = wide

		if got := coChanges(found, history); len(got) != want {
			t.Errorf("with %d wide commits and 9 others, the pairs are %+v, want %d", wide, got, want)
		}
	}
}

// twoPackages are billing and web, each with a file a.go.
func twoPackages(t *testing.T) *discovery.Discovery {
	t.Helper()
	root := rootWithNoLink(t)
	found := &discovery.Discovery{Root: root}
	module := discovery.Module{Path: "example.com/shop", Dir: root}
	for _, name := range []string{"billing", "web"} {
		directory := filepath.Join(root, name)
		if err := os.Mkdir(directory, 0o750); err != nil {
			t.Fatal(err)
		}
		found.Packages = append(found.Packages, discovery.Package{
			ImportPath: module.Path + "/" + name, Dir: directory, Module: module,
			Files: []discovery.File{{Path: filepath.Join(directory, "a.go")}},
		})
	}
	return found
}

// changedTogether is a history in which 9 commits, all that it has, changed the files of the two packages.
func changedTogether(root string) churn.History {
	return churn.History{Root: root, Counted: 9, Pairs: []churn.Pair{{First: "billing/a.go", Second: "web/a.go", Commits: 9, Ratio: 1}}}
}

// rootWithNoLink is a temporary directory by the path that a history gives it.
func rootWithNoLink(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}
