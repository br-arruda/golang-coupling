package balance

import (
	"fmt"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestVersionsComeInTheirOwnOrderAndWhatIsNoVersionAfterThem(t *testing.T) {
	inOrder := []string{
		"v0.0.0-20230301143203-a9d515a09cc2", "v0.0.0-20261219071304-dc464b17feec", "v0.9.0",
		"v1.0.0-2", "v1.0.0-10a", "v1.0.0-alpha", "v1.0.0-alpha.1", "v1.0.0-alpha.beta", "v1.0.0-beta", "v1.0.0-beta.2", "v1.0.0-beta.11", "v1.0.0-rc.1", "v1.0.0",
		"v1.2.0", "v1.9.0", "v1.10.0-0.20250410182021-5632d67cd46e", "v1.10.0", "v1.10.2", "v1.10.10",
		"v2.0.0+incompatible", "v2.0.1", "v10.0.0", "v18446744073709551616.0.0",
		"../a", "1.0.0", "main", "v1", "v1.02.0", "v1.2.0-", "v1.2.0.4",
	}
	for i, a := range inOrder {
		for j, b := range inOrder {
			if got, want := compareVersions(a, b), min(1, max(-1, i-j)); got != want {
				t.Errorf("comparing %s with %s gives %d, want %d", a, b, got, want)
			}
		}
	}
	// The part after a "+" changes no order between versions, so the text decides, that two of them always come the same way.
	if compareVersions("v2.0.0", "v2.0.0+incompatible") != -1 || compareVersions("v2.0.0+incompatible", "v2.0.0") != 1 {
		t.Error("want v2.0.0 before v2.0.0+incompatible, whichever is given first")
	}
}

func TestTheRequirementsOfAnOutsideModuleComeInTheOrderOfTheirVersions(t *testing.T) {
	project := coupling.NewProject(appModule)
	versions := map[coupling.Package]string{appPackage("a"): "v1.10.0", appPackage("b"): "v1.9.0", appPackage("c"): "v1.10.0-rc.1"}
	for _, directory := range []string{"a", "b", "c"} {
		use(project, directory, "x.io/log", coupling.Call)
	}

	got := OutsideOf(project, func(from coupling.Package, importPath string) (coupling.Requirement, bool) {
		return coupling.Requirement{Path: importPath, Version: versions[from]}, false
	}).Modules[0].Required

	if got, want := fmt.Sprint(got), "[{x.io/log v1.9.0 false} {x.io/log v1.10.0-rc.1 false} {x.io/log v1.10.0 false}]"; got != want {
		t.Errorf("the requirements are %s, want %s", got, want)
	}
}
