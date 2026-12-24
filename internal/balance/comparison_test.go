package balance

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestTheIssuesOfTwoReportsAreComparedByTheirKeys(t *testing.T) {
	issue := func(kind Kind, severity Severity, source, target string) Issue {
		return Issue{Kind: kind, Severity: severity, Source: source, Target: target, Score: 0.5, TimesLimit: 1.5}
	}
	same, resolved := issue(GodPackage, High, a, "145 functions, 39 types"), issue(GlobalComplexity, High, a, c)
	new1, new2 := issue(CascadingChangeRisk, High, a, b), issue(PrimitiveObsession, Low, a, "Save: 3 of 4 parameters")
	before, after := issue(HighEfferentCoupling, Medium, a, "31 dependencies"), issue(HighEfferentCoupling, High, a, "62 dependencies")

	got := Compare(
		Report{Issues: []Issue{same, resolved, before}, Score: 0.75, Grade: GradeB},
		Report{Issues: []Issue{after, new1, same, new2}, Score: 0.5, Grade: GradeC},
	)

	if !slices.Equal(got.New, []Issue{new1, new2}) || !slices.Equal(got.Resolved, []Issue{resolved}) ||
		!slices.Equal(got.Worsened, []Change{{Issue: after, Was: before}}) || got.Unchanged != 1 {
		t.Errorf("the comparison is %+v, want two new issues, one resolved, one worsened with what it was and one unchanged", got)
	}
	if got.ScoreDelta != -0.25 || got.Before != GradeB || got.After != GradeC {
		t.Errorf("the score changed by %v from %v to %v, want -0.25 from B to C", got.ScoreDelta, got.Before, got.After)
	}
}

func TestAStrongCouplingIsOneIssueWhateverItsKindBecame(t *testing.T) {
	issue := func(kind Kind, severity Severity, target string) Issue {
		return Issue{Kind: kind, Severity: severity, Source: a, Target: target}
	}
	still, cascading := issue(GlobalComplexity, Medium, b), issue(CascadingChangeRisk, High, b)
	for name, test := range map[string]struct {
		then, now Issue
		want      Comparison
	}{
		"rose":      {still, cascading, Comparison{Worsened: []Change{{Issue: cascading, Was: still}}}},
		"improved":  {cascading, still, Comparison{Unchanged: 1}},
		"stayed":    {issue(GlobalComplexity, High, b), cascading, Comparison{Unchanged: 1}},
		"is not it": {issue(GlobalComplexity, High, c), cascading, Comparison{New: []Issue{cascading}, Resolved: []Issue{issue(GlobalComplexity, High, c)}}},
		"is of another kind": {issue(HiddenCoupling, Medium, b), cascading,
			Comparison{New: []Issue{cascading}, Resolved: []Issue{issue(HiddenCoupling, Medium, b)}}},
	} {
		got := Compare(Report{Issues: []Issue{test.then}}, Report{Issues: []Issue{test.now}})

		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("of a coupling that %s the comparison is\n%+v, want\n%+v", name, got, test.want)
		}
	}
	rose := Compare(Report{Issues: []Issue{still}}, Report{Issues: []Issue{cascading}})
	if got := rose.Ratchet(High); !slices.Equal(got.Blocking, rose.Worsened) {
		t.Errorf("the ratchet is blocked by %+v, want the coupling that rose", got.Blocking)
	}
	if still.Key() == cascading.Key() {
		t.Error("the two kinds have one key, and the identifiers of the document come from it")
	}
}

func TestADifferenceThatOnlyTheOrderOfTheSumsMakesIsNone(t *testing.T) {
	for score, want := range map[float64]float64{math.Nextafter(0.5, 0): 0, math.Nextafter(0.5, 1): 0, 0.75: 0.25} {
		if got := Compare(Report{Score: 0.5}, Report{Score: score}).ScoreDelta; got != want {
			t.Errorf("from 0.5 to %v the score changes by %v, want %v", score, got, want)
		}
	}
}

func TestAnIssueIsWorsenedByItsSeverityItsScoreOrItsCount(t *testing.T) {
	before := Issue{Kind: HighEfferentCoupling, Severity: Medium, Source: a, Target: "31 dependencies", Score: 0.5, TimesLimit: 1.5}
	for name, test := range map[string]struct {
		change func(now *Issue)
		want   bool
	}{
		"with nothing changed":          {func(*Issue) {}, false},
		"with other words":              {func(now *Issue) { now.Description, now.Action = "x", "y" }, false},
		"with a higher severity":        {func(now *Issue) { now.Severity = High }, true},
		"with a lower severity":         {func(now *Issue) { now.Severity = Low }, false},
		"with a lower score":            {func(now *Issue) { now.Score = 0.49 }, true},
		"with a higher score":           {func(now *Issue) { now.Score = 0.51 }, false},
		"with a score a last bit lower": {func(now *Issue) { now.Score = math.Nextafter(0.5, 0) }, false},
		"with a larger count":           {func(now *Issue) { now.Target, now.TimesLimit = "32 dependencies", 1.6 }, true},
		"with a smaller count":          {func(now *Issue) { now.Target, now.TimesLimit = "30 dependencies", 1.4 }, false},
	} {
		now := before
		test.change(&now)

		got := Compare(Report{Issues: []Issue{before}}, Report{Issues: []Issue{now}})

		if (len(got.Worsened) == 1) != test.want || len(got.Worsened)+got.Unchanged != 1 {
			t.Errorf("an issue %s is worsened: %t, want %t", name, len(got.Worsened) == 1, test.want)
		}
	}
}

func TestTheCountOfAnIssueIsWhatItsKeyLeavesOut(t *testing.T) {
	for _, test := range []struct{ source, target, want string }{
		{a, "148 dependencies", "148 dependencies"},
		{"25 dependents", b, "25 dependents"},
		{a, "145 functions, 39 types", "145 functions, 39 types"},
		{a, "Store.Save: 3 of 4 parameters", "3 of 4 parameters"},
		{a, b, ""},
	} {
		issue := Issue{Source: test.source, Target: test.target}

		if got := issue.Count(); got != test.want {
			t.Errorf("the count of %s -> %s is %q, want %q", test.source, test.target, got, test.want)
		}
		if key := issue.Key(); (key.Source != test.source || key.Target != test.target) != (test.want != "") {
			t.Errorf("the key of %s -> %s is %+v, which does not leave out the count %q alone", test.source, test.target, key, test.want)
		}
	}
}

func TestARatchetIsBlockedByWhatIsNewAtItsSeverityOrRoseToIt(t *testing.T) {
	issue := func(kind Kind, severity Severity) Issue {
		return Issue{Kind: kind, Severity: severity, Source: a, Target: b}
	}
	change := func(kind Kind, was, now Severity) Change {
		return Change{Issue: issue(kind, now), Was: issue(kind, was)}
	}
	created := []Issue{issue(GlobalComplexity, High), issue(AccidentalVolatility, High), issue(GodPackage, Low)}
	grew, rose := change(HighEfferentCoupling, High, High), change(HighAfferentCoupling, Medium, High)
	mild, rare, diagnostic := change(PrimitiveObsession, Low, Medium), change(GodPackage, Low, Low), change(AccidentalVolatility, Low, High)
	comparison := Comparison{
		New: created, Resolved: []Issue{issue(HiddenCoupling, Critical)}, Worsened: []Change{grew, rose, mild, rare, diagnostic},
	}
	for _, test := range []struct {
		failOn, from   Severity
		want           []Change
		already, below int
	}{
		{0, High, []Change{{Issue: created[0]}, rose}, 1, 2},
		{High, High, []Change{{Issue: created[0]}, rose}, 1, 2},
		{Critical, Critical, nil, 0, 4},
		{Medium, Medium, []Change{{Issue: created[0]}, mild}, 2, 1},
		{Low, Low, []Change{{Issue: created[0]}, {Issue: created[2]}}, 4, 0},
	} {
		got := comparison.Ratchet(test.failOn)

		if !slices.Equal(got.Blocking, test.want) || got.FailOn != test.from || got.Passed() != (len(test.want) == 0) {
			t.Errorf("a ratchet that fails on %q gives %+v and passed: %t, want %+v from %v", test.failOn, got, got.Passed(), test.want, test.from)
		}
		if got.Already != test.already || got.Below != test.below {
			t.Errorf("a ratchet that fails on %q lets %d worsened issues pass that were there and %d below it, want %d and %d",
				test.failOn, got.Already, got.Below, test.already, test.below)
		}
	}
}
