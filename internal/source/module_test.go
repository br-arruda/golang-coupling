package source_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestTheModulesOfAProjectAreTheDirectoriesWithAGoModAtOrBelowIt(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":            "module example.com/a\n\ngo 1.27.0\n",
		"tools/lint/go.mod": "module example.com/lint\n",
		"api/go.mod":        "module example.com/a/api\n",
	})

	project := find(t, root)

	want := []string{"example.com/a in .", "example.com/a/api in api", "example.com/lint in tools/lint"}
	if got := modules(t, root, project); !slices.Equal(got, want) {
		t.Errorf("the modules are %q, want %q", got, want)
	}
}

func TestTheDirectoriesThatAreNoPartOfAProjectAreNotWalked(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":                 "module example.com/a\n",
		"vendor/x/go.mod":        "module example.com/vendored\n",
		"b/testdata/go.mod":      "module example.com/data\n",
		".cache/go.mod":          "module example.com/hidden\n",
		"b/_old/go.mod":          "module example.com/old\n",
		"vendors/testdata2/a.go": "package a\n",
		"b/c_/d.e/go.mod":        "module example.com/kept\n",
	})

	project := find(t, root)

	want := []string{"example.com/a in .", "example.com/kept in b/c_/d.e"}
	if got := modules(t, root, project); !slices.Equal(got, want) {
		t.Errorf("the modules are %q, want %q", got, want)
	}
}

func TestTheAnalyzedDirectoryIsWalkedWhateverItsName(t *testing.T) {
	root := filepath.Join(write(t, map[string]string{"testdata/go.mod": "module example.com/a\n"}), "testdata")

	if got := modules(t, root, find(t, root)); !slices.Equal(got, []string{"example.com/a in ."}) {
		t.Errorf("the modules are %q, want the one of the analyzed directory", got)
	}
}

func TestASymbolicLinkToADirectoryIsNotFollowed(t *testing.T) {
	outside := write(t, map[string]string{"go.mod": "module example.com/outside\n", "x.go": "package x\n"})
	root := write(t, map[string]string{"go.mod": "module example.com/a\n"})
	link(t, root, "linked", "../"+filepath.Base(outside))
	link(t, root, "linked.go", "../"+filepath.Base(outside))

	project := find(t, root)

	if got := modules(t, root, project); !slices.Equal(got, []string{"example.com/a in ."}) {
		t.Errorf("the modules are %q, want only the one that is not behind the link", got)
	}
}

func TestTheModulePathIsTheOneThatTheGoModDeclares(t *testing.T) {
	for name, goMod := range map[string]string{
		"plain":                 "module example.com/a\n",
		"after a comment":       "// module example.com/old\n\nmodule example.com/a // the new name\n",
		"after other lines":     "go 1.27.0\r\nmodule example.com/a\r\n",
		"quoted":                "module \"example.com/a\"\n",
		"quoted, a comment":     "module \"example.com/a\"// a comment\n",
		"in a raw string":       "module `example.com/a`\n",
		"in a block":            "module (\n\t// a comment\n\texample.com/a\n)\n",
		"in a block, no spaces": "module(\n\texample.com/a\n)\n",
		"with no last newline":  "\tmodule\texample.com/a",
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{"go.mod": goMod})

			if got := modules(t, root, find(t, root)); !slices.Equal(got, []string{"example.com/a in ."}) {
				t.Errorf("the modules are %q, want example.com/a", got)
			}
		})
	}
}

func TestAGoModWithNoModulePathIsAnErrorThatNamesIt(t *testing.T) {
	for _, goMod := range []string{"", "go 1.27.0\n", "module\n", "module \"example.com/a\n", "module (\n"} {
		root := write(t, map[string]string{"go.mod": goMod})

		_, err := source.Find(root, nil)

		if err == nil || !strings.Contains(err.Error(), filepath.Join(root, "go.mod")) {
			t.Errorf("%q gave the error %v, want one that names the file", goMod, err)
		}
	}
}

func TestAPathThatIsInNoGoModuleIsAnErrorThatSaysSo(t *testing.T) {
	root := write(t, map[string]string{"a/a.go": "package a\n"})

	_, err := source.Find(root, nil)

	if !errors.Is(err, source.ErrNoModule) || !strings.Contains(err.Error(), root+" is not in a Go module") {
		t.Errorf("the error is %v, want one that says that %s is not in a Go module", err, root)
	}
}

func TestAPathThatIsNoDirectoryIsAnError(t *testing.T) {
	root := write(t, map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n"})

	for _, name := range []string{"a.go", "missing"} {
		path := filepath.Join(root, name)

		_, err := source.Find(path, nil)

		if err == nil || errors.Is(err, source.ErrNoModule) || !strings.Contains(err.Error(), path) {
			t.Errorf("the error of %s is %v, want one that names it", name, err)
		}
	}
}

func find(t *testing.T, path string) *source.Project {
	t.Helper()
	project, err := source.Find(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func modules(t *testing.T, root string, project *source.Project) []string {
	t.Helper()
	var lines []string
	for _, each := range project.Modules {
		lines = append(lines, each.Path+" in "+from(t, root, each.Dir))
	}
	return lines
}
