package output

import (
	"fmt"
	"io"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
)

// Gate is the short text that tells a pipeline whether a project is good enough to go on. It closes as the summary does.
type Gate struct {
	Summary
	Verdict balance.Verdict
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (g Gate) Write(w io.Writer) error {
	_, err := io.WriteString(w, joined("\n", g.heading(), g.metrics(), g.blocking(), g.notAnalyzed(plain)))
	return err
}

func (g Gate) heading() string {
	heading := fmt.Sprintf("Coupling Quality Gate\n"+
		"═══════════════════════════════════════════════════════════\n"+
		"Grade: %s  %s\n", g.Report.Grade, status(g.Verdict.Passed()))
	for _, note := range []string{g.Report.Reason.WorstCaseNote, g.Verdict.Cap} {
		if note != "" {
			heading += note + "\n"
		}
	}
	return heading
}

func status(passed bool) string {
	if passed {
		return "✅ PASSED"
	}
	return "❌ FAILED"
}

func (g Gate) metrics() string {
	lines := []string{"Balance Score: " + g.balanceScore()}
	for _, severity := range []balance.Severity{balance.Critical, balance.High, balance.Medium} {
		lines = append(lines, fmt.Sprintf("%s issues: %d", severity, g.Report.Count(severity)))
	}
	counted := slices.DeleteFunc(slices.Clone(g.Report.Issues), func(issue balance.Issue) bool { return issue.Severity <= balance.Low })
	if note := diagnosticsNote(balance.NewOnes(counted)); note != "" {
		lines = append(lines, note)
	}
	return section("Metrics:", lines...)
}

// diagnosticsNote says how many of the issues that were counted only ask to be looked into, empty when none does.
func diagnosticsNote(counted []balance.Change) string {
	count := 0
	for _, issue := range counted {
		if issue.Kind.Diagnostic() {
			count++
		}
	}
	if count == 0 {
		return ""
	}
	return numbered(count, "Of these, %d is a diagnostic, and no gate fails on it.", "Of these, %d are diagnostics, and no gate fails on them.")
}

// maxBlocking is how many of the issues that block for one reason are shown.
const maxBlocking = 10

func (g Gate) blocking() string {
	names := namesOf(g.Project)
	var lines []string
	for _, each := range g.Verdict.Blocking {
		lines = append(lines, "- "+each.Reason)
		for _, issue := range each.Issues[:min(maxBlocking, len(each.Issues))] {
			lines = append(lines, "  "+names.line(issue))
		}
		if more := len(each.Issues) - maxBlocking; more > 0 {
			lines = append(lines, fmt.Sprintf("  - and %d more", more))
		}
	}
	return section("Blocking Issues:", lines...)
}
