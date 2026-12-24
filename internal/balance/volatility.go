package balance

import (
	"fmt"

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
		return fmt.Sprintf("commits in the window of the history: %d", evidence.Commits)
	}
}
