package balance

import (
	"cmp"
	"slices"
)

// list puts the issues that were found in the order in which a person reads them, and leaves the Low ones out unless
// all are asked for.
func list(found []Issue, all bool) []Issue {
	listed := slices.SortedFunc(slices.Values(found), compareIssues)
	return slices.DeleteFunc(listed, func(issue Issue) bool { return issue.Severity == Low && !all })
}

func compareIssues(a, b Issue) int {
	return cmp.Or(
		cmp.Compare(b.Severity, a.Severity),
		cmp.Compare(a.Score, b.Score),
		cmp.Compare(a.Kind, b.Kind),
		cmp.Compare(a.Source, b.Source),
		cmp.Compare(a.Target, b.Target),
	)
}
