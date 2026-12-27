package analysis_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// filesIn makes that number of packages of one file, each in a directory with this start, and gives also their paths.
func filesIn(start string, number int) (files map[string]string, paths []string) {
	files = map[string]string{}
	for i := range number {
		file := fmt.Sprintf("%s%d/file.go", start, i)
		files[file], paths = fmt.Sprintf("package file%d\n", i), append(paths, file)
	}
	return files, paths
}

// repositoryBesides makes a repository of these files and those of another map, and gives what makes the path of a file there.
func repositoryBesides(t *testing.T, files, others map[string]string) (repository string, in func(...string) []string) {
	t.Helper()
	files = maps.Clone(files)
	maps.Copy(files, others)
	repository = repositoryOf(t, files)
	return repository, func(paths ...string) []string {
		var full []string
		for _, each := range paths {
			full = append(full, filepath.Join(repository, filepath.FromSlash(each)))
		}
		return full
	}
}

// An update of a dependency changes many packages that are no part of the project, and is no sweep of the project for it.
func TestWhatTheSearchPassesOverMakesNoCommitWideNorCounted(t *testing.T) {
	t.Parallel()
	const web, rates = "internal/web/web.go", "internal/rates/now.go"
	for _, start := range []string{
		"vendor/example.org/dep", "internal/vendor/dep", "testdata/case", "internal/web/testdata/case", ".tools/tool", "_old/part", "internal/_draft",
	} {
		t.Run(start, func(t *testing.T) {
			t.Parallel()
			others, paths := filesIn(start, 60) // more than a commit that ties files may have
			repository, in := repositoryBesides(t, writesAVariable, others)
			commitChanges(t, repository, 2, in(append(paths, web, rates)...)...)
			commitChanges(t, repository, 2, in(paths...)...)

			got := run(t, analysis.Options{Path: repository, AllIssues: true})

			if want := (balance.History{Read: true, Months: 6, Counted: 3}); got.History != want {
				t.Errorf("the history is %+v, want %+v", got.History, want)
			}
			evidence, _ := got.Project.Traits(packageOf("internal/rates"))
			if evidence.Volatility.Commits != 3 || evidence.Used.Wide != 0 || !evidence.Used.Read {
				t.Errorf("the evidence is %+v and of what is used %+v, want 3 commits, none wide",
					evidence.Volatility, evidence.Used)
			}
			if len(got.CoChanges) != 1 || got.CoChanges[0].Commits != 3 {
				t.Errorf("the files that changed together are %+v, want one pair of 3 commits", got.CoChanges)
			}
		})
	}
}

// Go builds the package below testdata, or in a directory that starts with "_", that an import names, so it is read, and its
// commits are those of a package.
func TestAPackageThatIsReadBecauseItIsImportedCountsWhereverItIs(t *testing.T) {
	t.Parallel()
	for _, directory := range []string{"testdata/shared", "_shared/names"} {
		t.Run(directory, func(t *testing.T) {
			others, paths := filesIn(directory+"/below", 9)
			others["go.mod"] = "module example.com/shop\n"
			others["web/web.go"] = "package web\n\nimport p \"example.com/shop/" + directory + "\"\n\nfunc Reset() { p.Current = 0 }\n"
			others[directory+"/now.go"] = "package shared\n\nvar Current int\n"
			repository, in := repositoryBesides(t, others, nil)
			commitChanges(t, repository, 4, in(append(paths, directory+"/now.go")...)...)

			got := run(t, analysis.Options{Path: repository})

			if want := (balance.History{Read: true, Months: 6, Counted: 5}); got.History != want {
				t.Errorf("the history is %+v, want %+v", got.History, want)
			}
			if traits, _ := got.Project.Traits(packageOf(directory)); traits.Volatility.Commits != 5 {
				t.Errorf("the evidence is %+v, want 5 commits", traits.Volatility)
			}
		})
	}
}

// Go builds also with a package that is itself in a directory named vendor. It is told as not read, and when a write of a variable
// goes through it nobody takes it for one that no commit changed.
func TestAPackageThatWasNotReadForWhereItIsKeepsItsCommits(t *testing.T) {
	t.Parallel()
	repository, in := repositoryBesides(t, map[string]string{
		"go.mod":           "module example.com/shop\n",
		"web/web.go":       "package web\n\nimport \"example.com/shop/rates\"\n\nfunc Reset() { rates.Now.Current = 0 }\n",
		"rates/now.go":     "package rates\n\nimport \"example.com/shop/vendor\"\n\nvar Now vendor.Config\n",
		"vendor/now.go":    "package vendor\n\ntype Config struct{ Current int }\n",
		"vendor/own/of.go": "package own\n",
	}, nil)
	commitChanges(t, repository, 4, in("vendor/now.go")...)
	commitChanges(t, repository, 2, in("vendor/own/of.go")...)

	got := run(t, analysis.Options{Path: repository})

	if traits, _ := got.Project.Traits(packageOf("vendor")); traits.Volatility.Commits != 5 || got.History.Counted != 5 {
		t.Errorf("the evidence is %+v, of the history %+v, want 5 commits in both", traits.Volatility, got.History)
	}
}

// The directory that a person names is analyzed whatever its name is, and what is outside of it is judged from there.
func TestTheDirectoryThatIsAnalyzedIsPartOfTheProjectWhereverItIs(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/all\n", "main.go": "package main\n"}
	for file, content := range writesAVariable {
		files["testdata/_shop/"+file] = content
	}
	others, paths := filesIn("vendor/dep", 9)
	repository, in := repositoryBesides(t, files, others)
	commitChanges(t, repository, 3, in(append(paths, "testdata/_shop/internal/rates/now.go")...)...)
	commitChanges(t, repository, 1, in("testdata/_shop/gone/gone.go")...)
	if err := os.RemoveAll(in("testdata/_shop/gone")[0]); err != nil {
		t.Fatal(err)
	}
	commitChanges(t, repository, 1, in("main.go")...)

	now, then, _, _ := comparedWith(t, filepath.Join(repository, "testdata", "_shop"), "HEAD")

	for _, got := range []*analysis.Analysis{now, then} {
		if want := (balance.History{Read: true, Months: 6, Counted: 6}); got.History != want {
			t.Errorf("the history is %+v, want %+v", got.History, want)
		}
		if traits, _ := got.Project.Traits(packageOf("internal/rates")); traits.Volatility.Commits != 4 {
			t.Errorf("the evidence is %+v, want 4 commits", traits.Volatility)
		}
	}
}

func TestARevisionAndAMomentOfASeriesCountTheCommitsOfTheProjectAlone(t *testing.T) {
	t.Parallel()
	others, paths := filesIn("vendor/example.org/dep", 9)
	others["testdata/shared/s.go"] = "package shared\n\nvar S int\n"
	others["internal/tax/tax.go"] = "package tax\n\nimport \"example.com/shop/testdata/shared\"\n\nfunc F() { shared.S = 1 }\n"
	repository, in := repositoryBesides(t, writesAVariable, others)
	changed := in(append(paths, "internal/rates/now.go", "testdata/shared/s.go")...)
	commitChangesAt(t, repository, []time.Time{present.AddDate(0, 0, -8), present.AddDate(0, 0, -7), present.AddDate(0, 0, -6)}, changed...)
	commitChanges(t, repository, 1, in(paths...)...)

	_, then, _, _ := comparedWith(t, repository, "HEAD~1")
	series := seriesOf(t, analysis.Options{Path: repository}, 12)
	if len(series.Moments) != 4 {
		t.Fatalf("the series has %d moments, want the 4 of the project", len(series.Moments))
	}
	moment := analyzedAt(t, series.Moments[3])

	for name, got := range map[string]*analysis.Analysis{"the revision": then, "the moment": moment} {
		if got.History.Counted != 4 || got.History.Wide != 0 {
			t.Errorf("the history of %s is %+v, want 4 commits, none wide", name, got.History)
		}
		for _, pkg := range []coupling.Package{packageOf("internal/rates"), packageOf("testdata/shared")} {
			if traits, _ := got.Project.Traits(pkg); traits.Volatility.Commits != 4 {
				t.Errorf("in %s the evidence of %s is %+v, want 4 commits", name, pkg.ImportPath, traits.Volatility)
			}
		}
	}
}

func TestTheSeriesHasTheCommitsOfAPackageThatIsReadBecauseItIsImported(t *testing.T) {
	t.Parallel()
	const shared, file, notImported = "testdata/shared", "testdata/shared/now.go", "testdata/other/o.go"
	repository, in := repositoryBesides(t, map[string]string{
		"go.mod":                      "module example.com/shop\n",
		"web/web.go":                  "package web\n\nimport \"example.com/shop/" + shared + "\"\n\nfunc Reset() { shared.Current = 0 }\n",
		file:                          "package shared\n\nvar Current int\n",
		"testdata/shared/now_test.go": "package shared\n",
		notImported:                   "package other\n",
	}, nil)
	commitChanges(t, repository, 3, in(file)...)
	commitChanges(t, repository, 2, in(notImported, "testdata/shared/now_test.go")...)
	write(t, in(file)[0], "package shared\n\nvar Current int = 1\n")
	write(t, in(notImported)[0], "package other\n\nvar X int\n")

	got := seriesOf(t, analysis.Options{Path: repository}, 12)

	if got.Commits != 4 || got.Behind != 2 || !slices.Equal(got.Uncommitted, []string{file}) {
		t.Errorf("the series has %d commits, is %d behind and tells %q as not committed, want 4, 2 and %s",
			got.Commits, got.Behind, got.Uncommitted, file)
	}
}

// The search and the history ask the same: a directory that the search leaves out is one whose commits count for nothing.
func TestTheHistoryCountsTheDirectoriesThatTheSearchGoesThrough(t *testing.T) {
	t.Parallel()
	directories := []string{"vendor", "testdata", ".github", "_build", "vendored", "test_data", "a.b", "a_b"}
	files := map[string]string{"go.mod": "module example.com/shop\n"}
	for _, each := range directories {
		files["in/"+each+"/file.go"] = "package file\n"
	}
	repository, in := repositoryBesides(t, files, nil)
	found, err := discovery.Find(repository, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	searched := map[string]bool{}
	for _, each := range found.Packages {
		searched[filepath.Base(each.Dir)] = true
	}
	before := run(t, analysis.Options{Path: repository}).History.Counted
	for _, each := range directories {
		commitChanges(t, repository, 1, in("in/"+each+"/file.go")...)

		after := run(t, analysis.Options{Path: repository}).History.Counted

		if isCounted := after > before; isCounted != searched[each] {
			t.Errorf("a commit in %s is counted: %t, and the search goes there: %t", each, isCounted, searched[each])
		}
		before = after
	}
}
