package output

import (
	"errors"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

func TestTheGateShowsTheGradeTheNumbersAndWhatBlocks(t *testing.T) {
	report := balance.Report{Grade: balance.GradeD, Score: 0.816, Issues: slices.Concat(
		issuesOf(balance.Critical, 1), issuesOf(balance.High, 2), issuesOf(balance.Medium, 3), issuesOf(balance.Low, 4))}
	for _, test := range []struct {
		verdict balance.Verdict
		want    string
	}{
		{balance.Verdict{}, `Coupling Quality Gate
═══════════════════════════════════════════════════════════
Grade: D (82%)  ✅ PASSED

Metrics:
  Critical issues: 1
  High issues: 2
  Medium issues: 3
`},
		{balance.Verdict{Blocking: []string{"This is wrong", "That too"}, Cap: "Capped by that."}, `Coupling Quality Gate
═══════════════════════════════════════════════════════════
Grade: D (82%)  ❌ FAILED
Capped by that.

Metrics:
  Critical issues: 1
  High issues: 2
  Medium issues: 3

Blocking Issues:
  - This is wrong
  - That too
`},
	} {
		if got := written(t, Gate{Report: report, Verdict: test.verdict}); got != test.want {
			t.Errorf("the gate is\n%s\nwant\n%s", got, test.want)
		}
	}
}

func TestAFailureToWriteTheGateIsReturned(t *testing.T) {
	broken := errors.New("no space left")

	if err := (Gate{}).Write(brokenWriter{broken}); !errors.Is(err, broken) {
		t.Errorf("the error is %v, want %v", err, broken)
	}
}
