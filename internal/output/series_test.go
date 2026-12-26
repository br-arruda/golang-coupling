package output

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// pointOf is a point of that day of July, in the evening of a place to the west, with these numbers and these notes.
func pointOf(day int, commit string, report balance.Report, packages []string, notes ...manifest.Note) Point {
	project := analyzed(module)
	for _, name := range packages {
		project.AddPackage(in(name))
	}
	summary := Summary{Name: "shop", Project: project, Report: report, Manifest: manifest.Manifest{
		BlindSpots: []manifest.BlindSpot{{Name: "a-blind-spot", Description: "Never seen."}}, Notes: notes,
	}}
	at := time.Date(2026, time.July, day-1, 22, 30, 0, 0, time.FixedZone("", -3*3600))
	return NewPoint(commit, at, summary, balance.History{Read: true, Months: 6, Counted: day})
}

func series() Series {
	everywhere, late := manifest.Note{Name: "outside", Text: "Not read."}, manifest.Note{Name: "late", Text: "Only at the last."}
	wide := func(text string) manifest.Note { return manifest.Note{Name: "wide", Text: text} }
	return Series{
		Points: []Point{
			pointOf(1, "aaaaaaaaaaaaaaaaaaaa", balance.Report{Grade: balance.GradeB, Score: 0.9164, InternalCouplings: 12, UnknownVolatility: 12},
				[]string{"a", "b"}, everywhere, wide("1 of 2.")),
			pointOf(2, "bbbbbbbbbbbbbbbbbbbb", balance.Report{Grade: balance.GradeA, Score: 0.9996, InternalCouplings: 13}, []string{"a", "b"}, everywhere),
			pointOf(9, "cccccccccccccccccccc", balance.Report{Grade: balance.GradeC, Score: 0.9031, InternalCouplings: 20, Issues: append(
				issuesOf(balance.High, 1), append(diagnosticsOf(balance.Medium), issuesOf(balance.Low, 3)...)...)},
				[]string{"a", "b", "c"}, everywhere, wide("3 of 9."), late),
		},
		Skipped: []Skipped{{Commit: "dddddddddddddddddddd", Date: time.Date(2026, time.July, 5, 0, 0, 0, 0, time.UTC), Reason: "the directory shop did not exist"}},
		Months:  6, Commits: 40, Behind: 3,
		Notes: []manifest.Note{{Name: "of-the-series", Text: "36 of 40."}},
	}
}

func TestTheSeriesTellsEachPointAndWhatChangedFromTheFirstToTheLast(t *testing.T) {
	const want = `Coupling History: shop
═══════════════════════════════════════════════════════════
4 of 40 commits of the branch in the last 6 months that changed a Go file or a go.mod, tests aside, each analyzed with the configuration of now and the 6 months of history before it; 1 could not be analyzed.
The newest of them is 3 commits behind HEAD, with no such change since.

  Date        Commit        Grade  Score  Packages  Couplings  Unknown  Critical   High  Medium    Low  Diagnostics
  2026-07-01  aaaaaaaaaaaa  B*     0.916         2         12       12         0      0       0      0            0
  2026-07-02  bbbbbbbbbbbb  A      0.999         2         13        0         0      0       0      0            0
  2026-07-09  cccccccccccc  C      0.903         3         20        0         0      1       1      3            1

Couplings are those between packages of the project, and Unknown is how many of them have a volatility that is not known.
Diagnostics is how many of the issues above Low are places to look into, and no verdict: they do not count for the grade.
* Too little is known for a better grade: with few couplings, or with a volatility that is not known, it is a B at best, and an issue that such a volatility weighs is at its worst case.

From the first point to the last:
  Grade: B* -> C
  Balance Score (mean of the couplings): 0.916 -> 0.903 (-0.013)
  Packages: 2 -> 3 (+1)
  Couplings: 12 -> 20 (+8)
  Unknown: 12 -> 0 (-12)
  Critical: 0 -> 0 (0)
  High: 0 -> 1 (+1)
  Medium: 0 -> 1 (+1)
  Low: 0 -> 3 (+3)
  Diagnostics: 0 -> 1 (+1)
  Unknown is not the same at the two, so a part of the difference may be in what is known of the project, and not in its code.

Skipped Revisions:
  - 2026-07-05 dddddddddddd: the directory shop did not exist

Not Analyzed (blind spots):
Run-specific notes:
  - 36 of 40.
  - Not read.
Notes of some points, or not the same at each, as the last point with each has it (--json has all):
  - 2 of 3 points, the last cccccccccccc: 3 of 9.
  - 1 of 3 points, the last cccccccccccc: Only at the last.
ℹ 1 structural blind spots not analyzed — see --blind-spots.
`
	if got := written(t, series()); got != want {
		t.Errorf("the series is\n%s\nwant\n%s", got, want)
	}
}

func TestASeriesOfOnePointHasNoChangeToTellAndNoNoteOfSomePoints(t *testing.T) {
	one := series()
	one.Points, one.Skipped, one.Commits, one.Months, one.Behind = one.Points[2:], nil, 1, 1, 0

	expect(t, one, "\n1 of 1 commit of the branch in the last month that changed a Go file or a go.mod, tests aside, each analyzed with the configuration of now and the month of history before it.\n\n")
	expect(t, one, "\nThere is one point, so there is no change to tell.\n\nNot Analyzed (blind spots):\nRun-specific notes:\n"+
		"  - 36 of 40.\n  - Not read.\n  - 3 of 9.\n  - Only at the last.\nℹ 1 structural")
}

func TestTheLinesOfASeriesThatExplainNothingOfItAreLeftOut(t *testing.T) {
	plain := series()
	plain.Points = plain.Points[1:2]

	got := written(t, plain)

	for _, absent := range []string{"* ", "Diagnostics is"} {
		if strings.Contains(got, absent) {
			t.Errorf("the series is\n%s\nwant no %q in it", got, absent)
		}
	}
}

func TestAnIssueAtItsWorstCaseMarksTheGrade(t *testing.T) {
	marked := series()
	marked.Points = append(marked.Points, pointOf(10, "eeeeeeeeeeeeeeee", balance.Report{
		Grade: balance.GradeD, InternalCouplings: 12, UnknownVolatility: 1, Reason: balance.Reason{WorstCaseNote: "1 of 1 at worst case."},
	}, nil))

	expect(t, marked, "\n  2026-07-10  eeeeeeeeeeee  D* ")
}

func TestAGradeIsHeldDownAlsoByTheFilesOfASparseCheckout(t *testing.T) {
	sparse := Series{Points: []Point{pointOf(1, "aaaaaaaaaaaaaaaaaaaa", balance.Report{Grade: balance.GradeB, InternalCouplings: 12, NotCheckedOut: 2}, []string{"a"})}, Commits: 1, Months: 6}

	expect(t, sparse, "  aaaaaaaaaaaa  B*  ")
	expect(t, sparse, "\n* Too little is known for a better grade: with few couplings, with a volatility that is not known, or with files that a sparse checkout "+
		"leaves out, it is a B at best, and an issue that such a volatility weighs is at its worst case.\n")
}

func TestAGradeIsHeldDownAlsoByTheCodeOfASubmodule(t *testing.T) {
	report := balance.Report{Grade: balance.GradeB, InternalCouplings: 12, SubmodulesNotRead: 1}
	held := Series{Points: []Point{pointOf(1, "aaaaaaaaaaaaaaaaaaaa", report, []string{"a"})}, Commits: 1, Months: 6}
	const start = "\n* Too little is known for a better grade: with few couplings, with a volatility that is not known, "
	const end = "it is a B at best, and an issue that such a volatility weighs is at its worst case.\n"

	expect(t, held, "  aaaaaaaaaaaa  B*  ")
	expect(t, held, start+"or with code in a submodule that was not read, "+end)
	report.NotCheckedOut = 2
	held.Points = append(held.Points, pointOf(2, "bbbbbbbbbbbbbbbbbbbb", report, []string{"a"}))
	expect(t, held, start+"with files that a sparse checkout leaves out, or with code in a submodule that was not read, "+end)
}

func TestAGradeIsHeldDownAlsoByAPackageThatWasNotRead(t *testing.T) {
	report := balance.Report{Grade: balance.GradeB, InternalCouplings: 12, PackagesNotRead: 1}
	held := Series{Points: []Point{pointOf(1, "aaaaaaaaaaaaaaaaaaaa", report, []string{"a"})}, Commits: 1, Months: 6}

	expect(t, held, "  aaaaaaaaaaaa  B*  ")
	expect(t, held, "with a volatility that is not known, or with a package or a module with which the project is built and that was not read, it is a B at best, ")
}

func TestAGradeIsHeldDownAlsoByAPackageThatOneOfTwoModulesLacks(t *testing.T) {
	report := balance.Report{Grade: balance.GradeB, InternalCouplings: 12, PackagesOfAnother: 1}
	held := Series{Points: []Point{pointOf(1, "aaaaaaaaaaaaaaaaaaaa", report, []string{"a"})}, Commits: 1, Months: 6}

	expect(t, held, "  aaaaaaaaaaaa  B*  ")
	expect(t, held, "with a volatility that is not known, or with an import that may be of a package that one of two modules with its path lacks, it is a B at best, ")
}

func TestAGradeIsHeldDownAlsoByCodeThatCouldNotBeReadWhole(t *testing.T) {
	report := balance.Report{Grade: balance.GradeB, InternalCouplings: 12, NotReadWhole: []balance.NotReadWhole{{Lacks: "1 file(s) could not be parsed"}}}
	held := Series{Points: []Point{pointOf(1, "aaaaaaaaaaaaaaaaaaaa", report, []string{"a"})}, Commits: 1, Months: 6}

	expect(t, held, "  aaaaaaaaaaaa  B*  ")
	expect(t, held, "with a volatility that is not known, or with code that could not be read whole, it is a B at best, ")
}

func TestAGradeIsHeldDownAlsoByASparseCheckoutThatGitCouldNotBeAskedAbout(t *testing.T) {
	report := balance.Report{Grade: balance.GradeB, InternalCouplings: 12, SparseNotAskedBelow: 1}
	held := Series{Points: []Point{pointOf(1, "aaaaaaaaaaaaaaaaaaaa", report, []string{"a"})}, Commits: 1, Months: 6}

	expect(t, held, "  aaaaaaaaaaaa  B*  ")
	expect(t, held, "with a volatility that is not known, or with a sparse checkout that git could not be asked about, it is a B at best, ")
}

func TestTheScoresOfAChangeAreToldApartWithTheirDifference(t *testing.T) {
	for scores, want := range map[[2]float64]string{
		{0.9, 0.9}: "0.900 -> 0.900 (0.000)", {0.9164, 0.9056}: "0.916 -> 0.906 (-0.010)", {0.90001, 0.90004}: "0.90001 -> 0.90004 (+0.00003)",
		{0.9996, 1}: "0.999 -> 1.000 (+0.001)", {0.5, 0.5 + 1e-15}: "0.500 -> 0.500 (0.000)",
	} {
		changed := series()
		changed.Points = []Point{
			pointOf(1, "a", balance.Report{Score: scores[0]}, nil), pointOf(2, "b", balance.Report{Score: scores[1]}, nil),
		}

		expect(t, changed, "\n  Balance Score (mean of the couplings): "+want+"\n")
	}
}

func TestTheDocumentOfASeriesHasTheNumbersAndTheNotesOfEachPoint(t *testing.T) {
	document := SeriesJSON{Series: series(), Version: "1.2.3"}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(written(t, document)), &got); err != nil {
		t.Fatal(err)
	}
	var points []json.RawMessage
	if err := json.Unmarshal(got["points"], &points); err != nil || len(points) != 3 {
		t.Fatalf("the points are %s (error %v), want three", got["points"], err)
	}
	got["the last point"] = points[2]
	delete(got, "points")

	for name, want := range map[string]string{
		"schema_version": "1", "analyzer_version": `"1.2.3"`, "scoring_version": `"` + coupling.ScoringVersion + `"`,
		"months": "6", "commits_in_window": "40", "commits_behind_head": "3",
		"skipped": `[{"commit":"dddddddddddddddddddd","date":"2026-07-05T00:00:00Z","reason":"the directory shop did not exist"}]`,
		"analysis_manifest": `{"blind_spots":[{"area":"a-blind-spot","description":"Never seen."}],
			"notes":[{"area":"of-the-series","description":"36 of 40."},{"area":"outside","description":"Not read."}]}`,
		"the last point": `{"commit":"cccccccccccccccccccc","date":"2026-07-09T01:30:00Z",
			"summary":{"health_grade":"C","health_score":0.9031,"total_packages":3,"total_couplings":20,"internal_couplings":20,"external_couplings":0,
				"critical_issues":0,"high_issues":1,"medium_issues":1,"low_issues":3},
			"unknown_volatility_couplings":0,"diagnostic_issues":1,
			"grade_rationale":{"summary":"","top_issue_types":[],"issues_at_worst_case":0},
			"history":{"was_read":true,"months":6,"is_cut":false,"counted_commits":9,"wide_commits":0},
			"notes":[{"area":"wide","description":"3 of 9."},{"area":"late","description":"Only at the last."}]}`,
	} {
		if value, wanted := onOneLine(t, string(got[name])), onOneLine(t, want); value != wanted {
			t.Errorf("%s is\n%s\nwant\n%s", name, value, wanted)
		}
		delete(got, name)
	}
	if len(got) != 0 {
		t.Errorf("the document has more fields: %v", got)
	}
}
