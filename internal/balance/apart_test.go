package balance

import (
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// sideWith has the packages a, b and c, each in a directory of its name, where a writes a variable of b with a declared volatility
// that the commits do not touch.
func sideWith(change func(project *coupling.Project, a, b, c coupling.Package)) *coupling.Project {
	project := coupling.NewProject("example.com/app")
	project.SetRoot("/app")
	packages := map[string]coupling.Package{}
	for _, each := range []string{"a", "b", "c"} {
		packages[each] = appPackage(each)
		project.AddPackage(packages[each])
		project.Describe(packages[each], coupling.Traits{Directory: "/app/" + each})
	}
	project.AddReference(packages["a"], packages["b"], coupling.Reference{File: "a/a.go", Line: 3, Kind: coupling.VariableWrite, Name: "X"})
	if change != nil {
		change(project, packages["a"], packages["b"], packages["c"])
	}
	return project
}

func TestAnIssueWithNoChangedPackageComesAfterTheOthersWithWhatIsNotTheSame(t *testing.T) {
	describe := func(pkg coupling.Package, change func(*coupling.Traits), project *coupling.Project) {
		traits, _ := project.Traits(pkg)
		change(&traits)
		project.Describe(pkg, traits)
	}
	changedOn := func(commits int) func(*coupling.Traits) {
		return func(traits *coupling.Traits) {
			traits.Volatility = coupling.VolatilityEvidence{HistoryRead: true, Commits: commits, Days: commits}
		}
	}
	for name, test := range map[string]struct {
		issue Issue
		after func(project *coupling.Project, a, b, c coupling.Package)
		want  []Cause
	}{
		"nothing that is known":   {Issue{Kind: GlobalComplexity, Source: a, Target: b}, nil, []Cause{NotFound}},
		"the size of the package": {Issue{Kind: GodPackage, Source: a, Target: "130 functions, 1 types"}, nil, []Cause{NotFound}},
		"another use": {Issue{Kind: GlobalComplexity, Source: a, Target: b}, func(project *coupling.Project, a, b, _ coupling.Package) {
			project.AddReference(a, b, coupling.Reference{File: "a/a.go", Line: 4, Kind: coupling.VariableWrite, Name: "Y"})
		}, []Cause{OtherUses}},
		"commits of the target": {Issue{Kind: CascadingChangeRisk, Source: a, Target: b}, func(project *coupling.Project, _, b, _ coupling.Package) {
			describe(b, changedOn(3), project)
		}, []Cause{OtherCommits}},
		"commits of a type that is written through": {Issue{Kind: CascadingChangeRisk, Source: a, Target: b}, func(project *coupling.Project, a, b, c coupling.Package) {
			project.AddWrittenTypes(a, b, coupling.WrittenType{Package: c, Name: "T"})
			describe(c, changedOn(2), project)
		}, []Cause{OtherCommits}},
		"what the commits changed, looked at on one side alone": {Issue{Kind: GlobalComplexity, Source: a, Target: b}, func(project *coupling.Project, _, b, _ coupling.Package) {
			describe(b, func(traits *coupling.Traits) { traits.Used = usedAfter(2, 1) }, project)
		}, []Cause{NotFound}},
		"a dependent more": {Issue{Kind: HighAfferentCoupling, Source: "2 dependents", Target: b}, func(project *coupling.Project, _, b, c coupling.Package) {
			project.AddReference(c, b, coupling.Reference{Kind: coupling.Call, Name: "F"})
			describe(b, changedOn(3), project)
		}, []Cause{OtherDependents, OtherCommits}},
		"a dependency more": {Issue{Kind: HighEfferentCoupling, Source: a, Target: "2 dependencies"}, func(project *coupling.Project, a, _, c coupling.Package) {
			project.AddReference(a, c, coupling.Reference{Kind: coupling.Call, Name: "F"})
		}, []Cause{OtherUses}},
		"an entrypoint no more": {Issue{Kind: HighEfferentCoupling, Source: a, Target: "1 dependencies"}, func(project *coupling.Project, a, _, c coupling.Package) {
			describe(a, func(traits *coupling.Traits) { traits.Command = true }, project)
		}, []Cause{OtherDependents}},
		"the import of a test": {Issue{Kind: HiddenCoupling, Source: a, Target: c}, func(project *coupling.Project, a, _, c coupling.Package) {
			project.AddTestImport(a, c)
		}, []Cause{OtherTie}},
		"files that changed together": {Issue{Kind: HiddenCoupling, Source: a, Target: c}, nil, []Cause{OtherCommits}},
		"days of the package":         {Issue{Kind: AccidentalVolatility, Source: a, Target: a}, func(project *coupling.Project, a, _, _ coupling.Package) { describe(a, changedOn(9), project) }, []Cause{OtherCommits}},
		"days of the others":          {Issue{Kind: AccidentalVolatility, Source: a, Target: a}, func(project *coupling.Project, _, b, _ coupling.Package) { describe(b, changedOn(9), project) }, []Cause{OtherRank}},
	} {
		sides := Sides{Before: sideWith(nil), After: sideWith(test.after)}
		ofChanged := Issue{Kind: PrimitiveObsession, Source: "example.com/app/d", Target: "F: 3 of 3 parameters"}
		sides.After.AddPackage(appPackage("d"))
		sides.After.Describe(appPackage("d"), coupling.Traits{Directory: "/app/d"})

		got := Comparison{New: []Issue{test.issue, ofChanged}, Worsened: []Change{{Issue: test.issue}}, Resolved: []Issue{test.issue}}.
			Attribute(sides, []string{"./d", "./e"})

		if len(got.New) != 2 || got.New[0].Issue != ofChanged || got.New[0].IsApart() || !got.New[1].IsApart() {
			t.Errorf("with %s the new issues are %+v, want the one with a changed package first", name, got.New)
			continue
		}
		for _, each := range []Attributed{got.New[1], got.Worsened[0], got.Resolved[0]} {
			if each.Issue != test.issue || !slices.Equal(each.Causes, test.want) {
				t.Errorf("with %s the causes are %q, want %q", name, each.Causes, test.want)
			}
		}
	}
}

func TestTheCommitsOfWhatIsUsedAreComparedWhereBothSidesLookedAtThem(t *testing.T) {
	using := func(changes, wide int) *coupling.Project {
		return sideWith(func(project *coupling.Project, _, b, _ coupling.Package) {
			project.Describe(b, coupling.Traits{Directory: "/app/b", Used: usedAfter(changes, wide)})
		})
	}
	hub := Issue{Kind: HighAfferentCoupling, Source: "1 dependents", Target: b}
	for name, test := range map[string]struct {
		after *coupling.Project
		want  Cause
	}{"a change more": {using(3, 1), OtherCommits}, "a wide one more": {using(2, 2), OtherCommits}, "the same": {using(2, 1), NotFound}} {
		got := Comparison{New: []Issue{hub}}.Attribute(Sides{Before: using(2, 1), After: test.after}, nil)
		if causes := got.New[0].Causes; !slices.Equal(causes, []Cause{test.want}) {
			t.Errorf("with %s the causes are %q, want %q", name, causes, test.want)
		}
	}
}

func TestAPackageThatOnlyOneSideHasIsNotToldByItsCommits(t *testing.T) {
	after := sideWith(func(project *coupling.Project, _, _, _ coupling.Package) {
		project.AddPackage(appPackage("d"))
		project.Describe(appPackage("d"), coupling.Traits{Directory: "/app/d", Volatility: churned})
	})
	god := Issue{Kind: GodPackage, Source: "example.com/app/d", Target: "130 functions, 1 types"}

	got := Comparison{New: []Issue{god}}.Attribute(Sides{Before: sideWith(nil), After: after}, nil)

	if causes := got.New[0].Causes; !slices.Equal(causes, []Cause{NotFound}) {
		t.Errorf("the causes are %q, want that none was found", causes)
	}
}

func TestAnIssueIsOfTheChangeByItsSourceOrItsTargetWhereItIsOnItsSide(t *testing.T) {
	moved := coupling.NewProject("example.com/new")
	moved.SetRoot("/copy")
	for _, each := range []string{"a", "b"} {
		pkg := coupling.Package{ImportPath: "example.com/new/" + each, ModulePath: "example.com/new"}
		moved.AddPackage(pkg)
		moved.Describe(pkg, coupling.Traits{Directory: "/copy/" + each})
	}
	is := Issue{Kind: GlobalComplexity, Source: "example.com/new/a", Target: "example.com/new/b"}
	was := Issue{Kind: GlobalComplexity, Source: a, Target: b}
	sides := Sides{Before: sideWith(nil), After: moved}

	for _, test := range []struct {
		changed string
		want    bool
	}{{"./a", false}, {"./b", false}, {"./c", true}} {
		got := Comparison{New: []Issue{is}, Resolved: []Issue{was}}.Attribute(sides, []string{test.changed})
		if got.New[0].IsApart() != test.want || got.Resolved[0].IsApart() != test.want {
			t.Errorf("with %s changed the issues are %+v, want each told apart: %v", test.changed, got, test.want)
		}
	}
}
