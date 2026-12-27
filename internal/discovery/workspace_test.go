package discovery_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const requiresLog = "\n\nrequire x.io/log v1.2.3\n"

func TestARequirementThatAReplaceOfAGoWorkChangesIsMarked(t *testing.T) {
	replaced := coupling.Requirement{Path: "x.io/log", Version: "v1.2.3", Replaced: true}
	asWritten := coupling.Requirement{Path: "x.io/log", Version: "v1.2.3"}
	for name, test := range map[string]struct {
		file, goWork string
		want         coupling.Requirement
	}{
		"for every version":         {"go.work", "go 1.27\n\nuse ./a\n\nreplace x.io/log => ../log\n", replaced},
		"in blocks":                 {"go.work", "use (\n\t./b\n\t./a // first\n)\nreplace (\n\tx.io/log v1.2.3 => ../log\n)\n", replaced},
		"with a quoted path":        {"go.work", "use \"./a/\"\nreplace x.io/log => ../log\n", replaced},
		"beside the module":         {"a/go.work", "use .\nreplace x.io/log => ../log\n", replaced},
		"below the module":          {"a/deep/go.work", "use ..\nreplace x.io/log => ../log\n", replaced},
		"for another version":       {"go.work", "use ./a\nreplace x.io/log v1.0.0 => ../log\n", asWritten},
		"for another module":        {"go.work", "use ./a\nreplace x.io/sql => ../sql\n", asWritten},
		"that uses another":         {"go.work", "use ./b\nreplace x.io/log => ../log\n", asWritten},
		"with a use that is broken": {"go.work", "use\nreplace x.io/log => ../log\n", asWritten},
		"in a directory left out":   {"testdata/go.work", "use ../a\nreplace x.io/log => ../log\n", asWritten},
	} {
		got, _ := requiredBy(t, map[string]string{
			"a/go.mod": "module example.com/a" + requiresLog, "b/go.mod": "module example.com/b\n", test.file: test.goWork,
		}, "x.io/log")

		if got != test.want {
			t.Errorf("with a go.work %s, it is read as %+v, want %+v", name, got, test.want)
		}
	}
}

func TestAGoWorkThatUsesAModuleByItsWholePathIsReadToo(t *testing.T) {
	root := writeModules(t, map[string]string{"go.mod": "module example.com/a" + requiresLog})
	goWork := "use " + filepath.ToSlash(root) + "\nreplace x.io/log => ../log\n"
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte(goWork), 0o600); err != nil {
		t.Fatal(err)
	}

	got, _ := find(t, root).Requirements().For(coupling.Package{ImportPath: "example.com/a", ModulePath: "example.com/a"}, "x.io/log")

	if !got.Replaced {
		t.Errorf("it is read as %+v, want it replaced", got)
	}
}

func TestAGoWorkAboveTheAnalyzedDirectoryIsNotRead(t *testing.T) {
	root := writeModules(t, map[string]string{
		"go.work": "use ./a\nreplace x.io/log => ../log\n", "a/go.mod": "module example.com/a" + requiresLog,
	})

	got, _ := find(t, filepath.Join(root, "a")).Requirements().For(coupling.Package{ImportPath: "example.com/a", ModulePath: "example.com/a"}, "x.io/log")

	if want := (coupling.Requirement{Path: "x.io/log", Version: "v1.2.3"}); got != want {
		t.Errorf("it is read as %+v, want %+v", got, want)
	}
}
