// Package source reads the source code of the analyzed project: it finds its modules, its packages and their files by
// walking the directories, and the references between the packages by the types of Go. It runs no program.
package source

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Discovery is what there is to read at and below the analyzed directory. Every list is in the order of the directories,
// each one before those below it, which is the same on every run and on every system.
type Discovery struct {
	// Root is the absolute path of the analyzed directory.
	Root string
	// Enclosing is the module that holds the analyzed directory, also when none of its packages is in the list below. It is
	// empty when no module holds that directory.
	Enclosing Module
	// Modules are those that hold a package of the list below.
	Modules  []Module
	Packages []Package
	// LeftOut are the Go files that are not read, each with the reason.
	LeftOut []LeftOut
	// Submodules are the absolute paths of those that are not checked out, so that nothing is known of what is in them. The
	// search does not see them: the caller that knows of them adds them, before the packages are read.
	Submodules []string
	// GoneSubmodules are, of a revision, those that were not read and that the checkout of now has no more.
	GoneSubmodules []string
	// Closed are the absolute paths of the directories that could not be read, and of the go.mod files that could not. Nothing
	// is known of such a directory, or of the one of such a file, nor of those below them.
	Closed []string
	// Mixed are the directories that are no package because their files declare more than one name.
	Mixed []Mixed
	// Partial says that the go.mod of the first module is above the analyzed directory, and that the rest of that module
	// was not read.
	Partial bool
	// Inputs are the absolute paths of the files on which the reading of the project depends: the Go files to read, those of
	// Mixed and the test files too, and each go.mod and go.work at or below the analyzed directory. Its go.mod may be above it,
	// and is then the first. What is only left out is not there.
	Inputs []string
	// workspaces are the go.work files at and below the analyzed directory.
	workspaces []workspace
}

// Find walks the analyzed directory. The symbolic links in its path are kept as they are given, so every path of the
// answer starts with the absolute form of this one. The rule says, for the absolute path of a file, whether the caller
// leaves it out; nil leaves out none.
func Find(path string, excludes func(file string) bool) (*Discovery, error) {
	if excludes == nil {
		excludes = func(string) bool { return false }
	}
	root, err := directoryAt(path)
	if err != nil {
		return nil, err
	}
	directories, closed, err := walk(root)
	if err != nil {
		return nil, err
	}
	homes, err := homesOf(directories)
	if err != nil {
		return nil, withClosed(err, root, closed)
	}
	found := &Discovery{Root: root, Enclosing: homes[directories[0].home], Closed: closed, workspaces: workspacesOf(directories)}
	found.addModuleFiles(directories)
	found.addPackages(directories, homes, excludes)
	found.addModules(directories, homes)
	return found, nil
}

// addModuleFiles puts among the inputs those that say of which modules the project is.
func (d *Discovery) addModuleFiles(directories []directory) {
	if d.Enclosing.Dir != "" && d.Enclosing.Dir != d.Root {
		d.Inputs = append(d.Inputs, filepath.Join(d.Enclosing.Dir, goModFile))
	}
	for _, each := range directories {
		if each.home == each.path {
			d.Inputs = append(d.Inputs, filepath.Join(each.path, goModFile))
		}
	}
	for _, each := range d.workspaces {
		d.Inputs = append(d.Inputs, filepath.Join(each.directory, goWorkFile))
	}
}

// addPackages puts in the project the packages of these directories.
func (d *Discovery) addPackages(directories []directory, homes map[string]Module, excludes func(file string) bool) {
	for _, each := range directories {
		if module, ok := homes[each.home]; ok {
			d.addPackage(each, module, excludes)
		} else {
			d.leaveOut(each, OutsideModules)
		}
	}
}

// addModules puts in the project the modules that hold one of its packages.
func (d *Discovery) addModules(directories []directory, homes map[string]Module) {
	holds := map[Module]bool{}
	for _, each := range d.Packages {
		holds[each.Module] = true
	}
	for _, each := range directories {
		if module := homes[each.home]; holds[module] && !slices.Contains(d.Modules, module) {
			d.Modules = append(d.Modules, module)
		}
	}
	d.Partial = holds[homes[""]] // only a module whose go.mod is above the analyzed directory has no home in it
}

func (d *Discovery) leaveOut(from directory, reason Reason) {
	for _, name := range from.files {
		d.LeftOut = append(d.LeftOut, LeftOut{Path: filepath.Join(from.path, name), Reason: reason})
	}
}

// notCheckedOut is how many files are left out by the checkout.
func (d *Discovery) notCheckedOut() int {
	count := 0
	for _, each := range d.LeftOut {
		if each.Reason == NotCheckedOut {
			count++
		}
	}
	return count
}

// directoryAt is the absolute path of a directory, or an error when there is none.
func directoryAt(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		err = fmt.Errorf("%s is not a directory", path)
	}
	return path, err
}
