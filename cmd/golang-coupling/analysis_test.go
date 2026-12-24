package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// present is the moment at which the tests analyze, whatever the clock of the machine says.
var present = time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC)

// shop is a project where a package writes a variable of a distant one, which is a strong coupling.
var shop = map[string]string{
	"go.mod":                "module example.com/shop\n",
	"internal/web/web.go":   "package web\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n",
	"internal/rates/now.go": "package rates\n\nvar Current int\n",
}

func TestTheSummaryOfAPathOrOfTheCurrentDirectoryIsPrinted(t *testing.T) {
	root := projectOf(t, shop)
	t.Chdir(root)
	for _, args := range [][]string{nil, {"--summary"}, {"-s"}, {"."}, {root}, {"--summary", root}, {root, "-s"}} {
		printed := succeed(t, args...)

		for _, want := range []string{
			"Balanced Coupling Analysis: example.com/shop\n", "\nGrade: C | ", "- [Medium] Global Complexity: ./internal/web → ./internal/rates\n",
		} {
			if !strings.Contains(printed, want) {
				t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q", args, printed, want)
			}
		}
	}
}

func TestAnAnalysisThatCannotBeMadeSaysWhyAndPrintsNothingElse(t *testing.T) {
	root := projectOf(t, map[string]string{"notes/a.go": "package notes\n", "broken/go.mod": "module broken\n", "broken/.coupling.toml": "[subdomain]\n"})
	for path, reason := range map[string]string{"missing": "missing", "notes": "not in a Go module", "broken": "unknown key subdomain"} {
		var stdout, stderr strings.Builder

		status := run([]string{filepath.Join(root, path)}, present, &stdout, &stderr)

		if status != 1 || stdout.Len() != 0 {
			t.Errorf("the analysis of %s exited %d and printed %q, want 1 and nothing", path, status, stdout.String())
		}
		if said := stderr.String(); !strings.HasPrefix(said, "golang-coupling: ") || !strings.Contains(said, reason) || strings.Contains(said, "Usage:") {
			t.Errorf("the analysis of %s says %q, want the reason %q with no usage", path, said, reason)
		}
	}
}

// projectOf makes a temporary directory with these files, whose names use "/".
func projectOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		write(t, filepath.Join(root, filepath.FromSlash(name)), content)
	}
	return root
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// succeed runs the command and gives what it printed, when it exits with 0 and no error.
func succeed(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr strings.Builder
	if status := run(args, present, &stdout, &stderr); status != 0 || stderr.Len() != 0 {
		t.Fatalf("golang-coupling %v exited %d, error output %q; want 0 and nothing", args, status, stderr.String())
	}
	return stdout.String()
}

func TestEachFlagOfTheAnalysisChangesWhatTheSummaryShows(t *testing.T) {
	root := projectOf(t, shop)
	const (
		complexity = "Global Complexity: ./internal/web"
		efferent   = "High Efferent Coupling: ./internal/web → 2 dependencies"
		afferent   = "High Afferent Coupling: 2 dependents → ./internal/rates"
	)
	write(t, filepath.Join(root, "internal", "tax", "tax.go"), "package tax\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Of() int { return rates.Current }\n")
	write(t, filepath.Join(root, "internal", "web", "page.go"), "package web\n\nimport \"example.com/shop/internal/tax\"\n\nfunc Page() int { return tax.Of() }\n")
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	for _, test := range []struct {
		args          []string
		shows, leaves string
	}{
		{nil, "[Medium] " + complexity, efferent},
		{[]string{"--config", stable}, "Low: 1 not listed", complexity},
		{[]string{"-c", stable}, "Low: 1 not listed", complexity},
		{[]string{"-c", stable, "--all"}, "[Low] " + complexity, "not listed"},
		{[]string{"--max-deps", "1"}, efferent, afferent},
		{[]string{"--max-dependents=1"}, afferent, efferent},
		{[]string{"--blind-spots"}, "- dynamic-connascence: ", "see --blind-spots"},
		{nil, "see --blind-spots", "- dynamic-connascence: "},
		{nil, "not in a git repository", "it was turned off"},
		{[]string{"--no-git"}, "it was turned off", "not in a git repository"},
		{[]string{"--no-git", "--git-months", "3"}, "it was turned off", "not in a git repository"},
	} {
		printed := succeed(t, append(test.args, root)...)

		if !strings.Contains(printed, test.shows) || strings.Contains(printed, test.leaves) {
			t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q and not %q", test.args, printed, test.shows, test.leaves)
		}
	}
}
