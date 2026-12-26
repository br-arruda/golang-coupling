package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// arrived is a project with a package that has 3 of its 5 files from two directories, and that would be High in place of Low, and with one
// that stayed.
func arrived() *coupling.Project {
	project := analyzed(module)
	for _, each := range []string{"internal/order", "internal/store"} {
		project.AddPackage(in(each))
		traits := coupling.Traits{Directory: directoryOf(in(each)), Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 2, Days: 1}}
		if each == "internal/order" {
			traits.Arrival = &coupling.Arrival{
				Files: 5, From: []coupling.Origin{
					{Directory: "./internal/old", Files: []coupling.ArrivedFile{
						{Path: "internal/order/a.go", Was: "internal/old/a.go"}, {Path: "internal/order/b.go", Was: "internal/old/b.go", IsChanged: true}}},
					{Directory: "../sale", Files: []coupling.ArrivedFile{{Path: "internal/order/c.go", Was: "../sale/d.go"}}},
				},
				Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 40, Days: 30},
			}
		}
		project.Describe(in(each), traits)
	}
	return project
}

func TestTheReportHasThePackagesWithFilesFromElsewhereBelowThoseOfHighVolatility(t *testing.T) {
	report := Report{Summary: Summary{Project: arrived()}}

	expect(t, report, "\n### Packages with High Volatility\n\nNo package has High volatility.\n\n"+
		"### Packages with Files from Other Directories\n\n"+
		"The commits that changed these files where they were count for the directory that had them, and neither for the volatility of the package "+
		"nor for the grade. That these are the same files is inferred: they have the same text or, those with changes, all of it but the package clause, or the same name and most of the lines.\n\n"+
		"| Package | Files | Of These, Came Within the Window | Volatility | With Their Commits There |\n|---|---|---|---|---|\n"+
		"| `./internal/order` | 5 | 2 from `./internal/old` (1 with changes), 1 from `../sale` | Low (2 commits) | High (40 commits) |\n\n"+
		"### Files That Changed Together\n")
}

func TestTheDocumentsHaveWhatIsInferredOfThePackageApartFromWhatWasCounted(t *testing.T) {
	const inferred = `"files_from_elsewhere":{"is_inferred":true,"files_of_package":5,"came_from":[{"directory":"internal/old","files":[` +
		`{"file_path":"internal/order/a.go","file_path_there":"internal/old/a.go","has_same_text":true},` +
		`{"file_path":"internal/order/b.go","file_path_there":"internal/old/b.go","has_same_text":false}]},` +
		`{"directory":"../sale","files":[{"file_path":"internal/order/c.go","file_path_there":"../sale/d.go","has_same_text":true}]}],` +
		`"commits_with_theirs":40,"days_with_theirs":30,"level_with_theirs":"High"}`
	const counted = `"volatility":{"level":"Low","basis":"History","history":{"commits":2,"days":1,"is_cut":false}`

	packages := field(t, documentWith(arrived()), "packages")

	if !strings.Contains(packages, counted+","+inferred+"}") || !strings.Contains(packages, counted+"}") {
		t.Errorf("the packages are\n%s\nwant one with\n%s\nand one without", packages, inferred)
	}
	if got := panelFields(t, panelOf(arrived()))["packages"]; strings.Count(got, inferred) != 1 || !strings.Contains(got, `"volatility":{"level":"Low","basis":"2 commits"`) {
		t.Errorf("the packages of the panel are\n%s\nwant once in them\n%s", got, inferred)
	}
}

// The notes of now say where the files came from, so those of the revision only say what follows for the issues.
func TestAComparisonDoesNotTellAgainWhereAPackageCameFrom(t *testing.T) {
	const ends = " This is inferred from what the packages declare. An issue that neither the directories nor the import paths find there is looked for where the code was."
	for want, moves := range map[string][]coupling.PackageMove{
		"1 package has its code from another directory of the baseline (./internal/order)." + ends: {{Was: "./internal/old", Now: "./internal/order"}},
		"2 packages have their code from other directories of the baseline (./internal/order came from ./internal/first and ./internal/store came from ./b)." + ends: {
			{Was: "./internal/first", Now: "./internal/order"}, {Was: "./b", Now: "./internal/store"}},
	} {
		comparison := changed()
		comparison.Project, comparison.Baseline.Moves = arrived(), inferred(moves)

		expect(t, comparison, "\n  - "+want+"\n")
		expect(t, ratchetOf(comparison, balance.High), "\n  - "+want+"\n")
	}
}
