package source

import (
	"errors"
	"fmt"
	"io/fs"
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
		_, err := modfile.Parse(goModFile, []byte(text), anyVersion)
		return err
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

// NotParsed are the absolute paths of the go.mod and go.work files of the project that Go refuses, as they do not parse or cannot be read. Of
// such a go.mod only the path of its module is taken, when it says one and no other, and of such a go.work nothing. One that has no code to
// read below it is not told, nor is one that the rule of the caller leaves out, nor one of another repository with which nothing says that
// the project is built.
func (d *Discovery) NotParsed(excludes func(file string) bool) []string {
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
	for _, each := range d.behindClosed {
		isClosed := slices.Contains(d.Closed, filepath.Join(each.path, goModFile))
		if isClosed && (!each.isOfAnother || d.isUsedIn(each.path, excludes)) && hasCodeBelow(each.path, excludes) {
			add(each.path, goModFile)
		}
	}
	for _, each := range d.directories {
		if _, why, isThere := goWorkIn(each.path); isThere && why != "" && hasCodeBelow(each.path, excludes) {
			add(each.path, goWorkFile)
		}
	}
	slices.Sort(all)
	return all
}

// isUsedIn says whether something that was read names code in a directory.
func (d *Discovery) isUsedIn(directory string, excludes func(file string) bool) bool {
	return slices.ContainsFunc(d.usedPlaces(excludes), func(place string) bool { return isIn(directory, place) })
}

// hasCodeBelow says whether a file of the product would be read in a directory or below it, whatever the walk made of them: it does not go
// below a go.mod that cannot be read.
func hasCodeBelow(directory string, excludes func(file string) bool) bool {
	hasCode := false
	_ = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil //nolint:nilerr // what is there is not known, and is told as closed where it is looked for
		case entry.IsDir():
			if path != directory && IsNoPartOfAProject(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		at, name := filepath.Split(path)
		if filepath.Ext(name) == ".go" && !isDirectory(path) && isToRead(at, name, excludes) {
			hasCode = true
			return filepath.SkipAll
		}
		return nil
	})
	return hasCode
}

// hasFileToRead says whether a directory has a file of the product that would be read, if its module were known.
func hasFileToRead(from directory, excludes func(file string) bool) bool {
	return slices.ContainsFunc(from.files, func(name string) bool { return isToRead(from.path, name, excludes) })
}

// isToRead says whether a file is one of the product, also when it cannot be read.
func isToRead(directory, name string, excludes func(file string) bool) bool {
	_, reason := readFile(directory, name, excludes)
	return reason == "" || reason == Unreadable
}
