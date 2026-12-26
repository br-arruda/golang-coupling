package balance

import "regexp"

// Key is what makes two issues the same one, in the list of an analysis and from one analysis to the next. It leaves out
// the severity, the texts and the counts: a package with one dependency more has the same issue as before.
type Key struct {
	Kind Kind
	// Source and Target are those of the issue without a count: "dependents" for "25 dependents".
	Source, Target string
}

// Key is the one of this issue. Two issues of a list never have the same.
func (i Issue) Key() Key { return Key{i.Kind, withoutCounts(i.Source), withoutCounts(i.Target)} }

// The texts with counts that an issue has in the place of an import path. No import path has a space.
var (
	coupled    = regexp.MustCompile(`^\d+ (dependents|dependencies)$`)
	size       = regexp.MustCompile(`^\d+ functions, \d+ types$`)
	parameters = regexp.MustCompile(`: \d+ of \d+ parameters$`)
)

func withoutCounts(text string) string {
	text = coupled.ReplaceAllString(text, "$1")
	text = size.ReplaceAllString(text, "functions, types")
	return parameters.ReplaceAllString(text, "")
}
