package balance

import (
	"fmt"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestAnIssueThatWentAwayFromAPackageOfTheProductIsResolvedBesideTestSupportOfTheSamePath(t *testing.T) {
	store, hub := coupling.Package{ImportPath: "ex/store"}, coupling.Package{ImportPath: "ex/hub"}
	project := func(support string) *coupling.Project {
		made := coupling.NewProject("ex")
		made.SetRoot("/src")
		if support != "" {
			made.AddTestSupport(store, support)
		}
		for _, each := range []coupling.Package{store, hub} {
			made.AddPackage(each)
		}
		made.Describe(store, coupling.Traits{Directory: "/src/store"})
		return made
	}
	issue := Issue{Kind: CascadingChangeRisk, Severity: High, Source: store.ImportPath, Target: hub.ImportPath}

	got := Comparison{Resolved: []Issue{issue}}.SetTestSupportAside(project(""), project("/src/examples/store"), Limits{})

	if len(got.OfTestSupport) != 0 || len(got.Resolved) != 1 {
		t.Errorf("the comparison is %+v, want the issue as resolved: its package is of the product still", got)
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
