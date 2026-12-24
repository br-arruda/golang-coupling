package source

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ErrNoModule is why there are no packages to find: no go.mod at the path, below it or above it.
var ErrNoModule = errors.New("not in a Go module")

// Module is a directory with a go.mod, where a package of the project is.
type Module struct {
	// Path is the one that its go.mod declares.
	Path string
	// Dir is the absolute path of its directory.
	Dir string
}

// ModuleOf is the module of the project that holds an import path, false when none does: the one with the longest path
// that is the import path or its start up to a "/".
func (d *Discovery) ModuleOf(importPath string) (Module, bool) {
	var nearest Module
	for _, each := range d.Modules {
		if strings.HasPrefix(importPath+"/", each.Path+"/") && len(each.Path) > len(nearest.Path) {
			nearest = each
		}
	}
	return nearest, nearest.Path != ""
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
		if errors.Is(err, errNoPath) {
			continue
		}
		if err != nil {
			return nil, err
		}
		homes[each.home] = module
	}
	analyzed := directories[0]
	module, err := nearestModule(analyzed.path)
	if err == nil {
		homes[analyzed.home] = module
		return homes, nil
	}
	if isInNone(err) && len(homes) > 0 {
		return homes, nil // the modules below it are the project
	}
	return nil, err
}

// isInNone says whether an error is that no module holds the analyzed directory.
func isInNone(err error) bool { return errors.Is(err, ErrNoModule) || errors.Is(err, errNoPath) }

// maxNames is how many names an error writes.
const maxNames = 5

// withClosed adds to the error of a directory that is in no module what could not be read below it.
func withClosed(err error, root string, closed []string) error {
	if len(closed) == 0 || !isInNone(err) {
		return err
	}
	return fmt.Errorf("%w; %s, and a module may be there", err, CouldNotBeRead(root, closed))
}

// CouldNotBeRead says for an error how many directories and go.mod files, at least one, could not be read below a root, and
// names the first ones by their paths from it.
func CouldNotBeRead(root string, closed []string) string {
	what, more := "1 directory or go.mod", ""
	if len(closed) > 1 {
		what = fmt.Sprintf("%d directories or go.mod files", len(closed))
	}
	if left := len(closed) - maxNames; left > 0 {
		closed, more = closed[:maxNames], fmt.Sprintf(" and %d more", left)
	}
	names := make([]string, len(closed))
	for i, each := range closed {
		names[i] = filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(each, root), string(filepath.Separator)))
	}
	return fmt.Sprintf("%s could not be read (%s%s)", what, strings.Join(names, ", "), more)
}

// nearestModule is the module that holds a directory, by the nearest go.mod from it upward.
func nearestModule(directory string) (Module, error) {
	for at := directory; ; at = filepath.Dir(at) {
		if hasGoMod(at) {
			return readModule(at)
		}
		if at == filepath.Dir(at) {
			return Module{}, fmt.Errorf("%s is %w", directory, ErrNoModule)
		}
	}
}

func hasGoMod(directory string) bool {
	info, err := os.Stat(filepath.Join(directory, goModFile))
	return err == nil && !info.IsDir()
}

// hasClosedGoMod says whether a directory has a go.mod that cannot be read, so that nobody knows of which module it is.
func hasClosedGoMod(directory string) bool {
	if !hasGoMod(directory) {
		return false
	}
	_, err := readModule(directory)
	return err != nil && !errors.Is(err, errNoPath)
}

func readModule(directory string) (Module, error) {
	file := filepath.Join(directory, goModFile)
	content, err := os.ReadFile(file)
	if err != nil {
		return Module{}, unreadable(file, err)
	}
	path := declaredPath(string(content))
	if path == "" {
		return Module{}, fmt.Errorf("%s %w", file, errNoPath)
	}
	return Module{Path: path, Dir: directory}, nil
}

var (
	comment = regexp.MustCompile(`//.*`)
	// The path may be alone in a block: module ( path ).
	moduleDirective = regexp.MustCompile(`(?m)^[ \t]*module(?:[ \t]+|[ \t]*\(\s*)([^\s()]+)`)
)

// declaredPath is the path of the module directive of a go.mod, or empty when it has none that can be read.
func declaredPath(goMod string) string {
	directive := moduleDirective.FindStringSubmatch(comment.ReplaceAllString(goMod, ""))
	if directive == nil {
		return ""
	}
	path := directive[1]
	if !strings.HasPrefix(path, `"`) && !strings.HasPrefix(path, "`") {
		return path
	}
	path, err := strconv.Unquote(path)
	if err != nil {
		return ""
	}
	return path
}
