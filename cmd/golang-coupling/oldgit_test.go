package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// An analysis goes on without the history, and what is only of the history ends.
func TestAGitThatIsTooOldIsToldWithTheOneThatIsNeeded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git of this test is a script, which Windows does not start as a program")
	}
	repository := changingShop(t)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	write(t, filepath.Join(directory, "git"), fmt.Sprintf("#!/bin/sh\ncase \"$*\" in *version) echo git version 2.30.6 ;; *) exec '%s' \"$@\" ;; esac\n", real))
	if err := os.Chmod(filepath.Join(directory, "git"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	const old = "git 2.30.6 is older than 2.34, the oldest that is supported"

	for _, flags := range []string{"--summary", "", "--json"} {
		printed := succeed(t, append(strings.Fields(flags), repository)...)
		if !strings.Contains(printed, "The history was not read because "+old+", so ") || !strings.Contains(printed, "; install a newer git to have it read.") {
			t.Errorf("golang-coupling %s printed\n%s\nwant that git is too old", flags, printed)
		}
	}
	for _, flags := range []string{"--baseline HEAD", "--check --baseline HEAD", "--changed-since HEAD", "--history=2"} {
		var stdout, stderr strings.Builder
		status := run(append(strings.Fields(flags), repository), present, &stdout, &stderr)
		if want := "golang-coupling: " + old + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling %s exited %d, printed %q and said %q; want 1, nothing and %q", flags, status, stdout.String(), stderr.String(), want)
		}
	}
}
