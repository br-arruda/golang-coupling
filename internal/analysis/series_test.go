package analysis_test

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
)

func seriesOf(t *testing.T, options analysis.Options, points int) *analysis.Series {
	t.Helper()
	if options.Present.IsZero() {
		options.Present = present
	}
	series, err := analysis.SeriesOf(options, points)
	if err != nil {
		t.Fatal(err)
	}
	return series
}

// analyzedAt analyzes the moment from a copy of its files in a temporary directory.
func analyzedAt(t *testing.T, moment analysis.Moment) *analysis.Analysis {
	t.Helper()
	got, err := moment.Run(realDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheMomentsOfASeriesAreSpreadEvenlyFromTheOldestCommitToTheNewest(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable) // of nine days before
	days := daysBack(9)
	slices.Reverse(days)
	commitChangesAt(t, repository, days, filepath.Join(repository, "internal", "web", "web.go"))
	for points, want := range map[int][]int{ // the days before the present
		1: {0}, 2: {9, 0}, 3: {9, 5, 0}, 4: {9, 6, 3, 0}, 9: {9, 8, 7, 6, 5, 4, 3, 2, 0}, 10: {9, 8, 7, 6, 5, 4, 3, 2, 1, 0}, 12: {9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
	} {
		series := seriesOf(t, analysis.Options{Path: repository}, points)

		var got []int
		for _, moment := range series.Moments {
			got = append(got, int(present.Sub(moment.Date)/(24*time.Hour)))
		}
		if !slices.Equal(got, want) || series.Commits != 10 || series.IsCut || len(series.Uncommitted) != 0 {
			t.Errorf("with %d points the moments are of %v days before, among %d commits, want %v and 10", points, got, series.Commits, want)
		}
	}
}

func TestTheCommitsOfASeriesAreThoseThatChangedWhatIsAnalyzed(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/all\n", "shop/go.mod": "module example.com/shop\n", "shop/shop.go": "package shop\n"}
	files[".coupling.toml"] = "[analysis]\nexclude = ['shop/left/**']\n"
	repository := repositoryOf(t, files) // of nine days before
	for day, file := range []string{
		"shop/README.md", "main.go", "shop/new/new.go", "shop/shop_test.go", "shop/left/a.go", "shop/testdata/a.go", "shop/go.mod", "shop/go.sum", "go.mod",
	} {
		commitChangeAt(t, repository, present.AddDate(0, 0, day-8), filepath.Join(repository, filepath.FromSlash(file)))
	}

	series := seriesOf(t, analysis.Options{Path: filepath.Join(repository, "shop")}, 12)

	var got []int
	for _, moment := range series.Moments {
		got = append(got, int(present.Sub(moment.Date)/(24*time.Hour)))
	}
	if want := []int{9, 6, 2}; !slices.Equal(got, want) || series.Commits != 3 || series.Behind != 2 {
		t.Errorf("the moments are of %v days before, among %d commits, %d behind HEAD; want those of %v, 3 and 2", got, series.Commits, series.Behind, want)
	}
	later := present.AddDate(1, 0, -1)
	_, err := analysis.SeriesOf(analysis.Options{Path: filepath.Join(repository, "shop"), Typed: "shop/...", Months: 12, Present: later}, 12)
	const says = "the repository has no commit in the last 12 months that changed a Go file or a go.mod in shop/..., tests aside"
	if !errors.Is(err, churn.ErrNoCommit) || err.Error() != says {
		t.Errorf("the error of a window where nothing of the directory changed is %v, want %q", err, says)
	}
}

func TestAMomentIsAnalyzedAsTheDirectoryWasOnItsDayWithTheConfigurationOfNow(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	files["internal/tax/tax.go"] = "package tax\n"
	repository := repositoryOf(t, files)
	rates := filepath.Join(repository, "internal", "rates", "now.go")
	var months []time.Time
	for month := range 5 {
		months = append(months, present.AddDate(0, month+3, 0))
	}
	commitChangesAt(t, repository, months, rates, filepath.Join(repository, "internal", "tax", "tax.go"))
	now := present.AddDate(0, 7, 0)
	checkout := filepath.Join(realDirectory(t), filepath.Base(repository))
	git(t, repository, "clone", "--quiet", "--no-local", ".", checkout)
	for _, root := range []string{repository, checkout} {
		write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ngeneric = ['internal/tax']\n")
	}
	options := analysis.Options{Path: repository, Months: 4, AllIssues: true, Present: now}

	moments := seriesOf(t, options, 12).Moments

	if len(moments) != 5 {
		t.Fatalf("the moments are %v, want the five of the window", moments)
	}
	for _, moment := range moments {
		git(t, checkout, "checkout", "--quiet", moment.Name)
		want := run(t, analysis.Options{Path: checkout, Months: 4, AllIssues: true, Present: moment.Date})

		got := analyzedAt(t, moment)

		if !reflect.DeepEqual(got.Report, want.Report) || got.History != want.History || got.Name != want.Name || !reflect.DeepEqual(got.Manifest, want.Manifest) {
			t.Errorf("the analysis of the commit of %s is\n%+v\nwant that of a checkout on its day\n%+v", moment.Date, got, want)
		}
	}
	if first, last := analyzedAt(t, moments[0]).History.Counted, analyzedAt(t, moments[4]).History.Counted; first != 2 || last != 5 {
		t.Errorf("the first moment has a history of %d commits and the last one of %d, want 2, one of them before the series, and 5", first, last)
	}
}

func TestASeriesWritesNothingInTheRepository(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable)
	commitChange(t, repository, filepath.Join(repository, "internal", "web", "web.go"))
	settle(t, repository)
	before := stateOf(t, repository)

	for _, moment := range seriesOf(t, analysis.Options{Path: repository}, 12).Moments {
		analyzedAt(t, moment)
	}

	if after := stateOf(t, repository); !maps.Equal(after, before) {
		t.Errorf("the files of the repository were\n%v\nand are\n%v", before, after)
	}
}

func TestTheReasonWhyAMomentCannotBeAnalyzedNamesNoRevision(t *testing.T) {
	repository := repositoryOf(t, map[string]string{"README.md": "Shop.\n"})
	add := func(files map[string]string) { commitFiles(t, repository, files) }
	add(map[string]string{"shop/a.go": "package shop\n"})
	add(map[string]string{"shop/a.go": ""})
	add(map[string]string{"shop/go.mod": "module example.com/shop\n", "shop/a_test.go": "package shop\n"})
	add(map[string]string{"shop/b.go": "package shop\n"})
	t.Chdir(repository)

	var got []string
	for _, moment := range seriesOf(t, analysis.Options{Path: "shop", Typed: "./shop/..."}, 12).Moments {
		found, err := moment.Run(realDirectory(t))
		if err != nil {
			got = append(got, err.Error())
		} else {
			got = append(got, found.Name)
		}
	}

	want := []string{
		"the directory ./shop/... is not in a Go module", "the directory ./shop/... did not exist",
		"no Go package was found in ./shop/...: 1 Go file was passed over (tests: 1)", "example.com/shop",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the moments give\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestASeriesIsCutWhereTheHistoryOfAShallowCloneStarts(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable)
	commitChanges(t, repository, 3, filepath.Join(repository, "internal", "web", "web.go"))
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, repository, "clone", "--quiet", "--no-local", "--depth=2", repository, clone)

	series := seriesOf(t, analysis.Options{Path: clone}, 12)

	if !series.IsCut || series.Commits != 2 || series.Oldest != series.Moments[0].Commit || len(series.Moments) != 2 {
		t.Fatalf("the series is %+v, want one that is cut, of 2 commits", series)
	}
	if got := analyzedAt(t, series.Moments[0]); !got.History.Cut || got.Report.UnknownVolatility != 1 {
		t.Errorf("the first moment is %+v, want one with a history that is cut and a volatility that is not known", got.Report)
	}
}

func TestTheFilesThatAreNotCommittedAreInNoMomentAndAreTold(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	files[".coupling.toml"] = "[analysis]\nexclude = ['internal/left/**']\n"
	repository := repositoryOf(t, files)
	for _, file := range []string{"internal/web/web.go", "internal/web/web_test.go", "internal/new/new.go", "internal/left/a.go", "testdata/a.go", "README.md"} {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), "package other\n")
	}

	series := seriesOf(t, analysis.Options{Path: filepath.Join(repository, "internal")}, 12)

	if want := []string{"new/new.go", "web/web.go"}; !slices.Equal(series.Uncommitted, want) {
		t.Errorf("the files that are not committed are %q, want %q", series.Uncommitted, want)
	}
	if got := analyzedAt(t, series.Moments[0]).Report; got.InternalCouplings != 1 {
		t.Errorf("the report of the commit has %d couplings, want the one that is committed", got.InternalCouplings)
	}
}

const takenAtAMoment = "1 file that no revision has was taken with what the checkout has now, so what changed in such a file, and whether it was there " +
	"at the time, is not told: 1 that git ignores (gen/g.go)."

// noteOf is the text of the note with this name, empty when there is none.
func noteOf(found *analysis.Analysis, name string) string {
	for _, each := range found.Manifest.Notes {
		if each.Name == name {
			return each.Text
		}
	}
	return ""
}

func TestTheNewestMomentOfACleanTreeIsTheAnalysisOfNow(t *testing.T) {
	t.Parallel()
	links := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", "gen/gen.go": "package gen\n\nvar X int\n", "set.txt": writesTheGenerated, "to-set": "../set.txt"})
	git(t, links, "update-index", "--add", "--cacheinfo", "120000,"+objectOf(t, links, "HEAD:to-set")+",web/set.go")
	git(t, links, "commit", "--quiet", "--message", "a link")
	generates := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": writesTheGenerated, ".gitignore": "/gen/\n", ".coupling.toml": "[subdomains]\ncore = ['gen']\n",
	})
	write(t, filepath.Join(generates, "gen", "g.go"), "package gen\n\nvar X int\n")
	for name, test := range map[string]struct {
		path, note string
		grade      balance.Grade
	}{
		"code that git ignores":        {generates, takenAtAMoment, balance.GradeD},
		"every other input":            {everyInput(t, false), "", balance.GradeD},
		"a checkout that has no links": {checkoutOf(t, links, "-c", "core.symlinks=false"), "", balance.GradeB},
		"a sparse checkout":            {sparseShop(t, repositoryOf(t, shopWithACommand), "cmd"), "", balance.GradeB},
	} {
		t.Run(name, func(t *testing.T) {
			options := analysis.Options{Path: test.path, AllIssues: true}
			moments := seriesOf(t, options, 1).Moments
			options.Present = moments[0].Date
			now := run(t, options)

			got := analyzedAt(t, moments[0])

			if !reflect.DeepEqual(got.Report, now.Report) || got.Files != now.Files || got.Report.Grade != test.grade {
				t.Errorf("the newest moment is\n%+v\nwant the grade %s and the analysis of now\n%+v", got, test.grade, now)
			}
			if note := noteOf(got, "files-of-no-revision"); test.note != "" && note != test.note {
				t.Errorf("the note is %q, want %q", note, test.note)
			}
		})
	}
}

// The code of now is at every moment, also at one from before it was there or before what it needs was. Its notes tell.
func TestAnOlderMomentHasTheIgnoredCodeOfNow(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", ".gitignore": "/gen/\n", ".coupling.toml": "[subdomains]\ncore = ['gen', 'rates']\n",
	})
	commitFiles(t, repository, map[string]string{"rates/r.go": "package rates\n\nvar Current int\n"})
	commitFiles(t, repository, map[string]string{"web/web.go": writesTheGenerated})
	commitFiles(t, repository, map[string]string{"go.mod": "module example.com/shop/v2\n", "web/web.go": strings.ReplaceAll(writesTheGenerated, "shop/", "shop/v2/")})
	write(t, filepath.Join(repository, "gen", "g.go"), "package gen\n\nimport \"example.com/shop/v2/rates\"\n\nvar X int\n\nfunc Set() { rates.Current = X }\n")

	var got []string
	for _, moment := range seriesOf(t, analysis.Options{Path: repository}, 12).Moments {
		found := analyzedAt(t, moment)
		got = append(got, fmt.Sprintf("%d packages, %d couplings: %s", len(found.Project.Packages()), found.Report.InternalCouplings, noteOf(found, "outside-packages-not-read")))
		wantNote(t, noteOf(found, "files-of-no-revision"), takenAtAMoment)
	}

	want := []string{
		// The package that the code of now imports was not there, so it is as one from outside.
		"2 packages, 0 couplings: The packages outside the project were not read, so references that pass through their types may be missing.",
		"3 packages, 1 couplings: ", "3 packages, 2 couplings: ", "3 packages, 2 couplings: ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the moments have\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAMomentWithoutTheModuleOfTheIgnoredCodeSaysThatItsCouplingsAreNotThere(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/all\n", "all.go": "package all\n", ".gitignore": "gen/\n"})
	commitFiles(t, repository, map[string]string{"shop/go.mod": "module example.com/shop\n", "shop/rates/r.go": "package rates\n\nvar X int\n"})
	write(t, filepath.Join(repository, "shop", "gen", "g.go"), "package gen\n\nimport \"example.com/shop/rates\"\n\nfunc Set() { rates.X = 1 }\n")

	moments := seriesOf(t, analysis.Options{Path: repository}, 12).Moments

	before, after := analyzedAt(t, moments[0]), analyzedAt(t, moments[1])
	wantNote(t, noteOf(before, "files-of-no-revision"), "1 file that no revision has (shop/gen/g.go) is of a module, or imports one, that the revision did not have, so its couplings there are not at this point.")
	if before.Report.InternalCouplings != 0 || after.Report.InternalCouplings != 1 {
		t.Errorf("the moments have %d and %d couplings, want none before the module was there and 1 after", before.Report.InternalCouplings, after.Report.InternalCouplings)
	}
}

func TestASeriesThatCannotStartSaysWhy(t *testing.T) {
	t.Parallel()
	outside, old := directoryOf(t, writesAVariable), repositoryOf(t, writesAVariable)
	for _, test := range []struct {
		options analysis.Options
		is      error
		says    string
	}{
		{analysis.Options{Path: outside, Present: present}, churn.ErrNoRepository, outside + " is not inside a git repository"},
		{analysis.Options{Path: old, Present: present.AddDate(1, 0, 0)}, churn.ErrNoCommit, "the repository has no commit in the last 6 months; the last one is of 2026-08-22"},
	} {
		series, err := analysis.SeriesOf(test.options, 12)

		if series != nil || !errors.Is(err, test.is) || fmt.Sprint(err) != test.says {
			t.Errorf("the series is %+v and the error %v, want only %q", series, err, test.says)
		}
	}
}

func TestTheLinksThatAMomentDoesNotReadAreToldWithNoWordOnAComparison(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable)
	git(t, repository, "config", "core.symlinks", "true") // where it is false, as on Windows, a moment has a file in the place of the link
	git(t, repository, "update-index", "--add", "--cacheinfo", "120000,"+objectOf(t, repository, "HEAD:internal/web/web.go")+",internal/web/link.go")
	git(t, repository, "commit", "--quiet", "--message", "a link")

	moments := seriesOf(t, analysis.Options{Path: repository}, 1).Moments
	notes := analyzedAt(t, moments[0]).Manifest.Notes

	if got := notes[len(notes)-1].Text; got != "Not read of the revision: 1 link to a file (internal/web/link.go), so the couplings in the code there are unknown." {
		t.Errorf("the last note says %q", got)
	}
}
