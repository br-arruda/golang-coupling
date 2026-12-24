package output

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// triage puts the issues that only the commits of the window show, and that may leave with them, apart from the others.
func (r Report) triage() string {
	if len(r.Report.Issues) == 0 {
		return ""
	}
	names := namesOf(r.Project)
	var inCode, inHistory []string
	for _, issue := range r.Report.Issues {
		line := fmt.Sprintf("- **%s** %s\n", issue.Kind, names.tie(issue, "`"))
		if issue.RestsOnHistory() {
			inHistory = append(inHistory, line)
		} else {
			inCode = append(inCode, line)
		}
	}
	return joined("\n",
		"## Issue Triage\n",
		fmt.Sprintf("### Structural — in the code until it is changed (%d)\n", len(inCode)), strings.Join(inCode, ""),
		fmt.Sprintf("### From the history — may leave with the commits of the window (%d)\n", len(inHistory)), strings.Join(inHistory, ""),
		"> Expected-by-design patterns (entrypoint fan-out, stable central abstractions) are downgraded to Low."+r.notListed()+"\n",
	)
}

func (r Report) notListed() string {
	if r.Report.LowLeftOut == 0 {
		return ""
	}
	return " " + numbered(r.Report.LowLeftOut, "%d Low issue is", "%d Low issues are") + " not listed here — see --all."
}

// categories tells every listed issue under its kind, the kind with the worst issue first.
func (r Report) categories() string {
	if len(r.Report.Issues) == 0 {
		return ""
	}
	byKind := map[balance.Kind][]balance.Issue{}
	var kinds []balance.Kind
	for _, issue := range r.Report.Issues {
		if byKind[issue.Kind] == nil {
			kinds = append(kinds, issue.Kind)
		}
		byKind[issue.Kind] = append(byKind[issue.Kind], issue)
	}
	slices.SortFunc(kinds, func(a, b balance.Kind) int {
		return cmp.Or(cmp.Compare(byKind[b][0].Severity, byKind[a][0].Severity), cmp.Compare(a, b))
	})
	names, parts := namesOf(r.Project), []string{"## Issues by Category\n"}
	for _, kind := range kinds {
		parts = append(parts, category(kind, byKind[kind], names))
	}
	return joined("\n", parts...)
}

func category(kind balance.Kind, issues []balance.Issue, names names) string {
	var text strings.Builder
	fmt.Fprintf(&text, "### %s (%s)\n\n> %s\n\n", kind, numbered(len(issues), "%d instance", "%d instances"), kind.Why())
	for _, issue := range issues {
		fmt.Fprintf(&text, "- %s **%s** %s\n  - **Issue**: %s\n  - **Action**: %s\n", severityMarks[issue.Severity],
			issue.Severity, names.tie(issue, "`"), inMarkdown(issue.Description), inMarkdown(issue.Action))
	}
	return text.String()
}
