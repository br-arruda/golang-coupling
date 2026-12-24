// Package balance is what the analysis concludes of a project from the model: its issues, its score, and its grade with
// the reason for it.
package balance

import "github.com/br-arruda/golang-coupling/internal/coupling"

// Report is what the analysis concludes of a project. Every output takes its findings, its score and its grade from it.
type Report struct {
	// Issues are those of the project, from the worst.
	Issues []Issue
	// InternalCouplings is the number of couplings that the score and the grade are about.
	InternalCouplings int
	// Score is the mean of those of the internal couplings, from 0 to 1, the best and that of a project with none.
	Score float64
	// Grade follows the listed issues that are not diagnostics.
	Grade Grade
	// Reason explains the grade.
	Reason Reason
}

// NewReport concludes on a project from its couplings and the issues found in it, in any order. The Low issues are left
// out unless all are asked for.
func NewReport(project *coupling.Project, found []Issue, all bool) Report {
	report := Report{Issues: list(found, all), Score: 1}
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
	report.Grade = gradeOf(graded(report.Issues), report.InternalCouplings)
	report.Reason = reasonFor(report.Issues, report.InternalCouplings)
	return report
}

// Count is the number of listed issues of this severity, with the diagnostics.
func (r Report) Count(severity Severity) int { return count(r.Issues, severity) }

func count(issues []Issue, severity Severity) int {
	n := 0
	for _, issue := range issues {
		if issue.Severity == severity {
			n++
		}
	}
	return n
}
