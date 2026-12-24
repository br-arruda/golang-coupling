package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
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
		startHeeding(t, command, test.signal)
		// A command that does not end on the signal goes on to its own end, which is told below, and never holds the tests.
		release := time.AfterFunc(time.Minute, func() { _ = os.Remove(held) })
		waitFor(t, held)
		if copied := goFilesIn(t, left); copied == 0 {
			t.Error("the files of the revision are not among the temporary ones, so this test shows nothing")
		}

		err = command.Process.Signal(test.signal)
		if test.ignore {
			_ = os.Remove(held)
		}
		state, waited := command.Process.Wait()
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

// startHeeding starts the command so that the signal ends it, also where these tests were told to ignore it, as nohup tells
// them: a program that starts another passes on what it ignores, and not what it handles.
func startHeeding(t *testing.T, command *exec.Cmd, ending os.Signal) {
	t.Helper()
	handled := make(chan os.Signal, 1)
	signal.Notify(handled, ending)
	defer signal.Stop(handled)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
}

// waitFor waits until the file is there.
func waitFor(t *testing.T, file string) {
	t.Helper()
	for range 1000 {
		if _, err := os.Stat(file); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s was not made in ten seconds", file)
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
