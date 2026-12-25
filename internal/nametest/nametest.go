// Package nametest tells a test which names the system that it runs on takes for a file or a directory.
package nametest

import (
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// Taken gives those of the names that this system takes, each a path with "/", and tells the others in the output of the test.
// A test that is left with none is skipped, as it would prove nothing.
func Taken(t testing.TB, names ...string) []string {
	t.Helper()
	return keep(t, names, takes, "does not take for a file")
}

// Whole does the same for a test that makes no file and puts a name in a path of the system, as the directory of a package is: it
// leaves out only the names that this system reads as more than one. What takes a name as a text needs neither, and is tried
// with every name on every system.
func Whole(t testing.TB, names ...string) []string {
	t.Helper()
	return keep(t, names, isWhole, "reads as more than one")
}

// Need skips the test when this system does not take one of the names for a file.
func Need(t testing.TB, names ...string) {
	t.Helper()
	if _, refused := split(runtime.GOOS, names, takes); len(refused) > 0 {
		t.Skip(told(refused, "does not take for a file"))
	}
}

func keep(t testing.TB, names []string, isKept func(system, name string) bool, why string) []string {
	t.Helper()
	kept, refused := split(runtime.GOOS, names, isKept)
	switch {
	case len(refused) == 0:
	case len(kept) == 0:
		t.Skip(told(refused, why))
	default:
		t.Log(told(refused, why))
	}
	return kept
}

// told has the names between quotes: they may have a byte that who reads the output of the tests does not take.
func told(refused []string, why string) string {
	return fmt.Sprintf("nothing is tried here with names that %s %s: %q", runtime.GOOS, why, refused)
}

// split tells the paths whose names are all kept from the others.
func split(system string, paths []string, isKept func(system, name string) bool) (kept, refused []string) {
	for _, path := range paths {
		if slices.ContainsFunc(strings.Split(path, "/"), func(name string) bool { return !isKept(system, name) }) {
			refused = append(refused, path)
		} else {
			kept = append(kept, path)
		}
	}
	return kept, refused
}

func isWhole(system, name string) bool { return system != "windows" || !strings.Contains(name, `\`) }

// ofADevice are the names that some versions of Windows keep for a device, with any ending.
var ofADevice = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\.|$)`)

// takes says whether the system makes a file with exactly this name. For a byte that is of no character Windows puts another
// character, and macOS refuses it. Any other system is taken for one as Linux, which takes every name.
func takes(system, name string) bool {
	switch system {
	case "windows":
		isRefused := func(letter rune) bool { return letter < ' ' || strings.ContainsRune(`<>:"|?*\`, letter) }
		return name == "" || name == "." || name == ".." ||
			utf8.ValidString(name) && !strings.ContainsFunc(name, isRefused) && !strings.HasSuffix(name, " ") && !strings.HasSuffix(name, ".") && !ofADevice.MatchString(name)
	case "darwin":
		return utf8.ValidString(name)
	default:
		return true
	}
}
