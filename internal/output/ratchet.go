package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// Ratchet is the short text that tells a pipeline whether a change brought an issue of a severity that there was not. It closes as the comparison does.
type Ratchet struct {
	Comparison
	Verdict balance.Ratchet
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (r Ratchet) Write(w io.Writer) error {
	return writeText(w, joined("\n", r.numbers(), r.notReadWhole(), r.blocking(), r.lessSevere(), r.ofTestSupport(), r.closing()))
}

func (r Ratchet) numbers() string {
	changed := r.Baseline.Comparison
	return r.heading("Coupling Ratchet Gate") +
		fmt.Sprintf("New issues: %d (fail-on: %s or higher)\nWorsened issues: %d\n", len(changed.New), r.Verdict.FailOn, len(changed.Worsened)) +
		linesOf(notCompared(len(changed.NotCompared)), ofTestSupport(len(changed.OfTestSupport)), diagnosticsNote(slices.Concat(balance.NewOnes(changed.New), changed.Worsened)), r.letThrough()) +
		"Status: " + status(r.Verdict.Passed()) + "\n"
}

// notCompared says how many issues the gate does not judge, empty when there is none.
func notCompared(issues int) string {
	if issues == 0 {
		return ""
	}
	return fmt.Sprintf("Not compared issues: %d, which do not fail the gate: see the notes of the baseline.", issues)
}

// ofTestSupport says how many issues left with the packages that are test support now, empty when there is none.
func ofTestSupport(issues int) string {
	if issues == 0 {
		return ""
	}
	return fmt.Sprintf("Issues of test support now: %d, which are not resolved and do not fail the gate: the grade no longer counts them.", issues)
}

// letThrough says how many of the issues do not fail the gate, and why, empty when there is none.
func (r Ratchet) letThrough() string {
	var why []string
	if r.Verdict.Already > 0 {
		why = append(why, fmt.Sprintf("%d already %s or higher at the baseline", r.Verdict.Already, r.Verdict.FailOn))
	}
	if r.Verdict.Below > 0 {
		why = append(why, fmt.Sprintf("%d below %s", r.Verdict.Below, r.Verdict.FailOn))
	}
	var lines []string
	if len(why) > 0 {
		lines = append(lines, "Worsened with no failure: "+strings.Join(why, ", ")+".")
	}
	if r.Verdict.OfOneImport > 0 {
		lines = append(lines, fmt.Sprintf("New or worsened with no failure: %d of an import that may be of more than one package, and that had an issue %s or higher at the baseline.",
			r.Verdict.OfOneImport, r.Verdict.FailOn))
	}
	return strings.Join(lines, "\n")
}

func (r Ratchet) notReadWhole() string {
	return section("Blocking Reasons:", listOf(r.Verdict.NotReadWhole, func(code balance.NotReadWhole) string { return "- " + code.Reason })...)
}

func (r Ratchet) blocking() string {
	return section("Blocking New/Worsened Issues:", listOf(r.Verdict.Blocking, namesOf(r.Project).change)...)
}
