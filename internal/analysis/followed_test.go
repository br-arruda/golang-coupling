package analysis_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

const rulesOfShop = `package rules

type linter struct{ strict bool }

func (l linter) lint() { step(1) }

func step(int) {}

func Templates() { linter{}.lint() }

func Values() { step(2) }

func Twice() { Values() }

func Other() {}

type Rule interface{ Check() }

type first struct{}

func (first) Check() { inside() }

func inside() {}

func Of() Rule { return first{} }

type Kit struct{ own int }

func (*Kit) Open() { inside() }
`

// shopOfRules has a package of rules, one that uses each of its names, and a way from it over two more packages. Each has a test.
func shopOfRules() map[string]string {
	files := map[string]string{
		"go.mod":         goModOfShop,
		"rules/rules.go": rulesOfShop,
		"lint/lint.go":   "package lint\n\nimport \"example.com/shop/rules\"\n\nfunc All() { rules.Templates(); each() }\n\nfunc each() { rules.Other() }\n\nfunc Free() {}\n",
		"action/a.go":    "package action\n\nimport \"example.com/shop/lint\"\n\nvar Run = lint.All\n",
		"cmd/main.go":    "package main\n\nimport (\n\t\"example.com/shop/action\"\n\t\"example.com/shop/rules\"\n)\n\nfunc main() { action.Run(); rules.Values() }\n",
		"far/far.go":     "package far\n\nimport \"example.com/shop/action\"\n\nfunc Go() { action.Run() }\n",
		"beside/b.go":    "package beside\n\nimport (\n\t\"example.com/shop/lint\"\n\t\"example.com/shop/rules\"\n)\n\nfunc B() { lint.Free(); rules.Other(); rules.Twice() }\n",
		"called/c.go":    "package called\n\nimport \"example.com/shop/rules\"\n\nfunc C() { rules.Of().Check() }\n",
		"kit/k.go":       "package kit\n\nimport \"example.com/shop/rules\"\n\nfunc K(k *rules.Kit) { k.Open() }\n",
	}
	for name, pkg := range map[string]string{"rules": "rules", "lint": "lint", "action": "action", "cmd": "main", "beside": "beside", "called": "called", "kit": "kit"} {
		files[name+"/x_test.go"] = "package " + pkg + "\n\n" + aTest
	}
	files["far/x_test.go"] = "//go:build slow\n\npackage far\n"
	return files
}

// reachedIn tells the names that reach each declaration that is not as it was, for those that have one.
func reachedIn(of *review.Review) string {
	var text strings.Builder
	for _, pkg := range of.Packages {
		for _, each := range pkg.Declarations {
			if len(each.ReachedBy) > 0 {
				_, _ = fmt.Fprintf(&text, "%s of %s by %s\n", each.Name, pkg.Directory, strings.Join(each.ReachedBy, ","))
			}
		}
	}
	return text.String()
}

func TestWhatChangedInsideAPackageIsFollowedToThePackagesThatItReaches(t *testing.T) {
	t.Parallel()
	const itself = "rules example.com/shop/rules from .: changed\n"
	rules := func(pairs ...string) map[string]string {
		return map[string]string{"rules/rules.go": strings.NewReplacer(pairs...).Replace(rulesOfShop)}
	}
	cases := map[string]struct {
		files        map[string]string
		names, tests string
		isFollowed   bool
	}{
		"a method that no other package sees": {
			rules("lint() { step(1) }", "lint() { step(3) }"), "linter.lint of rules by Templates\n",
			itself + "lint example.com/shop/lint from .: 1 away by Templates of rules\n" +
				"action example.com/shop/action from .: 2 away by All of lint\n" +
				"cmd example.com/shop/cmd from .: 3 away by Run of action\nfar example.com/shop/far from .: 3 away by Run of action not built\n", true,
		},
		"a function that two names reach, of which each package has its nearest": {
			rules("step(int) {}", "step(int) { _ = 1 }"), "step of rules by Templates,Twice,Values\n",
			itself + "beside example.com/shop/beside from .: 1 away by Twice of rules\ncmd example.com/shop/cmd from .: 1 away by Values of rules\nlint example.com/shop/lint from .: 1 away by Templates of rules\n" +
				"action example.com/shop/action from .: 2 away by All of lint\nfar example.com/shop/far from .: 3 away by Run of action not built\n", true,
		},
		"a name that others see and that is reached too, whose users are told as such": {
			rules("Templates() {", "Templates() { _ = 1;", "step(int) {}", "step(int) { _ = 1 }"), "step of rules by Twice,Values\n",
			itself + "lint example.com/shop/lint from .: uses Templates of rules\nbeside example.com/shop/beside from .: 1 away by Twice of rules\ncmd example.com/shop/cmd from .: 1 away by Values of rules\n", true,
		},
		"a name that others see, changed only inside, that another one uses": {
			rules("Values() {", "Values() { _ = 1;"), "Values of rules by Twice\n",
			itself + "cmd example.com/shop/cmd from .: uses Values of rules\nbeside example.com/shop/beside from .: 1 away by Twice of rules\n", true,
		},
		"a function of a package that uses the others": {
			map[string]string{"lint/lint.go": "package lint\n\nimport \"example.com/shop/rules\"\n\nfunc All() { rules.Templates(); each() }\n\nfunc each() { rules.Other(); _ = 1 }\n\nfunc Free() {}\n"},
			"each of lint by All\n",
			"lint example.com/shop/lint from .: changed\naction example.com/shop/action from .: 1 away by All of lint\n" +
				"cmd example.com/shop/cmd from .: 2 away by Run of action\nfar example.com/shop/far from .: 2 away by Run of action not built\n", true,
		},
		"what is called through an interface, which is not followed": {
			rules("Check() { inside() }", "Check() { inside(); _ = 1 }"), "", itself, true,
		},
		"a method of a type that others can write": {
			rules("inside() {}", "inside() { _ = 1 }"), "inside of rules by Kit.Open\n",
			itself + "kit example.com/shop/kit from .: 1 away by Kit.Open of rules\n", true,
		},
		"a field that is new, which no name that is as it was uses": {
			rules("strict bool", "strict, loud bool"), "", itself, true,
		},
		"a name that is new, and one that is gone": {
			rules("func Other() {}\n", "func Other() {}\n\nfunc fresh() {}\n", "func (*Kit) Open() { inside() }\n", ""), "",
			itself + "kit example.com/shop/kit from .: uses Kit.Open of rules\n", true,
		},
		"the inside of a command": {
			map[string]string{"cmd/main.go": "package main\n\nfunc main() { _ = 1 }\n"}, "", "cmd example.com/shop/cmd from .: changed\n", false,
		},
		"no code": {map[string]string{"README.md": "More.\n"}, "", "", false},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, _ := usesAfter(t, shopOfRules(), test.files)

			wantTests(t, got, test.tests)
			if names := reachedIn(got); names != test.names || got.IsFollowed != test.isFollowed {
				t.Errorf("that it is followed is %t, and what changed is reached\n%s\nwant %t and\n%s", got.IsFollowed, names, test.isFollowed, test.names)
			}
			if got.Tests.Tested != 8 && len(test.tests) > 0 {
				t.Errorf("%d directories are told to have tests, want 8", got.Tests.Tested)
			}
		})
	}
}

// The package plain has no test, and the names of tie come by a directive, which is not followed.
func TestTheNamesThatLeadToAPackageAreThoseOfTheNearestInOrder(t *testing.T) {
	t.Parallel()
	const a = "package a\n\nfunc in() int { return 1 }\n\nvar C, D = two(in())\n\nfunc two(int) (x, y func() int) { return }\n\nfunc A() { ping() }\n\nfunc B() { in() }\n\nfunc ping() { pong() }\n\nfunc pong() { ping(); in() }\n"
	before := map[string]string{
		"go.mod":     goModOfShop,
		"use/use.go": "package use\n\nimport (\n\t\"example.com/shop/a\"\n%s)\n\nfunc Use() {\n\ta.C(); a.B(); a.A()\n%s}\n\nvar One, Two = two(a.C())\n\nfunc two(int) (x, y int) { return }\n",
		"over/o.go":  "package over\n\nimport \"example.com/shop/use\"\n\nvar V = use.Two\n",
		"plain/p.go": "package plain\n\nimport \"example.com/shop/a\"\n\nvar V = a.C()\n",
		"tie/t.go":   "package tie\n\nimport (\n\t_ \"unsafe\"\n\n\t_ \"example.com/shop/a\"\n)\n\n//go:linkname tied example.com/shop/a.pong\nfunc tied()\n",
	}
	for _, pkg := range []string{"use", "over", "tie"} {
		before[pkg+"/a_test.go"] = "package " + pkg + "\n"
	}
	after := map[string]string{"a/a.go": strings.Replace(a, "return 1", "return 2", 1)}
	before["a/a.go"] = a
	var imports, uses, by, without string
	for _, pkg := range []string{"b", "c", "d", "e"} {
		of := "package " + pkg + "\n\nvar in = 1\n\nfunc Z() { _ = in }\n\nfunc Y() { _ = in }\n"
		before[pkg+"/a.go"], after[pkg+"/a.go"] = of, strings.Replace(of, "in = 1", "in = 2", 1)
		imports, uses = "\t\"example.com/shop/"+pkg+"\"\n"+imports, "\t"+pkg+".Z(); "+pkg+".Y()\n"+uses
		by += " by Y,Z of " + pkg
		without += "without " + pkg + " example.com/shop/" + pkg + "\n"
	}
	before["use/use.go"] = fmt.Sprintf(before["use/use.go"], imports, uses)

	got, _ := usesAfter(t, before, after)

	wantTests(t, got, "use example.com/shop/use from .: 1 away by A,B,C of a"+by+"\nover example.com/shop/over from .: 2 away by Two of use\nwithout a example.com/shop/a\n"+without)
}

// A review of an analysis that kept nothing of the inside of the packages does not say that it followed what changed there.
func TestAReviewSaysThatItFollowedAChangeOnlyWhereItDid(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, shopOfRules())
	write(t, filepath.Join(repository, "rules", "rules.go"), strings.Replace(rulesOfShop, "step(int) {}", "step(int) { _ = 1 }", 1))
	revision, err := analysis.RevisionOf(analysis.Options{Path: repository, Present: present}, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for name, read := range map[string]struct {
		of   func() (*analysis.Analysis, error)
		want bool
	}{"for a review": {revision.NowToReview, true}, "for a comparison": {revision.Now, false}} {
		now, err := read.of()
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := revision.Review(realDirectory(t), now)
		if err != nil {
			t.Fatal(err)
		}
		if got.IsFollowed != read.want || len(got.Tests.Reached) > 0 != read.want {
			t.Errorf("%s, that it is followed is %t, with %d packages reached, want %t and some only then", name, got.IsFollowed, len(got.Tests.Reached), read.want)
		}
	}
}

// What may behave otherwise is evidence for the tests and for a reader. The project has an issue, which a new use, a volatility or a strength
// that came from the following would move.
func TestAReviewThatMakesOneAnalysisIsTheSameWhetherOrNotAChangeIsFollowed(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, shopOfRules())
	write(t, filepath.Join(repository, "guide.md"), "A shop.\n")
	revision, err := analysis.RevisionOf(analysis.Options{Path: repository, Present: present}, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	var reviews []*review.Review
	for _, read := range []func() (*analysis.Analysis, error){revision.NowToReview, revision.Now} {
		now, err := read()
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := revision.Review(realDirectory(t), now)
		if err != nil {
			t.Fatal(err)
		}
		reviews = append(reviews, got)
	}

	if !reviews[0].IssuesOfRevision || reviews[0].IsFollowed || !reflect.DeepEqual(reviews[0], reviews[1]) {
		t.Errorf("after a change of a document the review is %+v, want the one of a single analysis that follows nothing, %+v", reviews[0], reviews[1])
	}
}

// The hidden name that a generated file declares is used by one that others see, which would be reached if the file were compared.
func TestNothingIsFollowedFromAChangedFileThatIsNotCompared(t *testing.T) {
	t.Parallel()
	const made = "// Code generated by a tool. DO NOT EDIT.\n\npackage rules\n\nfunc made() int { return %d }\n"
	files := shopOfRules()
	files["rules/gen.go"] = fmt.Sprintf(made, 1)
	files["rules/rules.go"] = strings.Replace(rulesOfShop, "func Other() {}", "func Other() { made() }", 1)

	got, _ := usesAfter(t, files, map[string]string{"rules/gen.go": fmt.Sprintf(made, 2)})

	if uncompared := got.Uncompared(nil); got.IsFollowed || len(got.Tests.Reached) > 0 || len(uncompared) != 1 || uncompared[0].Reason != review.Generated {
		t.Errorf("that it is followed is %t, with %d packages reached and %+v not compared, want only the generated file, and nothing followed", got.IsFollowed, len(got.Tests.Reached), uncompared)
	}
}

// A package that uses a name of its own test files was read whole, whatever go build says of it, so what changed there is followed as anywhere
// else. Of a file that does not parse nothing is known.
func TestAChangeIsFollowedFromAPackageThatNeedsItsTestsAndNotFromAFileThatDoesNotParse(t *testing.T) {
	t.Parallel()
	const names, tests = "step of rules by Templates,Twice,Values\n", "rules example.com/shop/rules from .: changed\n" +
		"beside example.com/shop/beside from .: 1 away by Twice of rules\ncmd example.com/shop/cmd from .: 1 away by Values of rules\nlint example.com/shop/lint from .: 1 away by Templates of rules\n" +
		"action example.com/shop/action from .: 2 away by All of lint\nfar example.com/shop/far from .: 3 away by Run of action not built\n"
	cases := map[string]struct {
		step         string
		needs        bool
		names, tests string
		uncompared   int
	}{
		"it uses only what its own files declare":  {"step(int) { _ = 1 }", false, names, tests, 0},
		"it uses a name of its tests":              {"step(int) { _ = 1 }", true, names, tests, 0},
		"it uses one, and its file does not parse": {"step(int) { _ = }", true, "", "rules example.com/shop/rules from .: changed\n", 1},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := shopOfRules()
			if test.needs {
				files["rules/rules.go"] = strings.Replace(rulesOfShop, "Values() { ", "Values() { ofTests(); ", 1)
				files["rules/x_test.go"] += "\nfunc ofTests() {}\n"
			}

			got, _ := usesAfter(t, files, map[string]string{"rules/rules.go": strings.Replace(files["rules/rules.go"], "step(int) {}", test.step, 1)})

			wantTests(t, got, test.tests)
			if names, uncompared := reachedIn(got), got.Uncompared(nil); names != test.names || got.IsFollowed != (test.uncompared == 0) || len(uncompared) != test.uncompared {
				t.Errorf("that it is followed is %t, %+v is not compared, and what changed is reached\n%s\nwant %d not compared and\n%s", got.IsFollowed, uncompared, names, test.uncompared, test.names)
			}
			isNoted := slices.ContainsFunc(got.Unknown.Manifest.Notes, func(each manifest.Note) bool { return each.Name == "names-of-tests" })
			if isNoted != (test.needs && test.uncompared == 0) {
				t.Errorf("that the package needs its tests is told is %t", isNoted)
			}
		})
	}
}

func TestFollowingWhatChangedMovesNeitherTheIssuesNorTheScore(t *testing.T) {
	t.Parallel()
	files := shopOfRules()
	files[".coupling.toml"] = "[subdomains]\ncore = ['rules', 'action']\nsupporting = ['lint', 'beside']\n"
	files["beside/b.go"] = "package beside\n\nimport \"example.com/shop/rules\"\n\nfunc B() { rules.Level = 1; rules.Twice() }\n"
	files["rules/rules.go"] = rulesOfShop + "\nvar Level int\n"
	repository := repositoryOf(t, files)
	write(t, filepath.Join(repository, "rules", "rules.go"), strings.Replace(files["rules/rules.go"], "step(int) {}", "step(int) { _ = 1 }", 1))
	revision, err := analysis.RevisionOf(analysis.Options{Path: repository, AllIssues: true, Present: present}, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	now, err := revision.Now()
	if err != nil {
		t.Fatal(err)
	}
	then, err := revision.Run(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	followed, err := revision.NowToReview()
	if err != nil {
		t.Fatal(err)
	}

	got, reviewed, err := revision.Review(realDirectory(t), followed)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Tests.Reached) == 0 || len(now.Report.Issues) == 0 {
		t.Fatalf("%d packages were reached in a project with %d issues, want some of each", len(got.Tests.Reached), len(now.Report.Issues))
	}
	for name, sides := range map[string][2]*analysis.Analysis{"now": {now, followed}, "the revision": {then, reviewed}} {
		if want, is := sides[0], sides[1]; !reflect.DeepEqual(is.Report, want.Report) || !reflect.DeepEqual(is.Project.Couplings(), want.Project.Couplings()) || !reflect.DeepEqual(is.CoChanges, want.CoChanges) {
			t.Errorf("%s is\n%+v\nwant it as with nothing followed\n%+v", name, is.Report, want.Report)
		}
	}
}
