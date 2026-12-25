//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The git of this test tells its process, and stays there in place of doing what it was asked. The signal goes to the command
// alone, as a supervisor sends it, and not to the group, as a terminal does.
func TestNoGitIsLeftRunningWhenASignalEndsTheCommand(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binary, root := built(t), changedShop(t)
	for name, test := range map[string]struct {
		asks   string
		holds  string // the command of git that stays
		signal syscall.Signal
		first  string // what git does before
	}{
		"whose answer is awaited whole":            {"--json", "rev-list", syscall.SIGTERM, ""},
		"that gives the texts of the history":      {"--json --git-months 600", "cat-file", syscall.SIGINT, ""},
		"that gives the files of a revision":       {"--changed-since v1", "cat-file", syscall.SIGHUP, ""},
		"of a series":                              {"--history --git-months 600", "rev-list", syscall.SIGTERM, ""},
		"that passes over the signal that ends it": {"--json", "rev-list", syscall.SIGINT, "trap '' TERM; "},
	} {
		t.Run(name, func(t *testing.T) {
			left := temporary(t)
			process, ended := startWithHeldGit(t, real, exec.Command(binary, append(strings.Fields(test.asks), root)...), test.holds, test.first, test.signal)
			began := time.Now()

			err := ended.process.Signal(test.signal)
			state, waited := ended.wait()
			isAlive := !errors.Is(syscall.Kill(process, 0), syscall.ESRCH)

			if isAlive {
				_ = syscall.Kill(process, syscall.SIGKILL)
				t.Errorf("the git that ran is there when the command has ended")
			}
			said := ended.said(t)
			if err := errors.Join(err, waited); err != nil {
				t.Fatal(err)
			}
			if state.ExitCode() != 128+int(test.signal) || said != "" {
				t.Errorf("the command exited %v and wrote %q, want %d and nothing", state, said, 128+int(test.signal))
			}
			if took := time.Since(began); took > 30*time.Second {
				t.Errorf("the command ended after %v, so it waited for git to end by itself", took)
			}
			wantEmpty(t, left)
		})
	}
}

// heldCommand is a command that runs, and writes in a file.
type heldCommand struct {
	*end
	process *os.Process
	output  string
}

func (h heldCommand) said(t *testing.T) string {
	t.Helper()
	said, err := os.ReadFile(h.output)
	if err != nil {
		t.Fatal(err)
	}
	return string(said)
}

// startWithHeldGit starts the command with a git that stays there at the command of git which has these words, after doing what is
// first, and gives the process of that git once it is there.
func startWithHeldGit(t *testing.T, real string, command *exec.Cmd, holds, first string, ending os.Signal) (git int, started heldCommand) {
	t.Helper()
	tools := t.TempDir()
	held := filepath.Join(tools, "held")
	script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*"%[1]s"*) %[2]secho $$ >'%[3]s.new'; mv '%[3]s.new' '%[3]s'; exec sleep 60 ;;
esac
exec '%[4]s' "$@"
`, holds, first, held, real)
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	command.Env = append(os.Environ(), "PATH="+tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
	output, err := os.Create(filepath.Join(tools, "output"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = output.Close() }()
	command.Stdout, command.Stderr = output, output
	started = heldCommand{startHeeding(t, command, ending), command.Process, output.Name()}
	waitFor(t, held, started.why)
	text, unread := os.ReadFile(held)
	git, isNone := strconv.Atoi(strings.TrimSpace(string(text)))
	if err := errors.Join(unread, isNone); err != nil {
		t.Fatal(err)
	}
	return git, started
}

// A terminal sends the signal to the command and to its git, and git may end of it before the command has heard it. Here the
// command has it only when it has seen git end, or never.
func TestAGitThatTheSignalEndedFirstIsNoAnswerOfGit(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	binary, root := built(t), changedShop(t)
	for name, test := range map[string]struct {
		asks, holds string
		signal      syscall.Signal
		isOfBoth    bool
		exits       int
		says        string
	}{
		"while it looks for the revision":    {"--changed-since v1", "rev-parse --verify", syscall.SIGTERM, true, 143, ""},
		"while it reads the history":         {"--json", "rev-list", syscall.SIGINT, true, 130, ""},
		"while it gives texts":               {"--json --git-months 600", "cat-file", syscall.SIGHUP, true, 129, ""},
		"that the command does not have too": {"--changed-since v1", "rev-parse --verify", syscall.SIGTERM, false, 1, "git failed: signal: terminated"},
	} {
		t.Run(name, func(t *testing.T) {
			left := temporary(t)
			git, ended := startWithHeldGit(t, real, exec.Command(binary, append(strings.Fields(test.asks), root)...), test.holds, "", test.signal)

			err := syscall.Kill(git, test.signal)
			for err == nil && syscall.Kill(git, 0) == nil {
				time.Sleep(time.Millisecond) // it is there until the command has seen it end
			}
			if test.isOfBoth {
				time.Sleep(50 * time.Millisecond) // in which a command that does not wait goes on
				err = errors.Join(err, ended.process.Signal(test.signal))
			}
			state, waited := ended.wait()

			said := ended.said(t)
			if state.ExitCode() != test.exits || (said == "") != (test.says == "") || !strings.Contains(said, test.says) {
				t.Errorf("the command exited %v and wrote %q, want %d and %q", state, said, test.exits, test.says)
			}
			if err := errors.Join(err, waited); err != nil {
				t.Error(err)
			}
			wantEmpty(t, left)
		})
	}
}
