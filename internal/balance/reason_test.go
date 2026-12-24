package balance

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

func TestWithNoIssueThatCountsTheReasonIsTheNumberOfInternalCouplings(t *testing.T) {
	diagnostics := []Issue{
		{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a},
		{Kind: AccidentalVolatility, Severity: Medium, Source: b, Target: b},
	}
	for _, test := range []struct {
		internal int
		found    []Issue
		want     string
	}{
		{0, nil, "0 internal couplings: too little data to certify balance; grade capped at B."},
		{1, nil, "1 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{9, nil, "9 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{10, nil, "No surfaced coupling issues across 10 internal coupling(s); grade reflects low issue density."},
		{0, diagnostics, "0 internal couplings: too little data to certify balance; grade capped at B. " +
			"2 diagnostic(s) reported but not graded."},
		{9, diagnostics, "9 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B. " +
			"2 diagnostic(s) reported but not graded."},
		{12, diagnostics, "No surfaced coupling issues across 12 internal coupling(s); grade reflects low issue density. " +
			"2 diagnostic(s) reported but not graded."},
		{12, []Issue{{Kind: PrimitiveObsession, Severity: Low, Source: a, Target: a}},
			"No surfaced coupling issues across 12 internal coupling(s); grade reflects low issue density."},
	} {
		if got := NewReport(projectWith(test.internal), test.found, false).Reason.Summary; got != test.want {
			t.Errorf("with %d internal couplings and %v, the reason is\n%q, want\n%q", test.internal, test.found, got, test.want)
		}
	}
}

func TestTheReasonNamesUpToThreeKindsThatWeighMost(t *testing.T) {
	for _, test := range []struct {
		name  string
		found []Issue
		want  []Contribution
	}{
		{"a fourth kind", slices.Concat(
			issuesOfKind(GodPackage, High), issuesOfKind(HiddenCoupling, Critical),
			issuesOfKind(PrimitiveObsession, Medium), issuesOfKind(GlobalComplexity, Critical, Medium),
		), []Contribution{{GlobalComplexity, 2, Critical}, {HiddenCoupling, 1, Critical}, {GodPackage, 1, High}}},
		{"many mild issues against a bad one", slices.Concat(
			issuesOfKind(GlobalComplexity, Critical), issuesOfKind(GodPackage, Medium, Medium, Medium),
		), []Contribution{{GodPackage, 3, Medium}, {GlobalComplexity, 1, Critical}}},
		{"the same weight, in more issues", slices.Concat(
			issuesOfKind(CascadingChangeRisk, Critical), issuesOfKind(HiddenCoupling, Medium, Medium),
		), []Contribution{{HiddenCoupling, 2, Medium}, {CascadingChangeRisk, 1, Critical}}},
		{"the same weight and count", inThisOrder(
			issuesOfKind(CascadingChangeRisk, High), issuesOfKind(HiddenCoupling, High), issuesOfKind(GlobalComplexity, High),
			issuesOfKind(PrimitiveObsession, High), issuesOfKind(GodPackage, High), issuesOfKind(HighEfferentCoupling, High),
			issuesOfKind(HighAfferentCoupling, High),
		), []Contribution{{CascadingChangeRisk, 1, High}, {GlobalComplexity, 1, High}, {GodPackage, 1, High}}},
		{"diagnostics", slices.Concat(
			issuesOfKind(AccidentalVolatility, Medium, Medium), issuesOfKind(GodPackage, Medium),
		), []Contribution{{GodPackage, 1, Medium}}},
		{"low issues", slices.Concat(
			issuesOfKind(PrimitiveObsession, Low, Low, Low), issuesOfKind(GodPackage, Medium, Low),
		), []Contribution{{GodPackage, 1, Medium}}},
		{"only low issues", issuesOfKind(PrimitiveObsession, Low), nil},
		{"no issue", nil, nil},
	} {
		if got := NewReport(projectWith(100), test.found, true).Reason.Leading; !slices.Equal(got, test.want) {
			t.Errorf("with %s, the kinds are %v, want %v", test.name, got, test.want)
		}
	}
}

func TestTheReasonNamesTheDimensionThatWeighsMost(t *testing.T) {
	strength, distance, volatility := issuesOfKind(PrimitiveObsession, Medium), issuesOfKind(GodPackage, Medium), issuesOfKind(HiddenCoupling, Medium)
	for _, test := range []struct {
		name  string
		found []Issue
		want  Dimension
	}{
		{"no issue", nil, ""},
		{"only a diagnostic", issuesOfKind(AccidentalVolatility, Critical), ""},
		{"only a low issue", issuesOfKind(GodPackage, Low), ""},
		{"low issues beside one that counts", slices.Concat(issuesOfKind(GodPackage, Low, Low, Low), strength), StrengthDimension},
		{"a tie of the three", slices.Concat(strength, distance, volatility), VolatilityDimension},
		{"a tie of strength and distance", slices.Concat(strength, distance), DistanceDimension},
		{"a tie of strength and volatility", slices.Concat(strength, volatility), VolatilityDimension},
		{"a worse issue of strength", slices.Concat(issuesOfKind(PrimitiveObsession, High), issuesOfKind(GodPackage, Medium), volatility), StrengthDimension},
		{"two kinds of one dimension", slices.Concat(
			issuesOfKind(PrimitiveObsession, High), issuesOfKind(GodPackage, Medium), issuesOfKind(GlobalComplexity, Medium),
		), DistanceDimension},

		{"global complexity", issuesOfKind(GlobalComplexity, Medium), DistanceDimension},
		{"cascading change risk", issuesOfKind(CascadingChangeRisk, Medium), VolatilityDimension},
		{"high efferent coupling", issuesOfKind(HighEfferentCoupling, Medium), DistanceDimension},
		{"high afferent coupling", issuesOfKind(HighAfferentCoupling, Medium), DistanceDimension},
		{"a god package", distance, DistanceDimension},
		{"primitive obsession", strength, StrengthDimension},
		{"hidden coupling", volatility, VolatilityDimension},
	} {
		if got := NewReport(projectWith(100), test.found, true).Reason.Dimension; got != test.want {
			t.Errorf("with %s, the dimension is %q, want %q", test.name, got, test.want)
		}
	}
}

func TestTheReasonForAGradeWithIssuesReadsAsOneLine(t *testing.T) {
	accidental := issuesOfKind(AccidentalVolatility, Medium, High)
	for _, test := range []struct {
		found []Issue
		want  string
		note  string
	}{
		{
			found: issuesOfKind(GodPackage, Medium, Medium, Low),
			want:  "Driven by 2 medium issue(s), led by God Package (2); distance is the largest contributor.",
		},
		{
			found: slices.Concat(issuesOfKind(GlobalComplexity, Critical, High), issuesOfKind(HiddenCoupling, High, Medium, Low), issuesOfKind(PrimitiveObsession, Medium)),
			want: "Driven by 3 high/critical issue(s), led by Global Complexity (2), Hidden Coupling (2), Primitive Obsession (1); " +
				"distance is the largest contributor. Volatility/churn contributes through 2 issue(s).",
			note: "Volatility/churn contributes through 2 issue(s).",
		},
		{
			found: slices.Concat(issuesOfKind(CascadingChangeRisk, High), accidental),
			want: "Driven by 1 high/critical issue(s), led by Cascading Change Risk (1); volatility is the largest contributor. " +
				"Volatility/churn contributes through 1 issue(s), plus 2 accidental-volatility diagnostic(s) reported but not graded.",
			note: "Volatility/churn contributes through 1 issue(s), plus 2 accidental-volatility diagnostic(s) reported but not graded.",
		},
		{
			found: slices.Concat(issuesOfKind(GodPackage, Medium), accidental),
			want: "Driven by 1 medium issue(s), led by God Package (1); distance is the largest contributor. " +
				"Volatility/churn contributes through 0 issue(s), plus 2 accidental-volatility diagnostic(s) reported but not graded.",
			note: "Volatility/churn contributes through 0 issue(s), plus 2 accidental-volatility diagnostic(s) reported but not graded.",
		},
	} {
		got := NewReport(projectWith(100), test.found, true).Reason
		if got.Summary != test.want {
			t.Errorf("the reason is\n%q, want\n%q", got.Summary, test.want)
		}
		if got.VolatilityNote != test.note {
			t.Errorf("the note about volatility is\n%q, want\n%q", got.VolatilityNote, test.note)
		}
	}
}

func TestAskingForAllTheIssuesChangesNeitherTheGradeNorTheReason(t *testing.T) {
	low := issuesOfKind(PrimitiveObsession, Low, Low)
	for name, found := range map[string][]Issue{
		"high issues":         issuesOfKind(GlobalComplexity, High),
		"medium issues":       issuesOfKind(GodPackage, Medium),
		"volatility":          issuesOfKind(HiddenCoupling, Medium, Low, Low),
		"issues, diagnostics": slices.Concat(issuesOfKind(GodPackage, Medium), issuesOfKind(AccidentalVolatility, Medium)),
	} {
		for _, internal := range []int{0, 5, 100} {
			project, found := projectWith(internal), slices.Concat(low, found)

			byDefault, all := NewReport(project, found, false), NewReport(project, found, true)

			if byDefault.Count(Low) != 0 || all.Count(Low) < len(low) {
				t.Errorf("%d low issues are listed by default, and %d when all are asked for", byDefault.Count(Low), all.Count(Low))
			}
			if all.Grade != byDefault.Grade || !reflect.DeepEqual(all.Reason, byDefault.Reason) {
				t.Errorf("with %s and %d internal couplings, asking for all changes %v, %+v\nto %v, %+v",
					name, internal, byDefault.Grade, byDefault.Reason, all.Grade, all.Reason)
			}
		}
	}
}

func TestWithNoIssueThatCountsTheReasonOnlyAddsTheListedLowIssuesThatWereNotGraded(t *testing.T) {
	low, diagnostic := issuesOfKind(PrimitiveObsession, Low, Low), issuesOfKind(AccidentalVolatility, Medium)
	for _, found := range [][]Issue{low, slices.Concat(low, diagnostic)} {
		for _, internal := range []int{0, 5, 100} {
			project := projectWith(internal)

			byDefault, all := NewReport(project, found, false), NewReport(project, found, true)

			want := byDefault.Reason
			want.Summary += " 2 low issue(s) reported but not graded."
			if all.Grade != byDefault.Grade || !reflect.DeepEqual(all.Reason, want) {
				t.Errorf("with %d internal couplings, when all are asked for the grade is %v for\n%+v, want %v for\n%+v",
					internal, all.Grade, all.Reason, byDefault.Grade, want)
			}
		}
	}
}

// inThisOrder joins the issues with scores that keep them listed as they come here.
func inThisOrder(issues ...[]Issue) []Issue {
	joined := slices.Concat(issues...)
	for i := range joined {
		joined[i].Score = float64(i) / 10
	}
	return joined
}

// issuesOfKind makes a different issue of this kind for each severity.
func issuesOfKind(kind Kind, severities ...Severity) []Issue {
	var issues []Issue
	for i, severity := range severities {
		source := fmt.Sprintf("example.com/app/p%d", i)
		issues = append(issues, Issue{Kind: kind, Severity: severity, Source: source, Target: source})
	}
	return issues
}
