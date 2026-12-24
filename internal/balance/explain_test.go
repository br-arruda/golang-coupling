package balance

import (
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
	} {
		issue := Issue{Kind: test.kind, Severity: test.severity}
		if got := issue.Graded(); got != test.want {
			t.Errorf("a %s %s counts for the grade: %t, want %t", test.severity, test.kind, got, test.want)
		}
	}
}

func TestTheCapOfAGradeSaysWhatIsMissingForABetterOne(t *testing.T) {
	medium := []Issue{{Kind: GodPackage, Severity: Medium, Source: a, Target: "130 functions, 12 types"}}
	high := []Issue{{Kind: GodPackage, Severity: High, Source: a, Target: "260 functions, 12 types"}}
	const capped = "too little data to certify balance; grade capped at B."
	for _, test := range []struct {
		name              string
		unknown, internal int
		found             []Issue
		want              string
	}{
		{"no coupling", 0, 0, nil, "0 internal couplings: " + capped},
		{"few couplings", 0, 9, nil, "9 internal coupling(s): fewer than 10, " + capped},
		{"a volatility that is not known", 1, 20, medium, "The volatility of 1 of 20 internal coupling(s) is not known: " + capped},
		{"nothing missing", 0, 20, nil, ""},
		{"a grade below the cap", 1, 20, high, ""},
	} {
		report := NewReport(projectKnownBut(test.unknown, test.internal), test.found, true)

		if got := report.Cap(); got != test.want || !strings.Contains(report.Reason.Summary, got) {
			t.Errorf("with %s the cap is %q, want %q, which is in the reason %q", test.name, got, test.want, report.Reason.Summary)
		}
	}
}

func TestAHiddenCouplingTellsThePairOfFilesThatItIsAbout(t *testing.T) {
	best := filesTogether("price.go", "tax.go", 9, 0.9)
	together := []CoChange{
		filesTogether("order.go", "tax.go", 20, 0.4), // not enough to tell
		filesTogether("price.go", "invoice.go", 12, 0.6),
		best,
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
