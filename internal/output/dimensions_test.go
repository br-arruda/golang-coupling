package output

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheSharesAreOverTheCouplingsBetweenPackagesOfTheProject(t *testing.T) {
	project := coupling.NewProject(module)
	order, store := in("internal/order"), in("internal/store")
	volatile(project, store, coupling.HighVolatility)
	volatile(project, in("internal/log"), coupling.LowVolatility)
	volatile(project, in("internal/mail"), coupling.MediumVolatility)
	volatile(project, order, coupling.LowVolatility)
	refer(project, order, store, coupling.VariableWrite)
	refer(project, order, in("internal/log"), coupling.Call)
	refer(project, order, in("internal/mail"), coupling.Call)
	refer(project, order, in("internal/order/tax"), coupling.Linkname)
	volatile(project, in("internal/order/tax"), coupling.LowVolatility)
	refer(project, in("internal/order/tax"), order, coupling.FieldRead)
	refer(project, in("internal/order/vat"), order, coupling.FieldRead)
	refer(project, in("internal/order/vat"), store, coupling.Call)

	const shares = `
  Strength:   Contract 43% / Model 29% / Functional 14% / Intrusive 14%
  Distance:   Adjacent 43% / Different 57%
  Volatility: Low 57% / Medium 14% / High 29%

`
	expect(t, Summary{Project: project}, `
3-Dimensional Analysis:
  Couplings:  7 between packages of the project / 0 to packages outside it, not in the shares below`+shares)

	refer(project, order, coupling.Package{ImportPath: "net/http"}, coupling.Call)
	refer(project, store, coupling.Package{ImportPath: "database/sql"}, coupling.Call)

	expect(t, Summary{Project: project}, `
3-Dimensional Analysis:
  Couplings:  7 between packages of the project / 2 to packages outside it, not in the shares below`+shares)
}

func TestAVolatilityThatIsNotKnownHasItsShare(t *testing.T) {
	expect(t, Summary{Project: shop()}, "\n  Volatility: Low 25% / Medium 12% / High 50% / Unknown 12%\n")
}

func TestAProjectWhosePackagesOnlyUseOthersHasNoShares(t *testing.T) {
	project := coupling.NewProject(module)
	refer(project, in("internal/order"), coupling.Package{ImportPath: "net/http"}, coupling.Call)

	expect(t, Summary{Project: project}, `
3-Dimensional Analysis:
  Couplings:  0 between packages of the project / 1 to packages outside it

Detected Issues`)
}

func TestTheBalanceStateCountsEachClassificationThatHasACoupling(t *testing.T) {
	order, tax, store := in("internal/order"), in("internal/order/tax"), in("internal/store")
	for _, test := range []struct {
		target     coupling.Package
		kind       coupling.Kind
		volatility coupling.Volatility
		want       string
	}{
		{tax, coupling.Linkname, coupling.HighVolatility, "✅ High Cohesion (strong+close)"},
		{store, coupling.Call, coupling.HighVolatility, "✅ Loose Coupling (weak+far)"},
		{store, coupling.Linkname, coupling.LowVolatility, "🤔 Acceptable (strong+far or weak+close, low/medium volatility)"},
		{tax, coupling.Call, coupling.MediumVolatility, "🤔 Acceptable (strong+far or weak+close, low/medium volatility)"},
		{store, coupling.Linkname, coupling.HighVolatility, "❌ Global Complexity (strong+far+volatile)"},
		{tax, coupling.Call, coupling.HighVolatility, "🔍 Local Complexity (weak+close+volatile)"},
		{store, coupling.Linkname, coupling.UnknownVolatility, "❔ Not Classified (strong+far or weak+close, volatility unknown)"},
		{tax, coupling.Call, coupling.UnknownVolatility, "❔ Not Classified (strong+far or weak+close, volatility unknown)"},
	} {
		project := coupling.NewProject(module)
		volatile(project, test.target, test.volatility)
		refer(project, order, test.target, test.kind)

		expect(t, Summary{Project: project}, fmt.Sprintf("\nBalance State:\n  %s: 1 (100%%)\n", test.want))
	}
}

func TestTheClassificationsComeFromTheBestToTheWorstWithTheirShares(t *testing.T) {
	expect(t, Summary{Project: shop()}, `
Balance State:
  ✅ High Cohesion (strong+close): 1 (12%)
  ✅ Loose Coupling (weak+far): 3 (38%)
  🤔 Acceptable (strong+far or weak+close, low/medium volatility): 1 (12%)
  ❌ Global Complexity (strong+far+volatile): 1 (12%)
  🔍 Local Complexity (weak+close+volatile): 1 (12%)
  ❔ Not Classified (strong+far or weak+close, volatility unknown): 1 (12%)
`)
}

func TestAProjectWithNoCouplingHasNoShares(t *testing.T) {
	got := written(t, Summary{Project: coupling.NewProject(module)})

	for _, heading := range []string{"3-Dimensional Analysis", "Balance State", "NaN"} {
		if strings.Contains(got, heading) {
			t.Errorf("the summary of a project with no coupling has %q:\n%s", heading, got)
		}
	}
}

// shop is a small project with a coupling of each classification.
func shop() *coupling.Project {
	command, order, billing := in("cmd/shop"), in("internal/order"), in("internal/billing")
	store, sql, memory := in("internal/store"), in("internal/store/sql"), in("internal/store/memory")
	tax := in("internal/order/tax")
	project := coupling.NewProject(module)
	volatile(project, command, coupling.LowVolatility)
	volatile(project, order, coupling.HighVolatility)
	volatile(project, billing, coupling.MediumVolatility)
	volatile(project, store, coupling.HighVolatility)
	volatile(project, sql, coupling.LowVolatility)
	volatile(project, memory, coupling.LowVolatility)
	project.AddPackage(tax) // its volatility is not known
	refer(project, command, order, coupling.Call)
	refer(project, command, billing, coupling.LiteralField)
	refer(project, order, store, coupling.VariableWrite)
	refer(project, order, coupling.Package{ImportPath: "net/http"}, coupling.Call)
	refer(project, billing, store, coupling.FieldRead)
	refer(project, store, sql, coupling.Linkname)
	refer(project, sql, store, coupling.FieldRead)
	refer(project, memory, sql, coupling.Call)
	refer(project, order, tax, coupling.FieldRead)
	return project
}

func volatile(project *coupling.Project, pkg coupling.Package, volatility coupling.Volatility) {
	project.AddPackage(pkg)
	project.Describe(pkg, coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: volatility}})
}

func refer(project *coupling.Project, source, target coupling.Package, kind coupling.Kind) {
	project.AddReference(source, target, coupling.Reference{Kind: kind})
}

func expect(t *testing.T, summary Summary, want string) {
	t.Helper()
	if got := written(t, summary); !strings.Contains(got, want) {
		t.Errorf("the summary is\n%s\nwant in it\n%s", got, want)
	}
}
