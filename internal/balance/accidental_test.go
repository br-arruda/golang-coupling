package balance

import (
	"fmt"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// projectChangedIn is a project in which the package audited has this evidence, and others, not classified, changed in
// these numbers of commits.
func projectChangedIn(audited coupling.VolatilityEvidence, others ...int) *coupling.Project {
	project := coupling.NewProject(appModule)
	add := func(directory string, evidence coupling.VolatilityEvidence) {
		project.AddPackage(appPackage(directory))
		project.Describe(appPackage(directory), coupling.Traits{Volatility: evidence})
	}
	add("audited", audited)
	for i, commits := range others {
		add(fmt.Sprintf("other%d", i), coupling.VolatilityEvidence{HistoryRead: true, Commits: commits})
	}
	return project
}

func changedAs(subdomain coupling.Subdomain, commits int) coupling.VolatilityEvidence {
	return coupling.VolatilityEvidence{Subdomain: subdomain, HistoryRead: true, Commits: commits}
}

func TestAStableSubdomainThatKeepsChangingHasAccidentalVolatility(t *testing.T) {
	const action = "Separate volatile policy from stable supporting/generic implementation."
	for _, test := range []struct {
		subdomain   coupling.Subdomain
		cut         bool
		description string
	}{
		{coupling.Supporting, false,
			"Accidental volatility: the package is Supporting but changed in 9 commits (top-quartile threshold: 8)."},
		{coupling.Generic, false,
			"Accidental volatility: the package is Generic but changed in 9 commits (top-quartile threshold: 8)."},
		{coupling.Generic, true,
			"Accidental volatility: the package is Generic but changed in at least 9 commits (top-quartile threshold: 8)."},
	} {
		// Of the counts 1, 2, 3, 4, 5, 7, 8 and 9, the third quartile is the seventh, at the position 8*3/4 from zero.
		audited := changedAs(test.subdomain, 9)
		audited.HistoryCut = test.cut
		got := onlyIssue(t, AccidentalVolatilities(projectChangedIn(audited, 8, 1, 7, 2, 5, 3, 4)))

		want := Issue{
			Kind: AccidentalVolatility, Severity: Medium, Score: 0.5,
			Source: appPackage("audited").ImportPath, Target: appPackage("audited").ImportPath,
			Description: test.description, Action: action,
		}
		if got != want {
			t.Errorf("found\n%v, want\n%v", got, want)
		}
	}
}

func TestAPackageHasAccidentalVolatilityOnlyFromTheThirdQuartileAndSixCommitsOn(t *testing.T) {
	generic := func(commits int) coupling.VolatilityEvidence { return changedAs(coupling.Generic, commits) }
	for _, test := range []struct {
		name    string
		audited coupling.VolatilityEvidence
		others  []int
		want    int
	}{
		{"6 commits, the third quartile", generic(6), []int{1, 2, 3}, 1},
		{"5 commits, the third quartile", generic(5), []int{1, 2, 3}, 0},
		{"fewer commits than the third quartile", generic(9), []int{1, 2, 10}, 0},
		{"3 packages that changed", generic(9), []int{1, 1, 0}, 0},
		{"packages that did not change, which leave the quartile as it is", generic(7),
			[]int{8, 9, 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 0},
		{"a Core subdomain", changedAs(coupling.Core, 9), []int{1, 2, 3}, 0},
		{"no subdomain", changedAs("", 9), []int{1, 2, 3}, 0},
		{"no history read", coupling.VolatilityEvidence{Subdomain: coupling.Generic, Commits: 9}, []int{1, 2, 3, 4}, 0},
	} {
		if found := AccidentalVolatilities(projectChangedIn(test.audited, test.others...)); len(found) != test.want {
			t.Errorf("with %s, found %v, want %d finding(s)", test.name, found, test.want)
		}
	}
}

func TestTheAccidentalVolatilitiesAreTheSameWhateverTheOrderOfThePackages(t *testing.T) {
	directories := []string{"auth", "billing", "cache", "db", "email", "files", "graph", "http"}
	find := func() []Issue {
		project := coupling.NewProject(appModule)
		for _, directory := range directories {
			project.AddPackage(appPackage(directory))
			project.Describe(appPackage(directory), coupling.Traits{Volatility: changedAs(coupling.Supporting, 7)})
		}
		return AccidentalVolatilities(project)
	}

	want := find()
	slices.Reverse(directories)
	if got := find(); len(want) != len(directories) || !slices.Equal(got, want) {
		t.Errorf("added backwards, the findings are\n%v, want the same %d\n%v", got, len(directories), want)
	}
}
