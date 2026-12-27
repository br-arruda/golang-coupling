package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// save puts in the file what is written, in place, so that a link stays a link and a file that the person protected stays
// as it was. The whole text is made before the file is opened. A failure before its first byte leaves the file as it was,
// and one after it, as of a disk that fills up, leaves only the part that was written: the error is what tells that.
func save(file string, write func(io.Writer) error) error {
	var text bytes.Buffer
	err := write(&text)
	if err == nil {
		err = overwrite(file, text.Bytes())
	}
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", legible.Name(file), cause(err))
	}
	return nil
}

func overwrite(file string, text []byte) error {
	_, before := os.Stat(file)
	// A new file gets the permissions that the person gives to every new file.
	opened, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE, 0o666)
	if err != nil {
		return err
	}
	written, err := opened.Write(text)
	if written > 0 {
		err = errors.Join(err, endAt(opened, written))
	}
	err = errors.Join(err, opened.Close())
	if written == 0 && errors.Is(before, fs.ErrNotExist) {
		remove(file)
	}
	return err
}

// endAt leaves out what the file had after what was written. A device and a pipe have no end to set.
func endAt(opened *os.File, written int) error {
	info, err := opened.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return err
	}
	return opened.Truncate(int64(written))
}

// remove takes away a file that was made and got nothing, and leaves the link to it. The error to tell is the first one.
func remove(file string) {
	if target, err := filepath.EvalSymlinks(file); err == nil {
		_ = os.Remove(target)
	}
}
