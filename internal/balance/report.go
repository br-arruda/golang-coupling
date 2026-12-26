// Package balance is what the analysis concludes of a project from the model: its issues, its score, and its grade with
// the reason for it.
package balance

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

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
	// PackagesOfAnother is the number of those that a module lacks and another one with its path has, where nothing tells of which of the two
	// an import is.
	PackagesOfAnother int
	// NotReadWhole is the code of the project that could not be read whole: with any of it the grade is no A and no gate passes.
	NotReadWhole []NotReadWhole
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
	// fewer is how many of the InternalCouplings the reading that gives the grade does not have.
	fewer int
	// places has, by import path, where each package of the project is, by which its issues are first looked for in another
	// report.
	places map[string]string
	// undecided are the couplings of which nothing tells the module of the target, by the import paths of their ends.
	undecided map[Ends]bool
}

// NotReadWhole is code of the project of which some was not read, as that of a file that does not parse, so that an issue may be there.
type NotReadWhole struct {
	// Lacks says how much of it there is, for the reason of the grade: "1 file(s) could not be read or parsed".
	Lacks string
	// Reason is why no gate passes, a sentence with no full stop.
	Reason string
}

// NewReport concludes on a project from its couplings and the issues found in it, in any order. The Low issues are left
// out unless all are asked for, which changes the list and its counts, and never the grade nor what drives it.
// The history is how much was read for the volatilities, and says only what would make known those that are not. With any
// code of the project that could not be read whole, the grade is no A and no gate passes.
func NewReport(project *coupling.Project, found []Issue, history History, all bool, notReadWhole ...NotReadWhole) Report {
	report := Report{
		Issues: list(found, true), Score: 1, places: project.DisplayNames(),
		NotCheckedOut: project.NotCheckedOut(), SubmodulesNotRead: project.SubmodulesNotRead(),
		NotReadWhole: notReadWhole,
	}
	report.PackagesNotRead, report.PackagesOfAnother = project.PackagesNotRead()
	report.IsSparseNotAsked, report.SparseNotAskedBelow = project.SparseNotAsked()
	report.countCouplings(project)
	report.gradeIssues(project)
	if !all {
		listed := list(report.Issues, false)
		report.LowLeftOut, report.Issues = len(report.Issues)-len(listed), listed
	}
	report.Reason = reasonFor(report, history)
	return report
}

// gradeIssues gives the grade by the issues as they count.
func (r *Report) gradeIssues(project *coupling.Project) {
	gradeIn := func(found tally) Grade {
		on := r.evidence()
		on.couplings = found.couplings
		return gradeOf(found.issues, on)
	}
	if len(project.Choices()) > 0 {
		r.undecided = map[Ends]bool{}
		for _, each := range project.Couplings() {
			if _, isUndecided := project.ChoiceOf(each.Source, each.Target); isUndecided {
				r.undecided[Ends{each.Source.ImportPath, each.Target.ImportPath}] = true
			}
		}
		var couplings int
		r.Issues, couplings = onceForGrade(project, r.Issues, gradeIn)
		r.fewer = r.InternalCouplings - couplings
	}
	r.Grade = gradeOf(severitiesOf(graded(asCounted(r.Issues))), r.evidence())
}

// countCouplings counts the internal ones and gives their score. Those of one import, of which nothing tells the package, are one: the
// worst that it may be.
func (r *Report) countCouplings(project *coupling.Project) {
	counted, total := project.CountedCouplings(), 0.0
	for _, each := range counted {
		total += each[0].Score()
		if slices.ContainsFunc(each, func(c coupling.Coupling) bool { return !c.Volatility.Known() }) {
			r.UnknownVolatility++
		}
	}
	if r.InternalCouplings = len(counted); len(counted) > 0 {
		r.Score = total / float64(len(counted))
	}
}

func (r Report) evidence() evidence {
	return evidence{r.fewer, r.InternalCouplings - r.fewer, r.UnknownVolatility, r.NotCheckedOut, r.SubmodulesNotRead, r.PackagesNotRead, r.PackagesOfAnother, r.IsSparseNotAsked, r.SparseNotAskedBelow, r.NotReadWhole}
}

// Count is the number of listed issues that count with this severity, with the diagnostics. Those of one import that may be of more than one
// package count once.
func (r Report) Count(severity Severity) int { return count(asCounted(r.Issues), severity) }

// severities is how many issues there are of each severity.
type severities [Critical + 1]int

func severitiesOf(issues []Issue) severities {
	var found severities
	for _, each := range issues {
		found[each.Severity]++
	}
	return found
}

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
