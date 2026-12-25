package analysis_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

// kitOfShop is a package that sets up tests, which those of web use.
const kitOfShop = "package kit\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/store\"\n)\n\nfunc Open(testing.TB) *store.Store { return store.Open() }\n"

func shopWithTestSupport() map[string]string {
	return map[string]string{
		"go.mod":            goModOfShop,
		"store/store.go":    storeOfShop,
		"web/web.go":        webOfShop + "func Serve(s *store.Store) { s.Close() }\n",
		"web/web_test.go":   "package web\n\nimport _ \"example.com/shop/kit\"\n\n" + aTest,
		"kit/kit.go":        kitOfShop,
		"kit/own/own.go":    "package own\n\nimport \"testing\"\n\nfunc Open(testing.TB) {}\n",
		"kit/own/o_test.go": "package own\n\n" + aTest,
	}
}

// Test support that changed is told as such, and makes candidates of the packages whose tests import it. A package that is test
// support on one side alone is compared on none, and is one whose code changed.
func TestTheReviewOfAChangeOfTestSupport(t *testing.T) {
	t.Parallel()
	const product = "package kit\n\nfunc New() {}\n"
	for name, test := range map[string]struct {
		before, after                map[string]string
		notCompared, tests, packages string
		changed                      []string
	}{
		"that is as it was": {
			after:       map[string]string{"kit/kit.go": kitOfShop + "\nfunc New() {}\n"},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\n",
		},
		"with tests of its own": {
			after:       map[string]string{"kit/own/own.go": "package own\n\nimport \"testing\"\n\nfunc New(testing.TB) {}\n"},
			notCompared: "test-support: kit/own/own.go\n", tests: "kit/own example.com/shop/kit/own from .: changed\n",
		},
		"that is gone": {
			after:       map[string]string{"kit/kit.go": ""},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\n",
		},
		"that is of the product now": {
			after:       map[string]string{"kit/kit.go": product},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\nwithout kit example.com/shop/kit\n", changed: []string{"kit"},
		},
		"that was of the product": {
			before:      map[string]string{"kit/kit.go": product},
			after:       map[string]string{"kit/kit.go": kitOfShop},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\n", changed: []string{"kit"},
		},
		"by a name that it uses alone": {
			after:    map[string]string{"store/store.go": "package store\n\ntype Store struct{ name string }\n\nfunc Open(string) *Store { return nil }\n\nfunc (*Store) Close() {}\n\nfunc clean() {}\n"},
			tests:    "without store example.com/shop/store\n",
			packages: "store", changed: []string{"store"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := shopWithTestSupport()
			maps.Copy(files, test.before)

			got, _ := usesAfter(t, files, test.after)

			if told := notComparedIn(got); told != test.notCompared {
				t.Errorf("not compared are\n%s\nwant\n%s", told, test.notCompared)
			}
			wantTests(t, got, test.tests)
			if !slices.Equal(got.Changed, test.changed) {
				t.Errorf("the code changed in %q, want %q", got.Changed, test.changed)
			}
			packages := ""
			for _, each := range got.Packages {
				packages += each.Directory
				for _, declaration := range each.Declarations {
					if declaration.Uses != nil && len(declaration.Uses.Found) != 0 {
						t.Errorf("%s is used by %+v, want by nobody that is told", declaration.Name, declaration.Uses.Found)
					}
				}
			}
			if packages != test.packages {
				t.Errorf("the packages are %q, want %q", packages, test.packages)
			}
		})
	}
}

// Two modules of one path have a package each with the path that a test imports. A test of one of the two imports its own, and nothing
// tells which one that of another module means.
func TestATestIsACandidateByEachPackageThatItMayImport(t *testing.T) {
	t.Parallel()
	const other = "package kit\n\nimport \"testing\"\n\nfunc Other(testing.TB) {}\n"
	files := shopWithTestSupport()
	files["more/go.mod"], files["more/kit/m.go"] = goModOfShop, other
	files["apart/go.mod"], files["apart/a_test.go"] = "module example.com/apart\n", "package apart\n\nimport _ \"example.com/shop/kit\"\n"

	got, _ := usesAfter(t, files, map[string]string{"kit/kit.go": kitOfShop + "\nfunc New() {}\n", "more/kit/m.go": other + "\nfunc New() {}\n"})

	wantTests(t, got, "apart example.com/apart from apart: imports kit imports more/kit\nweb example.com/shop(.)/web from .: imports kit\n"+
		"without kit example.com/shop(.)/kit\nwithout more/kit example.com/shop(more)/kit\n")
	if told := notComparedIn(got); told != "" {
		t.Errorf("not compared are %q, want none: a package that shares its path is of the product", told)
	}
}

// The packages that test support depends on count for no issue of it, nor it for one of a package that others depend on. One file
// with no import of testing makes it code of the product, with every issue that it then has.
func TestTestSupportMakesNoIssueOfItsOwnNorOfWhatItUses(t *testing.T) {
	t.Parallel()
	one := uint(1)
	files := shopWithTestSupport()
	files["kit/more.go"] = "package kit\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/web\"\n)\n\nfunc Serve(testing.TB) { web.Serve(nil) }\n"
	issues := func() []string {
		got := run(t, analysis.Options{Path: directoryOf(t, files), WithoutHistory: true, MaxDependencies: &one, MaxDependents: &one, AllIssues: true})
		var all []string
		for _, each := range got.Report.Issues {
			all = append(all, string(each.Kind)+" "+each.Source)
		}
		return all
	}

	if got := issues(); len(got) != 0 {
		t.Errorf("the issues are %q, want none", got)
	}
	files["kit/product.go"] = "package kit\n"
	if got, want := issues(), []string{"High Afferent Coupling 2 dependents", "High Efferent Coupling example.com/shop/kit"}; !slices.Equal(got, want) {
		t.Errorf("the issues of a package of the product are %q, want %q", got, want)
	}
}

// supportOrTests makes so many files in each of nine directories: of packages that are test support, or of tests alone.
func supportOrTests(ofEach int, isSupport bool) (files map[string]string, paths []string) {
	files = map[string]string{}
	for i := range 9 {
		for j := range ofEach {
			file, content := fmt.Sprintf("kit/k%d/f%d_test.go", i, j), "package kit\n"
			if isSupport {
				file, content = fmt.Sprintf("kit/k%d/f%d.go", i, j), fmt.Sprintf("package kit\n\nimport \"testing\"\n\nfunc F%d(testing.TB) {}\n", j)
			}
			files[file], paths = content, append(paths, file)
		}
	}
	return files, paths
}

// A commit that changes test support is as one that changes tests: it is not counted for that nor wide by it, and it ties no files
// of the product when it is a sweep, which the files of tests are part of. So it is for a revision and for a moment of a series.
func TestTheHistoryTakesTestSupportAsItTakesTests(t *testing.T) {
	t.Parallel()
	const web, rates = "internal/web/web.go", "internal/rates/now.go"
	for name, test := range map[string]struct {
		ofEach, pairs int
	}{
		"of a commit that is no sweep": {1, 1},
		"of a sweep":                   {6, 0},
	} {
		for _, isSupport := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, support %t", name, isSupport), func(t *testing.T) {
				t.Parallel()
				others, paths := supportOrTests(test.ofEach, isSupport)
				repository, in := repositoryBesides(t, writesAVariable, others)
				commitChanges(t, repository, 3, in(append(paths, web, rates)...)...)
				commitChanges(t, repository, 2, in(paths...)...)

				now, then, _, _ := comparedWith(t, repository, "HEAD")
				series := seriesOf(t, analysis.Options{Path: repository}, 1)
				moment := analyzedAt(t, series.Moments[0])

				for at, got := range map[string]*analysis.Analysis{"now": now, "the revision": then, "the moment": moment} {
					if want := (balance.History{Read: true, Months: 6, Counted: 4}); got.History != want {
						t.Errorf("the history of %s is %+v, want %+v", at, got.History, want)
					}
					traits, _ := got.Project.Traits(packageOf("internal/rates"))
					if traits.Volatility.Commits != 4 || traits.Used.Wide != 0 || !traits.Used.Read {
						t.Errorf("the evidence of %s is %+v and of what is used %+v, want 4 commits, none wide", at, traits.Volatility, traits.Used)
					}
					if len(got.CoChanges) != test.pairs {
						t.Errorf("the files that changed together in %s are %+v, want %d pairs", at, got.CoChanges, test.pairs)
					}
				}
			})
		}
	}
}

// One file that imports no testing makes the package one of the product, and its commits are those of the product.
func TestAPackageThatIsNoTestSupportCountsForTheWidthOfACommit(t *testing.T) {
	t.Parallel()
	others, paths := supportOrTests(1, true)
	for i := range 9 {
		others[fmt.Sprintf("kit/k%d/product.go", i)] = "package kit\n"
	}
	repository, in := repositoryBesides(t, writesAVariable, others)
	commitChanges(t, repository, 3, in(append(paths, "internal/rates/now.go")...)...)

	if got := run(t, analysis.Options{Path: repository}); got.History.Wide != 4 || got.History.Counted != 0 {
		t.Errorf("the history is %+v, want 4 wide commits", got.History)
	}
}

// The code of a directory outside the analyzed one that a replace names may use the project back, whatever is known of that directory: a
// checkout of the analyzed part alone, as that of a pipeline, does not have it, and the answer has to be the same one.
func TestAReplaceByADirectoryOutsideSaysSoAndKeepsTestSupportInTheProduct(t *testing.T) {
	t.Parallel()
	const (
		requires = "\nrequire ex.com/real v0.0.0\n"
		replaces = "\nreplace ex.com/real => ../../real\n"
		back     = "module ex.com/real\n\nrequire ex.com/lib v0.0.0\n"
	)
	for name, test := range map[string]struct {
		lib, work, real string
	}{
		"of the go.mod":                     {requires + replaces, "", back},
		"of the go.work":                    {requires, "use ./lib\n\nreplace ex.com/real => ../real\n", back},
		"that is not there":                 {requires + replaces, "", ""},
		"that has no path of a module":      {requires + replaces, "", "go 1.27\n"},
		"that does not require the project": {requires + replaces, "", "module ex.com/real\n\nrequire ex.com/other v0.0.0\n"},
		"that nothing requires":             {replaces, "", back},
		"for a version that nothing asks":   {requires + "\nreplace ex.com/real v9.0.0 => ../../real\n", "", back},
		"in place of which the go.work puts a module of the project": {requires + replaces, "use ./lib\n\nreplace ex.com/real => ./lib\n", back},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"p/lib/go.mod": "module ex.com/lib\n" + test.lib, "p/lib/core/c.go": "package core\n",
				"p/lib/helper/h.go": "package helper\n\nimport \"testing\"\n\nvar Shared int\n\nfunc Setup(t testing.TB) { t.Helper() }\n",
			}
			if test.real != "" {
				files["real/go.mod"] = test.real
			}
			if test.work != "" {
				files["p/go.work"] = "go 1.27\n\n" + test.work
			}
			root := repositoryOf(t, files)

			now, then, _, _ := comparedWith(t, filepath.Join(root, "p"), "HEAD")

			for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then} {
				if note := noteNamed(got.Manifest, "modules-outside"); !strings.HasPrefix(note, "1 directory (../real) that a `use` or a `replace` names is outside") {
					t.Errorf("%s: the note is %q, want one of the directory", side, note)
				}
				if support := noteNamed(got.Manifest, "test-support"); support != "" {
					t.Errorf("%s: a package is set apart: %s", side, support)
				}
			}
		})
	}
}

// A copy of a revision is somewhere else, and nothing of where is told: a place that is written whole is named as it is written.
func TestAWholePathOutsideIsNamedAsItIsWrittenAlsoOfARevision(t *testing.T) {
	t.Parallel()
	place := filepath.ToSlash(filepath.Join(t.TempDir(), "real"))
	for name, text := range map[string]string{
		"p/lib/go.mod": "module ex.com/lib\n\nrequire ex.com/real v0.0.0\n\nreplace ex.com/real => \"" + place + "\"\n",
		"p/go.work":    "go 1.27\n\nuse (\n\t./lib\n\t\"" + place + "\"\n)\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"p/lib/go.mod": "module ex.com/lib\n", "p/lib/core/c.go": "package core\n"}
			files[name] = text
			root := repositoryOf(t, files)

			now, then, _, _ := comparedWith(t, filepath.Join(root, "p"), "HEAD")

			for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then} {
				if note := noteNamed(got.Manifest, "modules-outside"); !strings.HasPrefix(note, "1 directory ("+place+") that") {
					t.Errorf("%s: the note is %q, want one of %s", side, note, place)
				}
			}
		})
	}
}

// What a go.work names through a link is where the link leads.
func TestAGoWorkThatNamesAModuleOfTheProjectThroughALinkOutsideTellsNothing(t *testing.T) {
	t.Parallel()
	for name, use := range map[string]string{"by a relative path": "../link", "by a whole path": "whole"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, map[string]string{"p/lib/go.mod": "module ex.com/lib\n", "p/lib/core/c.go": "package core\n"})
			link := filepath.Join(root, "link")
			if err := os.Symlink(filepath.Join(root, "p", "lib"), link); err != nil {
				t.Skip("no link can be made here: ", err)
			}
			if use == "whole" {
				use = filepath.ToSlash(link)
			}
			write(t, filepath.Join(root, "p", "go.work"), "go 1.27\n\nuse \""+use+"\"\n")
			git(t, root, "add", "p/go.work")
			git(t, root, "commit", "--quiet", "-m", "the workspace")

			now, then, _, _ := comparedWith(t, filepath.Join(root, "p"), "HEAD")

			for side, got := range map[string]*analysis.Analysis{"now": now, "the revision": then} {
				if note := noteNamed(got.Manifest, "modules-outside"); note != "" {
					t.Errorf("%s: a module that was read is told as not read: %s", side, note)
				}
			}
		})
	}
}

// The module above the analyzed directory is outside it as any other that the go.work joins, unless a package of that module is there: it is
// then told as the one of which only a part was read.
func TestAGoWorkThatNamesTheModuleAboveSaysSoAndKeepsTestSupportInTheProduct(t *testing.T) {
	t.Parallel()
	const above, partly = "1 directory (..) that a `use` or a `replace` names is outside the analyzed one", "Only a part of the module ex.com/up was read"
	for name, test := range map[string]struct {
		goWork, more  string
		above, partly string
		isSupport     bool
	}{
		"with no package of it there": {"use (\n\t./one\n\t..\n)\n", "", above, "", false},
		"with a package of it there":  {"use (\n\t./one\n\t..\n)\n", "p/examples/main.go", "", partly, false},
		"which it does not name":      {"use ./one\n", "", "", "", true},
		"and the one above that": {"use (\n\t./one\n\t..\n\t../..\n)\n", "p/examples/main.go",
			"1 directory (../..) that a `use` or a `replace` names is outside the analyzed one", partly, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"go.mod": "module ex.com/top\n", "p/go.mod": "module ex.com/up\n",
				"p/app/a.go":              "package app\n\nimport \"ex.com/up/examples/one/kit\"\n\nfunc Run() { kit.Shared = 1 }\n",
				"p/examples/one/go.mod":   "module ex.com/up/examples/one\n",
				"p/examples/one/kit/k.go": "package kit\n\nimport \"testing\"\n\nvar Shared int\n\nfunc Setup(t testing.TB) { t.Helper() }\n",
				"p/examples/one/m.go":     "package one\n",
				"p/examples/go.work":      "go 1.27\n\n" + test.goWork,
			}
			if test.more != "" {
				files[test.more] = "package main\n"
			}
			root := repositoryOf(t, files)

			got := run(t, analysis.Options{Path: filepath.Join(root, "p", "examples"), Present: present})

			for name, want := range map[string]string{"modules-outside": test.above, "module-partly-read": test.partly} {
				if note := noteNamed(got.Manifest, name); !strings.HasPrefix(note, want) || (note == "") != (want == "") {
					t.Errorf("the note %s is %q, want one that starts with %q", name, note, want)
				}
			}
			if support := noteNamed(got.Manifest, "test-support"); (support != "") != test.isSupport {
				t.Errorf("the note of test support is %q, want it set apart: %t", support, test.isSupport)
			}
		})
	}
}

// The code of the product that uses a package may be in a module that a go.work joins with it from outside the analyzed directory.
func TestAGoWorkThatNamesAModuleOutsideSaysSoAndKeepsTestSupportInTheProduct(t *testing.T) {
	t.Parallel()
	const (
		helper  = "package helper\n\nimport \"testing\"\n\nvar Shared int\n\nfunc Setup(t testing.TB) { t.Helper() }\n"
		outside = "1 directory (../real) that a `use` or a `replace` names is outside the analyzed one, so no code there was read, "
	)
	for name, test := range map[string]struct {
		goWork, text string
		note         string
		isSupport    bool
	}{
		"a use of one outside":                {"p/go.work", "use ./lib\nuse ../real\n", outside, false},
		"a use of those that are there alone": {"p/go.work", "use ./lib\n", "", true},
		"a replace by one outside":            {"p/go.work", "use ./lib\nreplace ex.com/other => ../real\n", outside, false},
		"a go.work above the directory":       {"go.work", "use (\n\t./p/lib\n\t./real\n)\n", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"p/lib/go.mod": "module ex.com/lib\n", "p/lib/core/c.go": "package core\n", "p/lib/helper/h.go": helper,
				"real/go.mod": "module ex.com/real\n\nrequire ex.com/lib v0.0.0\n", "real/app/a.go": "package app\n\nimport \"ex.com/lib/helper\"\n\nfunc Run() { helper.Shared = 1 }\n",
				test.goWork: "go 1.27\n\n" + test.text,
			}
			root := repositoryOf(t, files)

			got := run(t, analysis.Options{Path: filepath.Join(root, "p"), Present: present})

			if note := noteNamed(got.Manifest, "modules-outside"); !strings.HasPrefix(note, test.note) || (note == "") != (test.note == "") {
				t.Errorf("the note is %q, want one that starts with %q", note, test.note)
			}
			support, mayBe := noteNamed(got.Manifest, "test-support"), noteNamed(got.Manifest, "test-support-not-known")
			if (support != "") != test.isSupport || (mayBe != "") == test.isSupport {
				t.Errorf("the notes of test support are %q and %q, want it set apart: %t", support, mayBe, test.isSupport)
			}
			if got.Report.PackagesNotRead != 0 {
				t.Errorf("%d packages count as not read, want none: what is there was read whole", got.Report.PackagesNotRead)
			}
		})
	}
}
