package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// checkoutOf is a clone of the repository made with these options of git.
func checkoutOf(t *testing.T, repository string, options ...string) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, repository, append(append([]string{"clone", "--quiet", "--no-local"}, options...), repository, clone)...)
	return clone
}

// wantSaidOnce wants each of these texts once in what the command printed.
func wantSaidOnce(t *testing.T, printed string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if got := strings.Count(printed, text); got != 1 {
			t.Errorf("%q is there %d times, want once:\n%s", text, got, printed)
		}
	}
}

func TestACheckoutThatHasNoLinksAndNoChangeIsToldWithNoChangeAndItsUnreadFilesOnce(t *testing.T) {
	repository := changingShop(t)
	write(t, filepath.Join(repository, "to"), "../rates/now.go")
	link := strings.TrimSpace(git(t, repository, "hash-object", "-w", "to"))
	git(t, repository, "update-index", "--add", "--cacheinfo", "120000,"+link+",internal/web/link.go")
	git(t, repository, "commit", "--quiet", "--message", "a link")

	printed := succeed(t, "--baseline", "HEAD", checkoutOf(t, repository, "-c", "core.symlinks=false"))

	wantSaidOnce(t, printed, "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n", "\nBalance Score delta: 0.000\n",
		"1 file (internal/web/link.go) could not be read or parsed, so the couplings in it are unknown.")
	if strings.Contains(printed, "Notes of the baseline:") {
		t.Errorf("the baseline has notes of its own, want none:\n%s", printed)
	}
}
