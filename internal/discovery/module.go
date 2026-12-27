package discovery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// ErrNoModule is why there are no packages to find: no go.mod at the path, below it or above it.
var ErrNoModule = errors.New("not in a Go module")

// Module is a directory with a go.mod, where a package of the project is.
type Module struct {
	// Path is the one that its go.mod declares, unless something else of the project shares it: it then has the directory in it too.
	Path string
	// Dir is the absolute path of its directory.
	Dir string
	// goMod is the text of its go.mod, empty for one that does not parse.
	goMod string
	// language is the version of the language that its go.mod asks for, kept as every package of the module is checked by it.
	language string
	// notParsed is why Go refuses its go.mod, empty when it does not.
	notParsed string
	// declared is the path of the go.mod when Path is another one, and empty when it is that.
	declared string
}

// ModuleOf is the module of the project that holds an import path, false when none does: the one with the longest path
// that is the import path or its start up to a "/".
func (d *Discovery) ModuleOf(importPath string) (Module, bool) {
	return moduleOf(d.Modules, importPath)
}

func moduleOf(modules []Module, importPath string) (Module, bool) {
	var nearest Module
	for _, each := range modules {
		if (isOfModule(each.Path, importPath) || isOfModule(each.Declared(), importPath)) && len(each.Declared()) > len(nearest.Declared()) {
			nearest = each
		}
	}
	return nearest, nearest.Path != ""
}

// ModuleAt is the module of the project with the nearest directory from a path upward, false when none is above it.
func (d *Discovery) ModuleAt(path string) (Module, bool) {
	var nearest Module
	for _, each := range d.Modules {
		if isIn(each.Dir, path) && len(each.Dir) > len(nearest.Dir) {
			nearest = each
		}
	}
	return nearest, nearest.Dir != ""
}

const goModFile = "go.mod"

// errNoPath is the error of a go.mod that declares no path, as an empty one that only keeps a directory out of the module
// above it.
var errNoPath = errors.New("declares no module path")

// homesOf are the modules that can hold a package of these directories, the first of which is the analyzed one: each under
// the home of the directories that are in it.
func homesOf(directories []directory) (map[string]Module, error) {
	homes := map[string]Module{}
	for _, each := range directories {
		if each.home != each.path {
			continue
		}
		module, err := readModule(each.path)
		if errors.Is(err, errNoPath) || errors.Is(err, errNotParsed) {
			continue
		}
		if err != nil {
			return nil, err
		}
		homes[each.home] = module
	}
	analyzed := directories[0]
	module, err := NearestModule(analyzed.path)
	if err == nil {
		homes[analyzed.home] = module
		return homes, nil
	}
	if isInNone(err) && len(homes) > 0 {
		return homes, nil // the modules below it are the project
	}
	return nil, err
}

// isInNone says whether an error is that no module that is known holds the analyzed directory.
func isInNone(err error) bool {
	return errors.Is(err, ErrNoModule) || errors.Is(err, errNoPath) || errors.Is(err, errNotParsed)
}

// maxNames is how many names an error or a note writes.
const maxNames = 5

// FirstNames lists names in the order that they have, and of more than a few only the first ones and how many more there are.
func FirstNames(names []string) string {
	names = slices.Clone(names)
	for at := range names {
		names[at] = legible.Name(names[at])
	}
	if more := len(names) - maxNames; more > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:maxNames], ", "), more)
	}
	return strings.Join(names, ", ")
}

// DirectoryError is what is wrong with a directory itself, and not with a file in it. Who knows the directory by another name
// may put that one in its place.
type DirectoryError struct {
	Directory string
	// Why goes on from the name of the directory, as "is not in a Go module".
	Why error
}

func (e *DirectoryError) Error() string { return legible.Name(e.Directory) + " " + e.Why.Error() }
func (e *DirectoryError) Unwrap() error { return e.Why }

// withClosed adds to the error of a directory that is in no module what could not be read below it.
func withClosed(err error, root string, closed []string) error {
	if len(closed) == 0 || !isInNone(err) {
		return err
	}
	of, isOfDirectory := errors.AsType[*DirectoryError](err)
	if isOfDirectory {
		err = of.Why
	}
	err = fmt.Errorf("%w; %s, and a module may be there", err, CouldNotBeRead(root, closed))
	if isOfDirectory {
		return &DirectoryError{of.Directory, err}
	}
	return err
}

// CouldNotBeRead says for an error how many directories and go.mod files, at least one, could not be read below a root, and
// names the first ones by their paths from it.
func CouldNotBeRead(root string, closed []string) string {
	what := "1 directory or go.mod"
	if len(closed) > 1 {
		what = fmt.Sprintf("%d directories or go.mod files", len(closed))
	}
	names := make([]string, len(closed))
	for i, each := range closed {
		names[i] = filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(each, root), string(filepath.Separator)))
	}
	return fmt.Sprintf("%s could not be read (%s)", what, FirstNames(names))
}

// NearestModule is the module that holds a directory, by the nearest go.mod from it upward. The directory may not exist.
func NearestModule(directory string) (Module, error) {
	for at := directory; ; at = filepath.Dir(at) {
		if hasGoMod(at) {
			return readModule(at)
		}
		if at == filepath.Dir(at) {
			return Module{}, &DirectoryError{directory, fmt.Errorf("is %w", ErrNoModule)}
		}
	}
}

func hasGoMod(directory string) bool { return isFile(filepath.Join(directory, goModFile)) }

// isFile says whether something that is no directory has this path, or a link there leads to it, as the go command asks of a go.mod.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// hasClosedGoMod says whether a directory has a go.mod that cannot be read, so that nobody knows of which module it is.
func hasClosedGoMod(directory string) bool {
	if !hasGoMod(directory) {
		return false
	}
	_, err := readModule(directory)
	return err != nil && !errors.Is(err, errNoPath) && !errors.Is(err, errNotParsed)
}

func readModule(directory string) (Module, error) {
	file := filepath.Join(directory, goModFile)
	content, err := regular.Read(file)
	if err != nil {
		return Module{}, unreadable(file, err)
	}
	path, why := declaredPath(string(content)), whyNotGoMod(string(content))
	switch {
	case path == "" && why != "":
		return Module{}, fmt.Errorf("%s %w: %s", legible.Name(file), errNotParsed, why)
	case path == "":
		return Module{}, fmt.Errorf("%s %w", legible.Name(file), errNoPath)
	case why != "":
		return Module{Path: path, Dir: directory, notParsed: why}, nil
	default:
		return Module{Path: path, Dir: directory, goMod: string(content), language: languageIn(string(content))}, nil
	}
}

// ModulePathIn is the path that the text of a go.mod declares, empty when it has none that can be read.
func ModulePathIn(goMod string) string { return declaredPath(goMod) }

// declaredPath is the path of the module directive of a go.mod, or empty when it has none that can be read, or more than one, as with the marks
// of a merge in it.
func declaredPath(goMod string) string {
	all := directives(goMod, "module")
	if len(all) != 1 || len(all[0]) == 0 || strings.ContainsAny(all[0][0], "\"`") { // a quote that is left was never closed
		return ""
	}
	return all[0][0]
}
