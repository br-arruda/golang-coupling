package balance

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// The package that became test support is the one of the same directory, the one of the same import path, or the one that has the files of
// one that is no more.
func TestThePackageThatBecameTestSupportIsFoundByItsDirectoryOrByItsPath(t *testing.T) {
	store, hub := coupling.Package{ImportPath: "ex/store", ModulePath: "ex"}, coupling.Package{ImportPath: "ex/hub", ModulePath: "ex"}
	of := func(product ...coupling.Package) *coupling.Project {
		made := coupling.NewProject("ex")
		made.SetRoot("/src")
		for _, each := range product {
			made.AddPackage(each)
			made.Describe(each, coupling.Traits{Directory: "/src/" + strings.TrimPrefix(each.ImportPath, "ex/")})
		}
		return made
	}
	kit, toKit := coupling.Package{ImportPath: "ex/kit"}, []coupling.PackageMove{{Was: "./store", Now: "./kit"}}
	issue := Issue{Kind: CascadingChangeRisk, Severity: High, Source: store.ImportPath, Target: hub.ImportPath}
	for name, test := range map[string]struct {
		now       *coupling.Project
		support   coupling.Package
		directory string
		moves     []coupling.PackageMove
		isLeft    bool
	}{
		"where it was":                      {of(hub), store, "/src/store", nil, true},
		"in a module that has another path": {of(hub), coupling.Package{ImportPath: "other/store"}, "/src/store", nil, true},
		"in another directory":              {of(hub), store, "/src/moved/store", nil, true},
		"that is another":                   {of(hub), kit, "/src/kit", nil, false},
		"where its files went":              {of(hub), kit, "/src/kit", toKit, true},
		"where some of its files went":      {of(hub, store), kit, "/src/kit", toKit, false},
	} {
		test.now.AddTestSupport(test.support, test.directory)

		got := Comparison{Resolved: []Issue{issue}, Moves: test.moves}.SetTestSupportAside(of(store, hub), test.now, Limits{})

		if (len(got.OfTestSupport) == 1) != test.isLeft || (len(got.Resolved) == 0) != test.isLeft {
			t.Errorf("%s: the comparison is %+v, want the issue as one of test support: %t", name, got, test.isLeft)
		}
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
