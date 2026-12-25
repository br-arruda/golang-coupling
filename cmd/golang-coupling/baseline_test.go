package main

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// changedShop is a repository where the tag v1 has a strong coupling that is gone, and the files of now another one that
// is not committed. One coupling is in both, and what they are to is in a core subdomain and has one dependent more.
func changedShop(t *testing.T) string {
	t.Helper()
	const writes = "\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n"
	root := projectOf(t, shop)
	write(t, filepath.Join(root, "internal", "old", "old.go"), "package old"+writes)
	write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ncore = ['internal/rates']\n[thresholds]\nmax_dependents = 1\n")
	write(t, filepath.Join(root, "internal", "rates", "rate.go"), "package rates\n\ntype Rate int\n")
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	git(t, root, "tag", "v1")
	git(t, root, "rm", "--quiet", "-r", "internal/old")
	write(t, filepath.Join(root, "internal", "fresh", "fresh.go"), "package fresh"+writes)
	write(t, filepath.Join(root, "internal", "web", "tax", "tax.go"), "package tax\n\nimport \"example.com/shop/internal/rates\"\n\nvar Tax rates.Rate\n")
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
	t.Parallel()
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
		{[]string{"--max-dependents", "2"}, []string{"\n  New: 2\n  Resolved: 1\n  Worsened: 0\n  Unchanged: 1\n"}},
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
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"--baseline", "mian"}, "the revision mian does not exist in the repository"},
		{[]string{"--baseline", "HEAD", alone}, alone + " is not inside a git repository"},
		{[]string{"--baseline", "HEAD", "internal/fresh/..."}, "at the revision HEAD, the directory internal/fresh/... did not exist"},
		{[]string{"--baseline", "HEAD", "./docs/..."}, "at the revision HEAD, no Go package was found in ./docs/..."},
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

func TestWithABaselineTheGateFailsOnlyOnWhatIsNewOrRose(t *testing.T) {
	root := changedShop(t)
	config := func(name, content string) string {
		file := filepath.Join(root, name)
		write(t, file, content)
		return file
	}
	medium := config("medium.toml", "[volatility]\nmedium = ['internal/rates']\n")
	const blocks = "\nBlocking New/Worsened Issues:\n  - [High] Cascading Change Risk: ./internal/fresh → ./internal/rates\n" +
		"  - [High] (was Medium) High Afferent Coupling: 4 dependents (was 2) → ./internal/rates\n\nNot Analyzed (blind spots):\n"
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "one that is fresh")
	git(t, root, "tag", "v2")
	write(t, filepath.Join(root, "internal", "web", "fee", "fee.go"), "package fee\n\nimport \"example.com/shop/internal/rates\"\n\nvar Fee rates.Rate\n")
	left := temporary(t)
	for _, test := range []struct {
		args   []string
		status int
		want   []string
	}{
		{[]string{"v1"}, 1, []string{"Coupling Ratchet Gate\n", "\nBaseline: v1 (79baf0424b0f)\nGrade: D -> D\n", "\nNew issues: 1 (fail-on: High or higher)\nWorsened issues: 1\nStatus: ❌ FAILED\n" + blocks}},
		{[]string{"v1", "--fail-on", "critical"}, 0, []string{"(fail-on: Critical or higher)\n", "Status: ✅ PASSED\n\nNot Analyzed (blind spots):\n"}},
		{[]string{"v1", "-c", medium}, 0, []string{"\nNew issues: 1 (fail-on: High or higher)\n", "Status: ✅ PASSED\n"}},
		{[]string{"v1", "-c", medium, "--fail-on", "medium"}, 1, []string{"\n  - [Medium] Global Complexity: ./internal/fresh → ./internal/rates\n"}},
		{[]string{"v2"}, 0, []string{"\nNew issues: 0 (fail-on: High or higher)\nWorsened issues: 1\n" +
			"Worsened with no failure: 1 already High or higher at the baseline.\nStatus: ✅ PASSED\n\nNot Analyzed (blind spots):\n"}},
	} {
		var stdout, stderr strings.Builder

		status := run(append([]string{root, "--check", "--baseline"}, test.args...), present, &stdout, &stderr)

		if status != test.status || stderr.Len() != 0 {
			t.Errorf("golang-coupling --check --baseline %v exited %d and says %q, want %d and nothing", test.args, status, stderr.String(), test.status)
		}
		for _, want := range test.want {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("golang-coupling --check --baseline %v printed\n%s\nwant it to contain\n%s", test.args, stdout.String(), want)
			}
		}
		wantEmpty(t, left)
	}
}

func TestTheDocumentHasTheDifferenceFromTheBaseline(t *testing.T) {
	t.Parallel()
	root := changedShop(t)
	for _, want := range []string{
		`
  "diff": {
    "baseline": {
      "revision": "v1",
      "commit": "79baf0424b0f4ab1faacde6d05c3772e251b4eda"
    },
    "new_issues": [
`, `"source": "example.com/shop/internal/fresh",`, `"source_name": "./internal/fresh",`, `"source_name": "./internal/old",`,
		`"file_path": "internal/old/old.go",`, `
        "baseline": {
          "id": "2f5fdae7f00708c5",
          "issue_type": "High Afferent Coupling",
          "severity": "Medium",
          "balance_score": 0.3333,
          "count": "2 dependents"
        }
      }
    ],
    "unchanged": 1,
    "score_delta": 0.3333,
    "grade_change": {
      "baseline": "D",
      "current": "D"
    },
    "baseline_notes": []
  }
}
`,
	} {
		if printed := succeed(t, "--json", "--baseline", "v1", root); !strings.Contains(printed, want) {
			t.Errorf("golang-coupling --json --baseline v1 printed\n%s\nwant it to contain\n%s", printed, want)
		}
	}
	if printed := succeed(t, "--json", root); strings.Contains(printed, `"diff"`) {
		t.Errorf("golang-coupling --json printed a difference with no baseline:\n%s", printed)
	}
}

// The analysis of now would find no package, so the error of the revision shows that it is looked for before.
func TestTheRevisionIsLookedForBeforeTheAnalysisIsMade(t *testing.T) {
	root := projectOf(t, map[string]string{"go.mod": "module example.com/shop\n"})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "nothing yet")
	for revision, says := range map[string]string{
		"mian": "the revision mian does not exist in the repository", "main": "no Go package was found in " + root,
	} {
		var stdout, stderr strings.Builder

		status := run([]string{"--baseline", revision, root}, present, &stdout, &stderr)

		if want := "golang-coupling: " + says + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling --baseline %s exited %d, printed %q and says %q; want 1, nothing and %q", revision, status, stdout.String(), stderr.String(), want)
		}
	}
}

func TestACouplingWhoseVariableStartedToChangeIsWorsenedAndStopsTheGate(t *testing.T) {
	t.Parallel()
	root := projectOf(t, shop)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	for change := range 26 {
		write(t, filepath.Join(root, "internal", "rates", "now.go"), fmt.Sprintf("package rates\n\nvar Current = %d\n", change))
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a change")
		if change == 0 {
			git(t, root, "tag", "v1")
		}
	}
	const worsened = "- [High] (was Low) Cascading Change Risk (was Global Complexity): ./internal/web → ./internal/rates"

	printed := succeed(t, "--baseline", "v1", root)
	var gate strings.Builder
	status := run([]string{"--baseline", "v1", "--check", root}, present, &gate, io.Discard)

	if !strings.Contains(printed, "\n  New: 0\n  Resolved: 0\n  Worsened: 1\n") || !strings.Contains(printed, "\nWorsened Issues:\n  "+worsened) {
		t.Errorf("the comparison is\n%s\nwant only one issue in it, worsened:\n%s", printed, worsened)
	}
	if status != 1 || !strings.Contains(gate.String(), "\nBlocking New/Worsened Issues:\n  "+worsened) {
		t.Errorf("the gate exited %d and printed\n%s\nwant 1 and, among what blocks,\n%s", status, gate.String(), worsened)
	}
}

func TestTheGatePassesOnGeneratedCodeThatGitIgnoresUntilAChangeWritesInIt(t *testing.T) {
	const writes = "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen.X = 1 }\n"
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": writes, ".gitignore": "/gen/\n", ".coupling.toml": "[subdomains]\ncore = ['gen']\n",
	})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(root, "gen", "gen.go"), "package gen\n\nvar X int\n") // as a step of the pipeline does
	gate := func() (int, string) {
		var stdout strings.Builder
		status := run([]string{"--check", "--baseline", "HEAD", root}, present, &stdout, io.Discard)
		return status, stdout.String()
	}

	const note = "\nNotes of the baseline:\n  - 1 file that no revision has was taken as unchanged, with what the checkout has now, " +
		"so what changed in such a file is not told: 1 that git ignores (gen/gen.go).\n"
	if status, printed := gate(); status != 0 || !strings.Contains(printed, "\nNew issues: 0 ") || !strings.Contains(printed, note) {
		t.Errorf("with no change the gate exited %d and printed\n%s\nwant 0, no new issue and\n%s", status, printed, note)
	}
	write(t, filepath.Join(root, "api", "api.go"), strings.Replace(writes, "package web", "package api", 1))
	const blocks = "\nBlocking New/Worsened Issues:\n  - [High] Cascading Change Risk: ./api → ./gen\n\n"
	if status, printed := gate(); status != 1 || !strings.Contains(printed, blocks) {
		t.Errorf("with a new coupling the gate exited %d and printed\n%s\nwant 1 and\n%s", status, printed, blocks)
	}
}

// Two examples declare the same module path, both moved and every file of both was edited: nothing tells which is which.
func TestIssuesOfAModuleThatNobodyKnowsWhichItWasAreNotComparedAndFailNoGate(t *testing.T) {
	t.Parallel()
	example := func(directory, edit, code string) map[string]string {
		return map[string]string{
			directory + "/go.mod":     "module example\n",
			directory + "/web/web.go": "package web\n\nimport \"example/gen\"\n\nfunc Set() { " + code + " }\n" + edit,
		}
	}
	files := map[string]string{"go.mod": "module ex.com/m\n", "m.go": "package m\n", ".gitignore": "gen/\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n"}
	maps.Copy(files, example("one", "", "gen.A = 1"))
	maps.Copy(files, example("two", "", "gen.B = 1"))
	root := projectOf(t, files)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	for from, to := range map[string]string{"one": "demo/one", "two": "demo/two"} {
		if err := os.MkdirAll(filepath.Join(root, "demo"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(root, from), filepath.Join(root, filepath.FromSlash(to))); err != nil {
			t.Fatal(err)
		}
	}
	files = example("demo/one", "\n// Edited.\n", "gen.A = 1")
	maps.Copy(files, example("demo/two", "\n// Edited.\n", "gen.B = 1"))
	files["demo/one/gen/gen.go"], files["demo/two/gen/gen.go"] = "package gen\n\nvar A int\n", "package gen\n\nvar B int\n"
	for file, content := range files {
		write(t, filepath.Join(root, filepath.FromSlash(file)), content)
	}
	const note = "2 files that no revision has (demo/one/gen/gen.go, demo/two/gen/gen.go) are of a module, or import one, that may have been more than one of the revision, " +
		"or in the place of another one, so their couplings there are not compared: an issue about them is told apart, and fails no gate."

	gate, text, document := succeed(t, "--check", "--baseline", "HEAD", root), succeed(t, "--baseline", "HEAD", root), succeed(t, "--baseline", "HEAD", "--json", root)

	wantSaidOnce(t, gate, "New issues: 0 ", "Not compared issues: 2, which do not fail the gate: see the notes of the baseline.\n", "PASSED", note)
	wantSaidOnce(t, text, "  New: 0\n", "  Not compared: 2\n", "Issues Not Compared:\n  - [High] Cascading Change Risk: ./demo/one/web → ./demo/one/gen\n", "  - [High] Cascading Change Risk: ./demo/two/web → ./demo/two/gen\n", note)
	wantSaidOnce(t, document, `"not_compared_issues": [`, `"new_issues": []`, note)
	review, reviewed := succeed(t, "--changed-since", "HEAD", root), succeed(t, "--changed-since", "HEAD", "--json", root)
	wantSaidOnce(t, review, "  New: 0, worsened: 0, resolved: 0, no worse than they were: 0, not compared: 2\n", "  Not compared, as nobody knows what they were at HEAD:\n    - [High] Cascading Change Risk: ",
		"so their uses of other packages are not told of the revision, and their couplings there are not compared: an issue about them is told apart.")
	wantSaidOnce(t, reviewed, `"not_compared_issues": [`, `"new_issues": []`)
	issues := at(t, agentOf(t, "--changed-since", "HEAD", root), "issues")
	told := at(t, issues, "not_compared", "entries", 0).(map[string]any)
	if _, isTold := told["has_changed_package"]; len(at(t, issues, "new", "entries").([]any)) != 0 || told["issue_type"] != "Cascading Change Risk" || isTold {
		t.Errorf("the issues for an agent are %v, want one that is not compared, of which it is not said whether a package changed, and none that is new", issues)
	}
}

// The code of the revision used a name that the generated code of now does not have, in the same place.
func TestAnIssueThroughAGeneratedNameThatChangedIsNotComparedInAReviewEither(t *testing.T) {
	writing := func(name string) string {
		return "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Set() { gen." + name + " = 1 }\n"
	}
	root := projectOf(t, map[string]string{"go.mod": "module ex.com/m\n", "web/web.go": writing("A"), ".gitignore": "gen/\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n"})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	write(t, filepath.Join(root, "web", "web.go"), writing("B"))
	write(t, filepath.Join(root, "gen", "gen.go"), "package gen\n\nvar B int\n")
	const note = "It may do more than read those of 1 package (./gen), as write one, give its address away or convert to it, so its couplings there are not compared: "

	wantSaidOnce(t, succeed(t, "--check", "--baseline", "HEAD", root), "Not compared issues: 1, ", note)
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), ", not compared: 1\n", "  Not compared, as nobody knows what they were at HEAD:\n", note)
	document := agentOf(t, "--changed-since", "HEAD", root)
	issue := at(t, document, "issues", "not_compared", "entries", 0).(map[string]any)
	if cut := at(t, document, "issues", "not_compared", "cut"); issue["severity"] != "High" || issue["target"] != "./gen" || cut != 0.0 {
		t.Errorf("not compared for an agent is %v with %v cut, want the issue of ./gen and none", issue, cut)
	}
	if _, isTold := issue["has_changed_package"]; isTold || len(at(t, document, "issues", "new", "entries").([]any)) != 0 {
		t.Errorf("%v says whether a package changed, or is told as new", issue)
	}
	wantSaidOnce(t, string(marshalled(t, at(t, document, "not_analyzed", "notes_of_revision"))), strings.ReplaceAll(note, "./gen", `\"./gen\"`))
}

// The change makes the package that has the issue test support, by a parameter that nobody uses. The issue is told, and not as resolved.
func TestAnIssueOfAPackageThatIsTestSupportNowIsNotToldAsResolved(t *testing.T) {
	const store = "package store\n\nimport \"ex.com/m/hub\"\n\nfunc Save() { hub.X = 1 }\n"
	root := projectOf(t, map[string]string{"go.mod": "module ex.com/m\n", "hub/hub.go": "package hub\n\nvar X int\n", "store/store.go": store, ".coupling.toml": "[subdomains]\ncore = ['**']\n"})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	write(t, filepath.Join(root, "store", "store.go"), "package store\n\nimport (\n\t\"testing\"\n\n\t\"ex.com/m/hub\"\n)\n\nfunc Save() { hub.X = 1 }\n\nfunc open(testing.TB) {}\n")
	const issue = "[High] Cascading Change Risk: ./store → ./hub\n"

	wantSaidOnce(t, succeed(t, "--check", "--baseline", "HEAD", root),
		"\nIssues of test support now: 1, which are not resolved and do not fail the gate: the grade no longer counts them.\nStatus: ✅ PASSED\n",
		"\nIssues Not Resolved, as What They Rest On Is Test Support Now:\n  - "+issue)
	wantSaidOnce(t, succeed(t, "--baseline", "HEAD", root), "  Resolved: 0\n", "  Of test support now: 1\n", "Resolved Issues:\n  (none)\n",
		"\nIssues Not Resolved, as What They Rest On Is Test Support Now:\n  - "+issue)
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), "resolved: 0, no worse than they were: 0, of test support now: 1\n",
		"  Not resolved, as what they rest on is test support now and was not at HEAD:\n    - "+issue)
	for _, flag := range []string{"--baseline", "--changed-since"} {
		wantSaidOnce(t, succeed(t, flag, "HEAD", "--json", root), `"resolved_issues": []`, `"test_support_issues": [`)
	}
	told := at(t, agentOf(t, "--changed-since", "HEAD", root), "issues")
	if len(at(t, told, "resolved", "entries").([]any)) != 0 || at(t, told, "of_test_support", "entries", 0, "issue_type") != "Cascading Change Risk" {
		t.Errorf("the issues for an agent are %v, want one of test support and none that is resolved", told)
	}
}

// The change gives a package the sign of test support, and another module of the project has one with the same import path.
func TestAPackageThatSharesItsPathStaysInTheProductWithItsIssues(t *testing.T) {
	t.Parallel()
	const helper = "package helper\n\nimport (\n\t\"testing\"\n\n\t\"m/deep/x/state\"\n)\n\nvar _ testing.TB\n\nfunc Set(%s) { state.V = 1 }\n"
	for _, twin := range []string{"0", "z"} { // before and after the other one
		root := projectOf(t, map[string]string{"a/go.mod": "module m\n", "a/deep/x/state/state.go": "package state\n\nvar V int\n", "a/zz/yy/helper/helper.go": fmt.Sprintf(helper, ""),
			twin + "/go.mod": "module m\n", twin + "/zz/yy/helper/helper.go": "package helper\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n"})
		git(t, root, "init", "--quiet", "--initial-branch=main")
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a start")
		write(t, filepath.Join(root, "a", "zz", "yy", "helper", "helper.go"), fmt.Sprintf(helper, "testing.TB"))

		told := succeed(t, "--baseline", "HEAD", root)

		wantSaidOnce(t, told, "Grade: D -> D", "  Resolved: 0\n", "1 package (./a/zz/yy/helper) counts as code of the product, and may be test support")
		if strings.Contains(told, "Of test support now") {
			t.Errorf("beside %s, an issue is told as one of test support:\n%s", twin, told)
		}
	}
}

// What the change made the product import, or stopped to help tests, is new.
func TestAnIssueOfAPackageThatWasTestSupportIsNew(t *testing.T) {
	const store = "package store\n\nimport (\n\t\"testing\"\n\n\t\"ex.com/m/hub\"\n)\n\nfunc Save(testing.TB) { hub.X = 1 }\n"
	root := projectOf(t, map[string]string{"go.mod": "module ex.com/m\n", "hub/hub.go": "package hub\n\nvar X int\n", "store/store.go": store, ".coupling.toml": "[subdomains]\ncore = ['**']\n"})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	write(t, filepath.Join(root, "use", "use.go"), "package use\n\nimport _ \"ex.com/m/store\"\n")

	var stdout, stderr strings.Builder
	if status := run([]string{"--check", "--baseline", "HEAD", root}, present, &stdout, &stderr); status != 1 || strings.Contains(stdout.String(), "est support now") {
		t.Errorf("the gate exited %d with\n%s%s\nwant 1 and no issue of test support", status, stdout.String(), stderr.String())
	}
}

// A field that comes from outside the project is no name that the revision lacks, by whatever way a literal has it: no note tells it as
// one, and the coupling beside it is compared as any other.
func TestAFieldFromOutsideLeavesACouplingComparedAndTheGateStopped(t *testing.T) {
	t.Parallel()
	const note = "uses names that were not found there"
	for name, literal := range map[string]string{
		"with a dot import": "data.Notice{Severity: 1}", "of a type that is embedded": "Notice{Severity: 1}", "with neither": "1",
	} {
		root := projectOf(t, map[string]string{"go.mod": "module ex.com/m\n\ngo 1.27\n", "web/web.go": "package web\n\nimport (\n\t. \"ex.com/m/in/rates\"\n\n\t\"example.org/data\"\n)\n\n" +
			"var N, M any = " + literal + ", data.X\n\nfunc Do() { Current = 2 }\n"})
		git(t, root, "init", "--quiet", "--initial-branch=main")
		for change := range 26 {
			write(t, filepath.Join(root, "in", "rates", "now.go"), fmt.Sprintf("package rates\n\nimport \"example.org/data\"\n\ntype Notice struct{ data.Notice }\n\nvar Current = %d\n", change))
			git(t, root, "add", "--all")
			git(t, root, "commit", "--quiet", "--message", "a change")
			if change == 0 {
				git(t, root, "tag", "v1")
			}
		}

		var stdout strings.Builder
		code := run([]string{"--check", "--baseline", "v1", root}, present, &stdout, io.Discard)

		if told := stdout.String(); code != 1 || !strings.Contains(told, "Worsened issues: 1\n") || strings.Contains(told, note) {
			t.Errorf("%s, the gate exits %d with\n%s\nwant 1 for the issue that is worse, and no note of a name that was not found", name, code, told)
		}
	}
}

// The revision only read a generated name that is gone, and the change writes a variable of the same package: the gate fails with the
// generated file ignored as with it in git.
func TestAWriteThatCameWithTheEndOfAGeneratedNameThatWasOnlyReadFailsTheGate(t *testing.T) {
	const web = "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Do() { %s }\n"
	const own = "package gen\n\nvar Own int\n"
	for name, now := range map[string]string{"a generated variable": "gen.B = 1", "a variable written by hand": "gen.Own = gen.B"} {
		for _, ignored := range []string{"*.pb.go\n", "\n"} {
			root := projectOf(t, map[string]string{"go.mod": "module ex.com/m\n", "web/web.go": fmt.Sprintf(web, "println(gen.A)"), "gen/own.go": own,
				"gen/x.pb.go": "package gen\n\nvar A int\n", ".gitignore": ignored, ".coupling.toml": "[subdomains]\ncore = ['**']\n"})
			git(t, root, "init", "--quiet", "--initial-branch=main")
			git(t, root, "add", "--all")
			git(t, root, "commit", "--quiet", "--message", "a start")
			write(t, filepath.Join(root, "web", "web.go"), fmt.Sprintf(web, now))
			write(t, filepath.Join(root, "gen", "x.pb.go"), "package gen\n\nvar B int\n")

			var stdout, stderr strings.Builder
			code := run([]string{"--check", "--baseline", "HEAD", root}, present, &stdout, &stderr)
			told := stdout.String()

			if code != 1 || !strings.Contains(told, "New issues: 1 ") || !strings.Contains(told, "→ ./gen") || strings.Contains(told, "Not compared issues") {
				t.Errorf("of %s, with %q ignored, the gate exits %d with\n%s\nwant 1, for the new issue", name, ignored, code, told)
			}
			const note = "It only reads those of 1 package (./gen), so a strong coupling there that is new or worse is told as such, unless what it wrote went through a type that was not found, "
			if strings.Contains(told, note) != (ignored != "\n") {
				t.Errorf("of %s, with %q ignored, the notes are in\n%s\nwant %q only with the file ignored", name, ignored, told, note)
			}
		}
	}
}

// The revision writes a variable, by a generated name that it only reads and that is gone. The change writes another one, of a type of the core,
// so the issue goes from Low to High: the gate fails with the generated file ignored as with it in git.
func TestAnIssueThatRisesBesideAGeneratedNameThatWasOnlyReadFailsTheGate(t *testing.T) {
	const web = "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Do() { %s }\n"
	for _, ignored := range []string{"*.pb.go\n", "\n"} {
		root := projectOf(t, map[string]string{"go.mod": "module ex.com/m\n", "web/web.go": fmt.Sprintf(web, "gen.W = gen.K"),
			"gen/kept.go": "package gen\n\nimport \"ex.com/m/lib\"\n\nvar W int\n\nvar V lib.T\n", "gen/x.pb.go": "package gen\n\nconst K = 1\n",
			"lib/lib.go": "package lib\n\ntype T struct{ F int }\n", ".gitignore": ignored, ".coupling.toml": "[subdomains]\ncore = ['lib']\nsupporting = ['gen', 'web']\n"})
		git(t, root, "init", "--quiet", "--initial-branch=main")
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a start")
		write(t, filepath.Join(root, "web", "web.go"), fmt.Sprintf(web, "gen.W = gen.J; gen.V.F = 1"))
		write(t, filepath.Join(root, "gen", "x.pb.go"), "package gen\n\nconst J = 1\n")

		var stdout, stderr strings.Builder
		code := run([]string{"--check", "--baseline", "HEAD", root}, present, &stdout, &stderr)

		if told := stdout.String(); code != 1 || !strings.Contains(told, "Worsened issues: 1\n") || strings.Contains(told, "Not compared issues") {
			t.Errorf("with %q ignored, the gate exits %d with\n%s\nwant 1, for the issue that is worse", ignored, code, told)
		}
	}
}
