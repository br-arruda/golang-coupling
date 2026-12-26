// Package source reads the source code of the analyzed project: it finds its modules, its packages and their files by
// walking the directories, and the references between the packages by the types of Go. It runs no program.
package source

import (
	"errors"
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
	// TestSupport are the packages that Read takes from the list above, as they are read as test files are.
	TestSupport []Package
	// MayBeTestSupport are the packages of the list above that are test support by all that was read, and that nobody knows to be,
	// as code of the project that was not read may import them. They count as any other.
	MayBeTestSupport []Package
	// SharingPath are the packages of the list above that would be test support, if no other package of the project had their import
	// path. They count as any other.
	SharingPath []Package
	// LeftOut are the Go files that are not read, each with the reason.
	LeftOut []LeftOut
	// Unused are the modules of other repositories with which the project is not built, so that nothing of them is above.
	Unused []UnusedModule
	// Submodules are those that were not read. The search does not see them: the caller that knows of them tells them.
	Submodules []Submodule
	// IndexNotRead says that what a sparse checkout leaves out is not known, as whoever tells it could not read an index of git.
	IndexNotRead bool
	// Refused are the repositories below the analyzed directory that git refuses to read, with code that was read as that of the
	// project. The caller tells them too.
	Refused []RefusedRepository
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
	// and is then the first, as may be a go.work, when it was looked at. What is only left out is not there.
	Inputs []string
	// NotCompared says that the reading is compared with no other one, so that it does not tell what only a comparison asks: in Reading,
	// Lost, MayUse, Formulas, Lengths, Numbers and the values with words of 32 bits.
	NotCompared bool
	// FollowsInside says that the reading has Inside, which only the review of a change asks for.
	FollowsInside bool
	// TellsUndeclared says that the reading has Undeclared, which only the decisions that a review answers ask for.
	TellsUndeclared bool
	// StandsFor is the absolute path of the directory that the analyzed one is a copy of, or empty or its own when it is no copy.
	StandsFor string
	// Now is what was found at another moment, by which the texts of Reading name the packages, as AsNow tells; nil for none.
	Now *Discovery
	// lacksPackages says that an import names code of the project that is not there.
	lacksPackages bool
	// behindClosed are the directories whose go.mod is one of Closed.
	behindClosed []directory
	// workspaces are the go.work files at and below the analyzed directory.
	workspaces []workspace
	// above are the nearest go.work above the analyzed directory, if any, when there was code of another repository to decide on.
	above []workspace
	// directories are those of the project, and modules all of its modules by their home, also those with no package.
	directories []directory
	modules     map[string]Module
	// modulesInOrder is what everyModule gives, nil until it is asked for.
	modulesInOrder []Module
	// sharing has the directories of the modules that share their path, or that of a package, with another one.
	sharing map[string]bool
	// holders are the modules with a package of each import path that files write, when some share one.
	holders map[string][]Module
	// replacedBy is what replaced gives, nil until it is asked for.
	replacedBy map[string]map[moduleFile]string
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
	directories, closed, behindClosed, err := walk(root)
	if err != nil {
		return nil, err
	}
	homes, err := homesOf(directories)
	if err != nil {
		return nil, withClosed(err, root, closed)
	}
	found := &Discovery{Root: root, Enclosing: homes[directories[0].home], Closed: closed, behindClosed: behindClosed}
	found.takeTheProject(directories, homes, excludes)
	found.addAll(excludes)
	return found, nil
}

// addAll puts in the project what its directories have.
func (d *Discovery) addAll(excludes func(file string) bool) {
	d.workspaces = workspacesOf(d.directories)
	d.addModuleFiles(d.directories)
	d.addPackages(d.directories, d.modules, excludes)
	d.addModules(d.directories, d.modules)
	d.tellApart()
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
	for _, each := range d.above {
		d.Inputs = append(d.Inputs, filepath.Join(each.directory, goWorkFile))
	}
	for _, each := range directories {
		if _, _, isThere := goWorkIn(each.path); isThere {
			d.Inputs = append(d.Inputs, filepath.Join(each.path, goWorkFile))
		}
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
		err = &DirectoryError{path, errors.New("is not a directory")}
	}
	return path, err
}
