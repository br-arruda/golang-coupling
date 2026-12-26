package source_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// When this fails after an update of Go, write in standard.go the paths that the message has.
func TestThePackagesOfGoAreThoseThatGoLists(t *testing.T) {
	t.Parallel()
	var want []string
	for _, each := range listedByGo(t, "", "jsonv2", "{{.ImportPath}}:{{.Name}}", "std") {
		importPath, name, _ := strings.Cut(each, ":")
		elements := strings.Split(importPath, "/")
		if elements[0] == "vendor" || slices.Contains(elements, "internal") {
			continue
		}
		want = append(want, importPath)
		if last := path.Base(strings.TrimSuffix(importPath, "/v2")); name != last {
			t.Errorf("the package %s has the name %s, and the tool takes the last element of its path", importPath, name)
		}
	}

	for _, each := range want {
		if !source.IsStandard(each) {
			t.Errorf("%s is of Go, and the tool does not know it", each)
		}
	}
	for _, each := range []string{"internal/abi", "newer/of/go", "example.org/strings", ""} {
		if source.IsStandard(each) {
			t.Errorf("%q is taken for a package that a project imports from Go", each)
		}
	}
}
