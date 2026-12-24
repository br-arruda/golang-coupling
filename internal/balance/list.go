package balance

import (
	"cmp"
	"slices"
)

// list puts the issues that were found in the order in which a person reads them.
func list(found []Issue) []Issue {
	return slices.SortedFunc(slices.Values(found), compareIssues)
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
