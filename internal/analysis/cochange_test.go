package analysis

import (
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// The detector of hidden couplings leaves out two files of one package too, so only here does it show that it never gets
// them.
func TestTwoFilesOfOnePackageAreNoPairOfPackages(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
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
