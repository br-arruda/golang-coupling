package output

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestThePanelSaysWhereTheVolatilityOfAPackageComesFrom(t *testing.T) {
	used := func(commits int) coupling.UseEvidence {
		change := coupling.UseChange{Altered: []string{"Name"}}
		return coupling.UseEvidence{Read: true, Wide: 2, Changes: slices.Repeat([]coupling.UseChange{change}, commits)}
	}
	for _, test := range []struct {
		name string
		of   coupling.Traits
		want panelVolatility
	}{
		{
			"a subdomain decides before any commit",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true, Commits: 1}, Used: used(1)},
			panelVolatility{Level: coupling.HighVolatility, Basis: "Core subdomain", Subdomain: coupling.Core,
				RestsOn: "The configuration declares the subdomain of the package, and that decides before any commit. In the window of the history, the last 6 months, 1 commit changed it, which does not move this level. This level weighs God Package, High Efferent Coupling and High Afferent Coupling, the issues of a large package, of many dependencies and of many dependents."},
		},
		{
			"with no history nothing is said of the commits",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Generic}},
			panelVolatility{Level: coupling.LowVolatility, Basis: "Generic subdomain", Subdomain: coupling.Generic,
				RestsOn: "The configuration declares the subdomain of the package, and that decides before any commit. This level weighs God Package, High Efferent Coupling and High Afferent Coupling, the issues of a large package, of many dependencies and of many dependents."},
		},
		{
			"a declared level",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, HistoryCut: true, Commits: 40}},
			panelVolatility{Level: coupling.MediumVolatility, Basis: "declared",
				RestsOn: "The configuration declares this level for the package, and that decides before any commit. In the window of the history, the last 6 months, at least 40 commits changed it, which do not move this level. This level weighs God Package, High Efferent Coupling and High Afferent Coupling, the issues of a large package, of many dependencies and of many dependents."},
		},
		{
			"the commits",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 9}},
			panelVolatility{Level: coupling.MediumVolatility, Basis: "9 commits",
				RestsOn: "The level comes from the commits that changed the package in the window of the history, the last 6 months: up to 5 is Low, up to 25 is Medium, and more is High. This level weighs God Package, High Efferent Coupling and High Afferent Coupling, the issues of a large package, of many dependencies and of many dependents.",
				LeftOut: "Commits that changed more than 8 packages are left out: they say little about any one of them. They still count for one thing: a change of what many packages use, or of a variable that another one writes."},
		},
		{
			"the commits, and those that changed what others use",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 30}, Used: used(4)},
			panelVolatility{Level: coupling.HighVolatility, Basis: "30 commits",
				RestsOn:       "The level comes from the commits that changed the package in the window of the history, the last 6 months: up to 5 is Low, up to 25 is Medium, and more is High. This level weighs God Package and High Efferent Coupling, the issues of a large package and of many dependencies.",
				LeftOut:       "Commits that changed more than 8 packages are left out: they say little about any one of them. They still count for one thing: a change of what many packages use, or of a variable that another one writes.",
				ForDependents: "The volatility of what others use of it is Low: 4 of 32 commits changed that, wide ones included. This level weighs High Afferent Coupling, the issue of many dependents."},
		},
		{
			"a history that is cut",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 3}},
			panelVolatility{Basis: "at least 3 commits",
				RestsOn: "The history lacks commits, so there may be more than these, and they do not tell the level. Its volatility is not known, and counts as High. This level weighs God Package, High Efferent Coupling and High Afferent Coupling, the issues of a large package, of many dependencies and of many dependents."},
		},
		{
			"nothing",
			coupling.Traits{},
			panelVolatility{Basis: "no evidence", RestsOn: "No history was read, and the configuration declares nothing of the package. Its volatility is not known, and counts as High. This level weighs God Package, High Efferent Coupling and High Afferent Coupling, the issues of a large package, of many dependencies and of many dependents."},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			project, order := analyzed(module), in("internal/order")
			project.AddPackage(order)
			project.Describe(order, test.of)
			panel := panelOf(project)
			panel.Months, panel.MostPackages = 6, 8
			var packages []struct{ Volatility panelVolatility }

			if err := json.Unmarshal([]byte(panelFields(t, panel)["packages"]), &packages); err != nil {
				t.Fatal(err)
			}

			if got := packages[0].Volatility; got != test.want {
				t.Errorf("the volatility is\n%+v\nwant\n%+v", got, test.want)
			}
		})
	}
}

func TestOfAPackageThatWasNotReadNothingIsSaidOfItsVolatility(t *testing.T) {
	order := in("internal/order")
	project := analyzed(module)
	project.AddPackage(order)
	refer(project, order, in("internal/order/tax"), coupling.Call)
	var packages []struct{ Volatility panelVolatility }

	if err := json.Unmarshal([]byte(panelFields(t, panelOf(project))["packages"]), &packages); err != nil {
		t.Fatal(err)
	}

	if got, want := packages[1].Volatility, (panelVolatility{Basis: "no evidence"}); got != want {
		t.Errorf("the volatility is %+v, want %+v", got, want)
	}
}

func TestTheWindowOfTheHistoryIsToldWithItsMonths(t *testing.T) {
	project, order := analyzed(module), in("internal/order")
	project.AddPackage(order)
	project.Describe(order, coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true, Commits: 2}})
	for months, want := range map[int]string{
		0:  "In the window of the history, 2 commits changed it",
		1:  "In the window of the history, the last month, 2 commits changed it",
		12: "In the window of the history, the last 12 months, 2 commits changed it",
	} {
		panel := panelOf(project)
		panel.Months = months

		if got := panelFields(t, panel)["packages"]; !strings.Contains(got, want) {
			t.Errorf("with %d months the package is\n%s\nwant in it %q", months, got, want)
		}
	}
}
