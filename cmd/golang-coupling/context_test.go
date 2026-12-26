package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rulesOfShop = "version = 1\n\n[[rules]]\nid = \"cents\"\npackages = ['store', 'web']\ndescription = \"A price is in cents\"\n"

// ruledShop is a shop with a change that touches the rule, which the file declares.
func ruledShop(t *testing.T, content string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(soundShop(t)) // as the errors name the file, on a system whose temporary directory is a link
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "store", "store.go"), "package store\n\nfunc Get() {}\n")
	write(t, filepath.Join(root, ".coupling-context.toml"), content)
	return root
}

func TestTheRulesThatAChangeOrAFocusTouchesAreInEveryOutputOfAReview(t *testing.T) {
	root := ruledShop(t, rulesOfShop)
	for flags, want := range map[string]string{
		"--changed-since HEAD":         "\ncents: A price is in cents\n  Touched by the change:\n    - ./store\n  The other packages of the rule:\n    - ./web\n  Which check would catch a break of this rule?",
		"--json --changed-since HEAD":  `"id": "cents",`,
		"--agent --changed-since HEAD": `"id": "cents",`,
		"--agent --focus store":        `"id": "cents",`,
	} {
		args := append(strings.Fields(flags), root)
		if printed := succeed(t, args...); !strings.Contains(printed, want) {
			t.Errorf("golang-coupling %s prints\n%s\nwant in it\n%s", flags, printed, want)
		}
	}
	document := agentOf(t, "--agent", "--focus", "store", root)
	if rule := at(t, document, "declared", "rules", "entries", 0); fmt.Sprint(at(t, rule, "touched_by", "entries"), at(t, rule, "other_packages", "entries")) != "[store] [web]" {
		t.Errorf("the rule of the package in focus is %v, want it with the other package", rule)
	}
}

func TestTheFileOfContextIsReadInPlaceOfTheNearestAndIsInTheCommandsThatReviewAgain(t *testing.T) {
	root := ruledShop(t, rulesOfShop)
	write(t, filepath.Join(root, "mine.toml"), strings.Replace(rulesOfShop, `"cents"`, `"mine"`, 1))
	git(t, root, "checkout", "--quiet", "-b", "apart", "HEAD~1")
	git(t, root, "commit", "--quiet", "--allow-empty", "--message", "apart")
	t.Chdir(root)

	printed := succeed(t, "--changed-since", "main", "--context", "mine.toml")

	for _, want := range []string{"\nmine: A price is in cents\n", " --context mine.toml\n", "  golang-coupling --check --baseline main\n"} {
		if !strings.Contains(printed, want) {
			t.Errorf("the review is\n%s\nwant in it %q", printed, want)
		}
	}
	_, line, _ := strings.Cut(printed, "\n  golang-coupling --changed-since ")
	line, _, _ = strings.Cut(line, "\n")
	if again := succeed(t, append([]string{"--changed-since"}, strings.Fields(line)...)...); !strings.Contains(again, "\nmine: A price is in cents\n") {
		t.Errorf("the command that is shown prints\n%s\nwant the same file read", again)
	}
	if strings.Contains(printed, "\ncents: ") {
		t.Errorf("the review is\n%s\nwant only the rules of the file that was named", printed)
	}
}

// What a person declares for who changes the project is judged by nothing: the same bytes come with the file, without it, and with one that
// cannot be read.
func TestAFileOfRulesChangesNoScoreNoSeverityAndNoGrade(t *testing.T) {
	root := ruledShop(t, rulesOfShop)
	file := filepath.Join(root, ".coupling-context.toml")
	judging := []string{
		"", "--summary", "--json", "--ai", "--all", "--hotspots", "--impact store", "--deps", "--trace Get", "--history=2", "--check", "--check --min-grade A --fail-on low", "--baseline HEAD~1",
		"--json --baseline HEAD~1", "--check --baseline HEAD~1",
	}
	outputs := func() map[string]string {
		all := map[string]string{}
		for _, flags := range judging {
			var stdout, stderr strings.Builder
			code := run(append(strings.Fields(flags), root), present, &stdout, &stderr)
			all[flags] = fmt.Sprint(code, "\n", stdout.String(), stderr.String())
		}
		return all
	}
	issues := func() string {
		document := agentOf(t, "--agent", "--changed-since", "HEAD~1", root)
		return fmt.Sprint(at(t, document, "issues"), at(t, document, "changed_packages"), at(t, document, "test_candidates"))
	}
	with, reviewed := outputs(), issues()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	without, reviewedWithout := outputs(), issues()
	write(t, file, "version = 9\n")
	broken := outputs()

	for _, flags := range judging {
		if with[flags] != without[flags] || broken[flags] != without[flags] {
			t.Errorf("golang-coupling %s prints with the file\n%s\nwith a broken one\n%s\nand without it\n%s", flags, with[flags], broken[flags], without[flags])
		}
	}
	if reviewed != reviewedWithout {
		t.Errorf("the review has with the file\n%s\nand without it\n%s\nwant the same issues, packages and tests", reviewed, reviewedWithout)
	}
}

func TestAFileOfRulesThatIsWrongEndsAReviewWithItsName(t *testing.T) {
	t.Parallel()
	root := ruledShop(t, "version = 9\n")
	file := filepath.Join(root, ".coupling-context.toml")
	missing := filepath.Join(root, "missing.toml")
	for _, test := range []struct{ flags, says string }{
		{"--changed-since HEAD", "the context file " + file + " has version = 9, and this command reads only version = 1"},
		{"--agent --focus store", "the context file " + file + " has version = 9, and this command reads only version = 1"},
		{"--changed-since HEAD --context " + missing, "the context file " + missing + " does not exist"},
	} {
		var stdout, stderr strings.Builder
		code := run(append(strings.Fields(test.flags), root), present, &stdout, &stderr)
		if code != exitError || stdout.Len() != 0 || stderr.String() != "golang-coupling: "+test.says+"\n" {
			t.Errorf("golang-coupling %s exits with %d and prints\n%s%s\nwant %d and %q", test.flags, code, stdout.String(), stderr.String(), exitError, test.says)
		}
	}

	pipe := pipeAt(t, root, ".coupling-context.toml")
	if code, printed, said := wantAnEnd(t, pipe, "--changed-since", "HEAD", root); code != exitError || printed != "" || !strings.Contains(said, file+" cannot be read: is not a regular file") {
		t.Errorf("with a pipe the review exits with %d and prints\n%s%s\nwant %d and its name", code, printed, said, exitError)
	}
}

func TestTheFileOfRulesThatThePersonNamesMayBeAPipe(t *testing.T) {
	t.Parallel()
	root := ruledShop(t, "version = 9\n")
	pipe := pipeAt(t, t.TempDir(), "mine")
	written := make(chan error, 1)
	go func() { written <- os.WriteFile(pipe, []byte(rulesOfShop), 0) }() // it waits for the command to open the pipe

	code, printed, said := wantAnEnd(t, pipe, "--changed-since", "HEAD", "--context", pipe, root)

	if code != 0 || said != "" || !strings.Contains(printed, "\nDeclared Rules:\nNone of mine selects a package that changed.\n") {
		t.Errorf("the review exits with %d and prints\n%s%s\nwant the file read, whose patterns start elsewhere", code, printed, said)
	}
	if err := <-written; err != nil {
		t.Error(err)
	}
}
