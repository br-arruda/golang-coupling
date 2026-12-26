package output

import (
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/review"
)

const (
	// notJudged is said with every list of decisions, after the file that has them.
	notJudged = "The reasons, the rejected options and the evidence are theirs: the evidence was not read, whatever it points to. A decision excuses no issue."
	// decisionsOfNow is said when the file of the decisions is among what changed.
	decisionsOfNow = "The file of the decisions changed in this change: the decisions are those of now."
	// ofOtherFiles is said where a file that is not Go keeps a decision from being kept, as the same file touches no rule.
	ofOtherFiles = "A changed file that is not Go counts here, though it touches no rule: a rule is about what packages share in their code, and a decision may rest on anything in its directories."
	// limitOfDecisions is said of a change with decisions.
	limitOfDecisions = "A decision is kept only when each of its triggers was checked and none fired. A changed file that is not Go counts for the decisions whose patterns select " +
		"its own directory. The files of the tests, and those below testdata, count for none."
)

// aboutDecisions says of whom the decisions are. The name of the file may be of anybody.
func aboutDecisions(file string) string {
	return "A person recorded these decisions in " + file + ". " + notJudged
}

// decisions tells those that the change touches, each with its answer, and is nothing when no file has any.
func (r Review) decisions() string {
	if r.Decided == nil {
		return ""
	}
	decided, file := r.Decided, legible.Name(r.Decided.File)
	about, ofFile, ofOthers := aboutDecisions(file), "", ""
	if len(decided.Told) == 0 {
		about = "None of the " + numbered(decided.Others, "%d decision", "%d decisions") + " of " + file +
			" has a package that changed or may have changed, nor a trigger that fired." + notAllChecked(decided)
	}
	if decided.HasChanged {
		ofFile = decisionsOfNow
	}
	if restsOnOtherFiles(decided) {
		ofOthers = ofOtherFiles
	}
	head := linesOf("Declared Decisions:", about, ofFile, ofOthers) + r.gaps()
	parts := append([]string{head}, listOf(decided.Told, r.decision)...)
	if decided.Others > 0 && len(decided.Told) > 0 {
		parts = append(parts, numbered(decided.Others, "%d other decision has no package that changed and no trigger that fired.",
			"%d other decisions have no package that changed and no trigger that fired.")+notAllChecked(decided)+"\n")
	}
	return joined("\n", parts...)
}

// restsOnOtherFiles says whether a file that is not Go was missing to check a trigger.
func restsOnOtherFiles(decided *review.Decided) bool {
	return slices.ContainsFunc(decided.Told, func(each review.Decision) bool {
		return slices.ContainsFunc(each.Missing, func(missing review.Missing) bool { return missing.Reason == review.NotGo })
	})
}

// notAllChecked keeps the decisions that are only counted from being taken for ones to keep.
func notAllChecked(decided *review.Decided) string {
	switch {
	case decided.OthersNotKnown == 0:
		return ""
	case decided.Others == 1:
		return " Not every trigger of it could be checked."
	default:
		return fmt.Sprintf(" For %d of them not every trigger could be checked.", decided.OthersNotKnown)
	}
}

// gaps tells once what bears on every decision.
func (r Review) gaps() string {
	lines := listOf(r.Decided.Gaps, func(gap review.Gap) string {
		says := gap.Note.Text
		if says == "" {
			says = "The analyzed directory had no Go package to analyze at " + r.since() + "."
		}
		return "- " + inSentence(gap.Triggers) + r.atRevision(gap.AtRevision) + ": " + says
	})
	return listBelow("What could not be checked for any decision:", lines...)
}

func inSentence(triggers []config.Trigger) string {
	return strings.Join(listOf(triggers, func(each config.Trigger) string { return string(each) }), ", ")
}

// answerWords are those of the answers.
var answerWords = map[review.Answer]string{review.ToReview: "To review", review.NotKnown: "Not known", review.Kept: "Kept"}

func (r Review) decision(of review.Decision) string {
	title := answerWords[of.Answer] + ": " + legible.Name(legible.Cut(of.ID)) + "\n"
	reason := "  Reason: " + legible.Words(legible.Cut(of.Reason)) + "\n"
	var fired []string
	for _, each := range of.Fired {
		fired = append(fired, r.fired(each)...)
	}
	changed, checked := "", ""
	if !slices.Contains(of.ReviewOn, config.Changed) {
		changed = listBelow("Its packages that changed, which does not bring it back:", r.firstLines(listOf(of.Changed, inList))...)
	}
	if len(of.Checked) > 0 {
		checked = "  Checked, and nothing of it happened: " + inSentence(of.Checked) + "\n"
	}
	return title + reason + listBelow("What made it come back:", fired...) + listBelow("Could not be checked:", listOf(of.Missing, r.missing)...) +
		checked + changed + r.recorded(of.Decision)
}

// recorded is what the person wrote of a decision beside its reason.
func (r Review) recorded(of config.Decision) string {
	inOneLine := func(each string) string { return "- " + legible.Words(legible.Cut(each)) }
	told := func(title, none string, texts []string) string {
		if len(texts) == 0 {
			return "  " + none + "\n"
		}
		return listBelow(title, r.firstLines(listOf(texts, inOneLine))...)
	}
	return told("Rejected:", "The file names no option that was rejected.", of.Rejected) +
		told("Evidence that the file names, not read:", "The file names no evidence.", of.Evidence)
}

// fired tells a trigger in a line for its packages, or in one for each of its issues, as the issues of the review are told.
func (r Review) fired(each review.Fired) []string {
	before := "- " + string(each.Trigger) + ": "
	if len(each.Packages) > 0 {
		return []string{before + r.first(listOf(each.Packages, func(is review.Neighbour) string { return directoryName(is.Directory) }))}
	}
	names := namesOf(r.Issues.Project)
	return r.firstLines(listOf(each.Issues, func(issue balance.Change) string { return before + strings.TrimPrefix(names.change(issue), "- ") }))
}

// whyNotCompared says what a file is that was not compared, after its name.
var whyNotCompared = map[review.Reason]string{
	review.TestSupport:   "of a package that is test support",
	review.Generated:     "generated",
	review.NotGo:         "not Go",
	review.NotBuilt:      "for another platform",
	review.BehindTag:     "behind a build tag",
	review.Excluded:      "left out by the configuration",
	review.NotCheckedOut: "not in this checkout, which is sparse",
	review.NeverRead:     "in a directory that Go leaves out",
	review.Links:         "a link",
	review.Submodules:    "a submodule",
	review.Filtered:      "which only a filter of git can tell from what it was",
	review.InNoModule:    "in no module",
	review.InMixedPlace:  "in a directory with more than one package",
	review.InClosedPlace: "in a directory that could not be read",
}

// missing tells one thing that was missing to check these triggers.
func (r Review) missing(each review.Missing) string {
	names, one, many := "", "", ""
	if len(each.Names) > 0 {
		names = r.first(listOf(each.Names, legible.Cut))
	}
	switch each.Why {
	case review.PatternOutside:
		one, many = "the pattern %s starts outside the analyzed directory", "the patterns %s start outside the analyzed directory"
	case review.PatternSelectsNone:
		one, many = "the pattern %s selects no package that was read", "the patterns %s select no package that was read"
	case review.PlaceNotRead:
		one, many = "%s was not read", "%s were not read"
	case review.FilesNotCompared:
		what := whyNotCompared[each.Reason]
		one, many = "%s, "+what+", was not compared", "%s, "+what+", were not compared"
	case review.FilesNotReadWhole:
		one, many = "%s could not be read whole, so it was not compared", "%s could not be read whole, so they were not compared"
	case review.FilesUnversioned:
		one, many = "%s has no earlier version here, so whether it changed is not known", "%s have no earlier version here, so whether they changed is not known"
	case review.IssuesNotCompared:
		issues := namesOf(r.Issues.Project)
		names = strings.Join(listOf(firstUpTo(maxFiles, each.Issues), func(issue balance.Issue) string { return strings.TrimPrefix(issues.line(issue), "- ") }), "; ")
		if more := len(each.Issues) - maxFiles; more > 0 {
			names += fmt.Sprintf("; and %d more", more)
		}
		one, many = "nobody knows whether this was there at the revision: %s", "nobody knows whether these were there at the revision: %s"
	case review.NotComparedWhole:
		return "- " + inSentence(each.Triggers) + ": as told above for every decision"
	}
	words := many
	if len(each.Names)+len(each.Issues) == 1 {
		words = one
	}
	return "- " + inSentence(each.Triggers) + ": " + fmt.Sprintf(words, names)
}
