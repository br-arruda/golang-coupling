package coupling_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// An import that may be of two packages is read as of each, and the two readings are one project: with both couplings, which count as
// one, and with what was the same in both only once.
func TestTwoReadingsOfAProjectAreJoined(t *testing.T) {
	pkg := func(module, inside string) coupling.Package {
		return coupling.Package{ImportPath: module + inside, ModulePath: module}
	}
	use, one, other, more := pkg("ex.com/c", "/use"), pkg("ex.com/m(a)", "/x"), pkg("ex.com/m(b)", "/x"), pkg("ex.com/c", "/more")
	call := func(name string) coupling.Reference {
		return coupling.Reference{Kind: coupling.Call, File: "use/use.go", Line: 3, Name: name}
	}
	readWith := func(of coupling.Package, basic int, names ...string) *coupling.Project {
		project := coupling.NewProject("ex.com/c", "ex.com/m(a)", "ex.com/m(b)")
		for _, each := range []coupling.Package{use, one, other, more} {
			project.AddPackage(each)
			project.Describe(each, coupling.Traits{Signatures: []coupling.Signature{{Name: "F", Parameters: 3, Basic: basic}}, Unfound: coupling.Unfound{Names: names}})
		}
		project.AddReference(use, of, call("F"))
		project.AddReference(use, more, call("G"))
		project.AddReference(use, more, call("G"))
		project.AddLackingWrite(use, of, coupling.WrittenType{Package: of, Name: "T"})
		return project
	}

	project := readWith(one, 1, "A")
	project.Join(readWith(other, 3, "A", "B"))
	project.TakeForAny(coupling.Choice{By: "ex.com/c", Among: []string{"ex.com/m(b)", "ex.com/m(a)"}}, "ex.com/m/x")

	var got []string
	for _, each := range project.Couplings() {
		got = append(got, each.Target.ImportPath)
		if want := map[bool]int{true: 2, false: 1}[each.Target == more]; len(each.References) != want {
			t.Errorf("the coupling with %s has %d references, want %d", each.Target.ImportPath, len(each.References), want)
		}
		var want []coupling.WrittenType
		if each.Target != more {
			want = []coupling.WrittenType{{Package: each.Target, Name: "T"}}
		}
		if got := project.LackingOnTheWay(each); !reflect.DeepEqual(got, want) {
			t.Errorf("a write of %s goes through %+v that was not found, want %+v", each.Target.ImportPath, got, want)
		}
	}
	if want := []string{more.ImportPath, one.ImportPath, other.ImportPath}; !slices.Equal(got, want) {
		t.Errorf("the package is coupled with %q, want %q", got, want)
	}
	if got := project.DependencyCount(use); got != 2 {
		t.Errorf("the package has %d dependencies, want 2: the two of one import are one", got)
	}
	if got := project.Dependents(other); !reflect.DeepEqual(got, []coupling.Package{use}) {
		t.Errorf("the dependents of the other one are %v, want the package that may import it", got)
	}
	traits, _ := project.Traits(use)
	if traits.Signatures[0].Basic != 3 || !slices.Equal(traits.Unfound.Names, []string{"A", "B"}) {
		t.Errorf("the package has %+v, want what either reading tells against it", traits)
	}
}
