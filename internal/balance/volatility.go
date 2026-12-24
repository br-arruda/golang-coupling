package balance

import (
	"fmt"
	"strconv"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// How every finding words a volatility that is not known, one that leaves the severity as it is and one that lowers it, and
// why a commit counts of which nobody knows what it changed.
const (
	notTakenAsStable = "not known, and what is not known is not taken as stable"
	notLowered       = "so the severity is not lowered"
	mediumAtMost     = "so the severity is Medium at most"
	notParsed        = "a version of a file could not be parsed"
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

// whyAllCount says why every commit of a package is the evidence, the wide ones too, and not only those that changed what
// others use of it: the earlier versions of its files could not be read. It is empty for any other package.
func whyAllCount(used coupling.UseEvidence, pkg string) string {
	wide := ""
	switch {
	case !used.Unreadable:
		return ""
	case used.Wide == 1:
		wide = "the wide one too, "
	case used.Wide > 1:
		wide = fmt.Sprintf("the %d wide ones too, ", used.Wide)
	}
	return wide + fmt.Sprintf("because the earlier versions of the files of %s could not be read, "+
		"and neither could what its commits changed of what others use", pkg)
}

// commitsOf gives the number of commits of a package.
func commitsOf(evidence coupling.VolatilityEvidence) string {
	return countOf(evidence.Commits, evidence.HistoryCut)
}

// commitsInWords is a number of commits with their noun, a lower bound when the history is cut.
func commitsInWords(commits int, historyCut bool) string {
	if commits == 1 {
		return countOf(commits, historyCut) + " commit"
	}
	return countOf(commits, historyCut) + " commits"
}

// countOf words a number of commits, or of days with one, a lower bound when the history is cut.
func countOf(commits int, historyCut bool) string {
	if historyCut {
		return fmt.Sprintf("at least %d", commits)
	}
	return strconv.Itoa(commits)
}
