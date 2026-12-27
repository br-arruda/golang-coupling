package source_test

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// testImportsIn are the packages that the tests of each package of a project import, by import path.
func testImportsIn(project *coupling.Project) map[string][]string {
	imports := map[string][]string{}
	for _, pkg := range project.Packages() {
		for _, imported := range project.TestImports(pkg) {
			imports[pkg.ImportPath] = append(imports[pkg.ImportPath], imported.ImportPath)
		}
	}
	return imports
}

func TestThePackagesOfTheProjectThatTheTestsOfAPackageImportAreRead(t *testing.T) {
	const kit, store = "example.com/a/kit", "example.com/a/store"
	for name, test := range map[string]struct {
		file, content string
		want          []string
	}{
		"by a test of the package":     {"p/p_test.go", "package p\n\nimport \"example.com/a/kit\"\n", []string{kit}},
		"by a test of its twin":        {"p/p_test.go", "package p_test\n\nimport \"example.com/a/kit\"\n", []string{kit}},
		"by one for another platform":  {"p/p_windows_test.go", "package p\n\nimport \"example.com/a/kit\"\n", []string{kit}},
		"by one with a constraint":     {"p/p_test.go", "//go:build integration\n\npackage p\n\nimport \"example.com/a/kit\"\n", []string{kit}},
		"with any name":                {"p/p_test.go", "package p\n\nimport (\n\t. \"example.com/a/kit\"\n\t_ \"example.com/a/store\"\n)\n", []string{kit, store}},
		"of another module":            {"p/p_test.go", "package p\n\nimport \"example.com/tool\"\n", []string{"example.com/tool"}},
		"with an error after them":     {"p/p_test.go", "package p\n\nimport \"example.com/a/kit\"\n\nvar = 1\n", []string{kit}},
		"not the package itself":       {"p/p_test.go", "package p_test\n\nimport \"example.com/a/p\"\n", nil},
		"nor one outside the project":  {"p/p_test.go", "package p\n\nimport (\n\t\"testing\"\n\t\"example.org/x\"\n)\n", nil},
		"nor one that was not found":   {"p/p_test.go", "package p\n\nimport \"example.com/a/gone\"\n", nil},
		"nor of a file with an error":  {"p/p_test.go", "package p\n\nimport \"example.com/a/kit\"\n\nimport 1\n", nil},
		"nor of a file with no clause": {"p/p_test.go", "", nil},
		"nor of a directory below":     {"p/below/p_test.go", "package below\n\nimport \"example.com/a/kit\"\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module example.com/a\n", "p/p.go": "package p\n", "kit/kit.go": "package kit\n",
				"store/store.go": "package store\n", "tool/go.mod": "module example.com/tool\n", "tool/tool.go": "package tool\n",
				test.file: test.content,
			})

			want := map[string][]string{}
			if test.want != nil {
				want["example.com/a/p"] = test.want
			}
			if got := testImportsIn(source.Read(find(t, root)).Project); !reflect.DeepEqual(got, want) {
				t.Errorf("the tests import %v, want %v", got, want)
			}
		})
	}
}

func TestATestFileGivesNothingButWhatItImports(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/a\n", "p/p.go": "package p\n", "kit/kit.go": "package kit\n\nvar X int\n"}
	without := source.Read(find(t, write(t, files)))
	files["p/p_test.go"] = "package p\n\nimport (\n\t\"fmt\"\n\t\"example.com/a/kit\"\n)\n\nfunc f() { kit.X = 1; fmt.Println() }\n\nvar y undeclared\n"
	files["p/wrong_test.go"] = "package p\n\nimport 1\n"

	root := write(t, files)
	got := source.Read(find(t, root))

	if couplings := got.Project.Couplings(); len(couplings) != 0 {
		t.Errorf("the couplings are %v, want none", couplings)
	}
	pkg := coupling.Package{ImportPath: "example.com/a/p", ModulePath: "example.com/a"}
	if traits, _ := got.Project.Traits(pkg); !reflect.DeepEqual(traits, coupling.Traits{Directory: filepath.Join(root, "p"), ReadWhole: true}) {
		t.Errorf("the package has %+v, want nothing of its tests", traits)
	}
	if !slices.Equal(got.Unparsed, without.Unparsed) || !slices.Equal(got.TypeErrors, without.TypeErrors) || got.OutsideNotRead {
		t.Errorf("the reading tells %+v, want what it tells with no test: %+v", got, without)
	}
}

func TestTheTestFilesAfterOneThatDoesNotParseAreStillRead(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module example.com/a\n", "p/p.go": "package p\n", "kit/kit.go": "package kit\n",
		"p/a_test.go": "package p\n\nimport 1\n",
		"p/b_test.go": "package p\n\nimport \"example.com/a/kit\"\n",
	})

	want := map[string][]string{"example.com/a/p": {"example.com/a/kit"}}
	if got := testImportsIn(source.Read(find(t, root)).Project); !reflect.DeepEqual(got, want) {
		t.Errorf("the tests import %v, want %v", got, want)
	}
}
