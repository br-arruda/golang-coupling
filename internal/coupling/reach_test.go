package coupling

import (
	"reflect"
	"slices"
	"testing"
)

// dependingOn makes a project where, of each pair of directories, the first refers to the second.
func dependingOn(pairs ...[2]string) *Project {
	project := NewProject(app)
	for _, each := range pairs {
		source, target := packageIn(app, each[0]), packageIn(app, each[1])
		project.AddPackage(source)
		project.AddPackage(target)
		project.AddReference(source, target, Reference{Kind: Call})
	}
	return project
}

func pathOf(directories ...string) []Package {
	var path []Package
	for _, each := range directories {
		path = append(path, packageIn(app, each))
	}
	return path
}

func TestAChangeReachesThePackagesThatDependOnThePackageThroughAnyNumberOfOthers(t *testing.T) {
	project := dependingOn(
		[2]string{"web", "order"}, [2]string{"admin", "order"}, [2]string{"order", "store"}, [2]string{"billing", "store"},
		[2]string{"web", "billing"}, [2]string{"web", "store"}, [2]string{"command", "web"}, [2]string{"store", "log"},
	)
	project.AddReference(packageIn(app, "order"), Package{ImportPath: "net/http"}, Reference{Kind: Call})

	for changed, want := range map[string][][]Package{
		"store": {
			pathOf("store", "billing"), pathOf("store", "order"), pathOf("store", "web"),
			pathOf("store", "order", "admin"), pathOf("store", "web", "command"),
		},
		"web":     {pathOf("web", "command")},
		"command": nil,
	} {
		if got := project.Reach(packageIn(app, changed), 0); !reflect.DeepEqual(got, Reach{Paths: want}) {
			t.Errorf("a change of %s reaches\n%v, want\n%v", changed, got, Reach{Paths: want})
		}
	}
}

func TestTheSearchStopsAtTheGivenNumberOfStepsAndSaysWhetherItLeftPackagesOut(t *testing.T) {
	project := dependingOn([2]string{"b", "a"}, [2]string{"c", "b"}, [2]string{"d", "c"})
	paths := [][]Package{pathOf("a", "b"), pathOf("a", "b", "c"), pathOf("a", "b", "c", "d")}

	for steps, want := range map[int]Reach{
		0: {Paths: paths},
		1: {Paths: paths[:1], Cut: true},
		2: {Paths: paths[:2], Cut: true},
		3: {Paths: paths},
		4: {Paths: paths},
	} {
		if got := project.Reach(packageIn(app, "a"), steps); !reflect.DeepEqual(got, want) {
			t.Errorf("within %d steps a change reaches\n%v, want\n%v", steps, got, want)
		}
	}
}

func TestASearchThatOnlyLeavesOutLongerPathsIsNotCut(t *testing.T) {
	project := dependingOn([2]string{"b", "a"}, [2]string{"c", "a"}, [2]string{"c", "b"})

	if got := project.Reach(packageIn(app, "a"), 1); got.Cut || len(got.Paths) != 2 {
		t.Errorf("a change reaches %v, want the two packages and a search that is not cut", got)
	}
}

// Go refuses such a project, and a person may analyze one that does not compile.
func TestACycleOfImportsDoesNotReachThePackageItself(t *testing.T) {
	project := dependingOn([2]string{"b", "a"}, [2]string{"a", "b"})

	if got, want := project.Reach(packageIn(app, "a"), 0), (Reach{Paths: [][]Package{pathOf("a", "b")}}); !reflect.DeepEqual(got, want) {
		t.Errorf("a change reaches %v, want %v", got, want)
	}
}

func TestThePackagesAtANumberOfStepsAreListedByName(t *testing.T) {
	project := dependingOn([2]string{"b", "a"}, [2]string{"c", "a"}, [2]string{"z", "b"}, [2]string{"y", "c"}, [2]string{"x", "y"})
	reach := project.Reach(packageIn(app, "a"), 0)

	for steps, want := range map[int][]Package{1: pathOf("b", "c"), 2: pathOf("y", "z"), 3: pathOf("x"), 4: nil} {
		if got := reach.At(steps); !slices.Equal(got, want) {
			t.Errorf("at %d steps are %v, want %v", steps, got, want)
		}
	}
}
