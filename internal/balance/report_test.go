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
	// No volatility is known here, so each coupling scores as if it were High: the distance between its strength and its
	// distance.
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
			{in("store/sql"), coupling.Linkname}, // 0.75
			external,
			{in("a"), coupling.VariableWrite}, // 0.25
			{in("b"), coupling.Linkname},      // 0.5
			{in("c"), coupling.FieldRead},     // 0
		}, 4, 0.375},
	} {
		project := coupling.NewProject(module)
		for _, tie := range test.ties {
			project.AddReference(in("store"), tie.target, coupling.Reference{Kind: tie.kind})
		}

		got := NewReport(project, nil, false)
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
		report := NewReport(project, found, all)
		for severity, count := range want {
			if got := report.Count(severity); got != count {
				t.Errorf("with all asked for: %t, the project has %d %s issues, want %d", all, got, severity, count)
			}
		}
	}
}
