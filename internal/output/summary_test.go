package output

import (
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

const module = "example.com/shop"

func TestTheSummaryStartsWithTheGradeAndTheReasonForIt(t *testing.T) {
	project := coupling.NewProject(module)
	project.AddPackage(in("internal/order"))
	project.AddPackage(in("internal/store"))
	report := balance.Report{Grade: balance.GradeB, Score: 0.816, Reason: balance.Reason{Summary: "Because of that."}}

	got := written(t, Summary{Name: "shop", Project: project, Report: report})

	want := "Balanced Coupling Analysis: shop\n" +
		"━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n" +
		"\n" +
		"Grade: B (from the issues) | Balance Score (mean of the couplings): 0.82/1.00 | Packages: 2\n" +
		"Why this grade: Because of that.\n"
	if !strings.HasPrefix(got, want) {
		t.Errorf("the summary is\n%s\nwant it to start with\n%s", got, want)
	}
}

func TestTheListedIssuesAreCountedBySeverity(t *testing.T) {
	for _, test := range []struct {
		issues []balance.Issue
		want   string
	}{
		{slices.Concat(issuesOf(balance.Critical, 1), issuesOf(balance.High, 2), issuesOf(balance.Medium, 3), issuesOf(balance.Low, 4)),
			"  🔴 Critical: 1 (must fix)\n  🟠 High: 2 (should fix)\n  🟡 Medium: 3\n  ⚪ Low: 4\n"},
		{issuesOf(balance.Medium, 2), "  🟡 Medium: 2\n"},
		{slices.Concat(issuesOf(balance.Medium, 1), diagnosticsOf(balance.Medium), issuesOf(balance.Low, 1)),
			"  🟡 Medium: 2\n  ⚪ Low: 1\n  Of these, 1 is a diagnostic: a place to look into, and no verdict.\n"},
		{diagnosticsOf(balance.High, balance.High, balance.High),
			"  🟠 High: 3\n  Of these, 3 are diagnostics: places to look into, and no verdict.\n"},
		{slices.Concat(issuesOf(balance.High, 1), diagnosticsOf(balance.High)),
			"  🟠 High: 2 (should fix)\n  Of these, 1 is a diagnostic: a place to look into, and no verdict.\n"},
	} {
		summary := Summary{Project: coupling.NewProject(module), Report: balance.Report{Issues: test.issues}}

		expect(t, summary, "\nDetected Issues:\n"+test.want+"\n")
	}
}

func TestTheLowIssuesLeftOutAreCountedWithHowToSeeThem(t *testing.T) {
	const line = "  ⚪ Low: 10 not listed — see --all\n"
	for _, test := range []struct {
		listed []balance.Issue
		want   string
	}{
		{issuesOf(balance.Medium, 1), "\n  🟡 Medium: 1\n" + line},
		{nil, " None above Low\n" + line},
	} {
		summary := Summary{Project: coupling.NewProject(module), Report: balance.Report{Issues: test.listed, LowLeftOut: 10}}

		expect(t, summary, "\nDetected Issues:"+test.want+"\n")
	}
}

func TestWithNoIssueAtAllTheSummarySaysSo(t *testing.T) {
	expect(t, Summary{Project: coupling.NewProject(module)}, "\nDetected Issues: None\n")
}

// The issues of the tests below are made by hand and are only about the form of the text: the detectors do not give them
// all, as a Low hidden coupling or one to a package outside the project.

func TestTheFirstThreeIssuesAreTheTopPriorities(t *testing.T) {
	project := shop()
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	issues := []balance.Issue{
		{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store},
		{Kind: balance.HighAfferentCoupling, Severity: balance.Medium, Source: "25 dependents", Target: store},
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: order, Target: "130 functions, 12 types"},
		{Kind: balance.HiddenCoupling, Severity: balance.Low, Source: order, Target: store},
	}

	expect(t, Summary{Project: project, Report: balance.Report{Issues: issues}}, `
Top Priorities:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [Medium] High Afferent Coupling: 25 dependents → ./internal/store
  - [Medium] God Package: ./internal/order → 130 functions, 12 types

`)
	expect(t, Summary{Project: project, Report: balance.Report{Issues: issues[3:]}}, `
Top Priorities:
  - [Low] Hidden Coupling: ./internal/order → ./internal/store

`)
	if got := written(t, Summary{Project: project}); strings.Contains(got, "Top Priorities") {
		t.Errorf("the summary of a project with no issue has priorities:\n%s", got)
	}
}

func TestAPriorityNamesAPackageAsAPersonReadsIt(t *testing.T) {
	const tools = "example.com/tools"
	root := coupling.Package{ImportPath: module, ModulePath: module}
	for _, test := range []struct {
		name    string
		project *coupling.Project
		want    string
	}{
		{"the root of the module and a package that it does not hold", analyzed(module), ". → net/http"},
		{"a workspace of two modules", analyzed(module, tools), ". → net/http"},
	} {
		test.project.AddPackage(root)
		test.project.Describe(root, coupling.Traits{Directory: directoryOf(root)})
		issue := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.High, Source: module, Target: "net/http"}

		got := written(t, Summary{Project: test.project, Report: balance.Report{Issues: []balance.Issue{issue}}})

		if want := "  - [High] Hidden Coupling: " + test.want + "\n"; !strings.Contains(got, want) {
			t.Errorf("with %s, the summary is\n%s\nwant in it\n%s", test.name, got, want)
		}
	}
}

func TestAPriorityAboutOnePackageNamesItOnce(t *testing.T) {
	order := in("internal/order").ImportPath
	issue := balance.Issue{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: order, Target: order}

	expect(t, Summary{Project: shop(), Report: balance.Report{Issues: []balance.Issue{issue}}},
		"\n  - [Medium] Accidental Volatility: ./internal/order\n")
}

func TestWhatWasNotLookedAtClosesTheSummary(t *testing.T) {
	unseen := manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams are not known."}, {Name: "timing", Description: "Nor is time."}},
		Notes:      []manifest.Note{{Name: "lost", Text: "1 file was lost."}, {Name: "cut", Text: "The history is cut."}},
	}
	clean := manifest.Manifest{BlindSpots: unseen.BlindSpots}
	const notes = "Run-specific notes:\n  - 1 file was lost.\n  - The history is cut.\n"
	const pointer = "ℹ 2 structural blind spots not analyzed — see --blind-spots.\n"
	const inFull = "Structural blind spots:\n  - teams: Teams are not known.\n  - timing: Nor is time.\n"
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
		got := written(t, Summary{Project: shop(), Manifest: test.manifest, BlindSpots: test.inFull})

		if want := "\n\nNot Analyzed (blind spots):\n" + test.want; !strings.HasSuffix(got, want) {
			t.Errorf("the summary is\n%s\nwant it to end with\n%s", got, want)
		}
	}
}

func issuesOf(severity balance.Severity, count int) []balance.Issue {
	return slices.Repeat([]balance.Issue{{Kind: balance.GodPackage, Severity: severity}}, count)
}

func TestAFailureToWriteIsReturned(t *testing.T) {
	full := errors.New("no space left")

	err := Summary{Name: "shop", Project: coupling.NewProject(module)}.Write(brokenWriter{full})

	if !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
}

type brokenWriter struct{ err error }

func (w brokenWriter) Write([]byte) (int, error) { return 0, w.err }

func written(t *testing.T, output interface{ Write(io.Writer) error }) string {
	t.Helper()
	var text strings.Builder
	if err := output.Write(&text); err != nil {
		t.Fatal(err)
	}
	return text.String()
}

// analyzed is a project of these modules that knows its directory.
func analyzed(modules ...string) *coupling.Project {
	project := coupling.NewProject(modules...)
	project.SetRoot(filepath.FromSlash("/src/shop"))
	return project
}

// directoryOf is where a package of the module is, in the directory of the analyzed project.
func directoryOf(pkg coupling.Package) string {
	return filepath.Join(filepath.FromSlash("/src/shop"), filepath.FromSlash(strings.TrimPrefix(pkg.ImportPath, module)))
}

func in(directory string) coupling.Package {
	return coupling.Package{ImportPath: module + "/" + directory, ModulePath: module}
}

// diagnosticsOf gives a different diagnostic for each severity.
func diagnosticsOf(severities ...balance.Severity) []balance.Issue {
	issues := make([]balance.Issue, len(severities))
	for i, severity := range severities {
		issues[i] = balance.Issue{Kind: []balance.Kind{balance.HiddenCoupling, balance.AccidentalVolatility}[i%2], Severity: severity}
	}
	return issues
}
