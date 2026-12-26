package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// large is the code of a package with so many functions. More than 240 make an issue that is High where the package is volatile.
func large(name string, functions int) string {
	text := "package " + name + "\n"
	for at := range functions {
		text += fmt.Sprintf("\nfunc F%d() {}\n", at)
	}
	return text
}

// largeCommand is a repository with a command of two files, with too many functions, that many commits changed, with the tag v1 at the last one.
func largeCommand(t *testing.T, configuration string) string {
	t.Helper()
	root := t.TempDir()
	gittest.Init(t, root)
	files := map[string]string{
		"go.mod": "module example.com/shop\n", "cmd/shop/main.go": "package main\n\nimport \"example.com/shop/internal/tax\"\n\nfunc main() { tax.Pay() }\n",
		"cmd/shop/commands.go": large("main", 250), "internal/tax/tax.go": "package tax\n\nfunc Pay() {}\n", ".coupling.toml": configuration,
	}
	var commits []gittest.Commit
	for day := range 30 {
		files["cmd/shop/commands.go"] = large("main", 250) + fmt.Sprintf("\nfunc Version%d() {}\n", day)
		commits = append(commits, gittest.Commit{At: present.AddDate(0, 0, day-40), Files: maps.Clone(files)})
	}
	gittest.Import(t, root, commits...)
	gittest.CheckOut(t, root)
	git(t, root, "tag", "v1")
	return root
}

func TestAPackageThatOnlyMovedKeepsItsIssues(t *testing.T) {
	t.Parallel()
	const declared = "[subdomains]\ncore = ['cmd/**']\n"
	const note = "\n  - 1 package has its code from another directory of the baseline (./cmd/store came from ./cmd/shop). "
	for _, isCommitted := range []bool{false, true} {
		root := largeCommand(t, declared)
		git(t, root, "mv", "cmd/shop", "cmd/store")
		if isCommitted {
			git(t, root, "commit", "--quiet", "--message", "a move")
		}

		told, gate := succeed(t, "--baseline", "v1", root), succeed(t, "--check", "--baseline", "v1", root)

		wantSaidOnce(t, told, "\nGrade: D -> D\n", "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n", note)
		wantSaidOnce(t, gate, "\nNew issues: 0 (fail-on: High or higher)\nWorsened issues: 0\nStatus: ✅ PASSED\n", note)
		if strings.Contains(told+gate, "Less Severe") {
			t.Errorf("committed: %t: an issue is told as less severe:\n%s\n%s", isCommitted, told, gate)
		}
	}
}

// With nothing that declares how volatile the package is, only its commits tell, and those of before the move are of the directory that it
// left. The grade rises, and a person has to see that the issue is still there.
func TestAnIssueThatAMoveMadeLessSevereIsToldAsTheOneThatItWas(t *testing.T) {
	t.Parallel()
	root := largeCommand(t, "")
	git(t, root, "mv", "cmd/shop", "cmd/store")
	const issue = "- [Low] (was High) God Package: ./cmd/store → 252 functions, 0 types\n"

	told, gate := succeed(t, "--baseline", "v1", root), succeed(t, "--check", "--baseline", "v1", root)
	review, document := succeed(t, "--changed-since", "v1", root), succeed(t, "--baseline", "v1", "--json", root)

	wantSaidOnce(t, told, "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n", issue)
	wantSaidOnce(t, gate, "Status: ✅ PASSED\n", issue)
	wantSaidOnce(t, review, "\n  New: 0, worsened: 0, resolved: 0, no worse than they were: 1\n", issue)
	wantSaidOnce(t, document, `"less_severe_issues": [`, `"new_issues": []`, `"resolved_issues": []`, `"area": "packages-from-elsewhere"`)
}

// With no revision to compare with, the grade is what a person sees, and the move may be all that made it.
func TestEachOutputTellsWhereThePackageCameFromAndTheVolatilityThatItWouldHave(t *testing.T) {
	t.Parallel()
	for _, isCommitted := range []bool{false, true} {
		root, commits, with := largeCommand(t, ""), "0 commits", 30
		git(t, root, "mv", "cmd/shop", "cmd/store")
		if isCommitted {
			git(t, root, "commit", "--quiet", "--message", "a move")
			commits, with = "1 commit", 31
		}
		says := fmt.Sprintf("./cmd/store, with all its 2 files from ./cmd/shop, has %s (Low), and would have %d commits (High). ", commits, with)

		for _, args := range [][]string{nil, {"--summary"}, {"--check"}, {"--ai"}, {"--json"}, {"--hotspots"}, {"--impact", "cmd/store"}, {"--baseline", "v1"}, {"--check", "--baseline", "v1"}, {"--changed-since", "v1"}} {
			told := succeed(t, append(args, root)...)

			wantSaidOnce(t, told, says, "Git keeps no moves: this is inferred, from the files that a commit removed and added, with the same text, but perhaps for the package clause, or with the same name and most of the lines.")
		}
		wantSaidOnce(t, succeed(t, root), fmt.Sprintf("| `./cmd/store` | 2 | 2 from `./cmd/shop` | Low (%s) | High (%d commits) |\n", commits, with))
		for _, args := range [][]string{{"--json"}, {"--impact", "cmd/store", "--json"}} {
			wantSaidOnce(t, succeed(t, append(args, root)...), fmt.Sprintf(`"commits_with_theirs": %d,`, with))
		}
	}
}

// This is all that a person who reads only the gate learns of the case that asked for the pairing: a whole package moved in one commit, with
// no volatility declared, whose High issue is Low by the move alone. The text is kept whole, so that a change of its words is seen. To write
// the file again after one that is wanted, replace it with what this test shows.
func TestTheGateOnAPackageThatMovedPrintsTheTextThatIsKept(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile(filepath.Join("testdata", "moved-gate.golden"))
	if err != nil {
		t.Fatal(err)
	}
	root := largeCommand(t, "")
	git(t, root, "mv", "cmd/shop", "cmd/store")
	git(t, root, "commit", "--quiet", "--message", "a move")

	if got := succeed(t, "--check", "--baseline", "HEAD~1", root); got != string(want) {
		t.Errorf("the gate printed\n%s\nwant\n%s", got, want)
	}
}

// A revision that has the move already is as any other: the package is where it was.
func TestAMoveBeforeTheRevisionIsNotTold(t *testing.T) {
	t.Parallel()
	root := largeCommand(t, "[subdomains]\ncore = ['cmd/**']\n")
	git(t, root, "mv", "cmd/shop", "cmd/store")
	git(t, root, "commit", "--quiet", "--message", "a move")

	told := succeed(t, "--baseline", "HEAD", root)

	wantSaidOnce(t, told, "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n")
	if strings.Contains(told, "came from") {
		t.Errorf("a move is told:\n%s", told)
	}
}
