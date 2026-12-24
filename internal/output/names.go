package output

import (
	"cmp"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// names has, by import path, what a person reads for each package of a project.
type names map[string]string

func namesOf(project *coupling.Project) names {
	all := names{}
	for _, pkg := range project.Packages() {
		all[pkg.ImportPath] = project.DisplayName(pkg)
	}
	return all
}

// tie names the source and the target of an issue between these quotes, once when they are the same. What is no package of
// the project, as a count, stays as it is.
func (n names) tie(issue balance.Issue, quote string) string {
	source := quote + cmp.Or(n[issue.Source], issue.Source) + quote
	if issue.Target == issue.Source {
		return source
	}
	return source + " → " + quote + cmp.Or(n[issue.Target], issue.Target) + quote
}
