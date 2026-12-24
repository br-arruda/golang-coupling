package balance

import (
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const structureModule = "example.com/app"

func packageOfStructure(name string) coupling.Package {
	return coupling.Package{ImportPath: structureModule + "/" + name, ModulePath: structureModule}
}

func TestAPackageWithTooManyFunctionsOrTypesIsAGodPackage(t *testing.T) {
	const none Severity = 0
	for _, test := range []struct {
		functions, types int
		want             Severity
	}{
		{120, 60, none},
		{121, 0, Medium},
		{0, 61, Medium},
		{240, 120, Medium},
		{241, 0, High},
		{0, 121, High},
		{241, 61, High},
	} {
		project := coupling.NewProject(structureModule)
		store := packageOfStructure("store")
		project.AddPackage(store)
		project.Describe(store, coupling.Traits{Functions: test.functions, Types: test.types})

		var got Severity
		for _, issue := range Structure(project) {
			got = issue.Severity
		}

		if got != test.want {
			t.Errorf("with %d functions and %d types the severity is %q, want %q", test.functions, test.types, got, test.want)
		}
	}
}

func TestAGodPackageGivesItsCountsAgainstTheirLimits(t *testing.T) {
	project := coupling.NewProject(structureModule)
	store := packageOfStructure("store")
	project.AddPackage(store)
	project.AddPackage(packageOfStructure("undescribed"))
	project.Describe(store, coupling.Traits{Functions: 130, Types: 12})

	want := []Issue{{
		Kind:        GodPackage,
		Severity:    Medium,
		Source:      "example.com/app/store",
		Target:      "130 functions, 12 types",
		Description: "The package is large (functions: 130/120, types: 12/60).",
		Action: "If its responsibilities evolve independently, consider a package for each, named after what it provides, " +
			"as net/http leaves cookies to net/http/cookiejar.",
		Score: 0.5,
	}}
	if got := Structure(project); !slices.Equal(got, want) {
		t.Errorf("the issues are\n%+v, want\n%+v", got, want)
	}
}
