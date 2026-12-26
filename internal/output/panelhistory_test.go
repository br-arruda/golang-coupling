package output

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// commitNamed is the whole name of a commit whose short one is this letter twelve times.
func commitNamed(letter string) string { return strings.Repeat(letter, 40) }

// at is a state of the project at a commit: a grade with its issues, a reason why there is none, or none of the two when it waits.
type at struct {
	letter string
	place  int
	report *balance.Report
	lost   string
}

const (
	cutNote    = "The history starts here; `fetch` the whole of it."
	edgeNote   = "1 commit is at the edge; `fetch` the whole history."
	worstCase  = "1 of 1 high/critical issue(s) at worst case: the whole history would settle this."
	worstOther = "2 of 2 high/critical issue(s) at worst case: the whole history would settle this."
)

// lacking is a report whose grade is what it is for lack of evidence too, with this number of couplings of a volatility that is not known.
func lacking(grade balance.Grade, unknown int, note string) *balance.Report {
	report := graded(grade, "Driven by issues. "+note)
	report.UnknownVolatility, report.Reason.WorstCaseNote = unknown, note
	return report
}

func graded(grade balance.Grade, why string, issues ...balance.Issue) *balance.Report {
	return &balance.Report{Grade: grade, Score: 1, InternalCouplings: 20, Issues: issues, Reason: balance.Reason{Summary: why}}
}

func historyWith(t *testing.T, months int, all ...at) (told panelHistoryDocument) {
	t.Helper()
	if err := json.Unmarshal([]byte(historyText(t, months, all...)), &told); err != nil {
		t.Fatal(err)
	}
	return told
}

func historyText(t *testing.T, months int, all ...at) string {
	t.Helper()
	return historyOfClone(t, months, balance.History{}, nil, all...)
}

// historyOfClone is one whose analyses read this history, with these notes of the series.
func historyOfClone(t *testing.T, months int, read balance.History, notes []manifest.Note, all ...at) string {
	t.Helper()
	made := PanelHistory{Name: "shop", Issues: map[string]IssuesAt{}}
	made.Months, made.Commits, made.Notes = months, 40, notes
	for day, each := range all {
		commit := CommitAt{commitNamed(each.letter), time.Date(2026, time.July, day+1, 12, 0, 0, 0, time.UTC)}
		made.Taken = append(made.Taken, CommitTaken{commit, each.place})
		if each.report != nil {
			project := analyzed(module)
			project.AddPackage(in("a"))
			summary := Summary{Name: "shop", Project: project, Report: *each.report}
			if read.Cut {
				summary.Manifest.Notes = []manifest.Note{{Name: "shallow-history", Text: edgeNote}}
			}
			made.Points = append(made.Points, NewPoint(commit.Commit, commit.Date, summary, read))
			made.Issues[commit.Commit] = NewIssuesAt(summary)
		} else if each.lost != "" {
			made.Skipped = append(made.Skipped, Skipped{commit.Commit, commit.Date, each.lost})
		}
	}
	var text strings.Builder
	if err := made.Write(&text); err != nil {
		t.Fatal(err)
	}
	return text.String()
}

func TestTheHistoryOfThePanelSaysFirstWhetherTheGradeChangedAndWhen(t *testing.T) {
	a, b := graded(balance.GradeA, ""), graded(balance.GradeB, "")
	for _, test := range []struct {
		all     []at
		want    string
		changes []string
	}{
		{[]at{{"a", 0, a, ""}, {"b", 1, a, ""}}, "The grade is A at all 2 commits.", nil},
		{[]at{{"a", 0, b, ""}, {"b", 12, a, ""}, {"c", 13, a, ""}},
			"The grade went from B to A between aaaaaaaaaaaa of 2026-07-01 and bbbbbbbbbbbb of 2026-07-02, with 11 commits between the two that were not analyzed.",
			[]string{"bbbbbbbbbbbb: From B to A between aaaaaaaaaaaa of 2026-07-01 and bbbbbbbbbbbb of 2026-07-02, with 11 commits between the two that were not analyzed"}},
		{[]at{{"a", 0, b, ""}, {"b", 1, a, ""}, {"c", 3, b, ""}}, "The grade changed 2 times, and is B at the newest commit.", []string{
			"cccccccccccc: From A to B between bbbbbbbbbbbb of 2026-07-02 and cccccccccccc of 2026-07-03, with 1 commit between the two that was not analyzed",
			"bbbbbbbbbbbb: From B to A between aaaaaaaaaaaa of 2026-07-01 and bbbbbbbbbbbb of 2026-07-02"}},
		{[]at{{"a", 0, a, ""}, {"b", 1, b, ""}, {"c", 2, graded(balance.GradeC, ""), ""}}, "The grade changed 2 times, and is C at the newest commit.", []string{
			"cccccccccccc: From B to C between bbbbbbbbbbbb of 2026-07-02 and cccccccccccc of 2026-07-03", "bbbbbbbbbbbb: From A to B between aaaaaaaaaaaa of 2026-07-01 and bbbbbbbbbbbb of 2026-07-02"}},
		{[]at{{"a", 0, a, ""}, {"b", 1, nil, "it has no go.mod"}, {"c", 2, a, ""}}, "The grade is A at the 2 commits that could be analyzed.", nil},
		{[]at{{"a", 0, nil, "it has no go.mod"}, {"b", 1, a, ""}}, "The grade is A at the only commit that could be analyzed.", nil},
		{[]at{{"a", 0, nil, "it has no go.mod"}, {"b", 1, nil, "it has no go.mod"}}, "No commit could be analyzed, so nothing is known of the grade.", nil},
		{[]at{{"a", 0, a, ""}}, "There is one commit to show, so there is no change to tell. The grade at it is A.", nil},
		{[]at{{"a", 0, nil, ""}, {"b", 1, nil, ""}}, "No commit was analyzed yet, so nothing is known of the grade.", nil},
		{[]at{{"a", 0, nil, ""}, {"b", 1, nil, ""}, {"c", 2, a, ""}}, "So far, with 1 of 3 commits analyzed, the grade is A at that one.", nil},
		{[]at{{"a", 0, nil, ""}, {"b", 1, a, ""}, {"c", 2, a, ""}}, "So far, with 2 of 3 commits analyzed, the grade is A at each of them.", nil},
		{[]at{{"a", 0, nil, ""}, {"b", 1, nil, "lost"}, {"c", 2, a, ""}}, "So far, with 1 of 3 commits analyzed, the grade is A at the only commit that could be analyzed.", nil},
		{[]at{{"a", 0, b, ""}, {"b", 1, nil, ""}, {"c", 2, a, ""}}, // a person chose the oldest before its turn
			"So far, with 2 of 3 commits analyzed, the grade went from B to A between aaaaaaaaaaaa of 2026-07-01 and cccccccccccc of 2026-07-03, with 1 commit between the two that was not analyzed.",
			[]string{"cccccccccccc: From B to A between aaaaaaaaaaaa of 2026-07-01 and cccccccccccc of 2026-07-03, with 1 commit between the two that was not analyzed"}},
	} {
		told := historyWith(t, 6, test.all...)
		var changes []string
		for _, each := range told.Changes {
			changes = append(changes, each.Short+": "+each.Text)
		}
		if told.Answer != test.want || !slices.Equal(changes, test.changes) {
			t.Errorf("the history of %v says\n%s\n%s\nwant\n%s\n%s", test.all, told.Answer, strings.Join(changes, "\n"), test.want, strings.Join(test.changes, "\n"))
		}
	}
}

func TestAGradeThatIsWhatItIsForLackOfCommitsSaysSoWithTheAnswer(t *testing.T) {
	cut, notes := balance.History{Read: true, Cut: true, Months: 6}, []manifest.Note{{Name: "commits-between-points", Text: "more"}, {Name: "series-cut", Text: cutNote}}
	c, other, a := lacking(balance.GradeC, 5, worstCase), lacking(balance.GradeC, 6, worstOther), graded(balance.GradeA, "")
	d := lacking(balance.GradeD, 5, "")
	few := lacking(balance.GradeB, 0, "Too few.") // its volatility is declared, so that no commit would tell more
	for name, test := range map[string]struct {
		read         balance.History
		notes        []manifest.Note
		all          []at
		want, remedy string
	}{
		"the same reason at each": {cut, notes, []at{{"a", 0, c, ""}, {"b", 1, c, ""}}, "The grade is C at all 2 commits. " + worstCase, cutNote},
		"another at some":         {cut, notes, []at{{"a", 0, c, ""}, {"b", 1, other, ""}}, "The grade is C at all 2 commits. At bbbbbbbbbbbb: " + worstOther, cutNote},
		"only the older": {cut, notes, []at{{"a", 0, c, ""}, {"b", 1, a, ""}},
			"The grade went from C to A between aaaaaaaaaaaa of 2026-07-01 and bbbbbbbbbbbb of 2026-07-02. At aaaaaaaaaaaa: " + worstCase, cutNote},
		"what the newest does not lack": {cut, notes, []at{{"a", 0, lacking(balance.GradeD, 5, worstCase), ""}, {"b", 1, d, ""}}, "The grade is D at all 2 commits. At aaaaaaaaaaaa: " + worstCase, cutNote},
		"so far":                        {cut, notes, []at{{"a", 0, nil, ""}, {"b", 1, c, ""}}, "So far, with 1 of 2 commits analyzed, the grade is C at that one. " + worstCase, cutNote},
		"cut before the first of them":  {cut, nil, []at{{"a", 0, c, ""}, {"b", 1, c, ""}}, "The grade is C at all 2 commits. " + worstCase, edgeNote},
		"a grade that lacks nothing":    {cut, notes, []at{{"a", 0, a, ""}, {"b", 1, a, ""}}, "The grade is A at all 2 commits.", ""},
		"what no commit would tell":     {cut, notes, []at{{"a", 0, few, ""}, {"b", 1, few, ""}}, "The grade is B at all 2 commits.", ""},
		"the whole history":             {balance.History{Read: true, Months: 6}, nil, []at{{"a", 0, c, ""}, {"b", 1, c, ""}}, "The grade is C at all 2 commits.", ""},
		"no history":                    {balance.History{}, nil, []at{{"a", 0, c, ""}, {"b", 1, c, ""}}, "The grade is C at all 2 commits.", ""},
	} {
		var told struct{ Answer, Remedy string }
		if err := json.Unmarshal([]byte(historyOfClone(t, 6, test.read, test.notes, test.all...)), &told); err != nil {
			t.Fatal(err)
		}
		if told.Answer != test.want || told.Remedy != test.remedy {
			t.Errorf("with %s the history says\n%s\n%s\nwant\n%s\n%s", name, told.Answer, told.Remedy, test.want, test.remedy)
		}
	}
}

func TestAMarkWhoseReasonTheAnswerHasSaysOnlyThat(t *testing.T) {
	cut, whole := balance.History{Read: true, Cut: true, Months: 6}, balance.History{Read: true, Months: 6}
	c, other := lacking(balance.GradeC, 5, worstCase), lacking(balance.GradeC, 6, worstOther)
	for name, test := range map[string]struct {
		read balance.History
		all  []at
		want []string // from the newest
	}{
		"the same reason at each":     {cut, []at{{"a", 0, c, ""}, {"b", 1, c, ""}}, []string{saidAbove, saidAbove}},
		"another at the older":        {cut, []at{{"a", 0, other, ""}, {"b", 1, c, ""}}, []string{saidAbove, "* " + worstOther}},
		"an answer that has not said": {whole, []at{{"a", 0, c, ""}, {"b", 1, c, ""}}, []string{"* " + worstCase, "* " + worstCase}},
	} {
		var told struct{ Commits []struct{ Mark string } }
		if err := json.Unmarshal([]byte(historyOfClone(t, 6, test.read, nil, test.all...)), &told); err != nil {
			t.Fatal(err)
		}
		if got := listOf(told.Commits, func(each struct{ Mark string }) string { return each.Mark }); !slices.Equal(got, test.want) {
			t.Errorf("with %s the marks say %q, want %q", name, got, test.want)
		}
	}
}

func TestACommitOfTheHistoryOfThePanelTellsWhatDiffersFromTheOneBefore(t *testing.T) {
	issue := func(severity balance.Severity, target string, score float64) balance.Issue {
		return balance.Issue{Kind: balance.GlobalComplexity, Severity: severity, Source: in("a").ImportPath, Target: target, Score: score}
	}
	god := func(count string, times float64) balance.Issue {
		return balance.Issue{Kind: balance.HighEfferentCoupling, Severity: balance.Medium, Source: in("a").ImportPath, Target: count, TimesLimit: times}
	}
	told := historyWith(t, 6,
		at{"a", 0, graded(balance.GradeB, "One is high.", issue(balance.High, "gone", 0.1), issue(balance.High, "milder", 0.2), issue(balance.Low, "same", 0.5), god("20 dependencies", 1)), ""},
		at{"b", 4, graded(balance.GradeA, "None is high.", issue(balance.Low, "milder", 0.4), issue(balance.Low, "same", 0.5), issue(balance.Low, "come", 0.5), god("25 dependencies", 1.25)), ""},
		at{"c", 5, graded(balance.GradeA, "None is high.", issue(balance.Low, "milder", 0.4), issue(balance.Low, "same", 0.5), issue(balance.Low, "come", 0.5), god("25 dependencies", 1.25)), ""},
	)
	newest, middle, oldest := told.Commits[0], told.Commits[1], told.Commits[2]
	if newest.Short != "cccccccccccc" || newest.Step == nil || len(newest.Step.Numbers) != 0 || newest.Step.Issues != "" || newest.Step.Grade != nil {
		t.Errorf("the newest commit comes first, and says nothing differs; it is %+v with %+v", newest, newest.Step)
	}
	if oldest.Step != nil || !strings.Contains(oldest.NoStep, "none to compare it with") || oldest.Grade != "B" {
		t.Errorf("the oldest is told as %+v", oldest)
	}
	if want := "Balance score 1.000 · 1 package · 20 couplings · 4 issues: 1 Medium, 3 Low"; middle.Numbers != want {
		t.Errorf("the numbers of a commit are %q, want %q", middle.Numbers, want)
	}
	step := middle.Step
	if want := "What differs from aaaaaaaaaaaa, the one before here, with 3 commits between the two"; step.From != want {
		t.Errorf("the step is %q, want %q", step.From, want)
	}
	if want := []string{"High 2 → 0 (-2)", "Low 1 → 3 (+2)"}; !slices.Equal(step.Numbers, want) {
		t.Errorf("the numbers that differ are %q, want %q", step.Numbers, want)
	}
	if want := (panelGradeStep{"The grade went from B to A.", "One is high.", "None is high."}); step.Grade == nil || *step.Grade != want {
		t.Errorf("the grade differs as %+v, want %+v", step.Grade, want)
	}
	if want := "Issues that differ: 1 milder here, 1 only in the one before, 1 worse here, 1 only here"; step.Issues != want {
		t.Errorf("the issues are told as %q, want %q", step.Issues, want)
	}
	var lines []string
	for _, list := range step.Lists {
		for _, each := range list.Issues {
			lines = append(lines, fmt.Sprintf("%s at %s| %s %s → %s (%s)", list.Title, list.Short, each.Severity, each.Source, each.Target, each.Was))
		}
	}
	want := []string{
		"In both, and milder here: 1 at bbbbbbbbbbbb| Low example.com/shop/a → milder (It was High · Score 0.20 → 0.40)",
		"In the one before and not in this list: 1 at aaaaaaaaaaaa| High example.com/shop/a → gone ()",
		"In both, and worse here: 1 at bbbbbbbbbbbb| Medium example.com/shop/a → 25 dependencies (It was 20 dependencies)",
		"In this list and not in the one before: 1 at bbbbbbbbbbbb| Low example.com/shop/a → come ()",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("the issues that differ are\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if id := step.Lists[3].Issues[0].ID; id != identifierOf(issue(balance.Low, "come", 0).Key()) {
		t.Errorf("an issue has the name %s, by which its page does not find it", id)
	}
	if want := []string{"High 2 → 0 (-2)", "Low 1 → 3 (+2)"}; !slices.Equal(told.Whole, want) {
		t.Errorf("from the oldest to the newest %q differ, want %q", told.Whole, want)
	}
}

func TestWhatMovedTheGradeIsTheFirstOfWhatDiffers(t *testing.T) {
	god := func(severity balance.Severity, count string, times float64) balance.Issue {
		return balance.Issue{Kind: balance.GodPackage, Severity: severity, Source: in("a").ImportPath, Target: count, TimesLimit: times}
	}
	other := func(kind balance.Kind, severity balance.Severity, target string) balance.Issue {
		return balance.Issue{Kind: kind, Severity: severity, Source: in("a").ImportPath, Target: target}
	}
	less, more := god(balance.Medium, "240 functions, 39 types", 1), god(balance.High, "280 functions, 39 types", 2)
	low, diagnostic := other(balance.GlobalComplexity, balance.Low, "low"), other(balance.HiddenCoupling, balance.High, "together")
	high, medium := other(balance.GlobalComplexity, balance.High, "high"), other(balance.GlobalComplexity, balance.Medium, "medium")
	b := func(issues ...balance.Issue) *balance.Report { return graded(balance.GradeB, "", issues...) }
	c := func(issues ...balance.Issue) *balance.Report { return graded(balance.GradeC, "", issues...) }
	for name, test := range map[string]struct {
		before, after *balance.Report
		want          []string
	}{
		"one that got worse, among others that count for nothing": {b(less), c(low, diagnostic, more), []string{"In both, and worse here: 280 functions, 39 types", "In this list and not in the one before: low, together"}},
		"a new one above one that got worse":                      {b(god(balance.Low, "100 functions, 39 types", 0.5)), c(less, high), []string{"In this list and not in the one before: high", "In both, and worse here: 240 functions, 39 types"}},
		"two alike":                                               {b(less), c(more, high), []string{"In both, and worse here: 280 functions, 39 types", "In this list and not in the one before: high"}},
		"in a list the worst":                                     {b(), c(low, medium, high), []string{"In this list and not in the one before: high, medium, low"}},
		"a better grade":                                          {c(more, high), b(less, low), []string{"In both, and milder here: 240 functions, 39 types", "In the one before and not in this list: high", "In this list and not in the one before: low"}},
	} {
		step := historyWith(t, 6, at{"a", 0, test.before, ""}, at{"b", 1, test.after, ""}).Commits[0].Step
		got := listOf(step.Lists, func(list panelIssuesOnly) string {
			title, _, _ := strings.Cut(list.Title, ":")
			return title + ": " + strings.Join(listOf(list.Issues, func(each panelIssueName) string { return each.Target }), ", ")
		})
		if !slices.Equal(got, test.want) {
			t.Errorf("with %s the lists are\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(test.want, "\n"))
		}
	}
}

func TestTheMarkOfAGradeIsToldByTheReasonOfItsOwnPoint(t *testing.T) {
	few, worst, a := lacking(balance.GradeB, 0, "Too few."), lacking(balance.GradeC, 5, worstCase), graded(balance.GradeA, "")
	told := historyWith(t, 6, at{"a", 0, few, ""}, at{"b", 1, few, ""}, at{"c", 2, worst, ""}, at{"d", 3, worst, ""}, at{"e", 4, a, ""})
	var marks []string
	for _, each := range told.Commits {
		marks = append(marks, each.Grade+" "+each.Mark)
	}
	if want := []string{"A ", "C* * " + worstCase, "C* ", "B* * Too few.", "B* * Too few."}; !slices.Equal(marks, want) {
		t.Errorf("the marks are told as\n%s\nwant\n%s", strings.Join(marks, "\n"), strings.Join(want, "\n"))
	}
	if moved := told.Commits[2].Step.Grade; moved == nil || !strings.HasSuffix(moved.Is, worstCase) {
		t.Errorf("where the grade changed too, its reason is %+v", moved)
	}
	if strings.Contains(strings.Join(told.Legend, " "), "at best") {
		t.Errorf("the legend is %q", told.Legend)
	}
}

func TestACommitIsComparedOnlyWithTheOneThatComesBeforeItInTheHistory(t *testing.T) {
	a := graded(balance.GradeA, "")
	told := historyWith(t, 6, at{"a", 0, a, ""}, at{"b", 1, nil, ""}, at{"c", 2, a, ""}, at{"d", 3, nil, "it has no `go.mod`"}, at{"e", 4, a, ""})
	if step := told.Commits[0].Step; step == nil || !strings.HasPrefix(step.From, "What differs from cccccccccccc, the one before here, with 1 commit") {
		t.Errorf("past a commit that could not be analyzed the step is %+v", step)
	}
	if lost := told.Commits[1]; lost.Why == "" || lost.Step != nil || lost.NoStep != "" || lost.Grade != "" {
		t.Errorf("a commit that could not be analyzed is %+v", lost)
	}
	if early := told.Commits[2]; early.Step != nil || !strings.Contains(early.NoStep, "once that one is analyzed") {
		t.Errorf("with the one before to come a commit says %+v", early)
	}
	if told.Whole != nil {
		t.Errorf("before all are there the whole is %q", told.Whole)
	}
	none := historyWith(t, 6, at{"a", 0, nil, "lost"}, at{"b", 1, a, ""})
	if !strings.Contains(none.Commits[0].NoStep, "None of the commits before it here could be analyzed") {
		t.Errorf("with none before that could be analyzed a commit says %q", none.Commits[0].NoStep)
	}
}

func TestTheHistoryOfThePanelSaysWhatItsCommitsAndNumbersAreBeforeThereIsAPoint(t *testing.T) {
	made := PanelHistory{Name: "shop", Taken: []CommitTaken{{CommitAt{commitNamed("a"), time.Now()}, 0}}}
	made.Months, made.Commits, made.Notes = 6, 40, []manifest.Note{{Name: "series-cut", Text: "It is shallow."}}
	var text strings.Builder
	if err := made.Write(&text); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"about":["1 of 40 commits of the branch in the last 6 months`, `"legend":["Couplings are those between packages`, `"area":"series-cut"`, `"changes":[]`} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("the history has no %s in\n%s", want, text.String())
		}
	}
	if strings.Contains(text.String(), `"series"`) {
		t.Error("there is a series with no point")
	}
}

// The pages are tested with what the server gives, and not with what somebody wrote that it gives. After a change that is wanted:
//
//	go test ./internal/output -run TestThePageOfTheHistoryIsTestedWithWhatThePanelIsGiven -write-answers
func TestThePageOfTheHistoryIsTestedWithWhatThePanelIsGiven(t *testing.T) {
	const name = "../web/testdata/histories.json"
	issue := func(severity balance.Severity, target string) balance.Issue {
		return balance.Issue{Kind: balance.GlobalComplexity, Severity: severity, Source: in("a").ImportPath, Target: target, Score: 0.5}
	}
	many := []balance.Issue{issue(balance.High, "gone")}
	for i := range 23 {
		many = append(many, issue(balance.Low, fmt.Sprintf("many/%02d", i)))
	}
	b := graded(balance.GradeB, "Driven by 1 high issue(s), of `a`.", many...)
	a := graded(balance.GradeA, "No graded coupling issues.", issue(balance.Low, "come"))
	more := graded(balance.GradeA, "No graded coupling issues.", issue(balance.Medium, "come"), issue(balance.Low, "other"))
	answers := map[string]json.RawMessage{}
	for title, all := range map[string][]at{
		"whole":   {{"a", 0, b, ""}, {"b", 11, a, ""}, {"c", 12, more, ""}, {"d", 14, more, ""}},
		"part":    {{"a", 0, nil, ""}, {"b", 11, nil, ""}, {"c", 12, more, ""}, {"d", 14, more, ""}},
		"further": {{"a", 0, nil, ""}, {"b", 11, a, ""}, {"c", 12, more, ""}, {"d", 14, more, ""}},
		"none":    {{"a", 0, nil, ""}, {"b", 11, nil, ""}, {"c", 12, nil, ""}, {"d", 14, nil, ""}},
		"lost":    {{"a", 0, a, ""}, {"b", 1, nil, "the directory internal/shop did not exist"}, {"c", 2, a, ""}},
		"twice":   {{"a", 0, a, ""}, {"b", 1, b, ""}, {"c", 2, a, ""}},
		"one":     {{"a", 0, a, ""}},
	} {
		answers[title] = json.RawMessage(historyText(t, 6, all...))
	}
	short := lacking(balance.GradeC, 20, worstCase)
	for title, all := range map[string][]at{"cut": {{"a", 0, short, ""}, {"b", 1, short, ""}}, "cut, in part": {{"a", 0, nil, ""}, {"b", 1, short, ""}}, "cut, to come": {{"a", 0, nil, ""}, {"b", 1, nil, ""}}} {
		answers[title] = json.RawMessage(historyOfClone(t, 6, balance.History{Read: true, Cut: true, Months: 6}, []manifest.Note{{Name: "series-cut", Text: cutNote}, {Name: "commits-between-points", Text: "More commits."}}, all...))
	}
	want, err := json.MarshalIndent(answers, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *writeAnswers {
		if err := os.WriteFile(name, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s is not what the panel is given", name)
	}
}
