package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Report is the long text, in Markdown: what the summary says of a project, and each of its issues with why it matters
// and what to do about it.
type Report struct {
	Summary
	// Files is the number of Go files that were read.
	Files int
	// CoChanges are the files of two packages of the project that changed together.
	CoChanges []balance.CoChange
	// All asks for everything that the history shows, in place of the first of it.
	All bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (r Report) Write(w io.Writer) error {
	return writeText(w, joined("\n",
		fmt.Sprintf("# Coupling Analysis Report\n\n**Project**: %s\n", asCode(legible.Name(r.Name))),
		r.grade(), r.numbers(), r.advice(), r.actions(), r.triage(), r.categories(),
		r.distribution(), r.packages(), r.history(), guidelines, r.notAnalyzed(markdown),
	))
}

// markdown is how the report shows what was not looked at.
var markdown = style{
	title: "## Not Analyzed (blind spots)\n", between: "\n", mark: "**", text: inMarkdown,
	list: func(title string, lines ...string) string {
		if len(lines) == 0 {
			return ""
		}
		return title + "\n\n" + strings.Join(lines, "\n") + "\n"
	},
}

// inMarkdown keeps what a text has of names and of patterns, as "internal/**", from being read as marks of Markdown.
var inMarkdown = strings.NewReplacer(`\`, `\\`, "*", `\*`, "<", `\<`).Replace

// inProse does the same for a text that has no code, in which a backquote is of a name.
func inProse(text string) string { return strings.ReplaceAll(inMarkdown(text), "`", "\\`") }

// asCode writes a name as code, between more backquotes than it has together. A space at each end is taken away by who reads it,
// and one is put there when a backquote of the name would touch the others, or when the name has both itself.
func asCode(name string) string {
	fence := "`"
	for strings.Contains(name, fence) {
		fence += "`"
	}
	if strings.HasPrefix(name, "`") || strings.HasSuffix(name, "`") || isPadded(name) {
		name = " " + name + " "
	}
	return fence + name + fence
}

// isPadded says whether what is between two fences has the two spaces that are of none of its words.
func isPadded(code string) bool {
	return len(code) > 1 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.Trim(code, " ") != ""
}

var gradeMarks = map[balance.Grade]string{
	balance.GradeA: "🟢", balance.GradeB: "🟢", balance.GradeC: "🟡", balance.GradeD: "🟠", balance.GradeF: "🔴",
}

func (r Report) grade() string {
	return fmt.Sprintf("## Executive Summary\n\n**Health Grade**: %s %s"+gradeOf+"\n\n**Why this grade**: %s\n",
		gradeMarks[r.Report.Grade], r.Report.Grade, r.Report.Reason.Summary)
}

func (r Report) numbers() string {
	inside, outside := r.couplings()
	return fmt.Sprintf(`| Metric | Value |
|--------|-------|
| Files Analyzed | %d |
| Total Packages | %d |
| Couplings Between Packages of the Project | %d |
| Couplings to Packages Outside It | %d |
| %s | %s |
| Balanced | %s |
| Issues Surfaced | %s |
`, r.Files, len(r.Project.Packages()), len(inside), len(outside), scoreName, r.balanceScore(), balanced(inside), r.surfaced())
}

// balanced counts the couplings that score 1: those that are weak or near, and the others whose target is stable. What is
// not known scores as the worst that it may be, so a coupling of a volatility that is not known is counted only when no
// volatility would change that.
func balanced(couplings []coupling.Coupling) string {
	if len(couplings) == 0 {
		return "0"
	}
	count := countBy(couplings, isBalanced)[true]
	return fmt.Sprintf("%d (%s)", count, percentage(count, len(couplings)))
}

func isBalanced(c coupling.Coupling) bool { return c.Score() == 1 }

func (r Report) surfaced() string {
	if r.Report.LowLeftOut == 0 {
		return fmt.Sprint(len(r.Report.Issues))
	}
	return fmt.Sprintf("%d (%d Low not listed — see --all)", len(r.Report.Issues), r.Report.LowLeftOut)
}

// What a person has to do about the issues of each severity, from the worst.
var requests = []struct {
	is        balance.Severity
	one, many string
}{
	{balance.Critical, "**%d Critical** issue must be fixed immediately", "**%d Critical** issues must be fixed immediately"},
	{balance.High, "**%d High** priority issue should be addressed soon", "**%d High** priority issues should be addressed soon"},
	{balance.Medium, "%d Medium priority issue to review", "%d Medium priority issues to review"},
	{balance.Low, "%d Low priority suggestion", "%d Low priority suggestions"},
}

// advice says what to do, by the worst issue that counts for the grade.
func (r Report) advice() string {
	diagnostics := r.placesToLookInto()
	switch issues := r.Report.Issues; {
	case len(issues) == 0 || issues[0].Severity == balance.Low:
		return "**✅ Good Health**: No significant coupling issues detected.\n"
	case !r.asksForAction():
		return joined(" ", "**ℹ️ Review Suggested**:", numbered(len(issues), "%d issue to consider.", "%d issues to consider."), diagnostics) + "\n"
	}
	text := "**⚠️ Action Required**\n\n"
	for _, each := range requests {
		if count := r.Report.Count(each.is); count > 0 {
			text += "- " + severityMarks[each.is] + " " + numbered(count, each.one, each.many) + "\n"
		}
	}
	if diagnostics != "" {
		text += "- " + diagnostics + "\n"
	}
	return text
}

// numbered puts the count in the form that goes with it.
func numbered(count int, one, many string) string {
	if count == 1 {
		return fmt.Sprintf(one, count)
	}
	return fmt.Sprintf(many, count)
}
