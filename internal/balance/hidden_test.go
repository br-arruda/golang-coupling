package balance

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// filesTogether is a change of sales/price.go with billing/tax.go, in this order.
func filesTogether(commits int, ratio float64) CoChange {
	return CoChange{
		First: appPackage("sales"), FirstFile: "sales/price.go",
		Second: appPackage("billing"), SecondFile: "billing/tax.go",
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
		found := HiddenCouplings(coupling.NewProject(appModule), []CoChange{filesTogether(test.commits, test.ratio)})
		if test.severity == 0 {
			if len(found) != 0 {
				t.Errorf("%d commits with a ratio of %v give %v, want no finding", test.commits, test.ratio, found)
			}
			continue
		}
		got := onlyIssue(t, found)
		if got.Kind != HiddenCoupling || got.Severity != test.severity || got.Score-test.score > 1e-9 || test.score-got.Score > 1e-9 {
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
		"the first refers to the second": func(p *coupling.Project, _ *CoChange) { p.AddReference(sales, billing, call) },
		"the second refers to the first": func(p *coupling.Project, _ *CoChange) { p.AddReference(billing, sales, call) },
		"the first is an entrypoint":     func(p *coupling.Project, _ *CoChange) { p.Describe(sales, command) },
		"the second is an entrypoint":    func(p *coupling.Project, _ *CoChange) { p.Describe(billing, command) },
		"the packages are adjacent":      func(_ *coupling.Project, c *CoChange) { c.Second = appPackage("sales/tax") },
		"the package is the same":        func(_ *coupling.Project, c *CoChange) { c.Second = sales },
	} {
		project, change := coupling.NewProject(appModule), filesTogether(9, 0.9)
		explain(project, &change)

		if found := HiddenCouplings(project, []CoChange{change}); len(found) != 0 {
			t.Errorf("when %s, found %v, want no finding", name, found)
		}
	}
}
