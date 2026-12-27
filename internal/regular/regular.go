// Package regular reads the files that a project names. A project may give any of its names to a pipe, a socket or a device, or to a link to
// one: to open a pipe waits for whoever writes in it, which may be for ever, and a device may have no end.
package regular

import (
	"errors"
	"io/fs"
	"os"
)

// ErrNoFile is why something with the name of a file was not opened.
var ErrNoFile = errors.New("is not a regular file")

// Check gives an error for what is there and is no regular file, nor a link to one. What is not there, or cannot be looked at, and a
// directory have none: to open them tells why they cannot be read, and waits for nothing.
func Check(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode().IsRegular() {
		return nil //nolint:nilerr // who opens it has the error
	}
	return &fs.PathError{Op: "open", Path: path, Err: ErrNoFile}
}

// Open is os.Open for a file that a project names.
func Open(path string) (*os.File, error) {
	if err := Check(path); err != nil {
		return nil, err
	}
	return os.Open(path)
}

// Read is os.ReadFile for a file that a project names.
func Read(path string) ([]byte, error) {
	if err := Check(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// CauseOf is an error without the name of the system call and the path on the machine, when it has them.
func CauseOf(err error) error {
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return failed.Err
	}
	return err
}
