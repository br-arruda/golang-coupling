package balance

import (
	"reflect"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// between is an issue from one package of the tests to another, or to a count.
func between(kind Kind, severity Severity, source, target string) Issue {
	return Issue{Kind: kind, Severity: severity, Source: source, Target: target}
}

func TestThePackagesAreRankedByTheWeightOfTheirIssuesAndThenByHowFarAChangeOfThemReaches(t *testing.T) {
	path := func(directory string) string { return appPackage(directory).ImportPath }
	project := coupling.NewProject(appModule)
	for _, each := range [][2]string{{"web", "order"}, {"order", "store"}, {"command", "web"}, {"mail", "log"}} {
		refer(project, appPackage(each[0]), appPackage(each[1]))
	}
	complexity := between(GlobalComplexity, High, path("web"), path("store"))
	worst := between(CascadingChangeRisk, Critical, path("mail"), path("order"))
	large := between(GodPackage, Medium, path("store"), "130 functions, 12 types")
	hub := between(HighAfferentCoupling, Medium, "25 dependents", path("log"))
	hidden := between(HiddenCoupling, High, path("log"), path("command"))
	function := between(PrimitiveObsession, Low, path("store"), "Open: 4 of 4 parameters")
	issues := []Issue{worst, complexity, hidden, large, hub, function}

	want := []Hotspot{
		{Package: appPackage("order"), Weight: 8, Reach: 2, Issues: []Issue{worst}},
		{Package: appPackage("mail"), Weight: 8, Reach: 0, Issues: []Issue{worst}},
		{Package: appPackage("store"), Weight: 4 + 2, Reach: 3, Issues: []Issue{complexity, large, function}},
		{Package: appPackage("web"), Weight: 4, Reach: 1, Issues: []Issue{complexity}},
		{Package: appPackage("log"), Weight: 2, Reach: 1, Issues: []Issue{hidden, hub}},
	}
	if got := Hotspots(project, issues); !reflect.DeepEqual(got, want) {
		t.Errorf("the hotspots are\n%+v, want\n%+v", got, want)
	}
}

func TestTheHotspotsOfOneWeightAndReachComeByName(t *testing.T) {
	project := coupling.NewProject(appModule)
	var issues []Issue
	var want []coupling.Package
	for _, name := range []string{"c", "a", "d", "b"} {
		project.AddPackage(appPackage(name))
		issues = append(issues, between(GodPackage, Medium, appPackage(name).ImportPath, "130 functions, 12 types"))
	}
	for _, name := range []string{"a", "b", "c", "d"} {
		want = append(want, appPackage(name))
	}

	var got []coupling.Package
	for _, each := range Hotspots(project, issues) {
		got = append(got, each.Package)
	}

	if !slices.Equal(got, want) {
		t.Errorf("the hotspots are %v, want %v", got, want)
	}
}

func TestAPackageWithNoIssueThatCountsIsNoHotspot(t *testing.T) {
	project := usedBy(30)
	store, dependent := appPackage("store").ImportPath, appPackage("dependent1").ImportPath

	for _, issues := range [][]Issue{nil, {
		between(PrimitiveObsession, Low, store, "Open: 4 of 4 parameters"), between(HiddenCoupling, High, store, dependent),
		between(AccidentalVolatility, Medium, store, store),
	}} {
		if got := Hotspots(project, issues); len(got) != 0 {
			t.Errorf("with the issues %v the hotspots are %+v, want none", issues, got)
		}
	}
}

func TestAnIssueWhoseSourceIsItsTargetWeighsOnce(t *testing.T) {
	project := coupling.NewProject(appModule)
	project.AddPackage(appPackage("store"))
	issue := between(GodPackage, High, appPackage("store").ImportPath, appPackage("store").ImportPath)

	if got := Hotspots(project, []Issue{issue}); len(got) != 1 || got[0].Weight != 4 || len(got[0].Issues) != 1 {
		t.Errorf("the hotspots are %+v, want one with a weight of 4 and one issue", got)
	}
}
