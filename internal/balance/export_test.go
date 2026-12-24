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

// mostlyGenerated is what is known of the exports of a package that was not read because a tool wrote most of its files.
var mostlyGenerated = coupling.ExportEvidence{Generated: 9, Files: 11}

// unreadable is what is known of the exports of a package whose files had earlier versions that could not be read.
var unreadable = coupling.ExportEvidence{Unreadable: true}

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

func TestAHubSaysWhyWhatItExportsWasNotRead(t *testing.T) {
	const (
		generated = " Every commit counts, because most files of the package are generated (9 of 11), " +
			"and what its commits changed of what it exports was not read."
		failed = " Every commit counts, because the earlier versions of the files of the package could not be read, " +
			"and neither could what its commits changed of what it exports."
	)
	for _, test := range []struct {
		volatility coupling.VolatilityEvidence
		exports    coupling.ExportEvidence
		want       Severity
		rests      string
	}{
		{churned, mostlyGenerated, High,
			"Its volatility is High (commits in the window of the history: 31), so the severity is not lowered." + generated},
		{still, mostlyGenerated, Low, "Its volatility is Low (commits in the window of the history: 1), " +
			"so this is acceptable, and only risky if the package becomes volatile." + generated},
		{core, mostlyGenerated, High, "Its volatility is High (Core subdomain), so the severity is not lowered."},
		{churned, unreadable, High,
			"Its volatility is High (commits in the window of the history: 31), so the severity is not lowered." + failed},
		{core, unreadable, High, "Its volatility is High (Core subdomain), so the severity is not lowered."},
	} {
		for kind, got := range hubDescribed(20, coupling.Traits{Volatility: test.volatility, Exports: test.exports}) {
			if got.Severity != test.want {
				t.Errorf("with %+v, the %s is %s, want %s", test.volatility, kind, got.Severity, test.want)
			}
			if kind == HighAfferentCoupling {
				if want := "45 other packages of the project depend on this one (threshold: 20). " + test.rests; got.Description != want {
					t.Errorf("the description is\n%q, want\n%q", got.Description, want)
				}
			} else if strings.Contains(got.Description, "Every commit") {
				t.Errorf("the description of the %s is %q, which does not rest on what the package exports", kind, got.Description)
			}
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

func TestAWriteOfAVariableIsACascadeOnlyWhenTheHistoryChangedTheVariable(t *testing.T) {
	const (
		written  = "Functional coupling to a distant package: writes the variable Limit at api/api.go:12"
		ofSource = "high volatility of the package, commits in the window of the history: 31"
		ofTarget = "high volatility of the other package, commits in the window of the history: 31"
		notRead  = "; every commit counts, because most files of the other package are generated (9 of 11), " +
			"and what its commits changed of what it exports was not read"
		failed = "; every commit counts, because the earlier versions of the files of the other package could not be read, " +
			"and neither could what its commits changed of what it exports"
	)
	again := coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 13, Name: "Limit"}
	other := coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 14, Name: "Rate"}
	unread := coupling.ExportEvidence{}
	for _, test := range []struct {
		name       string
		api, store coupling.VolatilityEvidence
		exports    coupling.ExportEvidence
		references []coupling.Reference
		isCascade  bool
		text       string
	}{
		{"that no commit changed, of a target that changed often", still, churned, exported(9, "Limits", "Order.Limit"), []coupling.Reference{writing}, false,
			written + " (" + ofTarget + "; no commit of the window changed the variable, so the severity is Medium at most)."},
		{"that no commit changed, by a source that changed often", churned, still, exported(0), []coupling.Reference{writing, reading}, false,
			written + " (" + ofSource + "; no commit of the window changed the variable, so the severity is Medium at most)."},
		{"that no commit changed, by a source that changed often, of a target declared stable", churned,
			coupling.VolatilityEvidence{Override: coupling.LowVolatility}, exported(0), []coupling.Reference{writing}, false,
			written + " (" + ofSource + "; no commit of the window changed the variable, so the severity is Medium at most)."},
		{"that no commit changed, twice", still, churned, exported(0), []coupling.Reference{writing, again}, false,
			written + ", one of 2 strong references (" + ofTarget + "; no commit of the window changed the variable, so the severity is Medium at most)."},
		{"and of another, none changed", still, churned, exported(1, "Order"), []coupling.Reference{writing, other}, false,
			written + ", one of 2 strong references (" + ofTarget + "; no commit of the window changed any of the 2 variables, so the severity is Medium at most)."},
		{"that a commit changed", still, churned, exported(1, "Limit"), []coupling.Reference{writing}, true, written + " (" + ofTarget + ")."},
		{"and of another, which a commit changed", churned, still, exported(1, "Rate"), []coupling.Reference{writing, other}, true,
			written + ", one of 2 strong references (" + ofSource + ")."},
		{"of a target whose commits were not looked at", still, churned, unread, []coupling.Reference{writing}, true, written + " (" + ofTarget + ")."},
		{"of a target that is mostly generated", still, churned, mostlyGenerated, []coupling.Reference{writing}, true,
			written + " (" + ofTarget + notRead + ")."},
		{"of a target that is mostly generated, by a source that changed often", churned, still, mostlyGenerated, []coupling.Reference{writing}, true,
			written + " (" + ofSource + notRead + ")."},
		{"of a target whose earlier files could not be read", still, churned, unreadable, []coupling.Reference{writing}, true,
			written + " (" + ofTarget + failed + ")."},
		{"of a Core target that is mostly generated", still, core, mostlyGenerated, []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, Core subdomain)."},
		{"of a target that is mostly generated, beside a linkname", still, churned, mostlyGenerated, []coupling.Reference{writing, linking}, true,
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references (" + ofTarget + ")."},
		{"that no commit changed, by a source declared volatile", declared, churned, exported(0), []coupling.Reference{writing}, true,
			written + " (both packages are volatile; " + ofTarget + "; high volatility of the package, declared by the project)."},
		{"that no commit changed, of a Core target", still, core, exported(0), []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, Core subdomain)."},
		{"that no commit changed, in a history that is cut", still, cut, exported(0), []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, commits in the window of the history: at least 31)."},
		{"that no commit changed, beside a linkname", still, churned, exported(0), []coupling.Reference{writing, linking}, true,
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references (" + ofTarget + ")."},
	} {
		project := tiedPackages(test.api, test.store, test.references...)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.store, Exports: test.exports})

		got := onlyIssue(t, StrongCouplings(project))

		kind, severity, score := GlobalComplexity, Medium, 0.5
		if test.isCascade {
			kind, severity, score = CascadingChangeRisk, High, 0
		}
		if got.Kind != kind || got.Severity != severity || got.Score != score {
			t.Errorf("a write of a variable %s is a %s %s of score %v, want a %s %s of score %v",
				test.name, got.Severity, got.Kind, got.Score, severity, kind, score)
		}
		if got.Description != test.text {
			t.Errorf("of a write of a variable %s, the description is\n%q, want\n%q", test.name, got.Description, test.text)
		}
		if !test.isCascade && (got.AtWorstCase() || got.RestsOnHistory()) {
			t.Errorf("a write of a variable %s is at its worst case: %t, and rests on the history: %t; want neither",
				test.name, got.AtWorstCase(), got.RestsOnHistory())
		}
	}
}

func TestAWriteOfAVariableThatIsNoCascadeAnywayIsAsItWas(t *testing.T) {
	for _, evidence := range []coupling.VolatilityEvidence{nothingKnown, changing, still} {
		looked, before := tiedPackages(still, evidence, writing), tiedPackages(still, evidence, writing)
		looked.Describe(appPackage("store"), coupling.Traits{Volatility: evidence, Exports: exported(0)})

		if got, want := onlyIssue(t, StrongCouplings(looked)), onlyIssue(t, StrongCouplings(before)); got != want {
			t.Errorf("with %+v and no commit that changed the variable, the finding is\n%+v, want it as without looking\n%+v", evidence, got, want)
		}
	}
}
