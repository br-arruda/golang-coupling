package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
)

// movingShop is a repository of five commits, of which the first does not have the directory shop yet, and with a file that
// is not committed. The tests run in it.
func movingShop(t *testing.T) string {
	t.Helper()
	root := projectOf(t, map[string]string{"README.md": "Shop.\n", ".coupling.toml": "[volatility]\nhigh = ['shop/internal/tax']\n"})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	commit := func(daysAgo int, files map[string]string) {
		for name, content := range files {
			write(t, filepath.Join(root, "shop", filepath.FromSlash(name)), content)
		}
		at := present.AddDate(0, 0, -daysAgo)
		gitAt(t, root, at, "add", "--all")
		gitAt(t, root, at, "commit", "--quiet", "--message", "a change")
	}
	commit(170, nil)
	commit(120, shop)
	commit(60, map[string]string{"internal/tax/tax.go": "package tax\n\nvar Rate int\n"})
	commit(30, map[string]string{"internal/web/tax.go": "package web\n\nimport \"example.com/shop/internal/tax\"\n\nfunc Tax() { tax.Rate = 1 }\n"})
	commit(1, map[string]string{"internal/web/web.go": "package web\n"})
	write(t, filepath.Join(root, "shop", "internal", "fresh", "fresh.go"), "package fresh\n")
	t.Chdir(root)
	return root
}

// To write the file again after a change that is wanted, replace it with what this test shows.
func TestTheSeriesOfASmallRepositoryIsTheOneThatIsKept(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "shop-history.golden"))
	if err != nil {
		t.Fatal(err)
	}
	movingShop(t)
	left := temporary(t)

	for range 2 {
		if got := succeed(t, "--history=4", "shop"); got != string(want) {
			t.Fatalf("the series is\n%s\nwant\n%s", got, want)
		}
	}
	wantEmpty(t, left)
}

func TestTheSeriesTakesTwelveCommitsWithNoNumberAndGoesWithTheOtherFlags(t *testing.T) {
	root := changingShop(t) // of 26 commits
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	for _, test := range []struct {
		args []string
		want string
	}{
		{nil, "\n12 of 26 commits of the branch in the last 6 months, "},
		{[]string{"--git-months", "4"}, "\n12 of 26 commits of the branch in the last 4 months, "},
		{[]string{"--config", stable}, "\n  High: 0 -> 0 (0)\n"},
		{[]string{"--max-deps", "1"}, "\n  High: 0 -> 1 (+1)\n"},
		{[]string{"--blind-spots"}, "\n  - dynamic-connascence: "},
	} {
		printed := succeed(t, append(test.args, "--history", root)...)

		if points := strings.Count(printed, "\n  2026-05-31  "); points != 12 || !strings.Contains(printed, test.want) {
			t.Errorf("golang-coupling --history %v printed\n%s\nwant 12 points and %q", test.args, printed, test.want)
		}
	}
	file := filepath.Join(t.TempDir(), "history.txt")
	if printed := succeed(t, "--history=2", "-o", file, root); printed != "" {
		t.Errorf("a series that is saved printed %q", printed)
	}
	wantOnly(t, file, succeed(t, "--history=2", root))
}

func TestTheSeriesIsADocumentWhenOneIsAskedFor(t *testing.T) {
	movingShop(t)
	linkedAs(t, "1.2.3")

	printed := succeed(t, "--history=5", "--json", "shop")

	var document struct {
		Version string `json:"analyzer_version"`
		Commits int    `json:"commits_in_window"`
		Points  []struct {
			Date    string `json:"date"`
			Summary struct {
				Grade    string `json:"health_grade"`
				Packages int    `json:"total_packages"`
				High     int    `json:"high_issues"`
			} `json:"summary"`
		} `json:"points"`
		Skipped []struct{ Commit, Date, Reason string } `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(printed), &document); err != nil {
		t.Fatalf("%v in\n%s", err, printed)
	}
	var points []string
	for _, each := range document.Points {
		points = append(points, fmt.Sprintf("%s %s %d %d", each.Date[:10], each.Summary.Grade, each.Summary.Packages, each.Summary.High))
	}
	if got, want := strings.Join(points, ", "), "2026-05-03 B 2 0, 2026-07-02 B 3 0, 2026-08-01 D 3 1, 2026-08-30 D 3 1"; got != want {
		t.Errorf("the points are %q, want %q", got, want)
	}
	if document.Version != "1.2.3" || document.Commits != 5 || len(document.Skipped) != 1 || document.Skipped[0].Reason != "the directory shop did not exist" {
		t.Errorf("the document is\n%s\nwant the version 1.2.3, 5 commits and one skipped, that had no directory shop", printed)
	}
}

func TestASeriesThatCannotBeMadeSaysWhyInALine(t *testing.T) {
	root, alone := movingShop(t), projectOf(t, shop)
	empty := t.TempDir()
	git(t, empty, "init", "--quiet", "--initial-branch=main")
	left := temporary(t)
	real, err := filepath.EvalSymlinks(alone)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "new", "go.mod"), "module example.com/new\n")
	const joins = "; to ask for up to that number of commits, join it to the flag: --history="
	later := present.AddDate(1, 0, 0)
	for _, test := range []struct {
		args []string
		at   time.Time
		says string
	}{
		{[]string{"--history", alone}, present, real + " is not inside a git repository"},
		{[]string{"--history", empty}, present, "the repository has no commit"},
		{[]string{"--history", "shop"}, later, "the repository has no commit in the last 6 months; the last one is of 2026-08-30"},
		{[]string{"--history", "--json", "shop", "--git-months=1"}, later, "the repository has no commit in the last month; the last one is of 2026-08-30"},
		{[]string{"--history", "new"}, present, "none of the commits of the window could be analyzed; at the last one, "},
		{[]string{"--history", "missing"}, present, "the path does not exist: missing"},
		{[]string{"--history", "8"}, present, "the path does not exist: 8" + joins + "8"},
		{[]string{"--history", "0"}, present, "the path does not exist: 0"},
		{[]string{"--history=2", "8"}, present, "the path does not exist: 8"},
		{[]string{"8"}, present, "the path does not exist: 8"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, test.at, &stdout, &stderr)

		said, isLine := strings.CutSuffix(strings.TrimPrefix(stderr.String(), "golang-coupling: "), "\n")
		isWhole := said == test.says || strings.HasSuffix(test.says, ", ") && strings.HasPrefix(said, test.says) && strings.HasSuffix(said, ", the directory new did not exist")
		if status != 1 || stdout.Len() != 0 || !isLine || !isWhole {
			t.Errorf("golang-coupling %v exited %d, printed %q and says %q; want 1, nothing and %q", test.args, status, stdout.String(), stderr.String(), test.says)
		}
		wantEmpty(t, left)
	}
}

func TestOnlyATerminalIsToldWhereTheSeriesIs(t *testing.T) {
	var shown strings.Builder
	line := &progress{to: &shown}
	moment := analysis.Moment{Commit: churn.Commit{Name: "0123456789abcdef", Date: present}}

	line.at(9, 12, moment)
	line.at(10, 12, moment)
	line.end()

	const first, second = "\rgolang-coupling: analyzing commit  9 of 12, 0123456789ab of 2026-08-31", "\rgolang-coupling: analyzing commit 10 of 12, 0123456789ab of 2026-08-31"
	if want := first + second + "\r" + strings.Repeat(" ", len(second)-1) + "\r"; shown.String() != want {
		t.Errorf("the progress is %q, want %q", shown.String(), want)
	}
	file, err := os.Create(filepath.Join(t.TempDir(), "errors.txt"))
	if err != nil {
		t.Fatal(err)
	}
	newProgress(file).at(1, 2, moment)
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if written, err := os.ReadFile(file.Name()); err != nil || len(written) != 0 {
		t.Errorf("a file got %q (error %v), want nothing", written, err)
	}
}
