package gittest

import (
	"os"
	"path/filepath"
	"testing"
)

// The machine may trust every directory, in the settings of its system or in those of the person.
func TestGitRefusesWhateverTheMachineTrusts(t *testing.T) {
	trusting := filepath.Join(t.TempDir(), "trusting.gitconfig")
	if err := os.WriteFile(trusting, []byte("[safe]\n\tdirectory = *\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"GIT_CONFIG_SYSTEM", "GIT_CONFIG_GLOBAL"} {
		t.Run(scope, func(t *testing.T) {
			t.Setenv(scope, trusting)
			trusted, other := filepath.Join(t.TempDir(), "trusted"), filepath.Join(t.TempDir(), "other")
			for _, root := range []string{trusted, other} {
				if said, err := gitAt(t.TempDir(), "init", "--quiet", root).CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, said)
				}
			}

			RefuseRepositories(t, trusted)

			for root, isRefused := range map[string]bool{trusted: false, other: true} {
				if said, err := gitAt(root, "rev-parse", "--git-dir").CombinedOutput(); (err != nil) != isRefused {
					t.Errorf("git at %s says %q (%v), want it refused: %t", root, said, err, isRefused)
				}
			}
		})
	}
}

func TestOnlyAGitOlderThanTheCheckOfTheOwnerMayRefuseNothing(t *testing.T) {
	for version, want := range map[string]bool{
		"git version 2.30.0\n": false, "git version 2.34.1\n": false, "git version 2.36.0\n": true, "git version 2.56.1.windows.2\n": true,
		"git version 3.0.0\n": true, "another git\n": true,
	} {
		if got := hasCheckOfOwner(version); got != want {
			t.Errorf("%q has the check for sure: %t, want %t", version, got, want)
		}
	}
}
