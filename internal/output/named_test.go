package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestANameOfOnePackageGivesIt(t *testing.T) {
	if got, err := PackageNamed(shop(), "store"); err != nil || got != in("internal/store") {
		t.Errorf("the package named store is %v (error %v), want %v", got, err, in("internal/store"))
	}
}

func TestANameThatFitsNoPackageShowsTheFirstTen(t *testing.T) {
	for _, test := range []struct {
		dependents int
		more       string
	}{{9, ""}, {12, "\n  ... and 3 more"}} {
		_, err := PackageNamed(hub(test.dependents, 0), "stor")

		want := `no package of the project has the name "stor"

Available packages:
  1. ./internal/store
  2. ./near/0`
		if err == nil || !strings.HasPrefix(err.Error(), want) || strings.Count(err.Error(), "./") != 10 ||
			!strings.HasSuffix(err.Error(), test.more) || strings.Contains(err.Error(), "more") != (test.more != "") {
			t.Errorf("with %d dependents the error is\n%v\nwant ten packages, from\n%s\nand to end with %q", test.dependents, err, want, test.more)
		}
	}
}

func TestANameThatFitsSeveralPackagesShowsThemAll(t *testing.T) {
	project := shop()
	project.AddPackage(coupling.Package{ImportPath: module + "/lib/store", ModulePath: module})

	_, err := PackageNamed(project, "store")

	const want = `the name "store" fits 2 packages

Use one of these names:
  - ./internal/store
  - example.com/shop/lib/store`
	if err == nil || err.Error() != want {
		t.Errorf("the error is\n%v\nwant\n%s", err, want)
	}
}
