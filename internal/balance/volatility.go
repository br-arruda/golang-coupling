package balance

import (
	"fmt"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// How every finding words a volatility that is not known, one that leaves the severity as it is and one that lowers it.
const (
	notTakenAsStable = "not known, and what is not known is not taken as stable"
	notLowered       = "so the severity is not lowered"
	mediumAtMost     = "so the severity is Medium at most"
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

// whyNotRead says why every commit of a package is the evidence, and not only those that changed what it exports: a tool
// wrote most of its files, or their earlier versions could not be read. It is empty for any other package.
func whyNotRead(exports coupling.ExportEvidence, pkg string) string {
	switch {
	case exports.Generated > 0:
		return fmt.Sprintf("because most files of %s are generated (%d of %d), "+
			"and what its commits changed of what it exports was not read", pkg, exports.Generated, exports.Files)
	case exports.Unreadable:
		return fmt.Sprintf("because the earlier versions of the files of %s could not be read, "+
			"and neither could what its commits changed of what it exports", pkg)
	default:
		return ""
	}
}

// commitsOf gives the number of commits of a package.
func commitsOf(evidence coupling.VolatilityEvidence) string {
	return countOf(evidence.Commits, evidence.HistoryCut)
}

// countOf words a number of commits, or of days with one, a lower bound when the history is cut.
func countOf(commits int, historyCut bool) string {
	if historyCut {
		return fmt.Sprintf("at least %d", commits)
	}
	return strconv.Itoa(commits)
}
