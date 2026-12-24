package analysis_test

import (
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestThePackagesGetTheirCommitsOfTheWindowUnlessTheHistoryIsTurnedOff(t *testing.T) {
	repository := repositoryOf(t, writesAVariable)
	rates := filepath.Join(repository, "internal", "rates", "now.go")
	for range 3 {
		commitChange(t, repository, rates)
	}
	twoMonthsLater := present.AddDate(0, 2, 0)
	for name, test := range map[string]struct {
		options analysis.Options
		pathTo  func(*testing.T, string) string
		months  int
		want    coupling.VolatilityEvidence
	}{
		"by default":                 {analysis.Options{}, nil, 6, coupling.VolatilityEvidence{HistoryRead: true, Commits: 4}},
		"through a link":             {analysis.Options{}, linkTo, 6, coupling.VolatilityEvidence{HistoryRead: true, Commits: 4}},
		"in a window that is longer": {analysis.Options{Months: 3, Present: twoMonthsLater}, nil, 3, coupling.VolatilityEvidence{HistoryRead: true, Commits: 4}},
		"in a window that is over":   {analysis.Options{Months: 1, Present: twoMonthsLater}, nil, 1, coupling.VolatilityEvidence{HistoryRead: true}},
		"with no history":            {analysis.Options{WithoutHistory: true}, nil, 6, coupling.VolatilityEvidence{}},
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
			if got.Months != test.months {
				t.Errorf("the window is of %d months, want %d", got.Months, test.months)
			}
		})
	}
}

func TestADirectoryWithNoHistoryIsStillAnalyzed(t *testing.T) {
	got := run(t, analysis.Options{Path: directoryOf(t, writesAVariable)})

	wantIssues(t, got, "Medium Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates")
}

// repositoryOf makes a repository with these files, whose names use "/", in one commit.
func repositoryOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := directoryOf(t, files)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	return root
}
