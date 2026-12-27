package balance

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const a, b, c = "example.com/app/a", "example.com/app/b", "example.com/app/c"

func TestTheIssuesAreListedFromTheWorstAndTheDiagnosticsAfterTheOthersOfTheirSeverity(t *testing.T) {
	want := []Issue{
		{Kind: PrimitiveObsession, Severity: Critical, Source: c, Target: c, Score: 0.9},
		{Kind: CascadingChangeRisk, Severity: High, Source: c, Target: c, Score: 0.2},
		{Kind: GlobalComplexity, Severity: High, Source: a, Target: c, Score: 0.2},
		{Kind: GlobalComplexity, Severity: High, Source: b, Target: a, Score: 0.2},
		{Kind: GlobalComplexity, Severity: High, Source: b, Target: c, Score: 0.2},
		{Kind: HiddenCoupling, Severity: High, Source: c, Target: c, Score: 0.1},
		{Kind: HighAfferentCoupling, Severity: Medium, Source: "1000 dependents", Target: a, TimesLimit: 50},
		{Kind: HighAfferentCoupling, Severity: Medium, Source: "274 dependents", Target: b, TimesLimit: 13.7},
		{Kind: HighAfferentCoupling, Severity: Medium, Source: "225 dependents", Target: c, TimesLimit: 11.25},
		{Kind: HighAfferentCoupling, Severity: Medium, Source: "162 dependents", Target: "example.com/app/d", TimesLimit: 8.1},
		{Kind: HighEfferentCoupling, Severity: Medium, Source: a, Target: "148 dependencies", TimesLimit: 148.0 / 30},
		{Kind: HighAfferentCoupling, Severity: Medium, Source: "30 dependents", Target: "example.com/app/e", Score: 0.5, TimesLimit: 1.5},
		{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a, Score: 0},
		{Kind: HiddenCoupling, Severity: Medium, Source: a, Target: b, Score: 0.25},
		{Kind: AccidentalVolatility, Severity: Low, Source: b, Target: b, Score: 0},
	}
	// The order in which they were found never shows.
	for first := range want {
		var found []Issue
		for i := range want {
			found = append(found, want[(first+len(want)-i)%len(want)])
		}

		if got := issuesOf(found); !slices.Equal(got, want) {
			t.Errorf("found backwards from %d, the issues are\n%v, want\n%v", first, got, want)
		}
	}
}

func TestTheLowIssuesAreListedOnlyWhenAllAreAskedFor(t *testing.T) {
	low := Issue{Kind: PrimitiveObsession, Severity: Low, Source: a, Target: a}
	medium := Issue{Kind: GodPackage, Severity: Medium, Source: a, Target: a}
	project, found := coupling.NewProject("example.com/app"), []Issue{low, medium}

	if got, want := NewReport(project, found, History{}, false).Issues, []Issue{medium}; !slices.Equal(got, want) {
		t.Errorf("by default the issues are %v, want %v", got, want)
	}
	if got, want := NewReport(project, found, History{}, true).Issues, []Issue{medium, low}; !slices.Equal(got, want) {
		t.Errorf("when all are asked for, the issues are %v, want %v", got, want)
	}
}

func TestIssuesOfTheSameKindSourceAndTargetAreOneTheWorst(t *testing.T) {
	worst := Issue{Kind: GlobalComplexity, Severity: High, Source: a, Target: b, Score: 0.2, Description: "x", Action: "x"}
	with := func(change func(*Issue)) Issue {
		other := worst
		change(&other)
		return other
	}
	for _, other := range []Issue{
		with(func(i *Issue) { i.Severity, i.Score = Medium, 0.1 }),
		with(func(i *Issue) { i.Score, i.Description = 0.3, "a" }),
		with(func(i *Issue) { i.Description, i.Action = "y", "a" }),
		with(func(i *Issue) { i.Action = "y" }),
	} {
		expectOne(t, worst, other)
	}
	for _, other := range []Issue{
		with(func(i *Issue) { i.Kind = HiddenCoupling }),
		with(func(i *Issue) { i.Source = c }),
		with(func(i *Issue) { i.Target = c }),
	} {
		expectBoth(t, worst, other)
	}
}

func TestTheNumberOfDependenciesOrOfDependentsDoesNotTellIssuesApart(t *testing.T) {
	efferent := func(source, target string, score float64) Issue {
		return Issue{Kind: HighEfferentCoupling, Severity: High, Source: source, Target: target, Score: score}
	}
	afferent := func(source, target string, score float64) Issue {
		return Issue{Kind: HighAfferentCoupling, Severity: High, Source: source, Target: target, Score: score}
	}

	expectOne(t, efferent(a, "61 dependencies", 0.1), efferent(a, "9 dependencies", 0.2))
	expectOne(t, afferent("41 dependents", a, 0.1), afferent("9 dependents", a, 0.2))

	expectBoth(t, efferent(a, "61 dependencies", 0.1), efferent(b, "61 dependencies", 0.1))
	expectBoth(t, afferent("41 dependents", a, 0.1), afferent("41 dependents", b, 0.1))
	expectBoth(t, efferent(a, "61 dependencies", 0.1), efferent(a, "61 functions", 0.1))
	expectBoth(t, efferent(a, "61 dependencies", 0.1), efferent(a, "many dependencies", 0.1))
}

func TestTheSizeOfAGodPackageDoesNotTellIssuesApart(t *testing.T) {
	god := func(source, target string, severity Severity) Issue {
		return Issue{Kind: GodPackage, Severity: severity, Source: source, Target: target, Score: 0.5}
	}

	expectOne(t, god(a, "241 functions, 9 types", High), god(a, "130 functions, 12 types", Medium))
	expectOne(t, god(a, "130 functions, 9 types", Medium), god(a, "131 functions, 9 types", Medium))

	expectBoth(t, god(a, "130 functions, 9 types", Medium), god(b, "130 functions, 9 types", Medium))
	expectBoth(t, god(a, "130 functions, 9 types", Medium), god(a, "130 functions", Medium))
}

func TestTheNumbersOfTheParametersOfAFunctionDoNotTellIssuesApart(t *testing.T) {
	primitive := func(source, target string, timesLimit float64) Issue {
		return Issue{Kind: PrimitiveObsession, Severity: Low, Source: source, Target: target, Score: 0.7, TimesLimit: timesLimit}
	}

	expectOne(t, primitive(a, "loadDir: 4 of 4 parameters", 4.0/3), primitive(a, "loadDir: 3 of 3 parameters", 1))

	expectBoth(t, primitive(a, "loadDir: 3 of 3 parameters", 1), primitive(a, "loadFile: 3 of 3 parameters", 1))
	expectBoth(t, primitive(a, "loadDir: 3 of 3 parameters", 1), primitive(b, "loadDir: 3 of 3 parameters", 1))
}

func expectOne(t *testing.T, worst, other Issue) {
	t.Helper()
	for _, found := range [][]Issue{{worst, other}, {other, worst}} {
		if got := issuesOf(found); !slices.Equal(got, []Issue{worst}) {
			t.Errorf("of %v the issues are %v, want only %v", found, got, worst)
		}
	}
}

func expectBoth(t *testing.T, one, other Issue) {
	t.Helper()
	if got := issuesOf([]Issue{one, other}); len(got) != 2 {
		t.Errorf("the issues are %v, want both %v and %v", got, one, other)
	}
}

func issuesOf(found []Issue) []Issue {
	return NewReport(coupling.NewProject("example.com/app"), found, History{}, true).Issues
}

func TestASeverityAndAKindReadAsTheirNames(t *testing.T) {
	for _, test := range []struct{ got, want string }{
		{Low.String(), "Low"},
		{Medium.String(), "Medium"},
		{High.String(), "High"},
		{Critical.String(), "Critical"},
		{string(GlobalComplexity), "Global Complexity"},
		{string(CascadingChangeRisk), "Cascading Change Risk"},
		{string(HighEfferentCoupling), "High Efferent Coupling"},
		{string(HighAfferentCoupling), "High Afferent Coupling"},
		{string(GodPackage), "God Package"},
		{string(PrimitiveObsession), "Primitive Obsession"},
		{string(HiddenCoupling), "Hidden Coupling"},
		{string(AccidentalVolatility), "Accidental Volatility"},
	} {
		if test.got != test.want {
			t.Errorf("%q should read %q", test.got, test.want)
		}
	}
}

func TestTheKindsThatOnlyTheCommitsShowAreDiagnostics(t *testing.T) {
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
		if got := kind.Diagnostic(); got != want {
			t.Errorf("%s is a diagnostic: %t, want %t", kind, got, want)
		}
	}
}

func TestEachKindSaysWhyItMatters(t *testing.T) {
	said := map[string]Kind{}
	for kind, words := range map[Kind]string{
		GlobalComplexity:     "distant package",
		CascadingChangeRisk:  "cascade",
		HighEfferentCoupling: "depends on too many others",
		HighAfferentCoupling: "many others depend on",
		GodPackage:           "too many functions or types",
		PrimitiveObsession:   "parameters of basic types",
		HiddenCoupling:       "no reference between the packages",
		AccidentalVolatility: "expected to be stable",
	} {
		why := kind.Why()
		if !strings.Contains(why, words) || !strings.HasSuffix(why, ".") {
			t.Errorf("%s matters because %q, want whole sentences with %q", kind, why, words)
		}
		if other, repeated := said[why]; repeated {
			t.Errorf("%s and %s matter for the same reason: %q", kind, other, why)
		}
		said[why] = kind
	}
}
