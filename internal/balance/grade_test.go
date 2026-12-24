package balance

import (
	"fmt"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheGradeFollowsTheIssuesOverTheInternalCouplings(t *testing.T) {
	for _, test := range []struct {
		critical, high, medium, low int
		internal                    int
		want                        Grade
	}{
		{internal: 0, want: GradeB},
		{internal: 0, critical: 4, want: GradeB},
		{internal: 1, want: GradeB},
		{internal: 9, want: GradeB},
		{internal: 10, want: GradeA},

		{internal: 1000, critical: 4, want: GradeF},
		{internal: 1000, critical: 3, want: GradeD},
		{internal: 1000, critical: 1, want: GradeD},
		{internal: 100, high: 6, want: GradeD},
		{internal: 100, high: 5, want: GradeC},
		{internal: 20, high: 1, want: GradeC},
		{internal: 19, high: 1, want: GradeD},
		{internal: 1000, high: 1, want: GradeC},
		{internal: 100, medium: 26, want: GradeC},
		{internal: 100, medium: 25, want: GradeB},
		{internal: 100, medium: 11, want: GradeB},
		{internal: 100, medium: 10, want: GradeA},
		{internal: 10, medium: 1, want: GradeA},
		{internal: 9, medium: 3, want: GradeC},

		{internal: 10, low: 100, want: GradeA},
	} {
		found := issuesWith(map[Severity]int{Critical: test.critical, High: test.high, Medium: test.medium, Low: test.low})

		if got := NewReport(projectWith(test.internal), found, true).Grade; got != test.want {
			t.Errorf("%+v: the grade is %v", test, got)
		}
	}
}

func TestTheGradeCountsTheIssuesAsAPersonSeesThemAndNoDiagnostic(t *testing.T) {
	repeated := Issue{Kind: GodPackage, Severity: Medium, Source: a, Target: a}
	for name, found := range map[string][]Issue{
		"one issue found many times": {repeated, repeated, repeated, repeated},
		"diagnostics": {
			{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a},
			{Kind: AccidentalVolatility, Severity: Critical, Source: b, Target: b},
		},
	} {
		if got := NewReport(projectWith(10), found, false).Grade; got != GradeA {
			t.Errorf("with %s, the grade is %v, want %v", name, got, GradeA)
		}
	}
}

// issuesWith makes this many different issues of each severity.
func issuesWith(counts map[Severity]int) []Issue {
	var issues []Issue
	for severity, count := range counts {
		for i := range count {
			source := fmt.Sprintf("example.com/app/%s%d", severity, i)
			issues = append(issues, Issue{Kind: GodPackage, Severity: severity, Source: source, Target: source})
		}
	}
	return issues
}

// projectWith makes a project with this many internal couplings, and one that is external.
func projectWith(internal int) *coupling.Project {
	project := coupling.NewProject("example.com/app")
	project.AddCoupling(coupling.Coupling{Distance: coupling.ExternalModule})
	for line := range internal {
		project.AddCoupling(coupling.Coupling{Distance: coupling.DifferentPackage, Line: line})
	}
	return project
}
