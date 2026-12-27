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
		{internal: 0, medium: 40, low: 40, want: GradeB},
		{internal: 0, high: 1, want: GradeC},
		{internal: 0, high: 40, want: GradeC},
		{internal: 0, critical: 1, want: GradeD},
		{internal: 0, critical: 3, high: 40, want: GradeD},
		{internal: 0, critical: 4, want: GradeF},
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

		if got := NewReport(projectWith(test.internal), found, History{}, true).Grade; got != test.want {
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
			{Kind: HiddenCoupling, Severity: High, Source: a, Target: b},
		},
	} {
		if got := NewReport(projectWith(10), found, History{}, false).Grade; got != GradeA {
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

func TestTheGradeIsAnAOnlyWhenEveryVolatilityIsKnown(t *testing.T) {
	for _, test := range []struct {
		high, medium      int
		internal, unknown int
		want              Grade
	}{
		{internal: 100, unknown: 0, want: GradeA},
		{internal: 100, unknown: 1, want: GradeB},
		{internal: 100, unknown: 100, want: GradeB},
		{internal: 100, unknown: 100, medium: 10, want: GradeB},
		{internal: 5, unknown: 5, want: GradeB},
		{internal: 100, unknown: 100, medium: 26, want: GradeC},
		{internal: 100, unknown: 100, high: 6, want: GradeD},
	} {
		found := issuesWith(map[Severity]int{High: test.high, Medium: test.medium})

		got := NewReport(projectKnownBut(test.unknown, test.internal), found, History{}, false)

		if got.Grade != test.want || got.UnknownVolatility != test.unknown {
			t.Errorf("%+v: the grade is %v, with %d couplings of a volatility that is not known", test, got.Grade, got.UnknownVolatility)
		}
	}
}

// projectWith makes a project with this many internal couplings, all of a known volatility, and one that is external.
func projectWith(internal int) *coupling.Project { return projectKnownBut(0, internal) }

// projectKnownBut makes a project with this many internal couplings, the first of them of a volatility that is not known,
// as is that of the one that is external.
func projectKnownBut(unknown, internal int) *coupling.Project {
	const module = "example.com/app"
	project := coupling.NewProject(module)
	hub := coupling.Package{ImportPath: module + "/hub", ModulePath: module}
	project.AddReference(hub, coupling.Package{ImportPath: "net/http"}, coupling.Reference{Kind: coupling.Call})
	for i := range internal {
		target := coupling.Package{ImportPath: fmt.Sprintf("%s/p%d", module, i), ModulePath: module}
		project.AddReference(hub, target, coupling.Reference{Kind: coupling.Call})
		if i >= unknown {
			project.Describe(target, coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: coupling.LowVolatility}})
		}
	}
	return project
}

func TestEachGradeHasItsLetterAndItsLabelAndIsWorseThanTheNext(t *testing.T) {
	worse := Grade(0)
	for _, test := range []struct {
		grade         Grade
		letter, label string
	}{
		{GradeF, "F", "Immediate action required"},
		{GradeD, "D", "Attention needed"},
		{GradeC, "C", "Room for improvement"},
		{GradeB, "B", "Healthy"},
		{GradeA, "A", "Well-balanced"},
	} {
		if letter, label := test.grade.String(), test.grade.Label(); letter != test.letter || label != test.label {
			t.Errorf("the grade %s (%s) reads %q (%q)", test.letter, test.label, letter, label)
		}
		if test.grade <= worse {
			t.Errorf("%s should be better than the grade before it", test.letter)
		}
		worse = test.grade
	}
}

func TestAGradeIsReadFromItsLetterAndSAsA(t *testing.T) {
	for letter, want := range map[string]Grade{
		"A": GradeA, "B": GradeB, "C": GradeC, "D": GradeD, "F": GradeF, "b": GradeB, "S": GradeA, "s": GradeA,
	} {
		if got, ok := ParseGrade(letter); got != want || !ok {
			t.Errorf("%q is read as %v (%t), want %v", letter, got, ok, want)
		}
	}
	for _, text := range []string{"", "E", "X", "AB", "A "} {
		if got, ok := ParseGrade(text); ok {
			t.Errorf("%q is read as the grade %v, and it is none", text, got)
		}
	}
}
