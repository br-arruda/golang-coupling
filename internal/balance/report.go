// Package balance is what the analysis concludes of a project from the model: its issues, its score, and its grade with
// the reason for it.
package balance

import "github.com/br-arruda/golang-coupling/internal/coupling"

// Report is what the analysis concludes of a project. Every output takes its findings, its score and its grade from it.
type Report struct {
	// InternalCouplings is the number of couplings that the score and the grade are about.
	InternalCouplings int
	// Score is the mean of those of the internal couplings, from 0 to 1, the best and that of a project with none.
	Score float64
}

// NewReport concludes on a project.
func NewReport(project *coupling.Project) Report {
	report := Report{Score: 1}
	total := 0.0
	for _, c := range project.Couplings() {
		if c.Internal() {
			report.InternalCouplings++
			total += c.Score()
		}
	}
	if report.InternalCouplings > 0 {
		report.Score = total / float64(report.InternalCouplings)
	}
	return report
}
