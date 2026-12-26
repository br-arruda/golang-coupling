package output

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// names has, by import path, what a person reads for each package of a project.
type names map[string]string

func namesOf(project *coupling.Project) names { return project.DisplayNames() }

// nameOf is what a text for a person has for a package of a project.
func nameOf(project *coupling.Project, pkg coupling.Package) string {
	return legible.Name(project.DisplayName(pkg))
}

// directoryName is what a text for a person has for a directory, given by its path from the analyzed one.
func directoryName(inside string) string { return legible.Name(coupling.DirectoryName(inside)) }

// placeOf is a line of a file, as a text for a person has it.
func placeOf(file string, line int) string { return fmt.Sprintf("%s:%d", legible.Name(file), line) }

// of names the source or the target of an issue. What is no package of the project, as a count, stays as it is.
func (n names) of(sourceOrTarget string) string { return cmp.Or(n[sourceOrTarget], sourceOrTarget) }

// tie names the source and the target of an issue, once when they are the same, for a person.
func (n names) tie(issue balance.Issue) string { return n.tieIn(issue, asItIs) }

// tieIn does the same with each name written so, by the source or the target that it is of.
func (n names) tieIn(issue balance.Issue, write func(sourceOrTarget, name string) string) string {
	source := write(issue.Source, legible.Name(n.of(issue.Source)))
	if issue.Target == issue.Source {
		return source
	}
	return source + " → " + write(issue.Target, legible.Name(n.of(issue.Target)))
}

func asItIs(_, name string) string { return name }

// line tells an issue in a line of a list of a plain text.
func (n names) line(issue balance.Issue) string { return n.told(balance.Change{Issue: issue}, "") }

// change tells an issue as line does, whether it is a diagnostic, and each thing of it that is not as it was, unless it is
// new.
func (n names) change(issue balance.Change) string {
	if issue.Kind.Diagnostic() {
		return n.told(issue, " (diagnostic)")
	}
	return n.told(issue, "")
}

// told tells an issue with this mark after its kind. A score that follows from a count is not told, as the count is.
func (n names) told(issue balance.Change, mark string) string {
	severity, kind, tie := fmt.Sprintf("[%s]", issue.Severity), string(issue.Kind)+mark, n.tie(issue.Issue)
	was, isNew := issue.Was, issue.Was == balance.Issue{}
	if !isNew && was.Severity != issue.Severity {
		severity += fmt.Sprintf(" (was %s)", was.Severity)
	}
	if !isNew && was.Kind != issue.Kind {
		kind += fmt.Sprintf(" (was %s)", was.Kind)
	}
	switch count := issue.Count(); {
	case isNew:
	case count != was.Count():
		tie = strings.Replace(tie, count, fmt.Sprintf("%s (was %s)", count, withoutUnit(was.Count())), 1)
	case count == "" && issue.ScoreMoved():
		now, before := apart(issue.Score, was.Score)
		tie += fmt.Sprintf(", score %s (was %s)", now, before)
	}
	return fmt.Sprintf("- %s %s: %s", severity, kind, tie)
}

// withoutUnit is the number of a count such as "145 dependencies", or the whole text of one with two units.
func withoutUnit(count string) string {
	if strings.Contains(count, ",") {
		return count
	}
	return count[:strings.LastIndex(count, " ")]
}
