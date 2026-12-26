package gittest

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Tree is all that a directory has below it, by the paths from it: what took many programs to make is made once, and written for each
// test that wants one of its own. A program takes long to start on Windows, and to write a few files costs less.
type Tree map[string]entry

type entry struct {
	mode    fs.FileMode
	at      time.Time
	content []byte // of a file
}

// TreeOf reads what a directory has, which is only files and directories.
func TreeOf(t testing.TB, directory string) Tree {
	t.Helper()
	tree := Tree{}
	err := filepath.WalkDir(directory, func(path string, found fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		inside, notInside := filepath.Rel(directory, path)
		info, notTold := found.Info()
		if err := errors.Join(notInside, notTold); err != nil {
			return err
		}
		each := entry{mode: info.Mode(), at: info.ModTime()}
		if each.mode.IsRegular() {
			each.content, err = os.ReadFile(path)
		} else if !each.mode.IsDir() {
			err = fmt.Errorf("%s is no file and no directory", path)
		}
		tree[inside] = each
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

// Write gives the directory what the tree has, with the permissions and the dates that it had. An index of git that is among it still
// knows the files as others, which git then compares by their content.
func (tree Tree) Write(t testing.TB, directory string) {
	t.Helper()
	for _, inside := range slices.Sorted(maps.Keys(tree)) { // a directory comes before what it has
		each, path := tree[inside], filepath.Join(directory, inside)
		var err error
		if each.mode.IsDir() {
			err = os.MkdirAll(path, 0o750)
		} else {
			err = errors.Join(os.WriteFile(path, each.content, each.mode.Perm()), os.Chtimes(path, each.at, each.at))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// started has the tree of a new repository, by the options that it was started with.
var started sync.Map

// Init starts a repository in this directory, with the branch main, as git init does with these options. It starts a program only for
// the first ones of its kind. There are no examples of hooks in it, and the ends of the lines are as they were committed, also where the
// machine converts them, as Git for Windows does.
func Init(t testing.TB, directory string, options ...string) {
	t.Helper()
	kind := strings.Join(options, " ")
	tree, isThere := started.Load(kind)
	if !isThere {
		first := t.TempDir()
		run(t, first, "", append([]string{"init", "--quiet", "--initial-branch=main", "--template="}, options...)...)
		run(t, first, "", "config", "core.autocrlf", "false")
		// It comes with the examples, and an old git does not make it to write in it what a sparse checkout has.
		if err := os.Mkdir(filepath.Join(first, ".git", "info"), 0o750); err != nil {
			t.Fatal(err)
		}
		tree, _ = started.LoadOrStore(kind, TreeOf(t, first))
	}
	tree.(Tree).Write(t, directory)
}

// Commit is one that Import writes. Its paths are from the root, with "/".
type Commit struct {
	At         time.Time
	Files      map[string]string // the whole content of each that it adds or changes
	Links      map[string]string // the symbolic links that it adds, with where each leads
	Submodules map[string]string // those that it adds, with the commit that each is at
	Removed    []string
}

// Import writes these commits on the branch main, after those that it has, and gives their names. One program writes them all, and
// it leaves the index and the files of the checkout as they were: CheckOut brings them.
func Import(t testing.TB, directory string, commits ...Commit) []string {
	t.Helper()
	var stream strings.Builder
	for i, each := range commits {
		fmt.Fprintf(&stream, "commit refs/heads/main\nmark :%d\ncommitter Someone <someone@example.com> %d %s\ndata 8\na change\n", i+1, each.At.Unix(), each.At.Format("-0700"))
		if _, err := os.Stat(filepath.Join(directory, ".git", "refs", "heads", "main")); i == 0 && err == nil {
			stream.WriteString("from refs/heads/main^0\n")
		}
		for _, name := range each.Removed {
			fmt.Fprintf(&stream, "D %s\n", name)
		}
		for _, kind := range []struct {
			mode     string
			contents map[string]string
		}{{"100644", each.Files}, {"120000", each.Links}} {
			for _, name := range slices.Sorted(maps.Keys(kind.contents)) {
				fmt.Fprintf(&stream, "M %s inline %s\ndata %d\n%s\n", kind.mode, name, len(kind.contents[name]), kind.contents[name])
			}
		}
		for _, name := range slices.Sorted(maps.Keys(each.Submodules)) {
			fmt.Fprintf(&stream, "M 160000 %s %s\n", each.Submodules[name], name)
		}
	}
	marks := filepath.Join(t.TempDir(), "marks")
	// A small pack stays as it is: git would start another program to have its objects one by one.
	run(t, directory, stream.String(), "-c", "core.fsync=none", "-c", "fastimport.unpackLimit=1", "fast-import", "--quiet", "--export-marks="+marks)
	written, err := os.ReadFile(marks)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(commits))
	for line := range strings.Lines(string(written)) {
		var number int
		var name string
		if _, err := fmt.Sscanf(line, ":%d %s", &number, &name); err != nil {
			t.Fatalf("git tells of a commit as %q: %v", line, err)
		}
		names[number-1] = name
	}
	return names
}

// CheckOut gives the index and the working tree of the directory the files of its last commit, each with the text that the commit has.
// The git of Windows, as it is installed, ends each line of a text with "\r\n", and a test that looks for a line would not find it.
func CheckOut(t testing.TB, directory string) {
	t.Helper()
	command := gitAt(directory, "-c", "core.autocrlf=false", "-c", "core.fsync=none", "reset", "--quiet", "--hard")
	if said, err := command.CombinedOutput(); err != nil {
		t.Fatalf("this test needs git: git reset: %v\n%s", err, said)
	}
}

// run starts git with this input and with no setting of the machine nor of the test.
func run(t testing.TB, directory, input string, arguments ...string) {
	t.Helper()
	command := gitAt(directory, arguments...)
	command.Stdin = strings.NewReader(input)
	command.Env = slices.DeleteFunc(command.Env, func(variable string) bool { return strings.HasPrefix(variable, "GIT_") })
	// With no person of its own git asks the network for the name of the machine, and waits for the answer where there is none.
	command.Env = append(command.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_COMMITTER_NAME=Someone", "GIT_COMMITTER_EMAIL=someone@example.com")
	if said, err := command.CombinedOutput(); err != nil {
		t.Fatalf("this test needs git: git %v: %v\n%s", arguments, err, said)
	}
}
