package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// shared is a directory for what takes long to make and is the same for many tests, which only read it. The names are those
// of what was made there. Each is made once, also when two tests that run side by side want it.
var shared struct {
	directory string
	sync.Mutex
	made map[string]*sharedThing
}

// sharedThing is what is made once, in a directory of its own, and its path, empty until then.
type sharedThing struct {
	sync.Mutex
	directory, path string
}

// madeOnce gives the path of the thing of this name, which the function makes in a new directory the first time.
func madeOnce(name string, make func(directory string) (path string)) string {
	shared.Lock()
	thing, isKnown := shared.made[name]
	if !isKnown {
		thing = &sharedThing{directory: filepath.Join(shared.directory, fmt.Sprintf("thing%d", len(shared.made)))}
		shared.made[name] = thing
	}
	shared.Unlock()
	thing.Lock()
	defer thing.Unlock()
	if thing.path == "" {
		thing.path = make(thing.directory) // it may want another one
	}
	return thing.path
}

// staysAsGit is the first argument of these tests where they are started again as the git that a test holds.
const staysAsGit = "stays-as-git"

// stayAsGit writes its process in this file, which is there only when it is whole, and stays for a minute in place of an answer.
func stayAsGit(file string, passesOver bool) error {
	if passesOver {
		signal.Ignore(syscall.SIGTERM)
	}
	err := errors.Join(os.WriteFile(file+".new", []byte(strconv.Itoa(os.Getpid())), 0o600), os.Rename(file+".new", file))
	if err == nil {
		time.Sleep(time.Minute)
	}
	return err
}

// TestMain runs the tests as main runs the command, which many of them call in this process.
func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == staysAsGit {
		if err := stayAsGit(os.Args[2], os.Args[3] == "true"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	flag.Parse() // it tells a wrong flag on the standard error, so it goes before what quietGo does
	quietGo()
	directory, err := os.MkdirTemp("", "tests-of-golang-coupling-")
	if err != nil {
		_, _ = fmt.Fprintln(standardError, err)
		os.Exit(1)
	}
	shared.directory, shared.made = directory, map[string]*sharedThing{}
	status := m.Run()
	// Two commands that ended side by side may have left to each other what could not be removed at once.
	if err := errors.Join(removeTemporary(), os.RemoveAll(directory)); err != nil {
		_, _ = fmt.Fprintln(standardError, err)
	}
	os.Exit(status)
}

// built is the path of the command, built once with these options.
func built(t *testing.T, options ...string) string {
	t.Helper()
	return madeOnce("built "+strings.Join(options, " "), func(directory string) string {
		binary := filepath.Join(directory, "golang-coupling")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		arguments := append(append([]string{"build"}, options...), "-o", binary, ".")
		command := exec.Command("go", arguments...)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("building the command: %v\n%s", err, output)
		}
		return binary
	})
}

// copyOfOne gives a new copy of the repository of this name, which the function makes the first time. A copy of the files costs
// less than the many commands of git that made them, and on Windows, where a program starts slowly, far less.
func copyOfOne(t *testing.T, name string, make func() string) string {
	t.Helper()
	kept := madeOnce(name, func(directory string) string {
		copyTree(t, make(), directory)
		return directory
	})
	copied := filepath.Join(t.TempDir(), "copy")
	copyTree(t, kept, copied)
	git(t, copied, "status", "--porcelain") // it writes in the index that the files are other ones with the same content
	return copied
}

// copyTree copies the files with their dates and permissions.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		inside, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, inside)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, content, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(target, info.ModTime(), info.ModTime())
	})
	if err != nil {
		t.Fatal(err)
	}
}
