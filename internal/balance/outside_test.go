package balance

import (
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// required is what a small project asks for, whose packages are of modules that do not ask for the same logger.
func required(from coupling.Package, importPath string) (coupling.Requirement, bool) {
	switch {
	case strings.HasPrefix(importPath, appModule):
		return coupling.Requirement{}, true
	case strings.HasPrefix(importPath, "x.io/log") && from == appPackage("web"):
		return coupling.Requirement{Path: "x.io/log", Version: "v1.2.0", Replaced: true}, false
	case strings.HasPrefix(importPath, "x.io/log") && from == appPackage("api"):
		return coupling.Requirement{Path: "x.io/log", Version: "v1.1.0", Replaced: true}, false
	case strings.HasPrefix(importPath, "x.io/log"):
		return coupling.Requirement{Path: "x.io/log", Version: "v1.1.0"}, false
	case strings.HasPrefix(importPath, "x.io/sql"), importPath == "legacy":
		return coupling.Requirement{Path: importPath, Version: "v0.1.0"}, false
	default:
		return coupling.Requirement{}, false
	}
}

// use adds a reference of each of these kinds from a package of the project to an import path outside it.
func use(project *coupling.Project, directory, importPath string, kinds ...coupling.Kind) {
	project.AddPackage(appPackage(directory))
	for line, kind := range kinds {
		project.AddReference(appPackage(directory), coupling.Package{ImportPath: importPath}, coupling.Reference{Kind: kind, Line: line})
	}
}

func TestTheOutsideModulesAreListedByHowManyPackagesUseThem(t *testing.T) {
	project := coupling.NewProject(appModule)
	use(project, "api", "x.io/sql", coupling.Call, coupling.Call, coupling.Call, coupling.Call, coupling.Call)
	use(project, "web", "x.io/log", coupling.Call)
	use(project, "api", "x.io/log/text", coupling.FieldRead)
	use(project, "api", "x.io/log", coupling.Call, coupling.FieldRead)
	use(project, "store", "x.io/log", coupling.Call)
	use(project, "store", "y.io/far/away", coupling.TypeUse)
	project.AddReference(appPackage("web"), appPackage("store"), coupling.Reference{Kind: coupling.Call})

	got := OutsideOf(project, required)

	log := []coupling.Requirement{
		{Path: "x.io/log", Version: "v1.1.0"}, {Path: "x.io/log", Version: "v1.1.0", Replaced: true}, {Path: "x.io/log", Version: "v1.2.0", Replaced: true},
	}
	uses := func(directory string, strength coupling.Strength, references int) OutsideUse {
		return OutsideUse{User: appPackage(directory), Strength: strength, References: references}
	}
	want := Outside{Modules: []OutsideModule{
		{Path: "x.io/log", Required: log, Users: []coupling.Package{appPackage("api"), appPackage("store"), appPackage("web")},
			Uses:       []OutsideUse{uses("api", coupling.Model, 3), uses("store", coupling.Contract, 1), uses("web", coupling.Contract, 1)},
			References: 5, Strength: coupling.Contract},
		{Path: "x.io/sql", Required: []coupling.Requirement{{Path: "x.io/sql", Version: "v0.1.0"}}, Users: []coupling.Package{appPackage("api")},
			Uses: []OutsideUse{uses("api", coupling.Contract, 5)}, References: 5, Strength: coupling.Contract},
		{Path: "y.io/far/away", Users: []coupling.Package{appPackage("store")}, Uses: []OutsideUse{uses("store", coupling.Contract, 1)},
			References: 1, Strength: coupling.Contract},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the project uses outside it\n%+v, want\n%+v", got, want)
	}
	if got.References() != 11 {
		t.Errorf("the modules have %d references, want 11", got.References())
	}
}

func TestModulesThatAsManyPackagesUseComeByPathAfterTheOnesThatMoreUse(t *testing.T) {
	project := coupling.NewProject(appModule)
	for _, path := range []string{"g.io", "c.io", "a.io", "f.io", "b.io", "e.io", "d.io"} {
		use(project, "api", path, coupling.Call)
	}
	use(project, "api", "z.io", coupling.Call)
	use(project, "web", "z.io", coupling.Call)

	var got []string
	for _, module := range OutsideOf(project, required).Modules {
		got = append(got, module.Path)
	}

	if got, want := strings.Join(got, " "), "z.io a.io b.io c.io d.io e.io f.io g.io"; got != want {
		t.Errorf("the modules come as %s, want %s", got, want)
	}
}

func TestTheStrengthOfAModuleIsTheOneOfMostOfItsReferencesAndTheStrongerOnATie(t *testing.T) {
	const contract, model, functional, intrusive = coupling.Call, coupling.FieldRead, coupling.VariableWrite, coupling.Linkname
	for _, test := range []struct {
		kinds []coupling.Kind
		want  coupling.Strength
	}{
		{[]coupling.Kind{contract, contract, coupling.TypeUse, model, model, intrusive}, coupling.Contract},
		{[]coupling.Kind{contract, model}, coupling.Model},
		{[]coupling.Kind{functional, model, contract}, coupling.Functional},
		{[]coupling.Kind{contract, functional, intrusive, contract, functional, intrusive, model}, coupling.Intrusive},
		{[]coupling.Kind{model, model, functional}, coupling.Model},
	} {
		project := coupling.NewProject(appModule)
		use(project, "api", "x.io/sql", test.kinds...)

		if got := OutsideOf(project, required).Modules[0].Strength; got != test.want {
			t.Errorf("with references of the kinds %v, the strength is %s, want %s", test.kinds, got, test.want)
		}
	}
}

func TestTheStandardLibraryIsCountedApart(t *testing.T) {
	project := coupling.NewProject(appModule)
	use(project, "api", "fmt", coupling.Call, coupling.Call)
	use(project, "api", "net/http", coupling.TypeUse)
	use(project, "web", "net/http", coupling.TypeUse)
	use(project, "web", "unsafe", coupling.TypeUse)
	use(project, "web", "C", coupling.Call)
	use(project, "store", "legacy", coupling.Call) // a go.mod asks for it, so it is no part of the standard library
	project.AddPackage(appPackage("alone"))

	got := OutsideOf(project, required)

	if got.StandardPackages != 4 || got.StandardUsers != 2 || len(got.Modules) != 1 || got.Modules[0].Path != "legacy" {
		t.Errorf("the project uses outside it %+v, want 4 packages of the standard library in 2 of its own, and one module", got)
	}
}

func TestAPackageOfTheProjectThatWasNotReadIsNotOutsideIt(t *testing.T) {
	project := coupling.NewProject(appModule)
	use(project, "api", appModule+"/unread", coupling.Call)
	use(project, "web", appModule+"/unread", coupling.Call)
	use(project, "web", appModule+"/other", coupling.Call)

	if got, want := OutsideOf(project, required), (Outside{NotRead: 2}); !reflect.DeepEqual(got, want) {
		t.Errorf("the project uses outside it %+v, want %+v", got, want)
	}
}
