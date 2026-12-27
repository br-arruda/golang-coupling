package analysis

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// ErrNoPackage is why there is nothing to analyze: no Go file at or below the path makes a package of the project.
var ErrNoPackage = errors.New("no Go package was found")

// passedOver are the reasons for which a Go file is not read, in the words and the order of the error.
var passedOver = []struct {
	reason discovery.Reason
	words  string
}{
	{discovery.TestFile, "tests"},
	{discovery.NotBuilt, "not built for " + discovery.Platform()},
	{discovery.BehindTag, "behind a build tag"},
	{discovery.Excluded, "left out by the configuration"},
	{discovery.NotCheckedOut, string(discovery.NotCheckedOut)},
	{discovery.OutsideModules, "in no module"},
	{discovery.Unreadable, "with a package clause or a build constraint that cannot be read"},
}

// nothingIn is the error of a path, as the caller gave it, where the discovery found no package. It says what is there.
func nothingIn(path string, found *discovery.Discovery) error {
	var why string
	if count := len(found.LeftOut); count > 0 {
		var reasons []string
		for _, each := range passedOver {
			if files := leftOut(found, each.reason); len(files) > 0 {
				reasons = append(reasons, fmt.Sprintf("%s: %d", each.words, len(files)))
			}
		}
		why = fmt.Sprintf(": %s passed over (%s)", counted(count, "Go file was", "Go files were"), strings.Join(reasons, ", "))
	}
	if count := len(found.Mixed); count > 0 {
		why += "; the files of " + counted(count, "directory", "directories") + " declare more than one package"
	}
	if submodules := slices.Concat(submodulesIn(found, true), submodulesIn(found, false)); len(submodules) > 0 {
		why += "; " + counted(len(submodules), "submodule is", "submodules are") + " not checked out (" + discovery.FirstNames(submodules) + ")"
	}
	if unused := unusedIn(found); len(unused) > 0 {
		why += "; " + counted(len(unused), "module of another repository is", "modules of other repositories are") + " there (" + discovery.FirstNames(unused) +
			"), with which nothing says that a project is built: analyze it by its own path, or add a go.work that uses it"
	}
	if len(found.Closed) > 0 {
		why += "; " + discovery.CouldNotBeRead(found.Root, found.Closed)
	}
	return fmt.Errorf("%w in %s%s", ErrNoPackage, legible.Name(path), why)
}

func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}
