package main

import (
	"maps"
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

// The points are commits, which have the files that no checkout asks for.
func TestTheSeriesOfASparseCheckoutReadsTheWholeOfEachCommit(t *testing.T) {
	printed := succeed(t, "--history=2", sparseShop(t))

	if strings.Contains(printed, "sparse") || !strings.Contains(printed, "\n  Couplings: 1 -> 1 (0)\n") {
		t.Errorf("the series is\n%s\nwant one that says nothing of the checkout, with the couplings of each commit", printed)
	}
}

func TestTheSeriesSaysWhichCodeIsAtNoPointBecauseGitIgnoresIt(t *testing.T) {
	repository := changingShop(t)
	write(t, filepath.Join(repository, ".gitignore"), "gen/\n")
	write(t, filepath.Join(repository, "gen", "g.go"), "package gen\n")

	wantSaidOnce(t, succeed(t, "--history=2", repository), "\n  - 1 file (gen/g.go) is ignored by git, and each point is a commit, so it is at none.\n")
}

// In the clone that a workflow makes with a filter and a sparse checkout, the files that the checkout has are all there is.
func TestASparseCheckoutWithNoChangeIsToldWithNoChange(t *testing.T) {
	const note = "2 Go files in 2 directories (internal/rates and internal/web) are not in this checkout, which is sparse, "
	for name, options := range map[string][]string{"a clone": nil, "a partial clone": {"--filter=blob:none"}} {
		t.Run(name, func(t *testing.T) {
			clone := sparseShop(t, options...)
			before := sumsOf(t, clone)

			printed := succeed(t, "--baseline", "HEAD", clone)
			document := succeed(t, "--baseline", "HEAD", "--json", clone)
			gate := succeed(t, "--check", "--baseline", "HEAD", clone)

			wantSaidOnce(t, printed, "\nGrade: B -> B\n0 internal couplings, and 2 Go file(s) are not in the sparse checkout: too little data",
				"\nBalance Score delta: 0.000\n", "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 0\n", note)
			wantSaidOnce(t, document, note, `"baseline_notes": []`)
			wantSaidOnce(t, gate, note)
			if after := sumsOf(t, clone); !maps.Equal(after, before) {
				t.Errorf("the clone has %d files, and there were %d: want each as it was", len(after), len(before))
			}
		})
	}
}
