package output

import (
	"fmt"
	"io"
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

func TestAShareOfExactlyAHalfGoesToTheEvenNumber(t *testing.T) {
	project := coupling.NewProject(module)
	for i, kind := range []coupling.Kind{
		coupling.VariableWrite, coupling.FieldRead, coupling.FieldRead, coupling.FieldRead,
		coupling.Call, coupling.Call, coupling.Call, coupling.Call,
	} {
		refer(project, in("internal/order"), in(fmt.Sprintf("internal/p%d", i)), kind)
	}

	expect(t, Summary{Project: project}, "\n  Strength:   Contract 50% / Model 38% / Functional 12% / Intrusive 0%\n")
}

func TestAShareIsShownAsNothingOrAsTheWholeOnlyWhenItIs(t *testing.T) {
	const couplings = 200 // one of them is exactly half of 1%
	project := coupling.NewProject(module)
	refer(project, in("internal/order"), in("internal/store"), coupling.Linkname)
	for i := range couplings - 2 {
		volatile(project, in(fmt.Sprintf("internal/p%d", i)), coupling.LowVolatility)
		refer(project, in("internal/order"), in(fmt.Sprintf("internal/p%d", i)), coupling.Call)
	}
	refer(project, in("internal/order"), in("internal/order/tax"), coupling.FieldRead)
	volatile(project, in("internal/order/tax"), coupling.HighVolatility)
	volatile(project, in("internal/store"), coupling.HighVolatility)

	expect(t, Summary{Project: project}, `
  Strength:   Contract 99% / Model <1% / Functional 0% / Intrusive <1%
  Distance:   Adjacent <1% / Different >99%
  Volatility: Low 99% / Medium 0% / High 1%

Balance State:
  ✅ Loose Coupling (weak): 199 (>99%)
  ❌ Pain Zone (strong+far+volatile): 1 (<1%)
`)
}

func TestAVolatilityThatIsNotKnownHasItsShare(t *testing.T) {
	expect(t, Summary{Project: shop()}, "\n  Volatility: Low 33% / Medium 11% / High 33% / Unknown 22%\n")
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
		{store, coupling.Call, coupling.HighVolatility, "✅ Loose Coupling (weak)"},
		{store, coupling.Linkname, coupling.LowVolatility, "🤔 Acceptable (strong+far, low volatility)"},
		{store, coupling.Linkname, coupling.MediumVolatility, "🔍 Global Complexity (strong+far, medium volatility)"},
		{tax, coupling.Call, coupling.MediumVolatility, "✅ Loose Coupling (weak)"},
		{store, coupling.Linkname, coupling.HighVolatility, "❌ Pain Zone (strong+far+volatile)"},
		{tax, coupling.Call, coupling.HighVolatility, "✅ Loose Coupling (weak)"},
		{store, coupling.Linkname, coupling.UnknownVolatility, "❔ Not Classified (strong+far, volatility unknown)"},
		{tax, coupling.Call, coupling.UnknownVolatility, "✅ Loose Coupling (weak)"},
	} {
		project := coupling.NewProject(module)
		volatile(project, test.target, test.volatility)
		refer(project, order, test.target, test.kind)

		expect(t, Summary{Project: project}, fmt.Sprintf("\nBalance State:\n  %s: 1 (100%%)\n", test.want))
	}
}

func TestTheClassificationsComeFromTheBestToTheWorstWithTheirShares(t *testing.T) {
	project, order, tax := coupling.NewProject(module), in("internal/order"), in("internal/order/tax")
	refer(project, order, tax, coupling.VariableWrite)
	refer(project, tax, order, coupling.Call)
	refer(project, tax, in("internal/store"), coupling.Call)
	for name, volatility := range map[string]coupling.Volatility{
		"still": coupling.LowVolatility, "warm": coupling.MediumVolatility, "hot": coupling.HighVolatility, "unseen": coupling.UnknownVolatility,
	} {
		volatile(project, in(name), volatility)
		refer(project, order, in(name), coupling.Linkname)
	}

	expect(t, Summary{Project: project}, `
Balance State:
  ✅ High Cohesion (strong+close): 1 (14%)
  ✅ Loose Coupling (weak): 2 (29%)
  🤔 Acceptable (strong+far, low volatility): 1 (14%)
  🔍 Global Complexity (strong+far, medium volatility): 1 (14%)
  ❌ Pain Zone (strong+far+volatile): 1 (14%)
  ❔ Not Classified (strong+far, volatility unknown): 1 (14%)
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

func volatile(project *coupling.Project, pkg coupling.Package, volatility coupling.Volatility) {
	project.AddPackage(pkg)
	project.Describe(pkg, coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: volatility}})
}

func refer(project *coupling.Project, source, target coupling.Package, kind coupling.Kind) {
	file := strings.TrimPrefix(source.ImportPath, module+"/") + "/file.go"
	project.AddReference(source, target, coupling.Reference{Kind: kind, File: file, Line: 7, Name: "Name"})
}

func expect(t *testing.T, output interface{ Write(io.Writer) error }, want string) {
	t.Helper()
	if got := written(t, output); !strings.Contains(got, want) {
		t.Errorf("the text is\n%s\nwant in it\n%s", got, want)
	}
}
