package balance

import (
	"fmt"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// basisOf says what a volatility that is known rests on, in the same words in every finding.
func basisOf(evidence coupling.VolatilityEvidence) string {
	switch evidence.Basis() {
	case coupling.SubdomainBasis:
		return fmt.Sprintf("%s subdomain", evidence.Subdomain)
	case coupling.OverrideBasis:
		return "declared by the project"
	default:
		return fmt.Sprintf("commits in the window of the history: %s", commitsOf(evidence))
	}
}

// commitsOf gives the number of commits of a package, a lower bound when the history is cut.
func commitsOf(evidence coupling.VolatilityEvidence) string {
	if evidence.HistoryCut {
		return fmt.Sprintf("at least %d", evidence.Commits)
	}
	return strconv.Itoa(evidence.Commits)
}
