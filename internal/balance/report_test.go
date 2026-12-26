package balance

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheScoreOfAProjectIsTheMeanOfThoseOfItsInternalCouplings(t *testing.T) {
	const module = "example.com/app"
	in := func(directory string) coupling.Package {
		return coupling.Package{ImportPath: module + "/" + directory, ModulePath: module}
	}
	// No volatility is known here, so a coupling scores 0 or 1, by its strength and its distance only.
	type tie struct {
		target coupling.Package
		kind   coupling.Kind
	}
	external := tie{coupling.Package{ImportPath: "net/http"}, coupling.Linkname}
	for _, test := range []struct {
		name     string
		ties     []tie
		internal int
		want     float64
	}{
		{"no coupling", nil, 0, 1},
		{"only external couplings", []tie{external}, 0, 1},
		{"internal and external couplings", []tie{
			{in("store/sql"), coupling.Linkname}, // strong and near, 1
			external,
			{in("a"), coupling.VariableWrite}, // strong and far, 0
			{in("b"), coupling.Linkname},      // strong and far, 0
			{in("a/b"), coupling.Linkname},    // strong and far, 0
		}, 4, 0.25},
	} {
		project := coupling.NewProject(module)
		for _, tie := range test.ties {
			project.AddReference(in("store"), tie.target, coupling.Reference{Kind: tie.kind})
		}

		got := NewReport(project, nil, History{}, false)
		if got.Score != test.want || got.InternalCouplings != test.internal {
			t.Errorf("with %s, the score is %v over %d couplings, want %v over %d",
				test.name, got.Score, got.InternalCouplings, test.want, test.internal)
		}
	}
}

func TestAProjectCountsItsListedIssuesBySeverity(t *testing.T) {
	found := []Issue{
		{Kind: GlobalComplexity, Severity: High, Source: a, Target: b},
		{Kind: GlobalComplexity, Severity: Medium, Source: a, Target: b},
		{Kind: GodPackage, Severity: Medium, Source: a, Target: a},
		{Kind: AccidentalVolatility, Severity: Medium, Source: a, Target: a},
		{Kind: PrimitiveObsession, Severity: Low, Source: a, Target: a},
	}
	project := coupling.NewProject("example.com/app")
	for all, want := range map[bool]map[Severity]int{
		false: {Critical: 0, High: 1, Medium: 2, Low: 0},
		true:  {Critical: 0, High: 1, Medium: 2, Low: 1},
	} {
		report := NewReport(project, found, History{}, all)
		for severity, count := range want {
			if got := report.Count(severity); got != count {
				t.Errorf("with all asked for: %t, the project has %d %s issues, want %d", all, got, severity, count)
			}
		}
	}
}

func TestAReportCountsTheLowIssuesThatItsListLeavesOut(t *testing.T) {
	low := func(source string) Issue {
		return Issue{Kind: PrimitiveObsession, Severity: Low, Source: source, Target: source}
	}
	repeated, worse := low(a), low(b)
	repeated.Score, worse.Severity = 0.5, Medium
	found := []Issue{low(a), repeated, low(b), worse, low("example.com/app/c")}
	project := coupling.NewProject("example.com/app")

	for all, want := range map[bool]int{false: 2, true: 0} {
		if got := NewReport(project, found, History{}, all).LowLeftOut; got != want {
			t.Errorf("with all asked for: %t, the list leaves out %d Low issues, want %d", all, got, want)
		}
	}
}
