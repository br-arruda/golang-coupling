package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// explain says in plain words what is wrong with the path that a person gave, or gives back the error of the analysis when
// the path is a directory. It looks at the path again, because that error does not tell the path from another file.
func explain(path string, err error) error {
	info, wrong := os.Stat(path)
	switch {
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
