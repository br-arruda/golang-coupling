package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// changedShop is a repository where the tag v1 has a strong coupling that is gone, and the files of now another one that
// is not committed. One coupling is in both, and what they are to is in a core subdomain.
func changedShop(t *testing.T) string {
	t.Helper()
	const writes = "\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n"
	root := projectOf(t, shop)
	write(t, filepath.Join(root, "internal", "old", "old.go"), "package old"+writes)
	write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ncore = ['internal/rates']\n")
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	git(t, root, "tag", "v1")
	git(t, root, "rm", "--quiet", "-r", "internal/old")
	write(t, filepath.Join(root, "internal", "fresh", "fresh.go"), "package fresh"+writes)
	return root
}

// temporary makes an empty directory where the command makes its temporary ones.
func temporary(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	for _, variable := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(variable, directory)
	}
	return directory
}

func wantEmpty(t *testing.T, directory string) {
	t.Helper()
	if left, err := os.ReadDir(directory); err != nil || len(left) != 0 {
		t.Errorf("the command left %v among the temporary files (error %v), want nothing", left, err)
	}
}

// To write the file again after a change that is wanted, replace it with what this test shows.
func TestTheComparisonOfASmallRepositoryIsTheOneThatIsKept(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "shop-baseline.golden"))
	if err != nil {
		t.Fatal(err)
	}
	root, left := changedShop(t), temporary(t)

	if got := succeed(t, "--baseline", "v1", root); got != string(want) {
		t.Errorf("the comparison is\n%s\nwant\n%s", got, want)
	}
	wantEmpty(t, left)
}

func TestTheFlagsOfTheAnalysisAndOfTheOutputGoWithTheBaseline(t *testing.T) {
	root := changedShop(t)
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['internal/rates', 'internal/nothing']\n")
	const (
		unlisted = "\nNew Issues:\n  ⚪ Low: 1 not listed — see --all\n\nResolved Issues:\n  ⚪ Low: 1 not listed — see --all\n\nWorsened Issues:\n  (none)\n"
		listed   = "\nNew Issues:\n  - [Low] Global Complexity: ./internal/fresh → ./internal/rates\n\nResolved Issues:\n  - [Low] Global Complexity: ./internal/old → ./internal/rates\n"
	)
	for _, test := range []struct {
		args []string
		want []string
	}{
		{[]string{"-c", stable}, []string{"\n  New: 1\n  Resolved: 1\n  Worsened: 0\n  Unchanged: 1\n", unlisted}},
		{[]string{"-c", stable, "--all"}, []string{listed}},
		{[]string{"--max-dependents", "1"}, []string{"\n  Unchanged: 2\n"}},
		{[]string{"--blind-spots"}, []string{"\nStructural blind spots:\n"}},
	} {
		printed := succeed(t, append(test.args, "--baseline=v1", root)...)

		for _, want := range test.want {
			if !strings.Contains(printed, want) {
				t.Errorf("golang-coupling --baseline v1 %v printed\n%s\nwant it to contain\n%s", test.args, printed, want)
			}
		}
		if _, ofThen, _ := strings.Cut(printed, "Notes of the baseline:"); strings.Contains(ofThen, "internal/nothing") {
			t.Errorf("golang-coupling --baseline v1 %v says of the revision that a pattern selects nothing:\n%s", test.args, printed)
		}
	}
	file := filepath.Join(t.TempDir(), "changes.txt")
	if printed := succeed(t, "--baseline", "v1", "-o", file, root); printed != "" {
		t.Errorf("a comparison that is saved printed %q", printed)
	}
	wantOnly(t, file, succeed(t, "--baseline", "v1", root))
}

func TestARevisionThatCannotBeComparedIsToldInALineAndLeavesNothing(t *testing.T) {
	root, alone := changedShop(t), projectOf(t, shop)
	write(t, filepath.Join(root, "docs", "guide.md"), "")
	git(t, root, "add", "docs")
	git(t, root, "commit", "--quiet", "--message", "a guide")
	write(t, filepath.Join(root, "docs", "guide.go"), "package docs\n")
	left := temporary(t)
	t.Chdir(root)
	real, err := filepath.EvalSymlinks(alone)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"--baseline", "mian"}, "the revision mian does not exist in the repository"},
		{[]string{"--baseline", "HEAD", alone}, real + " is not inside a git repository"},
		{[]string{"--baseline", "HEAD", "internal/fresh/..."}, "at the revision HEAD, the directory internal/fresh/ did not exist"},
		{[]string{"--baseline", "HEAD", "./docs"}, "at the revision HEAD, no Go package was found in ./docs"},
		{[]string{"--baseline", "HEAD", "missing"}, "the path does not exist: missing"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, present, &stdout, &stderr)

		if want := "golang-coupling: " + test.says + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling %v exited %d, printed %q and says %q; want 1, nothing and %q",
				test.args, status, stdout.String(), stderr.String(), want)
		}
		wantEmpty(t, left)
	}
}
