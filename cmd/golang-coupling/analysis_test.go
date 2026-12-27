package main

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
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
	for _, args := range [][]string{{"--summary"}, {"-s"}, {"--summary", root}, {root, "-s"}} {
		printed := succeed(t, args...)

		for _, want := range []string{
			"Balanced Coupling Analysis: example.com/shop\n", "\nGrade: D (from the issues) | ", "- [High] Global Complexity: ./internal/web → ./internal/rates\n",
		} {
			if !strings.Contains(printed, want) {
				t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q", args, printed, want)
			}
		}
	}
}

func TestTheReportIsPrintedWhenTheSummaryIsNotAskedFor(t *testing.T) {
	root := projectOf(t, shop)
	t.Chdir(root)
	for _, args := range [][]string{nil, {"."}, {root}, {"--summary=false"}} {
		printed := succeed(t, args...)

		for _, want := range []string{
			"# Coupling Analysis Report\n", "\n**Health Grade**: 🟠 D (from the issues)\n", "\n| Files Analyzed | 2 |\n",
			"\n**1. 🟠 `./internal/web` → `./internal/rates`**\n",
			"- **Issue**: Global Complexity - Functional coupling to a distant package: writes the variable Current at ",
		} {
			if !strings.Contains(printed, want) {
				t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q", args, printed, want)
			}
		}
	}
}

func TestAPathThatEndsInThreeDotsIsItsDirectoryAsForTheGoTools(t *testing.T) {
	root := projectOf(t, shop)
	t.Chdir(root)
	for args, named := range map[string]string{
		"...": "example.com/shop", "./...": "example.com/shop", root + "/...": "example.com/shop",
		"internal/...": "example.com/shop/internal", "./internal/web/...": "example.com/shop/internal/web",
		filepath.Join("internal", "..."): "example.com/shop/internal",
	} {
		if printed := succeed(t, "--summary", args); !strings.HasPrefix(printed, "Balanced Coupling Analysis: "+named+"\n") {
			t.Errorf("golang-coupling %s printed\n%s\nwant the analysis of %s", args, printed, named)
		}
	}
}

func TestOnlyAWholeElementOfThreeDotsIsLeftOutOfAPath(t *testing.T) {
	for typed, want := range map[string]string{
		"/...": "/", "internal...": "internal...", "....": "....", ".../web": ".../web", "": "",
	} {
		if got := directoryOf(typed); got != want {
			t.Errorf("the directory of %q is %q, want %q", typed, got, want)
		}
	}
}

func TestAnAnalysisThatCannotBeMadeSaysWhyInPlainWords(t *testing.T) {
	root := projectOf(t, map[string]string{
		"notes/a.go": "package notes\n", "broken/go.mod": "module broken\n", "broken/.coupling.toml": "[subdomain]\n",
	})
	t.Chdir(root)
	here, err := os.Getwd() // where the system says that the directory is, which may be through a link
	if err != nil {
		t.Fatal(err)
	}
	if here, err = filepath.EvalSymlinks(here); err != nil {
		t.Fatal(err)
	}
	file, broken := filepath.Join("notes", "a.go"), filepath.Join(here, "broken", ".coupling.toml")
	throughAFile, reason := "the path cannot be read: ", ": not a directory"
	if runtime.GOOS == "windows" { // where a path through a file is one that does not exist
		throughAFile, reason = "the path does not exist: ", ""
	}
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"missing"}, "the path does not exist: missing"},
		{[]string{"missing/..."}, "the path does not exist: missing/..."},
		{[]string{filepath.Join(root, "missing")}, "the path does not exist: " + filepath.Join(root, "missing")},
		{[]string{file}, "the path is a file, not a directory: " + file},
		{[]string{"notes"}, "notes is not in a Go module"},
		{[]string{"./notes/..."}, "./notes/ is not in a Go module"},
		{[]string{"--deps", filepath.Join(root, "notes")}, filepath.Join(root, "notes") + " is not in a Go module"},
		{[]string{"broken"}, "the configuration file " + broken + " has the unknown key subdomain"},
		{[]string{filepath.Join(file, "inside")}, throughAFile + filepath.Join(file, "inside") + reason},
		{[]string{"missing", "-c", "none.toml"}, "the path does not exist: missing"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, present, &stdout, &stderr)

		if want := "golang-coupling: " + test.says + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling %v exited %d, printed %q and says %q; want 1, nothing and %q",
				test.args, status, stdout.String(), stderr.String(), want)
		}
	}
}

// A dot tells no one which directory it is, so the error says where it is.
func TestADirectoryWithNoPackageIsAnErrorThatNamesItAsTypedWhateverIsAskedOfIt(t *testing.T) {
	tests := filepath.Join(projectOf(t, map[string]string{"go.mod": "module example.com/shop\n", "tests/a_test.go": "package tests\n"}), "tests")
	t.Chdir(tests)
	here, err := filepath.EvalSymlinks(tests)
	if err != nil {
		t.Fatal(err)
	}
	for typed, named := range map[string]string{
		".": here, "./...": here, "...": here, "../tests": "../tests", "../tests/": "../tests/", "../tests/...": "../tests/...",
		tests: tests, tests + "/...": tests + "/...",
	} {
		for _, args := range [][]string{nil, {"--summary"}, {"--check"}, {"--check", "--min-grade", "F"}} {
			var stdout, stderr strings.Builder

			status := run(append(args, typed), present, &stdout, &stderr)

			want := "golang-coupling: no Go package was found in " + named + ": 1 Go file was passed over (tests: 1)\n"
			if status != 1 || stdout.Len() != 0 || stderr.String() != want {
				t.Errorf("golang-coupling %v %s exited %d, printed %q and says %q; want 1, nothing and %q",
					args, typed, status, stdout.String(), stderr.String(), want)
			}
		}
	}
}

func TestAConfigurationThatDoesNotExistIsNotTakenForThePath(t *testing.T) {
	var stderr strings.Builder

	status := run([]string{projectOf(t, shop), "-c", "none.toml"}, present, io.Discard, &stderr)

	if said := stderr.String(); status != 1 || !strings.HasPrefix(said, "golang-coupling: the configuration file ") || !strings.HasSuffix(said, "none.toml does not exist\n") {
		t.Errorf("a configuration that does not exist exited %d and says %q, want 1 and that it does not exist", status, said)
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
		t.Fatalf("%q", err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatalf("%q", err)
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

func TestEachFlagOfTheAnalysisChangesWhatIsShown(t *testing.T) {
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
		{[]string{"-s"}, "[High] " + complexity, efferent},
		{[]string{"-s", "--config", stable}, "Low: 1 not listed", complexity},
		{[]string{"-s", "-c", stable}, "Low: 1 not listed", complexity},
		{[]string{"-s", "-c", stable, "--all"}, "[Low] " + complexity, "not listed"},
		{[]string{"-s", "--max-deps", "1"}, efferent, afferent},
		{[]string{"-s", "--max-dependents=1"}, afferent, efferent},
		{[]string{"-s", "--blind-spots"}, "- dynamic-connascence: ", "see --blind-spots"},
		{[]string{"-s"}, "see --blind-spots", "- dynamic-connascence: "},
		{[]string{"-s"}, "not in a git repository", "it was turned off"},
		{[]string{"-s", "--no-git"}, "it was turned off", "not in a git repository"},
		{[]string{"-s", "--no-git", "--git-months", "3"}, "it was turned off", "not in a git repository"},

		{[]string{"-c", stable}, "| 0 (1 Low not listed — see --all) |", "- ⚪ **Low** `./internal/web`"},
		{[]string{"-c", stable, "--all"}, "- ⚪ **Low** `./internal/web`", "not listed"},
		{[]string{"--blind-spots"}, "- **dynamic-connascence**: ", "see --blind-spots"},
		{nil, "see --blind-spots", "- **dynamic-connascence**: "},
	} {
		printed := succeed(t, append(test.args, root)...)

		if !strings.Contains(printed, test.shows) || strings.Contains(printed, test.leaves) {
			t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q and not %q", test.args, printed, test.shows, test.leaves)
		}
	}
}

// The note of a volatility that is not known stands beside the score, so what it says of the couplings has to hold for it.
func TestAVolatilityThatIsNotKnownIsSaidToChangeTheScoreOnlyOfWhatItChanges(t *testing.T) {
	weak := maps.Clone(shop)
	weak["internal/web/web.go"] = "package web\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Read() int { return rates.Current }\n"
	const note = "The volatility of 2 packages (./internal/rates and ./internal/web) is not known, so the findings that it weighs are at " +
		"their worst case, and, of the couplings that it weighs, only a strong one to a distant package scores as if it were High; "
	for score, files := range map[string]map[string]string{"1.00": weak, "0.00": shop} {
		printed := succeed(t, "--summary", "--no-git", projectOf(t, files))

		if !strings.Contains(printed, "| Balance Score (mean of the couplings): "+score+"/1.00 |") || !strings.Contains(printed, note) {
			t.Errorf("golang-coupling --summary printed\n%s\nwant the score %s and the note\n%s", printed, score, note)
		}
	}
}
