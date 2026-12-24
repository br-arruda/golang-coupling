package balance

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// exported is what commits did to what a package exports, so many of them and to these declarations.
func exported(commits int, names ...string) coupling.ExportEvidence {
	return coupling.ExportEvidence{Read: true, Commits: commits, Changed: names}
}

func TestTheSeverityOfAHubFollowsTheCommitsThatChangedWhatItExports(t *testing.T) {
	const (
		stable  = "Low, so this is acceptable, and only risky if what it exports becomes volatile."
		changed = "Medium, so the severity is Medium at most."
		kept    = "High, so the severity is not lowered."
		unknown = "not known, and what is not known is not taken as stable, so the severity is not lowered."
	)
	for _, test := range []struct {
		whole   coupling.VolatilityEvidence
		exports int
		want    Severity
		worst   bool
		rests   string
	}{
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 423}, 4, Low, false,
			"The package changed in 423 commits of the window of the history, and 4 of them changed what it exports: the volatility of that is " + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 1}, 0, Low, false,
			"The package changed in 1 commit of the window of the history, and 0 of them changed what it exports: the volatility of that is " + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 27}, 6, Medium, false,
			"The package changed in 27 commits of the window of the history, and 6 of them changed what it exports: the volatility of that is " + changed},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 27}, 26, High, false,
			"The package changed in 27 commits of the window of the history, and 26 of them changed what it exports: the volatility of that is " + kept},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 40}, 4, High, true,
			"The package changed in at least 40 commits of the window of the history, and at least 4 of them changed what it exports: the volatility of that is " + unknown},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 40}, 26, High, false,
			"The package changed in at least 40 commits of the window of the history, and at least 26 of them changed what it exports: the volatility of that is " + kept},
		{coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true, Commits: 40}, 0, High, false,
			"Its volatility is High (Core subdomain), so the severity is not lowered."},
		{coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, Commits: 40}, 30, Medium, false,
			"Its volatility is Medium (declared by the project), so the severity is Medium at most."},
	} {
		project := usedBy(41)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.whole, Exports: exported(test.exports)})

		got := onlyIssue(t, Structure(project, defaultLimits))

		if got.Kind != HighAfferentCoupling || got.Severity != test.want || got.AtWorstCase() != test.worst || got.RestsOnHistory() {
			t.Errorf("with %+v and %d commits that changed what it exports, the finding is a %s %s, at its worst case: %t; want a %s one, %t",
				test.whole, test.exports, got.Severity, got.Kind, got.AtWorstCase(), test.want, test.worst)
		}
		if want := "41 other packages of the project depend on this one (threshold: 20). " + test.rests; got.Description != want {
			t.Errorf("the description is\n%q, want\n%q", got.Description, want)
		}
		if idle := got.Action == "No action needed while what it exports stays stable."; idle != (got.Severity == Low) {
			t.Errorf("a %s finding has the action %q", got.Severity, got.Action)
		}
	}
}

func TestOnlyTheDependentsOfAPackageAreWeighedByWhatItExports(t *testing.T) {
	for kind, got := range hubDescribed(20, coupling.Traits{Volatility: churned, Exports: exported(0)}) {
		want := High
		if kind == HighAfferentCoupling {
			want = Low
		}
		if got.Severity != want {
			t.Errorf("the %s of a package that changed often and exports the same is %s, want %s: %s", kind, got.Severity, want, got.Description)
		}
		if of := strings.Contains(got.Description, "what it exports"); of != (kind == HighAfferentCoupling) {
			t.Errorf("the description of the %s is %q", kind, got.Description)
		}
	}
}
