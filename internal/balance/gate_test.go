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

func expectVerdict(t *testing.T, gate Gate, report Report, blocks []string) {
	t.Helper()
	got := gate.Judge(report)
	if got.Passed() != (len(blocks) == 0) || !slices.Equal(got.Blocking, blocks) {
		t.Errorf("the gate %+v of a report with the grade %v and %d issues passed: %v, blocked by %q; want it blocked by %q",
			gate, report.Grade, len(report.Issues), got.Passed(), got.Blocking, blocks)
	}
}
