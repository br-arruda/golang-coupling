package output

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheIssuesOfThePanelAreThoseOfTheDocumentInItsOrder(t *testing.T) {
	document := documentOfShop()

	got := issuesOfPanel(t, Panel{Summary: document.Summary, CoChanges: document.CoChanges})

	var want []panelIssue
	if err := json.Unmarshal([]byte(field(t, document, "issues")), &want); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || len(got) == 0 {
		t.Fatalf("the panel has %d issues, want the %d of the document", len(got), len(want))
	}
	for i, issue := range got {
		if of := want[i]; issue.ID != of.ID || issue.Kind != of.Kind || issue.Severity != of.Severity || issue.Description != of.Description ||
			issue.Action != of.Action || issue.CountsForGrade != of.CountsForGrade {
			t.Errorf("the issue %d is\n%+v\nwant what the document has of it\n%+v", i, issue, of)
		}
		if isDiagnostic := issue.Kind.Diagnostic(); issue.Diagnostic != isDiagnostic {
			t.Errorf("the %s is told as a diagnostic: %t, want %t", issue.Kind, issue.Diagnostic, isDiagnostic)
		}
	}
}

func TestAnIssueOfThePanelNamesItsPackagesAsTheReportDoesAndLeadsToThem(t *testing.T) {
	order, store := in("internal/order"), in("internal/store")
	project := analyzed(module)
	for _, pkg := range []coupling.Package{order, store} {
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
	}
	document := documentWith(project,
		balance.Issue{Kind: balance.GlobalComplexity, Severity: balance.Medium, Source: order.ImportPath, Target: store.ImportPath},
		balance.Issue{Kind: balance.HighAfferentCoupling, Severity: balance.Medium, Source: "25 dependents", Target: store.ImportPath},
	)

	got := issuesOfPanel(t, Panel{Summary: document.Summary})

	if first := got[0]; first.Source != "./internal/order" || first.Target != "./internal/store" || *first.SourcePackage != 0 || *first.TargetPackage != 1 {
		t.Errorf("the issue is %+v, want the names of its packages and their places", first)
	}
	if second := got[1]; second.Source != "25 dependents" || second.SourcePackage != nil || *second.TargetPackage != 1 {
		t.Errorf("the issue is %+v, want the count to lead to no package", second)
	}
}

func TestTheEvidenceOfACouplingHasItsStrongestReferencesFirstInWords(t *testing.T) {
	order, store := in("internal/order"), in("internal/store")
	project := analyzed(module)
	for line, kind := range []coupling.Kind{coupling.Call, coupling.FieldRead, coupling.VariableWrite, coupling.BareImport, coupling.UnsafeConversion, coupling.VariableWrite} {
		name := "Limit"
		if kind == coupling.BareImport {
			name = ""
		}
		project.AddReference(order, store, coupling.Reference{Kind: kind, File: "internal/order/order.go", Line: line + 1, Name: name})
	}
	issue := balance.Issue{Kind: balance.GlobalComplexity, Source: order.ImportPath, Target: store.ImportPath}

	wantEvidence(t, Panel{Summary: documentWith(project, issue).Summary}, `[
		{"file":"internal/order/order.go","line":5,"what":"a conversion through unsafe of Limit"},
		{"file":"internal/order/order.go","line":3,"what":"writes the variable Limit"},
		{"file":"internal/order/order.go","line":6,"what":"writes the variable Limit"},
		{"file":"internal/order/order.go","line":2,"what":"reads the field Limit"},
		{"file":"internal/order/order.go","line":1,"what":"calls Limit"},
		{"file":"internal/order/order.go","line":4,"what":"imports the package; which names of it the file uses is not known"}]`)
}

// Of the two imports that give a reference with no name, only one is known to use none.
func TestAnImportSaysThatItUsesNoNameOnlyWhenThatIsKnown(t *testing.T) {
	for isForEffect, want := range map[bool]string{
		true:  "imports the package only for its effect, by no name",
		false: "imports the package; which names of it the file uses is not known",
	} {
		if got := inWords(coupling.Reference{Kind: coupling.BareImport, ForEffect: isForEffect}); got != want {
			t.Errorf("an import that is for its effect (%t) is told as %q, want %q", isForEffect, got, want)
		}
	}
}

// The description names one reference, and its place has the words that the panel has for it.
func TestTheEvidenceHasTheWordsOfTheDescription(t *testing.T) {
	store := in("internal/store")
	for _, kind := range []coupling.Kind{coupling.VariableWrite, coupling.Linkname, coupling.UnsafeConversion} {
		project := analyzed(module)
		refer(project, in("cmd/shop"), store, kind)
		issues := balance.StrongCouplings(project)
		if len(issues) == 0 {
			t.Fatalf("a %s makes no issue", kind)
		}

		got := issuesOfPanel(t, Panel{Summary: documentWith(project, issues...).Summary})[0]

		if what := got.Evidence[0].What; !strings.Contains(got.Description, what+" at cmd/shop/file.go:7") {
			t.Errorf("the evidence says %q, and the description is %q", what, got.Description)
		}
	}
}

func TestEveryKindOfReferenceHasItsWords(t *testing.T) {
	for _, kind := range []coupling.Kind{
		coupling.Call, coupling.TypeUse, coupling.ConstantUse, coupling.FunctionValue, coupling.VariableRead, coupling.InterfaceEmbedding,
		coupling.BareImport, coupling.FieldRead, coupling.FieldWrite, coupling.FieldAddress, coupling.LiteralField, coupling.StructEmbedding,
		coupling.StructDefinition, coupling.VariableWrite, coupling.Linkname, coupling.UnsafeConversion,
	} {
		if words := inWords(coupling.Reference{Kind: kind, Name: "Name"}); strings.HasPrefix(words, " ") {
			t.Errorf("a %s has no words: %q", kind, words)
		}
	}
}

func TestAnIssueOfTooManyCouplingsHasTheStrongestReferenceOfEach(t *testing.T) {
	order, store, web := in("internal/order"), in("internal/store"), in("internal/web")
	project := analyzed(module)
	for _, pkg := range []coupling.Package{order, store, web} {
		project.AddPackage(pkg)
	}
	for _, reference := range []struct {
		from, to coupling.Package
		kind     coupling.Kind
		line     int
	}{
		{order, store, coupling.Call, 3}, {web, store, coupling.Call, 5}, {web, store, coupling.FieldRead, 9}, {web, order, coupling.Call, 7},
	} {
		file := strings.TrimPrefix(reference.from.ImportPath, module+"/") + "/a.go"
		project.AddReference(reference.from, reference.to, coupling.Reference{Kind: reference.kind, File: file, Line: reference.line, Name: "Of"})
	}

	wantEvidence(t, Panel{Summary: documentWith(project, balance.Issue{Kind: balance.HighAfferentCoupling, Source: "2 dependents", Target: store.ImportPath}).Summary}, `[
		{"file":"internal/web/a.go","line":9,"what":"reads the field Of","package":2,"references":2},
		{"file":"internal/order/a.go","line":3,"what":"calls Of","package":0,"references":1}]`)
	wantEvidence(t, Panel{Summary: documentWith(project, balance.Issue{Kind: balance.HighEfferentCoupling, Source: web.ImportPath, Target: "2 dependencies"}).Summary}, `[
		{"file":"internal/web/a.go","line":9,"what":"reads the field Of","package":1,"references":2},
		{"file":"internal/web/a.go","line":7,"what":"calls Of","package":0,"references":1}]`)
}

func TestALargePackageHasAsEvidenceWhatItsSizeCounts(t *testing.T) {
	project, store := analyzed(module), in("internal/store")
	project.AddPackage(store)
	project.Count(store, []coupling.Declaration{
		{Name: "New", Kind: coupling.FunctionDeclaration, File: "internal/store/a.go", Line: 3},
		{Name: "Item", Kind: coupling.TypeDeclaration, File: "internal/store/b.go", Line: 4},
		{Name: "open", Kind: coupling.FunctionDeclaration, File: "internal/store/b.go", Line: 9},
	})

	wantEvidence(t, Panel{Summary: documentWith(project, balance.Issue{Kind: balance.GodPackage, Source: store.ImportPath, Target: "2 functions, 1 types"}).Summary}, `[
		{"file":"internal/store/b.go","line":4,"what":"declares the type Item"},
		{"file":"internal/store/b.go","line":9,"what":"declares the function open"},
		{"file":"internal/store/a.go","line":3,"what":"declares the function New"}]`)
}

func TestAnIssueAboutAFunctionLeadsToWhereItIsDeclared(t *testing.T) {
	project, store := analyzed(module), in("internal/store")
	project.AddPackage(store)
	project.Describe(store, coupling.Traits{Signatures: []coupling.Signature{{Name: "Store.Put", File: "internal/store/put.go", Line: 5, Parameters: 4, Basic: 4}}})

	wantEvidence(t, Panel{Summary: documentWith(project, balance.PrimitiveObsessions(project)...).Summary},
		`[{"file":"internal/store/put.go","line":5,"what":"declares Store.Put"}]`)
}

func TestTheEvidenceOfTheHistoryHasNoLine(t *testing.T) {
	billing, order := in("internal/billing").ImportPath, in("internal/order").ImportPath
	hidden := documentWith(analyzed(module), balance.Issue{Kind: balance.HiddenCoupling, Source: billing, Target: order})

	wantEvidence(t, Panel{Summary: hidden.Summary, CoChanges: togetherInShop}, `[
		{"file":"internal/billing/invoice.go","what":"changed in 9 commits together with the other"},
		{"file":"internal/order/order.go","what":"changed in 9 commits together with the other"}]`)

	tied := slices.Clone(togetherInShop)
	for i := range tied {
		tied[i].Tied = 1
	}
	wantEvidence(t, Panel{Summary: hidden.Summary, CoChanges: tied}, `[
		{"file":"internal/billing/invoice.go","what":"changed in 9 commits together with the other, 1 of them with an import between the packages"},
		{"file":"internal/order/order.go","what":"changed in 9 commits together with the other, 1 of them with an import between the packages"}]`)
	wantEvidence(t, Panel{Summary: documentWith(analyzed(module), balance.Issue{Kind: balance.AccidentalVolatility, Source: order, Target: order}).Summary}, `[]`)
}

func TestEachKindOfTheIssuesSaysWhyItMattersAndWhatItsEvidenceIs(t *testing.T) {
	kinds := []balance.Kind{
		balance.GlobalComplexity, balance.CascadingChangeRisk, balance.GodPackage, balance.HighEfferentCoupling, balance.HighAfferentCoupling,
		balance.PrimitiveObsession, balance.HiddenCoupling, balance.AccidentalVolatility,
	}
	issues := listOf(kinds, func(kind balance.Kind) balance.Issue { return balance.Issue{Kind: kind} })
	var got map[balance.Kind]struct{ Why, Evidence string }
	if err := json.Unmarshal([]byte(panelFields(t, Panel{Summary: documentWith(analyzed(module), issues...).Summary})["kinds"]), &got); err != nil {
		t.Fatal(err)
	}

	for _, kind := range kinds {
		if got[kind].Why != whyOf(kind) || !strings.HasSuffix(got[kind].Evidence, ".") {
			t.Errorf("the %s has %+v, want why it matters as in the report and what its evidence is", kind, got[kind])
		}
	}
	if none := panelFields(t, panelOf(analyzed(module)))["kinds"]; none != `{}` {
		t.Errorf("with no issue the kinds are %s, want none", none)
	}
}

func issuesOfPanel(t *testing.T, panel Panel) []panelIssue {
	t.Helper()
	var issues []panelIssue
	if err := json.Unmarshal([]byte(panelFields(t, panel)["issues"]), &issues); err != nil {
		t.Fatal(err)
	}
	return issues
}

// wantEvidence compares the evidence of the only issue of the panel.
func wantEvidence(t *testing.T, panel Panel, want string) {
	t.Helper()
	var issues []struct{ Evidence json.RawMessage }
	if err := json.Unmarshal([]byte(panelFields(t, panel)["issues"]), &issues); err != nil || len(issues) != 1 {
		t.Fatalf("the panel has %d issues (error %v), want one", len(issues), err)
	}
	if got, want := string(issues[0].Evidence), onOneLine(t, want); got != want {
		t.Errorf("the evidence is\n%s\nwant\n%s", got, want)
	}
}

func TestThePanelIsTheSameOnEveryRun(t *testing.T) {
	texts := make([]string, 20)
	for i := range texts {
		document := documentOfShop()
		texts[i] = written(t, Panel{Summary: document.Summary, CoChanges: document.CoChanges})
	}
	if strings.Index(texts[0], "\n") != len(texts[0])-1 {
		t.Errorf("the document is\n%s\nwant it on one line", texts[0])
	}
	if len(slices.Compact(texts)) != 1 {
		t.Error("the panel of the same project differs from one run to the next")
	}
}

// The pages show these numbers and words, and count nothing by themselves.
func TestThePanelSaysOfTheIssuesAndOfThoseOfEachSeverityHowManyCountForTheGrade(t *testing.T) {
	of := func(kind balance.Kind, severities ...balance.Severity) []balance.Issue {
		return listOf(severities, func(severity balance.Severity) balance.Issue { return balance.Issue{Kind: kind, Severity: severity} })
	}
	const what = " A diagnostic is a place to look into, and no verdict."
	for name, test := range map[string]struct {
		issues []balance.Issue
		total  string
		want   map[string]string
	}{
		"none": {nil, `0`, map[string]string{}},
		"one that counts": {of(balance.GodPackage, balance.High), `1`,
			map[string]string{"all": "It counts for the grade.", "high": "It counts for the grade."}},
		"all count": {of(balance.GodPackage, balance.Critical, balance.High, balance.High), `3`,
			map[string]string{"all": "The worst first. All 3 count for the grade.", "critical": "It counts for the grade.", "high": "The worst first. All 2 count for the grade."}},
		"a Low one": {of(balance.GodPackage, balance.Low), `1`,
			map[string]string{"all": "0 of 1 count for the grade. Low issues do not.", "low": "0 of 1 count for the grade. Low issues do not."}},
		"with a diagnostic": {append(of(balance.GodPackage, balance.Medium), of(balance.HiddenCoupling, balance.Medium)...), `2`,
			map[string]string{"all": "The worst first. 1 of 2 counts for the grade. Diagnostics do not." + what, "medium": "The worst first. 1 of 2 counts for the grade. Diagnostics do not." + what}},
		"with Low ones and a diagnostic": {append(of(balance.GodPackage, balance.Medium, balance.Medium, balance.Low), of(balance.HiddenCoupling, balance.Low)...), `4`,
			map[string]string{"all": "The worst first. 2 of 4 count for the grade. Low issues and diagnostics do not." + what,
				"medium": "The worst first. All 2 count for the grade.", "low": "The worst first. 0 of 2 count for the grade. Low issues and diagnostics do not." + what}},
	} {
		t.Run(name, func(t *testing.T) {
			fields := panelFields(t, Panel{Summary: Summary{Project: analyzed(module), Report: balance.Report{Issues: test.issues}}})

			var got map[string]string
			if err := json.Unmarshal([]byte(fields["issue_standings"]), &got); err != nil {
				t.Fatal(err)
			}
			if fields["total_issues"] != test.total || !maps.Equal(got, test.want) {
				t.Errorf("there are %s issues, told as\n%q\nwant %s, told as\n%q", fields["total_issues"], got, test.total, test.want)
			}
		})
	}
}

func TestAnIssueOfThePanelSaysWhetherItCountsForTheGradeAndWhyNot(t *testing.T) {
	for want, issue := range map[string]balance.Issue{
		"It counts for the grade.":                       {Kind: balance.GodPackage, Severity: balance.Medium},
		"A Low issue does not count for the grade.":      {Kind: balance.GodPackage, Severity: balance.Low},
		"A diagnostic. It does not count for the grade.": {Kind: balance.HiddenCoupling, Severity: balance.Low},
	} {
		if got := issuesOfPanel(t, Panel{Summary: Summary{Project: analyzed(module), Report: balance.Report{Issues: []balance.Issue{issue}}}})[0].Standing; got != want {
			t.Errorf("the %s %s is told as %q, want %q", issue.Severity, issue.Kind, got, want)
		}
	}
}
