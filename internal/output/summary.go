// Package output writes what an analysis concludes, in the forms that a person or a program reads.
package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Summary is the short text that tells a person the grade of a project and the reason for it.
type Summary struct {
	// Name is the one of the project. It is never empty.
	Name     string
	Project  *coupling.Project
	Report   balance.Report
	Manifest manifest.Manifest
	// BlindSpots asks for the description of each blind spot, in place of their number.
	BlindSpots bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (s Summary) Write(w io.Writer) error {
	inside, outside := s.counted()
	return writeText(w, joined("\n",
		s.heading(), dimensions(inside, len(outside)), balanceState(inside),
		s.issues(""), s.priorities(), s.notAnalyzed(plain),
	))
}

// couplings gives those between packages of the project apart from those to packages outside it.
func (s Summary) couplings() (inside, outside []coupling.Coupling) {
	for _, each := range s.Project.Couplings() {
		if each.Internal() {
			inside = append(inside, each)
		} else {
			outside = append(outside, each)
		}
	}
	return inside, outside
}

// counted gives them as they are counted: those that one import may be of are one, the worst, and one of the project if any of them is.
func (s Summary) counted() (inside, outside []coupling.Coupling) {
	return listOf(s.Project.CountedCouplings(), func(each []coupling.Coupling) coupling.Coupling { return each[0] }), s.Project.CountedOutside()
}

// joined puts this text between the parts that are not empty.
func joined(between string, parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(each string) bool { return each == "" }), between)
}

// writeText is how every text for a person is written, all at once. Each name is quoted where it is put in a sentence, which is
// what keeps it in its line. This is for one that was forgotten there: nothing in it acts on the terminal.
func writeText(w io.Writer, text string) error {
	_, err := io.WriteString(w, legible.Text(text))
	return err
}

// linesOf puts each sentence that is not empty in a line of its own.
func linesOf(sentences ...string) string {
	var lines strings.Builder
	for _, sentence := range sentences {
		if sentence != "" {
			lines.WriteString(sentence + "\n")
		}
	}
	return lines.String()
}

// section is a title with its lines below it, or nothing when there is no line.
func section(title string, lines ...string) string {
	if len(lines) == 0 {
		return ""
	}
	return title + "\n  " + strings.Join(lines, "\n  ") + "\n"
}

func (s Summary) heading() string {
	return fmt.Sprintf("Balanced Coupling Analysis: %s\n"+
		"━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\n"+
		"Grade: %s"+gradeOf+" | "+scoreName+": %s | Packages: %d\nWhy this grade: %s\n",
		legible.Name(s.Name), s.Report.Grade, s.balanceScore(), len(s.Project.Packages()), s.Report.Reason.Summary)
}

var severityMarks = map[balance.Severity]string{
	balance.Critical: "🔴", balance.High: "🟠", balance.Medium: "🟡", balance.Low: "⚪",
}

// The severities, from the worst, with what a person has to do about the issues of each that count for the grade.
var severities = []struct {
	is     balance.Severity
	advice string
}{
	{balance.Critical, " (must fix)"},
	{balance.High, " (should fix)"},
	{balance.Medium, ""},
	{balance.Low, ""},
}

// issues counts what was detected. The pointer ends the line that says how to see the Low ones that are not listed.
func (s Summary) issues(pointer string) string {
	var lines []string
	for _, each := range severities {
		if count := s.Report.Count(each.is); count > 0 {
			line := fmt.Sprintf("%s %s: %d", severityMarks[each.is], each.is, count)
			if slices.ContainsFunc(s.Report.Issues, func(issue balance.Issue) bool { return issue.Severity == each.is && issue.Graded() }) {
				line += each.advice
			}
			lines = append(lines, line)
		}
	}
	if note := s.placesToLookInto(); note != "" {
		lines = append(lines, note)
	}
	title := "Detected Issues:"
	switch {
	case len(lines) == 0 && s.Report.LowLeftOut > 0:
		title += " None above Low"
	case len(lines) == 0:
		title += " None"
	}
	if s.Report.LowLeftOut > 0 {
		lines = append(lines, lowNotListed(s.Report.LowLeftOut)+pointer)
	}
	if len(lines) == 0 {
		return title + "\n"
	}
	return section(title, lines...)
}

func lowNotListed(count int) string {
	return fmt.Sprintf("%s Low: %d not listed — see --all", severityMarks[balance.Low], count)
}

// maxPriorities is how many issues are shown one by one.
const maxPriorities = 3

func (s Summary) priorities() string {
	names := namesOf(s.Project)
	var lines []string
	for _, issue := range s.Report.Issues[:min(maxPriorities, len(s.Report.Issues))] {
		lines = append(lines, names.line(issue))
	}
	return section("Top Priorities:", lines...)
}

// style is how a text shows what was not looked at.
type style struct {
	title string
	// between is what separates the parts below the title.
	between string
	// mark is around the name of a blind spot.
	mark string
	list func(title string, lines ...string) string
	// text prepares a sentence of the command, and note that of a note, which has names in it.
	text func(string) string
	note func(manifest.Note) string
}

var plain = style{title: "Not Analyzed (blind spots):\n", list: section,
	text: func(text string) string { return text }, note: func(note manifest.Note) string { return note.Text }}

// notAnalyzed tells what this run lost and what no run sees, so that no issue is not read as no problem.
// The other notes, if any, come between the two.
func (s Summary) notAnalyzed(in style, others ...string) string {
	run := in.list("Run-specific notes:", noteLines(in, s.Manifest.Notes)...)
	return joined(in.between, slices.Concat([]string{in.title, run}, others, []string{s.blindSpots(in)})...)
}

func noteLines(in style, notes []manifest.Note) []string {
	return listOf(notes, func(note manifest.Note) string { return "- " + in.note(note) })
}

func (s Summary) blindSpots(in style) string {
	if !s.BlindSpots {
		return fmt.Sprintf("ℹ %d structural blind spots not analyzed — see --blind-spots.\n", len(s.Manifest.BlindSpots))
	}
	var lines []string
	for _, each := range s.Manifest.BlindSpots {
		lines = append(lines, "- "+in.mark+each.Name+in.mark+": "+in.text(each.Description))
	}
	return in.list("Structural blind spots:", lines...)
}
