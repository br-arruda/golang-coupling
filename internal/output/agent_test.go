package output

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
)

func TestAnObjectOrAListThatFitsInALineIsWrittenInOne(t *testing.T) {
	type entry struct {
		Name  string   `json:"name"`
		Lines []int    `json:"lines"`
		None  []string `json:"none"`
	}
	long := strings.Repeat("x", widest-20)
	document := struct {
		Empty struct{} `json:"empty"`
		All   []entry  `json:"all"`
	}{All: []entry{{Name: `a "{" [`, Lines: []int{1, 2}, None: []string{}}, {Name: long, Lines: []int{3}}}}

	var text strings.Builder
	if err := writeFolded(&text, document); err != nil {
		t.Fatal(err)
	}

	want := `{
  "empty": {},
  "all": [
    {"name": "a \"{\" [", "lines": [1, 2], "none": []},
    {
      "name": "` + long + `",
      "lines": [3],
      "none": null
    }
  ]
}
`
	if text.String() != want {
		t.Errorf("the document is\n%s\nwant\n%s", text.String(), want)
	}
}

func TestTheIssuesOfAPackageInFocusAreThoseOfItAloneAndThoseWithOtherPackages(t *testing.T) {
	order, store, api := in("internal/order").ImportPath, in("internal/store").ImportPath, in("internal/api").ImportPath
	document := Agent{
		Review: Review{Review: &review.Review{}}, Focus: &review.Focus{Package: review.Package{ImportPath: store}}, Project: shop(),
		Report: balance.Report{Issues: []balance.Issue{
			{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store},
			{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: store, Target: api},
			{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: store, Target: store},
			{Kind: balance.HighAfferentCoupling, Severity: balance.Medium, Source: "31 dependents", Target: store},
			{Kind: balance.GlobalComplexity, Severity: balance.Medium, Source: order, Target: api},
			{Kind: balance.GodPackage, Severity: balance.Low, Source: store, Target: "130 functions, 12 types"},
		}},
	}.issuesInFocus()

	ends := func(list cutList[agentIssue]) (told []string) {
		for _, each := range list.Entries {
			told = append(told, each.Source+" -> "+each.Target)
		}
		return told
	}
	if got, want := ends(document.Itself), []string{"./internal/store -> ./internal/store", "31 dependents -> ./internal/store", "./internal/store -> 130 functions, 12 types"}; !slices.Equal(got, want) {
		t.Errorf("of the package alone are %q, want %q", got, want)
	}
	if got, want := ends(document.Others), []string{"./internal/order -> ./internal/store", "./internal/store -> ./internal/api"}; !slices.Equal(got, want) {
		t.Errorf("with others are %q, want %q", got, want)
	}
}

// Each list has more than its limit, but for the causes, of which there are never as many.
func TestEachListOfAReviewForAnAgentHasItsFirstEntriesAndTheNumberOfTheOthers(t *testing.T) {
	const more = maxAgentEntries + 3
	order, store := in("internal/order"), in("internal/store")
	compared := changed()
	compared.Project = withPackages(order, store)
	for range 5 {
		refer(compared.Project, order, store, coupling.VariableWrite)
	}
	compared.Project.Describe(store, coupling.Traits{Directory: directoryOf(store), Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core}})
	compared.Baseline.Project = withPackages(order, store)
	compared.Baseline.Comparison = balance.Comparison{New: []balance.Issue{
		{Kind: balance.GlobalComplexity, Severity: balance.High, Source: order.ImportPath, Target: store.ImportPath},
	}}
	of := reviewWith(review.Package{})
	of.Issues = &compared
	named := func(prefix string) (all []review.Named) {
		for at := range more {
			all = append(all, review.Named{Directory: "store", Name: fmt.Sprint(prefix, at)})
		}
		return all
	}
	var files []string
	for at := range more {
		file := fmt.Sprintf("f%d.go", at)
		files = append(files, file)
		of.Unknown.Broken = append(of.Unknown.Broken, review.Broken{File: file, Line: at + 1})
		of.Tests.Files = append(of.Tests.Files, review.TestFile{Path: file})
		of.Tests.Without = append(of.Tests.Without, review.Neighbour{Directory: file})
		of.Tests.Unread = append(of.Tests.Unread, review.Neighbour{Directory: file})
	}
	of.Unknown.Structs, of.Unknown.Rearranged, of.Unknown.Tagged, of.Unknown.Promoted = named("S"), named("R"), named("T"), named("P")
	of.Unknown.NotCompared = []review.NotCompared{{Reason: review.NotGo, Files: files}, {Reason: review.Generated, Files: files[:2]}}
	of.Unknown.Unversioned = []review.NotCompared{{Reason: review.Links, Files: files}}

	var document map[string]any
	if err := json.Unmarshal([]byte(written(t, Agent{Review: of})), &document); err != nil {
		t.Fatal(err)
	}

	unknown, tests := document["not_known"].(map[string]any), document["test_candidates"].(map[string]any)
	issue := entriesOf(document["issues"].(map[string]any)["new"])[0].(map[string]any)
	for name, test := range map[string]struct {
		list       any
		count, cut int
		first      string
	}{
		"evidence":         {issue["evidence"], maxAgentReferences, 5 - maxAgentReferences, "VariableWrite"},
		"causes":           {issue["causes"], 2, 0, "other-uses"},
		"structs":          {unknown["structs_with_no_literal_found"], maxAgentEntries, 3, "S0"},
		"rearranged":       {unknown["structs_with_other_order_or_more_fields"], maxAgentEntries, 3, "R0"},
		"tagged":           {unknown["fields_with_another_tag"], maxAgentEntries, 3, "T0"},
		"promoted":         {unknown["new_members_among_embedded_types"], maxAgentEntries, 3, "P0"},
		"broken":           {unknown["files_not_read_whole"], maxAgentEntries, 3, "f0.go"},
		"reasons":          {unknown["files_not_compared"], 2, 0, "not-go"},
		"files of one":     {entriesOf(unknown["files_not_compared"])[0].(map[string]any)["files"], maxFiles, more - maxFiles, "f0.go"},
		"files of another": {entriesOf(unknown["files_not_compared"])[1].(map[string]any)["files"], 2, 0, "f0.go"},
		"unversioned":      {entriesOf(unknown["files_with_no_earlier_version"])[0].(map[string]any)["files"], maxFiles, more - maxFiles, "f0.go"},
		"test files":       {tests["changed_test_files"], maxAgentEntries, 3, "f0.go"},
		"without tests":    {tests["with_no_test_file"], maxAgentEntries, 3, "f0.go"},
		"tests not read":   {tests["with_test_files_not_read"], maxAgentEntries, 3, "f0.go"},
	} {
		entries, cut := entriesOf(test.list), test.list.(map[string]any)["cut"]
		if len(entries) != test.count || cut != float64(test.cut) || !strings.Contains(fmt.Sprint(entries[0]), test.first) {
			t.Errorf("the list of %s has %d entries, says that %v were cut and is\n%v\nwant %d, %d, and %s in the first", name, len(entries), cut, entries, test.count, test.cut, test.first)
		}
	}
}

func entriesOf(list any) []any { return list.(map[string]any)["entries"].([]any) }
