package coupling

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"
)

// projectIn is a project analyzed in /src whose packages are in these directories, each of the module with this path.
func projectIn(modules map[string]string) *Project {
	project := NewProject(slices.Collect(maps.Values(modules))...)
	project.SetRoot(filepath.FromSlash("/src"))
	for directory, path := range modules {
		pkg := Package{ImportPath: path + "/" + directory, ModulePath: path}
		project.AddPackage(pkg)
		project.Describe(pkg, Traits{Directory: filepath.FromSlash("/src/" + directory)})
	}
	return project
}

func TestTheModulePathsThatChangedAreThoseOfThePackagesInTheSameDirectories(t *testing.T) {
	then := map[string]string{".": "z", "a": "z", "b": "z", "c": "y", "d": "x", "gone": "z", "e": "w"}
	now := map[string]string{".": "z/v2", "a": "z/v2", "b": "b", "c": "y/v2", "d": "x", "new": "n", "e": "b"}
	want := []ModuleChange{{Was: "w", Now: "b", Packages: 1}, {Was: "z", Now: "b", Packages: 1}, {Was: "y", Now: "y/v2", Packages: 1}, {Was: "z", Now: "z/v2", Packages: 2}}

	if got := projectIn(now).ModuleChanges(projectIn(then)); !slices.Equal(got, want) {
		t.Errorf("the module paths that changed are %+v, want %+v", got, want)
	}
	if got := projectIn(now).ModuleChanges(projectIn(now)); len(got) > 0 {
		t.Errorf("the module paths of one project changed: %+v", got)
	}
}

func TestThePackagesThatMovedAreThoseWithTheirImportPathsInOtherDirectories(t *testing.T) {
	then, now := NewProject("x", "y", "z"), NewProject("x", "y", "z", "w")
	for project, directories := range map[*Project]map[string]string{
		then: {"x": "a", "x/in": "a/in", "y": "b", "z": "c", "z/gone": "c/gone"},
		now:  {"x": ".", "x/in": "in", "y": "a", "z": "c", "z/new": "c/new", "w": "b"},
	} {
		project.SetRoot(filepath.FromSlash("/src"))
		for path, directory := range directories {
			pkg := Package{ImportPath: path, ModulePath: path[:1]}
			project.AddPackage(pkg)
			project.Describe(pkg, Traits{Directory: filepath.FromSlash("/src/" + directory)})
		}
	}
	want := []PackageMove{{Was: "./a", Now: "."}, {Was: "./b", Now: "./a"}, {Was: "./a/in", Now: "./in"}}

	if got := now.PackageMoves(then); !slices.Equal(got, want) {
		t.Errorf("the packages that moved are %+v, want %+v", got, want)
	}
	if got := now.PackageMoves(now); len(got) > 0 {
		t.Errorf("the packages of one project moved: %+v", got)
	}
}
