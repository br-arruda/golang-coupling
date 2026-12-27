package coupling

import (
	"slices"
	"testing"
)

func TestTheDeclarationsOfAPackageAreListedByNameAndTheListGivenStaysAsItWas(t *testing.T) {
	project, pkg := NewProject(app), packageIn(app, "store")
	item, first := Declaration{Name: "Item"}, Declaration{Name: "First"}
	given := []Declaration{item, first}
	project.Declare(pkg, []Declaration{{Name: "Old"}})

	project.Declare(pkg, given)

	if got, want := project.Declarations(pkg), []Declaration{first, item}; !slices.Equal(got, want) {
		t.Errorf("the declarations are %v, want %v", got, want)
	}
	if want := []Declaration{item, first}; !slices.Equal(given, want) {
		t.Errorf("the list given is now %v, want %v", given, want)
	}
}
