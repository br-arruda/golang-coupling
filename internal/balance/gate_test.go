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

// A person who names one thing to ask for asks for nothing else, as with the original: a number of Critical issues to allow
// would never allow one below a minimum grade of C.
func TestAGateAsksOnlyForWhatItNames(t *testing.T) {
	bad := Report{Grade: GradeF, Issues: issuesWith(map[Severity]int{Critical: 4, High: 2, Medium: 1}), LowLeftOut: 5}
	for _, test := range []struct {
		gate   Gate
		blocks []string
	}{
		{Gate{MinGrade: GradeF}, nil},
		{Gate{MinGrade: GradeD}, []string{"Grade F is below minimum D"}},
		{Gate{MaxCritical: atMost(4)}, nil},
		{Gate{MaxCritical: atMost(3)}, []string{"4 critical issues (max: 3)"}},
		{Gate{MaxCritical: atMost(0)}, []string{"4 critical issues (max: 0)"}},
		{Gate{FailOn: Critical}, []string{"4 issues at Critical severity or higher"}},
		{Gate{FailOn: High}, []string{"6 issues at High severity or higher"}},
		{Gate{FailOn: Medium}, []string{"7 issues at Medium severity or higher"}},
		{Gate{FailOn: Low}, []string{"12 issues at Low severity or higher"}},
		{Gate{GradeA, atMost(1), High},
			[]string{"Grade F is below minimum A", "4 critical issues (max: 1)", "6 issues at High severity or higher"}},
	} {
		expectVerdict(t, test.gate, bad, test.blocks)
	}
}

func TestAGateFailsOnASeverityOnlyWhenAnIssueReachesIt(t *testing.T) {
	low := issuesWith(map[Severity]int{Low: 1})
	expectVerdict(t, Gate{FailOn: Low}, Report{Issues: low}, []string{"1 issue at Low severity or higher"})
	expectVerdict(t, Gate{FailOn: Low}, Report{LowLeftOut: 1}, []string{"1 issue at Low severity or higher"})
	expectVerdict(t, Gate{FailOn: Medium}, Report{Issues: low, LowLeftOut: 1}, nil)
	expectVerdict(t, Gate{FailOn: Low}, Report{}, nil)
}

func atMost(n uint) *uint { return &n }

func expectVerdict(t *testing.T, gate Gate, report Report, blocks []string) {
	t.Helper()
	got := gate.Judge(report)
	if got.Passed() != (len(blocks) == 0) || !slices.Equal(got.Blocking, blocks) {
		t.Errorf("the gate %+v of a report with the grade %v and %d issues passed: %v, blocked by %q; want it blocked by %q",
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
		report := NewReport(projectKnownBut(test.unknown, test.internal), issuesWith(test.found), false)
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
