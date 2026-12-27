package balance

import (
	"fmt"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// tiedBy is a project in which each of these packages refers to another, given as "from to".
func tiedBy(ties ...string) *coupling.Project {
	project := coupling.NewProject("")
	for _, each := range ties {
		var from, to string
		_, _ = fmt.Sscan(each, &from, &to)
		project.AddPackage(coupling.Package{ImportPath: from})
		project.AddPackage(coupling.Package{ImportPath: to})
		project.AddReference(coupling.Package{ImportPath: from}, coupling.Package{ImportPath: to}, coupling.Reference{Kind: coupling.Call})
	}
	return project
}

// users are ties of so many packages, named after the letter, to the hub.
func users(letter string, count int) []string {
	var ties []string
	for i := range count {
		ties = append(ties, fmt.Sprintf("%s%d hub", letter, i))
	}
	return ties
}

// used are the same the other way round.
func used(letter string, count int) []string {
	var ties []string
	for i := range count {
		ties = append(ties, fmt.Sprintf("hub %s%d", letter, i))
	}
	return ties
}

// The limits are of three. The couplings with "odd" are those that are not sure.
func TestAHubIsNotComparedOnlyWhenACouplingThatItCountsMayHaveMadeItOne(t *testing.T) {
	const isNew, worsened, resolved, unchanged, apart = "new", "worsened", "resolved", "unchanged", "not compared"
	of, on := Unsure{Lacking: map[Ends]bool{{"odd", "hub"}: true}}, Unsure{Lacking: map[Ends]bool{{"hub", "odd"}: true}}
	for name, test := range map[string]struct {
		before, now []string
		unsure      Unsure
		want        string
	}{
		"dependents, and one that it uses is not sure":       {users("a", 1), append(users("a", 9), "hub odd"), on, isNew},
		"dependencies, and one that uses it is not sure":     {used("a", 1), append(used("a", 9), "odd hub"), of, isNew},
		"dependents, and with one more it was still within":  {users("a", 2), append(users("a", 9), "odd hub"), of, isNew},
		"dependents, and with one more it was one":           {users("a", 3), append(users("a", 9), "odd hub"), of, apart},
		"dependencies, and with one more it was one":         {used("a", 3), append(used("a", 9), "hub odd"), on, apart},
		"dependents, and the revision counts the same one":   {append(users("a", 2), "odd hub"), append(users("a", 9), "odd hub"), of, isNew},
		"dependents, and the only one more is the one":       {users("a", 3), append(users("a", 3), "odd hub"), of, apart},
		"dependents, and the one is gone now":                {users("a", 3), users("a", 9), of, apart},
		"dependencies, and the one is gone now":              {used("a", 3), used("a", 9), on, apart},
		"more dependents, and what it was is as bad with it": {users("a", 4), append(users("a", 9), "odd hub"), of, worsened},
		"more dependents, and what it was may be worse":      {users("a", 6), append(users("a", 9), "odd hub"), of, apart},
		"more dependents, and they may be as many":           {users("a", 4), append(users("a", 4), "odd hub"), of, apart},
		"fewer dependents":                                       {users("a", 4), append(users("a", 2), "odd hub"), of, resolved},
		"dependents of a package that is not known":              {users("a", 1), users("a", 9), Unsure{Packages: map[string]bool{"hub": true}}, apart},
		"fewer dependents of one that is not known":              {users("a", 9), users("a", 1), Unsure{Packages: map[string]bool{"hub": true}}, apart},
		"dependents, and one that is not known was not of it":    {users("a", 2), append(users("a", 9), "odd hub"), Unsure{Packages: map[string]bool{"odd": true}}, isNew},
		"dependents, and one that is not known may be two":       {append(users("a", 2), "odd hub"), append(users("a", 9), "odd hub"), Unsure{Packages: map[string]bool{"odd": true}}, apart},
		"fewer dependents, and one that is not known was of it":  {append(users("a", 3), "odd hub"), append(users("a", 1), "odd hub"), Unsure{Packages: map[string]bool{"odd": true}}, apart},
		"dependents, and one that it uses is not known":          {users("a", 1), append(users("a", 9), "hub odd"), Unsure{Packages: map[string]bool{"odd": true}}, isNew},
		"dependents that are as they were, and one is not known": {users("a", 9), users("a", 9), of, unchanged},
	} {
		limits := Limits{Dependencies: 3, Dependents: 3}
		before, now := tiedBy(test.before...), tiedBy(test.now...)
		report := func(project *coupling.Project) Report {
			return NewReport(project, Structure(project, limits), History{}, true)
		}

		got := Compare(report(before), report(now)).SetAside(test.unsure, before, now, limits)

		told := map[string]int{isNew: len(got.New), worsened: len(got.Worsened), resolved: len(got.Resolved), unchanged: got.Unchanged, apart: len(got.NotCompared)}
		if told[test.want] != 1 || len(got.New)+len(got.Worsened)+len(got.Resolved)+got.Unchanged+len(got.NotCompared) != 1 {
			t.Errorf("%s: the hub is told as %v, want %s", name, told, test.want)
		}
	}
}

// What changes more often now is as bad as it is told, however many there were.
func TestAHubThatIsWorseByWhatItsPackageChangesIsComparedWhateverItCounted(t *testing.T) {
	limits, hub := Limits{Dependencies: 3, Dependents: 3}, coupling.Package{ImportPath: "hub"}
	before, now := tiedBy(used("a", 4)...), tiedBy(append(used("a", 3), "hub odd")...)
	before.Describe(hub, coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Generic}})
	now.Describe(hub, coupling.Traits{Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core}})

	got := Compare(NewReport(before, Structure(before, limits), History{}, true), NewReport(now, Structure(now, limits), History{}, true)).
		SetAside(Unsure{Lacking: map[Ends]bool{{"hub", "odd"}: true}}, before, now, limits)

	if len(got.Worsened) != 1 || got.Worsened[0].Was.Severity != Low || got.Worsened[0].Severity != Medium {
		t.Errorf("the comparison is %+v, want the hub as worse, from Low to Medium", got)
	}
}

// A package at the revision is the one of the same directory, whatever its import path was.
func TestWhatAHubWasIsLookedForByItsDirectory(t *testing.T) {
	limits := Limits{Dependencies: 3, Dependents: 3}
	in := func(path string, count int, more ...string) *coupling.Project {
		project := coupling.NewProject("")
		project.SetRoot("/src")
		hub := coupling.Package{ImportPath: path}
		project.AddPackage(hub)
		project.Describe(hub, coupling.Traits{Directory: "/src/hub"})
		for _, each := range append(users("a", count), more...) {
			var from string
			_, _ = fmt.Sscan(each, &from)
			project.AddPackage(coupling.Package{ImportPath: from})
			project.AddReference(coupling.Package{ImportPath: from}, hub, coupling.Reference{Kind: coupling.Call})
		}
		return project
	}
	before, now := in("old/hub", 3), in("new/hub", 9, "odd hub")

	got := Compare(NewReport(before, nil, History{}, true), NewReport(now, Structure(now, limits), History{}, true)).
		SetAside(Unsure{Lacking: map[Ends]bool{{"odd", "old/hub"}: true}}, before, now, limits)

	if len(got.NotCompared) != 1 {
		t.Errorf("the comparison is %+v, want the hub as not compared: it had three dependents, and may have had four", got)
	}
}

func TestAnIssueThatCountsNoCouplingIsAsideOnlyForItsOwnPackages(t *testing.T) {
	project := tiedBy("a b")
	for _, test := range []struct {
		issue                Issue
		byCoupling, byTarget bool // by the coupling of a with b, and by b
	}{
		{Issue{Kind: GlobalComplexity, Source: "a", Target: "b"}, true, true},
		{Issue{Kind: CascadingChangeRisk, Source: "a", Target: "b"}, true, true},
		{Issue{Kind: CascadingChangeRisk, Source: "b", Target: "a"}, false, true},
		{Issue{Kind: HiddenCoupling, Source: "a", Target: "b"}, true, true},
		{Issue{Kind: HiddenCoupling, Source: "b", Target: "a"}, true, true},
		{Issue{Kind: HiddenCoupling, Source: "a", Target: "c"}, false, false},
		{Issue{Kind: GodPackage, Source: "a", Target: "130 functions, 2 types"}, false, false},
		{Issue{Kind: GodPackage, Source: "b", Target: "130 functions, 2 types"}, false, true},
		{Issue{Kind: PrimitiveObsession, Source: "a", Target: "Do: 4 of 5 parameters"}, false, false},
		{Issue{Kind: PrimitiveObsession, Source: "b", Target: "Do: 4 of 5 parameters"}, false, true},
		{Issue{Kind: AccidentalVolatility, Source: "a", Target: "Generic subdomain"}, false, false},
		{Issue{Kind: AccidentalVolatility, Source: "b", Target: "Generic subdomain"}, false, true},
	} {
		for unsure, want := range map[*Unsure]bool{{Couplings: map[Ends]bool{{"a", "b"}: true}}: test.byCoupling, {Packages: map[string]bool{"b": true}}: test.byTarget} {
			worse := Change{Issue: test.issue}
			all := Comparison{New: []Issue{test.issue}, Worsened: []Change{worse}, Resolved: []Issue{test.issue}}

			got := all.SetAside(*unsure, project, project, Limits{})

			if isAside := slices.Equal(got.NotCompared, []Issue{test.issue, test.issue, test.issue}); isAside != want || !isAside && len(got.NotCompared) != 0 {
				t.Errorf("%s of %s and %s with %+v: not compared are %+v, want all: %t", test.issue.Kind, test.issue.Source, test.issue.Target, *unsure, got.NotCompared, want)
			}
		}
	}
}

// The code of the revision shows that what it used of the package was only read, so nothing that is gone made the coupling a strong one,
// and the issue came, or rose, with the change. What is known of the coupling tells nothing of any other issue.
func TestAStrongCouplingIsNewOrWorseWhereTheRevisionOnlyReadWhatIsGone(t *testing.T) {
	project := tiedBy("a b")
	coupling := map[Ends]bool{{"a", "b"}: true}
	for name, test := range map[string]struct {
		kind   Kind
		unsure Unsure
		isNew  bool
	}{
		"a global complexity":                       {GlobalComplexity, Unsure{Couplings: coupling, OnlyRead: coupling}, true},
		"a cascading change risk":                   {CascadingChangeRisk, Unsure{Couplings: coupling, OnlyRead: coupling}, true},
		"a hidden coupling":                         {HiddenCoupling, Unsure{Couplings: coupling, OnlyRead: coupling}, false},
		"another coupling was only read":            {CascadingChangeRisk, Unsure{Couplings: coupling, OnlyRead: map[Ends]bool{{"b", "a"}: true}}, false},
		"nobody knows what one of the packages was": {CascadingChangeRisk, Unsure{Packages: map[string]bool{"b": true}, Couplings: coupling, OnlyRead: coupling}, false},
	} {
		issue := Issue{Kind: test.kind, Source: "a", Target: "b"}

		got := Comparison{New: []Issue{issue}, Worsened: []Change{{Issue: issue}}, Resolved: []Issue{issue}}.SetAside(test.unsure, project, project, Limits{})

		if (len(got.New) == 1) != test.isNew || len(got.Worsened) != len(got.New) || len(got.Resolved) != 0 || len(got.New)+len(got.Worsened)+len(got.NotCompared) != 3 {
			t.Errorf("%s: the comparison is %+v, want the new one as new and the worse one as worse: %t, and the others not compared", name, got, test.isNew)
		}
	}
}
