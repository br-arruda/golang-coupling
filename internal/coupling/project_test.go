package coupling

import "testing"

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
		{"", "internal/store/sql", AdjacentPackage},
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
