// Package balance is what the analysis concludes of a project from the model: its issues, its score, and its grade with
// the reason for it.
package balance

import "github.com/br-arruda/golang-coupling/internal/coupling"

// Report is what the analysis concludes of a project. Every output takes its findings, its score and its grade from it.
type Report struct {
	// Issues are those of the project, from the worst.
	Issues []Issue
	// LowLeftOut is the number of Low issues that the list leaves out, 0 when all were asked for.
	LowLeftOut int
	// InternalCouplings is the number of couplings that the score and the grade are about.
	InternalCouplings int
	// UnknownVolatility is the number of those whose volatility is not known.
	UnknownVolatility int
	// NotCheckedOut is the number of Go files that the repository has and a sparse checkout does not, so that nothing here is
	// about them.
	NotCheckedOut int
	// SubmodulesNotRead is the number of submodules with Go code of the project that were not read, as one that is not checked
	// out.
	SubmodulesNotRead int
	// PackagesNotRead is the number of the other packages of the project that what was read imports, and of which no file was found.
	PackagesNotRead int
	// IsSparseNotAsked says that the checkout of the analyzed directory is sparse and that git could not be asked which files it
	// leaves out, and SparseNotAskedBelow is the number of the repositories below it of which that is so.
	IsSparseNotAsked    bool
	SparseNotAskedBelow int
	// Score is the mean of those of the internal couplings, from 0 to 1, the best and that of a project with none.
	Score float64
	// Grade follows the issues that are neither diagnostics nor Low. It is an A only when every volatility is known
	// and no code of the project is known to be missing.
	Grade Grade
	// Reason explains the grade.
	Reason Reason
	// places has, by import path, where each package of the project is, by which its issues are first looked for in another
	// report.
	places map[string]string
}

// NewReport concludes on a project from its couplings and the issues found in it, in any order. The Low issues are left
// out unless all are asked for, which changes the list and its counts, and never the grade nor what drives it.
// The history is how much was read for the volatilities, and says only what would make known those that are not.
func NewReport(project *coupling.Project, found []Issue, history History, all bool) Report {
	report := Report{
		Issues: list(found, all), Score: 1, places: project.DisplayNames(),
		NotCheckedOut: project.NotCheckedOut(), SubmodulesNotRead: project.SubmodulesNotRead(),
		PackagesNotRead: project.PackagesNotRead(),
	}
	report.IsSparseNotAsked, report.SparseNotAskedBelow = project.SparseNotAsked()
	report.LowLeftOut = len(list(found, true)) - len(report.Issues)
	report.countCouplings(project)
	report.Grade = gradeOf(graded(report.Issues), report.evidence())
	report.Reason = reasonFor(report, history)
	return report
}

// countCouplings counts the internal ones and gives their score. Those of one import, of which nothing tells the package, are one: the
// worst that it may be.
func (r *Report) countCouplings(project *coupling.Project) {
	type ends struct {
		source coupling.Package
		target string
	}
	scores, unknown, order := map[ends]float64{}, map[ends]bool{}, []ends{}
	for _, c := range project.Couplings() {
		if !c.Internal() {
			continue
		}
		at := ends{c.Source, project.CountedAs(c.Source, c.Target)}
		score, isCounted := scores[at]
		if !isCounted {
			score, order = c.Score(), append(order, at)
		}
		scores[at], unknown[at] = min(score, c.Score()), unknown[at] || !c.Volatility.Known()
	}
	total := 0.0
	for _, each := range order {
		total += scores[each]
		if unknown[each] {
			r.UnknownVolatility++
		}
	}
	if r.InternalCouplings = len(order); len(order) > 0 {
		r.Score = total / float64(len(order))
	}
}

func (r Report) evidence() evidence {
	return evidence{r.InternalCouplings, r.UnknownVolatility, r.NotCheckedOut, r.SubmodulesNotRead, r.PackagesNotRead, r.IsSparseNotAsked, r.SparseNotAskedBelow}
}

// Count is the number of listed issues of this severity, with the diagnostics.
func (r Report) Count(severity Severity) int { return count(r.Issues, severity) }

func count(issues []Issue, severity Severity) int {
	return countIf(issues, func(issue Issue) bool { return issue.Severity == severity })
}

func countIf(issues []Issue, counts func(Issue) bool) int {
	n := 0
	for _, issue := range issues {
		if counts(issue) {
			n++
		}
	}
	return n
}
