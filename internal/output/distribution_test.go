package output

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheDistributionCountsEachLevelOfTheCouplingsBetweenPackagesOfTheProject(t *testing.T) {
	expect(t, Report{Summary: Summary{Project: shop()}}, `
## Coupling Distribution

The shares are over the 9 couplings between packages of the project.

### By Integration Strength

| Strength | Count | % | What the source relies on |
|---|---|---|---|
| Contract | 3 | 33% | What the other package offers: its functions, types, constants and interfaces |
| Model | 3 | 33% | The shape of its data: the fields of its structs |
| Functional | 3 | 33% | A state that the two share: it writes a variable of the other package |
| Intrusive | 0 | 0% | What the other package does not offer, reached with go:linkname or unsafe |

### By Distance

| Distance | Count | % | Where the target is |
|---|---|---|---|
| Adjacent | 3 | 33% | Above, below or beside the source, in the directories of one module |
| Different | 6 | 67% | Anywhere else in the project |

### By Volatility

| Volatility | Count | % | Effect on the balance |
|---|---|---|---|
| Low | 3 | 33% | What does not change makes up for any strength and distance |
| Medium | 1 | 11% | Makes up for them in part |
| High | 3 | 33% | Makes up for nothing: the strength and the distance have to |
| Unknown | 2 | 22% | Not known, so it weighs as High |
`)
}

func TestTheDistributionNamesAVolatilityThatIsNotKnownOnlyWhenThereIsOne(t *testing.T) {
	project := coupling.NewProject(module)
	volatile(project, in("internal/store"), coupling.LowVolatility)
	refer(project, in("internal/order"), in("internal/store"), coupling.Call)

	if got := written(t, Report{Summary: Summary{Project: project}}); strings.Contains(got, "| Unknown |") {
		t.Errorf("every volatility is known, and the report is\n%s", got)
	}
}

func TestAProjectWithNoCouplingBetweenItsPackagesHasNoDistribution(t *testing.T) {
	project := coupling.NewProject(module)
	refer(project, in("internal/order"), coupling.Package{ImportPath: "net/http"}, coupling.Call)

	if got := written(t, Report{Summary: Summary{Project: project}}); strings.Contains(got, "Distribution") || strings.Contains(got, "Worst Balanced") {
		t.Errorf("the report of a project whose packages only use others is\n%s", got)
	}
}

func TestTheWorstBalancedCouplingsAreTheTenOfTheLowestScore(t *testing.T) {
	project := analyzed(module)
	describe := func(directory string, volatility coupling.Volatility) coupling.Package {
		pkg := in(directory)
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg), Volatility: coupling.VolatilityEvidence{Override: volatility}})
		return pkg
	}
	web, stable := describe("internal/web", coupling.LowVolatility), describe("internal/a", coupling.LowVolatility)
	refer(project, web, stable, coupling.Call)
	for i := range 9 {
		refer(project, web, describe(fmt.Sprintf("internal/m%d", 8-i), coupling.HighVolatility), coupling.VariableWrite)
	}
	store := describe("store", coupling.HighVolatility)
	for _, each := range []coupling.Reference{
		{Kind: coupling.FieldRead, File: "internal/web/a.go", Line: 1, Name: "Item.ID"},
		{Kind: coupling.UnsafeConversion, File: "internal/web/b.go", Line: 9, Name: "Item"},
		{Kind: coupling.Linkname, File: "internal/web/b.go", Line: 7, Name: "now"},
	} {
		project.AddReference(web, store, each)
	}
	refer(project, web, coupling.Package{ImportPath: "net/http"}, coupling.Linkname)

	const header = "\n### Worst Balanced Couplings\n\n10 of 11 couplings between packages of the project, from the lowest score.\n\n" +
		"| Source | Target | Strength | Distance | Volatility | Score | Classification | Strongest Reference |\n" +
		"|---|---|---|---|---|---|---|---|\n"
	var rows strings.Builder
	for i := range 9 {
		_, _ = fmt.Fprintf(&rows, "| `./internal/web` | `./internal/m%d` | Functional | Different | High | 0.25 | ❌ Pain Zone | VariableWrite of `Name` at internal/web/file.go:7 |\n", i)
	}
	expect(t, Report{Summary: Summary{Project: project}}, header+rows.String()+
		"| `./internal/web` | `./store` | Intrusive | Different | High | 0.50 | ❌ Pain Zone | Linkname of `now` at internal/web/b.go:7 |\n\n")
}

func TestAReferenceWithNoNameIsShownByItsPlace(t *testing.T) {
	project := coupling.NewProject(module)
	project.AddReference(in("internal/order"), in("internal/store"), coupling.Reference{Kind: coupling.BareImport, File: "internal/order/a.go", Line: 3})

	expect(t, Report{Summary: Summary{Project: project}}, " | BareImport at internal/order/a.go:3 |\n")
}
