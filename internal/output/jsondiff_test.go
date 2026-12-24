package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheDocumentHasWhatChangedFromTheBaselineWithTheEvidenceOfItsTime(t *testing.T) {
	order, store := in("internal/order"), in("internal/store")
	projectWith := func(line int) *coupling.Project {
		project := withPackages(order, store)
		project.AddReference(order, store, coupling.Reference{Kind: coupling.VariableWrite, File: "internal/order/order.go", Line: line, Name: "Limit"})
		return project
	}
	tie := func(kind balance.Kind, severity balance.Severity) balance.Issue {
		return balance.Issue{Kind: kind, Severity: severity, Source: order.ImportPath, Target: store.ImportPath, Score: 0.25}
	}
	hidden := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: in("internal/billing").ImportPath, Target: order.ImportPath}
	document := documentWith(projectWith(48))
	document.Baseline = &Baseline{Project: projectWith(7), CoChanges: togetherInShop, Comparison: balance.Comparison{
		New: []balance.Issue{tie(balance.CascadingChangeRisk, balance.High)}, Worsened: []balance.Change{
			{Issue: tie(balance.CascadingChangeRisk, balance.High), Was: balance.Issue{
				Kind: balance.GlobalComplexity, Severity: balance.Medium, Source: order.ImportPath, Target: store.ImportPath, Score: 0.33333,
			}},
			{Issue: tie(balance.HighEfferentCoupling, balance.High), Was: balance.Issue{
				Kind: balance.HighEfferentCoupling, Severity: balance.High, Score: 0.5, Target: "145 dependencies",
			}},
		},
		Resolved:  []balance.Issue{tie(balance.GlobalComplexity, balance.High), hidden},
		Unchanged: 3, ScoreDelta: -0.01239, Before: balance.GradeB, After: balance.GradeC,
	}}
	document.Manifest, document.Baseline.Manifest = changed().Manifest, changed().Baseline.Manifest
	const (
		of       = `"source":"example.com/shop/internal/order","target":"example.com/shop/internal/store","description":"","suggestion":"","balance_score":0.25,`
		evidence = `"kind":"VariableWrite","name":"Limit","inferred_strength":"Functional"}]}`
	)

	got := field(t, document, "diff")

	for _, want := range []string{
		`{"new_issues":[{"id":"09943fc028f80a08","issue_type":"Cascading Change Risk","severity":"High",` + of +
			`"counts_for_grade":true,"evidence":[{"file_path":"internal/order/order.go","line":48,` + evidence + `],"resolved_issues":[{`,
		`"issue_type":"Global Complexity","severity":"High",` + of +
			`"counts_for_grade":true,"evidence":[{"file_path":"internal/order/order.go","line":7,` + evidence + `,{`,
		`"evidence":[{"file_a":"internal/billing/invoice.go","file_b":"internal/order/order.go","co_change_count":9,"coupling_ratio":0.75,"is_strong":true}]}],"worsened_issues":[{`,
		`"name":"Limit","inferred_strength":"Functional"}],"baseline":{"id":"ba6e3e62ce73a7c1","issue_type":"Global Complexity","severity":"Medium","balance_score":0.3333}},{`,
		`"issue_type":"High Efferent Coupling","severity":"High","balance_score":0.5,"count":"145 dependencies"}}`,
		`],"unchanged":3,"score_delta":-0.0124,"grade_change":{"baseline":"B","current":"C"},"baseline_notes":[{"area":"b","description":"Only then."}]}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the difference is\n%s\nwant in it\n%s", got, want)
		}
	}
}

func TestTheDocumentOfNoChangeHasEmptyListsAndThatOfNoBaselineHasNoDifference(t *testing.T) {
	document := documentOfShop()
	document.Baseline = &Baseline{Project: analyzed(module), Comparison: balance.Comparison{Before: balance.GradeA, After: balance.GradeA}}

	wantField(t, document, "diff", `{"new_issues":[],"resolved_issues":[],"worsened_issues":[],"unchanged":0,"score_delta":0,"grade_change":{"baseline":"A","current":"A"},"baseline_notes":[]}`)

	document.Baseline = nil
	if text := written(t, document); strings.Contains(text, `"diff"`) {
		t.Errorf("the document with no baseline has a difference:\n%s", text)
	}
}
