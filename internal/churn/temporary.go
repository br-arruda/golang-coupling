package churn

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// temporary is the one directory of this process in the temporary one of the system. All that is written outside of the
// repository is in it: the copy of a revision, that of an index, and the index apart of a sparse checkout. It is there only
// while it has something.
var temporary struct {
	sync.Mutex
	directory string
}

// Temporary makes an empty directory, whose name starts with what it is for, and gives what removes it.
func Temporary(use string) (directory string, remove func() error, err error) {
	temporary.Lock()
	defer temporary.Unlock()
	if temporary.directory == "" {
		// Git runs in another directory, where a relative path would lead elsewhere.
		system, err := filepath.Abs(os.TempDir())
		if err != nil {
			return "", nil, err
		}
		if temporary.directory, err = os.MkdirTemp(system, "golang-coupling-"); err != nil {
			return "", nil, fmt.Errorf("nothing can be written in the temporary directory %s: %w", system, err)
		}
	}
	directory, err = os.MkdirTemp(temporary.directory, use+"-")
	if err != nil {
		leaveWhenEmpty()
		return "", nil, err
	}
	return directory, func() error {
		temporary.Lock()
		defer temporary.Unlock()
		err := os.RemoveAll(directory)
		leaveWhenEmpty()
		return err
	}, nil
}

// leaveWhenEmpty removes the directory of this process, but for one that still has something.
func leaveWhenEmpty() {
	if err := os.Remove(temporary.directory); err == nil || errors.Is(err, fs.ErrNotExist) {
		temporary.directory = ""
	}
}

// RemoveTemporary removes all that was left of what Temporary made.
func RemoveTemporary() error {
	temporary.Lock()
	defer temporary.Unlock()
	return removeAll()
}

// End is for a process that ends while it may be working. It ends each git that runs, and then removes what RemoveTemporary
// does, which on Windows waits for whatever has a file open. Whatever asks this package for a git or a temporary directory from
// then on, or is done with one, waits for ever, so nothing goes on without what it had.
func End() {
	temporary.Lock()
	endPrograms()
	_ = removeAll()
}

// removeAll tries for a second: each file that is written meanwhile makes a removal fail until the directory that it goes to
// is gone, and on Windows one that git has open does until git ends.
func removeAll() (err error) {
	if temporary.directory == "" {
		return nil
	}
	for range 100 {
		if err = os.RemoveAll(temporary.directory); err == nil {
			temporary.directory = ""
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}
