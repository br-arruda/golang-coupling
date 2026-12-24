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
	if paths := closed(found); len(paths) > 0 {
		why += fmt.Sprintf("; %s could not be read (%s)", counted(len(paths), "directory or go.mod", "directories or go.mod files"), firstOf(paths))
	}
	return fmt.Errorf("%w in %s%s", ErrNoPackage, path, why)
}

// maxNames is how many names the error writes.
const maxNames = 5

func firstOf(names []string) string {
	if more := len(names) - maxNames; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:maxNames], ", "), more)
	}
	return strings.Join(names, ", ")
}

func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}
