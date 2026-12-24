package balance

import "github.com/br-arruda/golang-coupling/internal/coupling"

// RestsOnHistory says whether only the commits of the window show the issue: it may leave with them, with no change of
// the code. An issue that does not is there until the code, or what the project declares of it, is changed.
func (i Issue) RestsOnHistory() bool {
	return i.Kind == HiddenCoupling || i.Kind == AccidentalVolatility || i.volatileByHistory
}

// AtWorstCase says whether a volatility that is not known keeps the severity of the issue: once it is known, the issue may
// be milder with no change of the code.
func (i Issue) AtWorstCase() bool { return i.atWorstCase }

// isVolatileByHistory says of a coupling of High volatility whether the project itself declares volatile none of the
// packages that the volatility follows.
func isVolatileByHistory(project *coupling.Project, c coupling.Coupling) bool {
	if _, bySource := volatileBySource(project, c); bySource && isDeclaredVolatile(volatilityOf(project, c.Source)) {
		return false
	}
	return !isDeclaredVolatile(volatilityOf(project, c.Target))
}

func isDeclaredVolatile(evidence coupling.VolatilityEvidence) bool {
	return evidence.Volatility() == coupling.HighVolatility && evidence.Basis() != coupling.HistoryBasis
}
