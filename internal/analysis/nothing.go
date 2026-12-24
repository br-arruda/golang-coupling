package analysis

import (
	"errors"
	"fmt"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// ErrNoPackage is why there is nothing to analyze: no Go file at or below the path makes a package of the project.
var ErrNoPackage = errors.New("no Go package was found")

// passedOver are the reasons for which a Go file is not read, in the words and the order of the error.
var passedOver = []struct {
	reason source.Reason
	words  string
}{
	{source.TestFile, "tests"},
	{source.NotBuilt, "not built for " + source.Platform()},
	{source.Excluded, "left out by the configuration"},
	{source.NotCheckedOut, string(source.NotCheckedOut)},
	{source.OutsideModules, "in no module"},
	{source.Unreadable, "with a package clause that cannot be read"},
}

// nothingIn is the error of a path, as the caller gave it, where the discovery found no package. It says what is there.
func nothingIn(path string, found *source.Discovery) error {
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
	if submodules := submodulesIn(found); len(submodules) > 0 {
		why += "; " + counted(len(submodules), "submodule is", "submodules are") + " not checked out (" + source.FirstNames(submodules) + ")"
	}
	if len(found.Closed) > 0 {
		why += "; " + source.CouldNotBeRead(found.Root, found.Closed)
	}
	return fmt.Errorf("%w in %s%s", ErrNoPackage, path, why)
}

func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}
