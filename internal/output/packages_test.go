package output

import (
	"fmt"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestThePackagesWithTheMostCouplingsComeWithWhatIsKnownOfThem(t *testing.T) {
	project := analyzed(module)
	hub, lone, outsider := in("hub"), in("lone"), in("outsider")
	for pkg, traits := range map[coupling.Package]coupling.Traits{
		hub:      {Functions: 12, Types: 3, Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 1}},
		lone:     {Functions: 200, Types: 90},
		outsider: {Volatility: coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true, Commits: 60}},
	} {
		traits.Directory = directoryOf(pkg)
		project.AddPackage(pkg)
		project.Describe(pkg, traits)
	}
	for _, outside := range []string{"fmt", "io", "os", "net/http"} {
		refer(project, outsider, coupling.Package{ImportPath: outside}, coupling.Call)
		refer(project, outsider, coupling.Package{ImportPath: outside}, coupling.FieldRead)
	}
	refer(project, hub, coupling.Package{ImportPath: "fmt"}, coupling.Call)
	refer(project, hub, outsider, coupling.Call)
	refer(project, hub, outsider, coupling.FieldRead)
	refer(project, outsider, hub, coupling.Call)
	refer(project, lone, hub, coupling.Call)

	expect(t, Report{Summary: Summary{Project: project}}, backquoted(`
## Package Statistics

3 of 3 packages, from the one with the most couplings inside the project.

| Package | Functions | Types | Depends On | Depended On By | Uses Outside the Project | Volatility |
|---|---|---|---|---|---|---|
| './hub' | 12 | 3 | 1 | 2 | 1 | Low (1 commit) |
| './outsider' | 0 | 0 | 1 | 1 | 4 | Medium (declared) |
| './lone' | 200 | 90 | 1 | 0 | 0 | Unknown (no evidence) |

`))
}

func TestTheSubdomainIsShownWhenOneOfThePackagesHasIt(t *testing.T) {
	for _, row := range []string{
		"| Package | Subdomain | Functions |",
		"| `./internal/order` | Core | 0 | 0 | 2 | 1 | 1 | High (Core subdomain) |",
		"| `./internal/store` | Generic | 130 | 12 | 0 | 4 | 0 | Low (Generic subdomain) |",
		"| `./internal/store/sql` | — | 0 | 0 | 1 | 1 | 1 | Unknown (at least 3 commits) |",
	} {
		expect(t, Report{Summary: Summary{Project: shop()}}, "\n"+row)
	}
}

func TestTheStatisticsAreOfTwentyPackages(t *testing.T) {
	project := analyzed(module)
	for i := range 21 {
		project.AddPackage(in(fmt.Sprintf("p%02d", 20-i)))
	}
	refer(project, in("p20"), in("p19"), coupling.Call)
	project.Describe(in("p18"), coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core}}) // not shown

	got := written(t, Report{Summary: Summary{Project: project}})

	_, statistics, _ := strings.Cut(got, "\n## Package Statistics\n\n20 of 21 packages, from the one with the most couplings inside the project.\n")
	if strings.Contains(statistics, "| Subdomain |") {
		t.Errorf("no package that is shown has a subdomain, and the report has a column for it:\n%s", got)
	}
	var shown []string
	for _, line := range strings.Split(statistics, "\n") {
		if name, isRow := strings.CutPrefix(line, "| `"+module+"/"); isRow {
			shown = append(shown, name[:3])
		}
	}
	want := "p19 p20 p00 p01 p02 p03 p04 p05 p06 p07 p08 p09 p10 p11 p12 p13 p14 p15 p16 p17"
	if strings.Join(shown, " ") != want {
		t.Errorf("the packages are %v, want %s in the report\n%s", shown, want, got)
	}
}

func TestAProjectWithNoPackageHasNoStatistics(t *testing.T) {
	if got := written(t, Report{Summary: Summary{Project: coupling.NewProject(module)}}); strings.Contains(got, "Package Statistics") {
		t.Errorf("the report of a project with no package is\n%s", got)
	}
}
