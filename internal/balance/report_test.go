package balance

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheScoreOfAProjectIsTheMeanOfThoseOfItsInternalCouplings(t *testing.T) {
	scoring := func(want float64, strength coupling.Strength, distance coupling.Distance) coupling.Coupling {
		t.Helper()
		c := coupling.Coupling{Strength: strength, Distance: distance, Volatility: coupling.HighVolatility}
		if got := c.Score(); got != want {
			t.Fatalf("the score of %s at %s is %v, want %v", strength, distance, got, want)
		}
		return c
	}
	external := scoring(0, coupling.Intrusive, coupling.ExternalModule)
	for _, test := range []struct {
		name      string
		couplings []coupling.Coupling
		internal  int
		want      float64
	}{
		{"no coupling", nil, 0, 1},
		{"only external couplings", []coupling.Coupling{external}, 0, 1},
		{"internal and external couplings", []coupling.Coupling{
			scoring(0.75, coupling.Intrusive, coupling.AdjacentPackage),
			external,
			scoring(0.25, coupling.Functional, coupling.DifferentPackage),
			scoring(0.5, coupling.Intrusive, coupling.DifferentPackage),
			scoring(0, coupling.Model, coupling.DifferentPackage),
		}, 4, 0.375},
	} {
		project := coupling.NewProject("example.com/app")
		for _, c := range test.couplings {
			project.AddCoupling(c)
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
