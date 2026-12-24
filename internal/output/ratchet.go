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
	_, err := io.WriteString(w, joined("\n",
		r.heading(), r.blocking(), r.notAnalyzed(plain, r.Baseline.notes(r.Manifest)),
	))
	return err
}

func (r Ratchet) heading() string {
	changed := r.Baseline.Comparison
	heading := r.Baseline.heading("Coupling Ratchet Gate") +
		fmt.Sprintf("New issues: %d (fail-on: %s or higher)\nWorsened issues: %d\n", len(changed.New), r.Verdict.FailOn, len(changed.Worsened))
	for _, note := range []string{diagnosticsNote(slices.Concat(balance.NewOnes(changed.New), changed.Worsened)), r.letThrough()} {
		if note != "" {
			heading += note + "\n"
		}
	}
	return heading + "Status: " + status(r.Verdict.Passed()) + "\n"
}

// letThrough says how many of the worsened issues do not fail the gate, and why, empty when there is none.
func (r Ratchet) letThrough() string {
	var why []string
	if r.Verdict.Already > 0 {
		why = append(why, fmt.Sprintf("%d already %s or higher at the baseline", r.Verdict.Already, r.Verdict.FailOn))
	}
	if r.Verdict.Below > 0 {
		why = append(why, fmt.Sprintf("%d below %s", r.Verdict.Below, r.Verdict.FailOn))
	}
	if len(why) == 0 {
		return ""
	}
	return "Worsened with no failure: " + strings.Join(why, ", ") + "."
}

func (r Ratchet) blocking() string {
	return section("Blocking New/Worsened Issues:", listOf(r.Verdict.Blocking, r.names().change)...)
}
