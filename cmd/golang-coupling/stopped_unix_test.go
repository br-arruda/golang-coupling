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
			tools, left := t.TempDir(), temporary(t)
			held := filepath.Join(tools, "held")
			script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*%[1]s*) %[2]secho $$ >'%[3]s.new'; mv '%[3]s.new' '%[3]s'; exec sleep 60 ;;
esac
exec '%[4]s' "$@"
`, test.holds, test.first, held, real)
			if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
			output, err := os.Create(filepath.Join(tools, "output"))
			if err != nil {
				t.Fatal(err)
			}
			command := exec.Command(binary, append(strings.Fields(test.asks), root)...)
			command.Stdout, command.Stderr = output, output
			ended := startHeeding(t, command, test.signal)
			waitFor(t, held, ended.why)
			text, unread := os.ReadFile(held)
			process, isNone := strconv.Atoi(strings.TrimSpace(string(text)))
			if err := errors.Join(unread, isNone); err != nil {
				t.Fatal(err)
			}
			began := time.Now()

			err = command.Process.Signal(test.signal)
			state, waited := ended.wait()
			isAlive := !errors.Is(syscall.Kill(process, 0), syscall.ESRCH)

			if isAlive {
				_ = syscall.Kill(process, syscall.SIGKILL)
				t.Errorf("the git that ran is there when the command has ended")
			}
			said, unread := os.ReadFile(output.Name())
			if err := errors.Join(err, waited, unread, output.Close()); err != nil {
				t.Fatal(err)
			}
			if state.ExitCode() != 128+int(test.signal) || len(said) != 0 {
				t.Errorf("the command exited %v and wrote %q, want %d and nothing", state, said, 128+int(test.signal))
			}
			if took := time.Since(began); took > 30*time.Second {
				t.Errorf("the command ended after %v, so it waited for git to end by itself", took)
			}
			wantEmpty(t, left)
		})
	}
}
