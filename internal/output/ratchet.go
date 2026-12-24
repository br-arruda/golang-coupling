package output

import (
	"fmt"
	"io"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// Ratchet is the short text that tells a pipeline whether a change made the coupling worse. It closes as the comparison does.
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
	if note := diagnosticsNote(slices.Concat(balance.NewOnes(changed.New), changed.Worsened)); note != "" {
		heading += note + "\n"
	}
	return heading + "Status: " + status(r.Verdict.Passed()) + "\n"
}

func (r Ratchet) blocking() string {
	return section("Blocking New/Worsened Issues:", listOf(r.Verdict.Blocking, r.names().change)...)
}
