package balance

import "fmt"

// Reason explains the grade of a project.
type Reason struct {
	// Summary is the whole explanation, in one line.
	Summary string
}

func reasonFor(listed []Issue, internalCouplings int) Reason {
	diagnostics := len(listed) - len(graded(listed))
	summary := withoutIssues(internalCouplings)
	if diagnostics > 0 {
		summary += fmt.Sprintf(" %d diagnostic(s) reported but not graded.", diagnostics)
	}
	return Reason{Summary: summary}
}

func withoutIssues(internalCouplings int) string {
	switch {
	case internalCouplings == 0:
		return "0 internal couplings: too little data to certify balance; grade capped at B."
	case internalCouplings < enoughCouplings:
		return fmt.Sprintf("%d internal coupling(s): fewer than %d, too little data to certify balance; grade capped at B.",
			internalCouplings, enoughCouplings)
	default:
		return fmt.Sprintf("No surfaced coupling issues across %d internal coupling(s); grade reflects low issue density.",
			internalCouplings)
	}
}
