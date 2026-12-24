package output

import (
	"encoding/json"
	"slices"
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
				RestsOn: "The configuration declares the subdomain of the package, and that decides before any commit. In the window of the history 1 commit changed it, which does not move this level."},
		},
		{
			"with no history nothing is said of the commits",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Generic}},
			panelVolatility{Level: coupling.LowVolatility, Basis: "Generic subdomain", Subdomain: coupling.Generic,
				RestsOn: "The configuration declares the subdomain of the package, and that decides before any commit."},
		},
		{
			"a declared level",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, HistoryCut: true, Commits: 40}},
			panelVolatility{Level: coupling.MediumVolatility, Basis: "declared",
				RestsOn: "The configuration declares this level for the package, and that decides before any commit. In the window of the history at least 40 commits changed it, which do not move this level."},
		},
		{
			"the commits",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 9}},
			panelVolatility{Level: coupling.MediumVolatility, Basis: "9 commits",
				RestsOn: "The level comes from the commits that changed the package in the window of the history, the wide ones left out: up to 5 is Low, up to 25 is Medium, and more is High."},
		},
		{
			"the commits, and those that changed what others use",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 30}, Used: used(4)},
			panelVolatility{Level: coupling.HighVolatility, Basis: "30 commits",
				RestsOn:       "The level comes from the commits that changed the package in the window of the history, the wide ones left out: up to 5 is Low, up to 25 is Medium, and more is High.",
				ForDependents: "The volatility of what others use of it is Low: 4 of 32 commits changed that, wide ones included."},
		},
		{
			"a history that is cut",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 3}},
			panelVolatility{Basis: "at least 3 commits",
				RestsOn:       "The history lacks commits, so there may be more than these, and they do not tell the level.",
				ForDependents: "Its volatility is not known, and counts as High."},
		},
		{
			"nothing",
			coupling.Traits{},
			panelVolatility{Basis: "no evidence", RestsOn: "No history was read, and the configuration declares nothing of the package.",
				ForDependents: "Its volatility is not known, and counts as High."},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			project, order := analyzed(module), in("internal/order")
			project.AddPackage(order)
			project.Describe(order, test.of)
			var packages []struct{ Volatility panelVolatility }

			if err := json.Unmarshal([]byte(panelFields(t, panelOf(project))["packages"]), &packages); err != nil {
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
