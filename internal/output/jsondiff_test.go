package output

import (
	"encoding/json"
	"path/filepath"
	"slices"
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
	document.Baseline = &Baseline{Revision: "v1", Commit: "0123456789abcdef0123456789abcdef01234567", Project: projectWith(7), CoChanges: togetherInShop, Comparison: balance.Comparison{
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
		evidence = `"kind":"VariableWrite","name":"Limit","inferred_strength":"Functional"}],"source_name":"./internal/order","target_name":"./internal/store"`
	)

	got := field(t, document, "diff")

	for _, want := range []string{
		`{"baseline":{"revision":"v1","commit":"0123456789abcdef0123456789abcdef01234567"},"new_issues":[{"id":"09943fc028f80a08","issue_type":"Cascading Change Risk","severity":"High",` + of +
			`"counts_for_grade":true,"evidence":[{"file_path":"internal/order/order.go","line":48,` + evidence + `}],"resolved_issues":[{`,
		`"issue_type":"Global Complexity","severity":"High",` + of +
			`"counts_for_grade":true,"evidence":[{"file_path":"internal/order/order.go","line":7,` + evidence + `},{`,
		`"evidence":[{"file_a":"internal/billing/invoice.go","file_b":"internal/order/order.go","co_change_count":9,"coupling_ratio":0.75,"is_strong":true}],"source_name":"example.com/shop/internal/billing","target_name":"./internal/order"}],"worsened_issues":[{`,
		evidence + `,"baseline":{"id":"ba6e3e62ce73a7c1","issue_type":"Global Complexity","severity":"Medium","balance_score":0.3333}},{`,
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
	document.Baseline = &Baseline{Revision: "HEAD", Commit: "01", Project: analyzed(module), Comparison: balance.Comparison{Before: balance.GradeA, After: balance.GradeA}}

	wantField(t, document, "diff", `{"baseline":{"revision":"HEAD","commit":"01"},"new_issues":[],"resolved_issues":[],"worsened_issues":[],"unchanged":0,"score_delta":0,"grade_change":{"baseline":"A","current":"A"},"baseline_notes":[]}`)

	document.Baseline = nil
	if text := written(t, document); strings.Contains(text, `"diff"`) {
		t.Errorf("the document with no baseline has a difference:\n%s", text)
	}
}

func TestEachIssueOfTheDifferenceSaysWhetherItCountsForTheGrade(t *testing.T) {
	issue := func(kind balance.Kind) balance.Issue {
		return balance.Issue{Kind: kind, Severity: balance.High, Source: in("internal/order").ImportPath, Target: in("internal/order").ImportPath}
	}
	both := []balance.Issue{issue(balance.GodPackage), issue(balance.AccidentalVolatility)}
	document := documentWith(analyzed(module))
	document.Baseline = &Baseline{Project: analyzed(module), Comparison: balance.Comparison{
		New: both, Resolved: both, Worsened: []balance.Change{{Issue: both[0], Was: both[0]}, {Issue: both[1], Was: both[1]}},
	}}
	var lists map[string]json.RawMessage
	if err := json.Unmarshal([]byte(field(t, document, "diff")), &lists); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{"new_issues", "resolved_issues", "worsened_issues"} {
		var issues []struct {
			Counts *bool `json:"counts_for_grade"`
		}
		if err := json.Unmarshal(lists[list], &issues); err != nil {
			t.Fatal(err)
		}

		if len(issues) != 2 || issues[0].Counts == nil || !*issues[0].Counts || issues[1].Counts == nil || *issues[1].Counts {
			t.Errorf("the list %s is\n%s\nwant the first of its two issues to count for the grade, and not the diagnostic", list, lists[list])
		}
	}
}

func TestEachIssueOfTheDifferenceIsNamedInTheDocumentAsInTheText(t *testing.T) {
	then, now := analyzed("x"), analyzed("x/v2")
	for project, path := range map[*coupling.Project]string{then: "x", now: "x/v2"} {
		for _, directory := range []string{"", "/store", "/old"} {
			pkg := coupling.Package{ImportPath: path + directory, ModulePath: path}
			project.AddPackage(pkg)
			project.Describe(pkg, coupling.Traits{Directory: filepath.FromSlash("/src/shop" + directory)})
		}
	}
	issue := func(source, target string) balance.Issue {
		return balance.Issue{Kind: balance.GlobalComplexity, Severity: balance.High, Source: source, Target: target}
	}
	document := documentWith(now)
	document.Baseline = &Baseline{Project: then, Comparison: balance.Comparison{
		New:      []balance.Issue{issue("x/v2", "x/v2/store"), issue("25 dependents", "x/v2")},
		Resolved: []balance.Issue{issue("x/old", "x/store")},
		Worsened: []balance.Change{{Issue: issue("x/v2/store", "Save: 4 of 4 parameters"), Was: issue("x/store", "Save: 3 of 4 parameters")}},
	}}
	var got struct {
		New      []shownIssue `json:"new_issues"`
		Resolved []shownIssue `json:"resolved_issues"`
		Worsened []shownIssue `json:"worsened_issues"`
	}
	if err := json.Unmarshal([]byte(field(t, document, "diff")), &got); err != nil {
		t.Fatal(err)
	}

	for _, list := range []struct{ got, want []shownIssue }{
		{got.New, []shownIssue{{"x/v2", "x/v2/store", ".", "./store"}, {"25 dependents", "x/v2", "25 dependents", "."}}},
		{got.Resolved, []shownIssue{{"x/old", "x/store", "./old", "./store"}}},
		{got.Worsened, []shownIssue{{"x/v2/store", "Save: 4 of 4 parameters", "./store", "Save: 4 of 4 parameters"}}},
	} {
		if !slices.Equal(list.got, list.want) {
			t.Errorf("the issues are named %+v, want %+v", list.got, list.want)
		}
	}
}

// shownIssue is what names an issue of the difference in the document.
type shownIssue struct {
	Source string `json:"source"`
	Target string `json:"target"`
	From   string `json:"source_name"`
	To     string `json:"target_name"`
}
