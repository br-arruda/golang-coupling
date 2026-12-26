package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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

// What a person declares for who changes the project is judged by nothing: every output that judges has the same bytes with the file,
// without it, and with one that cannot be read. The shop has issues, and the rule is about each of its packages.
func TestAFileOfRulesChangesNoScoreNoSeverityAndNoGrade(t *testing.T) {
	root := changedShop(t)
	file := filepath.Join(root, ".coupling-context.toml")
	outputsWith := func(content string) map[string]string {
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if content != "" {
			write(t, file, content)
		}
		all := map[string]string{}
		for _, flags := range []string{
			"", "--summary", "--json", "--ai", "--all", "--hotspots", "--impact rates", "--deps", "--trace Current", "--history=1", "--check",
			"--check --min-grade A --fail-on low", "--baseline v1", "--json --baseline v1", "--check --baseline v1", "--check --baseline v1 --fail-on low",
		} {
			var stdout, stderr strings.Builder
			code := run(append(strings.Fields(flags), root), present, &stdout, &stderr)
			all[flags] = fmt.Sprint(code, "\n", stdout.String(), stderr.String())
		}
		return all
	}

	without := outputsWith("")
	for _, content := range []string{"version = 1\n\n[[rules]]\nid = \"all\"\npackages = ['**']\ndescription = \"One\"\n", "version = 9\n"} {
		for flags, got := range outputsWith(content) {
			if got != without[flags] {
				t.Errorf("golang-coupling %s prints with the file\n%s\n%s\nand without it\n%s", flags, content, got, without[flags])
			}
		}
	}
	if report := without[""]; !strings.Contains(report, "**High Afferent Coupling**") || !strings.HasPrefix(without["--check --baseline v1"], fmt.Sprint(exitNotPassed)) {
		t.Errorf("the report is\n%s\nwant issues, as with none there is nothing that the file could change", report)
	}
}

// A review, which does tell the rules, has the same issues, the same places in the code and the same tests with them and without.
func TestAReviewFindsTheSameInTheCodeWithRulesAndWithout(t *testing.T) {
	root := changedShop(t)
	file := filepath.Join(root, "rules.toml") // which is there both times, and is read once
	write(t, file, "version = 1\n\n[[rules]]\nid = \"all\"\npackages = ['**']\ndescription = \"One\"\n")
	for flags, parts := range map[string][]string{
		"--json --changed-since v1":      {"issues", "found_in_code", "test_candidates"},
		"--agent --changed-since v1":     {"issues", "changed_packages", "test_candidates"},
		"--agent --focus rates":          {"issues", "focus", "test_candidates"},
		"--agent --focus rates --no-git": {"issues", "focus", "test_candidates"},
	} {
		without := fieldsOf(t, succeed(t, append(strings.Fields(flags), root)...))
		with := fieldsOf(t, succeed(t, append(strings.Fields(flags), "--context", file, root)...))

		if rules := fmt.Sprint(with["declared"]); !strings.Contains(rules, "id:all") || without["declared"] != nil {
			t.Errorf("%s has the rules\n%s\nwith the file, and without it %v", flags, rules, without["declared"])
		}
		for _, part := range parts {
			if with[part] == nil || !reflect.DeepEqual(with[part], without[part]) {
				t.Errorf("%s has in %s with the file\n%v\nand without it\n%v", flags, part, with[part], without[part])
			}
		}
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
