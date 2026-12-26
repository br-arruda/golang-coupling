package output

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/ownership"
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

// many are parts that are more than any list has, each with its place.
func many[T any](of func(at int) T) []T {
	all := make([]T, 50)
	for at := range all {
		all[at] = of(at)
	}
	return all
}

// reviewWithMany has more than its limit in every list that has one, and in each part of these.
func reviewWithMany() Review {
	order, store := in("internal/order"), in("internal/store")
	compared := changed()
	compared.Project = withPackages(order, store)
	for range 50 {
		refer(compared.Project, order, store, coupling.VariableWrite)
	}
	compared.Project.Describe(store, coupling.Traits{Directory: directoryOf(store), Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core}})
	compared.Baseline.Project = compared.Project
	issues := many(func(int) balance.Issue {
		return balance.Issue{Kind: balance.GlobalComplexity, Severity: balance.High, Source: order.ImportPath, Target: store.ImportPath}
	})
	both := many(func(at int) balance.Change { return balance.Change{Issue: issues[at], Was: issues[at]} })
	compared.Baseline.Comparison = balance.Comparison{
		New: issues, Resolved: issues, NotCompared: issues, OfTestSupport: issues, Worsened: both, LessSevere: both,
	}

	directory := func(at int) string { return fmt.Sprintf("p%d", at) }
	near := many(func(at int) review.Neighbour { return inShop(directory(at)) })
	users := many(func(at int) review.User {
		return review.User{Neighbour: near[at], References: make([]review.Reference, 50)}
	})
	packages := many(func(at int) review.Package {
		return review.Package{Directory: directory(at), Dependents: near, Declarations: many(func(at int) review.Declaration {
			declaration := changedWith(review.Removed, fmt.Sprint("N", at), coupling.FunctionDeclaration, review.Uses{Found: users, Left: users})
			declaration.ReachedBy = many(directory)
			return declaration
		})}
	})
	files := many(directory)
	named := many(func(at int) review.Named { return review.Named{Directory: directory(at)} })
	notCompared := many(func(int) review.NotCompared { return review.NotCompared{Files: files} })
	uncompared := many(func(int) review.Uncompared { return review.Uncompared{Files: files} })
	inIssues := many(func(at int) balance.Change { return balance.Change{Issue: issues[at]} })
	ownedBy := review.Owned{Owners: files, Packages: near}
	owners := &ownership.Told{
		ToTell: many(func(int) review.Owned { return ownedBy }), Unknown: files, NotRead: make([]config.NotReadLine, 50),
		Names: many(func(at int) ownership.Name {
			return ownership.Name{Name: fmt.Sprint("N", at), File: packages[0].Declarations[at].File, Owners: files, Uses: many(func(int) ownership.Use { return ownership.Use{Owners: files, Packages: near} })}
		}),
	}
	return Review{Issues: &compared, Owners: owners, Review: &review.Review{
		Name: "shop", Revision: "v1", Commit: commitOfReview, Packages: packages,
		Shared: &review.Shared{Rules: many(func(int) review.SharedRule {
			return review.SharedRule{Verification: files, Touched: near, Others: near, Uncompared: uncompared}
		})},
		Decided: &review.Decided{Told: many(func(int) review.Decision {
			return review.Decision{
				Decision: config.Decision{Rejected: files, Evidence: files}, Changed: near, Fired: []review.Fired{{Packages: near, Issues: inIssues, Crossed: many(func(int) review.Crossed {
					return review.Crossed{Owners: files, Others: many(func(int) review.Owned { return ownedBy })}
				})}},
				Missing:    many(func(int) review.Missing { return review.Missing{Names: files, Issues: issues} }),
				Uncompared: many(func(int) review.Missing { return review.Missing{Names: files} }),
			}
		}), OthersMissing: many(func(int) review.MissingOfOthers {
			return review.MissingOfOthers{Missing: review.Missing{Names: files, Issues: issues}, Decisions: files}
		})},
		Unknown: review.Unknown{
			NotCompared: notCompared, Unversioned: notCompared, Broken: make([]review.Broken, 50),
			Structs: named, Rearranged: named, Tagged: named, Promoted: named,
		},
		Tests: review.TestCandidates{
			Without: near, Unread: near, Files: make([]review.TestFile, 50),
			Packages: many(func(at int) review.Candidate { // each of a module of its own, so that each has a command
				uses := many(func(at int) review.Used { return review.Used{Neighbour: near[at]} })
				return review.Candidate{Neighbour: near[at], Module: directory(at), Changed: true, Uses: uses, Imports: near}
			}),
			Reached: many(func(at int) review.ReachedCandidate {
				names := many(func(at int) review.Used { return review.Used{Neighbour: near[at], Names: many(directory)} })
				asserts := many(func(at int) review.Asserted { return review.Asserted{Used: names[at], By: many(directory)} })
				return review.ReachedCandidate{Candidate: review.Candidate{Neighbour: near[at], Module: directory(at)}, MayUse: names, Asserts: asserts, Steps: 1}
			}),
		},
	}}
}

// The numbers are written here and not taken from the code, so that a limit that is another, or that a list no longer has, is seen.
func TestEachListForAnAgentHasItsLimitAndTheNumberOfWhatItCuts(t *testing.T) {
	const declarations, reachedList, mayUse, asserts = ".declarations", ".may_behave_otherwise", ".uses_a_name_that_may_behave_otherwise", ".packages.asserts_an_interface_with_other_methods"
	tests := map[string]int{
		".packages": 20, ".packages.uses": 3, ".packages.tests_import": 3, ".commands": 20, ".with_no_test_file": 20, ".with_test_files_not_read": 20,
		reachedList + ".packages": 20, reachedList + ".packages" + mayUse: 3, reachedList + ".packages" + mayUse + ".names": 3, reachedList + ".commands": 20,
		reachedList + asserts: 3, reachedList + asserts + ".names": 3, reachedList + asserts + ".by": 3,
	}
	ofPackage := map[string]int{
		".dependents.direct": 20, ".declarations.users": 3, ".declarations.users.references": 2,
		".declarations.left_without_declaration": 3, ".declarations.left_without_declaration.references": 2, ".declarations.reached_by": 3,
		".declarations.owners.owners": 5, ".declarations.owners.uses": 5, ".declarations.owners.uses.owners": 5, ".declarations.owners.uses.packages": 3,
	}
	change := map[string]int{
		".changed_packages": 8, ".changed_packages" + declarations: 10, ".test_candidates.changed_test_files": 20,
		".issues.new": 10, ".issues.worsened": 10, ".issues.resolved": 10, ".issues.not_compared": 10, ".issues.of_test_support": 10,
		".issues.new.evidence": 2, ".issues.worsened.evidence": 2, ".issues.resolved.evidence": 2, ".issues.not_compared.evidence": 2,
		".issues.of_test_support.evidence": 2, ".issues.less_severe": 10, ".issues.less_severe.evidence": 2,
		".not_known.files_not_compared": 20, ".not_known.files_not_compared.files": 5, ".not_known.files_with_no_earlier_version": 20, ".not_known.files_with_no_earlier_version.files": 5,
		".not_known.files_not_read_whole": 20, ".not_known.structs_with_no_literal_found": 20, ".not_known.structs_with_other_order_or_more_fields": 20,
		".not_known.fields_with_another_tag": 20, ".not_known.new_members_among_embedded_types": 20,
	}
	focus := map[string]int{
		".focus" + declarations: 20, ".issues.about_itself": 10, ".issues.with_others": 10, ".issues.with_others.evidence": 2,
	}
	for list, limit := range map[string]int{"": 20, ".verification": 5, ".touched_by": 10, ".not_compared": 10, ".not_compared.files": 5, ".other_packages": 10} {
		change[".declared.rules"+list], focus[".declared.rules"+list] = limit, limit
	}
	for list, limit := range map[string]int{
		"": 20, ".not_checked": 20, ".not_checked.names": 5, ".not_checked.issues": 10, ".came_back_by.packages": 10, ".came_back_by.issues": 10, ".changed_packages": 10,
		".came_back_by.names": 10, ".came_back_by.names.owners": 5, ".came_back_by.names.used_by": 5, ".came_back_by.names.used_by.owners": 5, ".came_back_by.names.used_by.packages": 3,
		".changed_files_not_compared": 20, ".changed_files_not_compared.names": 5,
	} {
		change[".decisions.decisions"+list] = limit
	}
	for list, limit := range map[string]int{"": 20, ".decisions": 10, ".names": 5, ".issues": 10} {
		change[".decisions.others_not_checked"+list] = limit
	}
	for list, limit := range map[string]int{".to_tell": 20, ".to_tell.owners": 5, ".to_tell.packages": 10, ".files_not_known": 20, ".lines_not_read": 20} {
		change[".owners"+list], focus[".owners"+list] = limit, limit
	}
	for _, list := range []string{".declared.rejected_options", ".declared.evidence"} {
		change[".decisions.decisions"+list], focus[".decisions.decisions"+list] = 5, 5
	}
	focus[".decisions.decisions"] = 20
	for list, limit := range tests {
		change[".test_candidates"+list], focus[".test_candidates"+list] = limit, limit
	}
	for list, limit := range ofPackage {
		change[".changed_packages"+list], focus[".focus"+list] = limit, limit
	}

	of := reviewWithMany()
	store, project := in("internal/store").ImportPath, of.Issues.Project
	itself := many(func(int) balance.Issue {
		return balance.Issue{Kind: balance.GodPackage, Source: store, Target: "a count"}
	})
	about := of.Packages[0]
	about.ImportPath = store
	for name, test := range map[string]struct {
		document Agent
		want     map[string]int
	}{
		"a change":           {Agent{Review: of}, change},
		"a package in focus": {Agent{Review: of, Focus: &review.Focus{Package: about, Recorded: &review.Recorded{Decisions: many(func(at int) config.Decision { return of.Decided.Told[at].Decision })}}, Project: project, Report: balance.Report{Issues: slices.Concat(itself, of.Issues.Baseline.Comparison.New)}}, focus},
	} {
		var document any
		if err := json.Unmarshal([]byte(written(t, test.document)), &document); err != nil {
			t.Fatal(err)
		}
		found := map[string]int{}
		eachList("", document, func(list string, entries, cut int) {
			if cut == 0 {
				return // it has all of a list that is short here, which the map below then lacks
			}
			if entries+cut != 50 && !strings.HasSuffix(list, ".evidence") {
				t.Errorf("in %s, %s has %d entries and %d cut, want 50 in all", name, list, entries, cut)
			}
			found[list] = entries
		})
		for list, limit := range test.want {
			if found[list] != limit {
				t.Errorf("in %s, %s has %d entries and the rest cut, want %d", name, list, found[list], limit)
			}
		}
		for list := range found {
			if _, isKnown := test.want[list]; !isKnown {
				t.Errorf("in %s, %s is cut, and no limit is written here for it", name, list)
			}
		}
	}

	// What is above sees only the lists that the two documents have. The types have all that any document may.
	var uncut []string
	listsOfType(t, "", reflect.TypeFor[agentDocument](), func(list string, mayBeCut bool) {
		_, isOfChange := change[list]
		_, isOfFocus := focus[list]
		isNeverCut := slices.Contains(neverCut, list)
		if isNeverCut {
			uncut = append(uncut, list)
		}
		if isLimited := mayBeCut && (isOfChange || isOfFocus); isLimited == isNeverCut {
			t.Errorf("%s is a list of the document (one that may be cut: %t), want its limit above and more than that in the review of this test, or its place among those that are never cut", list, mayBeCut)
		}
	})
	for _, list := range neverCut {
		if !slices.Contains(uncut, list) {
			t.Errorf("%s is among the lists that are never cut, and the document has no such list", list)
		}
	}
}

// neverCut are the lists with no limit, each by its whole place in the document: the sentences of the tool, what was not analyzed, the
// words of a command, which names no more packages than its limit, the causes of an issue, of which there are six kinds, and the evidence of
// an issue of one package, which is one function at most. The triggers of a decision are four, and what bears on every decision is a note.
var neverCut = []string{
	".how_to_read", ".not_known.limits",
	".not_analyzed.notes", ".not_analyzed.notes_of_revision", ".not_analyzed.blind_spots",
	".not_analyzed.notes.names", ".not_analyzed.notes_of_revision.names", ".not_analyzed.blind_spots.names",
	".test_candidates.commands.environment", ".test_candidates.commands.arguments",
	".test_candidates.may_behave_otherwise.notes", ".test_candidates.may_behave_otherwise.commands.environment", ".test_candidates.may_behave_otherwise.commands.arguments",
	".issues.new.causes", ".issues.worsened.causes", ".issues.resolved.causes", ".issues.not_compared.causes",
	".issues.of_test_support.causes", ".issues.less_severe.causes", ".issues.about_itself.causes", ".issues.with_others.causes",
	".issues.about_itself.evidence",
	".decisions.not_checked_for_any", ".decisions.not_checked_for_any.triggers", ".decisions.decisions.checked", ".decisions.decisions.came_back_by",
	".decisions.decisions.not_checked.triggers", ".decisions.others_not_checked.triggers", ".decisions.decisions.declared.review_on",
}

// heldBy are the types of what is in the fields that have any, by the last of their names.
var heldBy = map[string][]reflect.Type{
	"issues":   {reflect.TypeFor[*agentIssues](), reflect.TypeFor[agentIssuesOfPackage]()},
	"evidence": {reflect.TypeFor[referenceDocument](), reflect.TypeFor[functionDocument](), reflect.TypeFor[coChangeDocument]()},
}

func lastOf(list string) string { return list[strings.LastIndex(list, ".")+1:] }

// listsOfType finds the lists that a document of a type may have, as eachList does for one that is written, whether or not anything
// fills them.
func listsOfType(t *testing.T, at string, of reflect.Type, tell func(list string, mayBeCut bool)) {
	t.Helper()
	switch of.Kind() {
	case reflect.Pointer:
		listsOfType(t, at, of.Elem(), tell)
	case reflect.Slice, reflect.Array, reflect.Map:
		tell(at, false)
		listsOfType(t, at, of.Elem(), tell)
	case reflect.Interface:
		if heldBy[lastOf(at)] == nil {
			t.Errorf("%s may have anything, want its types in heldBy", at)
		}
		for _, each := range heldBy[lastOf(at)] {
			listsOfType(t, at, each, tell)
		}
	case reflect.Struct:
		if entries, isThere := of.FieldByName("Entries"); isThere && strings.HasPrefix(of.Name(), "cutList[") {
			tell(at, true)
			listsOfType(t, at, entries.Type.Elem(), tell)
			return
		}
		for field := range of.Fields() {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" && !field.Anonymous {
				t.Errorf("the field %s of %s has no name for the document", field.Name, of)
			}
			listsOfType(t, strings.TrimSuffix(at+"."+name, "."), field.Type, tell)
		}
	}
}

// eachList finds the lists that may be cut in a part of a document, each by the names of the fields that lead to it.
func eachList(at string, part any, tell func(list string, entries, cut int)) {
	switch part := part.(type) {
	case []any:
		for _, each := range part {
			eachList(at, each, tell)
		}
	case map[string]any:
		if entries, isList := part["entries"].([]any); isList {
			tell(at, len(entries), int(part["cut"].(float64)))
			eachList(at, entries, tell)
			return
		}
		for name, each := range part {
			eachList(at+"."+name, each, tell)
		}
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
