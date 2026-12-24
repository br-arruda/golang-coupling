package output

import (
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// Hotspots is the text that ranks the packages to look at first. Its report has to list all the issues, the Low ones too.
// It closes as the summary does.
type Hotspots struct {
	Summary
	// Count is how many packages to tell; 0 stands for the first five in the text, and the first ten in the document.
	Count int
	// All asks for the issues that do not count for the grade, in place of their number.
	All bool
	// Verbose asks for the explanation of each issue.
	Verbose bool
}

const (
	maxHotspots         = 5
	maxHotspotsDocument = 10
)

// whatToReview is what to do about any hotspot, so it is said once.
const whatToReview = "Confirm the shared reason for change and expected future changes; compare retaining the boundary, hiding knowledge, " +
	"and moving related responsibilities."

// noFinding is said where no package is ranked, which proves nothing.
const noFinding = "No matching findings in the analyzed scope; check coverage before concluding safety."

const noHotspot = "✅ No significant hotspots detected.\n   " + noFinding + "\n"

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (h Hotspots) Write(w io.Writer) error {
	count := cmp.Or(h.Count, maxHotspots)
	parts := []string{fmt.Sprintf("Top %d Refactoring Targets\n"+
		"═══════════════════════════════════════════════════════════\n", count)}
	names, ranked := namesOf(h.Project), h.ranked(count)
	for at, each := range ranked {
		parts = append(parts, fmt.Sprintf("#%d %s (%s)\n%s", at+1, h.Project.DisplayName(each.Package), whyRanked(each), h.issuesOf(each, names)))
	}
	switch {
	case len(ranked) == 0:
		parts = append(parts, noHotspot)
	case !h.Verbose: // which has what to check below each issue
		parts = append(parts, "→ Review: "+whatToReview+"\n")
	}
	_, err := io.WriteString(w, joined("\n", append(parts, h.notAnalyzed(plain))...))
	return err
}

// whyRanked says what puts a hotspot in its place.
func whyRanked(each balance.Hotspot) string {
	return fmt.Sprintf("weight of its issues: %d; a change may reach %s", each.Weight, numbered(each.Reach, "%d package", "%d packages"))
}

// leftOut says how many issues do not count for the grade, empty for none.
func leftOut(others int) string {
	if others == 0 {
		return ""
	}
	return numbered(others, "%d other does not", "%d others do not") + " count for the grade"
}

// ranked are the first hotspots, up to this number.
func (s Summary) ranked(count int) []balance.Hotspot {
	all := balance.Hotspots(s.Project, s.Report.Issues)
	return all[:min(count, len(all))]
}

// issuesOf tells the issues of a hotspot.
func (h Hotspots) issuesOf(hotspot balance.Hotspot, names names) string {
	text, others := "", 0
	for _, issue := range hotspot.Issues {
		if !issue.Graded() && !h.All {
			others++
			continue
		}
		text += h.issue(issue, names)
	}
	if others > 0 {
		text += fmt.Sprintf("   %s %s — see --all\n", severityMarks[balance.Low], leftOut(others))
	}
	return strings.TrimRight(text, "\n") + "\n"
}

func (h Hotspots) issue(issue balance.Issue, names names) string {
	line := fmt.Sprintf("   %s %s: %s — %s", severityMarks[issue.Severity], issue.Severity, issue.Kind, names.tie(issue, ""))
	if issue.Kind.Diagnostic() {
		line += " (a diagnostic: a place to look into, and no verdict)"
	}
	if h.Verbose {
		return line + "\n\n" + explained(issue.Kind.Explanation()) + "\n"
	}
	return line + "\n"
}

func explained(explanation balance.Explanation) string {
	toCheck := explanation.Check
	if explanation.Example != "" {
		toCheck += "\n      " + explanation.Example
	}
	return fmt.Sprintf("   💡 What it means:\n      %s\n\n"+
		"   ⚠️  Why it's a problem:\n      • %s\n\n"+
		"   🔧 Before changing:\n      %s\n",
		explanation.Meaning, strings.Join(explanation.Reasons, "\n      • "), toCheck)
}
