package source_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// notParsedIn are the files that say of which modules a project is and that do not parse, and the import paths of its packages.
func notParsedIn(t *testing.T, files map[string]string, excludes func(file string) bool) (notParsed, packages []string) {
	t.Helper()
	root := write(t, files)
	if excludes == nil {
		excludes = func(string) bool { return false }
	}
	leavesOut := func(file string) bool { return excludes(from(t, root, file)) }
	found, err := source.Find(root, leavesOut)
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range found.NotParsed(leavesOut) {
		notParsed = append(notParsed, from(t, root, each))
	}
	for _, each := range found.Packages {
		packages = append(packages, each.ImportPath)
	}
	return notParsed, packages
}

func TestAGoModOrAGoWorkThatGoRefusesIsTold(t *testing.T) {
	const module = "module example.com/a\n"
	for name, test := range map[string]struct {
		goMod, goWork string
		want          []string
	}{
		"a word that is none":            {goMod: module + "\n<<<<<<< HEAD\n", want: []string{"go.mod"}},
		"a string with no end":           {goMod: module + "require \"example.org/x v1.0.0\n", want: []string{"go.mod"}},
		"a block with no end":            {goMod: module + "require (\n\texample.org/x v1.0.0\n", want: []string{"go.mod"}},
		"a require with no version":      {goMod: module + "require example.org/x\n", want: []string{"go.mod"}},
		"a version of another major one": {goMod: module + "require example.org/x/v2 v1.0.0\n", want: []string{"go.mod"}},
		"a replace with no arrow":        {goMod: module + "replace example.org/x ../x\n", want: []string{"go.mod"}},
		"two versions of Go":             {goMod: module + "go 1.24\ngo 1.25\n", want: []string{"go.mod"}},
		"a go.work":                      {goMod: module, goWork: "go 1.24\n\nuse .\n>>>>>>> b\n", want: []string{"go.work"}},
		"both":                           {goMod: module + "x\n", goWork: "use\n", want: []string{"go.mod", "go.work"}},

		"none": {goMod: "// A comment.\nmodule example.com/a // more\n\ngo 1.24.0\n\ntoolchain go1.27.5\n\ngodebug default=go1.21\n\nrequire (\n\texample.org/x v1.0.0 // indirect\n" +
			"\texample.org/y/v2 v2.0.0-20240101000000-abcdefabcdef\n\texample.org/z v3.0.0+incompatible\n)\n\nexclude example.org/x v1.1.0\n\nreplace example.org/x => ../x\n\nretract [v1.0.0, v1.1.0]\n\ntool example.org/x/cmd\n\nignore ./node_modules\n",
			goWork: "go 1.24\n\ntoolchain go1.27.5\n\nuse (\n\t.\n)\n\nreplace example.org/x v1.0.0 => example.org/y v1.0.0\n"},
		"none, for a version that Go would look for": {goMod: module + "require (\n\texample.org/x main\n\texample.org/y/v2 latest\n\texample.org/z v1.2\n)\n"},
	} {
		files := map[string]string{"go.mod": test.goMod, "p/p.go": "package p\n"}
		if test.goWork != "" {
			files["go.work"] = test.goWork
		}
		got, packages := notParsedIn(t, files, nil)
		if !reflect.DeepEqual(got, test.want) || !reflect.DeepEqual(packages, []string{"example.com/a/p"}) {
			t.Errorf("%s: %q do not parse, and the packages are %q; want %q and the one of the module", name, got, packages, test.want)
		}
	}
}

func TestNothingIsGuessedOfAGoModThatDoesNotParse(t *testing.T) {
	const two = "<<<<<<< HEAD\nmodule example.com/zz\n=======\nmodule example.com/a\n>>>>>>> b\n"
	if _, err := source.Find(write(t, map[string]string{"go.mod": two, "p/p.go": "package p\n"}), nil); err == nil || !strings.Contains(err.Error(), "go.mod does not parse: line 1: unknown directive: <<<<<<<") {
		t.Errorf("with two paths in the only go.mod the error is %v, want one that says where it does not parse", err)
	}

	got, packages := notParsedIn(t, map[string]string{"go.mod": "module example.com/b\n", "b.go": "package b\n", "a/go.mod": two, "a/p/p.go": "package p\n"}, nil)
	if !reflect.DeepEqual(got, []string{"a/go.mod"}) || !reflect.DeepEqual(packages, []string{"example.com/b"}) {
		t.Errorf("with two paths in a go.mod below, %q do not parse and the packages are %q; want that one, and none of its packages", got, packages)
	}

	root := write(t, map[string]string{
		"go.mod": "module example.com/a\n\nrequire example.org/x v1.0.0\n\nreplace example.org/x => ./x\n\n<<<<<<< HEAD\n",
		"a.go":   "package a\n\nimport \"example.org/x/y\"\n\nvar _ = y.Y\n",
	})
	if unread := source.Read(find(t, root)).Unread; len(unread) > 0 {
		t.Errorf("what is told as not read is %+v, want nothing by a replace of a file that does not parse", unread)
	}
}

func TestAGoModOfNoCodeOfTheProjectIsNotToldAsNotParsed(t *testing.T) {
	const broken = "module example.com/a/x\nx\n"
	for name, test := range map[string]struct {
		files    map[string]string
		excludes func(file string) bool
	}{
		"in a directory with no code":       {files: map[string]string{"x/go.mod": broken}},
		"beside a test":                     {files: map[string]string{"x/go.mod": broken, "x/x_test.go": "package x\n"}},
		"beside code that is left out":      {files: map[string]string{"x/go.mod": broken, "x/x.go": "package x\n"}, excludes: func(file string) bool { return file == "x/x.go" }},
		"with no path beside a left out":    {files: map[string]string{"x/go.mod": "x\n", "x/x.go": "package x\n"}, excludes: func(file string) bool { return file == "x/x.go" }},
		"below testdata":                    {files: map[string]string{"testdata/x/go.mod": broken, "testdata/x/x.go": "package x\n"}},
		"an empty one, which has no module": {files: map[string]string{"x/go.mod": "", "x/x.go": "package x\n"}},
		"a go.work that is left out":        {files: map[string]string{"x/go.work": "x\n", "x/x.go": "package x\n"}, excludes: func(file string) bool { return filepath.Dir(file) == "x" }},
	} {
		test.files["go.mod"], test.files["a.go"] = "module example.com/a\n", "package a\n"
		if got, _ := notParsedIn(t, test.files, test.excludes); got != nil {
			t.Errorf("%s: %q do not parse, want none told", name, got)
		}
	}
}
