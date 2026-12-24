package balance

import (
	"fmt"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// projectChangedIn is a project in which the package audited has this evidence, and others, not classified, changed in
// three commits on each of these numbers of days.
func projectChangedIn(audited coupling.VolatilityEvidence, others ...int) *coupling.Project {
	project := coupling.NewProject(appModule)
	add := func(directory string, evidence coupling.VolatilityEvidence) {
		project.AddPackage(appPackage(directory))
		project.Describe(appPackage(directory), coupling.Traits{Volatility: evidence})
	}
	add("audited", audited)
	for i, days := range others {
		add(fmt.Sprintf("other%d", i), coupling.VolatilityEvidence{HistoryRead: true, Commits: 3 * days, Days: days})
	}
	return project
}

func changedAs(subdomain coupling.Subdomain, days, commits int) coupling.VolatilityEvidence {
	return coupling.VolatilityEvidence{Subdomain: subdomain, HistoryRead: true, Commits: commits, Days: days}
}

func TestAStableSubdomainThatKeepsChangingHasAccidentalVolatility(t *testing.T) {
	const action = "Separate volatile policy from stable supporting/generic implementation."
	for _, test := range []struct {
		subdomain   coupling.Subdomain
		cut         bool
		description string
	}{
		{coupling.Supporting, false,
			"The package is Supporting but changed on 9 days, in 14 commits (top-quartile threshold: 8 days)."},
		{coupling.Generic, false,
			"The package is Generic but changed on 9 days, in 14 commits (top-quartile threshold: 8 days)."},
		{coupling.Generic, true,
			"The package is Generic but changed on at least 9 days, in at least 14 commits (top-quartile threshold: 8 days)."},
	} {
		// Of the days 1, 2, 3, 4, 5, 7, 8 and 9, the third quartile is the seventh, at the position 8*3/4 from zero.
		audited := changedAs(test.subdomain, 9, 14)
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

func TestAPackageHasAccidentalVolatilityOnlyFromTheThirdQuartileAndSixDaysOn(t *testing.T) {
	generic := func(days int) coupling.VolatilityEvidence { return changedAs(coupling.Generic, days, days) }
	for _, test := range []struct {
		name    string
		audited coupling.VolatilityEvidence
		others  []int
		want    int
	}{
		{"6 days, the third quartile", generic(6), []int{1, 2, 3}, 1},
		{"5 days, the third quartile", generic(5), []int{1, 2, 3}, 0},
		{"fewer days than the third quartile", generic(9), []int{1, 2, 10}, 0},
		{"many commits of one day", changedAs(coupling.Generic, 1, 99), []int{1, 1, 1}, 0},
		{"many commits of 5 days", changedAs(coupling.Generic, 5, 99), []int{1, 2, 3}, 0},
		{"the most commits, on fewer days than the third quartile", changedAs(coupling.Generic, 7, 99), []int{1, 8, 9}, 0},
		{"3 packages that changed", generic(9), []int{1, 1, 0}, 0},
		{"packages that did not change, which leave the quartile as it is", generic(7),
			[]int{8, 9, 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 0},
		{"a Core subdomain", changedAs(coupling.Core, 9, 9), []int{1, 2, 3}, 0},
		{"no subdomain", changedAs("", 9, 9), []int{1, 2, 3}, 0},
		{"no history read", coupling.VolatilityEvidence{Subdomain: coupling.Generic, Commits: 9, Days: 9}, []int{1, 2, 3, 4}, 0},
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
			project.Describe(appPackage(directory), coupling.Traits{Volatility: changedAs(coupling.Supporting, 7, 7)})
		}
		return AccidentalVolatilities(project)
	}

	want := find()
	slices.Reverse(directories)
	if got := find(); len(want) != len(directories) || !slices.Equal(got, want) {
		t.Errorf("added backwards, the findings are\n%v, want the same %d\n%v", got, len(directories), want)
	}
}
