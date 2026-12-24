package analysis

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// The detector of hidden couplings leaves out two files of one package too, so only here does it show that it never gets
// them.
func TestTwoFilesOfOnePackageAreNoPairOfPackages(t *testing.T) {
	root := rootWithNoLink(t)
	files := []source.File{{Path: filepath.Join(root, "a.go")}, {Path: filepath.Join(root, "b.go")}}
	pkg := coupling.Package{ImportPath: "example.com/shop", ModulePath: "example.com/shop"}
	found := &source.Discovery{Root: root, Packages: []source.Package{
		{ImportPath: pkg.ImportPath, Dir: root, Module: source.Module{Path: pkg.ModulePath, Dir: root}, Files: files},
	}}
	history := churn.History{Root: root, Pairs: []churn.Pair{{First: "a.go", Second: "b.go", Commits: 9, Ratio: 1}}}

	if got := coChanges(found, history); len(got) != 0 {
		t.Errorf("two files of one package give %+v, want nothing", got)
	}
}

func TestAPairOfPackagesSaysWhetherTheHistoryIsCut(t *testing.T) {
	root := rootWithNoLink(t)
	found := &source.Discovery{Root: root}
	module := source.Module{Path: "example.com/shop", Dir: root}
	for _, name := range []string{"billing", "web"} {
		directory := filepath.Join(root, name)
		if err := os.Mkdir(directory, 0o750); err != nil {
			t.Fatal(err)
		}
		found.Packages = append(found.Packages, source.Package{
			ImportPath: module.Path + "/" + name, Dir: directory, Module: module,
			Files: []source.File{{Path: filepath.Join(directory, "a.go")}},
		})
	}
	for edges, want := range map[int]bool{0: false, 1: true} {
		history := churn.History{
			Root: root, Edges: edges, Pairs: []churn.Pair{{First: "billing/a.go", Second: "web/a.go", Commits: 9, Ratio: 1}},
		}

		if got := coChanges(found, history); len(got) != 1 || got[0].HistoryCut != want {
			t.Errorf("with %d commits at the edge of the clone, the pairs are %+v, want one with a cut history: %t", edges, got, want)
		}
	}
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
