package coupling

import (
	"reflect"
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
		Exports:    ExportEvidence{Read: true, Commits: 2, Changed: []string{"New"}},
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

func TestTheVolatilityOfWhatAPackageExportsCountsOnlyTheCommitsThatChangedIt(t *testing.T) {
	history, cut := VolatilityEvidence{HistoryRead: true, Commits: 423}, VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 423}
	for _, test := range []struct {
		name    string
		whole   VolatilityEvidence
		exports ExportEvidence
		want    Volatility
	}{
		{"5 commits", history, ExportEvidence{Read: true, Commits: 5}, LowVolatility},
		{"6 commits", history, ExportEvidence{Read: true, Commits: 6}, MediumVolatility},
		{"25 commits", history, ExportEvidence{Read: true, Commits: 25}, MediumVolatility},
		{"26 commits", history, ExportEvidence{Read: true, Commits: 26}, HighVolatility},
		{"no commit that was looked at", history, ExportEvidence{}, HighVolatility},
		{"25 commits of a history that is cut", cut, ExportEvidence{Read: true, Commits: 25}, UnknownVolatility},
		{"26 commits of a history that is cut", cut, ExportEvidence{Read: true, Commits: 26}, HighVolatility},
		{"a subdomain", VolatilityEvidence{Subdomain: Core, HistoryRead: true, Commits: 423}, ExportEvidence{Read: true}, HighVolatility},
		{"a level that the project declared", VolatilityEvidence{Override: MediumVolatility, HistoryRead: true}, ExportEvidence{Read: true}, MediumVolatility},
		{"no history", VolatilityEvidence{}, ExportEvidence{}, UnknownVolatility},
	} {
		traits := Traits{Volatility: test.whole, Exports: test.exports}

		got := traits.VolatilityOfExports()

		if got.Volatility() != test.want || got.Basis() != test.whole.Basis() {
			t.Errorf("with %s, what the package exports is %s by its %s, want %s by its %s",
				test.name, got.Volatility(), got.Basis(), test.want, test.whole.Basis())
		}
		if traits.Volatility != test.whole {
			t.Errorf("with %s, the volatility of the package became %+v", test.name, traits.Volatility)
		}
	}
}

func TestADeclarationIsToldAsUnchangedOnlyWhenTheWholeWindowWasLookedAt(t *testing.T) {
	whole, cut := VolatilityEvidence{HistoryRead: true}, VolatilityEvidence{HistoryRead: true, HistoryCut: true}
	exports := ExportEvidence{Read: true, Commits: 1, Changed: []string{"Limit", "Order.Total"}}
	for _, test := range []struct {
		name   string
		traits Traits
		names  []string
		want   bool
	}{
		{"a name that no commit changed", Traits{Volatility: whole, Exports: exports}, []string{"Rate"}, true},
		{"names that no commit changed", Traits{Volatility: whole, Exports: exports}, []string{"Rate", "Order"}, true},
		{"a name that a commit changed", Traits{Volatility: whole, Exports: exports}, []string{"Limit"}, false},
		{"a name that a commit changed, among others", Traits{Volatility: whole, Exports: exports}, []string{"Rate", "Limit"}, false},
		{"a history that is cut", Traits{Volatility: cut, Exports: exports}, []string{"Rate"}, false},
		{"a package that was not looked at", Traits{Volatility: whole}, []string{"Rate"}, false},
	} {
		if got := test.traits.LeftUnchanged(test.names...); got != test.want {
			t.Errorf("with %s, %q is left unchanged: %t, want %t", test.name, test.names, got, test.want)
		}
	}
}
