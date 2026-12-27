package regular_test

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

func TestWhatIsNoRegularFileIsNotOpened(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no pipe, socket nor device among the files of a directory")
	}
	at := t.TempDir()
	pipe, socket := filepath.Join(at, "pipe.go"), filepath.Join(at, "s.go")
	if output, err := exec.Command("mkfifo", pipe).CombinedOutput(); err != nil {
		t.Fatalf("this test needs mkfifo: %v: %s", err, output)
	}
	t.Chdir(at) // the path of a socket is a short one
	listener, err := net.Listen("unix", "s.go")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	all := []string{pipe, socket, os.DevNull}
	for i, each := range all {
		link := filepath.Join(at, "link"+string(rune('a'+i))+".go")
		if err := os.Symlink(each, link); err != nil {
			t.Fatal(err)
		}
		all = append(all, link)
	}
	for _, each := range all {
		answered := make(chan error, 2)
		go func() {
			_, err := regular.Read(each)
			answered <- err
			_, err = regular.Open(each)
			answered <- err
		}()
		for range 2 {
			select {
			case err := <-answered:
				if !errors.Is(err, regular.ErrNoFile) {
					t.Errorf("%s is opened, with the error %v", each, err)
				}
			case <-time.After(time.Minute): // the wait ends with the process
				t.Fatalf("%s is waited for", each)
			}
		}
	}
}

func TestAFileALinkToItAndWhatCannotBeReadAreAsForTheSystem(t *testing.T) {
	at := t.TempDir()
	file, link := filepath.Join(at, "a.go"), filepath.Join(at, "link.go")
	if err := os.WriteFile(file, []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := []string{file}
	if err := os.Symlink("a.go", link); err == nil { // not every Windows lets a test make one
		files = append(files, link)
	}
	for _, each := range files {
		opened, err := regular.Open(each)
		if err != nil {
			t.Fatal(err)
		}
		if err := opened.Close(); err != nil {
			t.Error(err)
		}
		if text, err := regular.Read(each); string(text) != "package a\n" || err != nil {
			t.Errorf("%s has %q (error %v)", each, text, err)
		}
	}
	if _, err := regular.Read(filepath.Join(at, "none.go")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the error of what is not there is %v", err)
	}
	if _, err := regular.Read(at); err == nil || errors.Is(err, regular.ErrNoFile) {
		t.Errorf("the error of a directory is %v, want that of the system", err)
	}
}

func TestTheCauseOfAnErrorOfAFileIsWithoutTheCallAndThePath(t *testing.T) {
	_, notThere := regular.Read(filepath.Join(t.TempDir(), "none.go"))
	another := errors.New("another")
	for _, test := range []struct{ err, want error }{
		{notThere, syscall.ENOENT}, {fmt.Errorf("around: %w", notThere), syscall.ENOENT}, {regular.Check(os.DevNull), regular.ErrNoFile}, {another, another}, {nil, nil},
	} {
		if got := regular.CauseOf(test.err); got != test.want { //nolint:errorlint // it is this one, with nothing around it
			t.Errorf("the cause of %v is %v, want %v", test.err, got, test.want)
		}
	}
}
