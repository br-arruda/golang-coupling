package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// explain says in plain words what is wrong with the path that was asked for, or gives back the error of the analysis when
// the path is a directory. It looks at the path again, because that error does not tell the path from another file.
func explain(asked *request, err error) error {
	return cmp.Or(wrongPath(asked), err)
}

// wrongPath says in plain words why the path that was asked for is no directory that can be analyzed, and nothing of one
// that is.
func wrongPath(asked *request) error {
	path := asked.path
	info, wrong := os.Stat(directoryOf(path))
	switch {
	case errors.Is(wrong, fs.ErrNotExist):
		return fmt.Errorf("the path does not exist: %s%s", legible.Name(path), asked.howToJoinNumber())
	case wrong != nil:
		return fmt.Errorf("the path cannot be read: %s: %w", legible.Name(path), cause(wrong))
	case !info.IsDir():
		return fmt.Errorf("the path is a file, not a directory: %s", legible.Name(path))
	default:
		return nil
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
