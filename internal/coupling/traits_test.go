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
