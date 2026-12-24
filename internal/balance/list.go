package balance

import (
	"cmp"
	"slices"
)

// list puts the issues that were found in the order in which a person reads them, and leaves out the ones that are
// already there as a worse one and, unless all are asked for, the Low ones.
func list(found []Issue, all bool) []Issue {
	seen := map[Key]bool{}
	return slices.DeleteFunc(slices.SortedFunc(slices.Values(found), compareIssues), func(issue Issue) bool {
		repeated := seen[issue.Key()]
		seen[issue.Key()] = true
		return repeated || issue.Severity == Low && !all
	})
}

// compareIssues leaves no tie between two issues that differ, so that the order in which they were found never shows.
func compareIssues(a, b Issue) int {
	return cmp.Or(
		cmp.Compare(b.Severity, a.Severity),
		cmp.Compare(a.Score, b.Score),
		cmp.Compare(b.TimesLimit, a.TimesLimit),
		cmp.Compare(a.Kind, b.Kind),
		cmp.Compare(a.Source, b.Source),
		cmp.Compare(a.Target, b.Target),
		cmp.Compare(a.Description, b.Description),
		cmp.Compare(a.Action, b.Action),
	)
}
