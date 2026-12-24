package balance

import (
	"math"
	"slices"
	"testing"
)

func TestTheIssuesOfTwoReportsAreComparedByTheirKeys(t *testing.T) {
	issue := func(kind Kind, severity Severity, source, target string) Issue {
		return Issue{Kind: kind, Severity: severity, Source: source, Target: target, Score: 0.5, TimesLimit: 1.5}
	}
	same, resolved := issue(GodPackage, High, a, "145 functions, 39 types"), issue(GlobalComplexity, High, a, b)
	new1, new2 := issue(CascadingChangeRisk, High, a, b), issue(PrimitiveObsession, Low, a, "Save: 3 of 4 parameters")
	before, after := issue(HighEfferentCoupling, Medium, a, "31 dependencies"), issue(HighEfferentCoupling, High, a, "62 dependencies")

	got := Compare(
		Report{Issues: []Issue{same, resolved, before}, Score: 0.75, Grade: GradeB},
		Report{Issues: []Issue{after, new1, same, new2}, Score: 0.5, Grade: GradeC},
	)

	if !slices.Equal(got.New, []Issue{new1, new2}) || !slices.Equal(got.Resolved, []Issue{resolved}) ||
		!slices.Equal(got.Worsened, []Issue{after}) || got.Unchanged != 1 {
		t.Errorf("the comparison is %+v, want two new issues, one resolved, one worsened as it is now and one unchanged", got)
	}
	if got.ScoreDelta != -0.25 || got.Before != GradeB || got.After != GradeC {
		t.Errorf("the score changed by %v from %v to %v, want -0.25 from B to C", got.ScoreDelta, got.Before, got.After)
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

func TestARatchetIsBlockedByTheNewAndTheWorsenedIssuesOfItsSeverity(t *testing.T) {
	issue := func(kind Kind, severity Severity) Issue {
		return Issue{Kind: kind, Severity: severity, Source: a, Target: b}
	}
	comparison := Comparison{
		New:      []Issue{issue(GlobalComplexity, High), issue(AccidentalVolatility, High), issue(GodPackage, Low)},
		Resolved: []Issue{issue(HiddenCoupling, Critical)},
		Worsened: []Issue{issue(HighEfferentCoupling, High), issue(HighAfferentCoupling, Medium)},
	}
	for _, test := range []struct {
		failOn, from Severity
		want         []Issue
	}{
		{0, High, []Issue{comparison.New[0], comparison.Worsened[0]}},
		{High, High, []Issue{comparison.New[0], comparison.Worsened[0]}},
		{Critical, Critical, nil},
		{Medium, Medium, []Issue{comparison.New[0], comparison.Worsened[0], comparison.Worsened[1]}},
		{Low, Low, []Issue{comparison.New[0], comparison.New[2], comparison.Worsened[0], comparison.Worsened[1]}},
	} {
		got := comparison.Ratchet(test.failOn)

		if !slices.Equal(got.Blocking, test.want) || got.FailOn != test.from || got.Passed() != (len(test.want) == 0) {
			t.Errorf("a ratchet that fails on %q gives %+v and passed: %t, want %+v from %v", test.failOn, got, got.Passed(), test.want, test.from)
		}
	}
}
