package discovery

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// errNotParsed is the error of a go.mod that does not parse and does not say once which path its module has.
var errNotParsed = errors.New("does not parse")

// whyNotGoMod says why Go refuses the text of a go.mod, empty when it does not. It is the parser of the go command, as a list of what is
// right that is another one would tell a sound file as broken.
func whyNotGoMod(text string) string {
	return whyRefused(text, func(text string) error {
		parsed, err := modfile.Parse(goModFile, []byte(text), anyVersion)
		if err != nil || parsed.Module == nil {
			return err
		}
		return module.CheckImportPath(parsed.Module.Mod.Path) // as the go command does with each module that it builds
	})
}

// whyNotGoWork does it for a go.work.
func whyNotGoWork(text string) string {
	return whyRefused(text, func(text string) error {
		_, err := modfile.ParseWork(goWorkFile, []byte(text), anyVersion)
		return err
	})
}

// anyVersion takes what is no version for one that fits the path: the go command looks for what a name of a branch is, and here nothing asks
// the network.
func anyVersion(path, version string) (string, error) {
	if canonical := module.CanonicalVersion(version); canonical != "" {
		return canonical, nil
	}
	_, major, _ := module.SplitPathVersion(path)
	if major == "" {
		return "v0.0.0", nil
	}
	return module.PathMajorPrefix(major) + ".0.0", nil
}

// whyRefused is the first thing that is wrong, with its line and without the name of the file. A directory that is written as on Windows is
// refused on the other systems alone, and here nothing depends on the system: with "/" in it, all take it.
func whyRefused(text string, parse func(text string) error) string {
	err := parse(text)
	if err != nil && strings.Contains(text, `\`) && parse(withSlashes(text)) == nil || err == nil {
		return ""
	}
	if all, ok := errors.AsType[modfile.ErrorList](err); ok {
		first := all[0]
		first.Filename = ""
		return fmt.Sprintf("line %d: %s", first.Pos.Line, legible.Words(first.Err.Error()))
	}
	return legible.Words(err.Error())
}

// NotParsed are the absolute paths of the go.mod and go.work files of the project that cannot be read or that Go refuses, those of its build
// apart from the ones that nothing uses: Go never reads a file below a module when nothing outside its directory leads there, as one that is
// a template. Of such a go.mod only the path of its module is taken, when it says one and no other, and of such a go.work nothing. A go.mod
// that was read and has no code to read below it is not told, nor is one that the rule of the caller leaves out, nor one of another
// repository with which nothing says that the project is built.
func (d *Discovery) NotParsed(excludes func(file string) bool) (used, unused []string) {
	if excludes == nil {
		excludes = func(string) bool { return false }
	}
	var all []string
	add := func(directory, name string) {
		if file := filepath.Join(directory, name); !excludes(file) && !slices.Contains(all, file) {
			all = append(all, file)
		}
	}
	for _, each := range d.Modules {
		if each.notParsed != "" {
			add(each.Dir, goModFile)
		}
	}
	for _, each := range d.directories {
		if _, isRead := d.modules[each.home]; isRead || each.home == "" || !hasFileToRead(each, excludes) {
			continue
		}
		if _, err := readModule(each.home); errors.Is(err, errNotParsed) && (!each.isOfAnother || d.isUsedIn(each.home, excludes)) {
			add(each.home, goModFile)
		}
	}
	for _, each := range d.behindClosed { // nothing below it was looked at, so nobody knows whether it has code to read
		if slices.Contains(d.Closed, filepath.Join(each.path, goModFile)) && (!each.isOfAnother || d.isUsedIn(each.path, excludes)) {
			add(each.path, goModFile)
		}
	}
	for _, each := range d.directories {
		if _, why, isThere := goWorkIn(each.path); isThere && why != "" {
			add(each.path, goWorkFile)
		}
	}
	slices.Sort(all)
	for _, each := range all {
		if d.isOfBuild(each, excludes) {
			used = append(used, each)
		} else {
			unused = append(unused, each)
		}
	}
	return used, unused
}

// isOfBuild says whether Go reads a go.mod or a go.work when it builds the project. It does when no module holds the directory of it, and a
// go.mod also when something that is not in that directory leads there; it looks for a go.work only from where it is run upward.
func (d *Discovery) isOfBuild(file string, excludes func(file string) bool) bool {
	of := filepath.Dir(file)
	if _, isBelow := d.ModuleAt(filepath.Dir(of)); !isBelow || of == d.Root {
		return true
	}
	if filepath.Base(file) == goWorkFile {
		return false
	}
	leadsThere := func(place string) bool { return isIn(of, place) }
	return slices.ContainsFunc(d.namedPlaces(), func(each namedPlace) bool { return leadsThere(each.directory) }) ||
		slices.ContainsFunc(d.placesImportedBy(excludes, func(from directory) bool { return !isIn(of, from.path) }), leadsThere)
}

// isUsedIn says whether something that was read names code in a directory.
func (d *Discovery) isUsedIn(directory string, excludes func(file string) bool) bool {
	return slices.ContainsFunc(d.usedPlaces(excludes), func(place string) bool { return isIn(directory, place) })
}

// hasFileToRead says whether a directory has a file of the product that would be read, if its module were known.
func hasFileToRead(from directory, excludes func(file string) bool) bool {
	return slices.ContainsFunc(from.files, func(name string) bool {
		_, reason := readFile(from.path, name, excludes)
		return reason == "" || reason == Unreadable && !strings.HasSuffix(name, testSuffix)
	})
}
