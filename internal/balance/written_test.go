package balance

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestAWriteSaysWhatElseGivesItItsVolatility(t *testing.T) {
	far := appPackage("far")
	quiet := coupling.UseEvidence{Read: true}
	const ofCore = "high volatility of example.com/app/far, which has the type Shape that the write depends on, Core subdomain"
	for name, test := range map[string]struct {
		store, far coupling.Traits
		severity   Severity
		byHistory  bool
		text       string
	}{
		"a package that is declared volatile": {coupling.Traits{Volatility: still, Used: quiet}, coupling.Traits{Volatility: core}, High, false, "(" + ofCore + ")."},
		"two of them": {coupling.Traits{Volatility: core, Used: quiet}, coupling.Traits{Volatility: core}, High, false,
			"(high volatility of example.com/app/store, Core subdomain; " + ofCore + ")."},
		"a package of which nothing is known": {coupling.Traits{Volatility: still, Used: quiet}, coupling.Traits{}, High, false,
			"(its volatility is not known, and what is not known is not taken as stable, so the severity is not lowered)."},
		"a type that was not found": {coupling.Traits{Volatility: still, Used: quiet},
			coupling.Traits{Volatility: still, Used: coupling.UseEvidence{Read: true, Changes: manyDoubtful(26, "Shape")}, Unfound: coupling.Unfound{Names: []string{"Shape"}}}, High, true,
			"(26 commits of the window, the wide ones included, may have changed the type or the initial value of the variable, or the type example.com/app/far.Shape, " +
				"which this write depends on, as example.com/app/far.Shape was not found in what was read: its volatility is High, so the severity is not lowered; " +
				"nothing tells every type that the write goes through, so the two packages weigh it)."},
	} {
		project := coupling.NewProject(appModule)
		project.AddReference(appPackage("api"), appPackage("store"), writing)
		project.AddWrittenTypes(appPackage("api"), appPackage("store"), coupling.WrittenType{Package: far, Name: "Shape"})
		project.Describe(appPackage("api"), coupling.Traits{Volatility: still})
		project.Describe(appPackage("store"), test.store)
		project.Describe(far, test.far)

		got := onlyIssue(t, StrongCouplings(project))

		if got.Severity != test.severity || got.RestsOnHistory() != test.byHistory || !strings.HasSuffix(got.Description, test.text) {
			t.Errorf("with %s, the finding is %s, rests on the history: %t, and says\n%q, want %s, %t and\n%q",
				name, got.Severity, got.RestsOnHistory(), got.Description, test.severity, test.byHistory, test.text)
		}
	}
}

func TestAWriteQuotesThePackageThatItNamesWhenItCannotBeReadAsItIs(t *testing.T) {
	const doubt = "which this write depends on, as \"example.com/app/far\\x1b7.Shape\" was not found in what was read: "
	far := appPackage("far\x1b7")
	for want, traits := range map[string]coupling.Traits{
		"(high volatility of \"example.com/app/far\\x1b7\", which has the type Shape that the write depends on, Core subdomain).": {Volatility: core},
		"or the type \"example.com/app/far\\x1b7.Shape\", " + doubt: {
			Volatility: still, Used: coupling.UseEvidence{Read: true, Changes: manyDoubtful(26, "Shape")}, Unfound: coupling.Unfound{Names: []string{"Shape"}}},
		"as a type that \"example.com/app/far\\x1b7.Shape\" rests on was not found in what was read: ": {
			Volatility: still, Used: coupling.UseEvidence{Read: true, Changes: manyDoubtful(26, "Shape")}, Unfound: coupling.Unfound{Resting: []string{"Shape"}}},
	} {
		project := coupling.NewProject(appModule)
		project.AddReference(appPackage("api"), appPackage("store"), writing)
		project.AddWrittenTypes(appPackage("api"), appPackage("store"), coupling.WrittenType{Package: far, Name: "Shape"})
		project.Describe(appPackage("api"), coupling.Traits{Volatility: still})
		project.Describe(appPackage("store"), coupling.Traits{Volatility: still, Used: coupling.UseEvidence{Read: true}})
		project.Describe(far, traits)
		if len(traits.Unfound.Resting) > 0 {
			project.AddRestingWrite(appPackage("api"), appPackage("store"), far, "Shape")
		}

		if got := onlyIssue(t, StrongCouplings(project)); !strings.Contains(got.Description, want) {
			t.Errorf("the finding says\n%q\nwant in it\n%q", got.Description, want)
		}
	}
}

func manyDoubtful(commits int, name string) []coupling.UseChange {
	changes := make([]coupling.UseChange, commits)
	for i := range changes {
		changes[i] = coupling.UseChange{Commit: i + 1, Offered: true, Doubtful: []string{name}}
	}
	return changes
}
