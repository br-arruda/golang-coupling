package source_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestWhatOthersUseOfAPackageAndWasNotFoundInItIsKnown(t *testing.T) {
	const (
		kit    = "import \"m/kit\"\n\n"
		broken = "package kit\n\nfunc Kept() {}\n\nvar Rate int\n\nvar = 1\n"
		whole  = "package kit\n\nfunc Kept() {}\n\nvar Rate int\n"
	)
	for name, test := range map[string]struct {
		kit, use string
		want     coupling.Unfound
		tied     []string
	}{
		"nothing, when each name is found":      {broken, kit + "var _ = kit.Rate", coupling.Unfound{}, []string{"VariableRead Rate"}},
		"nothing, for an import for its effect": {broken, "import _ \"m/kit\"", coupling.Unfound{}, []string{"BareImport "}},
		"nothing, for a name of another":        {broken, "import \"net/http\"\n\n" + kit + "var _, _ = kit.Rate, http.Gone", coupling.Unfound{}, []string{"VariableRead Rate"}},
		"a name":                                {broken, kit + "var _, _ = kit.Gone, kit.Gone()", coupling.Unfound{Names: []string{"Gone"}}, []string{"BareImport "}},
		"names beside one that is found":        {broken, kit + "var _, _, _ = kit.Rate, kit.Lost, kit.Gone", coupling.Unfound{Names: []string{"Gone", "Lost"}}, []string{"VariableRead Rate"}},
		"nothing, for a mistake: a package that was read whole does not have the name": {whole, kit + "var _ = kit.Mistake", coupling.Unfound{}, []string{"BareImport "}},
		"names that stand alone":                     {broken, "import . \"m/kit\"\n\nvar _, _, _ = Rate, Gone, Gone()", coupling.Unfound{Names: []string{"Gone"}}, []string{"VariableRead Rate"}},
		"names that stand alone, and no other":       {broken, "import . \"m/kit\"\n\nvar _ = Gone", coupling.Unfound{Names: []string{"Gone"}}, []string{"BareImport "}},
		"how a file that was not read whole uses it": {whole, kit + "var = 1", coupling.Unfound{Files: 1}, []string{"BareImport "}},
		"a variable that is written": {broken, kit + "func f() { kit.Gone = 1; kit.Lost.Field[0]++; _ = kit.Gone }",
			coupling.Unfound{Names: []string{"Gone", "Lost"}}, []string{"VariableWrite Gone", "VariableWrite Lost"}},
		"nothing, for a mistake that is written": {whole, kit + "func f() { kit.Gone = 1 }",
			coupling.Unfound{}, []string{"BareImport "}},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module m\n", "kit/kit.go": test.kit, "use/use.go": "package use\n\n" + test.use + "\n", "other/other.go": "package other\n",
			})

			project := source.Read(find(t, root)).Project

			for _, pkg := range project.Packages() {
				traits, _ := project.Traits(pkg)
				if want := map[bool]coupling.Unfound{true: test.want}[pkg.ImportPath == "m/kit"]; !reflect.DeepEqual(traits.Unfound, want) {
					t.Errorf("of the use of %s it was not found %+v, want %+v", pkg.ImportPath, traits.Unfound, want)
				}
			}
			var tied []string
			for _, each := range project.Couplings() {
				for _, reference := range each.References {
					if each.Internal() {
						tied = append(tied, string(reference.Kind)+" "+reference.Name)
					}
				}
			}
			if !slices.Equal(tied, test.tied) {
				t.Errorf("the references are %q, want %q", tied, test.tied)
			}
		})
	}
}

func TestANameThatWasNotFoundCountsOnceForAllThatUseItAndAlsoFromPackagesInACycle(t *testing.T) {
	const use = "import \"m/kit\"\n\nvar _ = kit.Gone\n"
	root := write(t, map[string]string{
		"go.mod": "module m\n", "kit/kit.go": "package kit\n\nimport _ \"m/a\"\n\nvar = 1\n",
		"a/a.go": "package a\n\n" + use, "b/b.go": "package b\n\n" + use, "b/c.go": "package b\n\nimport \"m/kit\"\n\nvar _ = kit.Also\n",
	})

	project := source.Read(find(t, root)).Project

	for _, pkg := range project.Packages() {
		if traits, _ := project.Traits(pkg); pkg.ImportPath == "m/kit" && !slices.Equal(traits.Unfound.Names, []string{"Also", "Gone"}) {
			t.Errorf("the names that were not found are %q, want Also and Gone", traits.Unfound.Names)
		}
	}
}
