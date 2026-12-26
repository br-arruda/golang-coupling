package balance

import (
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func at(directory string) [2]string { return [2]string{"./" + directory, directory} }

// A move is only inferred from the files, so it says where an issue was only when neither the directory nor the import path does.
func TestAnIssueThatNeitherItsDirectoryNorItsPathFindsIsLookedForWhereTheFilesOfItsPackageWere(t *testing.T) {
	moved := func(was, now string) coupling.PackageMove {
		return coupling.PackageMove{Was: "./" + was, Now: "./" + now}
	}
	for name, test := range map[string]struct {
		then, now     [][2]string
		moves         []coupling.PackageMove
		new, resolved []string
	}{
		"moved":                             {[][2]string{at("a"), at("b")}, [][2]string{at("c"), at("b")}, []coupling.PackageMove{moved("a", "c")}, nil, nil},
		"moved, and another took its place": {[][2]string{at("a")}, [][2]string{at("a"), at("c")}, []coupling.PackageMove{moved("a", "c")}, []string{"./c"}, nil},
		"joined with one that had none":     {[][2]string{at("a")}, [][2]string{at("b")}, []coupling.PackageMove{moved("a", "b")}, nil, nil},
		"joined with one that had one":      {[][2]string{at("a"), at("b")}, [][2]string{at("b")}, []coupling.PackageMove{moved("a", "b")}, nil, []string{"./a"}},
		"split in two":                      {[][2]string{at("a")}, [][2]string{at("b"), at("c")}, []coupling.PackageMove{moved("a", "b"), moved("a", "c")}, []string{"./c"}, nil},
		"moved from where there was none":   {nil, [][2]string{at("c")}, []coupling.PackageMove{moved("a", "c")}, []string{"./c"}, nil},
	} {
		got := Compare(placed(test.then...), placed(test.now...), test.moves...)

		if !slices.Equal(directoriesOf(got.New), test.new) || !slices.Equal(directoriesOf(got.Resolved), test.resolved) || got.Unchanged != len(test.now)-len(test.new) {
			t.Errorf("%s: new are %v, resolved %v and %d no worse, want %v, %v and %d", name, directoriesOf(got.New), directoriesOf(got.Resolved),
				got.Unchanged, test.new, test.resolved, len(test.now)-len(test.new))
		}
		if !slices.Equal(got.Moves, test.moves) {
			t.Errorf("%s: the comparison tells the moves %v, want %v", name, got.Moves, test.moves)
		}
	}
}

func TestTheTwoPackagesOfAnIssueMayBothHaveMoved(t *testing.T) {
	issue := func(source, target string) Report {
		return Report{Issues: []Issue{{Kind: CascadingChangeRisk, Severity: High, Source: source, Target: target}},
			places: map[string]string{"a": "./a", "b": "./b", "c": "./c", "d": "./d"}}
	}
	from := func(was, now string) coupling.PackageMove { return coupling.PackageMove{Was: was, Now: now} }

	if got := Compare(issue("a", "b"), issue("c", "d"), from("./a", "./c"), from("./b", "./d")); got.Unchanged != 1 {
		t.Errorf("the comparison is %+v, want the issue as the one that it was", got)
	}
	if got := Compare(issue("a", "b"), issue("c", "d"), from("./a", "./c")); len(got.New) != 1 || len(got.Resolved) != 1 {
		t.Errorf("with only one of them moved the comparison is %+v, want one new issue and one resolved", got)
	}
}

// Of an issue that a move made less severe, as the volatility of a package may be another one in another directory, a person has to know: it
// did not go away, and nothing else tells it.
func TestAnIssueOfAPackageThatMovedIsToldWhenItIsLessSevere(t *testing.T) {
	less := func(report Report) Report {
		for i := range report.Issues {
			report.Issues[i].Severity = Low
		}
		return report
	}
	moves := []coupling.PackageMove{{Was: "./a", Now: "./c"}}
	for name, test := range map[string]struct {
		then, now Report
		moves     []coupling.PackageMove
		want      int
	}{
		"by its files":            {placed(at("a")), less(placed(at("c"))), moves, 1},
		"by its import path":      {placed(at("a")), less(placed([2]string{"./c", "a"})), nil, 1},
		"as severe":               {placed(at("a")), placed(at("c")), moves, 0},
		"in the directory it had": {placed(at("a")), less(placed(at("a"))), nil, 0},
	} {
		got := Compare(test.then, test.now, test.moves...)

		if len(got.LessSevere) != test.want || got.Unchanged != 1 {
			t.Errorf("%s: the comparison is %+v, want %d issues told as less severe", name, got, test.want)
		}
		if test.want == 1 && (got.LessSevere[0].Severity != Low || got.LessSevere[0].Was.Severity != High) {
			t.Errorf("%s: the issue is told as %+v, want it as Low and what it was as High", name, got.LessSevere[0])
		}
	}
}

func TestWhatAHubThatMovedWasIsLookedForWhereItsFilesWere(t *testing.T) {
	limits := Limits{Dependencies: 3, Dependents: 3}
	in := func(directory string, count int, more ...string) *coupling.Project {
		project := coupling.NewProject("")
		project.SetRoot("/src")
		hub := coupling.Package{ImportPath: directory}
		project.AddPackage(hub)
		project.Describe(hub, coupling.Traits{Directory: "/src/" + directory})
		for _, from := range append(users("a", count), more...) {
			user := coupling.Package{ImportPath: from}
			project.AddPackage(user)
			project.AddReference(user, hub, coupling.Reference{Kind: coupling.Call})
		}
		return project
	}
	before, now := in("old", 3), in("new", 9, "odd")

	got := Compare(NewReport(before, nil, History{}, true), NewReport(now, Structure(now, limits), History{}, true), coupling.PackageMove{Was: "./old", Now: "./new"}).
		SetAside(Unsure{Lacking: map[Ends]bool{{"odd", "old"}: true}}, before, now, limits)

	if len(got.NotCompared) != 1 {
		t.Errorf("the comparison is %+v, want the hub as not compared: it had three dependents, and may have had four", got)
	}
}
