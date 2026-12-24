// Package source finds the source code of the analyzed project: its modules, its packages and the files to read. It
// walks the directories itself and runs no program.
package source

import (
	"fmt"
	"os"
	"path/filepath"
)

// Project is what there is to read at and below the analyzed directory. Everything in it is in the order of the
// directories, each one before those below it, which is the same on every run and on every system.
type Project struct {
	Modules []Module
}

// Find walks the analyzed directory, whose symbolic links in the path are kept as they are given, so every path of the
// answer starts with the absolute form of this one.
func Find(path string, excludes func(file string) bool) (*Project, error) {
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
	if len(modules) == 0 {
		return nil, fmt.Errorf("%s is %w", root, ErrNoModule)
	}
	return &Project{Modules: modules}, nil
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
