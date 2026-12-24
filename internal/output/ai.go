package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// AI is the short text that a coding agent acts on: each issue with its problem and its fix. It closes as the summary does.
type AI struct {
	Summary
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (a AI) Write(w io.Writer) error {
	issues := slices.DeleteFunc(slices.Clone(a.Report.Issues), func(issue balance.Issue) bool { return !issue.Graded() })
	_, err := io.WriteString(w, joined("\n", a.heading(issues), a.toActOn(issues), a.notAnalyzed(plain)))
	return err
}

// heading has the numbers of the issues that count for the grade, which are those of the reason for it.
func (a AI) heading(issues []balance.Issue) string {
	var counts []string
	for _, severity := range []balance.Severity{balance.Critical, balance.High, balance.Medium} {
		count := balance.Report{Issues: issues}.Count(severity)
		if count > 0 || severity != balance.Critical {
			counts = append(counts, fmt.Sprintf("%d %s", count, severity))
		}
	}
	return fmt.Sprintf("Coupling Issues in %s:\n"+
		"────────────────────────────────────────────────────────────\n\n"+
		"Grade: %s | Balance Score: %s | Issues: %s\nWhy this grade: %s\n",
		a.Name, a.Report.Grade, scoreText(a.Report.Score), strings.Join(counts, ", "), a.Report.Reason.Summary)
}

// maxToActOn is how many issues are given to an agent, from the worst.
const maxToActOn = 10

func (a AI) toActOn(issues []balance.Issue) string {
	low := ""
	if a.Report.LowLeftOut > 0 {
		low = lowNotListed(a.Report.LowLeftOut) + ", without --ai\n"
	}
	if len(issues) == 0 {
		return "✅ No coupling issues detected.\n" + low
	}
	names, parts := namesOf(a.Project), []string{"Issues:\n"}
	for at, issue := range issues[:min(maxToActOn, len(issues))] {
		parts = append(parts, fmt.Sprintf("%d. %s %s\n   Type: %s\n   Problem: %s\n   Fix: %s\n",
			at+1, severityMarks[issue.Severity], names.tie(issue, ""), issue.Kind, issue.Description, issue.Action))
	}
	if more := len(issues) - maxToActOn; more > 0 {
		parts = append(parts, numbered(more, "... and %d more issue\n", "... and %d more issues\n"))
	}
	return joined("\n", append(parts, low)...)
}
