package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// An analysis goes on without the history, and what is only of the history ends.
func TestAGitThatIsTooOldIsToldWithTheOneThatIsNeeded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git of this test is a script, which Windows does not start as a program")
	}
	repository, sparse := changingShop(t), sparseShop(t)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	asked := filepath.Join(directory, "asked")
	write(t, filepath.Join(directory, "git"), fmt.Sprintf("#!/bin/sh\necho \"$*\" >>'%s'\ncase \"$*\" in *version) echo git version 2.30.6 ;; *) exec '%s' \"$@\" ;; esac\n", asked, real))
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

	// What the checkout leaves out is told with any git, because without it the code there would look as if nobody had it.
	if err := os.Remove(asked); err != nil {
		t.Fatal(err)
	}
	wantSaidOnce(t, succeed(t, "--summary", sparse), "\n  - 2 Go files in 2 directories (internal/rates and internal/web) are not in this checkout, which is sparse, ")
	commands, err := os.ReadFile(asked)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for command := range strings.Lines(string(commands)) {
		names[strings.Fields(strings.ReplaceAll(command, "-c ", "-c="))[2]] = true
	}
	if got := slices.Sorted(maps.Keys(names)); !slices.Equal(got, []string{"ls-files", "rev-parse", "version"}) {
		t.Errorf("a git that is too old was asked for %q, want only where the repository is, what its checkout leaves out and its version", got)
	}
}
