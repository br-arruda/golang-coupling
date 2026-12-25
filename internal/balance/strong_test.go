package balance

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const appModule = "example.com/app"

func appPackage(directory string) coupling.Package {
	return coupling.Package{ImportPath: appModule + "/" + directory, ModulePath: appModule}
}

// The evidence that gives a package each volatility.
var (
	core            = coupling.VolatilityEvidence{Subdomain: coupling.Core}
	declared        = coupling.VolatilityEvidence{Override: coupling.HighVolatility}
	churned         = coupling.VolatilityEvidence{HistoryRead: true, Commits: 31}
	cut             = coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 31}
	changing        = coupling.VolatilityEvidence{HistoryRead: true, Commits: 12}
	still           = coupling.VolatilityEvidence{HistoryRead: true, Commits: 1}
	nothingKnown    = coupling.VolatilityEvidence{}
	writing         = coupling.Reference{Kind: coupling.VariableWrite, File: "api/api.go", Line: 12, Name: "Limit"}
	linking         = coupling.Reference{Kind: coupling.Linkname, File: "api/clock.go", Line: 7, Name: "now"}
	converted       = coupling.Reference{Kind: coupling.UnsafeConversion, File: "api/raw.go", Line: 30, Name: "Item"}
	convertedUnread = coupling.Reference{Kind: coupling.UnsafeConversion, File: "api/raw.go", Line: 30, Name: "Item", OfUnread: true}
	reading         = coupling.Reference{Kind: coupling.FieldRead, File: "api/api.go", Line: 3, Name: "Item.ID"}
)

// tiedPackages is a project in which the package api makes these references to the package store.
func tiedPackages(api, store coupling.VolatilityEvidence, references ...coupling.Reference) *coupling.Project {
	project := coupling.NewProject(appModule)
	project.Describe(appPackage("api"), coupling.Traits{Volatility: api})
	project.Describe(appPackage("store"), coupling.Traits{Volatility: store})
	for _, reference := range references {
		project.AddReference(appPackage("api"), appPackage("store"), reference)
	}
	return project
}

func onlyIssue(t *testing.T, found []Issue) Issue {
	t.Helper()
	if len(found) != 1 {
		t.Fatalf("found %d issues, want 1: %v", len(found), found)
	}
	return found[0]
}

func TestAStrongCouplingToADistantPackageIsAsSevereAsItsVolatility(t *testing.T) {
	for _, test := range []struct {
		name       string
		api, store coupling.VolatilityEvidence
		reference  coupling.Reference
		kind       Kind
		severity   Severity
		score      float64
		note       string
	}{
		{"of a Core target", still, core, linking, CascadingChangeRisk, High, 0,
			"(high volatility of example.com/app/store, Core subdomain)."},
		{"that is Intrusive, of a Core target and a Core source", core, core, linking, CascadingChangeRisk, High, 0,
			"to now at api/clock.go:7 (high volatility of example.com/app/store, Core subdomain)."},
		{"of a target declared volatile", still, declared, linking, CascadingChangeRisk, High, 0,
			"(high volatility of example.com/app/store, declared by the project)."},
		{"of a target that changed often", still, churned, linking, CascadingChangeRisk, High, 0,
			"(high volatility of example.com/app/store, commits in the window of the history: 31)."},
		{"of a target that changed often in a history that is cut", still, cut, linking, CascadingChangeRisk, High, 0,
			"(high volatility of example.com/app/store, commits in the window of the history: at least 31)."},
		{"of a state shared with a Core source", core, still, writing, CascadingChangeRisk, High, 0,
			"(high volatility of example.com/app/api, Core subdomain)."},
		{"of a state shared by two volatile packages", churned, core, writing, CascadingChangeRisk, High, 0,
			"(both packages are volatile; " +
				"high volatility of example.com/app/store, Core subdomain; " +
				"high volatility of example.com/app/api, commits in the window of the history: 31)."},
		{"that is Intrusive, whatever its source", core, changing, converted, GlobalComplexity, Medium, 0.5,
			"(medium volatility)."},
		{"of a target that changed", still, changing, writing, GlobalComplexity, Medium, 0.5,
			"(medium volatility)."},
		{"of a target of which nothing is known", still, nothingKnown, linking, GlobalComplexity, High, 0,
			"(its volatility is not known, and what is not known is not taken as stable, so the severity is not lowered)."},
		{"of a state shared with a source of which nothing is known", nothingKnown, changing, writing, GlobalComplexity, High, 0,
			"(its volatility is not known, and what is not known is not taken as stable, so the severity is not lowered)."},
		{"of a stable target", still, still, writing, GlobalComplexity, Low, 1,
			"(low volatility neutralizes the distance)."},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := onlyIssue(t, StrongCouplings(tiedPackages(test.api, test.store, test.reference)))

			if got.Kind != test.kind || got.Severity != test.severity || got.Score != test.score {
				t.Errorf("found a %s %s of score %v, want a %s %s of score %v",
					got.Severity, got.Kind, got.Score, test.severity, test.kind, test.score)
			}
			if got.Source != appPackage("api").ImportPath || got.Target != appPackage("store").ImportPath {
				t.Errorf("found from %s to %s, want from api to store", got.Source, got.Target)
			}
			if !strings.HasSuffix(got.Description, test.note) {
				t.Errorf("the description is %q, want it to end with %q", got.Description, test.note)
			}
			if acceptable := strings.HasPrefix(got.Description, "Acceptable: "); acceptable != (test.severity == Low) {
				t.Errorf("a %s issue is described as acceptable: %t, in %q", test.severity, acceptable, got.Description)
			}
		})
	}
}

func TestAStrongerReferenceDoesNotHideTheVolatilityOfASourceThatWritesAVariableOfTheTarget(t *testing.T) {
	got := onlyIssue(t, StrongCouplings(tiedPackages(churned, still, writing, linking)))

	if got.Kind != CascadingChangeRisk || got.Severity != High {
		t.Errorf("found a %s %s, want a %s %s: %s", got.Severity, got.Kind, High, CascadingChangeRisk, got.Description)
	}
}

func TestACouplingThatIsWeakOrNotDistantIsNoFinding(t *testing.T) {
	weak := tiedPackages(core, core, reading)

	project := coupling.NewProject(appModule)
	project.Describe(appPackage("store/sql"), coupling.Traits{Volatility: core})
	project.AddReference(appPackage("store"), appPackage("store/sql"), writing)
	project.AddReference(appPackage("store"), coupling.Package{ImportPath: "runtime"}, linking)

	for name, project := range map[string]*coupling.Project{"weak": weak, "adjacent or external": project} {
		if found := StrongCouplings(project); len(found) != 0 {
			t.Errorf("a coupling that is %s gives %v, want no finding", name, found)
		}
	}
}

func TestTheStrongCouplingsAreTheSameWhateverTheOrderOfTheReferences(t *testing.T) {
	type tie struct {
		target    string
		reference coupling.Reference
	}
	ties := []tie{{"store", writing}, {"store", linking}, {"store", converted}, {"bill", writing}, {"clock", linking}}
	find := func(ties []tie) []Issue {
		project := coupling.NewProject(appModule)
		for _, each := range ties {
			project.AddReference(appPackage("api"), appPackage(each.target), each.reference)
		}
		return StrongCouplings(project)
	}

	want := find(ties)
	slices.Reverse(ties)
	if got := find(ties); len(want) != 3 || !slices.Equal(got, want) {
		t.Errorf("added backwards, the findings are\n%v, want the same 3\n%v", got, want)
	}
}

func TestAStrongCouplingNamesWhatMakesItStrongAndWhatToDoAboutIt(t *testing.T) {
	const (
		offerAFunction = "If the package has to change this state, consider a function of the other package that sets it, " +
			"so that only its owner changes it."
		exportOrMove = "If the package needs what it reaches in the other package, consider exporting it there, " +
			"or moving the code next to what it reaches."
		convertByField = "If the two types stand for the same data, consider a function that converts one into the other " +
			"field by field, offered by the package that owns one of them, so that a change that breaks the conversion " +
			"fails to compile instead of going unseen."
	)
	for _, test := range []struct {
		name                string
		references          []coupling.Reference
		description, action string
	}{
		{"a written variable", []coupling.Reference{writing},
			"Functional coupling to a distant package: writes the variable Limit at api/api.go:12 " +
				"(medium volatility).",
			offerAFunction},
		{"a linkname", []coupling.Reference{linking},
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7 " +
				"(medium volatility).",
			exportOrMove},
		{"a conversion", []coupling.Reference{converted},
			"Intrusive coupling to a distant package: a conversion through unsafe of Item at api/raw.go:30 " +
				"(medium volatility).",
			convertByField},
		{"a conversion of what was not read", []coupling.Reference{convertedUnread},
			"Intrusive coupling to a distant package: a conversion through unsafe of Item at api/raw.go:30, " +
				"from a value whose type was not read (medium volatility).",
			convertByField},
		{"a conversion and a written variable", []coupling.Reference{reading, writing, converted},
			"Intrusive coupling to a distant package: a conversion through unsafe of Item at api/raw.go:30, " +
				"one of 2 strong references; it also writes the variable Limit at api/api.go:12 (medium volatility).",
			convertByField},
		{"the strongest of several references", []coupling.Reference{reading, writing, converted, linking},
			"Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7, " +
				"one of 3 strong references; it also writes the variable Limit at api/api.go:12 (medium volatility).",
			exportOrMove},
	} {
		got := onlyIssue(t, StrongCouplings(tiedPackages(changing, changing, test.references...)))

		if got.Description != test.description {
			t.Errorf("with %s, the description is\n%q, want\n%q", test.name, got.Description, test.description)
		}
		if got.Action != test.action {
			t.Errorf("with %s, the action is\n%q, want\n%q", test.name, got.Action, test.action)
		}
	}
}

func TestAnIntrusiveCouplingThatWritesAVariableNamesTheWriteWhenItsSourceIsVolatile(t *testing.T) {
	const (
		linked   = "Intrusive coupling to a distant package: a //go:linkname to now at api/clock.go:7"
		ofTarget = "high volatility of example.com/app/store, Core subdomain"
		ofSource = "high volatility of example.com/app/api, commits in the window of the history: 31"
		written  = "; it also writes the variable Limit at api/api.go:12"
	)
	for _, test := range []struct {
		name       string
		api, store coupling.VolatilityEvidence
		references []coupling.Reference
		want       string
	}{
		{"both packages volatile", churned, core, []coupling.Reference{writing, linking},
			linked + ", one of 2 strong references" + written +
				" (both packages are volatile; " + ofTarget + "; " + ofSource + ")."},
		{"the target alone volatile", still, core, []coupling.Reference{writing, linking},
			linked + ", one of 2 strong references (" + ofTarget + ")."},
		{"the source alone volatile", churned, still, []coupling.Reference{writing, linking},
			linked + ", one of 2 strong references" + written + " (" + ofSource + ")."},
		{"both packages volatile and no variable written", churned, core, []coupling.Reference{linking},
			linked + " (" + ofTarget + ")."},
	} {
		// The model decides the volatility of a coupling; here it is given, to test only how each one is described.
		project := tiedPackages(test.api, test.store, test.references...)
		c := project.Couplings()[0]
		c.Volatility = coupling.HighVolatility

		if got := strongCoupling(project, c).Description; got != test.want {
			t.Errorf("with %s, the description is\n%q, want\n%q", test.name, got, test.want)
		}
	}
}
