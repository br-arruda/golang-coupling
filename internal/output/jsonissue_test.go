package output

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestAnIssueOfACouplingHasItsReferencesAsEvidence(t *testing.T) {
	order, store := in("internal/order"), in("internal/store")
	project := analyzed(module)
	for _, reference := range []coupling.Reference{
		{Kind: coupling.VariableWrite, File: "internal/order/order.go", Line: 48, Name: "Limit"},
		{Kind: coupling.FieldRead, File: "internal/order/order.go", Line: 9, Name: "Record.Name"},
		{Kind: coupling.BareImport, File: "internal/order/a.go", Line: 3},
		{Kind: coupling.BareImport, File: "internal/order/b.go", Line: 4, ForEffect: true},
	} {
		project.AddReference(order, store, reference)
	}
	project.AddReference(store, order, coupling.Reference{Kind: coupling.Call, File: "internal/store/store.go", Line: 1, Name: "Of"})
	issue := balance.Issue{
		Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order.ImportPath, Target: store.ImportPath,
		Description: "It writes <1%.", Action: "Do this.", Score: 1.0 / 3,
	}

	wantField(t, documentWith(project, issue), "issues", `[{"id":"09943fc028f80a08","issue_type":"Cascading Change Risk","severity":"High",
		"source":"example.com/shop/internal/order","target":"example.com/shop/internal/store",
		"description":"It writes <1%.","suggestion":"Do this.","balance_score":0.3333,"counts_for_grade":true,"evidence":[
		{"file_path":"internal/order/a.go","line":3,"kind":"BareImport","inferred_strength":"Contract"},
		{"file_path":"internal/order/b.go","line":4,"kind":"BareImport","is_for_effect":true,"inferred_strength":"Contract"},
		{"file_path":"internal/order/order.go","line":9,"kind":"FieldRead","name":"Record.Name","inferred_strength":"Model"},
		{"file_path":"internal/order/order.go","line":48,"kind":"VariableWrite","name":"Limit","inferred_strength":"Functional"}]}]`)
}

func TestAHiddenCouplingHasItsFilesAsEvidence(t *testing.T) {
	issue := balance.Issue{
		Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: in("internal/billing").ImportPath, Target: in("internal/order").ImportPath,
	}
	document := documentWith(analyzed(module), issue)
	const start = `[{"id":"f02d0bc05f8d773e","issue_type":"Hidden Coupling","severity":"Medium",
		"source":"example.com/shop/internal/billing","target":"example.com/shop/internal/order",
		"description":"","suggestion":"","balance_score":0,"counts_for_grade":false,"evidence":[`

	wantField(t, document, "issues", start+`]}]`)
	document.CoChanges = togetherInShop
	wantField(t, document, "issues", start+`{"file_a":"internal/billing/invoice.go","file_b":"internal/order/order.go",
		"co_change_count":9,"coupling_ratio":0.75,"is_strong":true}]}]`)
}

func TestAnIssueAboutAFunctionHasWhereItIsDeclaredAsEvidence(t *testing.T) {
	project := analyzed(module)
	for _, directory := range []string{"internal/order", "internal/store"} {
		project.AddPackage(in(directory))
		project.Describe(in(directory), coupling.Traits{Signatures: []coupling.Signature{
			{Name: "Save", File: directory + "/save.go", Line: 7, Parameters: 3, Basic: 3},
			{Name: "Store.Save", File: directory + "/store.go", Line: 12, Parameters: 4, Basic: 3},
			{Name: "Put", File: directory + "/put.go", Line: 5, Parameters: 4, Basic: 4},
		}})
	}
	document := JSON{Summary: Summary{Project: project, Report: balance.NewReport(project, balance.PrimitiveObsessions(project), balance.History{Read: true, Cut: true}, true)}}

	text := field(t, document, "issues")

	last := 0
	for _, want := range []string{
		`{"file_path":"internal/order/put.go","line":5,"name":"Put"}`,
		`{"file_path":"internal/store/put.go","line":5,"name":"Put"}`,
		`{"file_path":"internal/order/save.go","line":7,"name":"Save"}`,
		`{"file_path":"internal/order/store.go","line":12,"name":"Store.Save"}`,
		`{"file_path":"internal/store/save.go","line":7,"name":"Save"}`,
		`{"file_path":"internal/store/store.go","line":12,"name":"Store.Save"}`,
	} {
		at := strings.Index(text, `"evidence":[`+want+`]}`)
		if at <= last {
			t.Errorf("the issues are\n%s\nwant in them, after the one before it, the evidence %s", text, want)
		}
		last = at
	}
}

func TestAnIssueOfOnePackageHasNoEvidenceAndAnIdentifierWithNoCount(t *testing.T) {
	billing, store := in("internal/billing").ImportPath, in("internal/store").ImportPath
	for _, test := range []struct {
		id     string
		issue  balance.Issue
		counts bool
	}{
		{"c1e462259d3f9fec", balance.Issue{Kind: balance.HighAfferentCoupling, Severity: balance.High, Source: "25 dependents", Target: store}, true},
		{"c1e462259d3f9fec", balance.Issue{Kind: balance.HighAfferentCoupling, Severity: balance.Medium, Source: "24 dependents", Target: store}, true},
		{"2521a402b4ca29b6", balance.Issue{Kind: balance.GodPackage, Severity: balance.Low, Source: store, Target: "130 functions, 12 types"}, false},
		{"ca8dc55c2a996a24", balance.Issue{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: billing, Target: billing}, false},
	} {
		document := documentWith(shop(), test.issue)
		document.CoChanges = togetherInShop

		wantField(t, document, "issues", fmt.Sprintf(`[{"id":%q,"issue_type":%q,"severity":%q,"source":%q,"target":%q,
			"description":"","suggestion":"","balance_score":0,"counts_for_grade":%t,"evidence":[]}]`,
			test.id, test.issue.Kind, test.issue.Severity, test.issue.Source, test.issue.Target, test.counts))
	}
}

func TestTheIssuesAreInTheOrderOfTheReport(t *testing.T) {
	document := documentOfShop()
	text, last := field(t, document, "issues"), 0
	for _, issue := range document.Report.Issues {
		at := strings.Index(text, `"issue_type":"`+string(issue.Kind)+`"`)
		if at <= last {
			t.Errorf("the %s is at %d of the document, want it after the one before it, at %d", issue.Kind, at, last)
		}
		last = at
	}
	wantField(t, documentWith(shop()), "issues", `[]`)
}

func TestTheDocumentHasEveryPairOfFilesThatChangedTogetherInTheOrderOfTheReport(t *testing.T) {
	document := documentWith(shop())
	wantField(t, document, "temporal_couplings", `[]`)

	document.CoChanges = []balance.CoChange{
		{FirstFile: "a/4.go", SecondFile: "b/1.go", Commits: 9, Ratio: 0.4285714},
		{FirstFile: "a/3.go", SecondFile: "b/1.go", Commits: 5, Tied: 2, Ratio: 0.625},
	}
	wantField(t, document, "temporal_couplings", `[
		{"file_a":"a/3.go","file_b":"b/1.go","co_change_count":5,"with_import_count":2,"coupling_ratio":0.625,"is_strong":true},
		{"file_a":"a/4.go","file_b":"b/1.go","co_change_count":9,"coupling_ratio":0.4286,"is_strong":false}]`)

	for range 700 {
		document.CoChanges = append(document.CoChanges, balance.CoChange{FirstFile: "a/x.go", SecondFile: "b/x.go", Commits: 3, Ratio: 1})
	}
	if got := strings.Count(field(t, document, "temporal_couplings"), `"file_a"`); got != 702 {
		t.Errorf("of 702 pairs the document has %d, want all", got)
	}
}

// documentWith is a document with these issues, which are made by hand.
func documentWith(project *coupling.Project, issues ...balance.Issue) JSON {
	return JSON{Summary: Summary{Project: project, Report: balance.Report{Issues: issues}}}
}
