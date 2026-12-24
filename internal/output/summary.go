// Package output writes what an analysis concludes, in the forms that a person or a program reads.
package output

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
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
	all := s.Project.Couplings()
	inside := slices.DeleteFunc(slices.Clone(all), func(c coupling.Coupling) bool { return !c.Internal() })
	sections := []string{
		s.heading(), dimensions(inside, len(all)-len(inside)), balanceState(inside),
		s.issues(), s.priorities(), s.notAnalyzed(),
	}
	sections = slices.DeleteFunc(sections, func(each string) bool { return each == "" })
	_, err := io.WriteString(w, strings.Join(sections, "\n"))
	return err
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
		"Grade: %s | Score: %.2f/1.00 | Packages: %d\nWhy this grade: %s\n",
		s.Name, s.Report.Grade, s.Report.Score, len(s.Project.Packages()), s.Report.Reason.Summary)
}

// The severities, from the worst, with what a person has to do about each.
var severities = []struct {
	symbol string
	is     balance.Severity
	advice string
}{
	{"🔴", balance.Critical, " (must fix)"},
	{"🟠", balance.High, " (should fix)"},
	{"🟡", balance.Medium, ""},
	{"⚪", balance.Low, ""},
}

func (s Summary) issues() string {
	var lines []string
	for _, each := range severities {
		if count := s.Report.Count(each.is); count > 0 {
			lines = append(lines, fmt.Sprintf("%s %s: %d%s", each.symbol, each.is, count, each.advice))
		}
	}
	title := "Detected Issues:"
	if len(lines) == 0 {
		title += " None"
	}
	if s.Report.LowLeftOut > 0 {
		lines = append(lines, fmt.Sprintf("⚪ Low: %d not listed — see --all", s.Report.LowLeftOut))
	}
	if len(lines) == 0 {
		return title + "\n"
	}
	return section(title, lines...)
}

// maxPriorities is how many issues are shown one by one.
const maxPriorities = 3

func (s Summary) priorities() string {
	names := map[string]string{}
	for _, pkg := range s.Project.Packages() {
		names[pkg.ImportPath] = s.Project.DisplayName(pkg)
	}
	var lines []string
	for _, issue := range s.Report.Issues[:min(maxPriorities, len(s.Report.Issues))] {
		about := cmp.Or(names[issue.Source], issue.Source)
		if issue.Target != issue.Source {
			about += " → " + cmp.Or(names[issue.Target], issue.Target)
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s: %s", issue.Severity, issue.Kind, about))
	}
	return section("Top Priorities:", lines...)
}

// notAnalyzed tells what this run lost and what no run sees, so that no issue is not read as no problem.
func (s Summary) notAnalyzed() string {
	var notes []string
	for _, each := range s.Manifest.Notes {
		notes = append(notes, "- "+each.Text)
	}
	return "Not Analyzed (blind spots):\n" + section("Run-specific notes:", notes...) + s.blindSpots()
}

func (s Summary) blindSpots() string {
	if !s.BlindSpots {
		return fmt.Sprintf("ℹ %d structural blind spots not analyzed — see --blind-spots.\n", len(s.Manifest.BlindSpots))
	}
	var lines []string
	for _, each := range s.Manifest.BlindSpots {
		lines = append(lines, "- "+each.Name+": "+each.Description)
	}
	return section("Structural blind spots:", lines...)
}
