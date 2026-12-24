package output

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// maxActions is how many issues the report asks to act on.
const maxActions = 5

// actions tells the first issues above Low, each with all that a person needs to act on it.
func (r Report) actions() string {
	const title = "## 🔧 Refactoring Priorities\n\n### Immediate Actions\n"
	above := slices.DeleteFunc(slices.Clone(r.Report.Issues), func(issue balance.Issue) bool { return issue.Severity == balance.Low })
	if len(above) == 0 {
		return title + "\nNo immediate refactoring actions required.\n"
	}
	names := namesOf(r.Project)
	parts := []string{title}
	for i, issue := range above[:min(maxActions, len(above))] {
		parts = append(parts, fmt.Sprintf("**%d. %s %s**\n\n"+
			"- **Issue**: %s - %s\n- **Why**: %s\n- **Action**: %s\n- **Balance Score**: %.2f\n",
			i+1, severityMarks[issue.Severity], names.tie(issue, "`"),
			issue.Kind, inMarkdown(issue.Description), issue.Kind.Why(), inMarkdown(issue.Action), issue.Score))
	}
	return joined("\n", parts...)
}

// inMarkdown keeps what a text has of names and of patterns, as "internal/**", from being read as marks of Markdown.
var inMarkdown = strings.NewReplacer("*", `\*`, "<", `\<`).Replace
