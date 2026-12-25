package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// The git of this test holds the command when the copy of the files is there: while it reads the history of a revision or, for
// the review of a change, which reads none, while it asks which files git ignores.
func TestTheCopyOfARevisionIsRemovedWhateverSignalEndsTheCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that a program sends to another")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binary, root := built(t), changedShop(t)
	write(t, filepath.Join(root, ".gitignore"), "ignored.go\n")
	write(t, filepath.Join(root, "ignored.go"), "package main\n")
	for _, test := range []struct {
		signal syscall.Signal
		code   int
		asks   []string
		ignore bool
	}{
		{signal: syscall.SIGHUP, code: 129, asks: []string{"--baseline", "v1"}},
		{signal: syscall.SIGHUP, code: 129, asks: []string{"--history", "--git-months", "600"}},
		{signal: syscall.SIGINT, code: 130, asks: []string{"--baseline", "v1"}},
		{signal: syscall.SIGQUIT, code: 131, asks: []string{"--baseline", "v1"}},
		{signal: syscall.SIGABRT, code: 134, asks: []string{"--baseline", "v1"}},
		{signal: syscall.SIGTERM, code: 143, asks: []string{"--baseline", "v1"}},
		{signal: syscall.SIGHUP, code: 129, asks: []string{"--changed-since", "v1"}},
		{signal: syscall.SIGINT, code: 130, asks: []string{"--changed-since", "v1"}},
		{signal: syscall.SIGQUIT, code: 131, asks: []string{"--changed-since", "v1"}},
		{signal: syscall.SIGTERM, code: 143, asks: []string{"--changed-since", "v1"}},
		{signal: syscall.SIGHUP, code: 0, asks: []string{"--baseline", "v1"}, ignore: true}, // as nohup starts a command
	} {
		tools, left := t.TempDir(), temporary(t)
		held := filepath.Join(tools, "held")
		script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*rev-list*HEAD*|*rev-list*--first-parent*) ;;
*%[3]s*) : >'%[1]s'; while [ -e '%[1]s' ]; do sleep 0.05; done ;;
esac
exec '%[2]s' "$@"
`, held, real, map[bool]string{true: "check-ignore", false: "rev-list"}[test.asks[0] == "--changed-since"])
		if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
		output, err := os.Create(filepath.Join(tools, "output"))
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(binary, append(test.asks, root)...)
		if test.ignore {
			command = exec.Command("sh", append([]string{"-c", `trap "" HUP; exec "$0" "$@"`, binary}, append(test.asks, root)...)...)
		}
		command.Stdout, command.Stderr = output, output
		ended := startHeeding(t, command, test.signal)
		waitFor(t, held, ended.why)
		// A command that does not end on the signal goes on to its own end, which is told below, and never holds the tests.
		release := time.AfterFunc(time.Minute, func() { _ = os.Remove(held) })
		if copied := goFilesIn(t, left); copied == 0 {
			t.Error("the files of the revision are not among the temporary ones, so this test shows nothing")
		}

		err = command.Process.Signal(test.signal)
		if test.ignore {
			_ = os.Remove(held)
		}
		state, waited := ended.wait()
		release.Stop()
		_ = os.Remove(held) // lets the git that was held go

		said, unread := os.ReadFile(output.Name())
		if err := errors.Join(err, waited, unread, output.Close()); err != nil {
			t.Fatal(err)
		}
		if state.ExitCode() != test.code || len(said) == 0 == test.ignore {
			t.Errorf("golang-coupling %v that got %v exited %v and wrote %q, want %d and something only when it ignores the signal: %t",
				test.asks, test.signal, state, said, test.code, test.ignore)
		}
		wantEmpty(t, left)
	}
}

// The git of this test counts the commands that are given an index that is not of the repository, and holds the one with the
// number that the test chose, so that the signal comes while the file is there, however fast the machine is.
func TestNoCopyOfAnIndexIsLeftWhateverSignalEndsTheCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that a program sends to another")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	split, sparse := changedShop(t), sparseShop(t)
	git(t, split, "update-index", "--split-index")
	write(t, filepath.Join(split, "new.go"), "package main\n")
	git(t, split, "-c", "splitIndex.maxPercentChange=100", "add", "new.go")
	git(t, sparse, "rm", "--quiet", "--cached", "--sparse", "internal/web/web.go") // whether the rules leave it out is asked
	git(t, sparse, "commit", "--quiet", "--message", "a file less")
	binary, tools := built(t), t.TempDir()
	held, count := filepath.Join(tools, "held"), filepath.Join(tools, "count")
	// It has no answer about the rules of a sparse checkout, as none before 2.41, for which there is an index of its own.
	script := fmt.Sprintf(`#!/bin/sh
case "$*" in *check-rules*) exit 129 ;; esac
case "$GIT_INDEX_FILE" in
"$TMPDIR"/*)
	echo "$*" >>'%[1]s'
	if [ "$(wc -l <'%[1]s')" -eq "$HOLD" ]; then : >'%[2]s'; while [ -e '%[2]s' ]; do sleep 0.05; done; fi ;;
esac
exec '%[3]s' "$@"
`, count, held, real)
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
	for _, asks := range [][]string{
		{"--json", split}, {"--baseline", "v1", "--json", split}, {"--changed-since", "v1", split}, {"--history=2", "--git-months", "600", split}, {"--changed-since", "HEAD~1", sparse},
	} {
		left := temporary(t)
		t.Setenv("HOLD", "0")
		_ = os.Remove(count)
		if said, err := exec.Command(binary, asks...).CombinedOutput(); err != nil {
			t.Fatalf("golang-coupling %v: %v\n%s", asks, err, said)
		}
		wantEmpty(t, left)
		given, err := os.ReadFile(count)
		if err != nil {
			t.Fatalf("golang-coupling %v made no index, so this test shows nothing: %v", asks, err)
		}
		all := bytes.Count(given, []byte("\n"))
		signals := []syscall.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM}
		for number := 1; number <= all; number++ {
			ending := signals[number%len(signals)]
			t.Setenv("HOLD", strconv.Itoa(number))
			_ = os.Remove(count)
			var output bytes.Buffer
			command := exec.Command(binary, asks...)
			command.Stdout, command.Stderr = &output, &output
			ended := startHeeding(t, command, ending)
			waitFor(t, held, ended.why)
			release := time.AfterFunc(time.Minute, func() { _ = os.Remove(held) })

			err := command.Process.Signal(ending)
			state, waited := ended.wait()
			release.Stop()
			_, isHeld := os.Stat(held)
			_ = os.Remove(held)
			_ = command.Wait() // the git that was held has the output too

			if err := errors.Join(err, waited, isHeld); err != nil {
				t.Fatal(err)
			}
			if state.ExitCode() != 128+int(ending) || output.Len() != 0 {
				t.Errorf("golang-coupling %v that got %v at the command %d of %d exited %v and wrote %q, want %d and nothing",
					asks, ending, number, all, state, output.String(), 128+int(ending))
			}
			wantEmpty(t, left)
		}
	}
}

// startHeeding starts the command so that the signal ends it, also where these tests were told to ignore it, as nohup tells
// them: a program that starts another passes on what it ignores, and not what it handles.
func startHeeding(t *testing.T, command *exec.Cmd, ending os.Signal) *end {
	t.Helper()
	handled := make(chan os.Signal, 1)
	signal.Notify(handled, ending)
	defer signal.Stop(handled)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	ended := &end{is: make(chan struct{})}
	go func() {
		ended.state, ended.err = command.Process.Wait()
		close(ended.is)
	}()
	return ended
}

// end is how a program ends, once it does.
type end struct {
	is    chan struct{}
	state *os.ProcessState
	err   error
}

func (e *end) wait() (*os.ProcessState, error) {
	<-e.is
	return e.state, e.err
}

// why is empty while the program goes on.
func (e *end) why() string {
	select {
	case <-e.is:
		return fmt.Sprintf("the command ended (%v, error %v)", e.state, e.err)
	default:
		return ""
	}
}

// waitFor waits until the file is there, or there is a reason why it will not be. It has no limit but that of all the tests: how
// long a program takes to start is of the load of the machine, and not of what is tested.
func waitFor(t *testing.T, file string, whyNever func() string) {
	t.Helper()
	isThere := func() bool {
		_, err := os.Stat(file)
		return err == nil
	}
	for !isThere() {
		if why := whyNever(); why != "" && !isThere() {
			t.Fatalf("%s was not made: %s", file, why)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func goFilesIn(t *testing.T, directory string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(directory, func(path string, _ fs.DirEntry, err error) error {
		if filepath.Ext(path) == ".go" {
			count++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// The tests run commands side by side in one process, which has one directory for what they write.
func TestACommandThatEndsRemovesNothingOfAnotherOfTheSameProcess(t *testing.T) {
	system := temporary(t)
	_, err := untilEnded(func() (bool, error) {
		return true, inTemporaryDirectory(func(directory string) error {
			if _, err := untilEnded(func() (bool, error) { return true, nil }); err != nil {
				return err
			}
			_, err := os.Stat(directory)
			return err
		})
	})
	if err != nil {
		t.Error(err)
	}
	wantEmpty(t, system)
}
