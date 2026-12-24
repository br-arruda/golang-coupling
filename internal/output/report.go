package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Report is the long text, in Markdown: what the summary says of a project, and each of its issues with why it matters
// and what to do about it.
type Report struct {
	Summary
	// Files is the number of Go files that were read.
	Files int
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (r Report) Write(w io.Writer) error {
	_, err := io.WriteString(w, joined("\n",
		"# Coupling Analysis Report\n", r.grade(), r.numbers(), r.advice(),
	))
	return err
}

var gradeMarks = map[balance.Grade]string{
	balance.GradeA: "🟢", balance.GradeB: "🟢", balance.GradeC: "🟡", balance.GradeD: "🟠", balance.GradeF: "🔴",
}

func (r Report) grade() string {
	return fmt.Sprintf("## Executive Summary\n\n**Health Grade**: %s %s\n\n**Why this grade**: %s\n",
		gradeMarks[r.Report.Grade], r.Report.Grade, r.Report.Reason.Summary)
}

func (r Report) numbers() string {
	inside, _ := r.couplings()
	return fmt.Sprintf(`| Metric | Value |
|--------|-------|
| Files Analyzed | %d |
| Total Packages | %d |
| Couplings Between Packages | %d |
| Balance Score | %.2f/1.00 |
| Balanced | %s |
| Issues Surfaced | %s |
`, r.Files, len(r.Project.Packages()), len(inside), r.Report.Score, balanced(inside), r.surfaced())
}

// balanced counts the couplings whose score reads as balanced or acceptable. What is not known scores as the worst that it
// may be, so a coupling of a volatility that is not known is counted only when no volatility would change that.
func balanced(couplings []coupling.Coupling) string {
	if len(couplings) == 0 {
		return "0"
	}
	readings := countBy(couplings, func(c coupling.Coupling) coupling.Interpretation { return coupling.Interpret(c.Score()) })
	count := readings[coupling.ScoreBalanced] + readings[coupling.ScoreAcceptable]
	return fmt.Sprintf("%d (%s)", count, percentage(count, len(couplings)))
}

func (r Report) surfaced() string {
	if r.Report.LowLeftOut == 0 {
		return fmt.Sprint(len(r.Report.Issues))
	}
	return fmt.Sprintf("%d (%d Low not listed — see --all)", len(r.Report.Issues), r.Report.LowLeftOut)
}

// advice says what to do, by the worst severity that is listed.
func (r Report) advice() string {
	critical, high := r.Report.Count(balance.Critical), r.Report.Count(balance.High)
	medium, low := r.Report.Count(balance.Medium), r.Report.Count(balance.Low)
	switch {
	case critical+high > 0:
		return "**⚠️ Action Required**\n\n" + strings.Join([]string{
			numbered(critical, "- 🔴 **%d Critical** issue must be fixed immediately\n", "- 🔴 **%d Critical** issues must be fixed immediately\n"),
			numbered(high, "- 🟠 **%d High** priority issue should be addressed soon\n", "- 🟠 **%d High** priority issues should be addressed soon\n"),
			numbered(medium, "- 🟡 %d Medium priority issue to review\n", "- 🟡 %d Medium priority issues to review\n"),
			numbered(low, "- ⚪ %d Low priority suggestion\n", "- ⚪ %d Low priority suggestions\n"),
		}, "")
	case medium > 0:
		return "**ℹ️ Review Suggested**: " + numbered(medium+low, "%d issue to consider.\n", "%d issues to consider.\n")
	default:
		return "**✅ Good Health**: No significant coupling issues detected.\n"
	}
}

// numbered puts the count in the form that goes with it, and gives nothing for none.
func numbered(count int, one, many string) string {
	switch count {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf(one, count)
	default:
		return fmt.Sprintf(many, count)
	}
}
