package balance

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// notKnown ends the description of a finding about a package of which nothing is known.
const notKnown = " Its volatility is not known, and what is not known is not taken as stable, so the severity is not lowered."

var defaultLimits = Limits{Dependencies: 30, Dependents: 20}

func TestAPackageWithTooManyFunctionsOrTypesIsAGodPackage(t *testing.T) {
	const none Severity = 0
	for _, test := range []struct {
		functions, types int
		want             Severity
	}{
		{120, 60, none},
		{121, 0, Medium},
		{0, 61, Medium},
		{240, 120, Medium},
		{241, 0, High},
		{0, 121, High},
		{241, 61, High},
	} {
		project := coupling.NewProject(appModule)
		store := appPackage("store")
		project.AddPackage(store)
		project.Describe(store, coupling.Traits{Functions: test.functions, Types: test.types})

		var got Severity
		for _, issue := range Structure(project, defaultLimits) {
			got = issue.Severity
		}

		if got != test.want {
			t.Errorf("with %d functions and %d types the severity is %q, want %q", test.functions, test.types, got, test.want)
		}
	}
}

func TestAGodPackageIsAsFarAboveItsLimitAsTheLargerOfItsCounts(t *testing.T) {
	for _, test := range []struct {
		functions, types int
		want             float64
	}{
		{180, 60, 1.5},
		{180, 150, 2.5},
		{12, 90, 1.5},
	} {
		project, store := coupling.NewProject(appModule), appPackage("store")
		project.AddPackage(store)
		project.Describe(store, coupling.Traits{Functions: test.functions, Types: test.types})

		got := Structure(project, defaultLimits)

		if len(got) != 1 || got[0].TimesLimit != test.want {
			t.Errorf("with %d functions and %d types the issues are %+v, want one at %v times the limit", test.functions, test.types, got, test.want)
		}
	}
}

func TestAGodPackageGivesItsCountsAgainstTheirLimits(t *testing.T) {
	project := coupling.NewProject(appModule)
	store := appPackage("store")
	project.AddPackage(store)
	project.AddPackage(appPackage("undescribed"))
	project.Describe(store, coupling.Traits{Functions: 130, Types: 12})

	want := []Issue{{
		Kind:        GodPackage,
		Severity:    Medium,
		Source:      "example.com/app/store",
		Target:      "130 functions, 12 types",
		Description: "The package is large (functions: 130/120, types: 12/60)." + notKnown,
		Action: "If its responsibilities evolve independently, consider a package for each, named after what it provides, " +
			"as net/http leaves cookies to net/http/cookiejar.",
		Score:      0.5,
		TimesLimit: 130.0 / 120,

		atWorstCase: true,
	}}
	if got := Structure(project, defaultLimits); !slices.Equal(got, want) {
		t.Errorf("the issues are\n%+v, want\n%+v", got, want)
	}
}

// largeBy is the only issue about a package with these counts that was read whole, or not.
func largeBy(t *testing.T, traits coupling.Traits) Issue {
	t.Helper()
	project, store := coupling.NewProject(appModule), appPackage("store")
	project.AddPackage(store)
	project.Describe(store, traits)
	got := Structure(project, defaultLimits)
	if len(got) != 1 || got[0].Kind != GodPackage {
		t.Fatalf("with %+v the issues are %+v, want one about the size", traits, got)
	}
	return got[0]
}

func TestAPackageLargeOnlyByItsTypesThatRunsLittleCodeIsAVocabularyAndOnlyLow(t *testing.T) {
	for of, test := range map[string]struct {
		functions, methods, types, statements int
		want                                  Severity
	}{
		"the types of an API, as api/tooling/definitions of Grafana":              {6, 60, 221, 383, Low},
		"as many types whose methods run thousands of statements, as its pkg/api": {56, 333, 228, 5790, High},
		"types with no code":                          {0, 0, 61, 0, Low},
		"as much code as a vocabulary has":            {60, 60, 61, 700, Low},
		"one statement more":                          {60, 60, 61, 701, Medium},
		"one statement more, with twice the types":    {0, 0, 121, 701, High},
		"as many functions as a vocabulary has":       {120, 0, 61, 0, Low},
		"as many methods as a vocabulary has":         {0, 120, 61, 0, Low},
		"one method more":                             {0, 121, 61, 0, Medium},
		"one method more, with the functions":         {60, 61, 61, 0, Medium},
		"one method more, with twice the types":       {1, 120, 121, 0, High},
		"125 services, each method passes a call on":  {4, 626, 126, 630, High},
		"the same services, with two local variables": {4, 626, 126, 1880, High},
		"over the limit of functions too":             {121, 0, 326, 0, High},
		"over the limit of functions alone":           {121, 0, 60, 0, Medium},
		"far over the limit of functions, few types":  {241, 0, 0, 0, High},
	} {
		got := largeBy(t, coupling.Traits{
			Functions: test.functions, Methods: test.methods, Types: test.types, Statements: test.statements, ReadWhole: true,
		})
		if got.Severity != test.want {
			t.Errorf("%s: the severity is %v, want %v", of, got.Severity, test.want)
		}
	}
}

func TestAVocabularySaysWhatItIsAndWhatWouldMakeItCount(t *testing.T) {
	want := Issue{
		Kind:     GodPackage,
		Severity: Low,
		Source:   "example.com/app/store",
		Target:   "3 functions, 92 types",
		Description: "The package is a vocabulary: it is large only by its types (functions: 3/120, types: 92/60) and has " +
			"little code of its own (functions and methods together: 109/120, statements: 258/700). It would count with more than " +
			"120 functions and methods together, or with more than 700 statements.",
		Action:     "No action needed for its size. If its types are of subjects that change apart, consider a package for each.",
		Score:      0.5,
		TimesLimit: 92.0 / 60,
	}
	if got := largeBy(t, coupling.Traits{Functions: 3, Methods: 106, Types: 92, Statements: 258, ReadWhole: true}); got != want {
		t.Errorf("the issue is\n%+v, want\n%+v", got, want)
	}
}

// What it has is no matter of how often it changes: it is read as what it is with each volatility, as an entrypoint is.
func TestAVocabularyIsLowWhateverItsVolatility(t *testing.T) {
	for of, volatility := range map[string]coupling.VolatilityEvidence{
		"not known":       {},
		"High, declared":  {Subdomain: coupling.Core},
		"High, by commit": {HistoryRead: true, Commits: 400},
		"Low, by commit":  {HistoryRead: true},
	} {
		got := largeBy(t, coupling.Traits{Types: 130, ReadWhole: true, Volatility: volatility})
		if got.Severity != Low || got.AtWorstCase() {
			t.Errorf("%s: the issue is %+v, want a Low one that is no worst case", of, got)
		}
	}
}

func TestAPackageThatWasNotReadWholeIsNoVocabulary(t *testing.T) {
	part := largeBy(t, coupling.Traits{Functions: 3, Methods: 106, Types: 92, Statements: 258})
	if want := " What was read of it has little code (functions and methods together: 109/120, statements: 258/700), and not all of " +
		"it was read, so it is not taken for a vocabulary."; part.Severity != Medium ||
		!strings.Contains(part.Description, want) {
		t.Errorf("the issue is %+v, want Medium with %q", part, want)
	}
	for of, traits := range map[string]coupling.Traits{
		"with much code":     {Types: 92, Statements: 701},
		"with many methods":  {Functions: 20, Methods: 101, Types: 92},
		"with its functions": {Functions: 121, Types: 92},
		"when it is stable":  {Types: 92, Volatility: coupling.VolatilityEvidence{HistoryRead: true}},
	} {
		if got := largeBy(t, traits); strings.Contains(got.Description, "vocabulary") {
			t.Errorf("%s: the issue is %q, want it not to speak of a vocabulary", of, got.Description)
		}
	}
}

// wiredTo makes a project in which a package, named app, refers to this many others, more than once and to itself too.
func wiredTo(dependencies int) *coupling.Project {
	project, app := coupling.NewProject(appModule), appPackage("app")
	for i := range dependencies {
		refer(project, app, appPackage(fmt.Sprintf("dependency%d", i)))
	}
	refer(project, app, app)
	refer(project, app, coupling.Package{ImportPath: "net/http"})
	return project
}

// refer puts two references from a package to another in a project, and the packages of the project themselves.
func refer(project *coupling.Project, source, target coupling.Package) {
	for _, pkg := range []coupling.Package{source, target} {
		if pkg.ModulePath == appModule {
			project.AddPackage(pkg)
		}
	}
	for line := range 2 {
		project.AddReference(source, target, coupling.Reference{Kind: coupling.Call, Line: line})
	}
}

// expectSeverity checks the only issue that there should be, and that there is none when no severity is wanted.
func expectSeverity(t *testing.T, found []Issue, want Severity, score float64) {
	t.Helper()
	if want == 0 && len(found) == 0 {
		return
	}
	if len(found) != 1 || found[0].Severity != want || math.Abs(found[0].Score-score) > 1e-12 {
		t.Errorf("the issues are %+v, want one, %q with the score %v", found, want, score)
	}
}

func TestAPackageThatDependsOnTooManyOthersHasHighEfferentCoupling(t *testing.T) {
	const none Severity = 0
	for _, test := range []struct {
		limit        uint
		dependencies int
		want         Severity
		score        float64
	}{
		{30, 30, none, 0},
		{30, 45, Medium, 0.5},
		{30, 60, Medium, 1 - 60.0/90},
		{30, 61, High, 1 - 61.0/90},
		{4, 4, none, 0},
		{4, 6, Medium, 0.5},
		{4, 9, High, 0.25},
		{4, 12, High, 0},
		{4, 13, High, 0},
		{0, 1, High, 0},
		{math.MaxUint, 40, none, 0},
	} {
		expectSeverity(t, Structure(wiredTo(test.dependencies), Limits{test.limit, 20}), test.want, test.score)
	}
}

func TestHighEfferentCouplingCountsTheDependencies(t *testing.T) {
	want := []Issue{{
		Kind:        HighEfferentCoupling,
		Severity:    Medium,
		Source:      "example.com/app/app",
		Target:      "45 dependencies",
		Description: "The package depends on 45 other packages of the project (threshold: 30)." + notKnown,
		Action: "If its responsibilities evolve independently, consider a package for each, named after what it provides, " +
			"as net/http leaves cookies to net/http/cookiejar.",
		Score:      0.5,
		TimesLimit: 1.5,

		atWorstCase: true,
		limit:       30,
	}}
	if got := Structure(wiredTo(45), defaultLimits); !slices.Equal(got, want) {
		t.Errorf("the issues are\n%+v, want\n%+v", got, want)
	}
}

func TestTheWiringOfAnEntrypointIsExpected(t *testing.T) {
	want := []Issue{{
		Kind:        HighEfferentCoupling,
		Severity:    Low,
		Source:      "example.com/app/app",
		Target:      "90 dependencies",
		Description: "The entrypoint wires 90 packages of the project (threshold: 30): expected where a program starts, not a defect.",
		Action:      "No action needed: an entrypoint is expected to depend on many packages.",
		Score:       0,
		TimesLimit:  3,

		limit: 30,
	}}
	app, command := appPackage("app"), appPackage("cmd/app")
	volatile := coupling.VolatilityEvidence{Subdomain: coupling.Core}

	itself := wiredTo(90)
	itself.Describe(app, coupling.Traits{Command: true, Volatility: volatile})
	calledByACommand := wiredTo(90)
	calledByACommand.Describe(app, coupling.Traits{Volatility: volatile})
	calledByACommand.Describe(command, coupling.Traits{Command: true})
	refer(calledByACommand, command, app)

	for name, project := range map[string]*coupling.Project{"a command": itself, "what a command calls": calledByACommand} {
		if got := Structure(project, defaultLimits); !slices.Equal(got, want) {
			t.Errorf("with %s, the issues are\n%+v, want\n%+v", name, got, want)
		}
	}
}

// usedBy makes a project in which this many packages refer to one, named store.
func usedBy(dependents int) *coupling.Project {
	project, store := coupling.NewProject(appModule), appPackage("store")
	project.AddPackage(store)
	for i := range dependents {
		refer(project, appPackage(fmt.Sprintf("dependent%d", i)), store)
	}
	return project
}

func TestAPackageThatTooManyOthersDependOnHasHighAfferentCoupling(t *testing.T) {
	const none Severity = 0
	for _, test := range []struct {
		limit      uint
		dependents int
		want       Severity
		score      float64
	}{
		{20, 20, none, 0},
		{20, 21, Medium, 1 - 21.0/60},
		{20, 40, Medium, 1 - 40.0/60},
		{20, 41, High, 1 - 41.0/60},
		{20, 61, High, 0},
		{2, 2, none, 0},
		{2, 3, Medium, 0.5},
		{2, 5, High, 1 - 5.0/6},
	} {
		expectSeverity(t, Structure(usedBy(test.dependents), Limits{30, test.limit}), test.want, test.score)
	}
}

func TestHighAfferentCouplingCountsTheDependents(t *testing.T) {
	want := []Issue{{
		Kind:        HighAfferentCoupling,
		Severity:    Medium,
		Source:      "30 dependents",
		Target:      "example.com/app/store",
		Description: "30 other packages of the project depend on this one (threshold: 20)." + notKnown,
		Action:      "If it hides volatile knowledge, consider a small interface that offers only what its dependents use.",
		Score:       0.5,
		TimesLimit:  1.5,

		atWorstCase: true,
		limit:       20,
	}}
	if got := Structure(usedBy(30), defaultLimits); !slices.Equal(got, want) {
		t.Errorf("the issues are\n%+v, want\n%+v", got, want)
	}
}

func TestThePackagesFurthestAboveTheirLimitComeFirst(t *testing.T) {
	for name, limits := range map[string]Limits{"a limit": {30, 2}, "a limit of none": {30, 0}} {
		project := coupling.NewProject(appModule)
		for _, count := range []int{9, 27, 100, 11} {
			for i := range count {
				refer(project, appPackage(fmt.Sprintf("dependent%d", i)), appPackage(fmt.Sprintf("hub%d", count)))
			}
		}

		var got []string
		for _, issue := range NewReport(project, Structure(project, limits), History{}, false).Issues {
			got = append(got, issue.Source)
		}

		if want := []string{"100 dependents", "27 dependents", "11 dependents", "9 dependents"}; !slices.Equal(got, want) {
			t.Errorf("with %s, the hubs are listed as %v, want %v", name, got, want)
		}
	}
}

func TestAPreludeIsExpectedToHaveManyDependents(t *testing.T) {
	project, store := usedBy(100), appPackage("store")
	project.Describe(store, coupling.Traits{Prelude: true, Functions: 121})

	got := Structure(project, defaultLimits)

	if len(got) != 1 || got[0].Kind != GodPackage {
		t.Errorf("the issues of a large prelude with 100 dependents are %+v, want only the one of its size", got)
	}
}

func TestTheSeverityOfAFindingFollowsTheVolatilityOfItsPackage(t *testing.T) {
	const (
		stable = "so this is acceptable, and only risky if the package becomes volatile."
		medium = "so the severity is Medium at most."
		kept   = "so the severity is not lowered."
	)
	for _, test := range []struct {
		evidence        coupling.VolatilityEvidence
		ofMedium, ofBig Severity
		rests           string
	}{
		{coupling.VolatilityEvidence{Subdomain: coupling.Supporting, HistoryRead: true, Commits: 99}, Low, Low,
			"Its volatility is Low (Supporting subdomain), " + stable},
		{coupling.VolatilityEvidence{Subdomain: coupling.Generic, Override: coupling.HighVolatility}, Low, Low,
			"Its volatility is Low (Generic subdomain), " + stable},
		{coupling.VolatilityEvidence{Subdomain: coupling.Core, Override: coupling.LowVolatility}, Medium, High,
			"Its volatility is High (Core subdomain), " + kept},
		{coupling.VolatilityEvidence{Override: coupling.LowVolatility}, Low, Low,
			"Its volatility is Low (declared by the project), " + stable},
		{coupling.VolatilityEvidence{Override: coupling.MediumVolatility}, Medium, Medium,
			"Its volatility is Medium (declared by the project), " + medium},
		{coupling.VolatilityEvidence{Override: coupling.HighVolatility}, Medium, High,
			"Its volatility is High (declared by the project), " + kept},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 1}, Low, Low,
			"Its volatility is Low (commits in the window of the history: 1), " + stable},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 6}, Medium, Medium,
			"Its volatility is Medium (commits in the window of the history: 6), " + medium},
		{coupling.VolatilityEvidence{HistoryRead: true, Commits: 26}, Medium, High,
			"Its volatility is High (commits in the window of the history: 26), " + kept},
		{coupling.VolatilityEvidence{}, Medium, High, strings.TrimSpace(notKnown)},
	} {
		for limit, want := range map[uint]Severity{30: test.ofMedium, 20: test.ofBig} {
			for kind, got := range hubOfAllKinds(limit, test.evidence) {
				if got.Severity != want || !strings.HasSuffix(got.Description, "). "+test.rests) {
					t.Errorf("%s of a package with %+v is %s: %q\nwant %s, resting on %q",
						kind, test.evidence, got.Severity, got.Description, want, test.rests)
				}
				if idle := got.Action == "No action needed while this package stays stable."; idle != (want == Low) {
					t.Errorf("%s of a package with %+v is %s, and its action is %q", kind, test.evidence, got.Severity, got.Action)
				}
			}
		}
	}
}

// hubOfAllKinds gives by kind the three findings of one package with this evidence: 45 dependencies and 45 dependents
// under one limit, and a size that is as far above its own.
func hubOfAllKinds(limit uint, evidence coupling.VolatilityEvidence) map[Kind]Issue {
	return hubDescribed(limit, coupling.Traits{Volatility: evidence})
}

// hubDescribed is hubOfAllKinds of a package with these traits, but for its size.
func hubDescribed(limit uint, traits coupling.Traits) map[Kind]Issue {
	const count = 45
	hub, project := appPackage("app"), wiredTo(count)
	for i := range count {
		refer(project, appPackage(fmt.Sprintf("dependent%d", i)), hub)
	}
	traits.Functions = count * maxFunctions / int(limit)
	project.Describe(hub, traits)

	found := map[Kind]Issue{GodPackage: {}, HighEfferentCoupling: {}, HighAfferentCoupling: {}}
	for _, issue := range Structure(project, Limits{limit, limit}) {
		found[issue.Kind] = issue
	}
	return found
}

func TestAPackageWithinTheLimitsHasNoIssueHoweverVolatile(t *testing.T) {
	for _, volatility := range []coupling.Volatility{coupling.LowVolatility, coupling.MediumVolatility, coupling.HighVolatility} {
		project, app := wiredTo(30), appPackage("app")
		project.Describe(app, coupling.Traits{Functions: 120, Types: 60, Volatility: coupling.VolatilityEvidence{Override: volatility}})

		if got := Structure(project, defaultLimits); len(got) != 0 {
			t.Errorf("with %s volatility, the issues are %+v, want none", volatility, got)
		}
	}
}

func TestTheStructureIsTheSameWhateverTheOrderInWhichTheProjectWasFilled(t *testing.T) {
	const packages = 6
	filled := func(order []int) []Issue {
		project := coupling.NewProject(appModule)
		named := func(i int) coupling.Package { return appPackage(fmt.Sprintf("p%d", i)) }
		for _, i := range order {
			project.Describe(named(i), coupling.Traits{Functions: 121 + i})
			for _, j := range order {
				refer(project, named(i), named(j))
			}
		}
		return Structure(project, Limits{Dependencies: 3, Dependents: 3})
	}

	want := filled([]int{0, 1, 2, 3, 4, 5})

	if len(want) != 3*packages {
		t.Fatalf("the project has %d issues, want three of each package: %+v", len(want), want)
	}
	for _, order := range [][]int{{5, 4, 3, 2, 1, 0}, {3, 0, 5, 1, 4, 2}} {
		if got := filled(order); !slices.Equal(got, want) {
			t.Errorf("filled in the order %v, the project has the issues\n%+v, want\n%+v", order, got, want)
		}
	}
}

// A reader who counts the imports finds those of the generated files too.
func TestACountOfDependenciesOrOfDependentsSaysWhatOnlyGeneratedFilesImport(t *testing.T) {
	project := wiredTo(45)
	app := appPackage("app")
	hub := project.Dependencies(app)[0]
	for i := range 21 {
		refer(project, appPackage(fmt.Sprintf("user%02d", i)), hub)
	}
	project.AddGeneratedImport(app, hub) // counted
	project.AddGeneratedImport(app, app)
	project.AddGeneratedImport(app, coupling.Package{ImportPath: "net/http"})
	project.AddGeneratedImport(app, appPackage("made/one"))
	project.AddGeneratedImport(app, appPackage("made/other"))
	project.AddGeneratedImport(appPackage("made/one"), hub)
	want := []string{
		"The package depends on 45 other packages of the project (threshold: 30), not counting 2 that only its generated files import." + notKnown,
		"22 other packages of the project depend on this one (threshold: 20), not counting 1 of which only generated files import it." + notKnown,
	}

	got := descriptions(Structure(project, defaultLimits))

	if !slices.Equal(got, want) {
		t.Errorf("the issues say\n%q, want\n%q", got, want)
	}
	project.Describe(app, coupling.Traits{Command: true})
	const wired = "The entrypoint wires 45 packages of the project (threshold: 30), not counting 2 that only its generated files import: " +
		"expected where a program starts, not a defect."
	if got := descriptions(Structure(project, defaultLimits)); !slices.Contains(got, wired) {
		t.Errorf("the issues say\n%q, want one that says\n%q", got, wired)
	}
}

func descriptions(issues []Issue) []string {
	var all []string
	for _, each := range issues {
		all = append(all, each.Description)
	}
	return all
}

func TestAPackageThatDependsOnTooManyNamesTheOneThatItChangesWithTheMost(t *testing.T) {
	const depends = "The package depends on 45 other packages of the project (threshold: 30)."
	store := appPackage("store")
	commits := func(count int) coupling.VolatilityEvidence {
		return coupling.VolatilityEvidence{HistoryRead: true, Commits: count}
	}
	for name, test := range map[string]struct {
		traits coupling.Traits
		says   string
	}{
		"in most of its commits": {coupling.Traits{Volatility: commits(104), MostChangedWith: coupling.Companion{Package: store, Commits: 85}},
			" Of the 45, it changed with example.com/app/store the most: 85 of its 104 commits in the window of the history changed both."},
		"in half of them": {coupling.Traits{Volatility: commits(6), MostChangedWith: coupling.Companion{Package: store, Commits: 3}},
			" Of the 45, it changed with example.com/app/store the most: 3 of its 6 commits in the window of the history changed both."},
		"in a history that is cut": {coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 6, HistoryCut: true},
			MostChangedWith: coupling.Companion{Package: store, Commits: 4}},
			" Of the 45, it changed with example.com/app/store the most: at least 4 of its commits in the window of the history changed both."},
		"in fewer than half": {coupling.Traits{Volatility: commits(104), MostChangedWith: coupling.Companion{Package: store, Commits: 51}}, ""},
		"in two commits":     {coupling.Traits{Volatility: commits(2), MostChangedWith: coupling.Companion{Package: store, Commits: 2}}, ""},
		"none":               {coupling.Traits{Volatility: commits(104)}, ""},
	} {
		project := wiredTo(45)
		project.Describe(appPackage("app"), test.traits)

		if got := onlyIssue(t, Structure(project, defaultLimits)).Description; !strings.HasPrefix(got, depends+test.says+" Its volatility is ") {
			t.Errorf("of a package that changes with one %s the issue says\n%q, want it to start with\n%q", name, got, depends+test.says)
		}
	}
}
