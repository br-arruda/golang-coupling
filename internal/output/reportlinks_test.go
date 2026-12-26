package output

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// reportsWithNames are of the shop, of a project whose names have what Markdown and a table read as theirs, and of one with a package
// that was not read.
func reportsWithNames() map[string]Report {
	whole := documentOfShop()
	odd := analyzed(module)
	for _, directory := range oddNames {
		pkg := in(directory)
		odd.AddPackage(pkg)
		odd.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg), Functions: 1, Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 40}})
		odd.AddReference(pkg, in("not/read"), coupling.Reference{Kind: coupling.VariableWrite, Name: "Limit", File: directory + "/x.go", Line: 7})
	}
	return map[string]Report{
		"the shop":      {Summary: whole.Summary, Files: 21, CoChanges: whole.CoChanges, All: true},
		"nothing in it": {Summary: documentWith(analyzed(module)).Summary},
		"odd names": {
			Summary: documentWith(odd, issuesOfShop(odd)...).Summary, All: true,
			CoChanges: []balance.CoChange{{FirstFile: "a`b/`x.go", SecondFile: "a\x00b.go", Commits: 3, Ratio: 1}},
		},
	}
}

// eachText gives the parts of all the texts of a document, in their order.
func (d reportDocument) eachText() []reportText {
	var all []reportText
	blocks := func(blocks []reportBlock) {
		for _, block := range blocks {
			all = append(all, block.Text...)
			for _, item := range block.Items {
				all = append(all, item.Text...)
				for _, below := range item.Items {
					all = append(all, below.Text...)
				}
			}
			for _, row := range block.Rows {
				all = append(all, slices.Concat(row...)...)
			}
		}
	}
	blocks(d.Blocks)
	for _, section := range d.Sections {
		blocks(section.Blocks)
	}
	return all
}

func TestTheReportOfThePanelHasTheTextOfTheCommandByteForByte(t *testing.T) {
	for name, report := range reportsWithNames() {
		printed := written(t, report)
		linked := report
		linked.links = reportLinksOf(report.Summary)

		marked := textBetweenMarks(linked.text())

		if got := withoutMarks(marked); got != printed {
			t.Errorf("%s: without its marks the text is\n%q\nwant what the command prints\n%q", name, got, printed)
		}
		if name != "nothing in it" && marked == printed {
			t.Errorf("%s: no name has a mark", name)
		}
		document := PanelReport{report}.document()
		if got, want := textOfDocument(document), textOfDocument(reportDocumentOf(printed)); got != want {
			t.Errorf("%s: the text of the document is\n%q\nwant the one that is read from what the command prints\n%q", name, got, want)
		}
		if text := inJSON(t, document); strings.Contains(text, `\u0000`) {
			t.Errorf("%s: a mark is left in the document\n%s", name, text)
		}
	}
}

func TestEachPackageAndEachIssueThatTheReportNamesLeadsToItsPage(t *testing.T) {
	for name, report := range reportsWithNames() {
		panel := Panel{Summary: report.Summary, CoChanges: report.CoChanges}
		pages, issues := map[string]string{}, map[string]panelIssue{}
		packages := panel.packages()
		for _, pkg := range packages {
			pages[pkg.Name] = pkg.Path
		}
		for _, issue := range panel.issues(packages) {
			issues[issue.ID] = issue
		}
		times := map[string]int{}
		named := 0
		for _, each := range (PanelReport{report}).document().eachText() {
			if path, isPackage := pages[each.Text]; each.Code && isPackage || each.Package != "" {
				named++
				if each.Package != path || !each.Code || each.Issue != "" {
					t.Errorf("%s: the name %q leads to %+v, want the package %q", name, each.Text, each.reportTarget, path)
				}
			}
			if each.Issue == "" {
				continue
			}
			times[each.Issue]++
			if issue, isThere := issues[each.Issue]; !isThere || each.Text == issue.Severity {
				t.Errorf("%s: %q leads to the issue %q, want one of the panel, and never its severity to lead to it", name, each.Text, each.Issue)
			}
		}
		for place, issue := range report.Report.Issues {
			want := 2 // in the triage and under its kind
			if place < report.toldInFull() {
				want++
			}
			if id := identifierOf(issue.Key()); times[id] != want {
				t.Errorf("%s: the issue %d, %+v, has %d links, want %d", name, place, issues[id], times[id], want)
			}
		}
		if (named == 0 || len(times) == 0) != (name == "nothing in it") {
			t.Errorf("%s: %d names and %d issues lead to a page", name, named, len(times))
		}
	}
}

func TestTheEndsOfTheWorstCouplingsLeadToTheirPages(t *testing.T) {
	document := PanelReport{reportsWithNames()["the shop"]}.document()

	var got []reportText
	for _, section := range document.Sections {
		if section.Title == "Worst Balanced Couplings" {
			got = slices.Concat(section.Blocks[1].Rows[0][:2]...)
		}
	}

	first := func(path string) reportText {
		return reportText{Text: "./" + path, Code: true, reportTarget: reportTarget{Package: path}}
	}
	if want := []reportText{first("cmd/shop"), first("internal/store/sql")}; !reflect.DeepEqual(got, want) {
		t.Errorf("the first of the worst couplings is of %s, want %s", inJSON(t, got), inJSON(t, want))
	}
	if text, err := json.Marshal(first("a")); err != nil || string(text) != `{"text":"./a","code":true,"package":"a"}` {
		t.Errorf("a name is written %s (%v)", text, err)
	}
}

// A mark that a text of the project would have is told as a letter, or leads nowhere.
func TestWhatLooksLikeAMarkInATextLeadsNowhere(t *testing.T) {
	target := reportTarget{Package: "a"}
	for text, want := range map[string][]reportText{
		"x \x000\x00`a`\x00\x00 y":      {{Text: "x "}, {Text: "a", Code: true, reportTarget: target}, {Text: " y"}},
		"**\x000\x00a\x00\x00 b**":      {{Text: "a", Bold: true, reportTarget: target}, {Text: " b", Bold: true}},
		"\x007\x00a\x00\x00":            {{Text: "a"}},
		"\x0099999999999999999999\x00a": {{Text: "a"}},
		"`a \x000\x00b\x00\x00`":        {{Text: "a b", Code: true}},
	} {
		if got := textsOf(text, target); !reflect.DeepEqual(got, want) {
			t.Errorf("%q is read as %+v, want %+v", text, got, want)
		}
	}
	if got, want := textBetweenMarks("a\x00b \x000\x00c\x1b\x00\x00"), `a\x00b `+"\x000\x00"+`c\x1b`+"\x00\x00"; got != want {
		t.Errorf("the text is written %q, want %q", got, want)
	}
}

func TestANameWithNoPageIsATextAsAnyOther(t *testing.T) {
	links := reportLinksOf(documentWith(analyzed(module)).Summary)

	for _, sourceOrTarget := range []string{"12 dependencies", "example.com/other", ""} {
		if got := links.toPackage(sourceOrTarget, "`it`"); got != "`it`" {
			t.Errorf("%q is written %q, want no mark", sourceOrTarget, got)
		}
	}
	if got := fmt.Sprint(len(links.targets)); got != "0" {
		t.Errorf("there are %s targets, want none", got)
	}
}

// The words of each shape of line that lead to an issue: they tell it apart from the others of its kind, and are never its severity.
func TestAnIssueIsOpenedByTheWordsThatTellItApart(t *testing.T) {
	project := analyzed(module)
	for _, directory := range []string{"a", "b"} {
		project.AddPackage(in(directory))
	}
	issue := func(kind balance.Kind, severity balance.Severity, source, target, description string) balance.Issue {
		return balance.Issue{Kind: kind, Severity: severity, Source: source, Target: target, Description: description, Action: "Look."}
	}
	a, b := in("a").ImportPath, in("b").ImportPath
	document := PanelReport{Report{Summary: documentWith(project,
		issue(balance.GodPackage, balance.High, a, "145 functions, 39 types", "The package is large (functions: 145/120, types: 39/60). It is so."),
		issue(balance.GlobalComplexity, balance.High, a, b, "Functional coupling: writes the variable X at a/a.go:3 (it is so)."),
		issue(balance.GlobalComplexity, balance.Low, b, a, "Acceptable: writes the variable my_X at b/b_c.go:7 (it is so). And more."),
		issue(balance.PrimitiveObsession, balance.Low, a, "New: 9 of 10 parameters", "The function New at a/a.go:9 has 10 parameters."),
		issue(balance.HighAfferentCoupling, balance.Low, "21 dependents", a, "21 other packages of the project depend on this one."),
		issue(balance.AccidentalVolatility, balance.Low, b, b, "The package is supporting but changed on 12 days (it is so)."),
	).Summary, All: true}}.document()

	got := map[string][]string{}
	section := ""
	for _, each := range document.Sections {
		if each.Level == 2 {
			section = each.Title
		}
		for _, text := range (reportDocument{Blocks: each.Blocks}).eachText() {
			if text.Issue != "" {
				got[section] = append(got[section], text.Text)
			}
		}
	}

	want := map[string][]string{
		"🔧 Refactoring Priorities": {
			"The package is large (functions: 145/120, types: 39/60)", "Functional coupling: writes the variable X at a/a.go:3",
		},
		"Issue Triage": {
			"145 functions, 39 types", "Global Complexity", "Global Complexity", "New: 9 of 10 parameters", "21 dependents", "Accidental Volatility",
		},
		"Issues by Category": {
			"priority 1", "priority 2", "Acceptable: writes the variable my_X at b/b_c.go:7", "New: 9 of 10 parameters", "21 dependents",
			"The package is supporting but changed on 12 days",
		},
	}
	for _, all := range []map[string][]string{got, want} {
		for _, words := range all {
			slices.Sort(words)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the words that lead to an issue are\n%q\nwant\n%q", got, want)
	}
}
