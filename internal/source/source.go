// Package source finds the source code of the analyzed project: its modules, its packages and the files to read. It
// walks the directories itself and runs no program.
package source

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Project is what there is to read at and below the analyzed directory. Every list is in the order of the directories,
// each one before those below it, which is the same on every run and on every system.
type Project struct {
	// Modules are those that hold a package of the list below.
	Modules  []Module
	Packages []Package
	// LeftOut are the Go files that are not read, each with the reason.
	LeftOut []LeftOut
	// Mixed are the directories that are no package because their files declare more than one name.
	Mixed []Mixed
	// Partial says that the go.mod of the first module is above the analyzed directory, and that the rest of that module
	// was not read.
	Partial bool
}

// Find walks the analyzed directory. The symbolic links in its path are kept as they are given, so every path of the
// answer starts with the absolute form of this one. The rule says, for the absolute path of a file, whether the caller
// leaves it out; nil leaves out none.
func Find(path string, excludes func(file string) bool) (*Project, error) {
	if excludes == nil {
		excludes = func(string) bool { return false }
	}
	root, err := directoryAt(path)
	if err != nil {
		return nil, err
	}
	directories, err := walk(root, "")
	if err != nil {
		return nil, err
	}
	homes, err := homesOf(directories)
	if err != nil {
		return nil, err
	}
	project := &Project{}
	project.addPackages(directories, homes, excludes)
	project.addModules(directories, homes)
	return project, nil
}

// addPackages puts in the project the packages of these directories.
func (p *Project) addPackages(directories []directory, homes map[string]Module, excludes func(file string) bool) {
	for _, each := range directories {
		if module, ok := homes[each.home]; ok {
			p.addPackage(each, module, excludes)
		} else {
			p.leaveOut(each, OutsideModules)
		}
	}
}

// addModules puts in the project the modules that hold one of its packages.
func (p *Project) addModules(directories []directory, homes map[string]Module) {
	holds := map[Module]bool{}
	for _, each := range p.Packages {
		holds[each.Module] = true
	}
	for _, each := range directories {
		if module := homes[each.home]; holds[module] && !slices.Contains(p.Modules, module) {
			p.Modules = append(p.Modules, module)
		}
	}
	p.Partial = holds[homes[""]] // only a module whose go.mod is above the analyzed directory has no home in it
}

func (p *Project) leaveOut(d directory, reason Reason) {
	for _, name := range d.files {
		p.LeftOut = append(p.LeftOut, LeftOut{Path: filepath.Join(d.path, name), Reason: reason})
	}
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
