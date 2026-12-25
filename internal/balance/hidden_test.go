package balance

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// filesTogether is a change of a file of the package sales with one of the package billing, in this order.
func filesTogether(ofSales, ofBilling string, commits int, ratio float64) CoChange {
	return CoChange{
		First: appPackage("sales"), FirstFile: "sales/" + ofSales,
		Second: appPackage("billing"), SecondFile: "billing/" + ofBilling,
		Commits: commits, Ratio: ratio,
	}
}

func TestTwoPackagesThatChangeTogetherWithNoReferenceAreAHiddenCoupling(t *testing.T) {
	for _, test := range []struct {
		commits  int
		ratio    float64
		severity Severity // 0 for no finding
		score    float64
	}{
		{2, 1, 0, 0},
		{3, 0.4375, 0, 0},
		{3, 0.5, Medium, 0.5},
		{7, 1, Medium, 0},
		{8, 0.75, Medium, 0.25},
		{8, 0.8, High, 1 - 0.8},
		{20, 1, High, 0},
	} {
		change := filesTogether("price.go", "tax.go", test.commits, test.ratio)
		found := HiddenCouplings(coupling.NewProject(appModule), []CoChange{change})
		if test.severity == 0 {
			if len(found) != 0 {
				t.Errorf("%d commits with a ratio of %v give %v, want no finding", test.commits, test.ratio, found)
			}
			continue
		}
		got := onlyIssue(t, found)
		if got.Kind != HiddenCoupling || got.Severity != test.severity || math.Abs(got.Score-test.score) > 1e-9 {
			t.Errorf("%d commits with a ratio of %v give a %s %s of score %v, want a %s Hidden Coupling of score %v",
				test.commits, test.ratio, got.Severity, got.Kind, got.Score, test.severity, test.score)
		}
	}
}

func TestAChangeTogetherThatIsExpectedIsNoHiddenCoupling(t *testing.T) {
	sales, billing := appPackage("sales"), appPackage("billing")
	call := coupling.Reference{Kind: coupling.Call}
	command := coupling.Traits{Command: true}
	for name, explain := range map[string]func(*coupling.Project, *CoChange){
		"the first refers to the second":         func(p *coupling.Project, _ *CoChange) { p.AddReference(sales, billing, call) },
		"the second refers to the first":         func(p *coupling.Project, _ *CoChange) { p.AddReference(billing, sales, call) },
		"a test of the first imports the second": func(p *coupling.Project, _ *CoChange) { p.AddTestImport(sales, billing) },
		"a test of the second imports the first": func(p *coupling.Project, _ *CoChange) { p.AddTestImport(billing, sales) },
		"the first is an entrypoint":             func(p *coupling.Project, _ *CoChange) { p.Describe(sales, command) },
		"the second is an entrypoint":            func(p *coupling.Project, _ *CoChange) { p.Describe(billing, command) },
		"the packages are adjacent":              func(_ *coupling.Project, c *CoChange) { c.Second = appPackage("sales/tax") },
		"the package is the same":                func(_ *coupling.Project, c *CoChange) { c.Second = sales },
	} {
		project, change := coupling.NewProject(appModule), filesTogether("price.go", "tax.go", 9, 0.9)
		explain(project, &change)

		if found := HiddenCouplings(project, []CoChange{change}); len(found) != 0 {
			t.Errorf("when %s, found %v, want no finding", name, found)
		}
	}
}

func TestAHiddenCouplingIsReportedOnceWithItsWorstFilesWhateverTheOrder(t *testing.T) {
	for _, test := range []struct {
		name        string
		worst       CoChange
		others      []CoChange
		description string
	}{
		{"the severity before the ratio", filesTogether("b.go", "b.go", 8, 0.8),
			[]CoChange{filesTogether("a.go", "a.go", 7, 1)},
			"Strong temporal co-change without code dependency: billing/b.go and sales/b.go changed together " +
				"in 8 commits (80% ratio)."},
		{"the ratio before the commits", filesTogether("b.go", "b.go", 9, 0.9),
			[]CoChange{filesTogether("a.go", "a.go", 20, 0.85)},
			"Strong temporal co-change without code dependency: billing/b.go and sales/b.go changed together " +
				"in 9 commits (90% ratio)."},
		{"the commits before the names", filesTogether("b.go", "b.go", 5, 0.5),
			[]CoChange{filesTogether("a.go", "a.go", 4, 0.5)},
			"Strong temporal co-change without code dependency: billing/b.go and sales/b.go changed together " +
				"in 5 commits (50% ratio)."},
		{"the names at last", filesTogether("b.go", "a.go", 4, 0.5),
			[]CoChange{filesTogether("a.go", "b.go", 4, 0.5), filesTogether("c.go", "a.go", 4, 0.5)},
			"Strong temporal co-change without code dependency: billing/a.go and sales/b.go changed together " +
				"in 4 commits (50% ratio)."},
	} {
		together := append([]CoChange{test.worst}, test.others...)
		backwards := slices.Clone(together)
		slices.Reverse(backwards)
		for _, together := range [][]CoChange{together, backwards, turned(together), turned(backwards)} {
			got := onlyIssue(t, HiddenCouplings(coupling.NewProject(appModule), together))

			if got.Source != appPackage("billing").ImportPath || got.Target != appPackage("sales").ImportPath {
				t.Errorf("%s: found from %s to %s, want from billing to sales", test.name, got.Source, got.Target)
			}
			if got.Description != test.description {
				t.Errorf("%s: the description is\n%q, want\n%q", test.name, got.Description, test.description)
			}
			const action = "Confirm a shared change requirement before choosing a shared abstraction " +
				"or retaining separate implementations."
			if got.Action != action {
				t.Errorf("%s: the action is\n%q, want\n%q", test.name, got.Action, action)
			}
		}
	}
}

// turned gives the same changes with the two packages of each in the other order.
func turned(together []CoChange) []CoChange {
	var changes []CoChange
	for _, c := range together {
		changes = append(changes, CoChange{
			First: c.Second, FirstFile: c.SecondFile,
			Second: c.First, SecondFile: c.FirstFile,
			Commits: c.Commits, Ratio: c.Ratio,
		})
	}
	return changes
}

func TestTheHiddenCouplingsAreTheSameWhateverTheOrderOfTheChanges(t *testing.T) {
	var together []CoChange
	for _, pair := range [][2]string{{"sales", "billing"}, {"sales", "audit"}, {"billing", "audit"}, {"stock", "audit"}} {
		together = append(together, CoChange{First: appPackage(pair[0]), Second: appPackage(pair[1]), Commits: 4, Ratio: 0.5})
	}
	project, given := coupling.NewProject(appModule), slices.Clone(together)

	want := HiddenCouplings(project, together)
	if !slices.Equal(together, given) {
		t.Errorf("the changes given became %v, want them untouched: %v", together, given)
	}
	slices.Reverse(together)
	if got := HiddenCouplings(project, together); len(want) != 4 || !slices.Equal(got, want) {
		t.Errorf("given backwards, the findings are\n%v, want the same 4\n%v", got, want)
	}
}

func TestTheRatioOfAHiddenCouplingNeverReadsAsMoreThanItIs(t *testing.T) {
	for _, test := range []struct {
		commits, of int
		want        string
	}{
		{159, 200, "159 commits (79% ratio)."},
		{799, 1000, "799 commits (79% ratio)."},
		{160, 200, "160 commits (80% ratio)."},
		// In floating point 0.57*100 is less than 57.
		{57, 100, "57 commits (57% ratio)."},
		{9, 9, "9 commits (100% ratio)."},
	} {
		change := filesTogether("price.go", "tax.go", test.commits, float64(test.commits)/float64(test.of))
		got := onlyIssue(t, HiddenCouplings(coupling.NewProject(appModule), []CoChange{change}))
		if !strings.HasSuffix(got.Description, test.want) {
			t.Errorf("%d commits of %d read %q, want them to end with %q", test.commits, test.of, got.Description, test.want)
		}
	}
}

func TestTheCommitsOfAHiddenCouplingAreALowerBoundWhenTheHistoryIsCut(t *testing.T) {
	change := filesTogether("price.go", "tax.go", 9, 0.9)
	change.HistoryCut = true

	got := onlyIssue(t, HiddenCouplings(coupling.NewProject(appModule), []CoChange{change}))

	const want = "Strong temporal co-change without code dependency: billing/tax.go and sales/price.go changed together " +
		"in at least 9 commits (90% ratio)."
	if got.Description != want {
		t.Errorf("the description is\n%q, want\n%q", got.Description, want)
	}
}

func TestTheCommitsAtWhichThePackagesWereTiedDoNotCountForAHiddenCoupling(t *testing.T) {
	for _, test := range []struct {
		commits, of, tied int
		severity          Severity // 0 for no finding
		says              string
	}{
		{5, 5, 2, Medium, "3 commits (60% ratio), leaving out 2 more, before or after which one of the two packages imported the other."},
		{5, 5, 3, 0, ""},
		{5, 6, 2, Medium, "3 commits (50% ratio), leaving out 2 more, before or after which one of the two packages imported the other."},
		{5, 7, 2, 0, ""},
		{9, 10, 1, High, "8 commits (80% ratio), leaving out 1 more, before or after which one of the two packages imported the other."},
		{9, 11, 1, Medium, "8 commits (72% ratio), leaving out 1 more, before or after which one of the two packages imported the other."},
		{8, 8, 1, Medium, "7 commits (87% ratio), leaving out 1 more, before or after which one of the two packages imported the other."},
	} {
		change := filesTogether("price.go", "tax.go", test.commits, float64(test.commits)/float64(test.of))
		change.Tied = test.tied

		found := HiddenCouplings(coupling.NewProject(appModule), []CoChange{change})

		if test.severity == 0 {
			if len(found) != 0 {
				t.Errorf("%d commits of %d with %d tied give %v, want no finding", test.commits, test.of, test.tied, found)
			}
			continue
		}
		got := onlyIssue(t, found)
		score := 1 - float64(test.commits-test.tied)/float64(test.of)
		if got.Severity != test.severity || !strings.HasSuffix(got.Description, " changed together in "+test.says) || math.Abs(got.Score-score) > 1e-9 {
			t.Errorf("%d commits of %d with %d tied give a %s of score %v that says %q, want a %s of score %v that ends with %q",
				test.commits, test.of, test.tied, got.Severity, got.Score, got.Description, test.severity, score, test.says)
		}
	}
}

// Another pair of files of the same packages shows the coupling once the first has too many tied commits, or fewer than it.
func TestAHiddenCouplingIsShownByTheFilesWithTheMostCommitsThatWereNotTied(t *testing.T) {
	tied, free := filesTogether("a.go", "a.go", 6, 1), filesTogether("b.go", "b.go", 4, 0.8)
	tied.Tied = 2
	for _, together := range [][]CoChange{{tied, free}, {free, tied}} {
		got := onlyIssue(t, HiddenCouplings(coupling.NewProject(appModule), together))

		if shown, ok := got.FilesTogether(together); !ok || shown.FirstFile != "billing/b.go" || !strings.Contains(got.Description, "billing/b.go") {
			t.Errorf("the coupling is shown by %+v and says %q, want the files b.go", shown, got.Description)
		}
	}
}
