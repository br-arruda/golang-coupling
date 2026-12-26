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

func TestAWriteOfAVariableSaysWhichCommitsCountedAndWhatTheyGive(t *testing.T) {
	const (
		written = "unctional coupling to a distant package: writes the variable Limit at api/api.go:12"
		twice   = written + ", one of 2 strong references"
		window  = " of the window, the wide ones included, "
		changed = "changed the type or the initial value of the variable"
		ofOne   = "changed the type or the initial value of one of the 2 variables"
		low     = "volatility is Low, which neutralizes the distance)."
		medium  = "volatility is Medium, so the severity is Medium at most)."
		high    = "volatility is High, so the severity is not lowered)."
		unknown = "volatility is not known, and what is not known is not taken as stable, so the severity is not lowered)."
		parsed  = ", as a version of a file could not be parsed"
		ofCore  = "high volatility of example.com/app/store, Core subdomain"
		bySrc   = "high volatility of example.com/app/api, declared by the project"
		beside  = " of the window changed the type or the initial value of the variable)."

		ofSource = "high volatility of example.com/app/api, commits in the window of the history: 31"
		ofTarget = "high volatility of example.com/app/store, commits in the window of the history: 31"
		failed   = " because the earlier versions of the files of that package could not be read, " +
			"and neither could what its commits changed of what others use"
	)
	again := coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 13, Name: "Limit"}
	other := coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 14, Name: "Rate"}
	times := func(count int, name string) coupling.UseEvidence {
		return altering(slices.Repeat([]string{name}, count)...)
	}
	mayHave := func(evidence coupling.UseEvidence, commits int) coupling.UseEvidence {
		evidence.Changes = append(evidence.Changes, slices.Repeat([]coupling.UseChange{{Unparsed: true, Doubtful: []string{"Limit"}}}, commits)...)
		return evidence
	}
	override := func(level coupling.Volatility) coupling.VolatilityEvidence {
		return coupling.VolatilityEvidence{Override: level, HistoryRead: true, Commits: 31}
	}
	short := coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 1}
	alone, two := []coupling.Reference{writing}, []coupling.Reference{writing, other}
	for _, test := range []struct {
		name       string
		api, store coupling.VolatilityEvidence
		used       coupling.UseEvidence
		references []coupling.Reference
		kind       Kind
		severity   Severity
		text       string
	}{
		{"that no commit changed, by and of packages that changed often", churned, churned, times(30, "Order.Limit"), alone, GlobalComplexity, Low,
			written + " (no commit" + window + changed + ": its " + low},
		{"that no commit changed, twice", still, churned, usedAfter(0, 0), []coupling.Reference{writing, again}, GlobalComplexity, Low,
			twice + " (no commit" + window + changed + ": its " + low},
		{"and of another, none changed", still, churned, times(1, "Order"), two, GlobalComplexity, Low,
			twice + " (no commit" + window + "changed the type or the initial value of any of the 2 variables: their " + low},
		{"that a commit may have changed, in another file", still, churned, coupling.UseEvidence{Read: true, Changes: []coupling.UseChange{unparsed}}, alone, GlobalComplexity, Low,
			written + " (no commit" + window + changed + ": its " + low},

		{"that a commit changed", still, churned, times(1, "Limit"), alone, CascadingChangeRisk, High, written + " (" + ofTarget + "; 1 commit" + beside},
		{"that some commits changed, by a source that changed often", churned, still, altering("Limit", "Rate", "Limit"), alone, CascadingChangeRisk, High,
			written + " (" + ofSource + "; 2 commits" + beside},
		{"that some commits changed, of a target and by a source that changed often", churned, churned, altering("Limit", "Limit"), alone, CascadingChangeRisk, High,
			written + " (both packages are volatile; " + ofTarget + "; " + ofSource + "; 2 commits" + beside},
		{"and of another, which a commit changed", churned, still, altering("Rate"), two, CascadingChangeRisk, High,
			twice + " (" + ofSource + "; 1 commit of the window changed the type or the initial value of one of the 2 variables)."},
		{"that a commit may have changed, of a target that changed often", still, churned, mayHave(times(1, "Order"), 2), alone, CascadingChangeRisk, High,
			written + " (" + ofTarget + "; 2 commits of the window may have changed the variable, as a version of a file could not be parsed)."},
		{"and of another, and a commit may have changed any, of a target that changed often", still, churned, mayHave(times(1, "Order"), 2), two, CascadingChangeRisk, High,
			twice + " (" + ofTarget + "; 2 commits of the window may have changed any of the 2 variables, as a version of a file could not be parsed)."},
		{"that some commits changed, in a history that is cut", still, cut, altering("Limit", "Limit"), alone, CascadingChangeRisk, High,
			written + " (high volatility of example.com/app/store, commits in the window of the history: at least 31; at least 2 commits" + beside},
		{"that many commits changed, of a target that changed often", still, churned, times(26, "Limit"), alone, CascadingChangeRisk, High,
			written + " (" + ofTarget + "; 26 commits" + beside},
		{"that a commit changed, of a target that changed", still, changing, times(1, "Limit"), alone, GlobalComplexity, Medium,
			written + " (medium volatility of example.com/app/store, commits in the window of the history: 12; 1 commit" + beside},
		{"that a commit changed, of packages that hardly did", still, still, times(1, "Limit"), alone, GlobalComplexity, Low,
			written + " (low volatility neutralizes the distance; 1 commit" + beside},

		{"that some commits changed, of packages that hardly did", still, still, times(12, "Limit"), alone, GlobalComplexity, Medium,
			written + " (12 commits" + window + changed + ": its " + medium},
		{"that many commits changed, of packages that changed", changing, changing, times(26, "Limit"), alone, CascadingChangeRisk, High,
			written + " (26 commits" + window + changed + ": its " + high},
		{"and of another, which many commits changed", still, still, times(26, "Rate"), two, CascadingChangeRisk, High,
			twice + " (26 commits" + window + ofOne + ": their " + high},
		{"that commits may have changed", still, still, mayHave(usedAfter(0, 0), 6), alone, GlobalComplexity, Medium,
			written + " (6 commits" + window + "may have " + changed + parsed + ": its " + medium},
		{"and of another, and commits may have changed any", still, still, mayHave(usedAfter(0, 0), 6), two, GlobalComplexity, Medium,
			twice + " (6 commits" + window + "may have changed the type or the initial value of any of the 2 variables" + parsed + ": their " + medium},
		{"that some commits changed and others may have", still, still, mayHave(times(4, "Limit"), 2), alone, GlobalComplexity, Medium,
			written + " (6 commits" + window + changed + ", counting 2 that may have" + parsed + ": its " + medium},
		{"that none of the commits of a history that is cut changed", still, cut, usedAfter(0, 0), alone, GlobalComplexity, High,
			written + " (none of the commits that were read, the wide ones included, " + changed + ": its " + unknown},
		{"that some commits changed, in a history that is cut short", still, short, times(2, "Limit"), alone, GlobalComplexity, High,
			written + " (its " + strings.TrimSuffix(unknown, ").") + "; at least 2 commits" + beside},
		{"that many commits changed, in a history that is cut", still, short, times(26, "Limit"), alone, CascadingChangeRisk, High,
			written + " (at least 26 commits" + window + changed + ": its " + high},

		{"of a Core target, whatever changed it", still, core, times(3, "Limit"), alone, CascadingChangeRisk, High, written + " (" + ofCore + ")."},
		{"that a commit changed, of a Core target, by a source that changed often", churned, core, times(1, "Limit"), alone, CascadingChangeRisk, High,
			written + " (both packages are volatile; " + ofCore + "; " + ofSource + "; 1 commit" + beside},
		{"that a commit changed, of a target declared stable, by a source that changed often", churned, override(coupling.LowVolatility), times(1, "Limit"), alone, CascadingChangeRisk, High,
			written + " (" + ofSource + "; 1 commit" + beside},
		{"that a commit changed, of a target declared stable, by a source that changed", changing, override(coupling.LowVolatility), times(1, "Limit"), alone, GlobalComplexity, Medium,
			written + " (medium volatility of example.com/app/api, commits in the window of the history: 12; 1 commit" + beside},
		{"that no commit changed, of a target declared stable, by a source that changed often", churned, override(coupling.LowVolatility), usedAfter(0, 0), alone, GlobalComplexity, Low,
			written + " (low volatility neutralizes the distance)."},
		{"of a target declared as less volatile than the variable", still, override(coupling.MediumVolatility), times(26, "Limit"), alone, GlobalComplexity, Medium,
			written + " (medium volatility)."},
		{"of a target declared stable, that commits changed", still, override(coupling.LowVolatility), times(12, "Limit"), alone, GlobalComplexity, Low,
			written + " (low volatility neutralizes the distance)."},
		{"that no commit changed, by a source declared volatile", declared, churned, usedAfter(0, 0), alone, CascadingChangeRisk, High, written + " (" + bySrc + ")."},
		{"that some commits changed, by a source declared volatile", declared, churned, times(3, "Limit"), alone, CascadingChangeRisk, High,
			written + " (both packages are volatile; " + ofTarget + "; " + bySrc + "; 3 commits" + beside},
		{"of a Core target, by a source declared volatile", declared, core, usedAfter(0, 0), alone, CascadingChangeRisk, High,
			written + " (both packages are volatile; " + ofCore + "; " + bySrc + ")."},
		{"that a commit changed, of a target declared stable, by a source declared volatile", declared, override(coupling.LowVolatility), times(1, "Limit"), alone, CascadingChangeRisk, High,
			written + " (" + bySrc + ")."},
		{"that a commit changed, beside a linkname, by a source that changed often", churned, still, times(1, "Limit"), []coupling.Reference{writing, linking}, CascadingChangeRisk, High,
			"ntrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references; it also writes the variable Limit at api/api.go:12 (" + ofSource + ")."},
		{"that no commit changed, by a source declared as more volatile", override(coupling.MediumVolatility), still, usedAfter(0, 0), alone, GlobalComplexity, Medium,
			written + " (medium volatility of example.com/app/api, declared by the project)."},

		{"of a target whose commits were not looked at", still, churned, coupling.UseEvidence{}, alone, CascadingChangeRisk, High,
			written + " (high volatility of example.com/app/store, commits in the window of the history: 31)."},
		{"that a commit changed, beside a linkname", still, churned, times(1, "Limit"), []coupling.Reference{writing, linking}, CascadingChangeRisk, High,
			"ntrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references " +
				"(high volatility of example.com/app/store, commits in the window of the history: 31)."},
		{"of a target whose earlier files could not be read", still, churned, unreadable, alone, CascadingChangeRisk, High,
			written + " (high volatility of example.com/app/store, commits in the window of the history: 31; every commit of example.com/app/store counts (31)," + failed + ")."},
		{"of a target whose earlier files could not be read, which only the wide commits make volatile", still, still, unreadableAfter(25), alone, CascadingChangeRisk, High,
			written + " (high volatility of example.com/app/store, commits in the window of the history: 26; " +
				"every commit of example.com/app/store counts (26), the 25 wide ones too," + failed + ")."},
		{"of a target whose earlier files could not be read, that wide commits changed", still, still, unreadableAfter(5), alone, GlobalComplexity, Medium,
			written + " (medium volatility; every commit of example.com/app/store counts (6), the 5 wide ones too," + failed + ")."},
		{"of a target whose earlier files could not be read, by a source that changed often", churned, still, unreadable, alone, CascadingChangeRisk, High,
			written + " (high volatility of example.com/app/api, commits in the window of the history: 31; every commit of example.com/app/store counts (1)," + failed + ")."},
		{"of a target whose earlier files could not be read, by a source declared volatile", declared, still, unreadable, alone, CascadingChangeRisk, High,
			written + " (" + bySrc + ")."},
		{"of a target whose earlier files could not be read, in a history that is cut", still, cut, unreadableAfter(1), alone, CascadingChangeRisk, High,
			written + " (high volatility of example.com/app/store, commits in the window of the history: at least 32; " +
				"every commit of example.com/app/store counts (at least 32), the wide one too," + failed + ")."},
		{"of a Core target whose earlier files could not be read", still, core, unreadable, alone, CascadingChangeRisk, High, written + " (" + ofCore + ")."},
		{"of a target whose earlier files could not be read, beside a linkname", still, churned, unreadable, []coupling.Reference{writing, linking}, CascadingChangeRisk, High,
			"ntrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, one of 2 strong references " +
				"(high volatility of example.com/app/store, commits in the window of the history: 31; every commit of example.com/app/store counts (31)," + failed + ")."},
		{"of a target whose earlier files could not be read, that a linkname reaches and nobody writes", still, churned, unreadableAfter(3), []coupling.Reference{linking}, CascadingChangeRisk, High,
			"ntrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7 (high volatility of example.com/app/store, commits in the window of the history: 31)."},
	} {
		project := tiedPackages(test.api, test.store, test.references...)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.store, Used: test.used})

		got := onlyIssue(t, StrongCouplings(project))

		if got.Kind != test.kind || got.Severity != test.severity {
			t.Errorf("a write of a variable %s is a %s %s, want a %s %s", test.name, got.Severity, got.Kind, test.severity, test.kind)
		}
		text := strings.TrimPrefix(got.Description, "Acceptable: ")[1:]
		if isAcceptable := strings.HasPrefix(got.Description, "Acceptable: f"); text != test.text || isAcceptable != (test.severity == Low) {
			t.Errorf("of a write of a variable %s, the description is\n%q, want\n%q", test.name, got.Description, test.text)
		}
		isDeclared := test.api.IsDeclaredHigh() || test.store.IsDeclaredHigh()
		if isCascade := test.kind == CascadingChangeRisk; got.RestsOnHistory() != (isCascade && !isDeclared) {
			t.Errorf("a write of a variable %s rests on the history: %t", test.name, got.RestsOnHistory())
		}
		if got.AtWorstCase() != strings.Contains(test.text, "volatility is not known") {
			t.Errorf("a write of a variable %s is at its worst case: %t", test.name, got.AtWorstCase())
		}
	}
}

func TestAWriteOfAVariableSaysThatEveryCommitCountsAtEveryVolatilityThatRestsOnThem(t *testing.T) {
	const written = "unctional coupling to a distant package: writes the variable Limit at api/api.go:12 ("
	const failed = ", because the earlier versions of the files of that package could not be read, and neither could what its commits changed of what others use"
	for _, test := range []struct {
		store    coupling.VolatilityEvidence
		wide     int
		severity Severity
		text     string
	}{
		{still, 0, Low, "Acceptable: f" + written + "low volatility neutralizes the distance; every commit of example.com/app/store counts (1)" + failed + ")."},
		{coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 1}, 5, High, "F" + written + "its volatility is not known, and what is not known " +
			"is not taken as stable, so the severity is not lowered; every commit of example.com/app/store counts (at least 6), the 5 wide ones too" + failed + ")."},
		{coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, Commits: 1}, 40, Medium, "F" + written + "medium volatility)."},
	} {
		project := tiedPackages(still, test.store, writing)
		project.Describe(appPackage("store"), coupling.Traits{Volatility: test.store, Used: unreadableAfter(test.wide)})

		if got := onlyIssue(t, StrongCouplings(project)); got.Severity != test.severity || got.Description != test.text {
			t.Errorf("with %+v the finding is %s and says\n%q, want a %s one that says\n%q", test.store, got.Severity, got.Description, test.severity, test.text)
		}
	}
}
