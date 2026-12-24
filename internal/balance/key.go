package balance

import (
	"regexp"
	"strings"
)

// Key tells an issue from every other one of a project and stays the same from one analysis to the next: it leaves out the
// severity, the texts and the counts, which change with the code.
type Key struct {
	Kind Kind
	// Source and Target are those of the issue without a count: "dependents" for "25 dependents".
	Source, Target string
}

// Key is the one of this issue. Two issues of a list never have the same.
func (i Issue) Key() Key {
	same := i.identity()
	return Key{Kind: same.kind, Source: withoutCount(same.source), Target: withoutCount(same.target)}
}

// parameterCounts is what follows the name of a function in the target of a Primitive Obsession.
var parameterCounts = regexp.MustCompile(`: \d+ of \d+ parameters$`)

// withoutCount leaves out the counts of a function and what an identity has in the place of a count. No import path has
// such a mark.
func withoutCount(text string) string {
	return parameterCounts.ReplaceAllString(strings.ReplaceAll(text, "<count> ", ""), "")
}
