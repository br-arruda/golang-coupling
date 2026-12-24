package output

import (
	"fmt"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// maxActions is how many issues the report asks to act on.
const maxActions = 5

// toldInFull is how many of the issues, from the first, are told in full: those above Low, up to a number.
func (r Report) toldInFull() int {
	count := 0
	for count < min(maxActions, len(r.Report.Issues)) && r.Report.Issues[count].Severity > balance.Low {
		count++
	}
	return count
}

// actions tells the first issues above Low, each with all that a person needs to act on it.
func (r Report) actions() string {
	parts := []string{"## 🔧 Refactoring Priorities\n", "### " + r.urgency() + "\n"}
	names := namesOf(r.Project)
	for i, issue := range r.Report.Issues[:r.toldInFull()] {
		parts = append(parts, fmt.Sprintf("**%d. %s %s**\n\n"+
			"- **Issue**: %s - %s\n- **Why**: %s\n- **Action**: %s\n- **Balance Score**: %s\n",
			i+1, severityMarks[issue.Severity], names.tie(issue, "`"),
			issue.Kind, inMarkdown(issue.Description), issue.Kind.Why(), inMarkdown(issue.Action), scoreText(issue.Score)))
	}
	if r.toldInFull() == 0 {
		parts = append(parts, "No issue above Low is listed, so nothing here asks for action.\n")
	}
	return joined("\n", parts...)
}

// urgency is what the worst severity that is listed, which is that of the first issue, asks of a person.
func (r Report) urgency() string {
	if len(r.Report.Issues) > 0 && r.Report.Issues[0].Severity >= balance.High {
		return "Immediate Actions"
	}
	return "To Review"
}
