package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// save puts in the file what is written, whole: when it fails, the file stays as it was.
func save(file string, write func(io.Writer) error) error {
	target := file
	if resolved, err := filepath.EvalSymlinks(file); err == nil {
		target = resolved // so that a link stays a link
	}
	var err error
	if info, missing := os.Stat(target); missing == nil && !info.Mode().IsRegular() {
		err = fill(target, os.O_WRONLY, write) // a device or a pipe, which no other file can stand for
	} else {
		err = replace(target, info, write)
	}
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", file, cause(err))
	}
	return nil
}

// replace writes another file beside this one and then gives it the name. The information is nil when there is no file yet.
func replace(target string, before fs.FileInfo, write func(io.Writer) error) error {
	partial := fmt.Sprintf("%s.%d.partial", target, os.Getpid())
	err := fill(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, write)
	if err == nil && before != nil {
		err = os.Chmod(partial, before.Mode().Perm())
	}
	if err == nil {
		err = os.Rename(partial, target)
	}
	if err != nil {
		_ = os.Remove(partial) // the first error is the one to tell
	}
	return err
}

func fill(file string, flags int, write func(io.Writer) error) error {
	// A new file gets the permissions that the person gives to every new file.
	opened, err := os.OpenFile(file, flags, 0o666)
	if err != nil {
		return err
	}
	return errors.Join(write(opened), opened.Close())
}
