// Package source finds the source code of the analyzed project: its modules, its packages and the files to read. It
// walks the directories itself and runs no program.
package source

import (
	"fmt"
	"os"
	"path/filepath"
)

// Project is what there is to read at and below the analyzed directory. Every list is in the order of the directories,
// each one before those below it, which is the same on every run and on every system.
type Project struct {
	Modules  []Module
	Packages []Package
	// LeftOut are the Go files that are not read, each with the reason.
	LeftOut []LeftOut
	// Mixed are the directories that are no package because their files declare more than one name.
	Mixed []Mixed
	// Partial says that the analyzed directory is inside its module, and that the rest of the module was not read.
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
	modules, err := modulesOf(directories)
	if err != nil {
		return nil, err
	}
	project := &Project{Modules: modules}
	if len(modules) == 0 {
		above, err := moduleAbove(root)
		if err != nil {
			return nil, err
		}
		project.Modules, project.Partial = []Module{above}, true
	}
	project.addPackages(directories, excludes)
	return project, nil
}

// addPackages puts in the project the packages of these directories.
func (p *Project) addPackages(directories []directory, excludes func(file string) bool) {
	homes := map[string]Module{}
	for _, each := range p.Modules {
		homes[each.Dir] = each
	}
	if p.Partial {
		homes[""] = p.Modules[0]
	}
	for _, each := range directories {
		if module, ok := homes[each.home]; ok {
			p.addPackage(each, module, excludes)
		} else {
			p.leaveOut(each, OutsideModules)
		}
	}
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
