package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

var workspace = filepath.Join("testdata", "workspace")

func TestAllListsEveryPackageThatUsesAnOutsideModule(t *testing.T) {
	const last = "./internal/backup, ./internal/report\n"

	if first := succeed(t, "--deps", workspace); strings.Contains(first, last) || !strings.Contains(first, "./internal/backup and 1 more — see --all\n") {
		t.Errorf("without --all the command prints\n%s\nwant five packages and how many more there are", first)
	}
	if all := succeed(t, "--deps", "--all", workspace); !strings.Contains(all, last) || strings.Contains(all, "see --all") {
		t.Errorf("with --all the command prints\n%s\nwant every package", all)
	}
}

func TestTheDependenciesAreTheSameInTheirDocumentAndInTheOneOfTheWholeAnalysis(t *testing.T) {
	dependencies := func(args ...string) string {
		var document map[string]json.RawMessage
		if err := json.Unmarshal([]byte(succeed(t, append(args, "--json", workspace)...)), &document); err != nil {
			t.Fatal(err)
		}
		return string(document["external_dependencies"])
	}

	alone, whole := dependencies("--deps"), dependencies("--no-git")

	if alone != whole || !strings.Contains(alone, `"total_modules": 4`) {
		t.Errorf("alone they are\n%s\nand in the whole analysis\n%s\nwant the same, with 4 modules", alone, whole)
	}
}

func TestAModuleImportedWithADotIsListed(t *testing.T) {
	design := func(imports, code string) string {
		return projectOf(t, map[string]string{
			"go.mod":           "module example.com/calc\n\nrequire (\n\tgoa.design/goa/v3 v3.19.1\n\texample.org/flags v1.0.5\n)\n",
			"design/design.go": "package design\n\nimport (\n" + imports + ")\n\n" + code,
		})
	}
	const (
		goa   = "\t. \"goa.design/goa/v3/dsl\"\n"
		named = "goa.design/goa/v3 (version: v3.19.1; 1 package (100%), 2 references, dominant: Contract)\n"
	)
	for name, test := range map[string]struct{ root, want string }{
		"alone": {design(goa, "var Service = API(\"calc\", func() { Title(\"Calc\") })\n"), "External modules: 1  Direct references: 2\n"},
		"beside another": {design(goa+"\t\"example.org/flags\"\n", "var Service = API(\"calc\", func() { Title(\"Calc\") })\n\nvar Flags = flags.New()\n"),
			"External modules: 2  Direct references: 3\n"},
		"when its names may be of another": {design(goa+"\t. \"example.org/flags\"\n", "var Service = API(New())\n"), "2 names that stand alone in 1 file (design/design.go) " +
			"could not be tied to its package nor to an import with a dot, so the references through them are missing; "},
	} {
		printed := succeed(t, "--deps", test.root)

		isNamed := strings.Contains(printed, named) || strings.Contains(printed, strings.Replace(named, "2 references", "1 reference", 1))
		if !isNamed || !strings.Contains(printed, test.want) {
			t.Errorf("%s: --deps printed\n%s\nwant the module goa.design/goa/v3 and\n%s", name, printed, test.want)
		}
	}
}

func TestAnImportWhoseNamesCouldNotBeTiedStillTellsThePackageAndItsModule(t *testing.T) {
	unsure := projectOf(t, map[string]string{
		"go.mod": "module example.com/a\n\nrequire (\n\texample.org/one v1.1.0\n\texample.org/two v1.2.0\n)\n",
		"a.go":   "package a\n\nimport (\n\t\"example.org/one\"\n\t\"example.org/two\"\n)\n\nvar x, y = foo.New(), bar.New()\n",
	})
	lacking := projectOf(t, map[string]string{
		".coupling.toml": "[analysis]\nexclude = ['b/new.go']\n",
		"go.mod":         "module example.com/a\n",
		"a/a.go":         "package a\n\nimport \"example.com/a/b\"\n\nvar x = b.New()\n",
		"b/b.go":         "package b\n",
		"b/new.go":       "package b\n\nfunc New() int { return 1 }\n",
	})
	for _, test := range []struct {
		args []string
		want []string
	}{
		{[]string{"--deps", unsure}, []string{
			"External modules: 2  Direct references: 2\n",
			"1. example.org/one (version: v1.1.0; 1 package (100%), 1 reference, dominant: Contract)\n",
			"2. example.org/two (version: v1.2.0; 1 package (100%), 1 reference, dominant: Contract)\n",
			"  - 2 names of packages in 1 file (a.go) could not be tied to one of its imports, so the references through them are missing; ",
		}},
		{[]string{"--impact", "b", lacking}, []string{"./a"}},
		{[]string{"--summary", lacking}, []string{
			"  - 1 name in 1 file (a/a.go) could not be found in what was read of the package of the project that may declare it, so the references through it are missing, but for the writes of a variable; " +
				"an import left with none is told as one Contract reference with no name, which says only that the package is used.\n",
		}},
	} {
		printed := succeed(t, test.args...)

		for _, want := range test.want {
			if !strings.Contains(printed, want) {
				t.Errorf("golang-coupling %v printed\n%s\nwant it to contain\n%s", test.args, printed, want)
			}
		}
	}
}

// The path of a package may have the name of another one in it, as "kit-tools" has the one of "go-x" here.
func TestTheReferencesToAModuleAreThoseOfTheNamesThatAreCertainlyOfIt(t *testing.T) {
	const (
		module = "module example.com/a\n\nrequire (\n\texample.org/go-x v1.1.0\n\texample.org/kit-tools v1.2.0\n)\n"
		both   = "package a\n\nimport (\n\t\"example.org/go-x\"\n\t\"example.org/kit-tools\"\n)\n\nfunc F(kit.T) { kit.Do(); kit.Do(); odd.Run() }\n"
		one    = "package a\n\nimport \"example.org/go-x\"\n\nfunc G() { kit.Do() }\n"
	)
	for name, test := range map[string]struct {
		files map[string]string
		want  []string
		noted bool
	}{
		"when nothing tells": {map[string]string{"a.go": both}, []string{
			"example.org/go-x (version: v1.1.0; 1 package (100%), 1 reference, dominant: Contract)\n",
			"example.org/kit-tools (version: v1.2.0; 1 package (100%), 1 reference, dominant: Contract)\n",
		}, true},
		"when another file tells": {map[string]string{"a.go": both, "b.go": one}, []string{
			"example.org/go-x (version: v1.1.0; 1 package (100%), 4 references, dominant: Contract)\n",
			"example.org/kit-tools (version: v1.2.0; 1 package (100%), 1 reference, dominant: Contract)\n",
		}, false},
	} {
		test.files["go.mod"] = module

		printed := succeed(t, "--deps", projectOf(t, test.files))

		for _, want := range test.want {
			if !strings.Contains(printed, want) {
				t.Errorf("%s: --deps printed\n%s\nwant it to contain\n%s", name, printed, want)
			}
		}
		if isNoted := strings.Contains(printed, "2 names of packages in 1 file (a.go) could not be tied to one of its imports"); isNoted != test.noted {
			t.Errorf("%s: --deps printed\n%s\nwant the note of the names that are of no certain import: %t", name, printed, test.noted)
		}
	}
}
