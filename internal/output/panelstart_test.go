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
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// startIn is the part of the document of the panel about where to start, with the packages and the identifiers of the issues.
func startIn(t *testing.T, panel Panel) (start panelStart, packages []panelPackage, issues []string) {
	t.Helper()
	fields := panelFields(t, panel)
	var identified []struct{ ID string }
	for name, into := range map[string]any{"start": &start, "packages": &packages, "issues": &identified} {
		if err := json.Unmarshal([]byte(fields[name]), into); err != nil {
			t.Fatalf("%s: %v in %s", name, err, fields[name])
		}
	}
	for _, each := range identified {
		issues = append(issues, each.ID)
	}
	return start, packages, issues
}

func panelOfShop() Panel {
	document := documentOfShop()
	return Panel{Summary: document.Summary, Version: document.Version, CoChanges: document.CoChanges}
}

func TestThePanelRanksThePackagesOfTheHotspotsInTheirOrderWithTheSameWords(t *testing.T) {
	panel := panelOfShop()
	text := written(t, Hotspots{Summary: panel.Summary, Count: 1000})

	start, packages, _ := startIn(t, panel)

	if want := "Low issues and diagnostics do not count for the grade and weigh nothing, so a package with no other issue is not here."; start.Ranking.NotHere != want {
		t.Errorf("of the packages that are not ranked it says %q, want %q", start.Ranking.NotHere, want)
	}
	at := 0
	for i, place := range start.Ranking.Packages {
		pkg := packages[place]
		if pkg.Ranked == nil || pkg.Ranked.Place != i+1 {
			t.Fatalf("the package %d of the ranking is %+v, want its place in it", i+1, pkg)
		}
		line := fmt.Sprintf("#%d %s (%s)\n", pkg.Ranked.Place, pkg.Name, strings.ToLower(pkg.Ranked.Why[:1])+pkg.Ranked.Why[1:])
		found := strings.Index(text[at:], line)
		if found < 0 {
			t.Fatalf("the text is\n%s\nwant after %d in it\n%s", text, at, line)
		}
		at += found
		want := ""
		if others := len(pkg.Issues.Others); others > 0 {
			want = numbered(others, "%d other issue does not count for the grade", "%d other issues do not count for the grade")
		}
		if pkg.Issues.OthersLeftOut != want {
			t.Errorf("of the other issues of the package %d it says %q, want %q", i, pkg.Issues.OthersLeftOut, want)
		}
	}
	if total := strings.Count(text, "\n#"); total != 4 || start.Ranking.Total != total || len(start.Ranking.Packages) != total {
		t.Errorf("%d packages are ranked and %d are listed, want the %d of the text, which are four", start.Ranking.Total, len(start.Ranking.Packages), total)
	}
	words, isAboutEach := strings.CutPrefix(start.Ranking.Review, "What to review: ")
	if !isAboutEach || !strings.Contains(text, "→ Review: "+words+"\n") {
		t.Errorf("what to review is %q, and the text is\n%s", start.Ranking.Review, text)
	}
}

func TestAPackageOfTheRankingLeadsToItsIssuesThoseThatCountApart(t *testing.T) {
	panel := panelOfShop()
	document := HotspotsJSON{Hotspots: Hotspots{Summary: panel.Summary, Count: 1000}}
	var want struct{ Hotspots []hotspotDocument }
	if err := json.Unmarshal([]byte(written(t, document)), &want); err != nil {
		t.Fatal(err)
	}

	start, packages, issues := startIn(t, panel)

	for i, place := range start.Ranking.Packages {
		each := packages[place].Issues
		var counted, others []string
		for _, issue := range want.Hotspots[i].Issues {
			if issue.CountsForGrade {
				counted = append(counted, issue.ID)
			} else {
				others = append(others, issue.ID)
			}
		}
		named := func(places []int) (names []string) {
			for _, place := range places {
				names = append(names, issues[place])
			}
			return names
		}
		if got := named(each.Counted); !slices.Equal(got, counted) {
			t.Errorf("the issues of the package %d that count are %q, want %q", i, got, counted)
		}
		if got := named(each.Others); !slices.Equal(got, others) {
			t.Errorf("the other issues of the package %d are %q, want %q", i, got, others)
		}
	}
}

func TestAPackageThatIsNotRankedHasItsIssuesTooAndOneWithNoneHasNoList(t *testing.T) {
	order, store := in("internal/order"), in("internal/store")
	summary := documentWith(shop(),
		balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: order.ImportPath, Target: store.ImportPath},
		balance.Issue{Kind: balance.GodPackage, Severity: balance.Low, Source: order.ImportPath, Target: "130 functions"},
	).Summary

	_, packages, _ := startIn(t, Panel{Summary: summary})

	want := map[string]*panelIssuesOf{
		order.ImportPath: {Counted: []int{}, Others: []int{0, 1}, OthersLeftOut: "2 issues do not count for the grade"},
		store.ImportPath: {Counted: []int{}, Others: []int{0}, OthersLeftOut: "1 issue does not count for the grade"},
	}
	for _, pkg := range packages {
		if pkg.Ranked != nil || !reflect.DeepEqual(pkg.Issues, want[pkg.ImportPath]) {
			t.Errorf("the package %s has the issues %+v and the place %+v, want %+v and none", pkg.Name, pkg.Issues, pkg.Ranked, want[pkg.ImportPath])
		}
	}
}

func TestARankingWithNoPackageSaysWhyAndNothingOfAnOrder(t *testing.T) {
	low := balance.Issue{Kind: balance.GodPackage, Severity: balance.Low, Source: in("internal/order").ImportPath, Target: "130 functions"}
	for want, issues := range map[string][]balance.Issue{
		"No package is ranked, because no issue counts for the grade: Low issues and diagnostics weigh nothing.": {low},
		"No package is ranked, because no issue was found. " + noFinding:                                         nil,
	} {
		start, _, _ := startIn(t, Panel{Summary: documentWith(shop(), issues...).Summary})

		if got := start.Ranking; got.None != want || got.Order+got.NotHere+got.Review+got.History != "" || got.Packages == nil {
			t.Errorf("the ranking is %+v, want only %q and an empty list", got, want)
		}
	}
}

func TestTheFilesThatChangedTogetherAreThoseOfTheDocumentWithTheWordsOfTheReport(t *testing.T) {
	document := documentOfShop()
	document.CoChanges = append(slices.Clone(document.CoChanges), balance.CoChange{First: in("a"), Second: in("b"), FirstFile: "a/a.go", SecondFile: "b/b.go", Commits: 14, Ratio: 0.28})
	project := withHistory()
	summary := documentWith(project, balance.HiddenCouplings(project, togetherInShop)...).Summary
	var want []coChangeDocument
	if err := json.Unmarshal([]byte(field(t, document, "temporal_couplings")), &want); err != nil {
		t.Fatal(err)
	}
	report := written(t, Report{Summary: summary, CoChanges: document.CoChanges, All: true})

	start, _, issues := startIn(t, Panel{Summary: summary, CoChanges: document.CoChanges})

	together := start.Together
	if len(together.Pairs) != len(want) || *together.Total != len(want) || len(want) != 3 {
		t.Fatalf("the pairs are %+v, want the three of %+v", together, want)
	}
	for i, pair := range together.Pairs {
		if pair.First != want[i].FirstFile || pair.Second != want[i].SecondFile {
			t.Errorf("the pair %d is %+v, want the files of %+v", i, pair, want[i])
		}
		if row := fmt.Sprintf("| `%s` | `%s` | %s | %s |\n", pair.First, pair.Second, pair.Commits, pair.Ratio); !strings.Contains(report, row) {
			t.Errorf("the report is\n%s\nwant in it\n%s", report, row)
		}
	}
	order, itsOther, _ := strings.Cut(together.Lists[0].Order, ". ")
	if !strings.Contains(report, together.About) || !strings.Contains(report, "of "+order+".") || !strings.HasPrefix(order, "3 pairs of files") {
		t.Errorf("the report is\n%s\nwant in it\n%s\nand\n%s", report, together.About, order)
	}
	if want := "That is not the order of the commits together: a pair with more of them may be further down."; itsOther != want {
		t.Errorf("of the other order it says %q, want %q", itsOther, want)
	}
	for i, issue := range []*balance.Issue{&summary.Report.Issues[0], &summary.Report.Issues[1], nil} {
		switch place := together.Pairs[i].Issue; {
		case issue == nil && place != nil:
			t.Errorf("the pair %d leads to the issue %d, want none", i, *place)
		case issue != nil && (place == nil || issues[*place] != identifierOf(issue.Key())):
			t.Errorf("the pair %d is %+v, want it to lead to %+v", i, together.Pairs[i], *issue)
		}
	}
	if want := "2 of the pairs lead to an issue: each is the evidence of a Hidden Coupling, a diagnostic: a place to look into, and no verdict."; together.Issues != want {
		t.Errorf("of the pairs that lead to an issue it says %q, want %q", together.Issues, want)
	}
	last := together.Lists[len(together.Lists)-1]
	if last.Name != "issues" || last.Total != 2 || !slices.Equal(last.Pairs, []int{0, 1}) || !strings.HasPrefix(last.Order, "2 of 3 pairs of files of different packages, from the highest ratio: ") ||
		!strings.HasSuffix(last.Order, " Each is the evidence of a Hidden Coupling, a diagnostic: a place to look into, and no verdict.") {
		t.Errorf("the last list is %+v, want the two pairs that lead to an issue", last)
	}
}

func TestThePairsHaveTheOrderOfTheirCommitsTooInWhichEqualsKeepTheFirst(t *testing.T) {
	pair := func(file string, commits int, ratio float64) balance.CoChange {
		return balance.CoChange{First: in("a"), Second: in("b"), FirstFile: file, SecondFile: "b/b.go", Commits: commits, Ratio: ratio}
	}
	pairs := []balance.CoChange{pair("few", 3, 1), pair("many", 42, 0.4), pair("z", 9, 0.5), pair("same", 9, 0.9), pair("a", 9, 0.5)}
	for range 2 {
		slices.Reverse(pairs)

		start, _, _ := startIn(t, Panel{Summary: documentWith(withHistory()).Summary, CoChanges: pairs})

		var told []string
		for _, list := range start.Together.Lists {
			files := make([]string, len(list.Pairs))
			for i, place := range list.Pairs {
				files[i] = start.Together.Pairs[place].First
			}
			told = append(told, fmt.Sprintf("%s %d: %s", list.Name, list.Total, strings.Join(files, " ")))
		}
		if want := []string{"ratio 5: few same a z many", "commits 5: many same a z few"}; !slices.Equal(told, want) {
			t.Errorf("the lists are %q, want %q", told, want)
		}
		if order, want := start.Together.Lists[1].Order, "5 pairs of files of different packages, from the most commits together and, among equals, from the highest ratio: "+
			"the commits that changed both over those of the file that changed less."; order != want {
			t.Errorf("the second order is told as\n%s\nwant\n%s", order, want)
		}
	}
}

// A sort that is not stable keeps the order of a few, and loses it with more.
func TestManyPairsWithTheSameCommitsStayFromTheHighestRatio(t *testing.T) {
	var pairs []balance.CoChange
	for i := range 60 {
		pairs = append(pairs, balance.CoChange{First: in("a"), Second: in("b"), FirstFile: fmt.Sprintf("a/%02d.go", i), SecondFile: "b/b.go", Commits: 3 + i%2, Ratio: 1 - float64(i)/100})
	}

	start, _, _ := startIn(t, Panel{Summary: documentWith(withHistory()).Summary, CoChanges: pairs})

	var want []int
	for _, first := range []int{1, 0} {
		for i := first; i < len(pairs); i += 2 {
			want = append(want, i)
		}
	}
	if got := start.Together.Lists[1].Pairs; !slices.Equal(got, want) {
		t.Errorf("by their commits the pairs are\n%v\nwant those with 4, and then those with 3, each from the highest ratio\n%v", got, want)
	}
}

func TestASinglePairHasNoOtherOrderAndNoListOfThoseThatLeadToAnIssue(t *testing.T) {
	project := withHistory()
	summary := documentWith(project, balance.HiddenCouplings(project, togetherInShop[:1])...).Summary

	start, _, _ := startIn(t, Panel{Summary: summary, CoChanges: togetherInShop[:1]})

	lists := start.Together.Lists
	if len(lists) != 1 || lists[0].Name != "ratio" || strings.Contains(lists[0].Order, "further down") {
		t.Errorf("the lists are %+v, want only the first order, with nothing of another", lists)
	}
	if want := "It leads to an issue: it is the evidence of a Hidden Coupling, "; !strings.HasPrefix(start.Together.Issues, want) {
		t.Errorf("of the pair that leads to an issue it says %q, want %q", start.Together.Issues, want)
	}
}

func TestWithoutAHistoryThePanelSaysWhyAndWhatToDoAndWhatTheRankingRestsOn(t *testing.T) {
	const evidence = "The history gives no evidence here, so how often the packages changed, and which files changed together, is not known."
	const alone = "The history gives no evidence here, so the order rests on the code alone: the volatility is known only where the project declared it, " +
		"and elsewhere a finding keeps its base severity."
	const base = "Where the volatility is not known, the base severity of a finding that it weighs is its worst case: a volatility only lowers a severity, and only when it is known."
	unread, read := analyzed(module), withHistory()
	unread.AddPackage(in("still"))
	ranked := balance.Issue{Kind: balance.GlobalComplexity, Severity: balance.High, Source: in("still").ImportPath, Target: in("internal/order").ImportPath}
	for _, test := range []struct {
		name          string
		project       *coupling.Project
		facts         manifest.Facts
		none, ranking string
		notes         []string
		remedy        string
	}{
		{"turned off", unread, manifest.Facts{NoHistory: manifest.TurnedOff}, evidence, alone, []string{"it was turned off"}, "without `--no-git`"},
		{"no repository", unread, manifest.Facts{NoHistory: manifest.NoRepository}, evidence, alone, []string{"not in a git repository"}, "analyze a clone"},
		{"git failed", unread, manifest.Facts{NoHistory: manifest.GitFailed, GitWords: "bad object"}, evidence, alone, []string{"git failed (bad object)"}, "correct what git says"},
		{"no git", unread, manifest.Facts{NoHistory: manifest.NoGit}, evidence, alone, []string{"install git to have it read"}, ""},
		{"an old git", unread, manifest.Facts{NoHistory: manifest.OldGit, GitWords: "git 2.30.6 is older than 2.34"}, evidence, alone, []string{"install a newer git to have it read"}, ""},
		{"a partial clone", unread, manifest.Facts{NoHistory: manifest.PartialClone, LackingHistory: "files"}, evidence, alone, []string{"git fetch --refetch"}, ""},
		{"mostly wide", unread, manifest.Facts{MostlyWide: true, WideCommits: 9, CountedCommits: 1, MaxPackages: 8}, evidence, alone, []string{"9 of 10 commits"}, ""},
		{"repositories below", unread, manifest.Facts{}, evidence, alone, nil, "repository of its own"},
		{"nothing together", read, manifest.Facts{}, "No two files of different packages changed together often enough to tell.", "", nil, ""},
		{"a shallow clone", read, manifest.Facts{Edges: 1, WideCommits: 1, CountedCommits: 9, MaxPackages: 8},
			"No two files of different packages changed together often enough to tell.", "at their worst case", []string{"git fetch --unshallow", "1 of 10 commits"}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.facts.Platform = "linux/amd64"
			summary := documentWith(test.project, ranked).Summary
			summary.Manifest = manifest.New(test.facts)

			start, _, _ := startIn(t, Panel{Summary: summary})

			together := start.Together
			if together.None != test.none || together.About != "" || len(together.Lists) > 0 || together.Pairs == nil {
				t.Errorf("what is told of the files is %+v, want only %q", together, test.none)
			}
			if !strings.Contains(start.Ranking.History, test.ranking) || (start.Ranking.History == "") != (test.ranking == "") {
				t.Errorf("the ranking says of the history %q, want %q", start.Ranking.History, test.ranking)
			}
			for _, words := range []string{start.Ranking.Order, start.Ranking.History} {
				if strings.Contains(words, ". ") {
					t.Errorf("before the ranking it says %q, want one sentence", words)
				}
			}
			if said := together.BaseSeverity; said != base && test.none == evidence || said != "" && test.none != evidence {
				t.Errorf("of the base severity it says %q, want %q only where the history is no evidence", said, base)
			}
			if isKnown := together.Total != nil; isKnown != (test.none != evidence) {
				t.Errorf("the number of pairs is told: %t, want it only where the history is evidence", isKnown)
			}
			if len(together.Notes) != len(test.notes) {
				t.Fatalf("the notes are %q, want those with %q", together.Notes, test.notes)
			}
			for i, words := range test.notes {
				if !strings.Contains(together.Notes[i], words) {
					t.Errorf("the note %d is %q, want in it %q", i, together.Notes[i], words)
				}
			}
			if !strings.Contains(together.Remedy, test.remedy) || (together.Remedy == "") != (test.remedy == "") {
				t.Errorf("what to do is %q, want in it %q", together.Remedy, test.remedy)
			}
		})
	}
}
