package output

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// attribution tells the issues of the comparison that have a changed package from the others.
func (r Review) attribution() balance.Attribution {
	changed := listOf(r.Changed, coupling.DirectoryName) // by which the packages are found, however they are shown
	return r.Issues.Baseline.Comparison.Attribute(balance.Sides{Before: r.Issues.Baseline.Project, After: r.Issues.Project}, changed)
}

// issues gives those that the comparison with the revision tells, and the command that makes a gate of them.
func (r Review) issues() string {
	title := "Issues Compared with " + r.since() + ":\n"
	if r.Issues == nil {
		return title + "  Not compared: the analyzed directory had no Go package to analyze at " + r.since() + ", so every issue of now would read as new.\n"
	}
	changed, found := r.Issues.Baseline.Comparison, r.attribution()
	lines := []string{
		fmt.Sprintf("New: %d, worsened: %d, resolved: %d, no worse than they were: %d", len(changed.New), len(changed.Worsened), len(changed.Resolved), changed.Unchanged),
		fmt.Sprintf("Grade: %s -> %s, "+scoreDelta+": %s", changed.Before, changed.After, deltaText(changed.ScoreDelta, 3)),
	}
	if notCompared := len(changed.NotCompared); notCompared > 0 {
		lines[0] += fmt.Sprintf(", not compared: %d", notCompared)
	}
	if ofSupport := len(changed.OfTestSupport); ofSupport > 0 {
		lines[0] += fmt.Sprintf(", of test support now: %d", ofSupport)
	}
	for _, limit := range []string{r.Issues.Report.Reason.WorstCaseNote, r.Issues.Report.Cap()} {
		if limit != "" {
			lines = append(lines, limit)
		}
	}
	if r.IssuesOfRevision {
		lines = slices.Insert(lines, 0, "They are those of "+r.since()+": nothing that the analysis reads changed since, in the files or in the commits, so one analysis told both.")
	}
	parts := []string{title, "  " + strings.Join(lines, "\n  ") + "\n"}
	now, then := namesOf(r.Issues.Project), namesOf(r.Issues.Baseline.Project)
	for _, isApart := range []bool{false, true} {
		where := ", with a package that changed:"
		if isApart {
			where = ", with no package that changed as its source or its target:"
		}
		parts = append(parts,
			listBelow("New"+where, r.attributed(found.New, isApart, now)...),
			listBelow("Worsened"+where, r.attributed(found.Worsened, isApart, now)...),
			listBelow("Resolved"+where, r.attributed(found.Resolved, isApart, then)...))
	}
	parts = append(parts, listBelow("Less severe, of packages that are in other directories now:", linesOfLessSevere(changed.LessSevere, now)...),
		listBelow("Not compared, as nobody knows what they were at "+r.since()+":", r.attributed(unattributed(changed.NotCompared), false, now)...),
		listBelow("Not resolved, as what they rest on is test support now and was not at "+r.since()+":", r.attributed(unattributed(changed.OfTestSupport), false, then)...))
	return joined("", append(parts, listBelow("A review fails no pipeline. For a gate on what is new or rose in severity:", r.shown(r.gateCommand())))...)
}

// unattributed are issues of which it is not said whether a package changed.
func unattributed(issues []balance.Issue) []balance.Attributed {
	return listOf(balance.NewOnes(issues), func(each balance.Change) balance.Attributed { return balance.Attributed{Change: each} })
}

func (r Review) gateCommand() *commandLine { return r.command(r.Revision, "--check", "--baseline") }

// attributed tells the issues of a list that are apart, or those that are not, with the names of their side.
func (r Review) attributed(issues []balance.Attributed, isApart bool, names names) []string {
	low, diagnostics := 0, 0
	var told []string
	for _, each := range issues {
		if each.IsApart() != isApart {
			continue
		}
		if each.Severity == balance.Low && !r.All {
			low++
			continue
		}
		if each.Kind.Diagnostic() {
			diagnostics++
		}
		line := names.change(each.Change)
		if isApart {
			line += "\n      " + r.whyApart(each.Causes)
		}
		told = append(told, line)
	}
	lines := r.firstLines(told)
	if note := amongThese(diagnostics); note != "" {
		lines = append(lines, note)
	}
	if low > 0 {
		lines = append(lines, lowNotListed(low))
	}
	return lines
}

// causeWords say what is not the same of an issue whose packages did not change, before the name of the revision.
var causeWords = map[balance.Cause]string{
	balance.OtherDependents: "the packages that depend on it are not those of %s",
	balance.OtherUses:       "what it uses of others is not read as at %s, which other packages, a go.mod or a go.work decide",
	balance.OtherTie:        "whether the code explains that the two change together, as the import of a test does, is not as at %s",
	balance.OtherCommits:    "the commits that count for it are not those that counted at %s",
	balance.OtherRank:       "how often other packages changed counts too, and is not as at %s",
}

// whyApart says why an issue is new, worsened or resolved with no changed package.
func (r Review) whyApart(causes []balance.Cause) string {
	var reasons []string
	aside := ""
	for _, each := range causes {
		words, isKnown := causeWords[each]
		if !isKnown {
			return "What was compared does not tell why."
		}
		if each == balance.OtherTie {
			aside = ", tests aside"
		}
		reasons = append(reasons, fmt.Sprintf(words, r.since()))
	}
	return "No Go file of it changed" + aside + ": " + strings.Join(reasons, ", and ") + "."
}

// issuesDocument is what differenceDocument has, but for the revision and the notes, which the review has in other places. The
// issues with a changed package come first in each list.
type issuesDocument struct {
	// AreOfRevision is absent when it is false.
	AreOfRevision bool                         `json:"are_those_of_revision,omitempty"`
	New           []attributedDocument         `json:"new_issues"`
	Worsened      []worsenedAttributedDocument `json:"worsened_issues"`
	Resolved      []attributedDocument         `json:"resolved_issues"`
	// LessSevere is as in differenceDocument.
	LessSevere []worsenedDocument `json:"less_severe_issues,omitempty"`
	// NotCompared is there only when nobody knows what some packages were at the revision, as in differenceDocument.
	NotCompared []comparedDocument `json:"not_compared_issues,omitempty"`
	// OfTestSupport is as in differenceDocument.
	OfTestSupport []comparedDocument `json:"test_support_issues,omitempty"`
	fromElsewhere
	Unchanged  int                 `json:"unchanged"`
	ScoreDelta deltaNumber         `json:"score_delta"`
	Grades     gradeChangeDocument `json:"grade_change"`
	// Gate is null when the path or the revision has a character that no command shows.
	Gate *commandDocument `json:"gate_command"`
}

type attributedDocument struct {
	comparedDocument
	placeOfChange
}

type worsenedAttributedDocument struct {
	worsenedDocument
	placeOfChange
}

// placeOfChange says whether the source or the target of an issue changed and, when none did, why the issue is there.
type placeOfChange struct {
	HasChanged bool            `json:"has_changed_package"`
	Causes     []balance.Cause `json:"causes"`
}

// issuesDocument is nil when the issues were not compared.
func (r Review) issuesDocument() *issuesDocument {
	if r.Issues == nil {
		return nil
	}
	changed, found, baseline := r.Issues.Baseline.Comparison, r.attribution(), r.Issues.Baseline
	placed := func(issue balance.Attributed) placeOfChange {
		return placeOfChange{!issue.IsApart(), listOf(issue.Causes, func(each balance.Cause) balance.Cause { return each })}
	}
	on := func(side evidence, names names) func(balance.Attributed) attributedDocument {
		compared := side.compared(names)
		return func(issue balance.Attributed) attributedDocument {
			return attributedDocument{compared(issue.Issue), placed(issue)}
		}
	}
	now, names := evidenceOf(r.Issues.Project, r.CoChanges), namesOf(r.Issues.Project)
	worsened := now.worsened(names)
	then, namesOfThen := evidenceOf(baseline.Project, baseline.CoChanges), namesOf(baseline.Project)
	var gate *commandDocument
	if command := r.gateCommand(); command != nil {
		document := command.document()
		gate = &document
	}
	return &issuesDocument{
		AreOfRevision: r.IssuesOfRevision,
		New:           listOf(found.New, on(now, names)),
		Worsened: listOf(found.Worsened, func(issue balance.Attributed) worsenedAttributedDocument {
			return worsenedAttributedDocument{worsened(issue.Change), placed(issue)}
		}),
		LessSevere:    listOf(changed.LessSevere, worsened),
		Resolved:      listOf(found.Resolved, on(then, namesOfThen)),
		OfTestSupport: listOf(changed.OfTestSupport, then.compared(namesOfThen)),
		NotCompared:   listOf(changed.NotCompared, now.compared(names)),
		fromElsewhere: baseline.fromElsewhere(),
		Unchanged:     changed.Unchanged, ScoreDelta: deltaNumber(changed.ScoreDelta),
		Grades: gradeChangeDocument{Before: changed.Before.String(), After: changed.After.String()}, Gate: gate,
	}
}
