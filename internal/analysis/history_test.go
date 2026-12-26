package analysis_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

func TestThePackagesGetTheirCommitsOfTheWindowUnlessTheHistoryIsTurnedOff(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable)
	rates := filepath.Join(repository, "internal", "rates", "now.go")
	commitChanges(t, repository, 2, rates)
	commitChangeAt(t, repository, present.AddDate(0, 0, -8), rates)
	twoMonthsLater := present.AddDate(0, 2, 0)
	for name, test := range map[string]struct {
		options analysis.Options
		pathTo  func(*testing.T, string) string
		history balance.History
		want    coupling.VolatilityEvidence
	}{
		"by default":                 {analysis.Options{}, nil, balance.History{Read: true, Months: 6, Counted: 4}, coupling.VolatilityEvidence{HistoryRead: true, Commits: 4, Days: 2}},
		"through a link":             {analysis.Options{}, linkTo, balance.History{Read: true, Months: 6, Counted: 4}, coupling.VolatilityEvidence{HistoryRead: true, Commits: 4, Days: 2}},
		"in a window that is longer": {analysis.Options{Months: 3, Present: twoMonthsLater}, nil, balance.History{Read: true, Months: 3, Counted: 4}, coupling.VolatilityEvidence{HistoryRead: true, Commits: 4, Days: 2}},
		"in a window that is over":   {analysis.Options{Months: 1, Present: twoMonthsLater}, nil, balance.History{Read: true, Months: 1}, coupling.VolatilityEvidence{HistoryRead: true}},
		"with no history":            {analysis.Options{WithoutHistory: true}, nil, balance.History{Months: 6}, coupling.VolatilityEvidence{}},
	} {
		t.Run(name, func(t *testing.T) {
			test.options.Path = repository
			if test.pathTo != nil {
				test.options.Path = test.pathTo(t, repository)
			}

			got := run(t, test.options)

			pkg := coupling.Package{ImportPath: "example.com/shop/internal/rates", ModulePath: "example.com/shop"}
			if traits, _ := got.Project.Traits(pkg); traits.Volatility != test.want {
				t.Errorf("the evidence is %+v, want %+v", traits.Volatility, test.want)
			}
			if got.History != test.history {
				t.Errorf("the history is %+v, want %+v", got.History, test.history)
			}
		})
	}
}

func TestSourceFilesOfTwoPackagesThatChangeTogetherAreAHiddenCoupling(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"services/shop/go.mod":                  "module example.com/shop\n",
		"services/shop/internal/billing/sum.go": "package billing\n",
		"services/shop/internal/web/web.go":     "package web\n",
		"services/shop/internal/web/page.go":    "package web\n",
		"services/tax/go.mod":                   "module example.com/tax\n",
		"services/tax/table/table.go":           "package table\n",
	})

	got := analyzedAfterChangingTogether(t, repository, "services/shop", []string{
		"services/shop/internal/billing/sum.go", "services/shop/internal/web/web.go", "services/shop/internal/web/page.go",
		"services/tax/table/table.go",
	})

	// The other pairs are of one package, or have a file of a module that was not analyzed.
	wantIssues(t, got, "Medium Hidden Coupling: example.com/shop/internal/billing -> example.com/shop/internal/web")
	const files = "internal/billing/sum.go and internal/web/page.go changed together in 3 commits"
	if len(got.Report.Issues) == 1 && !strings.Contains(got.Report.Issues[0].Description, files) {
		t.Errorf("the issue says %q, want it to say %q", got.Report.Issues[0].Description, files)
	}
}

func TestTwoPackagesAreNoHiddenCouplingWhenATestOfOneImportsTheOther(t *testing.T) {
	t.Parallel()
	const store, support = "internal/store/store.go", "internal/storetest/hooks.go"
	for name, test := range map[string]struct {
		imports string
		want    []string
	}{
		"with the import":    {"import _ \"example.com/shop/internal/storetest\"\n", nil},
		"without the import": {"", []string{"Medium Hidden Coupling: example.com/shop/internal/store -> example.com/shop/internal/storetest"}},
	} {
		t.Run(name, func(t *testing.T) {
			repository := repositoryOf(t, map[string]string{
				"go.mod": "module example.com/shop\n", store: "package store\n", support: "package storetest\n",
				"internal/store/store_test.go": "package store_test\n\n" + test.imports,
			})

			got := analyzedAfterChangingTogether(t, repository, ".", []string{store, support})

			wantIssues(t, got, test.want...)
		})
	}
}

func TestAnAnalysisHasThePairsOfFilesOfTwoPackagesAlsoWhenTheirTieIsInTheCode(t *testing.T) {
	t.Parallel()
	const module = "example.com/shop"
	repository := repositoryOf(t, map[string]string{
		"go.mod":                  "module " + module + "\n",
		"internal/billing/sum.go": "package billing\n",
		"internal/web/web.go":     "package web\n\nimport _ \"example.com/shop/internal/billing\"\n",
	})

	got := analyzedAfterChangingTogether(t, repository, ".", []string{"internal/billing/sum.go", "internal/web/web.go"})

	want := []balance.CoChange{{
		First:     coupling.Package{ImportPath: module + "/internal/billing", ModulePath: module},
		Second:    coupling.Package{ImportPath: module + "/internal/web", ModulePath: module},
		FirstFile: "internal/billing/sum.go", SecondFile: "internal/web/web.go",
		Commits: 3, Ratio: 1,
	}}
	wantIssues(t, got)
	if !slices.Equal(got.CoChanges, want) {
		t.Errorf("the files that changed together are\n%+v, want\n%+v", got.CoChanges, want)
	}
}

func TestAFileThatIsNoSourceOfThePackageGivesNoHiddenCoupling(t *testing.T) {
	t.Parallel()
	const billing, other = "internal/billing/sum.go", "internal/other/file.go"
	for name, test := range map[string]struct {
		content, configuration string
		isDeleted              bool
		want                   []string
	}{
		"a source file": {content: "package other\n",
			want: []string{"Medium Hidden Coupling: example.com/shop/internal/billing -> example.com/shop/internal/other"}},
		"a generated file": {content: "// Code generated by a tool. DO NOT EDIT.\n\npackage other\n"},
		"a deleted file":   {content: "package other\n", isDeleted: true},
		"an excluded file": {content: "package other\n", configuration: "[analysis]\nexclude = ['" + other + "']\n"},
	} {
		t.Run(name, func(t *testing.T) {
			repository := repositoryOf(t, map[string]string{
				"go.mod": "module example.com/shop\n", ".coupling.toml": test.configuration,
				billing: "package billing\n", other: test.content, "internal/other/kept.go": "package other\n",
			})
			deleted := []string{}
			if test.isDeleted {
				deleted = append(deleted, other)
			}

			got := analyzedAfterChangingTogether(t, repository, ".", []string{billing, other}, deleted...)

			wantIssues(t, got, test.want...)
		})
	}
}

// analyzedAfterChangingTogether makes two more commits that change these files, which one commit added, deletes some of
// them and analyzes a directory of the repository. The paths are from its root, with "/".
func analyzedAfterChangingTogether(t *testing.T, repository, analyzed string, files []string, deleted ...string) *analysis.Analysis {
	t.Helper()
	full := func(file string) string { return filepath.Join(repository, filepath.FromSlash(file)) }
	changed := make([]string, len(files))
	for i, file := range files {
		changed[i] = full(file)
	}
	commitChanges(t, repository, 2, changed...)
	for _, file := range deleted {
		if err := os.Remove(full(file)); err != nil {
			t.Fatal(err)
		}
	}
	return run(t, analysis.Options{Path: full(analyzed)})
}

func TestAPackageWrittenInManyCommitsOfOneDayHasNoAccidentalVolatility(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	files["internal/legacy/large.go"], files["internal/tax/tax.go"] = "package legacy\n", "package tax\n"
	files[".coupling.toml"] = "[subdomains]\ngeneric = ['internal/legacy']\n"
	repository := repositoryOf(t, files)
	legacy := filepath.Join(repository, "internal", "legacy", "large.go")
	found := func() []string {
		var descriptions []string
		for _, issue := range run(t, analysis.Options{Path: repository}).Report.Issues {
			if issue.Kind == balance.AccidentalVolatility {
				descriptions = append(descriptions, issue.Description)
			}
		}
		return descriptions
	}
	commitChanges(t, repository, 11, legacy)

	if got := found(); len(got) != 0 {
		t.Errorf("after 12 commits of one day the accidental volatilities are %q, want none", got)
	}

	commitChangesAt(t, repository, daysBack(5), legacy)
	want := []string{"The package is Generic but changed on 6 days, in 17 commits (top-quartile threshold: 6 days)."}
	if got := found(); !slices.Equal(got, want) {
		t.Errorf("after commits of 5 more days they are %q, want %q", got, want)
	}
}

func TestADirectoryWithNoHistoryIsStillAnalyzed(t *testing.T) {
	got := run(t, analysis.Options{Path: directoryOf(t, writesAVariable)})

	wantIssues(t, got, "High Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates")
}

// repositoryOf makes a repository with these files, whose names use "/", in one commit.
func repositoryOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := directoryOf(t, files)
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	return root
}
