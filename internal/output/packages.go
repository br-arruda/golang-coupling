package output

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// maxPackages is how many packages the statistics show.
const maxPackages = 20

// packages tells what is known of the packages with the most couplings inside the project.
func (r Report) packages() string {
	all := r.Project.Packages()
	if len(all) == 0 {
		return ""
	}
	couplings := func(pkg coupling.Package) int {
		return len(r.Project.Dependencies(pkg)) + len(r.Project.Dependents(pkg))
	}
	// They come by name, which is how those with as many couplings stay.
	slices.SortStableFunc(all, func(a, b coupling.Package) int { return cmp.Compare(couplings(b), couplings(a)) })
	shown := all[:min(maxPackages, len(all))]
	return joined("\n", "## Package Statistics\n",
		fmt.Sprintf("%d of %s, from the one with the most couplings inside the project.\n",
			len(shown), numbered(len(all), "%d package", "%d packages")),
		r.statistics(shown, slices.ContainsFunc(shown, r.hasSubdomain)))
}

func (r Report) hasSubdomain(pkg coupling.Package) bool { return r.evidence(pkg).Subdomain != "" }

func (r Report) evidence(pkg coupling.Package) coupling.VolatilityEvidence {
	traits, _ := r.Project.Traits(pkg)
	return traits.Volatility
}

func (r Report) statistics(packages []coupling.Package, withSubdomain bool) string {
	_, outside := r.couplings()
	used := countBy(outside, func(c coupling.Coupling) coupling.Package { return c.Source })
	header := []string{"Package", "Functions", "Types", "Depends On", "Depended On By", "Uses Outside the Project", "Volatility"}
	if withSubdomain {
		header = slices.Insert(header, 1, "Subdomain")
	}
	var rows [][]string
	for _, pkg := range packages {
		traits, _ := r.Project.Traits(pkg)
		row := []string{r.quoted(pkg), fmt.Sprint(traits.Functions), fmt.Sprint(traits.Types),
			fmt.Sprint(len(r.Project.Dependencies(pkg))), fmt.Sprint(len(r.Project.Dependents(pkg))),
			fmt.Sprint(used[pkg]), volatilityOf(traits.Volatility)}
		if withSubdomain {
			row = slices.Insert(row, 1, cmp.Or(string(traits.Volatility.Subdomain), "—"))
		}
		rows = append(rows, row)
	}
	return table(header, rows)
}

// volatilityOf is the level of a package with what it rests on.
func volatilityOf(evidence coupling.VolatilityEvidence) string {
	return fmt.Sprintf("%s (%s)", evidence.Volatility(), basisOf(evidence))
}

func basisOf(evidence coupling.VolatilityEvidence) string {
	switch evidence.Basis() {
	case coupling.SubdomainBasis:
		return string(evidence.Subdomain) + " subdomain"
	case coupling.OverrideBasis:
		return "declared"
	case coupling.HistoryBasis:
		return commitsOf(evidence)
	default:
		return "no history"
	}
}

// commitsOf gives the commits of a package, a lower bound when the history is cut.
func commitsOf(evidence coupling.VolatilityEvidence) string {
	commits := numbered(evidence.Commits, "%d commit", "%d commits")
	if evidence.HistoryCut {
		return "at least " + commits
	}
	return commits
}
