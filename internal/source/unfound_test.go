package source_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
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

func TestAFieldOrAMethodThatATypeDoesNotHaveIsANameThatWasNotFoundWhereItsPackageMayDeclareIt(t *testing.T) {
	for name, test := range map[string]struct {
		use  string
		want map[string][]string // by import path
	}{
		"nothing, when each is found":                          {"func f(c kit.Client) { c.Kept(); c.Rate++ }", nil},
		"a method of what a function gives":                    {"func f() { kit.New().Do() }", map[string][]string{"m/kit": {"Client.Do"}}},
		"a method of a variable, used twice":                   {"func f(c *kit.Client) { c.Do(); c.Do() }", map[string][]string{"m/kit": {"Client.Do"}}},
		"a method that is no call":                             {"func f(c kit.Client) any { return (c).Do }", map[string][]string{"m/kit": {"Client.Do"}}},
		"a method of the type":                                 {"var x = (*kit.Client).Do", map[string][]string{"m/kit": {"Client.Do"}}},
		"a method of a generic type":                           {"func f(b kit.Box[int]) { b.Do() }", map[string][]string{"m/kit": {"Box.Do"}}},
		"a field":                                              {"func f(c kit.Client) int { return c.Gone }", map[string][]string{"m/kit": {"Client.Gone"}}},
		"a field that is written":                              {"func f(c kit.Client) { c.Gone = 1 }", map[string][]string{"m/kit": {"Client.Gone"}}},
		"a field in a literal":                                 {"var x = []*kit.Client{{Gone: 1}}", map[string][]string{"m/kit": {"Client.Gone"}}},
		"of the type that another one embeds":                  {"type own struct{ *kit.Client }\n\nfunc f(o own) { o.Do() }", map[string][]string{"m/kit": {"Client.Do"}}},
		"of a type of a whole package that has it":             {"func f(h whole.Holder) { h.Do() }", map[string][]string{"m/kit": {"Client.Do"}}},
		"of the outer one of two of a package":                 {"func f(o kit.Outer) { o.Do() }", map[string][]string{"m/kit": {"Outer.Do"}}},
		"of each package that may have it":                     {"type own struct {\n\t*kit.Client\n\tcut.Part\n}\n\nfunc f(o own) { o.Do() }", map[string][]string{"m/kit": {"Client.Do"}, "m/cut": {"Part.Do"}}},
		"of a type that embeds itself":                         {"func f(n kit.Node) { n.Do() }", map[string][]string{"m/kit": {"Node.Do"}}},
		"of a type parameter":                                  {"func f[T kit.Doer](d T) { d.Gone() }", map[string][]string{"m/kit": {"Doer.Gone"}}},
		"of another module, which may ask for another version": {"func f(n newer.Type) { n.Do() }", map[string][]string{"n": {"Type.Do"}}},

		"of a type that embeds one from outside":                                                     {"func f(m kit.Mixed) { m.Do() }", map[string][]string{"m/kit": {"Mixed.Do"}}},
		"nothing, for an interface that embeds one from outside: its declaration has all of its own": {"func f(m kit.MixedDoer) { m.Gone() }", nil},
		"nothing, for what embeds one from outside in a whole package":                               {"func f(m whole.Mixed) { m.Do() }", nil},
		"nothing, for what embeds one from outside in a whole package of another module":             {"func f(m newer.Mixed) { m.Do() }", nil},

		"nothing, for a mistake":                    {"func f(p whole.Part) { p.Do() }", nil},
		"nothing, for a name that no other may use": {"func f(c kit.Client) { c.do() }", nil},
		"nothing, for a type of the package itself": {"type own struct{}\n\nfunc f(o own) { o.Do() }", nil},
		"nothing, for a type of Go":                 {"func f(e error) { e.Do() }", nil},
		"nothing, for a value that is not known":    {"func f() { x := outside.New(); x.Do() }", nil},
		"nothing, for one that two of them have":    {"func f(t kit.Twice) { t.Kept() }", nil},
		"nothing, for one that only a pointer has":  {"func f() { kit.Give().Pointed() }", nil},
		"nothing, for a key that is no field":       {"var x = kit.Table{Gone: 1}", nil},
		"nothing, for the value of a field":         {"var x = kit.Client{Rate: Gone}", nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module m\n",
				"kit/kit.go": "package kit\n\nimport \"example.org/outside\"\n\ntype Client struct{ Rate int }\n\nfunc (Client) Kept() {}\n\nfunc (*Client) Pointed() {}\n\n" +
					"type Other struct{}\n\nfunc (Other) Kept() {}\n\ntype Twice struct {\n\tClient\n\tOther\n}\n\ntype Outer struct{ Client }\n\ntype Box[T any] struct{}\n\n" +
					"type Node struct{ *Node }\n\ntype Table map[int]int\n\ntype Mixed struct{ outside.T }\n\ntype Doer interface{ Close() }\n\ntype MixedDoer interface{ outside.Doer }\n\n" +
					"func New() *Client { return nil }\n\nfunc Give() (c Client) { return }\n",
				"kit/left.go":    "package kit\n\nfunc (*Client) Do() {}\n\nfunc (Mixed) Do() {}\n",
				"cut/cut.go":     "package cut\n\ntype Part struct{}\n",
				"cut/left.go":    "package cut\n",
				"whole/whole.go": "package whole\n\nimport (\n\t\"m/kit\"\n\n\t\"example.org/outside\"\n)\n\ntype Part struct{}\n\ntype Mixed struct{ outside.T }\n\ntype Holder struct{ *kit.Client }\n",
				"newer/go.mod":   "module n\n",
				"newer/newer.go": "package newer\n\nimport \"example.org/outside\"\n\ntype Type struct{}\n\ntype Mixed struct{ outside.T }\n",
				"use/use.go":     "package use\n\nimport (\n\t\"m/cut\"\n\t\"m/kit\"\n\t\"m/whole\"\n\tnewer \"n\"\n\n\t\"example.org/outside\"\n)\n\n" + test.use + "\n",
			})
			found, err := discovery.Find(root, leavingOut("left.go"))
			if err != nil {
				t.Fatal(err)
			}

			reading := source.Read(found)

			got := map[string][]string{}
			for _, pkg := range reading.Project.Packages() {
				if traits, _ := reading.Project.Traits(pkg); len(traits.Unfound.Names) > 0 {
					got[pkg.ImportPath] = traits.Unfound.Names
				}
			}
			if len(got) != len(test.want) || len(got) > 0 && !reflect.DeepEqual(got, test.want) {
				t.Errorf("%s\nthe names that were not found are %q, want %q", test.use, got, test.want)
			}
			var told []source.Untied
			if len(test.want) > 0 {
				told = []source.Untied{{File: "use/use.go", Names: 1}}
			}
			if !reflect.DeepEqual(reading.Missing, told) {
				t.Errorf("%s\nthe names that are told as missing are %+v, want %+v", test.use, reading.Missing, told)
			}
		})
	}
}

func TestAFileThatIsNotReadMakesAPackageLackNamesOnlyWhenItIsOfThePackage(t *testing.T) {
	for name, test := range map[string]struct {
		file, text string
		want       []string
	}{
		"behind a tag": {"kit/more.go", "//go:build enterprise\n\npackage kit\n", []string{"Gone"}},
		"behind a tag that Go gives to no build by itself":    {"kit/more.go", "//go:build ignore\n\npackage kit\n", []string{"Gone"}},
		"behind one of two tags":                              {"kit/more.go", "//go:build free && !enterprise\n\npackage kit\n", []string{"Gone"}},
		"behind a tag, for the platform of the analysis":      {"kit/more.go", "//go:build linux && cgo && enterprise\n\npackage kit\n", []string{"Gone"}},
		"behind a tag, for this platform by its name":         {"kit/kit_linux_amd64.go", "//go:build enterprise\n\npackage kit\n", []string{"Gone"}},
		"for another platform or behind a tag":                {"kit/more.go", "//go:build windows || enterprise\n\npackage kit\n", []string{"Gone"}},
		"behind a tag, in the old form":                       {"kit/more.go", "// +build enterprise windows\n\npackage kit\n", []string{"Gone"}},
		"behind a tag with the name of a system in it":        {"kit/more.go", "//go:build for_windows\n\npackage kit\n", []string{"Gone"}},
		"behind more tags than are tried":                     {"kit/more.go", "//go:build windows && (a || b || c || d || e || f || g || h || i || j || k)\n\npackage kit\n", []string{"Gone"}},
		"behind an experiment that Go does not turn on":       {"kit/more.go", "//go:build goexperiment.arenas\n\npackage kit\n", []string{"Gone"}},
		"built only with an experiment that is on turned off": {"kit/more.go", "//go:build !goexperiment.jsonv2\n\npackage kit\n", []string{"Gone"}},
		"without what the architecture always has":            {"kit/more.go", "//go:build !amd64.v1 || !goexperiment.regabiargs\n\npackage kit\n", nil},
		"with a constraint that cannot be read":               {"kit/more.go", "//go:build linux &&\n\npackage kit\n", []string{"Gone"}},
		"whose package clause cannot be read":                 {"kit/more.go", "pakage kit\n", []string{"Gone"}},
		"for another platform, by its name":                   {"kit/kit_windows.go", "package kit\n", nil},
		"for another architecture, by its name":               {"kit/kit_linux_arm64.go", "package kit\n", nil},
		"for another platform, by its constraint":             {"kit/more.go", "//go:build darwin || (linux && arm64)\n\npackage kit\n", nil},
		"for any platform but this one":                       {"kit/more.go", "//go:build !linux\n\npackage kit\n", nil},
		"for no system like this one":                         {"kit/more.go", "//go:build !unix\n\npackage kit\n", nil},
		"for a build with no cgo":                             {"kit/more.go", "//go:build !cgo\n\npackage kit\n", nil},
		"for another compiler":                                {"kit/more.go", "//go:build gccgo\n\npackage kit\n", nil},
		"for a Go that is older":                              {"kit/more.go", "//go:build !go1.21\n\npackage kit\n", nil},
		"for a Go that is newer":                              {"kit/more.go", "//go:build go1.9999 && enterprise\n\npackage kit\n", nil},
		"for another platform and behind a tag":               {"kit/more.go", "//go:build windows && enterprise\n\npackage kit\n", nil},
		"for another platform by its name, and behind a tag":  {"kit/kit_windows.go", "//go:build enterprise\n\npackage kit\n", nil},
		"for another platform and behind a tag, in two lines": {"kit/more.go", "// +build enterprise\n// +build windows\n\npackage kit\n", nil},
		"for no build at all":                                 {"kit/more.go", "//go:build enterprise && !enterprise\n\npackage kit\n", nil},
		"for another platform, with no clause to read":        {"kit/more_windows.go", "pakage kit\n", nil},
		"for another platform, and excluded":                  {"kit/left_windows.go", "package kit\n", nil},
		"excluded":                                            {"kit/left.go", "package kit\n", []string{"Gone"}},
		"of a program beside the package":                     {"kit/gen.go", "//go:build ignore\n\npackage main\n", nil},
		"that only documents the directory":                   {"kit/doc.go", "package documentation\n", nil},
		"of the tests":                                        {"kit/kit_test.go", "package kit\n\nconst Gone = 1\n", nil},
		"of the tests, for another platform":                  {"kit/kit_windows_test.go", "package kit\n", nil},
		"none, when a generated file is read":                 {"kit/zz_generated.go", "package kit\n", nil},
	} {
		root := write(t, map[string]string{
			"go.mod": "module m\n", "kit/kit.go": "package kit\n", test.file: test.text,
			"use/use.go": "package use\n\nimport \"m/kit\"\n\nvar _ = kit.Gone\n",
		})
		found, err := discovery.Find(root, leavingOut("left.go", "left_windows.go"))
		if err != nil {
			t.Fatal(err)
		}

		reading := source.Read(found)

		traits, _ := reading.Project.Traits(coupling.Package{ImportPath: "m/kit", ModulePath: "m"})
		if !slices.Equal(traits.Unfound.Names, test.want) {
			t.Errorf("beside a file %s, the names that were not found are %q, want %q", name, traits.Unfound.Names, test.want)
		}
		mayDeclareIt := strings.HasPrefix(test.text, "pakage") // the others are read for their names, and none declares it
		if isMistake := len(reading.TypeErrors) > 0; isMistake == mayDeclareIt {
			t.Errorf("beside a file %s, the name is a mistake of the code: %t, want %t", name, isMistake, !mayDeclareIt)
		}
	}
}

// The code compiles with Go as it is, with no tag and no experiment asked for.
func TestANameInAFileThatGoBuildsForATagThatItSetsByItselfIsFound(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":   "module m\n",
		"p/on.go":  "//go:build goexperiment.regabiargs\n\npackage p\n\nfunc On() {}\n",
		"p/off.go": "//go:build !goexperiment.regabiargs\n\npackage p\n\nfunc Off() {}\n",
		"p/v1.go":  "//go:build amd64.v1\n\npackage p\n\nfunc V1() {}\n",
		"p/v2.go":  "//go:build goexperiment.jsonv2\n\npackage p\n\nfunc V2() {}\n",
		"q/q.go":   "package q\n\nimport \"m/p\"\n\nfunc Q() { p.On(); p.V1(); p.V2() }\n",
	})

	reading := source.Read(find(t, root))

	traits, _ := reading.Project.Traits(coupling.Package{ImportPath: "m/p", ModulePath: "m"})
	if len(traits.Unfound.Names) > 0 || len(reading.Missing) > 0 || len(reading.TypeErrors) > 0 {
		t.Errorf("the names that were not found are %q, told as %+v, with the errors %+v, want none", traits.Unfound.Names, reading.Missing, reading.TypeErrors)
	}
}

// The code compiles: what the type has and nothing here declares is of the type from outside that it embeds.
func TestAFileForAnotherPlatformTakesNoNameFromTheCodeThatIsBuilt(t *testing.T) {
	for file, want := range map[string][]string{"a/a_windows.go": nil, "a/tagged.go": {"File.Close"}} {
		root := write(t, map[string]string{
			"go.mod": "module m\n", "a/a.go": "package a\n\nimport \"os\"\n\ntype File struct{ *os.File }\n\nfunc Open() *File { return nil }\n",
			file:     map[bool]string{true: "//go:build enterprise\n\n"}[file == "a/tagged.go"] + "package a\n\nfunc (*File) Lock() {}\n",
			"b/b.go": "package b\n\nimport \"m/a\"\n\nfunc B() { a.Open().Close() }\n",
		})

		reading := source.Read(find(t, root))

		traits, _ := reading.Project.Traits(coupling.Package{ImportPath: "m/a", ModulePath: "m"})
		if !slices.Equal(traits.Unfound.Names, want) || (len(reading.Missing) > 0) != (want != nil) || reading.TypeErrors != nil {
			t.Errorf("beside %s the names that were not found are %q, told as %+v, with the errors %+v, want %q and no error",
				file, traits.Unfound.Names, reading.Missing, reading.TypeErrors, want)
		}
	}
}
