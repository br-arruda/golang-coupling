package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// explain says in plain words what is wrong with the path that was asked for, or gives back the error of the analysis when
// the path is a directory. It looks at the path again, because that error does not tell the path from another file.
func explain(asked *request, err error) error {
	path := asked.path
	info, wrong := os.Stat(directoryOf(path))
	switch {
	case errors.Is(wrong, fs.ErrNotExist) && asked.takesNumberForPath():
		return fmt.Errorf("the path does not exist: %s; to ask for up to that number of commits, join it to the flag: --history=%s", path, path)
	case errors.Is(wrong, fs.ErrNotExist):
		return fmt.Errorf("the path does not exist: %s", path)
	case wrong != nil:
		return fmt.Errorf("the path cannot be read: %s: %w", path, cause(wrong))
	case !info.IsDir():
		return fmt.Errorf("the path is a file, not a directory: %s", path)
	default:
		return err
	}
}

// cause leaves out of an error the name of the system call and its path.
func cause(err error) error {
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return failed.Err
	}
	return err
}

// directoryOf leaves out the "..." that ends a path as the Go tools take it, for a directory with all that is below it,
// which is what an analysis reads. The separator before it stays, as the root of a system is nothing without it.
func directoryOf(typed string) string {
	directory, isPattern := strings.CutSuffix(typed, "...")
	switch {
	case isPattern && directory == "":
		return "."
	case isPattern && os.IsPathSeparator(directory[len(directory)-1]):
		return directory
	default:
		return typed
	}
}
