package output

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// The panel shows what a program reads in the document of --json, so the parts that both have are the same text.
func TestThePanelHasTheGradeItsReasonTheCountsAndWhatWasNotAnalyzedOfTheDocument(t *testing.T) {
	document := documentOfShop()
	document.Manifest = manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "teams", Description: "Teams <are> not known."}},
		Names:      map[string][]string{"type-errors": {"./a", "./b"}},
		Notes:      []manifest.Note{{Name: "type-errors", Text: "One has errors."}},
	}
	panel := panelFields(t, Panel{Summary: document.Summary, Version: "1.2.3"})

	for _, name := range []string{"analyzer_version", "summary", "grade_rationale", "analysis_manifest"} {
		if want := field(t, document, name); panel[name] != want {
			t.Errorf("the panel has as %s\n%s\nwant that of the document\n%s", name, panel[name], want)
		}
	}
	for name, want := range map[string]string{"schema_version": `1`, "project": `"shop"`, "grade_label": `"Attention needed"`,
		"names_not_analyzed": `{"type-errors":["./a","./b"]}`} {
		if panel[name] != want {
			t.Errorf("the panel has as %s %s, want %s", name, panel[name], want)
		}
	}
}

// The reason of the grade counts what is graded, and the counts have the diagnostics too.
func TestThePanelTellsHowManyIssuesOfEachSeverityAreDiagnostics(t *testing.T) {
	project := analyzed(module)
	report := balance.Report{Issues: []balance.Issue{
		{Kind: balance.HiddenCoupling, Severity: balance.Medium}, {Kind: balance.GlobalComplexity, Severity: balance.Medium},
		{Kind: balance.AccidentalVolatility, Severity: balance.Low}, {Kind: balance.HiddenCoupling, Severity: balance.Low},
	}}

	got := panelFields(t, Panel{Summary: Summary{Project: project, Report: report}})["diagnostics"]

	if want := `{"critical_issues":0,"high_issues":0,"medium_issues":1,"low_issues":2}`; got != want {
		t.Errorf("the diagnostics are %s, want %s", got, want)
	}
}

func TestThePanelTellsOfAPackageWhatIsKnownAndLeavesOutWhatIsNot(t *testing.T) {
	for _, test := range []struct {
		name       string
		volatility coupling.VolatilityEvidence
		want       string
	}{
		{"a subdomain", coupling.VolatilityEvidence{Subdomain: coupling.Core}, `{"level":"High","basis":"Core subdomain"}`},
		{"a history", coupling.VolatilityEvidence{HistoryRead: true, Commits: 9}, `{"level":"Medium","basis":"9 commits"}`},
		{"a history that is cut", coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 1}, `{"basis":"at least 1 commit"}`},
		{"nothing", coupling.VolatilityEvidence{}, `{"basis":"no evidence"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			project, order := analyzed(module), in("internal/order")
			project.AddPackage(order)
			project.Describe(order, coupling.Traits{Directory: directoryOf(order), Functions: 3, Volatility: test.volatility})

			got := panelFields(t, panelOf(project))["packages"]

			want := `[{"path":"internal/order","name":"./internal/order","import_path":"example.com/shop/internal/order",` +
				`"volatility":` + test.want + `,"functions":3,"types":0,"couplings_out":0,"couplings_in":0,"depends_on":[],"depended_on_by":[]}]`
			if got != want {
				t.Errorf("the package is\n%s\nwant\n%s", got, want)
			}
		})
	}
}

func TestAPackageOfThePanelThatWasNotDescribedHasNoNumberOfWhatItDeclares(t *testing.T) {
	project := analyzed(module)
	project.AddPackage(in("internal/order"))

	got := panelFields(t, panelOf(project))["packages"]

	want := `[{"path":"example.com/shop/internal/order","name":"example.com/shop/internal/order","import_path":"example.com/shop/internal/order",` +
		`"volatility":{"basis":"no evidence"},"couplings_out":0,"couplings_in":0,"depends_on":[],"depended_on_by":[]}]`
	if got != want {
		t.Errorf("the package is\n%s\nwant\n%s", got, want)
	}
}

func TestAPackageOfThePanelNamesTheOthersByTheirPlaceInTheList(t *testing.T) {
	order, store, web := in("internal/order"), in("internal/store"), in("internal/web")
	project := analyzed(module)
	for _, pkg := range []coupling.Package{web, store, order} {
		project.AddPackage(pkg)
	}
	refer(project, web, order, coupling.Call)
	refer(project, web, store, coupling.Call)
	refer(project, web, store, coupling.TypeUse)
	refer(project, order, store, coupling.Call)
	refer(project, order, coupling.Package{ImportPath: "net/http"}, coupling.Call)

	got := panelFields(t, panelOf(project))["packages"]

	for _, want := range []string{
		`"couplings_out":1,"couplings_in":1,"depends_on":[1],"depended_on_by":[2]}`,
		`"couplings_out":0,"couplings_in":2,"depends_on":[],"depended_on_by":[0,2]}`,
		`"couplings_out":2,"couplings_in":0,"depends_on":[0,1],"depended_on_by":[]}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the packages are\n%s\nwant them to have\n%s", got, want)
		}
	}
}

func panelOf(project *coupling.Project) Panel {
	return Panel{Summary: documentWith(project).Summary, Version: "1.2.3"}
}

// panelFields is each field of the document of the panel, on one line.
func panelFields(t *testing.T, panel Panel) map[string]string {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(written(t, panel)), &fields); err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for name, value := range fields {
		lines[name] = onOneLine(t, string(value))
	}
	return lines
}

// The configuration may leave a package out, or none of its files may build for the platform.
func TestAPackageOfThePanelThatWasNotReadIsToldAsSuchWhereAnotherUsesIt(t *testing.T) {
	order, tax := in("internal/order"), in("internal/order/tax")
	project := analyzed(module)
	project.AddPackage(order)
	project.Describe(order, coupling.Traits{Directory: directoryOf(order)})
	refer(project, order, tax, coupling.Call)

	fields := panelFields(t, panelOf(project))

	want := `,{"path":"example.com/shop/internal/order/tax","name":"example.com/shop/internal/order/tax","import_path":"example.com/shop/internal/order/tax",` +
		`"not_read":true,"volatility":{"basis":"no evidence"},"couplings_in":1,"depended_on_by":[0]}]`
	if got := fields["packages"]; !strings.Contains(got, `"couplings_out":1,"couplings_in":0,"depends_on":[1],`) || !strings.HasSuffix(got, want) {
		t.Errorf("the packages are\n%s\nwant them to end with\n%s", got, want)
	}
	if !strings.Contains(fields["summary"], `"total_packages":1,`) {
		t.Errorf("the summary is %s, want it to count only the package that was read", fields["summary"])
	}
}
