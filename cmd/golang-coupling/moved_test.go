package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
	"github.com/br-arruda/golang-coupling/internal/manifest"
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

// movedAndChanged gives the command another directory and, in the same change, another text to one line in five of its file: most of the
// lines are there, and too few to count what the file did where it was.
func movedAndChanged(t *testing.T, root string) {
	t.Helper()
	git(t, root, "mv", "cmd/shop", "cmd/store")
	text := large("main", 250)
	for at := range 50 {
		text = strings.Replace(text, fmt.Sprintf("func F%d() {}", at), fmt.Sprintf("func G%d() {}", at), 1)
	}
	write(t, filepath.Join(root, "cmd", "store", "commands.go"), text+"\nfunc Version29() {}\n")
}

// With nothing that declares how volatile the package is, only its commits tell, and those of before the move do not count for a file that
// may be another. The grade rises, and a person has to see that the issue is still there.
func TestAnIssueThatAMoveMadeLessSevereIsToldAsTheOneThatItWas(t *testing.T) {
	t.Parallel()
	root := largeCommand(t, "")
	movedAndChanged(t, root)
	const issue = "- [Low] (was High) God Package: ./cmd/store → 252 functions, 0 types\n"

	told, gate := succeed(t, "--baseline", "v1", root), succeed(t, "--check", "--baseline", "v1", root)
	review, document := succeed(t, "--changed-since", "v1", root), succeed(t, "--baseline", "v1", "--json", root)

	wantSaidOnce(t, told, "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n", issue)
	wantSaidOnce(t, gate, "Status: ✅ PASSED\n", issue)
	wantSaidOnce(t, review, "\n  New: 0, worsened: 0, resolved: 0, no worse than they were: 1\n", issue)
	wantSaidOnce(t, document, `"less_severe_issues": [`, `"new_issues": []`, `"resolved_issues": []`, `"area": "packages-from-elsewhere"`)
}

// The package gets another directory, its file another name and one function more, in one commit: the move is not followed, so the issue is
// Low by the move alone, and worse by its count. The gate lists no Low issue, and still has to say what this one was.
func TestAnIssueThatAMoveMadeLessSevereAndThatGrewIsToldAsTheOneThatItWas(t *testing.T) {
	t.Parallel()
	root := largeCommand(t, "")
	git(t, root, "mv", "cmd/shop", "cmd/store")
	git(t, root, "mv", "cmd/store/commands.go", "cmd/store/all.go")
	write(t, filepath.Join(root, "cmd", "store", "all.go"), large("main", 250)+"\nfunc Version29() {}\n\nfunc More() {}\n")
	git(t, root, "commit", "--quiet", "--all", "--message", "a move")
	const issue = "- [Low] (was High) God Package: ./cmd/store → 253 functions, 0 types (was 252 functions, 0 types)\n"
	const closing = "\n  None is resolved: where its package is may be all that changed, as not every commit made before a move counts for the directory that has the files now.\n"

	gate, told := succeed(t, "--check", "--baseline", "HEAD~1", root), succeed(t, "--baseline", "HEAD~1", root)
	document := succeed(t, "--baseline", "HEAD~1", "--json", root)

	wantSaidOnce(t, gate, "\nWorsened issues: 1\nWorsened with no failure: 1 below High.\nStatus: ✅ PASSED\n",
		"\nLess Severe Issues of Packages in Other Directories:\n  "+issue, closing)
	wantSaidOnce(t, told, "\n  New: 0\n  Resolved: 0\n  Worsened: 1\n  Unchanged: 0\n", issue, closing)
	wantSaidOnce(t, document, `"less_severe_issues": [`, `"new_issues": []`, `"resolved_issues": []`)
}

// The README lists the moves that are not followed. The report is silent of them, and a comparison with a revision before the move is what
// shows them, as it goes by what the packages declare.
func TestAMoveThatIsNotFollowedIsToldOnlyByTheComparison(t *testing.T) {
	t.Parallel()
	add := func(t *testing.T, root, name, text string) {
		t.Helper()
		write(t, filepath.Join(root, "cmd", "store", name), text)
	}
	whole := large("main", 250) + "\nfunc Version29() {}\n"
	for name, moves := range map[string]func(t *testing.T, root string){
		"another name beside another file": func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "mv", "cmd/shop/commands.go", "cmd/store/all.go")
			add(t, root, "all.go", "// Command store sells.\n"+whole)
		},
		"every function changed": func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "mv", "cmd/shop/commands.go", "cmd/store/commands.go")
			add(t, root, "commands.go", strings.ReplaceAll(whole, "() {}", "() { _ = 1 }"))
		},
		"split": func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "rm", "--quiet", "cmd/shop/commands.go")
			at := strings.Index(whole, "\nfunc F120()")
			add(t, root, "some.go", whole[:at])
			add(t, root, "others.go", "package main\n"+whole[at:])
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := largeCommand(t, "")
			if err := os.MkdirAll(filepath.Join(root, "cmd", "store"), 0o755); err != nil {
				t.Fatal(err)
			}
			git(t, root, "mv", "cmd/shop/main.go", "cmd/store/main.go")
			moves(t, root)
			git(t, root, "add", "--all")
			git(t, root, "commit", "--quiet", "--message", "a move")

			told, gate := succeed(t, root), succeed(t, "--check", "--baseline", "v1", root)

			if strings.Contains(told, "from another directory") || strings.Contains(told, "Files from Other Directories") || !strings.Contains(told, " B (") {
				t.Errorf("the report is\n%s\nwant the grade B and nothing of a move", told)
			}
			wantSaidOnce(t, gate, "\n  - [Low] (was High) God Package: ./cmd/store → 252 functions, 0 types\n", "1 package has its code from another directory of the baseline (./cmd/store came from ./cmd/shop)")
		})
	}
}

// With no revision to compare with, the grade is what a person sees. Where the files are the same it is the one that the project had, and
// where nothing makes that certain the move may be all that made it.
func TestEachOutputTellsWhereThePackageCameFromAndTheVolatilityWithAndWithoutThat(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		moves                       func(t *testing.T, root string)
		isCommitted                 bool
		says, closes, row, document string
		grade                       string
	}{
		{moves: onlyMoved, says: "./cmd/store, with all its 2 files from ./cmd/shop, has 30 commits (High), and would have 0 commits (Low) without them. ",
			closes: manifest.InferredMoves, row: "2 from `./cmd/shop` | High (30 commits) | Low (0 commits) | the same |", document: `"without_theirs": {`, grade: "D"},
		{moves: onlyMoved, isCommitted: true, says: "./cmd/store, with all its 2 files from ./cmd/shop, has 31 commits (High), and would have 1 commit (Low) without them. ",
			closes: manifest.InferredMoves, row: "2 from `./cmd/shop` | High (31 commits) | Low (1 commit) | the same |", document: `"without_theirs": {`, grade: "D"},
		{moves: movedAndChanged, says: "./cmd/store, with 1 of its 2 files from ./cmd/shop (1 with changes), has 1 commit (Low), and would have 30 commits (High) with them. ",
			closes: manifest.DoubtfulMoves, row: "1 from `./cmd/shop`; 1 from `./cmd/shop` (1 with changes), not counted | Low (1 commit) | Low (0 commits) | High (30 commits) |",
			document: `"with_all_of_theirs": {`, grade: "B"},
	} {
		root := largeCommand(t, "")
		test.moves(t, root)
		if test.isCommitted {
			git(t, root, "commit", "--quiet", "--message", "a move")
		}

		for _, args := range [][]string{nil, {"--summary"}, {"--check", "--min-grade", "D"}, {"--ai"}, {"--json"}, {"--hotspots"}, {"--impact", "cmd/store"}, {"--baseline", "v1"}, {"--check", "--baseline", "v1"}, {"--changed-since", "v1"}} {
			told := succeed(t, append(args, root)...)

			wantSaidOnce(t, told, test.says, test.closes)
		}
		wantSaidOnce(t, succeed(t, root), "| `./cmd/store` | 2 | "+test.row+"\n", " "+test.grade+" (from the issues)")
		for _, args := range [][]string{{"--json"}, {"--impact", "cmd/store", "--json"}} {
			wantSaidOnce(t, succeed(t, append(args, root)...), test.document, `"files_from_elsewhere": {`)
		}
	}
}

func onlyMoved(t *testing.T, root string) {
	t.Helper()
	git(t, root, "mv", "cmd/shop", "cmd/store")
}

// This is all that a person who reads only the gate learns of a whole package that moved in one commit, with no volatility declared: its High
// issue is still High, or, with much of the code changed on the way, Low by the move alone. The texts are kept whole, so that a change of
// their words is seen. To write a file again after one that is wanted, replace it with what this test shows.
func TestTheGateOnAPackageThatMovedPrintsTheTextThatIsKept(t *testing.T) {
	t.Parallel()
	for name, moves := range map[string]func(*testing.T, string){"moved-gate.golden": onlyMoved, "moved-and-changed-gate.golden": movedAndChanged} {
		want, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		root := largeCommand(t, "")
		moves(t, root)
		git(t, root, "commit", "--quiet", "--all", "--message", "a move")

		if got := succeed(t, "--check", "--baseline", "HEAD~1", root); got != string(want) {
			t.Errorf("for %s the gate printed\n%s\nwant\n%s", name, got, want)
		}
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
