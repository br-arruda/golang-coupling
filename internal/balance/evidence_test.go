package balance

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestACascadingChangeRiskRestsOnTheHistoryWhenOnlyCommitsMakeItVolatile(t *testing.T) {
	for _, test := range []struct {
		name       string
		api, store coupling.VolatilityEvidence
		reference  coupling.Reference
		want       bool
	}{
		{"a target volatile by its commits", still, churned, linking, true},
		{"a target volatile by its commits, whatever the source is declared", core, churned, linking, true},
		{"a target of a Core subdomain, that changed often too", still,
			coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true, Commits: 31}, linking, false},
		{"a target declared volatile", still, declared, linking, false},
		{"a state shared with a source volatile by its commits", churned, still, writing, true},
		{"a state shared by two packages volatile by their commits", churned, churned, writing, true},
		{"a state shared with a source declared volatile", declared, still, writing, false},
		{"a state of a target volatile by its commits, shared with a source declared volatile", core, churned, writing, false},
		{"a state of a target declared stable, shared with a source volatile by its commits", churned,
			coupling.VolatilityEvidence{Override: coupling.LowVolatility}, writing, true},
		{"a state shared with a source that is declared, and not as volatile",
			coupling.VolatilityEvidence{Override: coupling.MediumVolatility}, churned, writing, true},
	} {
		got := onlyIssue(t, StrongCouplings(tiedPackages(test.api, test.store, test.reference)))

		if got.Kind != CascadingChangeRisk || got.RestsOnHistory() != test.want {
			t.Errorf("with %s, a %s rests on the history: %t, want a %s and %t",
				test.name, got.Kind, got.RestsOnHistory(), CascadingChangeRisk, test.want)
		}
	}
}

func TestOnlyTheKindsThatReadTheCommitsRestOnTheHistory(t *testing.T) {
	for kind, want := range map[Kind]bool{
		GlobalComplexity:     false,
		CascadingChangeRisk:  false,
		HighEfferentCoupling: false,
		HighAfferentCoupling: false,
		GodPackage:           false,
		PrimitiveObsession:   false,
		HiddenCoupling:       true,
		AccidentalVolatility: true,
	} {
		if got := (Issue{Kind: kind}).RestsOnHistory(); got != want {
			t.Errorf("a %s rests on the history: %t, want %t", kind, got, want)
		}
	}
}

func TestAnIssueIsAtItsWorstCaseWhenAVolatilityThatIsNotKnownKeepsItsSeverity(t *testing.T) {
	cutShort := coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 3}
	for _, test := range []struct {
		name     string
		evidence coupling.VolatilityEvidence
		want     bool
	}{
		{"of which nothing is known", nothingKnown, true},
		{"with few commits in a history that is cut", cutShort, true},
		{"with many commits in a history that is cut", cut, false},
		{"that is stable", still, false},
		{"that changed", changing, false},
		{"that changed often", churned, false},
		{"of a Core subdomain", core, false},
	} {
		found := hubOfAllKinds(30, test.evidence)
		strong := onlyIssue(t, StrongCouplings(tiedPackages(still, test.evidence, linking)))
		found[strong.Kind] = strong

		if len(found) != 4 {
			t.Fatalf("a package %s has the issues %v, want 4", test.name, found)
		}
		for kind, issue := range found {
			if got := issue.AtWorstCase(); got != test.want {
				t.Errorf("a %s %s of a package %s is at its worst case: %t, want %t", issue.Severity, kind, test.name, got, test.want)
			}
		}
	}
}

func TestAnEntrypointIsNotAtAWorstCase(t *testing.T) {
	project := wiredTo(90)
	project.Describe(appPackage("app"), coupling.Traits{Command: true})

	if got := onlyIssue(t, Structure(project, defaultLimits)); got.AtWorstCase() || got.Severity != Low {
		t.Errorf("the %s issue of an entrypoint is at its worst case: %t, want a Low one that is not", got.Severity, got.AtWorstCase())
	}
}
