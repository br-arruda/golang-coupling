package output

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheReportStartsWithTheGradeAndTheNumbersBehindIt(t *testing.T) {
	report := reportOf(shop())
	report.Files, report.Summary.Report.LowLeftOut = 21, 0

	got := written(t, report)

	want := `# Coupling Analysis Report

## Executive Summary

**Health Grade**: 🟠 D

**Why this grade**: ` + report.Summary.Report.Reason.Summary + `

| Metric | Value |
|--------|-------|
| Files Analyzed | 21 |
| Total Packages | 8 |
| Couplings Between Packages | 9 |
| Balance Score | 0.53/1.00 |
| Balanced | 3 (33%) |
| Issues Surfaced | 4 |
`
	if !strings.HasPrefix(got, want) {
		t.Errorf("the report is\n%s\nwant it to start with\n%s", got, want)
	}
}

func TestTheReportSaysHowManyLowIssuesItsNumberLeavesOut(t *testing.T) {
	report := reportOf(shop())

	expect(t, report, "| Issues Surfaced | 4 (1 Low not listed — see --all) |\n")
}

func TestEachGradeHasItsMark(t *testing.T) {
	for grade, want := range map[balance.Grade]string{
		balance.GradeA: "🟢 A", balance.GradeB: "🟢 B", balance.GradeC: "🟡 C", balance.GradeD: "🟠 D", balance.GradeF: "🔴 F",
	} {
		report := Report{Summary: Summary{Project: coupling.NewProject(module), Report: balance.Report{Grade: grade}}}

		expect(t, report, "\n**Health Grade**: "+want+"\n")
	}
}

func TestACouplingIsCountedAsBalancedOnlyWhenThatIsKnown(t *testing.T) {
	order, tax, store := in("internal/order"), in("internal/order/tax"), in("internal/store")
	for _, test := range []struct {
		name       string
		target     coupling.Package
		kind       coupling.Kind
		volatility coupling.Volatility
		want       string
	}{
		{"weak and stable", store, coupling.Call, coupling.LowVolatility, "1 (100%)"},
		{"at the middle of the scale", store, coupling.FieldRead, coupling.MediumVolatility, "0 (0%)"},
		{"weak, near and of a volatility that is not known", tax, coupling.FieldRead, coupling.UnknownVolatility, "0 (0%)"},
		{"balanced whatever the volatility is", tax, coupling.Linkname, coupling.UnknownVolatility, "1 (100%)"},
		{"to a package outside the project", coupling.Package{ImportPath: "net/http"}, coupling.Call, "", "0"},
	} {
		project := coupling.NewProject(module)
		if test.volatility != "" {
			volatile(project, test.target, test.volatility)
		}
		refer(project, order, test.target, test.kind)

		if got, want := written(t, reportOf(project)), "\n| Balanced | "+test.want+" |\n"; !strings.Contains(got, want) {
			t.Errorf("with a coupling %s, the report is\n%s\nwant in it %s", test.name, got, want)
		}
	}
}

func TestTheReportSaysWhatToDoByTheWorstSeverity(t *testing.T) {
	const action = "\n**⚠️ Action Required**\n\n"
	for _, test := range []struct {
		issues []balance.Issue
		want   string
	}{
		{slices.Concat(issuesOf(balance.Critical, 2), issuesOf(balance.High, 1), issuesOf(balance.Medium, 3), issuesOf(balance.Low, 1)), action +
			"- 🔴 **2 Critical** issues must be fixed immediately\n" +
			"- 🟠 **1 High** priority issue should be addressed soon\n" +
			"- 🟡 3 Medium priority issues to review\n" +
			"- ⚪ 1 Low priority suggestion\n"},
		{slices.Concat(issuesOf(balance.High, 2), issuesOf(balance.Medium, 1), issuesOf(balance.Low, 2)), action +
			"- 🟠 **2 High** priority issues should be addressed soon\n" +
			"- 🟡 1 Medium priority issue to review\n" +
			"- ⚪ 2 Low priority suggestions\n"},
		{issuesOf(balance.Critical, 1), action + "- 🔴 **1 Critical** issue must be fixed immediately\n"},
		{slices.Concat(issuesOf(balance.Medium, 1), issuesOf(balance.Low, 2)), "\n**ℹ️ Review Suggested**: 3 issues to consider.\n"},
		{issuesOf(balance.Medium, 1), "\n**ℹ️ Review Suggested**: 1 issue to consider.\n"},
		{issuesOf(balance.Low, 1), "\n**✅ Good Health**: No significant coupling issues detected.\n"},
		{nil, "\n**✅ Good Health**: No significant coupling issues detected.\n"},
	} {
		expect(t, Report{Summary: Summary{Project: coupling.NewProject(module), Report: balance.Report{Issues: test.issues}}}, test.want)
	}
}

func TestAFailureToWriteTheReportIsReturned(t *testing.T) {
	full := errors.New("no space left")

	err := reportOf(shop()).Write(brokenWriter{full})

	if !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
}

// reportOf is the report of a project with the issues that the detectors give for the shop.
func reportOf(project *coupling.Project) Report {
	return Report{Summary: Summary{Name: "shop", Project: project, Report: balance.NewReport(project, issuesOfShop(project), false)}}
}
