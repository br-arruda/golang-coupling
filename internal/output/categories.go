package output

import (
	"cmp"
	"fmt"
	"maps"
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
		kind := string(issue.Kind)
		if issue.Count() == "" {
			kind = r.links.toIssue(issue, kind) // the line has no other words of the issue
		}
		line := fmt.Sprintf("- **%s** %s\n", kind, r.tieToIssue(names, issue))
		if issue.RestsOnHistory() {
			inHistory = append(inHistory, line)
		} else {
			inCode = append(inCode, line)
		}
	}
	return joined("\n",
		"## Issue Triage\n",
		fmt.Sprintf("### Structural — in the code until it is changed (%d)\n", len(inCode)), strings.Join(inCode, ""),
		fmt.Sprintf("### From the history — may leave with the commits of the window (%d)\n", len(inHistory)), strings.Join(inHistory, ""), r.closing(),
		"> "+whatIsLow+r.notListed()+"\n",
	)
}

// closing is the line below the issues that come from the history, where every diagnostic is.
func (r Report) closing() string {
	if note := r.placesToLookInto(); note != "" {
		return note + "\n"
	}
	return ""
}

// whatIsLow says of each kind that can be Low when it is and why.
const whatIsLow = "An issue is Low when it is expected by design (the many dependencies of an entrypoint), when what it is about " +
	"is stable, as it hardly changed in the window or the project declares it so (a large package, one with many dependencies, " +
	"what the others use of a package with many dependents, the target of a strong coupling, its source too when that writes a " +
	"variable of the target, or the variable alone when no commit changed it), or when it is a Primitive Obsession, always Low " +
	"because only a person can say whether its parameters hide a meaning."

func (r Report) notListed() string {
	if r.Report.LowLeftOut == 0 {
		return ""
	}
	return " " + numbered(r.Report.LowLeftOut, "%d Low issue is", "%d Low issues are") + " not listed here — see --all."
}

// ranked is a listed issue with its place among them, from 1.
type ranked struct {
	balance.Issue
	place int
}

// categories tells every listed issue under its kind, the kind with the worst issue first and, among those of one
// severity, the kinds that count for the grade before the diagnostics.
func (r Report) categories() string {
	if len(r.Report.Issues) == 0 {
		return ""
	}
	byKind := map[balance.Kind][]ranked{}
	for i, issue := range r.Report.Issues {
		byKind[issue.Kind] = append(byKind[issue.Kind], ranked{issue, i + 1})
	}
	kinds := slices.SortedFunc(maps.Keys(byKind), func(a, b balance.Kind) int {
		return cmp.Or(cmp.Compare(byKind[b][0].Severity, byKind[a][0].Severity), balance.DiagnosticsLast(a, b), cmp.Compare(a, b))
	})
	parts := []string{"## Issues by Category\n"}
	for _, kind := range kinds {
		parts = append(parts, r.category(kind, byKind[kind]))
	}
	return joined("\n", parts...)
}

// category tells once what holds for all its instances, and only names those that are told in full above.
func (r Report) category(kind balance.Kind, issues []ranked) string {
	names, action, instances := namesOf(r.Project), "", ""
	withAction := slices.ContainsFunc(issues, func(each ranked) bool { return each.Action != issues[0].Action })
	if !withAction {
		action = "**Action**: " + inMarkdown(issues[0].Action) + "\n"
	}
	for _, issue := range issues {
		start := fmt.Sprintf("- %s **%s** ", severityMarks[issue.Severity], issue.Severity)
		switch description := inProse(issue.Description); {
		case issue.place <= r.toldInFull():
			priority := r.links.toIssue(issue.Issue, fmt.Sprintf("priority %d", issue.place))
			instances += start + r.tie(names, issue.Issue) + " — told above as " + priority + "\n"
		case issue.Count() != "":
			instances += start + r.tieToIssue(names, issue.Issue) + "\n" + details(issue.Issue, description, withAction)
		default:
			instances += start + r.tie(names, issue.Issue) + "\n" + details(issue.Issue, r.described(issue.Issue), withAction)
		}
	}
	return joined("\n", fmt.Sprintf("### %s (%s)\n", kind, numbered(len(issues), "%d instance", "%d instances")),
		"> "+whyOf(kind)+"\n", action, instances)
}

func details(issue balance.Issue, description string, withAction bool) string {
	text := "  - **Issue**: " + description + "\n"
	if withAction {
		text += "  - **Action**: " + inMarkdown(issue.Action) + "\n"
	}
	return text
}
