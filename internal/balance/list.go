package balance

import (
	"cmp"
	"regexp"
	"slices"
)

// list puts the issues that were found in the order in which a person reads them, and leaves out the ones that are
// already there as a worse one and, unless all are asked for, the Low ones.
func list(found []Issue, all bool) []Issue {
	seen := map[identity]bool{}
	return slices.DeleteFunc(slices.SortedFunc(slices.Values(found), compareIssues), func(issue Issue) bool {
		repeated := seen[issue.identity()]
		seen[issue.identity()] = true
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

// identity is what makes two issues the same one.
type identity struct {
	kind           Kind
	source, target string
}

var (
	dependentCount  = regexp.MustCompile(`^\d+ dependents$`)
	dependencyCount = regexp.MustCompile(`^\d+ dependencies$`)
	size            = regexp.MustCompile(`^\d+ functions, \d+ types$`)
)

// identity leaves the counts out: a package with one dependency or one function more has the same issue as before.
func (i Issue) identity() identity {
	target := dependencyCount.ReplaceAllString(i.Target, "<count> dependencies")
	return identity{
		kind:   i.Kind,
		source: dependentCount.ReplaceAllString(i.Source, "<count> dependents"),
		target: size.ReplaceAllString(target, "<count> functions, <count> types"),
	}
}
