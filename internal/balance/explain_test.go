package balance

import (
	"slices"
	"strings"
	"testing"
)

func TestOnlyAnIssueAboveLowThatIsNoDiagnosticCountsForTheGrade(t *testing.T) {
	for _, test := range []struct {
		kind     Kind
		severity Severity
		want     bool
	}{
		{GodPackage, Critical, true},
		{GodPackage, Medium, true},
		{GodPackage, Low, false},
		{AccidentalVolatility, Medium, false},
		{HiddenCoupling, High, false},
	} {
		issue := Issue{Kind: test.kind, Severity: test.severity}
		if got := issue.Graded(); got != test.want {
			t.Errorf("a %s %s counts for the grade: %t, want %t", test.severity, test.kind, got, test.want)
		}
	}
}

func TestTheCapOfAGradeSaysWhatIsMissingForABetterOne(t *testing.T) {
	medium := []Issue{{Kind: GodPackage, Severity: Medium, Source: a, Target: "130 functions, 12 types"}}
	more := []Issue{{Kind: GodPackage, Severity: Medium, Source: b, Target: "130 functions, 12 types"}}
	high := []Issue{{Kind: GodPackage, Severity: High, Source: a, Target: "260 functions, 12 types"}}
	const capped = "too little data to certify balance; grade capped at B."
	for _, test := range []struct {
		name              string
		unknown, internal int
		found             []Issue
		grade             Grade
		want              string
	}{
		{"no coupling", 0, 0, nil, GradeB, "0 internal couplings: " + capped},
		{"few couplings", 0, 9, nil, GradeB, "9 internal coupling(s): fewer than 10, " + capped},
		{"a volatility that is not known", 1, 20, medium, GradeB, "The volatility of 1 of 20 internal coupling(s) is not known: " + capped},
		{"nothing missing", 0, 20, nil, GradeA, ""},
		{"nothing missing for a B that the issues make", 0, 10, slices.Concat(medium, more), GradeB, ""},
		{"a grade below the cap", 1, 20, high, GradeC, ""},
	} {
		report := NewReport(projectKnownBut(test.unknown, test.internal), test.found, History{}, true)

		if got := report.Cap(); got != test.want || report.Grade != test.grade || !strings.Contains(report.Reason.Summary, got) {
			t.Errorf("with %s the cap of the grade %s is %q, want %q for %s, which is in the reason %q",
				test.name, report.Grade, got, test.want, test.grade, report.Reason.Summary)
		}
	}
}

// A checkout that hides a package must not make a project look better than it is.
func TestACheckoutThatLeavesOutFilesGivesABAtBest(t *testing.T) {
	high := []Issue{{Kind: GodPackage, Severity: High, Source: a, Target: "260 functions, 12 types"}}
	const capped = " are not in the sparse checkout: too little data to certify balance; grade capped at B."
	const inSubmodules = " with Go code of the project were not read: too little data to certify balance; grade capped at B."
	for _, test := range []struct {
		name                                   string
		leftOut, submodules, unknown, internal int
		found                                  []Issue
		grade                                  Grade
		want                                   string
	}{
		{"nothing left out", 0, 0, 0, 20, nil, GradeA, ""},
		{"code in a submodule", 0, 1, 0, 20, nil, GradeB, "1 submodule(s)" + inSubmodules},
		{"code in a submodule and few couplings", 0, 1, 0, 9, nil, GradeB, "9 internal coupling(s): fewer than 10, and 1 submodule(s)" + inSubmodules},
		{"files and code in submodules", 3, 2, 0, 20, nil, GradeB, "3 Go file(s) are not in the sparse checkout, and 2 submodule(s)" + inSubmodules},
		{"code in a submodule and a grade below the cap", 0, 1, 0, 20, high, GradeC, ""},
		{"one file left out", 1, 0, 0, 20, nil, GradeB, "1 Go file(s)" + capped},
		{"no coupling", 7, 0, 0, 0, nil, GradeB, "0 internal couplings, and 7 Go file(s)" + capped},
		{"few couplings", 7, 0, 0, 9, nil, GradeB, "9 internal coupling(s): fewer than 10, and 7 Go file(s)" + capped},
		{"volatilities that are not known", 7, 0, 2, 20, nil, GradeB, "The volatility of 2 of 20 internal coupling(s) is not known, and 7 Go file(s)" + capped},
		{"a grade below the cap", 7, 0, 0, 20, high, GradeC, ""},
	} {
		project := projectKnownBut(test.unknown, test.internal)
		project.SetNotCheckedOut(test.leftOut)
		project.SetSubmodulesNotRead(test.submodules)

		report := NewReport(project, test.found, History{}, true)

		if got := report.Cap(); got != test.want || report.Grade != test.grade || !strings.Contains(report.Reason.Summary, got) {
			t.Errorf("with %s the cap of the grade %s is %q, want %q for %s, which is in the reason %q",
				test.name, report.Grade, got, test.want, test.grade, report.Reason.Summary)
		}
	}
}

func TestAPackageThatIsImportedAndWasNotReadGivesABAtBest(t *testing.T) {
	const notRead = " package(s) or module(s) with which the project is built were not read: too little data to certify balance; grade capped at B."
	const ofAnother = "3 package(s) that an import may be of are not in one of the modules that share their path: too little data to certify balance; grade capped at B."
	for want, count := range map[string]struct{ submodules, packages, ofAnother int }{
		"":            {0, 0, 0},
		"2" + notRead: {0, 2, 0},
		"1 submodule(s) with Go code of the project were not read, and 2" + notRead: {1, 2, 0},
		ofAnother: {0, 0, 3},
	} {
		project := projectKnownBut(0, 20)
		project.SetSubmodulesNotRead(count.submodules)
		project.SetPackagesNotRead(count.packages, count.ofAnother)

		report := NewReport(project, nil, History{}, true)

		grade := map[bool]Grade{true: GradeA, false: GradeB}[want == ""]
		if got := report.Cap(); got != want || report.Grade != grade {
			t.Errorf("the cap of the grade %s is %q, want %q for %s", report.Grade, got, want, grade)
		}
	}
}

func TestCodeThatCouldNotBeReadWholeGivesABAtBest(t *testing.T) {
	const capped = " too little data to certify balance; grade capped at B."
	broken, unchecked := NotReadWhole{Lacks: "1 file(s) could not be read or parsed"}, NotReadWhole{Lacks: "2 package(s) have code whose types could not be checked"}
	for want, test := range map[string]struct {
		packages int
		code     []NotReadWhole
	}{
		"1 file(s) could not be read or parsed:" + capped:                                                                              {0, []NotReadWhole{broken}},
		"1 file(s) could not be read or parsed, and 2 package(s) have code whose types could not be checked:" + capped:                 {0, []NotReadWhole{broken, unchecked}},
		"3 package(s) or module(s) with which the project is built were not read, and 1 file(s) could not be read or parsed:" + capped: {3, []NotReadWhole{broken}},
	} {
		project := projectKnownBut(0, 20)
		project.SetPackagesNotRead(test.packages, 0)

		report := NewReport(project, nil, History{}, true, test.code...)

		if got := report.Cap(); got != want || report.Grade != GradeB {
			t.Errorf("the cap of the grade %s is %q, want %q for %s", report.Grade, got, want, GradeB)
		}
	}
}

func TestASparseCheckoutThatGitCouldNotBeAskedAboutGivesABAtBest(t *testing.T) {
	const (
		capped = ": too little data to certify balance; grade capped at B."
		here   = "he checkout of this repository is sparse, and git could not be asked which files its list leaves out"
		below  = " repository(ies) below the analyzed directory have a sparse checkout, and git could not be asked which files it leaves out"
	)
	for want, test := range map[string]struct {
		files, below int
		isRoot       bool
	}{
		"2" + below + capped: {0, 2, false},
		"3 Go file(s) are not in the sparse checkout, and 1" + below + capped: {3, 1, false},
		"T" + here + capped: {0, 0, true},
		"3 Go file(s) are not in the sparse checkout, and t" + here + ", and 1" + below + capped: {3, 1, true},
	} {
		project := projectKnownBut(0, 20)
		project.SetNotCheckedOut(test.files)
		project.SetSparseNotAsked(test.isRoot, test.below)

		report := NewReport(project, nil, History{}, true)

		if got := report.Cap(); got != want || report.Grade != GradeB {
			t.Errorf("the cap of the grade %s is %q, want %q for B", report.Grade, got, want)
		}
	}
}

func TestAHiddenCouplingTellsThePairOfFilesThatItIsAbout(t *testing.T) {
	best := filesTogether("price.go", "tax.go", 9, 0.9)
	together := []CoChange{
		filesTogether("order.go", "tax.go", 20, 0.4), // not enough to tell
		filesTogether("price.go", "invoice.go", 12, 0.6),
		best,
		{First: appPackage("billing"), Second: appPackage("stock"), FirstFile: "billing/tax.go", SecondFile: "stock/stock.go", Commits: 30, Ratio: 1},
		{First: appPackage("a"), Second: appPackage("sales"), FirstFile: "a/a.go", SecondFile: "sales/price.go", Commits: 30, Ratio: 1},
	}
	issue := hiddenCoupling(best.inOrder())

	got, ok := issue.FilesTogether(together)

	if !ok || got != best.inOrder() || got.FirstFile != "billing/tax.go" {
		t.Errorf("the files of %+v are %+v, %t; want %+v, that of the source first", issue, got, ok, best.inOrder())
	}
	if got, ok := issue.FilesTogether(together[:1]); ok {
		t.Errorf("with no pair that shows it the files are %+v, want none", got)
	}
	issue.Kind = GlobalComplexity
	if got, ok := issue.FilesTogether(together); ok {
		t.Errorf("a %s has the files %+v, want none", issue.Kind, got)
	}
}

func TestFilesThatChangeTogetherHalfOfTheTimesAreStronglyTied(t *testing.T) {
	for ratio, want := range map[float64]bool{0.49: false, 0.5: true, 1: true} {
		if got := (CoChange{Ratio: ratio}).IsStrong(); got != want {
			t.Errorf("a ratio of %v is strong: %t, want %t", ratio, got, want)
		}
	}
}

func TestTheFilesThatChangedTogetherComeFromTheHighestRatio(t *testing.T) {
	pair := func(first, second string, commits int, ratio float64) CoChange {
		return CoChange{FirstFile: first, SecondFile: second, Commits: commits, Ratio: ratio}
	}
	want := []CoChange{
		pair("a/3.go", "b/1.go", 9, 1), pair("a/2.go", "b/1.go", 5, 1), pair("a/2.go", "b/2.go", 5, 1), pair("a/9.go", "b/1.go", 5, 1),
		pair("a/1.go", "b/1.go", 30, 0.4),
	}
	given := []CoChange{want[4], want[3], want[2], want[1], want[0]}

	if got := MostTogether(given); !slices.Equal(got, want) {
		t.Errorf("the pairs are\n%v, want\n%v", got, want)
	}
	if given[0] != want[4] {
		t.Errorf("the pairs that were given are now %v, want them as they were", given)
	}
}

func TestThePercentageOfARatioIsRoundedDown(t *testing.T) {
	for _, test := range []struct{ commits, of, want int }{{2, 3, 66}, {57, 100, 57}, {29, 100, 29}, {199, 200, 99}, {3, 3, 100}, {1, 200, 0}} {
		if got := (CoChange{Ratio: float64(test.commits) / float64(test.of)}).Percentage(); got != test.want {
			t.Errorf("%d of %d commits are %d%%, want %d%%", test.commits, test.of, got, test.want)
		}
	}
}
