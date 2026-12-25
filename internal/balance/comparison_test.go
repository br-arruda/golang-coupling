package balance

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheIssuesOfTwoReportsAreComparedByTheirKeys(t *testing.T) {
	issue := func(kind Kind, severity Severity, source, target string) Issue {
		return Issue{Kind: kind, Severity: severity, Source: source, Target: target, Score: 0.5, TimesLimit: 1.5}
	}
	same, resolved := issue(GodPackage, High, a, "145 functions, 39 types"), issue(GlobalComplexity, High, a, c)
	new1, new2 := issue(CascadingChangeRisk, High, a, b), issue(PrimitiveObsession, Low, a, "Save: 3 of 4 parameters")
	before, after := issue(HighEfferentCoupling, Medium, a, "31 dependencies"), issue(HighEfferentCoupling, High, a, "62 dependencies")

	got := Compare(
		Report{Issues: []Issue{same, resolved, before}, Score: 0.75, Grade: GradeB},
		Report{Issues: []Issue{after, new1, same, new2}, Score: 0.5, Grade: GradeC},
	)

	if !slices.Equal(got.New, []Issue{new1, new2}) || !slices.Equal(got.Resolved, []Issue{resolved}) ||
		!slices.Equal(got.Worsened, []Change{{Issue: after, Was: before}}) || got.Unchanged != 1 {
		t.Errorf("the comparison is %+v, want two new issues, one resolved, one worsened with what it was and one unchanged", got)
	}
	if got.ScoreDelta != -0.25 || got.Before != GradeB || got.After != GradeC {
		t.Errorf("the score changed by %v from %v to %v, want -0.25 from B to C", got.ScoreDelta, got.Before, got.After)
	}
}

func TestAStrongCouplingIsOneIssueWhateverItsKindBecame(t *testing.T) {
	issue := func(kind Kind, severity Severity, target string) Issue {
		return Issue{Kind: kind, Severity: severity, Source: a, Target: target}
	}
	still, cascading := issue(GlobalComplexity, Medium, b), issue(CascadingChangeRisk, High, b)
	for name, test := range map[string]struct {
		then, now Issue
		want      Comparison
	}{
		"rose":      {still, cascading, Comparison{Worsened: []Change{{Issue: cascading, Was: still}}}},
		"improved":  {cascading, still, Comparison{Unchanged: 1}},
		"stayed":    {issue(GlobalComplexity, High, b), cascading, Comparison{Unchanged: 1}},
		"is not it": {issue(GlobalComplexity, High, c), cascading, Comparison{New: []Issue{cascading}, Resolved: []Issue{issue(GlobalComplexity, High, c)}}},
		"is of another kind": {issue(HiddenCoupling, Medium, b), cascading,
			Comparison{New: []Issue{cascading}, Resolved: []Issue{issue(HiddenCoupling, Medium, b)}}},
	} {
		got := Compare(Report{Issues: []Issue{test.then}}, Report{Issues: []Issue{test.now}})

		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("of a coupling that %s the comparison is\n%+v, want\n%+v", name, got, test.want)
		}
	}
	rose := Compare(Report{Issues: []Issue{still}}, Report{Issues: []Issue{cascading}})
	if got := rose.Ratchet(High); !slices.Equal(got.Blocking, rose.Worsened) {
		t.Errorf("the ratchet is blocked by %+v, want the coupling that rose", got.Blocking)
	}
	if still.Key() == cascading.Key() {
		t.Error("the two kinds have one key, and the identifiers of the document come from it")
	}
}

func TestADifferenceThatOnlyTheOrderOfTheSumsMakesIsNone(t *testing.T) {
	for score, want := range map[float64]float64{math.Nextafter(0.5, 0): 0, math.Nextafter(0.5, 1): 0, 0.75: 0.25} {
		if got := Compare(Report{Score: 0.5}, Report{Score: score}).ScoreDelta; got != want {
			t.Errorf("from 0.5 to %v the score changes by %v, want %v", score, got, want)
		}
	}
}

func TestAnIssueIsWorsenedByItsSeverityItsScoreOrItsCount(t *testing.T) {
	before := Issue{Kind: HighEfferentCoupling, Severity: Medium, Source: a, Target: "31 dependencies", Score: 0.5, TimesLimit: 1.5}
	for name, test := range map[string]struct {
		change func(now *Issue)
		want   bool
	}{
		"with nothing changed":          {func(*Issue) {}, false},
		"with other words":              {func(now *Issue) { now.Description, now.Action = "x", "y" }, false},
		"with a higher severity":        {func(now *Issue) { now.Severity = High }, true},
		"with a lower severity":         {func(now *Issue) { now.Severity = Low }, false},
		"with a lower score":            {func(now *Issue) { now.Score = 0.49 }, true},
		"with a higher score":           {func(now *Issue) { now.Score = 0.51 }, false},
		"with a score a last bit lower": {func(now *Issue) { now.Score = math.Nextafter(0.5, 0) }, false},
		"with a larger count":           {func(now *Issue) { now.Target, now.TimesLimit = "32 dependencies", 1.6 }, true},
		"with a smaller count":          {func(now *Issue) { now.Target, now.TimesLimit = "30 dependencies", 1.4 }, false},
	} {
		now := before
		test.change(&now)

		got := Compare(Report{Issues: []Issue{before}}, Report{Issues: []Issue{now}})

		if (len(got.Worsened) == 1) != test.want || len(got.Worsened)+got.Unchanged != 1 {
			t.Errorf("an issue %s is worsened: %t, want %t", name, len(got.Worsened) == 1, test.want)
		}
	}
}

func TestTheCountOfAnIssueIsWhatItsKeyLeavesOut(t *testing.T) {
	for _, test := range []struct{ source, target, want string }{
		{a, "148 dependencies", "148 dependencies"},
		{"25 dependents", b, "25 dependents"},
		{a, "145 functions, 39 types", "145 functions, 39 types"},
		{a, "Store.Save: 3 of 4 parameters", "3 of 4 parameters"},
		{a, b, ""},
	} {
		issue := Issue{Source: test.source, Target: test.target}

		if got := issue.Count(); got != test.want {
			t.Errorf("the count of %s -> %s is %q, want %q", test.source, test.target, got, test.want)
		}
		if key := issue.Key(); (key.Source != test.source || key.Target != test.target) != (test.want != "") {
			t.Errorf("the key of %s -> %s is %+v, which does not leave out the count %q alone", test.source, test.target, key, test.want)
		}
	}
}

func TestARatchetIsBlockedByWhatIsNewAtItsSeverityOrRoseToIt(t *testing.T) {
	issue := func(kind Kind, severity Severity) Issue {
		return Issue{Kind: kind, Severity: severity, Source: a, Target: b}
	}
	change := func(kind Kind, was, now Severity) Change {
		return Change{Issue: issue(kind, now), Was: issue(kind, was)}
	}
	created := []Issue{issue(GlobalComplexity, High), issue(AccidentalVolatility, High), issue(GodPackage, Low)}
	grew, rose := change(HighEfferentCoupling, High, High), change(HighAfferentCoupling, Medium, High)
	mild, rare, diagnostic := change(PrimitiveObsession, Low, Medium), change(GodPackage, Low, Low), change(AccidentalVolatility, Low, High)
	comparison := Comparison{
		New: created, Resolved: []Issue{issue(HiddenCoupling, Critical)}, Worsened: []Change{grew, rose, mild, rare, diagnostic},
	}
	for _, test := range []struct {
		failOn, from   Severity
		want           []Change
		already, below int
	}{
		{0, High, []Change{{Issue: created[0]}, rose}, 1, 2},
		{High, High, []Change{{Issue: created[0]}, rose}, 1, 2},
		{Critical, Critical, nil, 0, 4},
		{Medium, Medium, []Change{{Issue: created[0]}, mild}, 2, 1},
		{Low, Low, []Change{{Issue: created[0]}, {Issue: created[2]}}, 4, 0},
	} {
		got := comparison.Ratchet(test.failOn)

		if !slices.Equal(got.Blocking, test.want) || got.FailOn != test.from || got.Passed() != (len(test.want) == 0) {
			t.Errorf("a ratchet that fails on %q gives %+v and passed: %t, want %+v from %v", test.failOn, got, got.Passed(), test.want, test.from)
		}
		if got.Already != test.already || got.Below != test.below {
			t.Errorf("a ratchet that fails on %q lets %d worsened issues pass that were there and %d below it, want %d and %d",
				test.failOn, got.Already, got.Below, test.already, test.below)
		}
	}
}

// placed is a report with an issue about each of these packages, told by their directories and their import paths, in this
// order. The description of each issue has its directory.
func placed(packages ...[2]string) Report {
	report := Report{places: map[string]string{}}
	for _, pkg := range packages {
		report.places[pkg[1]] = pkg[0]
		report.Issues = append(report.Issues, Issue{Kind: GodPackage, Severity: High, Source: pkg[1], Target: "145 functions, 9 types", Description: pkg[0]})
	}
	return report
}

func TestAnIssueIsFoundByItsDirectoryAndThenByItsImportPathInAnyOrder(t *testing.T) {
	at := func(directory, path string) [2]string { return [2]string{directory, path} }
	for name, test := range map[string]struct {
		then, now     [][2]string
		new, resolved []string // the directories
	}{
		"the path changed":      {then: [][2]string{at("./a", "a"), at("./b", "b")}, now: [][2]string{at("./a", "a/v2"), at("./b", "b")}},
		"the directory changed": {then: [][2]string{at("./a", "a"), at("./b", "b")}, now: [][2]string{at("./c", "a"), at("./b", "b")}},
		"both changed": {then: [][2]string{at("./a", "a"), at("./b", "b")}, now: [][2]string{at("./c", "c"), at("./b", "b")},
			new: []string{"./c"}, resolved: []string{"./a"}},
		"two swapped, each with the path of the other": {then: [][2]string{at("./a", "a"), at("./b", "b")}, now: [][2]string{at("./a", "b"), at("./b", "a")}},
		"one that has the path of another that is in its directory": {then: [][2]string{at("./a", "a")}, now: [][2]string{at("./a", "a/v2"), at("./c", "a")},
			new: []string{"./c"}},
		"two of now for one of then, by the directory and by the path": {then: [][2]string{at("./a", "a"), at("./b", "b")}, now: [][2]string{at("./a", "b"), at("./c", "a")},
			new: []string{"./c"}, resolved: []string{"./b"}},
	} {
		for _, isTurned := range []bool{false, true} {
			then, now := slices.Clone(test.then), slices.Clone(test.now)
			if isTurned {
				slices.Reverse(then)
				slices.Reverse(now)
			}
			before, after := placed(then...), placed(now...)

			got := Compare(before, after)

			if !slices.Equal(directoriesOf(got.New), test.new) || !slices.Equal(directoriesOf(got.Resolved), test.resolved) ||
				len(got.Worsened)+got.Unchanged != len(now)-len(test.new) {
				t.Errorf("%s (turned: %t): new are %v, resolved %v and %d in both, want %v, %v and %d", name, isTurned, directoriesOf(got.New),
					directoriesOf(got.Resolved), len(got.Worsened)+got.Unchanged, test.new, test.resolved, len(now)-len(test.new))
			}
		}
	}
}

func directoriesOf(issues []Issue) []string {
	var directories []string
	for _, issue := range issues {
		directories = append(directories, issue.Description)
	}
	return directories
}

func TestAnIssueInTheDirectoryOfItsPairIsThatOneAndNotTheOneOfItsImportPath(t *testing.T) {
	then, now := placed([2]string{"./a", "a"}, [2]string{"./b", "b"}), placed([2]string{"./b", "a"}, [2]string{"./a", "b"})
	then.Issues[0].TimesLimit, then.Issues[1].TimesLimit, now.Issues[0].TimesLimit, now.Issues[1].TimesLimit = 1, 2, 3, 3

	got := Compare(then, now)

	if len(got.Worsened) != 2 || got.Worsened[0].Description != got.Worsened[0].Was.Description || got.Worsened[1].Description != got.Worsened[1].Was.Description {
		t.Errorf("two issues that swapped their import paths are compared as %+v, want each with that of its directory", got.Worsened)
	}
}

// Nobody knows what the package b was, so what its couplings were is not known either: an issue between two others stays.
func TestTheIssuesAboutAPackageThatIsNotKnownAreNotCompared(t *testing.T) {
	issue := func(kind Kind, source, target string) Issue {
		return Issue{Kind: kind, Severity: High, Source: source, Target: target}
	}
	ofIt, ofOthers, ofOne := issue(CascadingChangeRisk, a, b), issue(CascadingChangeRisk, a, c), issue(HighEfferentCoupling, a, "31 dependencies")
	size, grown, gone := issue(GodPackage, c, "145 functions, 39 types"), issue(HighEfferentCoupling, b, "40 dependencies"), issue(GlobalComplexity, b, c)
	was := issue(HighEfferentCoupling, b, "30 dependencies")
	was.Severity = Medium
	project := coupling.NewProject("")
	project.AddReference(coupling.Package{ImportPath: a}, coupling.Package{ImportPath: b}, coupling.Reference{Kind: coupling.Call})
	all := Compare(Report{Issues: []Issue{was, gone}}, Report{Issues: []Issue{ofIt, ofOthers, ofOne, size, grown}})

	got := all.SetAside(Unsure{Packages: map[string]bool{b: true}}, project)

	if !slices.Equal(got.New, []Issue{ofOthers, size}) || len(got.Resolved)+len(got.Worsened) != 0 || !slices.Equal(got.NotCompared, []Issue{ofIt, ofOne, grown, gone}) {
		t.Errorf("the comparison is\n%+v\nwant only what is about no other package than %s and %s", got, a, c)
	}
	if verdict := got.Ratchet(High); len(verdict.Blocking) != 2 {
		t.Errorf("the gate is blocked by %+v, want only the two that are compared", verdict.Blocking)
	}
	got = all.SetAside(Unsure{Couplings: map[Ends]bool{{a, b}: true}}, project)
	if !slices.Equal(got.New, []Issue{ofOthers, size}) || !slices.Equal(got.NotCompared, []Issue{ofIt, ofOne, grown}) || !slices.Equal(got.Resolved, []Issue{gone}) {
		t.Errorf("with only the coupling of %s with %s not known the comparison is\n%+v\nwant what is about it and what counts it apart", a, b, got)
	}
	if got := all.SetAside(Unsure{}, project); !reflect.DeepEqual(got, all) {
		t.Errorf("with every package known the comparison is %+v, want %+v", got, all)
	}
}

// A package that is test support since the change took its issues with it, and those of a hub that counted it. None is resolved, and
// no other issue is told so.
func TestAnIssueThatWentAwayWithTestSupportIsNotResolved(t *testing.T) {
	in := func(path string) coupling.Package { return coupling.Package{ImportPath: path} }
	project := func(support []string, couplings ...string) *coupling.Project {
		made := coupling.NewProject("")
		for _, each := range couplings {
			var from, to string
			_, _ = fmt.Sscan(each, &from, &to)
			made.AddPackage(in(from))
			made.AddPackage(in(to))
			made.AddReference(in(from), in(to), coupling.Reference{Kind: coupling.Call})
		}
		for _, each := range support {
			made.AddTestSupport(in(each), "")
		}
		return made
	}
	of := func(kind Kind, source, target string) Issue {
		return Issue{Kind: kind, Severity: High, Source: source, Target: target}
	}
	before := project(nil, "kit hub", "x hub", "y hub", "y other")
	limits := Limits{Dependencies: 1, Dependents: 2}
	hub := of(HighAfferentCoupling, "3 dependents", "hub")
	for name, test := range map[string]struct {
		issue     Issue
		now       *coupling.Project
		isSupport bool
	}{
		"a coupling of it":                             {of(CascadingChangeRisk, "kit", "hub"), project([]string{"kit"}, "x hub", "y hub"), true},
		"a coupling with it":                           {of(HiddenCoupling, "hub", "kit"), project([]string{"kit"}, "x hub", "y hub"), true},
		"its size":                                     {of(GodPackage, "kit", "130 functions, 2 types"), project([]string{"kit"}, "x hub", "y hub"), true},
		"a hub that it made one":                       {hub, project([]string{"kit"}, "x hub", "y hub"), true},
		"a hub that would be none with it":             {hub, project([]string{"kit"}, "x hub"), false},
		"a hub that is gone":                           {hub, project([]string{"kit"}, "x other"), false},
		"another hub":                                  {of(HighAfferentCoupling, "3 dependents", "other"), project([]string{"kit"}, "x hub", "y hub"), false},
		"a coupling of others":                         {of(CascadingChangeRisk, "x", "hub"), project([]string{"kit"}, "x hub", "y hub"), false},
		"a coupling of it, and it is of the product":   {of(CascadingChangeRisk, "kit", "hub"), project(nil, "x hub", "y hub"), false},
		"a coupling of it, and other is test support":  {of(CascadingChangeRisk, "kit", "hub"), project([]string{"other"}, "x hub", "y hub"), false},
		"a hub of which a dependent is of the product": {hub, project(nil, "x hub", "y hub"), false},
	} {
		got := Comparison{New: []Issue{test.issue}, Resolved: []Issue{test.issue}}.SetTestSupportAside(before, test.now, limits)

		support, resolved := []Issue{}, []Issue{test.issue}
		if test.isSupport {
			support, resolved = resolved, support
		}
		if !slices.Equal(got.OfTestSupport, support) || !slices.Equal(got.Resolved, resolved) || len(got.New) != 1 {
			t.Errorf("%s: the comparison is %+v, want it as one of test support: %t", name, got, test.isSupport)
		}
	}
}
