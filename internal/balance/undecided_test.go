package balance

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const (
	moduleA, moduleB = "example.com/m(a)", "example.com/m(b)"
	declaredM        = "example.com/m"
)

// imports are what a package uses of one of the modules that share a path, which is the only one or, with both, one of the two.
type imports struct {
	from, of string // the directories of the packages, that of the one that imports with its module before it
	isWrite  bool
}

// sharingPath is a project in which each package makes its imports of the two modules with one path that have the package, with nothing that
// tells which is meant, and in which these packages of the two modules are volatile. The others are stable.
func sharingPath(volatile []string, lacking []string, all ...imports) *coupling.Project {
	stable := coupling.VolatilityEvidence{Subdomain: coupling.Supporting}
	project := coupling.NewProject(moduleA, moduleB, "example.com/c", "example.com/d")
	add := func(module, inside string) coupling.Package {
		pkg := coupling.Package{ImportPath: module + "/" + inside, ModulePath: module}
		if slices.Contains(lacking, pkg.ImportPath) {
			return coupling.Package{ImportPath: pkg.ImportPath} // as the reading has one of which it found nothing
		}
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Volatility: stable})
		if slices.Contains(volatile, pkg.ImportPath) {
			project.Describe(pkg, coupling.Traits{Volatility: core})
		}
		return pkg
	}
	for _, each := range all {
		module, inside, _ := strings.Cut(each.from, ":")
		from := add(module, inside)
		for _, of := range []string{moduleA, moduleB} {
			kind := coupling.Reference{Kind: coupling.Call, Name: "F"}
			if each.isWrite {
				kind = writing
			}
			project.AddReference(from, add(of, each.of), kind)
		}
		project.TakeForAny(coupling.Choice{By: module, Among: []string{moduleA, moduleB}}, declaredM+"/"+each.of)
	}
	return project
}

func reportOf(project *coupling.Project, limit uint) Report {
	limits := Limits{Dependencies: limit, Dependents: limit}
	return NewReport(project, slices.Concat(StrongCouplings(project), Structure(project, limits)), History{}, true)
}

// callsTo are imports of as many packages of the module, each to call a function of this package.
func callsTo(module, of string, packages int) []imports {
	var all []imports
	for i := range packages {
		all = append(all, imports{fmt.Sprintf("%s:p%02d", module, i), of, false})
	}
	return all
}

// An import of which nothing tells the module is of one of them alone: what it gives counts once in the grade, the counts and the gate, as
// the worst that one choice of the module for each one that imports gives, and the list has each of the issues.
func TestTheIssuesOfAnUndecidedImportCountOnceAtTheirWorst(t *testing.T) {
	const c, d = "example.com/c", "example.com/d"
	write := func(from, of string) imports { return imports{from, of, true} }
	for name, test := range map[string]struct {
		volatile, lacking []string
		limit             uint
		all               []imports
		grade             Grade
		highs, listed     int
	}{
		"a write of the core of either": {
			[]string{moduleA + "/x", moduleB + "/x"}, nil, 99, append(callsTo(c, "y", 29), write(c+":w", "x")), GradeC, 1, 2},
		"a write of the core of one": {
			[]string{moduleB + "/x"}, nil, 99, append(callsTo(c, "y", 29), write(c+":w", "x")), GradeC, 1, 1},
		"two writes of one module, each of the core of another one": {
			[]string{moduleA + "/x", moduleB + "/z"}, nil, 99, append(callsTo(c, "y", 28), write(c+":w", "x"), write(c+":w", "z")), GradeC, 1, 2},
		"the same of two modules, each of which may take another": {
			[]string{moduleA + "/x", moduleB + "/z"}, nil, 99, append(callsTo(c, "y", 28), write(c+":w", "x"), write(d+":w", "z")), GradeD, 2, 2},
		"a write beside calls that the module that has it at its worst lacks": {
			[]string{moduleB + "/x"}, []string{moduleB + "/y"}, 99, append(callsTo(c, "y", 29), write(c+":w", "x")), GradeD, 1, 1},
		"more packages than the limit that use one or the other": {
			[]string{moduleA + "/y", moduleB + "/y"}, nil, 10, callsTo(c, "y", 21), GradeC, 1, 2},
		"the same of two modules, which are too many only together": {
			[]string{moduleA + "/y", moduleB + "/y"}, nil, 8, slices.Concat(callsTo(c, "y", 9), callsTo(d, "y", 9)), GradeD, 1, 2},
	} {
		t.Run(name, func(t *testing.T) {
			report := reportOf(sharingPath(test.volatile, test.lacking, test.all...), test.limit)

			listed := countIf(report.Issues, func(each Issue) bool { return each.Severity >= Medium })
			if report.Grade != test.grade || report.Count(High) != test.highs || listed != test.listed {
				t.Errorf("the grade is %s with %d High issues and %d listed, want %s with %d and %d:\n%+v",
					report.Grade, report.Count(High), listed, test.grade, test.highs, test.listed, report.Issues)
			}
			if test.highs == 0 {
				return
			}
			if want := fmt.Sprintf("Driven by %d high/critical issue(s)", test.highs); !strings.Contains(report.Reason.Summary, want) {
				t.Errorf("the reason is %q, want %q in it", report.Reason.Summary, want)
			}
			blocking := Gate{MinGrade: GradeF, FailOn: High}.Judge(report).Blocking
			if want := counted(test.highs, "issue") + " at High severity or higher"; len(blocking) != 1 || blocking[0].Reason != want || len(blocking[0].Issues) != test.listed {
				t.Errorf("the gate is blocked by %+v, want %q with the %d issues", blocking, want, test.listed)
			}
		})
	}
}

// With too many modules that import to look at every choice, each is taken at its worst by itself.
func TestManyUndecidedImportsCountOnceEach(t *testing.T) {
	var all []imports
	modules := []string{moduleA, moduleB}
	for i := range 40 {
		module := fmt.Sprintf("example.com/c%02d", i)
		modules = append(modules, module)
		all = append(all, imports{module + ":w", "x", true}, imports{module + ":w", "y", false})
	}
	report := reportOf(sharingPath([]string{moduleA + "/x", moduleB + "/x"}, nil, all...), 99)

	if report.Count(High) != 40 || len(report.Issues) != 80 || report.InternalCouplings != 80 {
		t.Errorf("%d High issues count of %d for %d couplings, want 40 of 80 for 80", report.Count(High), len(report.Issues), report.InternalCouplings)
	}
}

// The package that imports weighs once for each import, and each package that it may be of weighs as if it were the one.
func TestAnUndecidedImportWeighsOnceInARanking(t *testing.T) {
	project := sharingPath([]string{moduleA + "/x", moduleB + "/x"}, nil, imports{"example.com/c:w", "x", true})
	weights := map[string]int{}
	for _, each := range Hotspots(project, reportOf(project, 99).Issues) {
		weights[each.Package.ImportPath] = each.Weight
		if want := map[bool]int{true: 2, false: 1}[each.Package.ModulePath == "example.com/c"]; len(each.Issues) != want {
			t.Errorf("%s has %d issues, want %d", each.Package.ImportPath, len(each.Issues), want)
		}
	}
	for _, each := range []string{"example.com/c/w", moduleA + "/x", moduleB + "/x"} {
		if weights[each] != 4 {
			t.Errorf("%s weighs %d, want the 4 of one High issue", each, weights[each])
		}
	}
}

// Another package that an import may be of is no news where the same import had an issue as severe, and is where it had none.
func TestAnotherPackageThatAnImportMayBeOfFailsNoRatchetThatTheImportWouldNot(t *testing.T) {
	write := imports{"example.com/c:w", "x", true}
	for name, test := range map[string]struct {
		before, after []string
		of            int
		passed        bool
	}{
		"the import was High":     {[]string{moduleA + "/x"}, []string{moduleA + "/x", moduleB + "/x"}, 1, true},
		"the import was only Low": {nil, []string{moduleB + "/x"}, 0, false},
		"the worst is the other":  {[]string{moduleA + "/x"}, []string{moduleB + "/x"}, 1, true},
		"nothing changed":         {[]string{moduleA + "/x"}, []string{moduleA + "/x"}, 0, true},
	} {
		got := Compare(reportOf(sharingPath(test.before, nil, write), 99), reportOf(sharingPath(test.after, nil, write), 99)).Ratchet(High)

		if got.Passed() != test.passed || got.OfOneImport != test.of {
			t.Errorf("%s: the gate passed: %t with %d of one import, want %t with %d", name, got.Passed(), got.OfOneImport, test.passed, test.of)
		}
	}
	before := reportOf(sharingPath([]string{moduleA + "/x"}, nil, write), 99)
	after := reportOf(sharingPath([]string{moduleB + "/x"}, nil, imports{"example.com/c:v", "x", true}), 99)
	move := coupling.PackageMove{Was: before.places["example.com/c/w"], Now: after.places["example.com/c/v"]}
	if got := Compare(before, after, move).Ratchet(High); !got.Passed() || got.OfOneImport != 1 {
		t.Errorf("of a package that moved the gate passed: %t with %d of one import, want that it passes with 1", got.Passed(), got.OfOneImport)
	}

	// The first one is still there, with the import that it had, so what came from it has another.
	stayed := reportOf(sharingPath([]string{moduleB + "/x"}, nil, write, imports{"example.com/c:v", "x", true}, imports{"example.com/c:u", "x", true}), 99)
	moves := []coupling.PackageMove{move, {Was: move.Was, Now: stayed.places["example.com/c/u"]}}
	if got := Compare(before, stayed, moves...).Ratchet(High); got.Passed() || len(got.Blocking) != 2 {
		t.Errorf("of two packages that came from one that stayed the gate passed: %t with %+v, want each of them to block", got.Passed(), got.Blocking)
	}
	// Of the two parts of one that is no more, one has the import that it had.
	split := reportOf(sharingPath([]string{moduleB + "/x"}, nil, imports{"example.com/c:v", "x", true}, imports{"example.com/c:u", "x", true}), 99)
	if got := Compare(before, split, moves...).Ratchet(High); got.Passed() || len(got.Blocking) != 1 {
		t.Errorf("of a package that was split the gate passed: %t with %+v, want one of the two to block", got.Passed(), got.Blocking)
	}
}
