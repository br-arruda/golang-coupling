package balance

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestAHubSaysWhatWasNotFoundOfHowOthersUseItAndNeverThatNothingTheyUseChanged(t *testing.T) {
	const (
		window = " of the window of the history, wide ones included, and "
		any    = " that it offers; any such change counts, as "
		one    = "1 name that others use of it was not found in what was read"
		low    = ": the volatility of what they use is Low, so this is acceptable, and only risky if what they use becomes volatile."
		medium = ": the volatility of what they use is Medium, so the severity is Medium at most."
	)
	offered, unparsed := coupling.UseChange{Offered: true}, coupling.UseChange{Unparsed: true}
	changes := func(offeredIn, unparsedIn int) coupling.UseEvidence {
		return coupling.UseEvidence{Read: true, Changes: slices.Concat(
			slices.Repeat([]coupling.UseChange{offered}, offeredIn), slices.Repeat([]coupling.UseChange{unparsed}, unparsedIn))}
	}
	gone := coupling.Unfound{Names: []string{"Gone"}}
	for name, test := range map[string]struct {
		commits int
		used    coupling.UseEvidence
		unfound coupling.Unfound
		want    Severity
		rests   string
	}{
		"no change":        {40, changes(0, 0), gone, Low, "The package changed in 40 commits" + window + "none of them changed a declaration" + any + one + low},
		"no change in one": {1, changes(0, 0), gone, Low, "The package changed in 1 commit" + window + "it changed no declaration" + any + one + low},
		"changes":          {40, changes(6, 0), gone, Medium, "The package changed in 40 commits" + window + "6 of them changed a declaration" + any + one + medium},
		"changes and versions": {40, changes(4, 2), gone, Medium, "The package changed in 40 commits" + window + "6 of them changed a declaration that it offers, " +
			"counting 2 that may have, as a version of a file could not be parsed; any such change counts, as " + one + medium},
		"versions only": {40, changes(0, 6), gone, Medium, "The package changed in 40 commits" + window + "6 of them may have changed a declaration that it offers, " +
			"as a version of a file could not be parsed; any such change counts, as " + one + medium},
		"three names": {40, changes(6, 0), coupling.Unfound{Names: []string{"A", "B", "C"}, Files: 1}, Medium,
			"The package changed in 40 commits" + window + "6 of them changed a declaration" + any + "3 names that others use of it were not found in what was read" + medium},
		"a type": {40, changes(6, 0), coupling.Unfound{Resting: []string{"New"}}, Medium, "The package changed in 40 commits" + window +
			"6 of them changed a declaration" + any + "1 declaration that others use of it (New) rests on a type that was not found in what was read" + medium},
		"types and a name": {40, changes(6, 0), coupling.Unfound{Names: []string{"Gone"}, Resting: []string{"Default", "New"}, Files: 1}, Medium, "The package changed in 40 commits" + window +
			"6 of them changed a declaration" + any + one + " and 2 declarations that others use of it (such as Default) rest on types that were not found in what was read" + medium},
		"a file": {40, changes(6, 0), coupling.Unfound{Files: 1}, Medium,
			"The package changed in 40 commits" + window + "6 of them changed a declaration" + any + "nothing tells what 1 file uses of it" + medium},
		"files": {40, changes(6, 0), coupling.Unfound{Files: 2}, Medium,
			"The package changed in 40 commits" + window + "6 of them changed a declaration" + any + "nothing tells what 2 files use of it" + medium},
	} {
		project := usedBy(41)
		project.Describe(appPackage("store"), coupling.Traits{
			Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: test.commits}, Used: test.used, Unfound: test.unfound,
		})

		got := onlyIssue(t, Structure(project, defaultLimits))

		if want := "41 other packages of the project depend on this one (threshold: 20). " + test.rests; got.Severity != test.want || got.Description != want {
			t.Errorf("with %s the finding is %s and says\n%q, want a %s one that says\n%q", name, got.Severity, got.Description, test.want, want)
		}
	}
}

func TestAWriteOfAVariableThatWasNotFoundSaysWhyACommitMayHaveChangedIt(t *testing.T) {
	limit := []string{"Limit"}
	offered, unparsed := coupling.UseChange{Offered: true, Doubtful: limit}, coupling.UseChange{Unparsed: true, Doubtful: limit}
	const (
		lacks  = "1 name that others use of the other package was not found in what was read"
		parsed = "a version of a file could not be parsed"
		untold = "; nothing tells every type that the write goes through, so the two packages weigh it)."
		medium = ": its volatility is Medium, so the severity is Medium at most" + untold
	)
	for name, test := range map[string]struct {
		changes []coupling.UseChange
		says    string
	}{
		"nothing changed":        {nil, "writes the variable Limit at api/api.go:12 (low volatility neutralizes the distance" + untold},
		"others changed":         {slices.Repeat([]coupling.UseChange{offered}, 6), "6 commits of the window, the wide ones included, may have changed the type or the initial value of the variable, as " + lacks + medium},
		"others and versions":    {append(slices.Repeat([]coupling.UseChange{offered}, 5), unparsed), "may have changed the type or the initial value of the variable, as " + parsed + " and " + lacks + medium},
		"it changed, and others": {append(slices.Repeat([]coupling.UseChange{{Altered: limit, Offered: true}}, 5), offered), "changed the type or the initial value of the variable, counting 1 that may have, as " + lacks + medium},
		"it changed":             {slices.Repeat([]coupling.UseChange{{Altered: limit}}, 6), "changed the type or the initial value of the variable" + medium},
		"it changed beside a version, and others": {append(slices.Repeat([]coupling.UseChange{{Altered: limit, Unparsed: true, Doubtful: limit}}, 5), offered),
			"changed the type or the initial value of the variable, counting 1 that may have, as " + lacks + medium},
		"one other changed": {[]coupling.UseChange{offered}, "; 1 commit of the window may have changed the variable, as " + lacks + untold},
	} {
		project := coupling.NewProject("example.com/app")
		source, target := appPackage("api"), appPackage("store")
		project.AddPackage(source)
		project.AddPackage(target)
		project.AddReference(source, target, coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 12, Name: "Limit"})
		project.Describe(source, coupling.Traits{Volatility: still})
		project.Describe(target, coupling.Traits{Volatility: still, Unfound: coupling.Unfound{Names: limit, Resting: []string{"New"}}, Used: coupling.UseEvidence{Read: true, Changes: test.changes}})

		if got := onlyIssue(t, StrongCouplings(project)); !strings.Contains(got.Description, test.says) {
			t.Errorf("when %s, the finding says\n%q, want it to have\n%q", name, got.Description, test.says)
		}
	}
}
