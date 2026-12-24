package output

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// triage puts the issues that may settle by themselves apart from the others.
func (r Report) triage() string {
	if len(r.Report.Issues) == 0 {
		return ""
	}
	names, inside := namesOf(r.Project), r.byPackages()
	var structural, driven []string
	for _, issue := range r.Report.Issues {
		line := fmt.Sprintf("- **%s** %s\n", issue.Kind, names.tie(issue, "`"))
		if r.maySettle(issue, inside) {
			driven = append(driven, line)
		} else {
			structural = append(structural, line)
		}
	}
	return joined("\n",
		"## Issue Triage\n",
		fmt.Sprintf("### Structural — in the code until it is changed (%d)\n", len(structural)), strings.Join(structural, ""),
		fmt.Sprintf("### Volatility-driven — may settle (%d)\n", len(driven)), strings.Join(driven, ""),
		"> Expected-by-design patterns (entrypoint fan-out, stable central abstractions) are downgraded to Low."+r.notListed()+"\n",
	)
}

func (r Report) notListed() string {
	if r.Report.LowLeftOut == 0 {
		return ""
	}
	return " " + numbered(r.Report.LowLeftOut, "%d Low issue is", "%d Low issues are") + " not listed here — see --all."
}

// ends are the import paths of the two packages of a coupling.
type ends struct{ source, target string }

func (r Report) byPackages() map[ends]coupling.Coupling {
	inside, _ := r.couplings()
	all := map[ends]coupling.Coupling{}
	for _, each := range inside {
		all[ends{each.Source.ImportPath, each.Target.ImportPath}] = each
	}
	return all
}

// maySettle says whether an issue is there only because of recent changes: with fewer of them, it would go away with no
// change of the structure.
func (r Report) maySettle(issue balance.Issue, inside map[ends]coupling.Coupling) bool {
	switch issue.Kind {
	case balance.AccidentalVolatility:
		return true
	case balance.CascadingChangeRisk:
		return !r.isDeclaredVolatile(inside[ends{issue.Source, issue.Target}])
	default:
		return false
	}
}

// isDeclaredVolatile says whether the project itself declares volatile a package that the volatility of the coupling
// follows: the target and, when the source writes a variable of it, the source too (ADR-007).
func (r Report) isDeclaredVolatile(c coupling.Coupling) bool {
	followed := []coupling.Package{c.Target}
	if slices.ContainsFunc(c.References, func(each coupling.Reference) bool { return each.Kind == coupling.VariableWrite }) {
		followed = append(followed, c.Source)
	}
	return slices.ContainsFunc(followed, func(pkg coupling.Package) bool {
		traits, _ := r.Project.Traits(pkg)
		return traits.Volatility.Volatility() == coupling.HighVolatility && traits.Volatility.Basis() != coupling.HistoryBasis
	})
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
