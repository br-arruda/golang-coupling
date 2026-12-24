package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// The git of this test holds the command while it reads the history of the revision, when the copy of the files is there.
func TestAnInterruptedComparisonRemovesTheCopyOfTheRevision(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no signal that a program sends to another")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binary, root := built(t), changedShop(t)
	for signal, code := range map[syscall.Signal]int{syscall.SIGINT: 130, syscall.SIGTERM: 143} {
		tools, left := t.TempDir(), temporary(t)
		held := filepath.Join(tools, "held")
		script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*rev-list*HEAD*) ;;
*rev-list*) : >'%[1]s'; while [ -e '%[1]s' ]; do sleep 0.05; done ;;
esac
exec '%[2]s' "$@"
`, held, real)
		if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
		output, err := os.Create(filepath.Join(tools, "output"))
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(binary, "--baseline", "v1", root)
		command.Stdout, command.Stderr = output, output
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		waitFor(t, held)
		if copied := goFilesIn(t, left); copied == 0 {
			t.Error("the files of the revision are not among the temporary ones, so this test shows nothing")
		}

		err = command.Process.Signal(signal)
		state, waited := command.Process.Wait()
		_ = os.Remove(held) // lets the git that was held go

		said, unread := os.ReadFile(output.Name())
		if err := errors.Join(err, waited, unread, output.Close()); err != nil {
			t.Fatal(err)
		}
		if state.ExitCode() != code || len(said) != 0 {
			t.Errorf("a command that got %v exited %v and wrote %q, want %d and nothing", signal, state, said, code)
		}
		wantEmpty(t, left)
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
