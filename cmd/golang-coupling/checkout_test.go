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

// sparseShop is a clone of the changing shop, made with these options, whose sparse checkout has only its command.
func sparseShop(t *testing.T, options ...string) string {
	t.Helper()
	repository := changingShop(t)
	write(t, filepath.Join(repository, "cmd", "shop", "main.go"), "package main\n\nvar Port = 80\n\nfunc main() {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a command")
	git(t, repository, "config", "uploadpack.allowFilter", "true")
	clone := checkoutOf(t, repository, append([]string{"--sparse"}, options...)...)
	git(t, clone, "sparse-checkout", "set", "cmd")
	return clone
}

func TestEveryOutputSaysOnceThatTheCheckoutIsSparse(t *testing.T) {
	const note = "2 Go files in 2 directories (internal/rates and internal/web) are not in this checkout, which is sparse, so the couplings of the code there are unknown"
	clone := sparseShop(t)
	for _, flags := range []string{
		"", "--summary", "--json", "--check", "--ai", "--hotspots", "--hotspots --json", "--deps", "--deps --json", "--impact cmd/shop", "--trace Port",
		"--changed-since HEAD",
	} {
		t.Run(flags, func(t *testing.T) { wantSaidOnce(t, succeed(t, append(strings.Fields(flags), clone)...), note) })
	}
	for _, flags := range []string{"", "--summary", "--check", "--ai", "--json"} {
		if printed := succeed(t, append(strings.Fields(flags), clone)...); !strings.Contains(printed, "2 Go file(s) are not in the sparse checkout") {
			t.Errorf("with %q the reason of the grade is not that the checkout is sparse:\n%s", flags, printed)
		}
	}
}
