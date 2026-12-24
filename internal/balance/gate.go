package balance

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Gate is what a project has to reach to pass. Each field changes only what it names: one that is not set asks for its
// default.
type Gate struct {
	// MinGrade is the worst grade that passes, DefaultMinGrade when it is not set. With GradeF, every grade does.
	MinGrade Grade
	// MaxCritical is the greatest number of Critical issues that passes, DefaultMaxCritical when it is nil.
	MaxCritical *uint
	// FailOn is the severity from which an issue blocks, unless it is a diagnostic. When it is not set, none does.
	FailOn Severity
}

// What a gate asks for by itself.
const (
	DefaultMinGrade         = GradeC
	DefaultMaxCritical uint = 0
)

// Verdict is what a gate says of a project.
type Verdict struct {
	// Blocking are the reasons for which the project does not pass, none when it passes.
	Blocking []Blocker
	// Cap says what keeps the grade from being better than a B whatever the issues, empty when nothing does.
	Cap string
}

// Blocker is one reason for which a project does not pass.
type Blocker struct {
	// Reason is a sentence, with no full stop.
	Reason string
	// Issues are the ones that block by their severity, in the order of the report. No other reason has them.
	Issues []Issue
}

// Passed says whether nothing blocks the project.
func (v Verdict) Passed() bool { return len(v.Blocking) == 0 }

// Judge says whether a project passes, from the report on it. A gate that fails on the Low issues needs one that lists them.
func (g Gate) Judge(report Report) Verdict {
	minGrade, maxCritical := cmp.Or(g.MinGrade, DefaultMinGrade), DefaultMaxCritical
	if g.MaxCritical != nil {
		maxCritical = *g.MaxCritical
	}
	verdict := Verdict{Cap: capOf(report)}
	block := func(issues []Issue, format string, values ...any) {
		verdict.Blocking = append(verdict.Blocking, Blocker{Reason: fmt.Sprintf(format, values...), Issues: issues})
	}
	if report.Grade < minGrade {
		block(nil, "Grade %v is below minimum %v", report.Grade, minGrade)
	}
	able := slices.DeleteFunc(slices.Clone(report.Issues), func(issue Issue) bool { return issue.Kind.Diagnostic() })
	if critical := count(able, Critical); uint(critical) > maxCritical {
		block(nil, "%s (max: %d)", counted(critical, "critical issue"), maxCritical)
	}
	if severe := g.failing(able); len(severe) > 0 {
		block(severe, "%s at %v severity or higher", counted(len(severe), "issue"), g.FailOn)
	}
	return verdict
}

// capOf is the sentence with which the reason for the grade tells the same.
func capOf(report Report) string {
	on := evidence{report.InternalCouplings, report.UnknownVolatility}
	if report.Grade != GradeB || on.certifies() {
		return ""
	}
	return on.shortage()
}

// failing are the issues of the severity to fail on or above.
func (g Gate) failing(able []Issue) []Issue {
	if g.FailOn == 0 {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(able), func(issue Issue) bool { return issue.Severity < g.FailOn })
}

// counted is a number with what it counts, in the plural unless it is one.
func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// ParseSeverity reads the name of a severity, in upper or lower case; false when it is none.
func ParseSeverity(name string) (Severity, bool) {
	for severity, known := range severityNames {
		if strings.EqualFold(known, name) {
			return severity, true
		}
	}
	return 0, false
}
