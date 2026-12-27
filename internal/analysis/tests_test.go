package analysis_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// testsIn tells each candidate in a line with its reasons, and then the other lists.
func testsIn(of *review.Review) string {
	var text strings.Builder
	directories := func(title string, all []review.Neighbour) {
		for _, each := range all {
			_, _ = fmt.Fprintf(&text, "%s %s %s\n", title, each.Directory, each.ImportPath)
		}
	}
	for _, each := range of.Tests.Packages {
		_, _ = fmt.Fprintf(&text, "%s %s from %s:", each.Directory, each.ImportPath, each.Module)
		if each.Changed {
			text.WriteString(" changed")
		}
		for _, used := range each.Uses {
			_, _ = fmt.Fprintf(&text, " uses %s of %s", strings.Join(used.Names, ","), used.Directory)
		}
		for _, imported := range each.Imports {
			text.WriteString(" imports " + imported.Directory)
		}
		if each.OutOfWorkspace {
			text.WriteString(" out of the workspace")
		}
		if each.NotBuilt {
			text.WriteString(" not built")
		}
		text.WriteString("\n")
	}
	for _, each := range of.Tests.Reached {
		_, _ = fmt.Fprintf(&text, "%s %s from %s: %d away", each.Directory, each.ImportPath, each.Module, each.Steps)
		for _, used := range each.MayUse {
			_, _ = fmt.Fprintf(&text, " by %s of %s", strings.Join(used.Names, ","), used.Directory)
		}
		for _, asserted := range each.Asserts {
			_, _ = fmt.Fprintf(&text, ", %s asserts %s of %s", strings.Join(asserted.By, ","), strings.Join(asserted.Names, ","), asserted.Directory)
		}
		if each.NotBuilt {
			text.WriteString(" not built")
		}
		text.WriteString("\n")
	}
	directories("without", of.Tests.Without)
	directories("unread", of.Tests.Unread)
	for _, each := range of.Tests.Files {
		_, _ = fmt.Fprintf(&text, "file %s %s\n", each.Path, each.Change)
	}
	return text.String()
}

func wantTests(t *testing.T, of *review.Review, want string) {
	t.Helper()
	if got := testsIn(of); got != want {
		t.Errorf("the tests are\n%s\nwant\n%s", got, want)
	}
}

const (
	storeOfShop = "package store\n\ntype Store struct{ name string }\n\nfunc Open() *Store { return nil }\n\nfunc (*Store) Close() {}\n\nfunc clean() {}\n"
	aTest       = "import \"testing\"\n\nfunc TestIt(*testing.T) {}\n"
)

// shopWithTests has a package with every tie to store: by its names, by another name, by its tests alone, and none.
func shopWithTests() map[string]string {
	return map[string]string{
		"go.mod":              goModOfShop,
		"store/store.go":      storeOfShop,
		"store/store_test.go": "package store_test\n\nimport _ \"example.com/shop/store\"\n\n" + aTest,
		"web/web.go":          webOfShop + "func Serve(s *store.Store) { s.Close() }\n",
		"web/web_test.go":     "package web\n\n" + aTest,
		"api/api.go":          "package api\n\nimport \"example.com/shop/store\"\n\nvar Opened = store.Open()\n",
		"api/api_test.go":     "package api\n\n" + aTest,
		"cmd/cmd.go":          "package cmd\n\nimport \"example.com/shop/store\"\n\nfunc Run(s *store.Store) { s.Close() }\n",
		"e2e/e2e_test.go":     "package e2e\n\nimport _ \"example.com/shop/store\"\n\n" + aTest,
		"e2e/tagged_test.go":  "//go:build slow\n\npackage e2e\n",
		"slow/slow_test.go":   "//go:build slow\n\npackage slow\n\nimport _ \"example.com/shop/store\"\n",
		"both/a_test.go":      "package both\n",
		"both/b_test.go":      "//go:build slow\n\npackage both\n\nimport _ \"example.com/shop/other\"\n",
		"other/other.go":      "package other\n",
		"other/other_test.go": "package other\n\n" + aTest,
		"tools/go.mod":        "module example.com/tools\n",
		"tools/x/x.go":        "package x\n",
		"tools/x/x_test.go":   "package x\n\nimport _ \"example.com/shop/store\"\n",
	}
}

// The cases are modules of one repository, and one change has what each of them changes.
func TestTheCandidatesOfAChangeHaveTheirReasons(t *testing.T) {
	t.Parallel()
	const (
		changed  = "store example.com/shop/store from .: changed\n"
		imported = "e2e example.com/shop/e2e from .: imports store\nslow example.com/shop/slow from .: imports store not built\n" +
			"tools/x example.com/tools/x from tools: imports store\n"
	)
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"a name that others use": {
			map[string]string{"store/store.go": strings.Replace(storeOfShop, "Close() {}", "Close() error { return nil }", 1)},
			changed + "web example.com/shop/web from .: uses Store.Close of store\n" + imported,
		},
		"the inside of a name that others use": {
			map[string]string{"store/store.go": strings.Replace(storeOfShop, "return nil", "return &Store{}", 1)},
			changed + "api example.com/shop/api from .: uses Open of store\n" + imported,
		},
		"a name that is not visible": {
			map[string]string{"store/store.go": strings.Replace(storeOfShop, "clean() {}", "clean() { _ = 1 }", 1)}, changed + imported,
		},
		"nothing that is declared": {
			map[string]string{"store/store.go": storeOfShop + "\n// The end.\n"}, changed,
		},
		"a name that is gone": {
			map[string]string{"store/store.go": strings.Replace(storeOfShop, "func (*Store) Close() {}\n", "", 1)},
			changed + "web example.com/shop/web from .: uses Store.Close of store\n" + imported,
		},
		"the package is gone": {
			map[string]string{"store/store.go": "", "store/store_test.go": ""},
			"api example.com/shop/api from .: uses Open of store\nweb example.com/shop/web from .: uses Store,Store.Close of store\n" + imported +
				"file store/store_test.go removed\n",
		},
		"a file that does not parse": {
			map[string]string{"store/store.go": "package store\n\nfunc {\n"}, changed + imported,
		},
		"a file for another platform": {
			map[string]string{"store/store_windows.go": "package store\n"}, changed + imported,
		},
		"a file behind a tag": {
			map[string]string{"store/pro.go": "//go:build pro\n\npackage store\n"}, changed + imported,
		},
		"only tests": {
			map[string]string{"web/web_test.go": "package web\n", "web/new_test.go": "package web\n", "api/api_test.go": "", "e2e/tagged_test.go": "package e2e\n"},
			"e2e example.com/shop/e2e from .: changed\nweb example.com/shop/web from .: changed\n" +
				"file api/api_test.go removed\nfile e2e/tagged_test.go \nfile web/new_test.go added\nfile web/web_test.go \n",
		},
		"packages with no test": {
			map[string]string{"cmd/cmd.go": "package cmd\n", "new/new.go": "package fresh\n"},
			"without cmd example.com/shop/cmd\nwithout new example.com/shop/new\n",
		},
		"a package that only a test with a tag imports, beside one that builds": {
			map[string]string{"other/other.go": "package other\n\nfunc New() {}\n"},
			"other example.com/shop/other from .: changed\nboth example.com/shop/both from .: imports other not built\n",
		},
		"no Go file": {map[string]string{"README.md": "More.\n"}, ""},
		"a module below": {
			map[string]string{"tools/x/x.go": "package x\n\nfunc New() {}\n"}, "tools/x example.com/tools/x from tools: changed\n",
		},
		"two that depend on each other's tests": {
			map[string]string{
				"store/store.go": strings.Replace(storeOfShop, "clean() {}", "clean() { _ = 1 }", 1), "tools/x/x.go": "package x\n\nfunc New() {}\n",
			},
			changed + "tools/x example.com/tools/x from tools: changed imports store\n" + strings.Replace(imported, "tools/x example.com/tools/x from tools: imports store\n", "", 1),
		},
	}
	directories := inDirectories(cases)
	before, after := map[string]string{}, map[string]string{}
	for name, test := range cases {
		maps.Copy(before, below(directories[name], shopWithTests()))
		maps.Copy(after, below(directories[name], test.files))
	}

	all, _ := usesAfter(t, before, after)

	told := strings.SplitAfter(testsIn(all), "\n")
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			directory := directories[name]
			var got strings.Builder
			for _, line := range told {
				if strings.Contains(line, directory) {
					_, _ = strings.NewReplacer("from "+directory+":", "from .:", directory+"/", "").WriteString(&got, line)
				}
			}
			if got.String() != test.want {
				t.Errorf("the tests are\n%s\nwant\n%s", got.String(), test.want)
			}
		})
	}
	t.Run("a module below, out of the workspace", func(t *testing.T) { // the workspace is of the whole repository
		got, _ := usesAfter(t, shopWithTests(), map[string]string{"go.work": "use .\n", "tools/x/x.go": "package x\n\nfunc New() {}\n"})

		wantTests(t, got, "tools/x example.com/tools/x from tools: changed out of the workspace\n")
	})
}

func TestATestFileThatWasNotReadIsNoReasonToSayThatThereIsNone(t *testing.T) {
	t.Parallel()
	files := shopWithTests()
	delete(files, "cmd/cmd.go")
	files["store/more_test.go"], files["lib/lib.go"] = "package store\n", "package lib\n"
	repository := repositoryOf(t, files)
	clone := checkoutOf(t, repository, "--sparse")
	git(t, clone, "sparse-checkout", "init", "--no-cone") // git 2.34 takes this option of "set" for a pattern
	git(t, clone, "sparse-checkout", "set", "/go.mod", "/store/*", "!/store/*_test.go", "/lib/", "/web/")
	write(t, filepath.Join(clone, "store", "store.go"), strings.Replace(storeOfShop, "Close() {}", "Close() error { return nil }", 1))
	write(t, filepath.Join(clone, "lib", "lib.go"), "package lib\n\nfunc New() {}\n")

	wantTests(t, reviewOf(t, clone, "HEAD"), "web example.com/shop/web from .: uses Store.Close of store\nwithout lib example.com/shop/lib\nunread store example.com/shop/store\n")

	write(t, filepath.Join(repository, ".coupling.toml"), "[analysis]\nexclude = ['store/*_test.go', 'web/**', 'slow/**']\n")
	write(t, filepath.Join(repository, "store", "store.go"), strings.Replace(storeOfShop, "clean() {}", "clean() { _ = 1 }", 1))
	wantTests(t, reviewOf(t, repository, "HEAD"),
		"e2e example.com/shop/e2e from .: imports store\ntools/x example.com/tools/x from tools: imports store\nunread store example.com/shop/store\n")
}

func TestTheTestsOfADirectoryOfAModuleAreRunFromIt(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/all\n"}
	for name, content := range map[string]string{"a.go": "package shop\n", "a_test.go": "package shop\n", "b/b_test.go": "package b\n\nimport _ \"example.com/all/shop\"\n"} {
		files["shop/"+name] = content
	}
	repository := repositoryOf(t, files)
	write(t, filepath.Join(repository, "shop", "a.go"), "package shop\n\nfunc New() {}\n")

	wantTests(t, reviewOf(t, filepath.Join(repository, "shop"), "HEAD"),
		". example.com/all/shop from .: changed\nb example.com/all/shop/b from .: imports .\n")
}

func TestADirectoryChangedWhenAGoFileOfItThatIsNoTestDid(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": goModOfShop, "same/s.go": "package same\n"}
	for _, each := range []string{"code", "gone", "tested", "generated", "broken"} {
		files[each+"/a.go"] = "package " + each + "\n"
	}
	files["generated/a.go"] = "// Code generated by a tool. DO NOT EDIT.\npackage generated\n"

	of, _ := usesAfter(t, files, map[string]string{
		"code/a.go": "package code\n\nfunc New() {}\n", "gone/a.go": "", "tested/a_test.go": "package tested\n", "broken/a.go": "package broken\n\nfunc {\n",
		"generated/a.go": files["generated/a.go"] + "\nfunc New() {}\n", "fresh/f_windows.go": "package fresh\n", "same/README.md": "More.\n",
	})

	if want := []string{"broken", "code", "fresh", "generated", "gone"}; !slices.Equal(of.Changed, want) {
		t.Errorf("the changed directories are %q, want %q", of.Changed, want)
	}
}
