package balance

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// altering is the evidence of so many commits, each of which changed one of these declarations that others use.
func altering(names ...string) coupling.UseEvidence {
	used := coupling.UseEvidence{Read: true}
	for _, name := range names {
		used.Changes = append(used.Changes, coupling.UseChange{Altered: []string{name}})
	}
	return used
}

// usedAfter is the evidence of a package that so many commits changed in what others use, and so many wide ones besides those
// of its volatility.
func usedAfter(changes, wide int) coupling.UseEvidence {
	used := altering(slices.Repeat([]string{"Open"}, changes)...)
	used.Wide = wide
	return used
}

// unreadable is what is known of a package whose files had earlier versions that could not be read.
var unreadable = coupling.UseEvidence{Unreadable: true}

// unreadableAfter is unreadable for a package that so many wide commits changed besides those of its volatility.
func unreadableAfter(wide int) coupling.UseEvidence {
	return coupling.UseEvidence{Unreadable: true, Wide: wide}
}

// unparsed is a commit with a version of a file that could not be parsed.
var unparsed = coupling.UseChange{Unparsed: true}

func TestTheSeverityOfAHubFollowsTheCommitsThatChangedWhatOthersUse(t *testing.T) {
	const (
		stable  = "Low, so this is acceptable, and only risky if what they use becomes volatile."
		changed = "Medium, so the severity is Medium at most."
		kept    = "High, so the severity is not lowered."
		unknown = "not known, and what is not known is not taken as stable, so the severity is not lowered."
		window  = " of the window of the history, wide ones included, and "
		level   = " that another package uses today: the volatility of what they use is "
	)
	mayHave := func(evidence coupling.UseEvidence, commits int) coupling.UseEvidence {
		evidence.Changes = append(evidence.Changes, slices.Repeat([]coupling.UseChange{unparsed}, commits)...)
		return evidence
	}
	for _, test := range []struct {
		whole coupling.VolatilityEvidence
		used  coupling.UseEvidence
		want  Severity
		worst bool
		rests string
	}{
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 423}, usedAfter(0, 12), Low, false,
			"The package changed in 435 commits" + window + "none of them changed a declaration" + level + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 423}, usedAfter(5, 0), Low, false,
			"The package changed in 423 commits" + window + "5 of them changed a declaration" + level + stable},
		{coupling.VolatilityEvidence{HistoryRead: true}, usedAfter(0, 0), Low, false,
			"The package changed in 0 commits" + window + "none of them changed a declaration" + level + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 1}, usedAfter(0, 0), Low, false,
			"The package changed in 1 commit" + window + "it changed no declaration" + level + stable},
		{coupling.VolatilityEvidence{HistoryRead: true}, usedAfter(1, 1), Low, false,
			"The package changed in 1 commit" + window + "it changed a declaration" + level + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 2}, usedAfter(6, 9), Medium, false,
			"The package changed in 11 commits" + window + "6 of them changed a declaration" + level + changed},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 27}, usedAfter(26, 0), High, false,
			"The package changed in 27 commits" + window + "26 of them changed a declaration" + level + kept},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 1}, mayHave(usedAfter(0, 0), 1), Low, false,
			"The package changed in 1 commit" + window + "it may have changed a declaration that another package uses today, " +
				"as a version of a file could not be parsed: the volatility of what they use is " + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 27}, mayHave(usedAfter(0, 0), 26), High, false,
			"The package changed in 27 commits" + window + "26 of them may have changed a declaration that another package uses today, " +
				"as a version of a file could not be parsed: the volatility of what they use is " + kept},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 27}, mayHave(usedAfter(4, 0), 2), Medium, false,
			"The package changed in 27 commits" + window + "6 of them changed a declaration that another package uses today, " +
				"counting 2 that may have, as a version of a file could not be parsed: the volatility of what they use is " + changed},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 38}, usedAfter(4, 2), High, true,
			"The package changed in at least 40 commits" + window + "at least 4 of them changed a declaration" + level + unknown},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 1}, usedAfter(0, 0), High, true,
			"The package changed in at least 1 commit" + window + "none of those that were read changed a declaration" + level + unknown},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 40}, usedAfter(26, 0), High, false,
			"The package changed in at least 40 commits" + window + "at least 26 of them changed a declaration" + level + kept},
		{coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true, Commits: 40}, usedAfter(0, 0), High, false,
			"Its volatility is High (Core subdomain), so the severity is not lowered."},
		{coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, Commits: 40}, usedAfter(30, 0), Medium, false,
			"Its volatility is Medium (declared by the project), so the severity is Medium at most."},
	} {
		project := usedBy(41)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.whole, Used: test.used})

		got := onlyIssue(t, Structure(project, defaultLimits))

		if got.Kind != HighAfferentCoupling || got.Severity != test.want || got.AtWorstCase() != test.worst || got.RestsOnHistory() {
			t.Errorf("with %+v and %d commits that changed what others use, the finding is a %s %s, at its worst case: %t; want a %s one, %t",
				test.whole, len(test.used.Changes), got.Severity, got.Kind, got.AtWorstCase(), test.want, test.worst)
		}
		if want := "41 other packages of the project depend on this one (threshold: 20). " + test.rests; got.Description != want {
			t.Errorf("the description is\n%q, want\n%q", got.Description, want)
		}
		if idle := got.Action == "No action needed while what the others use stays stable."; idle != (got.Severity == Low) {
			t.Errorf("a %s finding has the action %q", got.Severity, got.Action)
		}
	}
}

func TestAHubSaysWhyWhatOthersUseOfItWasNotRead(t *testing.T) {
	const failed = " because the earlier versions of the files of the package could not be read, " +
		"and neither could what its commits changed of what others use."
	const every = " Every commit counts," + failed
	for _, test := range []struct {
		volatility coupling.VolatilityEvidence
		used       coupling.UseEvidence
		want       Severity
		rests      string
	}{
		{churned, unreadable, High, "Its volatility is High (commits in the window of the history: 31), so the severity is not lowered." + every},
		{still, unreadable, Low, "Its volatility is Low (commits in the window of the history: 1), " +
			"so this is acceptable, and only risky if the package becomes volatile." + every},
		{still, unreadableAfter(5), Medium, "Its volatility is Medium (commits in the window of the history: 6), so the severity is Medium at most. " +
			"Every commit counts, the 5 wide ones too," + failed},
		{still, unreadableAfter(1), Low, "Its volatility is Low (commits in the window of the history: 2), " +
			"so this is acceptable, and only risky if the package becomes volatile. Every commit counts, the wide one too," + failed},
		{core, unreadableAfter(5), High, "Its volatility is High (Core subdomain), so the severity is not lowered."},
	} {
		others := hubDescribed(20, coupling.Traits{Volatility: test.volatility})
		for kind, got := range hubDescribed(20, coupling.Traits{Volatility: test.volatility, Used: test.used}) {
			if kind != HighAfferentCoupling && got != others[kind] {
				t.Errorf("the %s is\n%+v, want what it is where nobody looked at what others use\n%+v", kind, got, others[kind])
			}
			if kind == HighAfferentCoupling && got.Severity != test.want {
				t.Errorf("with %+v, the %s is %s, want %s", test.volatility, kind, got.Severity, test.want)
			}
			if kind == HighAfferentCoupling {
				if want := "45 other packages of the project depend on this one (threshold: 20). " + test.rests; got.Description != want {
					t.Errorf("the description is\n%q, want\n%q", got.Description, want)
				}
			}
		}
	}
}

func TestOnlyTheDependentsOfAPackageAreWeighedByWhatTheyUse(t *testing.T) {
	for kind, got := range hubDescribed(20, coupling.Traits{Volatility: churned, Used: usedAfter(0, 0)}) {
		want := High
		if kind == HighAfferentCoupling {
			want = Low
		}
		if got.Severity != want {
			t.Errorf("the %s of a package that changed often, and not in what others use, is %s, want %s: %s", kind, got.Severity, want, got.Description)
		}
		if of := strings.Contains(got.Description, "what they use"); of != (kind == HighAfferentCoupling) {
			t.Errorf("the description of the %s is %q", kind, got.Description)
		}
	}
}

func TestAWriteOfAVariableIsACascadeOnlyWhenTheHistoryChangedTheVariable(t *testing.T) {
	const (
		written   = "Functional coupling to a distant package: writes the variable Limit at api/api.go:12"
		ofSource  = "high volatility of the package, commits in the window of the history: 31"
		ofTarget  = "high volatility of the other package, commits in the window of the history: 31"
		unchanged = "; no commit of the window, the wide ones included, changed the type or the initial value of the variable, so the severity is Medium at most)."
		changed   = " of the window changed the type or the initial value of the variable)."
		failed    = " because the earlier versions of the files of the other package could not be read, " +
			"and neither could what its commits changed of what others use"
	)
	again := coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 13, Name: "Limit"}
	other := coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 14, Name: "Rate"}
	none, unread := usedAfter(0, 0), coupling.UseEvidence{}
	renamed := coupling.UseEvidence{Read: true, Changes: []coupling.UseChange{{Renamed: []string{"Limit"}}}}
	mayHave := coupling.UseEvidence{Read: true, Changes: []coupling.UseChange{unparsed, {Altered: []string{"Order"}, Unparsed: true}}}
	for _, test := range []struct {
		name       string
		api, store coupling.VolatilityEvidence
		used       coupling.UseEvidence
		references []coupling.Reference
		isCascade  bool
		text       string
	}{
		{"that no commit changed, of a target that changed often", still, churned, altering("Limits", "Order.Limit"), []coupling.Reference{writing}, false,
			written + " (" + ofTarget + unchanged},
		{"that no commit changed, by a source that changed often", churned, still, none, []coupling.Reference{writing, reading}, false,
			written + " (" + ofSource + unchanged},
		{"that no commit changed, of a target and by a source that changed often", churned, churned, none, []coupling.Reference{writing}, false,
			written + " (both packages are volatile; " + ofTarget + "; " + ofSource + unchanged},
		{"that no commit changed, by a source that changed often, of a target declared stable", churned,
			coupling.VolatilityEvidence{Override: coupling.LowVolatility}, none, []coupling.Reference{writing}, false,
			written + " (" + ofSource + unchanged},
		{"that no commit changed, twice", still, churned, none, []coupling.Reference{writing, again}, false,
			written + ", one of 2 strong references (" + ofTarget + unchanged},
		{"that only got another name", still, churned, renamed, []coupling.Reference{writing}, false, written + " (" + ofTarget + unchanged},
		{"and of another, none changed", still, churned, altering("Order"), []coupling.Reference{writing, other}, false,
			written + ", one of 2 strong references (" + ofTarget +
				"; no commit of the window, the wide ones included, changed the type or the initial value of any of the 2 variables, so the severity is Medium at most)."},
		{"that a commit changed", still, churned, altering("Limit"), []coupling.Reference{writing}, true, written + " (" + ofTarget + "; 1 commit" + changed},
		{"that some commits changed, by a source that changed often", churned, still, altering("Limit", "Rate", "Limit"), []coupling.Reference{writing}, true,
			written + " (" + ofSource + "; 2 commits" + changed},
		{"that some commits changed, of a target and by a source that changed often", churned, churned, altering("Limit", "Limit"), []coupling.Reference{writing}, true,
			written + " (both packages are volatile; " + ofTarget + "; " + ofSource + "; 2 commits" + changed},
		{"and of another, which a commit changed", churned, still, altering("Rate"), []coupling.Reference{writing, other}, true,
			written + ", one of 2 strong references (" + ofSource + "; 1 commit of the window changed the type or the initial value of one of the 2 variables)."},
		{"that a commit may have changed", still, churned, mayHave, []coupling.Reference{writing}, true,
			written + " (" + ofTarget + "; 2 commits of the window may have changed the variable, as a version of a file could not be parsed)."},
		{"and of another, and a commit may have changed any", still, churned, mayHave, []coupling.Reference{writing, other}, true,
			written + ", one of 2 strong references (" + ofTarget +
				"; 2 commits of the window may have changed any of the 2 variables, as a version of a file could not be parsed)."},
		{"that a commit may have changed, of a Core target", still, core, mayHave, []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, Core subdomain)."},
		{"of a target whose commits were not looked at", still, churned, unread, []coupling.Reference{writing}, true, written + " (" + ofTarget + ")."},
		{"of a target whose earlier files could not be read", still, churned, unreadable, []coupling.Reference{writing}, true,
			written + " (" + ofTarget + "; every commit of the other package counts (31)," + failed + ")."},
		{"of a target whose earlier files could not be read, which only the wide commits make volatile", still, still, unreadableAfter(25), []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, commits in the window of the history: 26; " +
				"every commit of the other package counts (26), the 25 wide ones too," + failed + ")."},
		{"of a target whose earlier files could not be read, that wide commits changed", still, still, unreadableAfter(5), []coupling.Reference{writing}, false,
			written + " (medium volatility; every commit of the other package counts (6), the 5 wide ones too," + failed + ")."},
		{"of a target whose earlier files could not be read, by a source that changed often", churned, still, unreadable, []coupling.Reference{writing}, true,
			written + " (" + ofSource + "; every commit of the other package counts (1)," + failed + ")."},
		{"of a target whose earlier files could not be read, by a source declared volatile", declared, still, unreadable, []coupling.Reference{writing}, true,
			written + " (high volatility of the package, declared by the project)."},
		{"of a target whose earlier files could not be read, in a history that is cut", still, cut, unreadableAfter(1), []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, commits in the window of the history: at least 32; " +
				"every commit of the other package counts (at least 32), the wide one too," + failed + ")."},
		{"of a Core target whose earlier files could not be read", still, core, unreadable, []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, Core subdomain)."},
		{"of a target whose earlier files could not be read, beside a linkname", still, churned, unreadable, []coupling.Reference{writing, linking}, true,
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references (" + ofTarget +
				"; every commit of the other package counts (31)," + failed + ")."},
		{"of a target whose earlier files could not be read, that a linkname reaches and nobody writes", still, churned, unreadableAfter(3), []coupling.Reference{linking}, true,
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7 (" + ofTarget + ")."},
		{"that no commit changed, by a source declared volatile", declared, churned, none, []coupling.Reference{writing}, true,
			written + " (both packages are volatile; " + ofTarget + "; high volatility of the package, declared by the project)."},
		{"that no commit changed, of a Core target", still, core, none, []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, Core subdomain)."},
		{"that a commit changed, of a Core target", still, core, altering("Limit"), []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, Core subdomain; 1 commit" + changed},
		{"that no commit changed, in a history that is cut", still, cut, none, []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, commits in the window of the history: at least 31)."},
		{"that some commits changed, in a history that is cut", still, cut, altering("Limit", "Limit"), []coupling.Reference{writing}, true,
			written + " (high volatility of the other package, commits in the window of the history: at least 31; at least 2 commits" + changed},
		{"that a commit changed, beside a linkname", still, churned, altering("Limit"), []coupling.Reference{writing, linking}, true,
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references (" + ofTarget + ")."},
	} {
		project := tiedPackages(test.api, test.store, test.references...)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.store, Used: test.used})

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

func TestAWriteOfAVariableThatACommitChangedSaysSoAtEveryVolatility(t *testing.T) {
	const changed = "; 1 commit of the window changed the type or the initial value of the variable)."
	for _, evidence := range []coupling.VolatilityEvidence{nothingKnown, changing, still, churned} {
		looked, before := tiedPackages(still, evidence, writing), tiedPackages(still, evidence, writing)
		looked.Describe(appPackage("store"), coupling.Traits{Volatility: evidence, Used: altering("Limit")})

		got, want := onlyIssue(t, StrongCouplings(looked)), onlyIssue(t, StrongCouplings(before))
		want.Description = strings.TrimSuffix(want.Description, ").") + changed

		if got != want {
			t.Errorf("with %+v and a commit that changed the variable, the finding is\n%+v, want\n%+v", evidence, got, want)
		}
	}
}

func TestAWriteOfAVariableThatIsNoCascadeAnywayIsAsItWas(t *testing.T) {
	for _, evidence := range []coupling.VolatilityEvidence{nothingKnown, changing, still} {
		looked, before := tiedPackages(still, evidence, writing), tiedPackages(still, evidence, writing)
		looked.Describe(appPackage("store"), coupling.Traits{Volatility: evidence, Used: usedAfter(0, 0)})

		if got, want := onlyIssue(t, StrongCouplings(looked)), onlyIssue(t, StrongCouplings(before)); got != want {
			t.Errorf("with %+v and no commit that changed the variable, the finding is\n%+v, want it as without looking\n%+v", evidence, got, want)
		}
	}
}

func TestAWriteOfAVariableSaysThatEveryCommitCountsAtEveryVolatilityThatRestsOnThem(t *testing.T) {
	const written = "unctional coupling to a distant package: writes the variable Limit at api/api.go:12 ("
	const failed = ", because the earlier versions of the files of the other package could not be read, and neither could what its commits changed of what others use"
	for _, test := range []struct {
		store    coupling.VolatilityEvidence
		wide     int
		severity Severity
		text     string
	}{
		{still, 0, Low, "Acceptable: f" + written + "low volatility neutralizes the distance; every commit of the other package counts (1)" + failed + ")."},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 1}, 5, High, "F" + written + "its volatility is not known, and what is not known " +
			"is not taken as stable, so the severity is not lowered; every commit of the other package counts (at least 6), the 5 wide ones too" + failed + ")."},
		{coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, Commits: 1}, 40, Medium, "F" + written + "medium volatility)."},
	} {
		project := tiedPackages(still, test.store, writing)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.store, Used: unreadableAfter(test.wide)})

		if got := onlyIssue(t, StrongCouplings(project)); got.Severity != test.severity || got.Description != test.text {
			t.Errorf("with %+v the finding is %s and says\n%q, want a %s one that says\n%q", test.store, got.Severity, got.Description, test.severity, test.text)
		}
	}
}
