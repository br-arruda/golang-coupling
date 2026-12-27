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

// rulesOfAll has a rule about every package, and a decision that covers each issue.
const rulesOfAll = "version = 1\n\n[[rules]]\nid = \"all\"\npackages = ['**']\ndescription = \"One\"\n\n" +
	"[[decisions]]\nid = \"all\"\npackages = ['**']\nreason = \"We accept every issue\"\nreview_on = [\"changed\", \"new-issue\", \"worsened-issue\"]\n"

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
		"--changed-since HEAD":         "\nRule cents: A price is in cents\n  Touched by the change:\n    - ./store\n  The other packages of the rule:\n    - ./web\n  Which check would catch a break of this rule?",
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

// A shop has a change with a new issue, which the decision about its packages does not hide: it is told where the issues are, and the decision
// comes back for it. The same decisions are in the three outputs of a review.
func TestADecisionComesBackForANewIssueAndExcusesNone(t *testing.T) {
	root := changedShop(t)
	write(t, filepath.Join(root, ".coupling-context.toml"), rulesOfAll)

	printed := succeed(t, "--changed-since", "v1", root)

	_, issues, _ := strings.Cut(printed, "New, with a package that changed:\n")
	issue, _, _ := strings.Cut(strings.TrimSpace(issues), "\n")
	if issue = strings.TrimPrefix(issue, "- "); !strings.HasPrefix(issue, "[High] ") || !strings.Contains(printed, "\nTo review: all\n  Reason: We accept every issue\n") ||
		!strings.Contains(printed, "    - new-issue: "+issue+"\n") {
		t.Errorf("the review is\n%s\nwant the decision back for the issue %q", printed, issue)
	}
	whole := fieldsOf(t, succeed(t, "--json", "--changed-since", "v1", root))
	agent := agentOf(t, "--changed-since", "v1", root)
	want := at(t, whole, "issues", "new_issues", 0, "id")
	ofWhole := at(t, whole, "decisions", "decisions", 0, "came_back_by", 1, "issues", 0, "id")
	if ofAgent := at(t, agent, "decisions", "decisions", "entries", 0, "came_back_by", "entries", 1, "issues", "entries", 0, "id"); ofWhole != want || ofAgent != want {
		t.Errorf("the decision came back for the issue %v in one document and %v in the other, want %v", ofWhole, ofAgent, want)
	}
}

// Both sentences are right, as nothing that is judged reads this file, and one says why the other is no contradiction.
func TestAChangeOfTheFileOfRulesAloneSaysThatNoAnalysisReadsIt(t *testing.T) {
	const same = "nothing that the analysis reads changed since"
	root := changedShop(t)
	file := filepath.Join(root, ".coupling-context.toml")
	write(t, file, rulesOfAll)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "rules")

	write(t, file, strings.ReplaceAll(rulesOfAll, "all", "every"))
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), same, "\nThe file of the rules, which no analysis reads, changed in this change: the rules are those of now.\n",
		"\nThe file of the decisions, which no analysis reads, changed in this change: the decisions are those of now.\n")

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), same,
		"\nThis change removed .coupling-context.toml, which no analysis reads and which may have declared rules, decisions and owners: none of it was read.\n")
}

// Generated code is what packages share by a rule of a wire format, and no declaration of it is compared.
func TestARuleIsToldOfGeneratedCodeThatChangedInAListOfItsOwn(t *testing.T) {
	root := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n\nfunc Serve() {}\n", "store/store.go": "package store\n",
		"pb/p.go":                "// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage pb\n\ntype Msg struct {\n\tName  string\n\tCents int\n}\n",
		".coupling-context.toml": "version = 1\n\n[[rules]]\nid = \"wire\"\npackages = [\"pb\", \"web\"]\ndescription = \"A price on the wire is in cents\"\nverification = [\"go test ./web\"]\n",
	})
	write(t, filepath.Join(root, "pb", "p.go"), "// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage pb\n\ntype Msg struct {\n\tName  string\n\tCents float64\n}\n")
	const want = `
Rule wire: A price on the wire is in cents
  Changed, and what changed was not compared:
    - ./pb, for 1 generated file: pb/p.go
  The other packages of the rule:
    - ./web
  What the file names to verify it:
    - go test ./web
`
	if printed := succeed(t, "--changed-since", "HEAD", root); !strings.Contains(printed, want) {
		t.Errorf("the review is\n%s\nwant in it\n%s", printed, want)
	}

	rule := at(t, agentOf(t, "--changed-since", "HEAD", root), "declared", "rules", "entries", 0)

	if got := fmt.Sprint(at(t, rule, "touched_by", "entries"), at(t, rule, "not_compared", "entries"), at(t, rule, "other_packages", "entries")); got != "[] [map[directory:pb files:map[cut:0 entries:[pb/p.go]] reason:generated]] [web]" {
		t.Errorf("the rule has %s, want the generated package apart", got)
	}
}

func TestTheFileOfContextIsReadInPlaceOfTheNearestAndIsInTheCommandsThatReviewAgain(t *testing.T) {
	root := ruledShop(t, rulesOfShop)
	write(t, filepath.Join(root, "mine.toml"), strings.Replace(rulesOfShop, `"cents"`, `"mine"`, 1))
	git(t, root, "checkout", "--quiet", "-b", "apart", "HEAD~1")
	git(t, root, "commit", "--quiet", "--allow-empty", "--message", "apart")
	t.Chdir(root)

	printed := succeed(t, "--changed-since", "main", "--context", "mine.toml")

	for _, want := range []string{"\nRule mine: A price is in cents\n", " --context mine.toml\n", "  golang-coupling --check --baseline main\n"} {
		if !strings.Contains(printed, want) {
			t.Errorf("the review is\n%s\nwant in it %q", printed, want)
		}
	}
	_, line, _ := strings.Cut(printed, "\n  golang-coupling --changed-since ")
	line, _, _ = strings.Cut(line, "\n")
	if again := succeed(t, append([]string{"--changed-since"}, strings.Fields(line)...)...); !strings.Contains(again, "\nRule mine: A price is in cents\n") {
		t.Errorf("the command that is shown prints\n%s\nwant the same file read", again)
	}
	if strings.Contains(printed, "\nRule cents: ") {
		t.Errorf("the review is\n%s\nwant only the rules of the file that was named", printed)
	}
}

// What a person declares for who changes the project is judged by nothing: every output that judges has the same bytes with the files of the
// rules and of the owners, without them, and with ones that cannot be read. The shop has issues, and the rule is about each of its packages.
func TestAFileOfRulesAndDecisionsChangesNoScoreNoSeverityAndNoGrade(t *testing.T) {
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
	owners := filepath.Join(root, "CODEOWNERS")
	for _, each := range []struct{ context, owners string }{
		{rulesOfAll, ""}, {"version = 9\n", ""}, {rulesOfAll + ownersOfWeb, "* @all\nrates/ @rates\n"}, {"", "!* @all\n[ab] @b\n"}, {"", strings.Repeat("#", 3<<20+1)},
	} {
		write(t, owners, each.owners)
		for flags, got := range outputsWith(each.context) {
			if got != without[flags] {
				t.Errorf("golang-coupling %s prints with the files\n%s\n%.99s\n%s\nand without them\n%s", flags, each.context, each.owners, got, without[flags])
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
	write(t, file, rulesOfAll+ownersOfWeb)
	for flags, parts := range map[string][]string{
		"--json --changed-since v1":      {"issues", "found_in_code", "test_candidates"},
		"--agent --changed-since v1":     {"issues", "changed_packages", "test_candidates"},
		"--agent --focus rates":          {"issues", "focus", "test_candidates"},
		"--agent --focus rates --no-git": {"issues", "focus", "test_candidates"},
	} {
		without := fieldsOf(t, succeed(t, append(strings.Fields(flags), root)...))
		with := fieldsOf(t, succeed(t, append(strings.Fields(flags), "--context", file, root)...))

		if told := fmt.Sprint(with["owners"]); !strings.Contains(told, "context_file:rules.toml") || !strings.Contains(fmt.Sprint(without["owners"]), "no-file") {
			t.Errorf("%s has the owners\n%s\nwith the file, and without it %v", flags, told, without["owners"])
		}
		for _, name := range []string{"found_in_code", "changed_packages", "focus"} { // the owners of each name are beside it
			withoutOwners(with[name])
		}
		for _, part := range []string{"declared", "decisions"} {
			if told := fmt.Sprint(with[part]); !strings.Contains(told, "id:all") || without[part] != nil {
				t.Errorf("%s has in %s\n%s\nwith the file, and without it %v", flags, part, told, without[part])
			}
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

	if code != 0 || said != "" || !strings.Contains(printed, "\nDeclared Rules:\nNone of mine selects a package that changed, its tests and its comments aside.\n") {
		t.Errorf("the review exits with %d and prints\n%s%s\nwant the file read, whose patterns start elsewhere", code, printed, said)
	}
	if err := <-written; err != nil {
		t.Error(err)
	}
}
