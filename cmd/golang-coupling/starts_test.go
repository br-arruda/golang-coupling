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

// A program takes long to start on some systems, so where the repository is, which does not change while the command runs, is
// asked once, also by an output of two analyses.
func TestGitIsAskedOnceForWhereTheRepositoryIs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git of this test is a script, which Windows does not start")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	repository := changingShop(t)
	tools := t.TempDir()
	told := filepath.Join(tools, "told")
	script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >>'%s'\nexec '%s' \"$@\"\n", told, real)
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
	for _, flags := range []string{"--summary", "--json", "--history=2", "--baseline HEAD~5", "--changed-since HEAD~5", "--agent --focus rates"} {
		for _, inside := range []string{".", "internal"} {
			if err := os.WriteFile(told, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			succeed(t, append(strings.Fields(flags), filepath.Join(repository, inside))...)

			all, err := os.ReadFile(told)
			if err != nil {
				t.Fatal(err)
			}
			for _, asked := range []string{"--show-toplevel", " version\n"} {
				if times := strings.Count(string(all), asked); times != 1 {
					t.Errorf("golang-coupling %s in %s asked git %d times for %q, want 1:\n%s", flags, inside, times, strings.TrimSpace(asked), all)
				}
			}
			if inside == "." && strings.Contains(string(all), "--absolute-git-dir") {
				t.Errorf("golang-coupling %s asked git for the directory .git, which is there:\n%s", flags, all)
			}
		}
	}
}
