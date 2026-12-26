package output

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestTheReportStartsWithTheGradeAndTheNumbersBehindIt(t *testing.T) {
	report := reportOf(shop())
	report.Files, report.Report.LowLeftOut = 21, 0

	got := written(t, report)

	want := "# Coupling Analysis Report\n\n**Project**: `shop`\n" + `
## Executive Summary

**Health Grade**: 🟠 D (from the issues)

**Why this grade**: ` + report.Report.Reason.Summary + `

| Metric | Value |
|--------|-------|
| Files Analyzed | 21 |
| Total Packages | 8 |
| Couplings Between Packages of the Project | 9 |
| Couplings to Packages Outside It | 2 |
| Balance Score (mean of the couplings) | 0.78/1.00 |
| Balanced | 7 (78%) |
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

		expect(t, report, "\n**Health Grade**: "+want+" (from the issues)\n")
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
		{"weak and far, of a volatile target", store, coupling.Call, coupling.HighVolatility, "1 (100%)"},
		{"weak and near, of a volatile target", tax, coupling.Call, coupling.HighVolatility, "1 (100%)"},
		{"strong and far, of a stable target", store, coupling.Linkname, coupling.LowVolatility, "1 (100%)"},
		{"at the middle of the scale", store, coupling.VariableWrite, coupling.MediumVolatility, "0 (0%)"},
		{"strong and far, of a volatility that is not known", store, coupling.Linkname, coupling.UnknownVolatility, "0 (0%)"},
		{"strong and near, of a volatility that is not known", tax, coupling.Linkname, coupling.UnknownVolatility, "1 (100%)"},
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

func TestTheBalancedCouplingsAreNeverSaidToBeAllWhenOneIsNot(t *testing.T) {
	project := coupling.NewProject(module)
	refer(project, in("internal/order"), in("internal/store"), coupling.Linkname)
	for i := range 245 {
		refer(project, in("internal/order"), in(fmt.Sprintf("internal/p%d", i)), coupling.Call)
	}

	expect(t, reportOf(project), "\n| Balanced | 245 (>99%) |\n")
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
		{slices.Concat(issuesOf(balance.High, 1), diagnosticsOf(balance.High, balance.Medium)), action +
			"- 🟠 **2 High** priority issues should be addressed soon\n" +
			"- 🟡 1 Medium priority issue to review\n" +
			"- Of these, 2 are diagnostics: places to look into, and no verdict.\n"},
		{diagnosticsOf(balance.High), "\n**ℹ️ Review Suggested**: 1 issue to consider. " +
			"Of these, 1 is a diagnostic: a place to look into, and no verdict.\n"},
		{issuesOf(balance.Low, 1), "\n**✅ Good Health**: No significant coupling issues detected.\n"},
		{nil, "\n**✅ Good Health**: No significant coupling issues detected.\n"},
	} {
		expect(t, Report{Summary: Summary{Project: coupling.NewProject(module), Report: balance.Report{Issues: test.issues}}}, test.want)
	}
}

func TestThePrioritiesSayWhatIsWrongWhyItMattersAndWhatToDo(t *testing.T) {
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	issues := []balance.Issue{
		{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store, Score: 0.25,
			Description: "It writes the variable Limit.", Action: "Offer a function."},
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: store, Target: "130 functions, 12 types", Score: 0.5,
			Description: "It is large.", Action: "Split it."},
		{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: store, Target: store, Score: 0.5,
			Description: "It changes.", Action: "Separate it."},
	}

	expect(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issues}}}, backquoted(`
## 🔧 Refactoring Priorities

### Immediate Actions

**1. 🟠 './internal/order' → './internal/store'**

- **Issue**: Cascading Change Risk - It writes the variable Limit.
- **Why**: `+balance.CascadingChangeRisk.Why()+`
- **Action**: Offer a function.
- **Balance Score**: 0.25

**2. 🟡 './internal/store' → '130 functions, 12 types'**

- **Issue**: God Package - It is large.
- **Why**: `+balance.GodPackage.Why()+`
- **Action**: Split it.
- **Balance Score**: 0.50

**3. 🟡 './internal/store'**

- **Issue**: Accidental Volatility - It changes.
- **Why**: `+balance.AccidentalVolatility.Why()+` This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.
- **Action**: Separate it.
- **Balance Score**: 0.50
`))
}

func TestThePrioritiesAreTheFirstFiveIssuesThatAreNotLow(t *testing.T) {
	for _, test := range []struct {
		issues []balance.Issue
		want   int
	}{
		{slices.Concat(issuesOf(balance.High, 2), issuesOf(balance.Medium, 4)), 5},
		{slices.Concat(issuesOf(balance.High, 1), issuesOf(balance.Medium, 1), issuesOf(balance.Low, 4)), 2},
	} {
		got := written(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: test.issues}}})

		if count := strings.Count(got, "- **Balance Score**: "); count != test.want {
			t.Errorf("the report has %d priorities, want %d:\n%s", count, test.want, got)
		}
	}
}

func TestThePrioritiesAreHeadedByTheWorstSeverityThatCountsForTheGrade(t *testing.T) {
	for _, test := range []struct {
		issues []balance.Issue
		want   string
	}{
		{slices.Concat(issuesOf(balance.Critical, 1), issuesOf(balance.Medium, 1)), "Immediate Actions\n\n**1."},
		{slices.Concat(issuesOf(balance.High, 1), issuesOf(balance.Medium, 1)), "Immediate Actions\n\n**1."},
		{slices.Concat(issuesOf(balance.High, 1), diagnosticsOf(balance.High)), "Immediate Actions\n\n**1."},
		{slices.Concat(diagnosticsOf(balance.High), issuesOf(balance.Medium, 1)), "To Review\n\n**1."},
		{slices.Concat(issuesOf(balance.Medium, 1), issuesOf(balance.Low, 1)), "To Review\n\n**1."},
		{issuesOf(balance.Low, 2), "To Review\n\nNo issue above Low is listed, so nothing here asks for action.\n"},
		{nil, "To Review\n\nNo issue above Low is listed, so nothing here asks for action.\n"},
	} {
		expect(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: test.issues}}},
			"\n## 🔧 Refactoring Priorities\n\n### "+test.want)
	}
}

func TestTheNamesInADescriptionAreNotReadAsMarksOfMarkdown(t *testing.T) {
	issue := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.High,
		Description: "It converts *order.Line and *order.Tax.", Action: "Look at <T>."}

	got := written(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: []balance.Issue{issue}}}})

	for _, want := range []string{`Hidden Coupling - It converts \*order.Line and \*order.Tax.`, `- **Action**: Look at \<T>.`} {
		if !strings.Contains(got, want) {
			t.Errorf("the report is\n%s\nwant in it\n%s", got, want)
		}
	}
}

func TestWhatWasNotLookedAtClosesTheReport(t *testing.T) {
	unseen := manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams are not known."}, {Name: "timing", Description: "Nor is time."}},
		Notes:      []manifest.Note{{Name: "lost", Text: `2 patterns (a/** and b/\*) selected nothing.`}, {Name: "cut", Text: "The history is cut."}},
	}
	clean := manifest.Manifest{BlindSpots: unseen.BlindSpots}
	const notes = "Run-specific notes:\n\n- 2 patterns (a/\\*\\* and b/\\\\\\*) selected nothing.\n- The history is cut.\n\n"
	const pointer = "ℹ 2 structural blind spots not analyzed — see --blind-spots.\n"
	const inFull = "Structural blind spots:\n\n- **teams**: Teams are not known.\n- **timing**: Nor is time.\n"
	for _, test := range []struct {
		manifest manifest.Manifest
		inFull   bool
		want     string
	}{
		{unseen, false, notes + pointer},
		{unseen, true, notes + inFull},
		{clean, false, pointer},
		{clean, true, inFull},
	} {
		got := written(t, Report{Summary: Summary{Project: shop(), Manifest: test.manifest, BlindSpots: test.inFull}})

		if want := "\n\n## Not Analyzed (blind spots)\n\n" + test.want; !strings.HasSuffix(got, want) {
			t.Errorf("the report is\n%s\nwant it to end with\n%s", got, want)
		}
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
	return Report{Summary: Summary{Name: "shop", Project: project, Report: balance.NewReport(project, issuesOfShop(project), balance.History{Read: true, Cut: true}, false)}}
}
