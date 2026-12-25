package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// AI is the short text that a coding agent acts on: each issue with its problem and its fix. It closes as the summary does.
type AI struct {
	Summary
	// CoChanges are the pairs of files that changed together, in any order.
	CoChanges []balance.CoChange
}

const ruleForAgent = "────────────────────────────────────────────────────────────\n"

// promptForIssues asks an agent to verify the issues before it changes anything. Evidence of the history alone gets no
// prompt, as it asks for no change.
const promptForIssues = ruleForAgent + `
💡 To refactor with AI, copy this output and use this prompt:

` + "```" + `
Analyze the coupling issues above from ` + "`golang-coupling --ai`" + `.
For each finding, verify the shared knowledge, structural distance, and expected changes.
Compare retaining the boundary with concrete alternatives. Preserve runtime and release constraints, name the behavior that a change must keep, and identify the checks that show it; syntax and co-change alone do not justify a refactor.
` + "```\n"

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (a AI) Write(w io.Writer) error {
	issues := slices.DeleteFunc(slices.Clone(a.Report.Issues), func(issue balance.Issue) bool { return !issue.Graded() })
	prompt := ""
	if len(issues) > 0 {
		prompt = promptForIssues
	}
	_, err := io.WriteString(w, joined("\n",
		a.heading(issues), a.toActOn(issues), a.together(), a.changing(), prompt, a.notAnalyzed(plain),
	))
	return err
}

// heading has the numbers of the issues that count for the grade, which are those of the reason for it.
func (a AI) heading(issues []balance.Issue) string {
	var counts []string
	for _, severity := range []balance.Severity{balance.Critical, balance.High, balance.Medium} {
		count := balance.Report{Issues: issues}.Count(severity)
		if count > 0 || severity != balance.Critical {
			counts = append(counts, fmt.Sprintf("%d %s", count, severity))
		}
	}
	return fmt.Sprintf("Coupling Issues in %s:\n"+
		ruleForAgent+"\n"+
		"Grade: %s"+gradeOf+" | "+scoreName+": %s | Issues: %s\nWhy this grade: %s\n",
		legible.Name(a.Name), a.Report.Grade, scoreText(a.Report.Score), strings.Join(counts, ", "), a.Report.Reason.Summary)
}

// maxToActOn is how many issues are given to an agent, from the worst.
const maxToActOn = 10

// toActOn tells the first issues that count for the grade. With none, it says what the summary says of the others.
func (a AI) toActOn(issues []balance.Issue) string {
	const pointer = ", without --ai" // which refuses --all
	switch {
	case len(a.Report.Issues) == 0 && a.Report.LowLeftOut == 0:
		return "✅ No coupling issues detected.\n"
	case len(issues) == 0:
		return a.issues(pointer)
	}
	names, parts := namesOf(a.Project), []string{"Issues:\n"}
	for at, issue := range issues[:min(maxToActOn, len(issues))] {
		parts = append(parts, fmt.Sprintf("%d. %s %s\n   Type: %s\n   Problem: %s\n   Fix: %s\n",
			at+1, severityMarks[issue.Severity], names.tie(issue, ""), issue.Kind, issue.Description, issue.Action))
	}
	if more := len(issues) - maxToActOn; more > 0 {
		parts = append(parts, numbered(more, "... and %d more issue\n", "... and %d more issues\n"))
	}
	if a.Report.LowLeftOut > 0 {
		parts = append(parts, lowNotListed(a.Report.LowLeftOut)+pointer+"\n")
	}
	return joined("\n", parts...)
}

// maxOfEvidence is how many of each kind of evidence of the history an agent is given.
const maxOfEvidence = 5

// evidenceToLookInto tells what the history shows apart from the issues, or nothing when it shows nothing of the kind.
func evidenceToLookInto(title string, all []string, oneMore, manyMore string) string {
	if len(all) == 0 {
		return ""
	}
	lines := append([]string{"Evidence of the history for a person or an agent to look into, and no finding."}, all[:min(maxOfEvidence, len(all))]...)
	if more := len(all) - maxOfEvidence; more > 0 {
		lines = append(lines, numbered(more, oneMore, manyMore))
	}
	return section(title, lines...)
}

// together has first the files that show each hidden coupling best, which no reference explains, and then the other pairs
// that changed together at least half of the times.
func (a AI) together() string {
	var pairs []balance.CoChange
	told := map[[2]string]bool{}
	for _, issue := range a.Report.Issues {
		if pair, ok := issue.FilesTogether(a.CoChanges); ok {
			pairs = append(pairs, pair)
			told[filesOf(pair)] = true
		}
	}
	for _, pair := range balance.MostTogether(a.CoChanges) {
		if pair.IsStrong() && !told[filesOf(pair)] {
			pairs = append(pairs, pair)
		}
	}
	return evidenceToLookInto("Temporal Coupling (implicit dependencies):", listOf(pairs, a.pairText), "... and %d more pair", "... and %d more pairs")
}

func (a AI) pairText(pair balance.CoChange) string {
	tied := ""
	if pair.Tied > 0 {
		tied = fmt.Sprintf(", %d of them with an import between the packages", pair.Tied)
	}
	text := fmt.Sprintf("%s ↔ %s (%s%d co-changes%s, %d%% ratio)",
		legible.Name(pair.FirstFile), legible.Name(pair.SecondFile), atLeast(pair.HistoryCut), pair.Commits, tied, pair.Percentage())
	if a.isOfHiddenCoupling(pair) {
		text += " — Hidden Coupling: no reference between their packages"
	}
	return text
}

// isOfHiddenCoupling says whether an issue is about the packages of these files, though others may show it better.
func (a AI) isOfHiddenCoupling(pair balance.CoChange) bool {
	return slices.ContainsFunc(a.Report.Issues, func(issue balance.Issue) bool {
		_, isAbout := issue.FilesTogether([]balance.CoChange{pair})
		return isAbout
	})
}

// filesOf are the two files of a pair, whatever their order in it.
func filesOf(pair balance.CoChange) [2]string {
	return [2]string{min(pair.FirstFile, pair.SecondFile), max(pair.FirstFile, pair.SecondFile)}
}

// changing has the packages that keep changing though they are declared stable. It is apart from the pairs of files, as it is
// about one package and implies no dependency.
func (a AI) changing() string {
	names := namesOf(a.Project)
	var lines []string
	for _, issue := range a.Report.Issues {
		if issue.Kind == balance.AccidentalVolatility {
			lines = append(lines, names.tie(issue, "")+": "+issue.Description)
		}
	}
	return evidenceToLookInto("Accidental Volatility (packages that should be stable):", lines, "... and %d more package", "... and %d more packages")
}
