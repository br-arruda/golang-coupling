package balance

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestWithNoIssueThatCountsTheReasonIsTheNumberOfInternalCouplings(t *testing.T) {
	diagnostics := []Issue{
		{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a},
		{Kind: HiddenCoupling, Severity: High, Source: a, Target: b},
	}
	for _, test := range []struct {
		internal int
		found    []Issue
		want     string
	}{
		{0, nil, "0 internal couplings: too little data to certify balance; grade capped at B."},
		{1, nil, "1 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{9, nil, "9 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{10, nil, "No graded coupling issues across 10 internal coupling(s); grade reflects low issue density."},
		{0, diagnostics, "0 internal couplings: too little data to certify balance; grade capped at B. " +
			"2 diagnostic(s) reported but not graded."},
		{9, diagnostics, "9 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B. " +
			"2 diagnostic(s) reported but not graded."},
		{12, diagnostics, "No graded coupling issues across 12 internal coupling(s); grade reflects low issue density. " +
			"2 diagnostic(s) reported but not graded."},
		{12, []Issue{{Kind: PrimitiveObsession, Severity: Low, Source: a, Target: a}},
			"No graded coupling issues across 12 internal coupling(s); grade reflects low issue density."},
	} {
		if got := NewReport(unbalanced(projectWith(test.internal)), test.found, History{}, false).Reason.Summary; got != test.want {
			t.Errorf("with %d internal couplings and %v, the reason is\n%q, want\n%q", test.internal, test.found, got, test.want)
		}
	}
}

func TestTheReasonOfABSaysWhatKeepsItFromBeingBetter(t *testing.T) {
	const (
		medium  = "Driven by 1 medium issue(s), led by God Package (1)."
		note    = " 1 diagnostic(s) reported but not graded."
		capped  = "too little data to certify balance; grade capped at B."
		none    = "0 internal couplings: " + capped
		oneOf12 = "The volatility of 1 of 12 internal coupling(s) is not known: " + capped
	)
	god, diagnostic := issuesOfKind(GodPackage, Medium), issuesOfKind(AccidentalVolatility, Medium)
	for _, test := range []struct {
		name              string
		unknown, internal int
		found             []Issue
		want              string
	}{
		{"no issue", 1, 12, nil, oneOf12},
		{"only a diagnostic", 1, 12, diagnostic, oneOf12 + " 1 diagnostic(s) reported but not graded."},
		{"few couplings", 3, 9, nil, "9 internal coupling(s): fewer than 10, and the volatility of 3 is not known, " + capped},
		{"an issue", 1, 12, god, medium + " " + oneOf12},
		{"an issue and a diagnostic", 1, 12, slices.Concat(god, diagnostic), medium + note + " " + oneOf12},
		{"every volatility known", 0, 12, god, medium},
		{"an issue that is enough for a B", 9, 9, god,
			medium + " 9 internal coupling(s): fewer than 10, and the volatility of 9 is not known, " + capped},
		{"a grade worse than a B", 12, 12, issuesOfKind(GodPackage, High),
			"Driven by 1 high/critical issue(s), led by God Package (1)."},
		{"an issue and no coupling", 0, 0, god, none + " 1 medium issue(s) reported, with no coupling to weigh against."},
		{"issues, a diagnostic and no coupling", 0, 0, slices.Concat(issuesOfKind(GodPackage, Medium, Medium), diagnostic),
			none + " 2 medium issue(s) reported, with no coupling to weigh against. 1 diagnostic(s) reported but not graded."},
		{"an issue and one coupling", 0, 1, god, medium}, // a C
		{"a worse issue and no coupling", 0, 0, issuesOfKind(GodPackage, High, Medium),
			"Driven by 1 high/critical issue(s), led by God Package (1)."},
	} {
		if got := NewReport(unbalanced(projectKnownBut(test.unknown, test.internal)), test.found, History{}, false).Reason.Summary; got != test.want {
			t.Errorf("with %s, the reason is\n%q, want\n%q", test.name, got, test.want)
		}
	}
}

func TestTheReasonSaysHowManyOfTheIssuesThatDriveTheGradeAreAtTheirWorstCase(t *testing.T) {
	const (
		settled = " at worst case, for a volatility that is not known: the history or declared subdomains would settle this."
		high    = "Driven by 2 high/critical issue(s), led by Global Complexity (2); distance is the largest contributor."
		medium  = "Driven by 2 medium issue(s), led by God Package (2)."
		note    = " Volatility/churn contributes through 1 issue(s)."
		capped  = " The volatility of 12 of 12 internal coupling(s) is not known: too little data to certify balance; grade capped at B."
	)
	strong, god := issuesOfKind(GlobalComplexity, High, High), issuesOfKind(GodPackage, Medium, Medium)
	cascading := issuesOfKind(CascadingChangeRisk, Medium)
	for _, test := range []struct {
		name              string
		unknown, internal int
		found             []Issue
		want              string
		count             int
	}{
		{"every High issue", 12, 12, atWorstCase(2, strong), high + " 2 of 2 high/critical issue(s)" + settled, 2},
		{"one High issue of two", 12, 12, atWorstCase(1, strong), high + " 1 of 2 high/critical issue(s)" + settled, 1},
		{"the High issues, and a note about the volatility", 12, 12, slices.Concat(atWorstCase(2, strong), cascading),
			high + note + " 2 of 2 high/critical issue(s)" + settled, 2},
		{"only Medium issues, which do not drive the grade", 12, 12, slices.Concat(strong, atWorstCase(2, god)), high, 0},
		{"Medium issues that leave a capped B", 12, 12, atWorstCase(2, god), medium + " 2 of 2 medium issue(s)" + settled + capped, 2},
		{"Medium issues that give a C", 6, 6, atWorstCase(1, god), medium + " 1 of 2 medium issue(s)" + settled, 1},
		{"none", 0, 12, strong, high, 0},
	} {
		got := NewReport(unbalanced(projectKnownBut(test.unknown, test.internal)), test.found, History{}, false).Reason

		if got.Summary != test.want || got.AtWorstCase != test.count {
			t.Errorf("at the worst case, %s: the reason counts %d and is\n%q, want %d and\n%q",
				test.name, got.AtWorstCase, got.Summary, test.count, test.want)
		}
		note := got.WorstCaseNote
		if isThere := strings.HasSuffix(note, settled) && strings.Contains(got.Summary, note); isThere != (test.count > 0) || !isThere && note != "" {
			t.Errorf("at the worst case, %s: the note of its own is %q, want the one of the summary, if any", test.name, note)
		}
	}
}

func TestTheReasonSaysWhatWouldSettleAWorstCaseByWhyTheVolatilityIsNotKnown(t *testing.T) {
	for name, test := range map[string]struct {
		history History
		settles string
	}{
		"not read":                               {History{Months: 6}, "the history or declared subdomains"},
		"cut":                                    {History{Read: true, Cut: true, Counted: 9}, "the whole history or declared subdomains"},
		"cut, and with most commits wide":        {History{Read: true, Cut: true, Wide: 3}, "the whole history or declared subdomains"},
		"read whole, and with most commits wide": {History{Read: true, Wide: 3}, "declared subdomains"},
		"read whole, and not that of the packages": {History{Read: true, Counted: 9}, "declared subdomains"},
	} {
		reason := NewReport(unbalanced(projectKnownBut(12, 12)), atWorstCase(1, issuesOfKind(GlobalComplexity, High)), test.history, false).Reason

		want := "1 of 1 high/critical issue(s) at worst case, for a volatility that is not known: " + test.settles + " would settle this."
		if reason.WorstCaseNote != want || !strings.Contains(reason.Summary, " "+want) {
			t.Errorf("with a history %s the note is %q, want %q, and in the reason\n%s", name, reason.WorstCaseNote, want, reason.Summary)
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
			issuesOfKind(GodPackage, High), issuesOfKind(CascadingChangeRisk, Critical),
			issuesOfKind(PrimitiveObsession, High), issuesOfKind(GlobalComplexity, Critical, High),
		), []Contribution{{GlobalComplexity, 2, Critical}, {CascadingChangeRisk, 1, Critical}, {GodPackage, 1, High}}},
		{"many issues against a worse one", slices.Concat(
			issuesOfKind(GlobalComplexity, Critical), issuesOfKind(GodPackage, High, High, High),
		), []Contribution{{GodPackage, 3, High}, {GlobalComplexity, 1, Critical}}},
		{"the same weight, in more issues", slices.Concat(
			issuesOfKind(CascadingChangeRisk, Critical, Critical, Critical), issuesOfKind(HighAfferentCoupling, High, High, High, High),
		), []Contribution{{HighAfferentCoupling, 4, High}, {CascadingChangeRisk, 3, Critical}}},
		{"the same weight and count", inThisOrder(
			issuesOfKind(CascadingChangeRisk, High), issuesOfKind(GlobalComplexity, High),
			issuesOfKind(PrimitiveObsession, High), issuesOfKind(GodPackage, High), issuesOfKind(HighEfferentCoupling, High),
			issuesOfKind(HighAfferentCoupling, High),
		), []Contribution{{CascadingChangeRisk, 1, High}, {GlobalComplexity, 1, High}, {GodPackage, 1, High}}},
		{"diagnostics", slices.Concat(
			issuesOfKind(AccidentalVolatility, Medium, Medium), issuesOfKind(HiddenCoupling, High, High), issuesOfKind(GodPackage, Medium),
		), []Contribution{{GodPackage, 1, Medium}}},
		{"low issues", slices.Concat(
			issuesOfKind(PrimitiveObsession, Low, Low, Low), issuesOfKind(GodPackage, Medium, Low),
		), []Contribution{{GodPackage, 1, Medium}}},
		{"only low issues", issuesOfKind(PrimitiveObsession, Low), nil},
		{"no issue", nil, nil},
	} {
		if got := NewReport(unbalanced(projectWith(100)), test.found, History{}, true).Reason.Leading; !slices.Equal(got, test.want) {
			t.Errorf("with %s, the kinds are %v, want %v", test.name, got, test.want)
		}
	}
}

func TestTheReasonNamesTheDimensionThatWeighsMost(t *testing.T) {
	strength, distance, volatility := issuesOfKind(PrimitiveObsession, Medium), issuesOfKind(GlobalComplexity, Medium), issuesOfKind(CascadingChangeRisk, Medium)
	size := issuesOfKind(GodPackage, Medium)
	for _, test := range []struct {
		name  string
		found []Issue
		want  Dimension
	}{
		{"no issue", nil, ""},
		{"only diagnostics", slices.Concat(issuesOfKind(AccidentalVolatility, Critical), issuesOfKind(HiddenCoupling, High)), ""},
		{"diagnostics beside one that counts", slices.Concat(issuesOfKind(HiddenCoupling, High, High), strength), StrengthDimension},
		{"only a low issue", issuesOfKind(GodPackage, Low), ""},
		{"low issues beside one that counts", slices.Concat(issuesOfKind(GodPackage, Low, Low, Low), strength), StrengthDimension},
		{"a tie of the three", slices.Concat(strength, distance, volatility), VolatilityDimension},
		{"a tie of strength and distance", slices.Concat(strength, distance), DistanceDimension},
		{"a tie of strength and volatility", slices.Concat(strength, volatility), VolatilityDimension},
		{"a worse issue of strength", slices.Concat(issuesOfKind(PrimitiveObsession, High), distance, volatility), StrengthDimension},
		{"two issues of one dimension", slices.Concat(
			issuesOfKind(CascadingChangeRisk, Critical), issuesOfKind(GlobalComplexity, High, High),
		), DistanceDimension},
		{"a size that weighs less", slices.Concat(size, issuesOfKind(CascadingChangeRisk, Medium, Medium)), VolatilityDimension},
		{"a size that weighs as much", slices.Concat(size, volatility), ""},
		{"sizes and numbers that weigh more together", slices.Concat(
			size, issuesOfKind(HighEfferentCoupling, Medium), issuesOfKind(HighAfferentCoupling, Medium), issuesOfKind(CascadingChangeRisk, Medium, Medium),
		), ""},

		{"global complexity", issuesOfKind(GlobalComplexity, Medium), DistanceDimension},
		{"cascading change risk", volatility, VolatilityDimension},
		{"high efferent coupling", issuesOfKind(HighEfferentCoupling, Medium), ""},
		{"high afferent coupling", issuesOfKind(HighAfferentCoupling, Medium), ""},
		{"a god package", size, ""},
		{"primitive obsession", strength, StrengthDimension},
	} {
		if got := NewReport(unbalanced(projectWith(100)), test.found, History{}, true).Reason.Dimension; got != test.want {
			t.Errorf("with %s, the dimension is %q, want %q", test.name, got, test.want)
		}
	}
}

func TestWithNoCouplingAMediumIssueDrivesNothing(t *testing.T) {
	medium := atWorstCase(1, issuesOfKind(CascadingChangeRisk, Medium))

	got := NewReport(unbalanced(projectWith(0)), medium, History{}, false).Reason

	if want := (Reason{Summary: got.Summary}); !reflect.DeepEqual(got, want) {
		t.Errorf("the reason is %+v, want nothing in it besides its text", got)
	}
}

func TestTheDiagnosticsAreNotedWhateverTheGradeRestsOn(t *testing.T) {
	const two = "2 diagnostic(s) reported but not graded."
	diagnostics, medium := issuesOfKind(HiddenCoupling, High, Medium), issuesOfKind(GodPackage, Medium)
	for _, test := range []struct {
		name     string
		internal int
		found    []Issue
		want     string
	}{
		{"only diagnostics", 100, diagnostics, two},
		{"only diagnostics, and few couplings", 3, diagnostics, two},
		{"only diagnostics, and no coupling", 0, diagnostics, two},
		{"a Medium issue, and no coupling", 0, slices.Concat(medium, diagnostics), two},
		{"a Medium issue", 100, slices.Concat(medium, diagnostics), two},
		{"no diagnostic", 100, nil, ""},
		{"no diagnostic, and no coupling", 0, medium, ""},
	} {
		got := NewReport(unbalanced(projectWith(test.internal)), test.found, History{}, false).Reason

		if got.VolatilityNote != test.want || !strings.Contains(got.Summary, test.want) {
			t.Errorf("with %s, the note is %q, want %q, and in the reason\n%s", test.name, got.VolatilityNote, test.want, got.Summary)
		}
	}
}

func TestTheReasonForAGradeWithIssuesReadsAsOneLine(t *testing.T) {
	diagnostics := slices.Concat(issuesOfKind(AccidentalVolatility, Medium), issuesOfKind(HiddenCoupling, High))
	for _, test := range []struct {
		found []Issue
		want  string
		note  string
	}{
		{
			found: issuesOfKind(GodPackage, Medium, Medium, Low),
			want:  "Driven by 2 medium issue(s), led by God Package (2).",
		},
		{
			found: slices.Concat(issuesOfKind(GlobalComplexity, Critical, High), issuesOfKind(CascadingChangeRisk, High, Medium, Low), issuesOfKind(PrimitiveObsession, Medium)),
			want: "Driven by 3 high/critical issue(s), led by Global Complexity (2), Cascading Change Risk (1); " +
				"distance is the largest contributor. Volatility/churn contributes through 2 issue(s).",
			note: "Volatility/churn contributes through 2 issue(s).",
		},
		{
			found: slices.Concat(issuesOfKind(CascadingChangeRisk, High), diagnostics),
			want: "Driven by 1 high/critical issue(s), led by Cascading Change Risk (1); volatility is the largest contributor. " +
				"Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded.",
			note: "Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded.",
		},
		{
			found: slices.Concat(issuesOfKind(GodPackage, Medium), diagnostics),
			want: "Driven by 1 medium issue(s), led by God Package (1). " +
				"2 diagnostic(s) reported but not graded.",
			note: "2 diagnostic(s) reported but not graded.",
		},
	} {
		got := NewReport(unbalanced(projectWith(100)), test.found, History{}, true).Reason
		if got.Summary != test.want {
			t.Errorf("the reason is\n%q, want\n%q", got.Summary, test.want)
		}
		if got.VolatilityNote != test.note {
			t.Errorf("the note about volatility is\n%q, want\n%q", got.VolatilityNote, test.note)
		}
	}
}

func TestTheReasonIsAboutTheWorstIssuesAlone(t *testing.T) {
	severe := issuesOfKind(CascadingChangeRisk, High)
	for _, test := range []struct {
		name  string
		found []Issue
		want  Reason
	}{
		{"one High issue among many Medium ones, as in Helm", slices.Concat(
			severe, issuesOfKind(HiddenCoupling, High, Medium), issuesOfKind(GlobalComplexity, Medium), issuesOfKind(GodPackage, Medium),
		), Reason{
			Summary: "Driven by 1 high/critical issue(s), led by Cascading Change Risk (1); volatility is the largest " +
				"contributor. Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded.",
			Leading:        []Contribution{{CascadingChangeRisk, 1, High}},
			Dimension:      VolatilityDimension,
			VolatilityNote: "Volatility/churn contributes through 1 issue(s), plus 2 diagnostic(s) reported but not graded.",
		}},
		{"Medium issues of the same kind and of a heavier dimension", slices.Concat(
			severe, issuesOfKind(HighAfferentCoupling, Critical, Medium, Medium), issuesOfKind(PrimitiveObsession, Medium, Medium, Medium, Medium),
		), Reason{
			Summary: "Driven by 2 high/critical issue(s), led by High Afferent Coupling (1), Cascading Change Risk (1). " +
				"Volatility/churn contributes through 1 issue(s).",
			Leading:        []Contribution{{HighAfferentCoupling, 1, Critical}, {CascadingChangeRisk, 1, High}},
			VolatilityNote: "Volatility/churn contributes through 1 issue(s).",
		}},
	} {
		if got := NewReport(unbalanced(projectWith(100)), test.found, History{}, false).Reason; !reflect.DeepEqual(got, test.want) {
			t.Errorf("with %s, the reason is\n%+v, want\n%+v", test.name, got, test.want)
		}
	}
}

func TestAskingForAllTheIssuesChangesNeitherTheGradeNorTheReason(t *testing.T) {
	low := issuesOfKind(PrimitiveObsession, Low, Low)
	for name, found := range map[string][]Issue{
		"high issues":         issuesOfKind(GlobalComplexity, High),
		"medium issues":       issuesOfKind(GodPackage, Medium),
		"volatility":          issuesOfKind(CascadingChangeRisk, Medium, Low, Low),
		"issues, diagnostics": slices.Concat(issuesOfKind(GodPackage, Medium), issuesOfKind(AccidentalVolatility, Medium)),
	} {
		for _, internal := range []int{0, 5, 100} {
			project, found := projectWith(internal), slices.Concat(low, found)

			byDefault, all := NewReport(project, found, History{}, false), NewReport(project, found, History{}, true)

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

			byDefault, all := NewReport(project, found, History{}, false), NewReport(project, found, History{}, true)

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

// atWorstCase gives these issues with the first of them at their worst case.
func atWorstCase(count int, issues []Issue) []Issue {
	marked := slices.Clone(issues)
	for i := range count {
		marked[i].atWorstCase = true
	}
	return marked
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

// unbalanced gives the project one coupling that lowers its score, when it has any.
func unbalanced(project *coupling.Project) *coupling.Project {
	couplings := project.Couplings()
	at := slices.IndexFunc(couplings, func(c coupling.Coupling) bool { return c.Internal() && c.Volatility.Known() })
	if at < 0 {
		at = slices.IndexFunc(couplings, coupling.Coupling.Internal)
	}
	if at < 0 {
		return project
	}
	c := couplings[at]
	project.AddReference(c.Source, c.Target, coupling.Reference{Kind: coupling.Linkname})
	if c.Volatility.Known() {
		project.Describe(c.Target, coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: coupling.MediumVolatility}})
	}
	return project
}

// The number of the packages that one depends on is about none of the dimensions, which are of a coupling.
func TestTheReasonNamesNoContributorWhereEveryCouplingIsBalanced(t *testing.T) {
	const driven = "Driven by 1 high/critical issue(s), led by High Efferent Coupling (1)"
	found := slices.Concat(issuesOfKind(HighEfferentCoupling, High), issuesOfKind(AccidentalVolatility, Medium))
	for name, test := range map[string]struct {
		project   *coupling.Project
		dimension Dimension
		want      string
	}{
		"every coupling balanced":              {projectWith(12), "", driven + "; every coupling is balanced, and none lowers the score."},
		"every one, and an unknown volatility": {projectKnownBut(1, 12), "", driven + "; every coupling is balanced, and none lowers the score."},
		"one that is not":                      {unbalanced(projectWith(12)), "", driven + "."},
		"no coupling":                          {projectWith(0), "", driven + "."},
	} {
		got := NewReport(test.project, found, History{}, false).Reason

		if want := test.want + " 1 diagnostic(s) reported but not graded."; got.Dimension != test.dimension || !strings.HasPrefix(got.Summary, want) {
			t.Errorf("with %s, the reason has the dimension %q and is\n%q, want %q and\n%q", name, got.Dimension, got.Summary, test.dimension, want)
		}
	}
}
