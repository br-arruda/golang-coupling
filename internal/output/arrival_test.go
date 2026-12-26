package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// arrived is a project with a package that has 4 of its 6 files from two directories, that is Medium in place of Low with those of three and
// that would be High with those of the other, and with one that stayed.
func arrived() *coupling.Project {
	project := analyzed(module)
	for _, each := range []string{"internal/order", "internal/store"} {
		project.AddPackage(in(each))
		traits := coupling.Traits{Directory: directoryOf(in(each)), Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 2, Days: 1}}
		if each == "internal/order" {
			traits.Volatility.Commits, traits.Volatility.Days = 9, 5
			traits.Arrival = &coupling.Arrival{
				Files: 6, From: []coupling.Origin{
					{Directory: "./internal/old", Files: []coupling.ArrivedFile{
						{Path: "internal/order/a.go", Was: "internal/old/a.go", IsCounted: true}, {Path: "internal/order/b.go", Was: "internal/old/b.go", IsChanged: true, IsCounted: true}, {Path: "internal/order/e.go", Was: "internal/old/e.go", IsChanged: true}}},
					{Directory: "../sale", Files: []coupling.ArrivedFile{{Path: "internal/order/c.go", Was: "../sale/d.go", IsCounted: true}}},
				},
				Without: coupling.VolatilityEvidence{HistoryRead: true, Commits: 2, Days: 1},
				WithAll: coupling.VolatilityEvidence{HistoryRead: true, Commits: 40, Days: 30},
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
		"The volatility of a package, and the grade, count the commits that changed these files where they were, but for those that are not counted. "+
		"That a file is the same is inferred: a commit removed the one and added the other with the same text or, those with changes, the same name and nearly all of the lines. "+
		"One that got another name too counts only with nothing but its package clause and its comments changed, and as the one file that left its directory and the one that came. "+
		"None is counted with fewer lines, though most, or where another file of the project had them too.\n\n"+
		"| Package | Files | Of These, Came Within the Window | Volatility | Without Their Commits There | With Those Not Counted |\n|---|---|---|---|---|---|\n"+
		"| `./internal/order` | 6 | 2 from `./internal/old` (1 with changes); 1 from `../sale`; 1 from `./internal/old` (1 with changes), not counted | "+
		"Medium (9 commits) | Low (2 commits) | High (40 commits) |\n\n"+
		"### Files That Changed Together\n")
}

func TestTheDocumentsHaveWhatIsInferredOfThePackageApartFromWhatWasCounted(t *testing.T) {
	const inferred = `"files_from_elsewhere":{"is_inferred":true,"files_of_package":6,"came_from":[{"directory":"internal/old","files":[` +
		`{"file_path":"internal/order/a.go","file_path_there":"internal/old/a.go","has_same_text":true,"is_counted":true},` +
		`{"file_path":"internal/order/b.go","file_path_there":"internal/old/b.go","has_same_text":false,"is_counted":true},` +
		`{"file_path":"internal/order/e.go","file_path_there":"internal/old/e.go","has_same_text":false,"is_counted":false}]},` +
		`{"directory":"../sale","files":[{"file_path":"internal/order/c.go","file_path_there":"../sale/d.go","has_same_text":true,"is_counted":true}]}],` +
		`"without_theirs":{"commits":2,"days":1,"level":"Low"},"with_all_of_theirs":{"commits":40,"days":30,"level":"High"}}`
	const counted = `"volatility":{"level":"Medium","basis":"History","history":{"commits":9,"days":5,"is_cut":false}`
	const stayed = `"volatility":{"level":"Low","basis":"History","history":{"commits":2,"days":1,"is_cut":false}}`

	packages := field(t, documentWith(arrived()), "packages")

	if !strings.Contains(packages, counted+","+inferred+"}") || !strings.Contains(packages, stayed) {
		t.Errorf("the packages are\n%s\nwant one with\n%s\nand one without", packages, inferred)
	}
	if got := panelFields(t, panelOf(arrived()))["packages"]; strings.Count(got, inferred) != 1 || !strings.Contains(got, `"volatility":{"level":"Medium","basis":"9 commits"`) {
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
