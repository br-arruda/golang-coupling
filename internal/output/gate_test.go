package output

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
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
Grade: D  ✅ PASSED

Metrics:
  Balance Score (mean of the couplings): 0.82/1.00
  Critical issues: 1
  High issues: 2
  Medium issues: 3

Not Analyzed (blind spots):
ℹ 0 structural blind spots not analyzed — see --blind-spots.
`},
		{balance.Verdict{Blocking: []balance.Blocker{{Reason: "This is wrong"}, {Reason: "That too"}}, Cap: "Capped by that."}, `Coupling Quality Gate
═══════════════════════════════════════════════════════════
Grade: D  ❌ FAILED
Capped by that.

Metrics:
  Balance Score (mean of the couplings): 0.82/1.00
  Critical issues: 1
  High issues: 2
  Medium issues: 3

Blocking Issues:
  - This is wrong
  - That too

Not Analyzed (blind spots):
ℹ 0 structural blind spots not analyzed — see --blind-spots.
`},
	} {
		if got := written(t, gateOf(report, test.verdict)); got != test.want {
			t.Errorf("the gate is\n%s\nwant\n%s", got, test.want)
		}
	}
}

func TestTheGateSaysThatTheGradeIsAtItsWorstCaseWhetherTheProjectPassesOrNot(t *testing.T) {
	report := balance.Report{Grade: balance.GradeB, Reason: balance.Reason{WorstCaseNote: "2 of 2 at worst case."}}
	for _, test := range []struct {
		verdict balance.Verdict
		want    string
	}{
		{balance.Verdict{}, "Grade: B  ✅ PASSED\n2 of 2 at worst case.\n\nMetrics:\n"},
		{balance.Verdict{Blocking: []balance.Blocker{{Reason: "This is wrong"}}, Cap: "Capped by that."},
			"Grade: B  ❌ FAILED\n2 of 2 at worst case.\nCapped by that.\n\nMetrics:\n"},
	} {
		expect(t, gateOf(report, test.verdict), test.want)
	}
}

func TestTheIssuesThatBlockAreListedUnderTheirReasonTenAtMost(t *testing.T) {
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	tie := balance.Issue{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store}
	size := balance.Issue{Kind: balance.HighEfferentCoupling, Severity: balance.Medium, Source: store, Target: "31 dependencies"}
	const ofTie = "    - [High] Cascading Change Risk: ./internal/order → ./internal/store\n"
	const ofSize = "    - [Medium] High Efferent Coupling: ./internal/store → 31 dependencies\n"
	for _, test := range []struct {
		issues []balance.Issue
		want   string
	}{
		{[]balance.Issue{tie, size}, ofTie + ofSize},
		{slices.Repeat([]balance.Issue{tie}, 10), strings.Repeat(ofTie, 10)},
		{append(slices.Repeat([]balance.Issue{tie}, 10), size), strings.Repeat(ofTie, 10) + "    - and 1 more\n"},
	} {
		verdict := balance.Verdict{Blocking: []balance.Blocker{{Reason: "First"}, {Reason: "These", Issues: test.issues}}}

		expect(t, gateOf(balance.Report{}, verdict), "\nBlocking Issues:\n  - First\n  - These\n"+test.want+"\nNot Analyzed")
	}
}

func TestWhatWasNotLookedAtClosesTheGateAsItDoesTheSummary(t *testing.T) {
	summary := Summary{Project: shop(), Manifest: manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams are not known."}},
		Notes:      []manifest.Note{{Name: "lost", Text: "The history was not read."}},
	}}
	const notes = "\nNot Analyzed (blind spots):\nRun-specific notes:\n  - The history was not read.\n"
	for inFull, want := range map[bool]string{
		false: notes + "ℹ 1 structural blind spots not analyzed — see --blind-spots.\n",
		true:  notes + "Structural blind spots:\n  - teams: Teams are not known.\n",
	} {
		summary.BlindSpots = inFull
		for _, verdict := range []balance.Verdict{{}, {Blocking: []balance.Blocker{{Reason: "This is wrong"}}}} {
			got := written(t, Gate{Summary: summary, Verdict: verdict})

			if !strings.HasSuffix(got, "\n"+want) || !strings.HasSuffix(written(t, summary), "\n"+want) {
				t.Errorf("the gate is\n%s\nwant it, and the summary, to end with\n%s", got, want)
			}
		}
	}
}

// gateOf is the gate of a project that lost nothing.
func gateOf(report balance.Report, verdict balance.Verdict) Gate {
	return Gate{Summary: Summary{Project: shop(), Report: report}, Verdict: verdict}
}

func TestTheGateSaysHowManyOfTheIssuesCountedAreDiagnostics(t *testing.T) {
	diagnostics := []balance.Issue{
		{Kind: balance.HiddenCoupling, Severity: balance.Medium},
		{Kind: balance.AccidentalVolatility, Severity: balance.Medium},
		{Kind: balance.HiddenCoupling, Severity: balance.Medium},
	}
	unseen := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.Low}
	for count, want := range map[int]string{
		0: "\n  Medium issues: 1\n",
		1: "\n  Medium issues: 2\n  Of these, 1 is a diagnostic, and no gate fails on it.\n",
		3: "\n  Medium issues: 4\n  Of these, 3 are diagnostics, and no gate fails on them.\n",
	} {
		issues := append(issuesOf(balance.Medium, 1), diagnostics[:count]...)
		expect(t, gateOf(balance.Report{Issues: append(issues, unseen)}, balance.Verdict{}), want)
		if got := written(t, gateOf(balance.Report{Issues: issues}, balance.Verdict{})); count == 0 && strings.Contains(got, "diagnostic") {
			t.Errorf("with no diagnostic the gate is\n%s", got)
		}
	}
}

func TestAFailureToWriteTheGateIsReturned(t *testing.T) {
	broken := errors.New("no space left")

	if err := gateOf(balance.Report{}, balance.Verdict{}).Write(brokenWriter{broken}); !errors.Is(err, broken) {
		t.Errorf("the error is %v, want %v", err, broken)
	}
}
