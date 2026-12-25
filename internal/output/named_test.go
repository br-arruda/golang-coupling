package output

import (
	"slices"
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

func TestANameOfTestSupportSaysWhyItHasNoAnswer(t *testing.T) {
	project := shop()
	project.SetRoot("/src")
	for _, each := range []string{"tests/kit", "kit", "internal/store/storetest"} {
		project.AddTestSupport(in(each), "/src/"+each)
	}

	const rule = ": each file there that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, and no code of the product that was found imports it. " +
		"It was read as test files are, so what a change of it would reach is not known"
	for name, want := range map[string]string{
		"storetest":          `the name "storetest" is that of test support (./internal/store/storetest)` + rule,
		"kit":                `the name "kit" is that of test support (./kit)` + rule,
		"tests/kit":          `the name "tests/kit" is that of test support (./tests/kit)` + rule,
		in("kit").ImportPath: `the name "` + in("kit").ImportPath + `" is that of test support (./kit)` + rule,
	} {
		if _, err := PackageNamed(project, name); err == nil || err.Error() != want {
			t.Errorf("the error of %s is\n%v\nwant\n%s", name, err, want)
		}
	}
	other := in("internal/store") // one of a module that has the path of this one, in another directory
	project.Describe(other, coupling.Traits{Directory: "/src/internal/store"})
	project.AddTestSupport(other, "/src/examples/store")
	if _, err := PackageNamed(project, "examples/store"); err == nil || err.Error() != `the name "examples/store" is that of test support (./examples/store)`+rule {
		t.Errorf("the error of test support with the path of a package of the product is %v, want its own directory", err)
	}
	if got, err := PackageNamed(project, "store"); err != nil || got != in("internal/store") {
		t.Errorf("the package named store is %v (error %v), want the one of the product", got, err)
	}
	if got := project.Packages(); slices.Contains(got, in("kit")) {
		t.Errorf("the packages are %v, want none of test support", got)
	}
}
