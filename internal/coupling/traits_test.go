package coupling

import (
	"reflect"
	"slices"
	"testing"
)

func TestTheProjectKeepsWhatWasLearnedOfItsPackages(t *testing.T) {
	project := NewProject(app)
	server, store, http := packageIn(app, "server"), packageIn(app, "store"), Package{ImportPath: "net/http"}
	want := Traits{
		Directory:  "/src/app/server",
		Command:    true,
		Functions:  12,
		Types:      3,
		Signatures: []Signature{{Name: "New", File: "server/server.go", Line: 3, Parameters: 2, Basic: 1}},
		Prelude:    true,
		Volatility: VolatilityEvidence{Subdomain: Core, Override: LowVolatility, HistoryRead: true, Commits: 7},
		Used:       altering("New", "New"),
	}

	project.Describe(server, want)
	project.Describe(http, want)

	if got, described := project.Traits(server); !reflect.DeepEqual(got, want) || !described {
		t.Errorf("of the package that was described the project knows %+v, %t; want %+v, true", got, described, want)
	}
	for _, pkg := range []Package{store, http} {
		if got, described := project.Traits(pkg); !reflect.DeepEqual(got, Traits{}) || described {
			t.Errorf("of %s, not described or not of the project, the project knows %+v, %t; want nothing", pkg.ImportPath, got, described)
		}
	}
}

func TestTheVolatilityOfAPackageComesFromTheStrongestEvidence(t *testing.T) {
	for _, test := range []struct {
		evidence VolatilityEvidence
		want     Volatility
		basis    Basis
		name     string
	}{
		{VolatilityEvidence{Subdomain: Supporting, Override: HighVolatility, HistoryRead: true, Commits: 30}, LowVolatility, SubdomainBasis, "Subdomain"},
		{VolatilityEvidence{Subdomain: Core}, HighVolatility, SubdomainBasis, "Subdomain"},
		{VolatilityEvidence{Override: MediumVolatility, HistoryRead: true, Commits: 30}, MediumVolatility, OverrideBasis, "Override"},
		{VolatilityEvidence{HistoryRead: true, Commits: 30}, HighVolatility, HistoryBasis, "History"},
		{VolatilityEvidence{HistoryRead: true}, LowVolatility, HistoryBasis, "History"},
		{VolatilityEvidence{}, UnknownVolatility, NoBasis, "None"},
	} {
		if got, basis := test.evidence.Volatility(), test.evidence.Basis(); got != test.want || basis != test.basis || string(basis) != test.name {
			t.Errorf("%+v gives %s from %q, want %s from %q", test.evidence, got, basis, test.want, test.name)
		}
	}
}

func TestTheCommitsOfAHistoryThatIsCutAreALowerBound(t *testing.T) {
	for _, test := range []struct {
		evidence VolatilityEvidence
		want     Volatility
	}{
		{VolatilityEvidence{HistoryRead: true, HistoryCut: true}, UnknownVolatility},
		{VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 25}, UnknownVolatility},
		{VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 26}, HighVolatility},
		{VolatilityEvidence{Override: MediumVolatility, HistoryRead: true, HistoryCut: true}, MediumVolatility},
		{VolatilityEvidence{Subdomain: Generic, HistoryRead: true, HistoryCut: true, Commits: 26}, LowVolatility},
	} {
		if got := test.evidence.Volatility(); got != test.want {
			t.Errorf("%+v gives %s, want %s", test.evidence, got, test.want)
		}
	}
}

func TestTheVolatilityForTheDependentsCountsOnlyTheCommitsThatChangedWhatTheyUse(t *testing.T) {
	history, cut := VolatilityEvidence{HistoryRead: true, Commits: 423}, VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 423}
	few := VolatilityEvidence{HistoryRead: true, Commits: 1}
	for _, test := range []struct {
		name  string
		whole VolatilityEvidence
		used  UseEvidence
		want  Volatility
	}{
		{"5 commits", history, altering(slices.Repeat([]string{"New"}, 5)...), LowVolatility},
		{"6 commits", history, altering(slices.Repeat([]string{"New"}, 6)...), MediumVolatility},
		{"25 commits", history, altering(slices.Repeat([]string{"New"}, 25)...), MediumVolatility},
		{"26 commits", history, altering(slices.Repeat([]string{"New"}, 26)...), HighVolatility},
		{"no commit that was looked at", history, UseEvidence{}, HighVolatility},
		{"commits of which nobody could read what they changed", few, UseEvidence{Unreadable: true, Wide: 4}, LowVolatility},
		{"wide commits of which nobody could read what they changed", few, UseEvidence{Unreadable: true, Wide: 5}, MediumVolatility},
		{"wide commits of a package that nobody looked at", few, UseEvidence{Wide: 5}, LowVolatility},
		{"25 commits of a history that is cut", cut, altering(slices.Repeat([]string{"New"}, 25)...), UnknownVolatility},
		{"26 commits of a history that is cut", cut, altering(slices.Repeat([]string{"New"}, 26)...), HighVolatility},
		{"a subdomain", VolatilityEvidence{Subdomain: Core, HistoryRead: true, Commits: 423}, UseEvidence{Read: true}, HighVolatility},
		{"a level that the project declared", VolatilityEvidence{Override: MediumVolatility, HistoryRead: true}, UseEvidence{Read: true}, MediumVolatility},
		{"no history", VolatilityEvidence{}, UseEvidence{}, UnknownVolatility},
	} {
		traits := Traits{Volatility: test.whole, Used: test.used}

		got := traits.VolatilityForDependents()

		if got.Volatility() != test.want || got.Basis() != test.whole.Basis() {
			t.Errorf("with %s, what the dependents use is %s by its %s, want %s by its %s",
				test.name, got.Volatility(), got.Basis(), test.want, test.whole.Basis())
		}
		if traits.Volatility != test.whole {
			t.Errorf("with %s, the volatility of the package became %+v", test.name, traits.Volatility)
		}
	}
}

func TestADeclarationIsToldAsUnchangedOnlyWhenTheWholeWindowWasLookedAt(t *testing.T) {
	whole, cut := VolatilityEvidence{HistoryRead: true}, VolatilityEvidence{HistoryRead: true, HistoryCut: true}
	used := UseEvidence{Read: true, Changes: []UseChange{{Altered: []string{"Limit", "Order.Total"}}}}
	for _, test := range []struct {
		name   string
		traits Traits
		names  []string
		want   bool
	}{
		{"a name that no commit changed", Traits{Volatility: whole, Used: used}, []string{"Rate"}, true},
		{"names that no commit changed", Traits{Volatility: whole, Used: used}, []string{"Rate", "Order"}, true},
		{"a name that a commit changed", Traits{Volatility: whole, Used: used}, []string{"Limit"}, false},
		{"a name that a commit changed, among others", Traits{Volatility: whole, Used: used}, []string{"Rate", "Limit"}, false},
		{"a history that is cut", Traits{Volatility: cut, Used: used}, []string{"Rate"}, false},
		{"a commit that may have changed any", Traits{Volatility: whole, Used: UseEvidence{Read: true, Changes: []UseChange{{Unparsed: true}}}}, []string{"Rate"}, false},
		{"a package that was not looked at", Traits{Volatility: whole}, []string{"Rate"}, false},
	} {
		if got := test.traits.LeftUnchanged(test.names...); got != test.want {
			t.Errorf("with %s, %q is left unchanged: %t, want %t", test.name, test.names, got, test.want)
		}
	}
}

func TestACommitIsUncertainWhenOnlyAFileThatCouldNotBeParsedMakesItCount(t *testing.T) {
	limit, rate := []string{"Limit"}, []string{"Rate"}
	used := UseEvidence{Read: true, Changes: []UseChange{
		{Altered: limit}, {Renamed: rate}, {Altered: rate, Unparsed: true}, {Unparsed: true}, {Altered: []string{"Limit", "Rate"}, Renamed: []string{"Total"}},
	}}

	if uncertain, unparsed := used.Uncertain(), used.Unparsed(); uncertain != 1 || unparsed != 2 {
		t.Errorf("%d commits are uncertain and %d have a file that could not be parsed, want 1 and 2", uncertain, unparsed)
	}
	for _, test := range []struct {
		names []string
		want  int
	}{{limit, 2}, {rate, 2}, {[]string{"Limit", "Rate"}, 3}, {[]string{"Total"}, 0}} {
		if got := used.Altering(test.names...); got != test.want {
			t.Errorf("%d commits changed one of %q, want %d", got, test.names, test.want)
		}
	}
}
