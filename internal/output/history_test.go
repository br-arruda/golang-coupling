package output

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheHistoryShowsTheCommitsOfThePackagesOfHighVolatility(t *testing.T) {
	project := analyzed(module)
	for directory, evidence := range map[string]coupling.VolatilityEvidence{
		"api":     {HistoryRead: true, Commits: 31},
		"cut":     {HistoryRead: true, HistoryCut: true, Commits: 31},
		"core":    {HistoryRead: true, Commits: 1, Subdomain: coupling.Core},
		"hot":     {HistoryRead: true, Commits: 60, Override: coupling.HighVolatility},
		"beyond":  {Subdomain: coupling.Core},
		"generic": {HistoryRead: true, Commits: 90, Subdomain: coupling.Generic},
		"mild":    {HistoryRead: true, Commits: 20},
	} {
		project.AddPackage(in(directory))
		project.Describe(in(directory), coupling.Traits{Directory: directoryOf(in(directory)), Volatility: evidence})
	}

	expect(t, Report{Summary: Summary{Project: project}}, backquoted(`
## Change History

### Packages with High Volatility

5 of 5 packages, from the one with the most commits of the window.

| Package | Commits | Rests On |
|---|---|---|
| './hot' | 60 | declared |
| './api' | 31 | its commits |
| './cut' | at least 31 | its commits |
| './core' | 1 | Core subdomain |
| './beyond' | not known | Core subdomain |

### Files That Changed Together
`))
}

func TestTheFilesThatChangedTogetherComeFromTheHighestRatio(t *testing.T) {
	together := []balance.CoChange{
		{FirstFile: "a/a.go", SecondFile: "b/b.go", Commits: 14, HistoryCut: true, Ratio: 0.28},
		{FirstFile: "a/a.go", SecondFile: "c/c.go", Commits: 4, Ratio: 2.0 / 3},
		{FirstFile: "a/z.go", SecondFile: "c/c.go", Commits: 3, Ratio: 1},
		{FirstFile: "a/b.go", SecondFile: "c/d.go", Commits: 3, Ratio: 1},
		{FirstFile: "a/b.go", SecondFile: "c/c.go", Commits: 3, Ratio: 1},
		{FirstFile: "a/zz.go", SecondFile: "d/d.go", Commits: 5, Ratio: 1},
		{FirstFile: "a/a.go", SecondFile: "e/e.go", Commits: 4, Ratio: 0.57},
	}

	expect(t, Report{Summary: Summary{Project: withHistory()}, CoChanges: together}, backquoted(`
No package has High volatility.

### Files That Changed Together

This is what the history shows, evidence to confirm and not issues: the two files may share knowledge, or have changed together by chance. Pairs between packages that refer to each other are listed too.

7 of 7 pairs of files of different packages, from the highest ratio: the commits that changed both over those of the file that changed less.

| File | File | Commits Together | Ratio |
|---|---|---|---|
| 'a/zz.go' | 'd/d.go' | 5 | 100% |
| 'a/b.go' | 'c/c.go' | 3 | 100% |
| 'a/b.go' | 'c/d.go' | 3 | 100% |
| 'a/z.go' | 'c/c.go' | 3 | 100% |
| 'a/a.go' | 'c/c.go' | 4 | 66% |
| 'a/a.go' | 'e/e.go' | 4 | 57% |
| 'a/a.go' | 'b/b.go' | at least 14 | 28% |

`))
	if together[0].Commits != 14 {
		t.Error("writing the report changed the order of what the analysis gave")
	}
}

func TestTheHistoryShowsTenOfEachUnlessAllAreAskedFor(t *testing.T) {
	project := withHistory()
	var together []balance.CoChange
	for i := range 11 {
		pkg := in(fmt.Sprintf("p%02d", i))
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 40}})
		together = append(together, balance.CoChange{FirstFile: "a.go", SecondFile: fmt.Sprintf("b%02d.go", i), Commits: 3, Ratio: 1})
	}
	for _, test := range []struct {
		all  bool
		rows int
		want []string
	}{
		{false, 10, []string{"\n10 of 11 packages, from the one with the most commits of the window — see --all.\n",
			"\n10 of 11 pairs of files of different packages, from the highest ratio: the commits that changed both over those of the file that changed less — see --all.\n"}},
		{true, 11, []string{"\n11 of 11 packages, from the one with the most commits of the window.\n",
			"\n11 of 11 pairs of files of different packages, from the highest ratio: the commits that changed both over those of the file that changed less.\n"}},
	} {
		report := Report{Summary: Summary{Project: project}, CoChanges: together, All: test.all}

		_, got, _ := strings.Cut(written(t, report), "\n## Change History\n")

		for _, want := range test.want {
			if !strings.Contains(got, want) {
				t.Errorf("with all %t, the history is\n%s\nwant in it\n%s", test.all, got, want)
			}
		}
		packages, pairs := strings.Count(got, "| 40 | its commits |\n"), strings.Count(got, "| 3 | 100% |\n")
		if packages != test.rows || pairs != test.rows {
			t.Errorf("with all %t, the history has %d packages and %d pairs, want %d of each", test.all, packages, pairs, test.rows)
		}
	}
}

func TestAHistoryWithNothingToShowSaysSo(t *testing.T) {
	report := Report{Summary: Summary{Project: withHistory()}}

	expect(t, report, "\n### Packages with High Volatility\n\nNo package has High volatility.\n\n### Files That Changed Together\n\n"+
		"No two files of different packages changed together often enough to tell.\n\n")
}

func TestAReportWithNoEvidenceFromTheHistorySaysSoInItsPlace(t *testing.T) {
	project := coupling.NewProject(module)
	volatile(project, in("internal/store"), coupling.HighVolatility)

	got := written(t, Report{Summary: Summary{Project: project}})

	const want = "\n## Change History\n\nThe history gives no evidence here, so how often the packages changed, and which files changed together, is not known.\n\n"
	if !strings.Contains(got, want) || strings.Contains(got, "\n### Files That Changed Together") {
		t.Errorf("the report is\n%s\nwant in it only\n%s", got, want)
	}
}

func TestAProjectWithNoPackageHasNoHistory(t *testing.T) {
	if got := written(t, Report{Summary: Summary{Project: coupling.NewProject(module)}}); strings.Contains(got, "Change History") {
		t.Errorf("the report of a project with no package is\n%s", got)
	}
}

// withHistory is a project of one package, which its history shows to be stable.
func withHistory() *coupling.Project {
	project := coupling.NewProject(module)
	project.AddPackage(in("still"))
	project.Describe(in("still"), coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true}})
	return project
}
