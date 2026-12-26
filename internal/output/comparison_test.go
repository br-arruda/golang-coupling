package output

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// changed is a comparison of a project of the packages order and store with a revision that had order and old.
func changed() Comparison {
	order, store, old := in("internal/order"), in("internal/store"), in("internal/old")
	tie := func(kind balance.Kind, severity balance.Severity, target string) balance.Issue {
		return balance.Issue{Kind: kind, Severity: severity, Source: order.ImportPath, Target: target}
	}
	return Comparison{
		Summary: Summary{
			Project:  withPackages(order, store),
			Manifest: manifest.Manifest{Notes: []manifest.Note{{Name: "a", Text: "In both."}, {Name: "b", Text: "Only now."}}},
		},
		Baseline: Baseline{
			Revision: "main",
			Commit:   "0123456789abcdef0123456789abcdef01234567",
			Project:  withPackages(order, old),
			Manifest: manifest.Manifest{Notes: []manifest.Note{{Name: "a", Text: "In both."}, {Name: "b", Text: "Only then."}}},
			Comparison: balance.Comparison{
				New: []balance.Issue{
					tie(balance.CascadingChangeRisk, balance.High, store.ImportPath), tie(balance.GlobalComplexity, balance.Medium, store.ImportPath),
					tie(balance.PrimitiveObsession, balance.Low, "Save: 3 of 3 parameters"), tie(balance.PrimitiveObsession, balance.Low, "Load: 3 of 3 parameters"),
				},
				Resolved:   []balance.Issue{tie(balance.GlobalComplexity, balance.High, old.ImportPath)},
				Worsened:   []balance.Change{{Issue: tie(balance.GodPackage, balance.Low, "31 functions, 9 types"), Was: tie(balance.GodPackage, balance.Low, "30 functions, 9 types")}},
				Unchanged:  12,
				ScoreDelta: -0.0124,
				Before:     balance.GradeB,
				After:      balance.GradeC,
			},
		},
	}
}

func withPackages(packages ...coupling.Package) *coupling.Project {
	project := analyzed(module)
	for _, pkg := range packages {
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
	}
	return project
}

func TestTheComparisonTellsWhatChangedAndEachIssueOfIt(t *testing.T) {
	const want = `Coupling Baseline Diff
═══════════════════════════════════════════════════════════
Baseline: main (0123456789ab)
Grade: B -> C
Balance Score delta (mean of the couplings): -0.012

Issues:
  New: 4
  Resolved: 1
  Worsened: 1
  Unchanged: 12

New Issues:
  - [High] Cascading Change Risk: ./internal/order → ./internal/store
  - [Medium] Global Complexity: ./internal/order → ./internal/store
  ⚪ Low: 2 not listed — see --all

Resolved Issues:
  - [High] Global Complexity: ./internal/order → ./internal/old

Worsened Issues:
  ⚪ Low: 1 not listed — see --all

Not Analyzed (blind spots):
Run-specific notes:
  - In both.
  - Only now.
Notes of the baseline:
  - Issues of the same kinds are told as resolved with packages that are no more (./internal/old) and as new with others that the baseline does not have (./internal/store). What these declare does not show that one is the other: a package that was renamed and written again in one change, generated code that moved and another package of the same template all look so.
  - Only then.
ℹ 0 structural blind spots not analyzed — see --blind-spots.
`
	if got := written(t, changed()); got != want {
		t.Errorf("the comparison is\n%s\nwant\n%s", got, want)
	}
}

func TestTheComparisonListsTheLowIssuesWhenAllAreAskedFor(t *testing.T) {
	comparison := changed()
	comparison.All = true

	expect(t, comparison, `
  - [Medium] Global Complexity: ./internal/order → ./internal/store
  - [Low] Primitive Obsession: ./internal/order → Save: 3 of 3 parameters
  - [Low] Primitive Obsession: ./internal/order → Load: 3 of 3 parameters

Resolved Issues:
`)
	expect(t, comparison, "\nWorsened Issues:\n  - [Low] God Package: ./internal/order → 31 functions, 9 types (was 30 functions, 9 types)\n\nNot Analyzed")
}

func TestAComparisonWithNoChangeHasNoIssueInItsLists(t *testing.T) {
	comparison := changed()
	comparison.Baseline.Comparison = balance.Comparison{Before: balance.GradeA, After: balance.GradeA}

	expect(t, comparison, "Grade: A -> A\nBalance Score delta (mean of the couplings): 0.000\n")
	expect(t, comparison, "\nNew Issues:\n  (none)\n\nResolved Issues:\n  (none)\n\nWorsened Issues:\n  (none)\n\nNot Analyzed")
}

func TestAWorsenedIssueSaysWhatItWas(t *testing.T) {
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	issue := func(severity balance.Severity, source, target string, score float64) balance.Issue {
		return balance.Issue{Kind: balance.GodPackage, Severity: severity, Source: source, Target: target, Score: score}
	}
	for _, test := range []struct {
		was, now balance.Issue
		want     string
	}{
		{issue(balance.High, order, "145 dependencies", 0.3), issue(balance.High, order, "148 dependencies", 0.29), "[High] God Package: ./internal/order → 148 dependencies (was 145)"},
		{issue(balance.High, "20 dependents", store, 0.5), issue(balance.High, "25 dependents", store, 0.5), "[High] God Package: 25 dependents (was 20) → ./internal/store"},
		{issue(balance.High, order, "399 functions, 9 types", 0.5), issue(balance.High, order, "401 functions, 9 types", 0.5),
			"[High] God Package: ./internal/order → 401 functions, 9 types (was 399 functions, 9 types)"},
		{issue(balance.Low, order, "Save: 3 of 4 parameters", 0.7), issue(balance.Medium, order, "Save: 9 of 9 parameters", 0.7),
			"[Medium] (was Low) God Package: ./internal/order → Save: 9 of 9 parameters (was 3 of 4)"},
		{issue(balance.Medium, order, store, 0.5), issue(balance.High, order, store, 0.5), "[High] (was Medium) God Package: ./internal/order → ./internal/store"},
		{issue(balance.High, order, store, 0.5), issue(balance.High, order, store, 0.25), "[High] God Package: ./internal/order → ./internal/store, score 0.25 (was 0.50)"},
		{issue(balance.High, order, store, 0.5012), issue(balance.High, order, store, 0.5009), "[High] God Package: ./internal/order → ./internal/store, score 0.5009 (was 0.5012)"},
		{issue(balance.Medium, order, store, 0.5), issue(balance.High, order, store, math.Nextafter(0.5, 0)), "[High] (was Medium) God Package: ./internal/order → ./internal/store"},
	} {
		comparison := changed()
		comparison.Baseline.Comparison.Worsened = []balance.Change{{Issue: test.now, Was: test.was}}

		comparison.All = true
		expect(t, comparison, "\nWorsened Issues:\n  - "+test.want+"\n\n")
	}
}

func TestTheDifferenceOfTheScoreNeverHidesItsSign(t *testing.T) {
	for delta, want := range map[float64][2]string{ // in the text and in the document
		0: {"0.000", "0"}, 0.25: {"+0.250", "0.25"}, -0.0124: {"-0.012", "-0.0124"}, -0.0126: {"-0.013", "-0.0126"},
		-0.0002: {"-0.0002", "-0.0002"}, 0.0004: {"+0.0004", "0.0004"}, 0.0007: {"+0.001", "0.0007"},
		-0.00001234: {"-0.00001", "-0.00001"}, 0.0000002: {"+0.0000002", "2e-7"},
	} {
		comparison := changed()
		comparison.Baseline.Comparison.ScoreDelta = delta
		document := documentOfShop()
		document.Baseline = &comparison.Baseline

		expect(t, comparison, "\nBalance Score delta (mean of the couplings): "+want[0]+"\n")
		if got := field(t, document, "diff"); !strings.Contains(got, `"score_delta":`+want[1]+`,`) {
			t.Errorf("the difference of a score of %v is\n%s\nwant the number %s", delta, got, want[1])
		}
	}
}

func TestTheComparisonAndTheRatchetSayWhatTheCurrentGradeRestsOn(t *testing.T) {
	comparison := changed()
	comparison.Report = balance.Report{
		Grade: balance.GradeB, InternalCouplings: 12, UnknownVolatility: 12, Reason: balance.Reason{WorstCaseNote: "2 of 2 at worst case."},
	}
	limit := comparison.Report.Cap()
	if limit == "" {
		t.Fatal("the report of this test is not capped")
	}
	want := "\nGrade: B -> C\n2 of 2 at worst case.\n" + limit + "\nBalance Score delta (mean of the couplings): -0.012\n"

	expect(t, comparison, want)
	expect(t, ratchetOf(comparison, balance.High), want)
}

func TestACouplingWhoseKindIsAnotherSaysWhichItWas(t *testing.T) {
	comparison := changed()
	now := balance.Issue{
		Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: in("internal/order").ImportPath, Target: in("internal/store").ImportPath,
	}
	was := now
	was.Kind, was.Severity = balance.GlobalComplexity, balance.Medium
	comparison.Baseline.Comparison.Worsened = []balance.Change{{Issue: now, Was: was}}

	const line = "  - [High] (was Medium) Cascading Change Risk (was Global Complexity): ./internal/order → ./internal/store\n"
	expect(t, comparison, "\nWorsened Issues:\n"+line)
	comparison.Baseline.Comparison.New = nil
	expect(t, ratchetOf(comparison, balance.High), "\nStatus: ❌ FAILED\n\nBlocking New/Worsened Issues:\n"+line)
}

func TestEachListOfTheComparisonSaysWhichOfItsIssuesAreDiagnostics(t *testing.T) {
	order, store := in("internal/order").ImportPath, in("internal/store").ImportPath
	volatile := func(severity balance.Severity, pkg string) balance.Issue {
		return balance.Issue{Kind: balance.AccidentalVolatility, Severity: severity, Source: pkg, Target: pkg}
	}
	god := balance.Issue{Kind: balance.GodPackage, Severity: balance.High, Source: order, Target: "130 functions, 9 types"}
	comparison := changed()
	comparison.Baseline.Comparison.New = []balance.Issue{god, volatile(balance.High, order), volatile(balance.Medium, store), volatile(balance.Low, store)}
	comparison.Baseline.Comparison.Resolved = []balance.Issue{god}
	comparison.Baseline.Comparison.Worsened = []balance.Change{{Issue: volatile(balance.High, store), Was: volatile(balance.Medium, store)}}

	expect(t, comparison, `
New Issues:
  - [High] God Package: ./internal/order → 130 functions, 9 types
  - [High] Accidental Volatility (diagnostic): ./internal/order
  - [Medium] Accidental Volatility (diagnostic): ./internal/store
  Of these, 2 are diagnostics: places to look into, and no verdict.
  ⚪ Low: 1 not listed — see --all

Resolved Issues:
  - [High] God Package: ./internal/order → 130 functions, 9 types

Worsened Issues:
  - [High] (was Medium) Accidental Volatility (diagnostic): ./internal/store
  Of these, 1 is a diagnostic: a place to look into, and no verdict.

`)
	comparison.All = true
	expect(t, comparison, "\n  Of these, 3 are diagnostics: places to look into, and no verdict.\n\nResolved Issues:\n")
}

func TestTheComparisonSaysWhichModulePathsWereOthersAtTheBaseline(t *testing.T) {
	const area, end = `{"area":"module-path","description":"`, " An issue is looked for at the baseline by the directories of its packages first."
	// of gives a project of one package in each of the directories a, b, c, …, each in the module with this path.
	of := func(modules ...string) *coupling.Project {
		project := analyzed(modules...)
		for i, path := range modules {
			directory := string(rune('a' + i))
			pkg := coupling.Package{ImportPath: path + "/" + directory, ModulePath: path}
			project.AddPackage(pkg)
			project.Describe(pkg, coupling.Traits{Directory: filepath.Join(filepath.FromSlash("/src/shop"), directory)})
		}
		return project
	}
	for _, test := range []struct {
		was, now *coupling.Project
		want     string
	}{
		{of("x", "y"), of("x", "y/v2"), "The module path of 1 package is not the one of the baseline: y/v2 where it was y."},
		{of("x", "x", "y"), of("x/v2", "x/v2", "y/v2"), "The module path of 3 packages is not the one of the baseline: " +
			"x/v2 where it was x (2 packages) and y/v2 where it was y (1 package)."},
		{of("1", "2", "3", "4", "5", "6", "7"), of("a", "b", "c", "d", "e", "f", "7"), "The module path of 6 packages is not the one of the " +
			"baseline: a where it was 1 (1 package), b where it was 2 (1 package), c where it was 3 (1 package) and 3 more paths."},
		{of("1", "2", "3", "4"), of("a", "b", "c", "d"), "The module path of 4 packages is not the one of the " +
			"baseline: a where it was 1 (1 package), b where it was 2 (1 package), c where it was 3 (1 package) and 1 more path."},
	} {
		comparison := changed()
		comparison.Project, comparison.Baseline.Project = test.now, test.was
		document := documentWith(test.now)
		document.Manifest, document.Baseline = comparison.Manifest, &comparison.Baseline

		lines := "\nNotes of the baseline:\n  - " + test.want + end + "\n  - Only then.\n"
		expect(t, comparison, lines)
		expect(t, ratchetOf(comparison, balance.High), lines)
		if got := field(t, document, "diff"); !strings.Contains(got, `"baseline_notes":[`+area+test.want+end+`"},{"area":"b",`) {
			t.Errorf("the difference is\n%s\nwant in its notes\n%s", got, test.want)
		}
	}
}

func TestTheComparisonSaysHowManyResolvedIssuesMayBeOutsideASparseCheckout(t *testing.T) {
	for count, want := range map[int]string{
		0: "", 1: "1 issue of the baseline is told as resolved, and may be in the Go files that are not in this checkout, which is sparse.",
		2: "2 issues of the baseline are told as resolved, and may be in the Go files that are not in this checkout, which is sparse.",
	} {
		for notCheckedOut := range 2 {
			comparison := changed()
			comparison.Report.NotCheckedOut = notCheckedOut
			comparison.Baseline.Comparison.Resolved = make([]balance.Issue, count)
			lines := "\nNotes of the baseline:\n  - Only then.\n"
			if notCheckedOut > 0 && count > 0 {
				lines = "\nNotes of the baseline:\n  - " + want + "\n  - Only then.\n"
			}

			expect(t, comparison, lines)
			expect(t, ratchetOf(comparison, balance.High), lines)
		}
	}
}

func TestTheComparisonSaysWhichPackagesAreInAnotherDirectoryWithTheirImportPaths(t *testing.T) {
	of := func(directories ...string) *coupling.Project {
		project := analyzed("x")
		for i, directory := range directories {
			pkg := coupling.Package{ImportPath: "x/" + string(rune('a'+i)), ModulePath: "x"}
			project.AddPackage(pkg)
			project.Describe(pkg, coupling.Traits{Directory: filepath.Join(filepath.FromSlash("/src/shop"), directory)})
		}
		return project
	}
	for _, test := range []struct {
		was, now *coupling.Project
		want     string
	}{
		{of("x", "y"), of("", "y"), "1 package is in another directory than at the baseline, with the same import path (. where it was ./x)."},
		{of("1", "2", "3", "4"), of("a", "b", "c", "d"), "4 packages are in other directories than at the baseline, with the same import paths " +
			"(./a where it was ./1, ./b where it was ./2, ./c where it was ./3 and 1 more)."},
	} {
		comparison := changed()
		comparison.Project, comparison.Baseline.Project = test.now, test.was
		document := documentWith(test.now)
		document.Manifest, document.Baseline = comparison.Manifest, &comparison.Baseline
		text := test.want + " An issue that the directories do not find there is looked for by the import paths of its packages."

		expect(t, comparison, "\nNotes of the baseline:\n  - "+text+"\n  - Only then.\n")
		if got := field(t, document, "diff"); !strings.Contains(got, `"baseline_notes":[{"area":"moved-packages","description":"`+text+`"},{"area":"b",`) {
			t.Errorf("the difference is\n%s\nwant in its notes\n%s", got, text)
		}
	}
}

func inferred(moves []coupling.PackageMove) coupling.InferredMoves {
	var all coupling.InferredMoves
	for _, each := range moves {
		all.Packages = append(all.Packages, coupling.InferredMove{PackageMove: each})
	}
	return all
}

// A move is inferred, so it is told as such, and not again where the import path says the same.
func TestTheComparisonSaysWhichPackagesCameFromAnotherDirectoryByWhatTheyDeclare(t *testing.T) {
	of := func(directories ...string) *coupling.Project {
		project := analyzed("x")
		for _, directory := range directories {
			pkg := coupling.Package{ImportPath: "x/" + strings.TrimPrefix(directory, "same:"), ModulePath: "x"}
			project.AddPackage(pkg)
			project.Describe(pkg, coupling.Traits{Directory: filepath.Join(filepath.FromSlash("/src/shop"), strings.Replace(directory, "same:", "new", 1))})
		}
		return project
	}
	move := func(was, now string) coupling.PackageMove { return coupling.PackageMove{Was: was, Now: now} }
	const how = " Git keeps no moves: this is inferred, from what the packages declare. " +
		"An issue that neither the directories nor the import paths find there is looked for where the code was."
	for _, test := range []struct {
		was, now *coupling.Project
		moves    []coupling.PackageMove
		want     string
	}{
		{of("a"), of("b"), []coupling.PackageMove{move("./a", "./b")}, "1 package has its code from another directory of the baseline (./b came from ./a)." + how},
		{of("a"), of("b", "c", "d", "e"), []coupling.PackageMove{move("./a", "./b"), move("./a", "./c"), move("./a", "./d"), move("./a", "./e")},
			"4 packages have their code from other directories of the baseline (./b came from ./a, ./c came from ./a, ./d came from ./a and 1 more)." + how + " The JSON document has each of them, with how much the two declare alike."},
		{of("a", "b"), of("same:a", "c"), []coupling.PackageMove{move("./b", "./c"), move("./a", "./newa")},
			"1 package has its code from another directory of the baseline (./c came from ./b)." + how},
	} {
		comparison := changed()
		comparison.Project, comparison.Baseline.Project = test.now, test.was
		comparison.Baseline.Moves = inferred(test.moves)
		document := documentWith(test.now)
		document.Manifest, document.Baseline = comparison.Manifest, &comparison.Baseline

		expect(t, comparison, "\n  - "+test.want+"\n  - Only then.\n")
		expect(t, ratchetOf(comparison, balance.High), "\n  - "+test.want+"\n  - Only then.\n")
		if got := field(t, document, "diff"); !strings.Contains(got, `{"area":"packages-from-elsewhere","description":"`+test.want+`"},{"area":"b",`) {
			t.Errorf("the difference is\n%s\nwant in its notes\n%s", got, test.want)
		}
	}
}

// A package that was renamed and written again looks like one that is no more and another that is new. Nothing shows that it is the same, so
// the issue is new, and a person who knows better is told where to look.
func TestTheComparisonNamesThePackagesThatMayBeTheSameWithNothingThatShowsIt(t *testing.T) {
	order, old, store := in("internal/order"), in("internal/old"), in("internal/store")
	of := func(kind balance.Kind, source coupling.Package) []balance.Issue {
		return []balance.Issue{{Kind: kind, Severity: balance.High, Source: source.ImportPath, Target: store.ImportPath}}
	}
	with := func(source, target coupling.Package) []balance.Issue {
		return []balance.Issue{{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: source.ImportPath, Target: target.ImportPath}}
	}
	const note = "\n  - Issues of the same kinds are told as resolved with packages that are no more (./internal/old) and as new with others that the baseline does not have (./internal/order). " +
		"What these declare does not show that one is the other: a package that was renamed and written again in one change, generated code that moved and another package of the same template all look so.\n"
	for name, test := range map[string]struct {
		resolved, added []balance.Issue
		moves           []coupling.PackageMove
		isTold          bool
	}{
		"of one kind":                {of(balance.GlobalComplexity, old), of(balance.GlobalComplexity, order), nil, true},
		"of a third with them":       {with(store, old), with(store, order), nil, true},
		"of two others with them":    {with(store, old), with(order, store), nil, false},
		"of two kinds":               {of(balance.HiddenCoupling, old), of(balance.GlobalComplexity, order), nil, false},
		"one that moved":             {of(balance.GlobalComplexity, old), of(balance.GlobalComplexity, order), []coupling.PackageMove{{Was: "./internal/old", Now: "./internal/order"}}, false},
		"of one that is still there": {of(balance.GlobalComplexity, store), of(balance.GlobalComplexity, order), nil, false},
	} {
		comparison := changed()
		comparison.Project, comparison.Baseline.Project = withPackages(order, store), withPackages(old, store)
		comparison.Baseline.Comparison = balance.Comparison{Resolved: test.resolved, New: test.added}
		comparison.Baseline.Moves = inferred(test.moves)

		var text strings.Builder
		if err := comparison.Write(&text); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(text.String(), note); got != test.isTold || strings.Contains(text.String(), "Issues of the same kinds") != got {
			t.Errorf("%s: the comparison is\n%s\nthe note is there: %t, want %t:\n%s", name, text.String(), got, test.isTold, note)
		}
	}
}

// The notes name the first of the packages. As what is inferred can be wrong, the documents have each of them with what it rests on.
func TestTheDocumentsHaveEachPackageThatIsElsewhereWithWhatItRestsOn(t *testing.T) {
	move := func(was, now string, both int) coupling.InferredMove {
		return coupling.InferredMove{PackageMove: coupling.PackageMove{Was: was, Now: now}, Resemblance: coupling.Resemblance{Had: 9, Has: 8, Both: both, Same: 5}}
	}
	comparison := changed()
	comparison.Baseline.Moves = coupling.InferredMoves{
		Packages: []coupling.InferredMove{move("./a", "./b", 6), move("./c", "./d", 7), move("./e", "./f", 8), move("./g", "./h", 7)},
		Joined:   []coupling.InferredMove{move("./i", "./b", 5)},
	}
	document := documentWith(comparison.Project)
	document.Manifest, document.Baseline = comparison.Manifest, &comparison.Baseline
	of := reviewWithIssues("internal/order")
	of.Issues.Baseline.Moves = comparison.Baseline.Moves
	const start, numbers = `"is_inferred":true,"declarations":8,"declarations_at_baseline":9,"declarations_in_both":`, `,"declarations_with_same_text":5}`
	const want = `"packages_from_elsewhere":[{"directory":"./b","directory_at_baseline":"./a",` + start + "6" + numbers +
		`,{"directory":"./d","directory_at_baseline":"./c",` + start + "7" + numbers + `,{"directory":"./f","directory_at_baseline":"./e",` + start + "8" + numbers +
		`,{"directory":"./h","directory_at_baseline":"./g",` + start + "7" + numbers + `],"packages_in_others":[{"directory":"./b","directory_at_baseline":"./i",` + start + "5" + numbers + "]"

	for name, got := range map[string]string{"comparison": field(t, document, "diff"), "review": onOneLine(t, written(t, ReviewJSON{Review: of}))} {
		if !strings.Contains(got, want) {
			t.Errorf("the document of the %s has\n%s\nwant\n%s", name, got, want)
		}
	}
	expect(t, comparison, "\n  - 1 package of the baseline is in another one now (./i in ./b), as what they declare shows. "+
		"An issue of such a package is told as resolved, also where the code that it is about is in the other one, which then has it as its own.\n")
}

func TestEachOutputTellsTheIssuesThatAMoveMadeLessSevere(t *testing.T) {
	comparison := changed()
	god := balance.Issue{Kind: balance.GodPackage, Severity: balance.High, Source: in("internal/order").ImportPath, Target: "130 functions, 9 types", Score: 0.25}
	low := god
	low.Severity = balance.Low
	comparison.Baseline.Comparison.LessSevere = []balance.Change{{Issue: low, Was: god}}
	const line = "- [Low] (was High) God Package: ./internal/order → 130 functions, 9 types\n"
	const why = "None is resolved: where its package is may be all that changed, as not every commit made before a move counts for the directory that has the files now.\n"
	text := "\nLess Severe Issues of Packages in Other Directories:\n  " + line + "  " + why

	expect(t, comparison, text)
	expect(t, ratchetOf(comparison, balance.High), text)
	of := reviewWithIssues("internal/order")
	of.Issues.Baseline.Comparison.LessSevere = comparison.Baseline.Comparison.LessSevere
	expect(t, of, "\n  Less severe, of packages that are in other directories now:\n    "+line+"    "+why)
	document := documentWith(comparison.Project)
	document.Manifest, document.Baseline = comparison.Manifest, &comparison.Baseline
	if got := field(t, document, "diff"); !strings.Contains(got, `"less_severe_issues":[{`) || !strings.Contains(got, `"baseline":{"id":`) {
		t.Errorf("the difference is\n%s\nwant the issue among those that are less severe, with what it was", got)
	}
	if got := written(t, ReviewJSON{Review: of}); !strings.Contains(got, `"less_severe_issues": [`) {
		t.Errorf("the document of the review is\n%s\nwant the issue among those that are less severe", got)
	}
}

// The history of a package that moved is not told by its new directory, so what rested on it goes away with no change of the code.
func TestTheComparisonSaysHowManyResolvedIssuesAreOfAPackageThatIsNowElsewhere(t *testing.T) {
	order, old := in("internal/order"), in("internal/old")
	toOrder := []coupling.PackageMove{{Was: "./internal/old", Now: "./internal/order"}}
	of := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: order.ImportPath, Target: old.ImportPath}
	other := balance.Issue{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: order.ImportPath, Target: in("internal/store").ImportPath}
	const end = "in another directory now. The move may be all that changed, as not every commit made before it counts for the directory that has the files now.\n"
	for name, test := range map[string]struct {
		moves    []coupling.PackageMove
		now      []coupling.Package
		resolved []balance.Issue
		want     string
	}{
		"one":                      {toOrder, []coupling.Package{order}, []balance.Issue{of, other}, "\n  - 1 issue of the baseline is told as resolved, and has a package that is " + end},
		"two":                      {toOrder, []coupling.Package{order}, []balance.Issue{of, of}, "\n  - 2 issues of the baseline are told as resolved, and have a package that is " + end},
		"none that moved":          {nil, []coupling.Package{order}, []balance.Issue{of}, ""},
		"one of which some stayed": {toOrder, []coupling.Package{order, old}, []balance.Issue{of}, ""},
	} {
		comparison := changed()
		comparison.Project, comparison.Baseline.Project = withPackages(test.now...), withPackages(order, old, in("internal/store"))
		comparison.Baseline.Comparison = balance.Comparison{Resolved: test.resolved, Moves: test.moves}
		comparison.Baseline.Moves = inferred(test.moves)

		var text strings.Builder
		if err := comparison.Write(&text); err != nil {
			t.Fatal(err)
		}
		if got := text.String(); !strings.Contains(got, test.want) || test.want == "" && strings.Contains(got, "The move may be") {
			t.Errorf("%s: the comparison is\n%s\nwant\n%s", name, got, test.want)
		}
	}
}
