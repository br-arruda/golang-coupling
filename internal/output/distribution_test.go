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

const worstHeader = "| Source | Target | Strength | Distance | Volatility | Score | Classification | Strongest Reference |\n" +
	"|---|---|---|---|---|---|---|---|\n"

func TestTheWorstBalancedCouplingsAreTheTenOfTheLowestScore(t *testing.T) {
	project := analyzed(module)
	web, store := declared(project, "internal/web", coupling.LowVolatility), declared(project, "store", coupling.HighVolatility)
	refer(project, web, declared(project, "internal/a", coupling.LowVolatility), coupling.Call)
	refer(project, web, declared(project, "internal/b", coupling.MediumVolatility), coupling.VariableWrite)
	for i := range 9 {
		refer(project, web, declared(project, fmt.Sprintf("internal/m%d", 8-i), coupling.HighVolatility), coupling.VariableWrite)
	}
	for _, each := range []coupling.Reference{
		{Kind: coupling.FieldRead, File: "internal/web/a.go", Line: 1, Name: "Item.ID"},
		{Kind: coupling.UnsafeConversion, File: "internal/web/b.go", Line: 9, Name: "Item"},
		{Kind: coupling.Linkname, File: "internal/web/b.go", Line: 7, Name: "now"},
	} {
		project.AddReference(web, store, each)
	}
	refer(project, web, coupling.Package{ImportPath: "net/http"}, coupling.Linkname)

	const start = "\n### Worst Balanced Couplings\n\n" +
		"Below a score of 1: 11 of 12 couplings between packages of the project; the first 10 are listed, from the lowest score.\n\n"
	var rows strings.Builder
	for i := range 9 {
		_, _ = fmt.Fprintf(&rows, "| `./internal/web` | `./internal/m%d` | Functional | Different | High | 0.00 | ❌ Pain Zone | VariableWrite of `Name` at internal/web/file.go:7 |\n", i)
	}
	expect(t, Report{Summary: Summary{Project: project}}, start+worstHeader+rows.String()+
		"| `./internal/web` | `./store` | Intrusive | Different | High | 0.00 | ❌ Pain Zone | Linkname of `now` at internal/web/b.go:7 |\n\n")
}

func TestACouplingThatScoresOneIsNotAmongTheWorst(t *testing.T) {
	project := analyzed(module)
	web := declared(project, "internal/web", coupling.LowVolatility)
	refer(project, web, declared(project, "internal/a", coupling.HighVolatility), coupling.Call)

	expect(t, Report{Summary: Summary{Project: project}},
		"\n### Worst Balanced Couplings\n\nEvery coupling between packages of the project scores 1, so none is listed.\n\n## Package Statistics\n")

	refer(project, web, declared(project, "internal/b", coupling.MediumVolatility), coupling.VariableWrite)
	refer(project, web, declared(project, "internal/c", coupling.HighVolatility), coupling.VariableWrite)

	expect(t, Report{Summary: Summary{Project: project}}, "\n### Worst Balanced Couplings\n\n"+
		"Below a score of 1: 2 of 3 couplings between packages of the project, from the lowest score.\n\n"+worstHeader+
		"| `./internal/web` | `./internal/c` | Functional | Different | High | 0.00 | ❌ Pain Zone | VariableWrite of `Name` at internal/web/file.go:7 |\n"+
		"| `./internal/web` | `./internal/b` | Functional | Different | Medium | 0.50 | 🤔 Acceptable | VariableWrite of `Name` at internal/web/file.go:7 |\n\n")
}

func TestAmongTheWorstOfOneScoreThoseThatAreStrongAndFarComeFirst(t *testing.T) {
	project := analyzed(module)
	api, web := declared(project, "internal/api", coupling.LowVolatility), declared(project, "internal/web", coupling.LowVolatility)
	hot, warm := declared(project, "store", coupling.HighVolatility), declared(project, "mail", coupling.MediumVolatility)
	refer(project, api, declared(project, "internal/api/dtos", coupling.HighVolatility), coupling.FieldRead)
	refer(project, api, declared(project, "internal/api/log", coupling.MediumVolatility), coupling.FieldRead)
	refer(project, web, hot, coupling.VariableWrite)
	refer(project, web, warm, coupling.VariableWrite)
	refer(project, api, hot, coupling.VariableWrite)

	expect(t, Report{Summary: Summary{Project: project}}, worstHeader+
		"| `./internal/api` | `./store` | Functional | Different | High | 0.00 | ❌ Pain Zone | VariableWrite of `Name` at internal/api/file.go:7 |\n"+
		"| `./internal/web` | `./store` | Functional | Different | High | 0.00 | ❌ Pain Zone | VariableWrite of `Name` at internal/web/file.go:7 |\n"+
		"| `./internal/api` | `./internal/api/dtos` | Model | Adjacent | High | 0.00 | 🔍 Local Complexity | FieldRead of `Name` at internal/api/file.go:7 |\n"+
		"| `./internal/web` | `./mail` | Functional | Different | Medium | 0.50 | 🤔 Acceptable | VariableWrite of `Name` at internal/web/file.go:7 |\n"+
		"| `./internal/api` | `./internal/api/log` | Model | Adjacent | Medium | 0.50 | 🤔 Acceptable | FieldRead of `Name` at internal/api/file.go:7 |\n\n")
}

// declared is the package of this directory, for which the project declares this volatility.
func declared(project *coupling.Project, directory string, volatility coupling.Volatility) coupling.Package {
	pkg := in(directory)
	project.AddPackage(pkg)
	project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg), Volatility: coupling.VolatilityEvidence{Override: volatility}})
	return pkg
}

func TestAReferenceWithNoNameIsShownByItsPlace(t *testing.T) {
	project := coupling.NewProject(module)
	project.AddReference(in("internal/order"), in("internal/order/tax"), coupling.Reference{Kind: coupling.BareImport, File: "internal/order/a.go", Line: 3})

	expect(t, Report{Summary: Summary{Project: project}}, " | BareImport at internal/order/a.go:3 |\n")
}
