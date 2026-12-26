package balance

import (
	"slices"
	"testing"
)

func TestAGateThatAsksForNothingAsksForACAndNoCriticalIssue(t *testing.T) {
	for _, test := range []struct {
		report Report
		blocks []string
	}{
		{Report{Grade: GradeA}, nil},
		{Report{Grade: GradeC, Issues: issuesWith(map[Severity]int{High: 7, Medium: 9})}, nil},
		{Report{Grade: GradeD}, []string{"Grade D is below minimum C"}},
		{Report{Grade: GradeA, Issues: issuesWith(map[Severity]int{Critical: 1})}, []string{"1 critical issue (max: 0)"}},
		{Report{Grade: GradeF, Issues: issuesWith(map[Severity]int{Critical: 4})},
			[]string{"Grade F is below minimum C", "4 critical issues (max: 0)"}},
	} {
		expectVerdict(t, Gate{}, test.report, test.blocks)
	}
}

func TestEachFieldOfAGateChangesOnlyWhatItNames(t *testing.T) {
	bad := Report{Grade: GradeF, Issues: issuesWith(map[Severity]int{Critical: 4, High: 2, Medium: 1, Low: 5})}
	const grade, critical = "Grade F is below minimum C", "4 critical issues (max: 0)"
	for _, test := range []struct {
		gate   Gate
		blocks []string
	}{
		{Gate{}, []string{grade, critical}},
		{Gate{MinGrade: GradeF}, []string{critical}},
		{Gate{MinGrade: GradeD}, []string{"Grade F is below minimum D", critical}},
		{Gate{MaxCritical: atMost(4)}, []string{grade}},
		{Gate{MaxCritical: atMost(3)}, []string{grade, "4 critical issues (max: 3)"}},
		{Gate{MaxCritical: atMost(0)}, []string{grade, critical}},
		{Gate{FailOn: Critical}, []string{grade, critical, "4 issues at Critical severity or higher"}},
		{Gate{FailOn: High}, []string{grade, critical, "6 issues at High severity or higher"}},
		{Gate{FailOn: Medium}, []string{grade, critical, "7 issues at Medium severity or higher"}},
		{Gate{FailOn: Low}, []string{grade, critical, "12 issues at Low severity or higher"}},
		{Gate{GradeF, atMost(4), 0}, nil},
	} {
		expectVerdict(t, test.gate, bad, test.blocks)
	}
}

func TestNoGatePassesOnCodeThatCouldNotBeReadWhole(t *testing.T) {
	const lost, more = "1 file (a.go) could not be parsed", "1 package (./b) could not be checked"
	for _, gate := range []Gate{{}, {GradeF, atMost(9), 0}, {GradeF, atMost(9), Critical}} {
		expectVerdict(t, gate, Report{Grade: GradeB, NotReadWhole: []NotReadWhole{{Reason: lost}, {Reason: more}}}, []string{lost, more})
	}
	expectVerdict(t, Gate{}, Report{Grade: GradeD, NotReadWhole: []NotReadWhole{{Reason: lost}}}, []string{lost, "Grade D is below minimum C"})
}

func TestAGateFailsOnASeverityOnlyWhenAnIssueReachesIt(t *testing.T) {
	low := Report{Grade: GradeA, Issues: issuesWith(map[Severity]int{Low: 1})}
	expectVerdict(t, Gate{FailOn: Low}, low, []string{"1 issue at Low severity or higher"})
	expectVerdict(t, Gate{FailOn: Medium}, low, nil)
	expectVerdict(t, Gate{FailOn: Low}, Report{Grade: GradeA}, nil)
}

func TestAGateThatFailsOnASeverityGivesTheIssuesThatBlockInTheirOrder(t *testing.T) {
	issue := func(kind Kind, severity Severity, source string) Issue {
		return Issue{Kind: kind, Severity: severity, Source: source, Target: b}
	}
	report := Report{Grade: GradeD, Issues: []Issue{
		issue(GlobalComplexity, High, "second"), issue(HiddenCoupling, High, "none"), issue(GodPackage, High, "first"),
		issue(GodPackage, Medium, "third"), issue(GodPackage, Low, "fourth"),
	}}

	blocking := Gate{FailOn: Medium}.Judge(report).Blocking

	want := []Issue{report.Issues[0], report.Issues[2], report.Issues[3]}
	if len(blocking) != 2 || blocking[0].Issues != nil || !slices.Equal(blocking[1].Issues, want) {
		t.Errorf("the gate is blocked by %+v, want the grade with no issue, and then %+v", blocking, want)
	}
}

func TestADiagnosticBlocksNoGate(t *testing.T) {
	report := Report{Grade: GradeA, Issues: []Issue{
		{Kind: AccidentalVolatility, Severity: Critical, Source: a, Target: a},
		{Kind: HiddenCoupling, Severity: High, Source: a, Target: b},
	}}
	expectVerdict(t, Gate{FailOn: Low}, report, nil)

	report.Issues = append(report.Issues, Issue{Kind: GodPackage, Severity: Medium, Source: a, Target: a})
	expectVerdict(t, Gate{FailOn: Medium}, report, []string{"1 issue at Medium severity or higher"})
}

func atMost(n uint) *uint { return &n }

func expectVerdict(t *testing.T, gate Gate, report Report, blocks []string) {
	t.Helper()
	got := gate.Judge(report)
	reads := func(blocker Blocker, reason string) bool { return blocker.Reason == reason }
	if got.Passed() != (len(blocks) == 0) || !slices.EqualFunc(got.Blocking, blocks, reads) {
		t.Errorf("the gate %+v of a report with the grade %v and %d issues passed: %v, blocked by %+v; want it blocked by %q",
			gate, report.Grade, len(report.Issues), got.Passed(), got.Blocking, blocks)
	}
}

func TestTheVerdictSaysWhatCapsTheGradeWhetherTheProjectPassesOrNot(t *testing.T) {
	for _, test := range []struct {
		internal, unknown int
		found             map[Severity]int
		want              string
	}{
		{internal: 40, unknown: 3,
			want: "The volatility of 3 of 40 internal coupling(s) is not known: too little data to certify balance; grade capped at B."},
		{internal: 7, unknown: 2,
			want: "7 internal coupling(s): fewer than 10, and the volatility of 2 is not known, too little data to certify balance; grade capped at B."},
		{internal: 7, unknown: 0,
			want: "7 internal coupling(s): fewer than 10, too little data to certify balance; grade capped at B."},
		{internal: 40, unknown: 0},
		{internal: 40, unknown: 3, found: map[Severity]int{High: 1}}, // a C, which is not capped
	} {
		report := NewReport(projectKnownBut(test.unknown, test.internal), issuesWith(test.found), History{}, false)
		for _, gate := range []Gate{{}, {MinGrade: GradeA}} {
			if got := gate.Judge(report).Cap; got != test.want {
				t.Errorf("with %d of %d couplings of a volatility that is not known and the grade %v, the gate %+v says %q, want %q",
					test.unknown, test.internal, report.Grade, gate, got, test.want)
			}
		}
	}
}

func TestASeverityIsReadFromItsNameInEitherCaseOfLetters(t *testing.T) {
	for text, want := range map[string]Severity{"critical": Critical, "High": High, "MEDIUM": Medium, "low": Low} {
		if got, ok := ParseSeverity(text); got != want || !ok {
			t.Errorf("%q is read as %v (%t), want %v", text, got, ok, want)
		}
	}
	for _, text := range []string{"", "severe", "lo", "low "} {
		if got, ok := ParseSeverity(text); ok {
			t.Errorf("%q is read as the severity %v, and it is none", text, got)
		}
	}
}
