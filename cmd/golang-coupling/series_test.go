package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// movingShop is a repository where the first and the last commit do not change the code of the directory shop, the second
// makes it with no module yet, and four change it. It has a file that is not committed. The tests run in it.
func movingShop(t *testing.T) string {
	t.Helper()
	root := projectOf(t, map[string]string{"README.md": "Shop.\n", ".coupling.toml": "[volatility]\nhigh = ['shop/internal/tax']\n"})
	gittest.Init(t, root)
	commit := func(daysAgo int, files map[string]string) {
		for name, content := range files {
			write(t, filepath.Join(root, "shop", filepath.FromSlash(name)), content)
		}
		at := present.AddDate(0, 0, -daysAgo)
		gitAt(t, root, at, "add", "--all")
		gitAt(t, root, at, "commit", "--quiet", "--message", "a change")
	}
	commit(170, nil)
	commit(150, map[string]string{"internal/web/web.go": "package web\n"})
	commit(120, shop)
	commit(60, map[string]string{"internal/tax/tax.go": "package tax\n\nvar Rate int\n"})
	commit(30, map[string]string{"internal/web/tax.go": "package web\n\nimport \"example.com/shop/internal/tax\"\n\nfunc Tax() { tax.Rate = 1 }\n"})
	commit(2, map[string]string{"internal/web/web.go": "package web\n"})
	commit(1, map[string]string{"README.md": "A shop.\n"})
	write(t, filepath.Join(root, "shop", "internal", "fresh", "fresh.go"), "package fresh\n")
	t.Chdir(root)
	return root
}

// To write a file again after a change that is wanted, replace it with what this test shows.
func TestTheSeriesOfASmallRepositoryIsTheOneThatIsKept(t *testing.T) {
	asks := map[string][]string{"shop-history.golden": nil, "shop-history.json": {"--json"}}
	kept := map[string]string{}
	for file := range asks {
		text, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		kept[file] = string(text)
	}
	movingShop(t)
	linkedAs(t, "1.2.3")
	left := temporary(t)
	for file, args := range asks {
		t.Run(file, func(t *testing.T) {
			for range 2 {
				if got := succeed(t, append(args, "--history=4", "shop")...); got != kept[file] {
					t.Fatalf("the series is\n%s\nwant\n%s", got, kept[file])
				}
			}
			wantEmpty(t, left)
		})
	}
}

func TestTheSeriesTakesTwelveCommitsWithNoNumberAndGoesWithTheOtherFlags(t *testing.T) {
	t.Parallel()
	files := maps.Clone(shop) // where web depends on two packages, which is too many only with --max-deps 1
	files["internal/tax/tax.go"] = "package tax\n\nfunc Of(cents int) int { return cents }\n"
	files["internal/web/tax.go"] = "package web\n\nimport \"example.com/shop/internal/tax\"\n\nfunc Tax() int { return tax.Of(1) }\n"
	root, _ := projectThatChanged(t, files, "internal/rates/now.go", "package rates\n\nvar Current = %d\n")
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	for _, test := range []struct{ args, wants []string }{
		{nil, []string{"\n12 of 26 commits of the branch in the last 6 months that changed a Go file or a go.mod, "}},
		{[]string{"--config", stable}, []string{"\n  High: 0 -> 0 (0)\n"}},
		{[]string{"--git-months", "4", "--max-deps", "1", "--blind-spots"}, []string{
			"\n12 of 26 commits of the branch in the last 4 months that changed a Go file or a go.mod, ", "\n  High: 0 -> 1 (+1)\n", "\n  Low: 2 -> 1 (-1)\n", "\n  - dynamic-connascence: "}},
	} {
		printed := succeed(t, append(test.args, "--history", root)...)

		if points := strings.Count(printed, "\n  2026-05-31  "); points != 12 {
			t.Errorf("golang-coupling --history %v printed %d points, want 12:\n%s", test.args, points, printed)
		}
		for _, want := range test.wants {
			if !strings.Contains(printed, want) {
				t.Errorf("golang-coupling --history %v printed\n%s\nwant in it %q", test.args, printed, want)
			}
		}
	}
	file := filepath.Join(t.TempDir(), "history.txt")
	if printed := succeed(t, "--history=2", "-o", file, root); printed != "" {
		t.Errorf("a series that is saved printed %q", printed)
	}
	wantOnly(t, file, succeed(t, "--history=2", root))
}

func TestASeriesThatCannotBeMadeSaysWhyInALine(t *testing.T) {
	root, alone := movingShop(t), projectOf(t, shop)
	empty := t.TempDir()
	gittest.Init(t, empty)
	left := temporary(t)
	write(t, filepath.Join(root, "new", "go.mod"), "module example.com/new\n")
	write(t, filepath.Join(root, "loose", "loose.go"), "package loose\n")
	gitAt(t, root, present, "add", "loose")
	gitAt(t, root, present, "commit", "--quiet", "--message", "code in no module")
	const joins = "; to ask for up to that number of commits, join it to the flag: --history="
	later := present.AddDate(1, 0, 0)
	for _, test := range []struct {
		args []string
		at   time.Time
		says string
	}{
		{[]string{"--history", alone}, present, alone + " is not inside a git repository"},
		{[]string{"--history", empty}, present, "the repository has no commit"},
		{[]string{"--history", "shop"}, later, "the repository has no commit in the last 6 months; the last one is of 2026-08-31"},
		{[]string{"--history", "--json", "shop", "--git-months=1"}, later, "the repository has no commit in the last month; the last one is of 2026-08-31"},
		{[]string{"--history", "new"}, present, "the repository has no commit in the last 6 months that changed a Go file or a go.mod in new, tests aside"},
		{[]string{"--history", "loose/..."}, present, "none of the commits of the window could be analyzed; at the last one, 83004b73ccb1 of 2026-08-31, the directory loose/... is not in a Go module"},
		{[]string{"--history", "missing"}, present, "the path does not exist: missing"},
		{[]string{"--history", "8"}, present, "the path does not exist: 8" + joins + "8"},
		{[]string{"--history", "0"}, present, "the path does not exist: 0"},
		{[]string{"--history=2", "8"}, present, "the path does not exist: 8"},
		{[]string{"8"}, present, "the path does not exist: 8"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, test.at, &stdout, &stderr)

		said, isLine := strings.CutSuffix(strings.TrimPrefix(stderr.String(), "golang-coupling: "), "\n")
		if status != 1 || stdout.Len() != 0 || !isLine || said != test.says {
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
