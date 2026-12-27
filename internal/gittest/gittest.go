// Package gittest makes the repositories of the tests with few programs, and the git of a test act as the one of another machine or of
// another person.
package gittest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// RefuseRepositories makes git refuse every repository as one of another person, but the ones with these roots, until the test ends.
//
// The variable of git that does it is not enough: the machine may trust every directory in the configuration of its system, as the
// runners of GitHub do on Linux and Windows, or in that of the person, as they do on macOS. So what the machine trusts is
// forgotten here, and git is asked whether it does refuse. A git older than the check of the owner skips the test.
func RefuseRepositories(t testing.TB, but ...string) {
	t.Helper()
	settings := "[safe]\n\tdirectory =\n" // an empty value forgets those that were read before it, the ones of the system too
	for _, root := range but {
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			t.Fatal(err)
		}
		settings += "\tdirectory = \"" + filepath.ToSlash(real) + "\"\n"
	}
	directory := t.TempDir()
	file := filepath.Join(directory, "owner.gitconfig")
	if err := os.WriteFile(file, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(directory, "of another")
	if said, err := gitAt(directory, "init", "--quiet", probe).CombinedOutput(); err != nil {
		t.Fatalf("this test needs git: %v\n%s", err, said)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", file)
	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
	if gitAt(probe, "rev-parse", "--git-dir").Run() != nil {
		return
	}
	version, _ := gitAt(directory, "version").Output()
	why := fmt.Sprintf("%s takes no repository as one of another person", strings.TrimSpace(string(version)))
	if hasCheckOfOwner(string(version)) {
		t.Fatal(why + ", though it has the check of the owner: look for a safe.directory in the variables of the environment")
	}
	t.Skip(why)
}

// hasCheckOfOwner tells the versions that have it for sure. Some before 2.36 have it too, by a correction of their own.
func hasCheckOfOwner(version string) bool {
	var major, minor int
	_, err := fmt.Sscanf(version, "git version %d.%d", &major, &minor)
	return err != nil || major > 2 || major == 2 && minor >= 36
}

// gitAt is git at this directory, whatever repository the environment names, as that of a hook does.
func gitAt(directory string, arguments ...string) *exec.Cmd {
	command := exec.Command("git", arguments...) // NOSONAR go:S4036: the git of the person who runs the tests, found as the tool finds it (ADR-002)
	command.Dir = directory
	command.Env = slices.DeleteFunc(command.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"}, name)
	})
	return command
}
