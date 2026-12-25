package source_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestTheModulesOfAProjectAreTheDirectoriesWithAGoModAtOrBelowIt(t *testing.T) {
	root := writeModules(t, map[string]string{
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
	root := writeModules(t, map[string]string{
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
	root := filepath.Join(writeModules(t, map[string]string{"testdata/go.mod": "module example.com/a\n"}), "testdata")

	if got := modules(t, root, find(t, root)); !slices.Equal(got, []string{"example.com/a in ."}) {
		t.Errorf("the modules are %q, want the one of the analyzed directory", got)
	}
}

func TestASymbolicLinkToADirectoryIsNotFollowed(t *testing.T) {
	outside := writeModules(t, map[string]string{"go.mod": "module example.com/outside\n", "x.go": "package x\n"})
	root := writeModules(t, map[string]string{"go.mod": "module example.com/a\n"})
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
			root := writeModules(t, map[string]string{"go.mod": goMod})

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

	if !errors.Is(err, source.ErrNoModule) || err.Error() != root+" is not in a Go module" {
		t.Errorf("the error is %v, want only that %s is not in a Go module", err, root)
	}
}

func TestAListOfNamesIsCutAfterTheFifth(t *testing.T) {
	names := []string{"e", "a", "c", "b", "d", "g", "f"}
	for count, want := range map[int]string{0: "", 1: "e", 5: "e, a, c, b, d", 6: "e, a, c, b, d and 1 more", 7: "e, a, c, b, d and 2 more"} {
		if got := source.FirstNames(names[:count]); got != want {
			t.Errorf("of %d names the first are %q, want %q", count, got, want)
		}
	}
}

func TestTheErrorOfAPathInNoModuleNamesWhatCouldNotBeReadBelowIt(t *testing.T) {
	for name, test := range map[string]struct {
		closes []string
		says   string
	}{
		"a go.mod":            {[]string{"b/go.mod"}, "1 directory or go.mod could not be read (b/go.mod)"},
		"a directory":         {[]string{"b"}, "1 directory or go.mod could not be read (b)"},
		"more than it writes": {[]string{"1", "2", "3/deep", "4", "5", "6", "b"}, "7 directories or go.mod files could not be read (1, 2, 3/deep, 4, 5 and 2 more)"},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"a/a.go": "package a\n", "b/go.mod": "module example.com/b\n", "b/b.go": "package b\n",
				"1/x.go": "", "2/x.go": "", "3/deep/x.go": "", "4/x.go": "", "5/x.go": "", "6/x.go": "",
			})
			for _, each := range test.closes {
				closeTo(t, filepath.Join(root, filepath.FromSlash(each)))
			}

			_, err := source.Find(root, nil)

			want := root + " is not in a Go module; " + test.says + ", and a module may be there"
			if !errors.Is(err, source.ErrNoModule) || err.Error() != want {
				t.Errorf("the error is %v, want %q", err, want)
			}
		})
	}
}

func TestAGoModWithNoModulePathAboveWhatCouldNotBeReadIsAnErrorThatNamesBoth(t *testing.T) {
	root := write(t, map[string]string{"go.mod": "", "b/go.mod": "module example.com/b\n"})
	closeTo(t, filepath.Join(root, "b"))

	_, err := source.Find(root, nil)

	want := filepath.Join(root, "go.mod") + " declares no module path; 1 directory or go.mod could not be read (b), and a module may be there"
	if err == nil || err.Error() != want {
		t.Errorf("the error is %v, want %q", err, want)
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

func TestTheGoModOfTheAnalyzedDirectoryThatCannotBeReadIsAnErrorInPlainWords(t *testing.T) {
	for name, analyzed := range map[string]string{"in it": ".", "above it": "a/b"} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module example.com/a\n", "a/b/b.go": "package b\n", "a/b/c/go.mod": "module example.com/c\n", "a/b/c/c.go": "package c\n",
			})
			goMod := filepath.Join(root, "go.mod")
			closeTo(t, goMod)

			_, err := source.Find(filepath.Join(root, filepath.FromSlash(analyzed)), nil)

			if !errors.Is(err, fs.ErrPermission) || !strings.HasPrefix(err.Error(), goMod+" cannot be read: ") || strings.Contains(err.Error(), "open") {
				t.Errorf("the error is %v, want one that says that %s cannot be read, with no name of a system call", err, goMod)
			}
		})
	}
}

func TestADirectoryWhoseGoModCannotBeReadIsPassedOverAndTheFileIsTold(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module example.com/a\n", "a/a.go": "package a\n", "b/go.mod": "module example.com/b\n", "b/b.go": "package b\n",
		"b/below/below.go": "package below\n", "b/inner/go.mod": "module example.com/inner\n", "b/inner/i.go": "package inner\n", "z/z.go": "package z\n",
	})
	goMod := filepath.Join(root, "b", "go.mod")
	closeTo(t, goMod)

	project := find(t, root)

	want := []string{"example.com/a/a: a in a of example.com/a: a.go", "example.com/a/z: z in z of example.com/a: z.go"}
	if got := packages(t, root, project); !slices.Equal(got, want) || len(project.LeftOut) != 0 {
		t.Errorf("the packages are %q and the files left out %v, want %q and none", got, project.LeftOut, want)
	}
	if !slices.Equal(project.Closed, []string{goMod}) {
		t.Errorf("what could not be read is %q, want %s", project.Closed, goMod)
	}
}

func TestALinkNamedGoModThatLeadsNowhereMakesNoModule(t *testing.T) {
	root := write(t, map[string]string{"go.mod": "module example.com/a\n", "b/b.go": "package b\n"})
	link(t, root, "b/go.mod", "missing")

	project := find(t, root)

	want := []string{"example.com/a/b: b in b of example.com/a: b.go"}
	if got := packages(t, root, project); !slices.Equal(got, want) || len(project.Closed) != 0 {
		t.Errorf("the packages are %q and what could not be read %q, want %q and none", got, project.Closed, want)
	}
}

func TestADirectoryThatCannotBeReadIsToldAndPassedOver(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module example.com/a\n", "a/a.go": "package a\n", "data/db/db.go": "package db\n", "data/x.go": "package x\n",
		"other/deep/deep.go": "package deep\n", "z/z.go": "package z\n",
	})
	closed := []string{filepath.Join(root, "data"), filepath.Join(root, "other", "deep")}
	for _, each := range closed {
		closeTo(t, each)
	}

	project := find(t, root)

	want := []string{"example.com/a/a: a in a of example.com/a: a.go", "example.com/a/z: z in z of example.com/a: z.go"}
	if got := packages(t, root, project); !slices.Equal(got, want) || len(project.LeftOut) != 0 {
		t.Errorf("the packages are %q and the files left out %v, want %q and none", got, project.LeftOut, want)
	}
	if !slices.Equal(project.Closed, closed) {
		t.Errorf("the directories that could not be read are %q, want %q", project.Closed, closed)
	}
}

func TestTheAnalyzedDirectoryThatCannotBeReadIsAnErrorInPlainWords(t *testing.T) {
	root := write(t, map[string]string{"go.mod": "module example.com/a\n"})
	closeTo(t, root)

	_, err := source.Find(root, nil)

	if !errors.Is(err, fs.ErrPermission) || !strings.HasPrefix(err.Error(), root+" cannot be read: ") || strings.Contains(err.Error(), "open") {
		t.Errorf("the error is %v, want one that says that %s cannot be read, with no name of a system call", err, root)
	}
}

func TestADirectoryNamedGoModMakesNoModule(t *testing.T) {
	root := write(t, map[string]string{"go.mod": "module example.com/a\n", "b/go.mod/x.go": "package x\n"})

	if got := modules(t, root, find(t, root)); !slices.Equal(got, []string{"example.com/a in ."}) {
		t.Errorf("the modules are %q, want only the one with a file go.mod", got)
	}
}

func TestADirectoryInsideAModuleWithModulesBelowItGivesThePackagesOfAllOfThem(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":                   "module example.com/a\n",
		"a.go":                     "package a\n",
		"pkg/storage/sql/sql.go":   "package sql\n",
		"pkg/storage/proxy/go.mod": "module example.com/proxy\n",
		"pkg/storage/proxy/p.go":   "package proxy\n",
		"pkg/storage/z/z.go":       "package z\n",
	})

	project := find(t, filepath.Join(root, "pkg", "storage"))

	want := []string{
		"example.com/proxy: proxy in pkg/storage/proxy of example.com/proxy: p.go",
		"example.com/a/pkg/storage/sql: sql in pkg/storage/sql of example.com/a: sql.go",
		"example.com/a/pkg/storage/z: z in pkg/storage/z of example.com/a: z.go",
	}
	if got := packages(t, root, project); !slices.Equal(got, want) || len(project.LeftOut) != 0 {
		t.Errorf("the packages are %q and the files left out %+v, want %q and none", got, project.LeftOut, want)
	}
	if got, want := modules(t, root, project), []string{"example.com/a in .", "example.com/proxy in pkg/storage/proxy"}; !slices.Equal(got, want) || !project.Partial {
		t.Errorf("the modules are %q, partial %t, want %q, partial", got, project.Partial, want)
	}
}

func TestAModuleThatHoldsNoPackageOfTheAnswerIsNotOfTheProject(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":                 "module example.com/a\n",
		"a.go":                   "package a\n",
		"tools/lint/go.mod":      "module example.com/lint\n",
		"tools/lint/lint.go":     "package lint\n",
		"tools/pinned/go.mod":    "module example.com/pinned\n",
		"tools/pinned/pinned.go": "//go:build tools\n\npackage pinned\n",
	})

	project := find(t, filepath.Join(root, "tools"))

	if got := modules(t, root, project); !slices.Equal(got, []string{"example.com/lint in tools/lint"}) || project.Partial {
		t.Errorf("the modules are %q, partial %t, want only the one with a package, whole", got, project.Partial)
	}
}

func TestTheFilesThatAreInNoModuleOfTheProjectAreTold(t *testing.T) {
	root := write(t, map[string]string{
		"a/script.go":         "package main\n",
		"a/script_test.go":    "package main\n",
		"a/tool/go.mod":       "module example.com/tool\n",
		"a/tool/tool.go":      "package tool\n",
		"a/tool/skip/go.mod":  "",
		"a/tool/skip/x/x.go":  "package x\n",
		"a/tool/skip/y/y.txt": "",
	})

	project := find(t, filepath.Join(root, "a"))

	if got := modules(t, root, project); !slices.Equal(got, []string{"example.com/tool in a/tool"}) || project.Partial {
		t.Errorf("the modules are %q, partial %t, want only the one below the directory, whole", got, project.Partial)
	}
	if got := packages(t, root, project); !slices.Equal(got, []string{"example.com/tool: tool in a/tool of example.com/tool: tool.go"}) {
		t.Errorf("the packages are %q, want only the one of the module", got)
	}
	reason := ": " + string(source.OutsideModules)
	want := []string{"a/script.go" + reason, "a/script_test.go" + reason, "a/tool/skip/x/x.go" + reason}
	if got := leftOut(t, root, project); !slices.Equal(got, want) {
		t.Errorf("the files left out are %q, want %q", got, want)
	}
}

func TestAGoModThatDeclaresNoPathDoesNotStopTheReadingOfTheModulesBelowIt(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":         "",
		"a/script.go":    "package main\n",
		"a/tool/go.mod":  "module example.com/tool\n",
		"a/tool/tool.go": "package tool\n",
	})

	for _, analyzed := range []string{root, filepath.Join(root, "a")} {
		project := find(t, analyzed)

		if got := modules(t, root, project); !slices.Equal(got, []string{"example.com/tool in a/tool"}) || project.Partial {
			t.Errorf("the modules of %s are %q, partial %t, want the one that declares a path, whole", analyzed, got, project.Partial)
		}
		if got := leftOut(t, root, project); !slices.Equal(got, []string{"a/script.go: " + string(source.OutsideModules)}) {
			t.Errorf("the files of %s left out are %q, want the one in no module", analyzed, got)
		}
	}
}

func TestADirectoryWithAGoModThatDeclaresNoPathIsNotOfTheModuleAboveIt(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":               "module example.com/a\n",
		"a/a.go":               "package a\n",
		"a/separate/go.mod":    "",
		"a/separate/file.go":   "package separate\n",
		"a/separate/b/file.go": "package b\n",
	})

	project := find(t, filepath.Join(root, "a"))

	if got := packages(t, root, project); !slices.Equal(got, []string{"example.com/a/a: a in a of example.com/a: a.go"}) || !project.Partial {
		t.Errorf("the packages are %q, partial %t, want only the one of the module above, partial", got, project.Partial)
	}
	reason := ": " + string(source.OutsideModules)
	if got, want := leftOut(t, root, project), []string{"a/separate/file.go" + reason, "a/separate/b/file.go" + reason}; !slices.Equal(got, want) {
		t.Errorf("the files left out are %q, want %q", got, want)
	}
}

func TestTheModuleThatHoldsTheAnalyzedDirectoryIsToldWithOrWithoutAPackage(t *testing.T) {
	root := write(t, map[string]string{
		"whole/go.mod":           "module example.com/whole\n",
		"whole/a/a.go":           "package a\n",
		"whole/docs/x.txt":       "",
		"above/go.mod":           "module example.com/above\n",
		"above/below/go.mod":     "module example.com/below\n",
		"above/below/b.go":       "package below\n",
		"tests/go.mod":           "module example.com/tests\n",
		"tests/a_test.go":        "package tests\n",
		"none/below/go.mod":      "module example.com/below\n",
		"none/below/b.go":        "package below\n",
		"unnamed/go.mod":         "",
		"unnamed/below/go.mod":   "module example.com/below\n",
		"unnamed/below/below.go": "package below\n",
	})
	for analyzed, want := range map[string]string{
		"whole":       "example.com/whole in whole",
		"whole/a":     "example.com/whole in whole",
		"whole/docs":  "example.com/whole in whole",
		"above":       "example.com/above in above",
		"above/below": "example.com/below in above/below",
		"tests":       "example.com/tests in tests",
		"none":        "",
		"unnamed":     "",
	} {
		module := find(t, filepath.Join(root, filepath.FromSlash(analyzed))).Enclosing

		got := ""
		if module != (source.Module{}) {
			got = module.Path + " in " + from(t, root, module.Dir)
		}
		if got != want {
			t.Errorf("%s is in %q, want %q", analyzed, got, want)
		}
	}
}

func TestAnImportPathBelongsToTheModuleWithTheLongestPathThatHoldsIt(t *testing.T) {
	root := writeModules(t, map[string]string{
		"go.mod":       "module example.com/a\n",
		"api/go.mod":   "module example.com/a/api\n",
		"other/go.mod": "module example.com/other/v2\n",
		"z/go.mod":     "module example.com/other\n",
	})
	project := find(t, root)

	for importPath, want := range map[string]string{
		"example.com/a":            "example.com/a",
		"example.com/a/x":          "example.com/a",
		"example.com/ab/x":         "",
		"example.com/ab":           "",
		"example.com/a/api":        "example.com/a/api",
		"example.com/a/api/v1":     "example.com/a/api",
		"example.com/a/apis":       "example.com/a",
		"example.com/other/v2/sql": "example.com/other/v2",
		"example.com/other":        "example.com/other",
		"example.com":              "",
		"fmt":                      "",
		"":                         "",
	} {
		module, ok := project.ModuleOf(importPath)

		if module.Path != want || ok != (want != "") {
			t.Errorf("%q belongs to %q, %t, want %q", importPath, module.Path, ok, want)
		}
	}
}

func find(t *testing.T, path string) *source.Discovery {
	t.Helper()
	project, err := source.Find(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func modules(t *testing.T, root string, project *source.Discovery) []string {
	t.Helper()
	var lines []string
	for _, each := range project.Modules {
		lines = append(lines, each.Path+" in "+from(t, root, each.Dir))
	}
	return lines
}

// leavingOut is the rule of a caller that leaves out each file with one of these names.
func leavingOut(names ...string) func(file string) bool {
	return func(file string) bool {
		return slices.Contains(names, file[strings.LastIndexAny(file, `/\`)+1:])
	}
}

// Find gives the rule the paths as the system writes them, and a rule that reads only one of the two ways leaves out nothing
// on the other system, where the test then reads the file and says something else.
func TestARuleOfTheTestsLeavesOutAFileOnEverySystem(t *testing.T) {
	for file, want := range map[string]bool{
		`/home/me/shop/kit/left.go`: true, `C:\Users\me\shop\kit\left.go`: true, `C:/Users/me/shop\kit\left.go`: true, "left.go": true,
		`/home/me/shop/kit/not-left.go`: false, `C:\Users\me\shop\kit\not-left.go`: false, `C:\Users\left.go\kit.go`: false, `/home/left.go/kit.go`: false,
	} {
		if got := leavingOut("left.go")(file); got != want {
			t.Errorf("%s is left out: %t, want %t", file, got, want)
		}
	}
}

func TestTheNameOfADirectoryNeverBreaksTheLineOfAnError(t *testing.T) {
	names := []string{"turned\u202e"}
	if runtime.GOOS != "windows" { // which takes no line break in a name
		names = append(names, "line\nbreak")
	}
	for _, name := range names {
		t.Run(strconv.Quote(name), func(t *testing.T) {
			directory := filepath.Join(write(t, map[string]string{name + "/file": "", name + "/shop/go.mod": "module example.com/shop\n"}), name)
			find := func(path string) error {
				_, err := source.Find(path, func(string) bool { return false })
				return err
			}
			wantInOneLine := func(err error, path, says string) {
				t.Helper()
				want := strconv.Quote(filepath.FromSlash(name + path))[1:] + says // after a directory that a system may write in two ways
				if err == nil || !strings.Contains(err.Error(), want) || strings.ContainsAny(err.Error(), "\n\u202e") {
					t.Errorf("the error is %q, want %s in one line", err, want)
				}
			}
			_, inNone := source.NearestModule(directory)
			wantInOneLine(inNone, "", " is ")
			wantInOneLine(find(filepath.Join(directory, "file")), "/file", " is not a directory")
			closeTo(t, filepath.Join(directory, "shop", "go.mod")) // the last, as it ends the test on a system that does not close a file
			wantInOneLine(find(filepath.Join(directory, "shop")), "/shop/go.mod", " cannot be read")
		})
	}
	if got, want := source.FirstNames([]string{"a\nb", "c"}), `"a\nb", c`; got != want {
		t.Errorf("the names are %q, want %q", got, want)
	}
}
