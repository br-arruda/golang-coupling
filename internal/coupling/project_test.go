package coupling

import (
	"slices"
	"testing"
)

const app, tools = "example.com/app", "example.com/app/tools"

func TestTheDistanceBetweenTwoPackagesOfAModuleIsThatOfTheirDirectories(t *testing.T) {
	project := NewProject(app)
	for _, test := range []struct {
		one, other string
		want       Distance
	}{
		{"internal/store/sql", "internal/store/mem", AdjacentPackage},
		{"internal/store/sql", "internal/store", AdjacentPackage},
		{"internal/store/sql/driver", "internal/store", AdjacentPackage},
		{"cmd/server", "internal/server", AdjacentPackage},
		{"cmd/server", "pkg/server/http", AdjacentPackage},
		{"store/internal/sql", "store/mem", AdjacentPackage},
		{"", "", AdjacentPackage},
		{"internal", "internal", AdjacentPackage},
		{"", "store", DifferentPackage},
		{"", "internal/store/sql", DifferentPackage},
		{"", "internal", DifferentPackage},
		{"internal", "internal/a", DifferentPackage},
		{"cmd", "internal", DifferentPackage},
		{"internal/a", "internal/b", DifferentPackage},
		{"a", "b", DifferentPackage},
		{"cmd/a", "pkg/b", DifferentPackage},
		{"internal/store", "internal/storage", DifferentPackage},
		{"internal/store/sql", "internal/cache/sql", DifferentPackage},
		{"internal/store/sql/driver", "internal/store/mem", DifferentPackage},
	} {
		one, other := packageIn(app, test.one), packageIn(app, test.other)
		if got := project.Distance(one, other); got != test.want {
			t.Errorf("the distance from %q to %q is %s, want %s", test.one, test.other, got, test.want)
		}
		if got := project.Distance(other, one); got != test.want {
			t.Errorf("the distance from %q to %q is %s, want %s", test.other, test.one, got, test.want)
		}
	}
}

func TestTwoPackagesOfDifferentModulesOfAWorkspaceAreDifferentPackages(t *testing.T) {
	workspace := NewProject(app, tools)

	got := workspace.Distance(packageIn(app, "internal/store/sql"), packageIn(tools, "internal/store/sql"))

	if got != DifferentPackage {
		t.Errorf("the distance is %s, want %s", got, DifferentPackage)
	}
}

func TestAPackageOutsideTheProjectIsAtTheDistanceOfAnExternalModule(t *testing.T) {
	project := NewProject(app)
	for _, target := range []Package{
		{ImportPath: "net/http"},
		packageIn("example.com/other", "internal/store/sql"),
		packageIn(tools, "internal/store/sql"),
	} {
		if got := project.Distance(packageIn(app, "internal/store/sql"), target); got != ExternalModule {
			t.Errorf("the distance to %s is %s, want %s", target.ImportPath, got, ExternalModule)
		}
	}
}

func packageIn(module, directory string) Package {
	if directory == "" {
		return Package{ImportPath: module, ModulePath: module}
	}
	return Package{ImportPath: module + "/" + directory, ModulePath: module}
}

func TestAPersonReadsAPackageOfTheOnlyModuleAsItsDirectoryAndAnyOtherAsItsImportPath(t *testing.T) {
	project := NewProject(app)
	for _, test := range []struct {
		pkg  Package
		want string
	}{
		{packageIn(app, "internal/balance"), "./internal/balance"},
		{packageIn(app, ""), "."},
		{packageIn("example.com/other", "internal/balance"), "example.com/other/internal/balance"},
		{packageIn("example.com/other", ""), "example.com/other"},
		{Package{ImportPath: "net/http"}, "net/http"},
	} {
		if got := project.DisplayName(test.pkg); got != test.want {
			t.Errorf("%s is shown as %q, want %q", test.pkg.ImportPath, got, test.want)
		}
	}
}

func TestAPersonReadsEveryPackageOfAWorkspaceAsItsImportPath(t *testing.T) {
	workspace := NewProject(app, tools)
	for _, pkg := range []Package{packageIn(app, ""), packageIn(app, "lint"), packageIn(tools, ""), packageIn(tools, "lint"), {ImportPath: "net/http"}} {
		if got := workspace.DisplayName(pkg); got != pkg.ImportPath {
			t.Errorf("%s is shown as %q, want its import path", pkg.ImportPath, got)
		}
	}
}

func TestThePackagesAreListedInOneOrderWhateverTheOrderTheyWereAddedIn(t *testing.T) {
	want := []Package{packageIn(app, ""), packageIn(app, "a"), packageIn(app, "b"), packageIn(tools, "a")}
	for _, order := range [][]int{{0, 1, 2, 3}, {3, 2, 1, 0}, {2, 0, 3, 1, 2}} {
		workspace := NewProject(app, tools)
		for _, i := range order {
			workspace.AddPackage(want[i])
		}

		if got := workspace.Packages(); !slices.Equal(got, want) {
			t.Errorf("added in the order %v, the packages are %v, want %v", order, got, want)
		}
	}
}

func TestTheCouplingsAreListedInOneOrderWhateverTheOrderTheyWereAddedIn(t *testing.T) {
	a, b, c := packageIn(app, "a"), packageIn(app, "b"), packageIn(app, "c")
	want := []Coupling{
		{Source: a, Target: b, File: "a/x.go", Line: 9, Strength: Contract, Distance: DifferentPackage, Volatility: LowVolatility},
		{Source: a, Target: b, File: "a/x.go", Line: 10, Strength: Contract, Distance: AdjacentPackage, Volatility: HighVolatility},
		{Source: a, Target: b, File: "a/x.go", Line: 10, Strength: Contract, Distance: DifferentPackage, Volatility: HighVolatility},
		{Source: a, Target: b, File: "a/x.go", Line: 10, Strength: Contract, Distance: DifferentPackage, Volatility: LowVolatility},
		{Source: a, Target: b, File: "a/x.go", Line: 10, Strength: Model, Distance: DifferentPackage, Volatility: LowVolatility},
		{Source: a, Target: b, File: "a/y.go", Line: 1, Strength: Contract, Distance: DifferentPackage, Volatility: LowVolatility},
		{Source: a, Target: c, File: "a/x.go", Line: 1, Strength: Contract, Distance: DifferentPackage, Volatility: LowVolatility},
		{Source: b, Target: a, File: "a/x.go", Line: 1, Strength: Contract, Distance: DifferentPackage, Volatility: LowVolatility},
	}
	for first := range want {
		project := NewProject(app)
		for i := range want {
			project.AddCoupling(want[(first+len(want)-i)%len(want)])
		}

		if got := project.Couplings(); !slices.Equal(got, want) {
			t.Errorf("added backwards from %d, the couplings are\n%v, want\n%v", first, got, want)
		}
	}
}

func TestThePackagesAPackageDependsOnAndItsDependentsAreCountedOnce(t *testing.T) {
	project := NewProject(app)
	server, store, cache := packageIn(app, "server"), packageIn(app, "store"), packageIn(app, "cache")
	refer := func(source, target Package, line int) {
		project.AddCoupling(Coupling{Source: source, Target: target, Distance: project.Distance(source, target), Line: line})
	}
	expect := func(after string, pkg Package, dependencies, dependents int) {
		t.Helper()
		if got := project.DependencyCount(pkg); got != dependencies {
			t.Errorf("after %s, %s depends on %d packages, want %d", after, pkg.ImportPath, got, dependencies)
		}
		if got := project.DependentCount(pkg); got != dependents {
			t.Errorf("after %s, %d packages depend on %s, want %d", after, got, pkg.ImportPath, dependents)
		}
	}

	refer(server, server, 1)
	refer(server, Package{ImportPath: "net/http"}, 2)
	expect("references to itself and outside the project", server, 0, 0)
	expect("a reference from the project", Package{ImportPath: "net/http"}, 0, 0)

	for line := range 10 {
		refer(server, store, line)
	}
	expect("ten references to one package", server, 1, 0)
	expect("ten references from one package", store, 0, 1)

	refer(server, cache, 1)
	refer(cache, store, 1)
	expect("a reference to a second package", server, 2, 0)
	expect("a reference from a second package", store, 0, 2)
	expect("one reference each way", cache, 1, 1)
}
