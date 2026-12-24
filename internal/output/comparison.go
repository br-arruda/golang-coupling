package output

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Baseline is the analysis of a revision of the same directory, and what changed from it.
type Baseline struct {
	// Revision is as the person named it.
	Revision string
	Project  *coupling.Project
	Manifest manifest.Manifest
	// CoChanges are the pairs of files that had changed together.
	CoChanges  []balance.CoChange
	Comparison balance.Comparison
}

// Comparison is the text that tells a person what changed from a revision. It closes as the summary does.
type Comparison struct {
	Summary
	Baseline Baseline
	// All lists the issues of Low severity too, in place of their number.
	All bool
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (c Comparison) Write(w io.Writer) error {
	changed := c.Baseline.Comparison
	_, err := io.WriteString(w, joined("\n",
		c.heading("Coupling Baseline Diff"),
		section("Issues:",
			fmt.Sprintf("New: %d", len(changed.New)),
			fmt.Sprintf("Resolved: %d", len(changed.Resolved)),
			fmt.Sprintf("Worsened: %d", len(changed.Worsened)),
			fmt.Sprintf("Unchanged: %d", changed.Unchanged),
		),
		c.list("New Issues:", balance.NewOnes(changed.New)),
		c.list("Resolved Issues:", balance.NewOnes(changed.Resolved)),
		c.list("Worsened Issues:", changed.Worsened),
		c.closing(),
	))
	return err
}

func (c Comparison) heading(title string) string {
	changed := c.Baseline.Comparison
	return fmt.Sprintf("%s\n"+
		"═══════════════════════════════════════════════════════════\n"+
		"Baseline: %s\nGrade: %s -> %s\n%sBalance Score delta: %s\n",
		title, c.Baseline.Revision, changed.Before, changed.After,
		linesOf(c.Report.Reason.WorstCaseNote, c.Report.Cap()), deltaText(changed.ScoreDelta, 3))
}

func (c Comparison) list(title string, issues []balance.Change) string {
	names := c.names()
	low, diagnostics := 0, 0
	var lines []string
	for _, issue := range issues {
		if issue.Severity == balance.Low && !c.All {
			low++
			continue
		}
		if issue.Kind.Diagnostic() {
			diagnostics++
		}
		lines = append(lines, names.change(issue))
	}
	if diagnostics > 0 {
		lines = append(lines, numbered(diagnostics, "Of these, %d is a diagnostic: a place to look into, and no verdict.",
			"Of these, %d are diagnostics: places to look into, and no verdict."))
	}
	if low > 0 {
		lines = append(lines, lowNotListed(low))
	}
	if len(lines) == 0 {
		lines = []string{"(none)"}
	}
	return section(title, lines...)
}

// names has the packages of now and those that only the revision had.
func (c Comparison) names() names {
	all := namesOf(c.Baseline.Project)
	maps.Copy(all, namesOf(c.Project))
	return all
}

// notes are those of the analysis of the revision that the current one does not have.
func (b Baseline) notes(current manifest.Manifest) []manifest.Note {
	return slices.DeleteFunc(slices.Clone(b.Manifest.Notes), func(note manifest.Note) bool { return slices.Contains(current.Notes, note) })
}

// closing tells what was not analyzed, now and at the revision.
func (c Comparison) closing() string {
	return c.notAnalyzed(plain, section("Notes of the baseline:", noteLines(plain, c.Baseline.notes(c.Manifest))...))
}
