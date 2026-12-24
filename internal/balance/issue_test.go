package balance

import (
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const a, b, c = "example.com/app/a", "example.com/app/b", "example.com/app/c"

func TestTheIssuesAreListedFromTheWorstWhateverTheOrderTheyWereFoundIn(t *testing.T) {
	want := []Issue{
		{Kind: PrimitiveObsession, Severity: Critical, Source: c, Target: c, Score: 0.9},
		{Kind: HiddenCoupling, Severity: High, Source: c, Target: c, Score: 0.1},
		{Kind: CascadingChangeRisk, Severity: High, Source: c, Target: c, Score: 0.2},
		{Kind: GlobalComplexity, Severity: High, Source: a, Target: c, Score: 0.2},
		{Kind: GlobalComplexity, Severity: High, Source: b, Target: a, Score: 0.2},
		{Kind: GlobalComplexity, Severity: High, Source: b, Target: c, Score: 0.2},
		{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a, Score: 0},
		{Kind: AccidentalVolatility, Severity: Low, Source: b, Target: b, Score: 0},
	}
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

	if got, want := NewReport(project, found, false).Issues, []Issue{medium}; !slices.Equal(got, want) {
		t.Errorf("by default the issues are %v, want %v", got, want)
	}
	if got, want := NewReport(project, found, true).Issues, []Issue{medium, low}; !slices.Equal(got, want) {
		t.Errorf("when all are asked for, the issues are %v, want %v", got, want)
	}
}

func issuesOf(found []Issue) []Issue {
	return NewReport(coupling.NewProject("example.com/app"), found, true).Issues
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
