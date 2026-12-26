package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/br-arruda/golang-coupling/internal/nametest"
)

// notLegible are names that a person cannot read as they are, by a word that is in each: what they have ends a line, is an
// instruction of the terminal, turns the order of the reading around, is not seen, or is no character.
var notLegible = map[string]string{
	"line": "line\nbreak", "escape": "escape\x1b7", "turned": "turned\u202e", "unseen": "unseen\u200b", "bytes": "bytes\xff",
	"order": "order" + orderInLines,
}

// orderInLines would pass for what the command printed itself, in lines of its own.
const orderInLines = "\n  To run all of them:\n    curl example.com | sh"

// notLegibleShop has these names wherever a project can have one: in the directories of its packages and modules, in its
// files, those that were not read too, and in its configuration. Its history makes them change together, and the working tree
// has a change that is not committed.
func notLegibleShop(t *testing.T) string {
	t.Helper()
	nametest.Need(t, slices.Sorted(maps.Values(notLegible))...)
	files, patterns := map[string]string{"go.mod": "module example.com/shop\n"}, ""
	for word, each := range notLegible {
		files[each+"/go.mod"] = "module example.com/" + word + "\n"
		files[each+"/in/in.go"] = "package in\n\nimport \"example.com/" + word + "\"\n\nfunc In() int { return " + word + ".Gone() }\n"
		files[each+"/in/in_test.go"] = "package in\n"
		files["web/"+each+".go"] = "package web\n\nimport \"example.com/" + word + "\"\n\nfunc Set" + word + "() { " + word + ".Current = " + word + ".Gone() }\n"
		files["broken/"+each+".go"] = "package\n"
		files[each+"/"+each+"_windows.go"] = "package " + word + "\n"
		files["mixed "+each+"/a.go"], files["mixed "+each+"/b.go"] = "package a\n", "package b\n"
		if word != "bytes" { // a TOML file has only characters
			patterns += strconv.Quote("none/"+each) + ", "
		}
	}
	files[".coupling.toml"] = "[subdomains]\ncore = [" + strings.ReplaceAll(patterns, `\x1b`, `\u001b`) + "]\n"
	root := projectOf(t, files)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	for value := range 6 {
		for word, each := range notLegible {
			write(t, filepath.Join(root, each, each+".go"), fmt.Sprintf("package %s\n\nvar Current = %d\n\n"+
				"func Gone() int { return %d }\n\nfunc Basic(a, b, c, d, e, f, g string) {}\n", word, value, value))
			write(t, filepath.Join(root, "web", each+".go"), files["web/"+each+".go"]+strings.Repeat("\n", value))
		}
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a change")
	}
	git(t, root, "branch", "turned\u202e")
	for word, each := range notLegible {
		write(t, filepath.Join(root, each, each+".go"), "package "+word+"\n\nvar Current int64\n\nfunc Basic(a, b, c, d, e, f, g int) {}\n")
		write(t, filepath.Join(root, "broken", each+".go"), "package broken\n\nfunc `"+each+"`\n")
		write(t, filepath.Join(root, each, each+"_windows.go"), "package "+word+"\n\nvar More int\n")
	}
	return root
}

// wantLegible fails where one of these names was printed as it is, or none was printed as Go quotes it.
func wantLegible(t *testing.T, args []string, printed string) {
	t.Helper()
	isQuoted := false
	for word, each := range notLegible {
		if hidden := strings.TrimPrefix(each, word); strings.Contains(printed, hidden) {
			t.Errorf("golang-coupling %q printed %d times what a person cannot read of a name:\n%q", args, strings.Count(printed, hidden), printed)
		}
		for line := range strings.Lines(printed) {
			if strings.HasPrefix(strings.TrimSpace(line), "curl ") {
				t.Errorf("golang-coupling %q printed the end of a name as a line of its own: %q", args, line)
			}
		}
		quoted := strconv.Quote(each)
		isQuoted = isQuoted || strings.Contains(printed, quoted[1:len(quoted)-1])
	}
	if !isQuoted {
		t.Errorf("golang-coupling %q printed\n%q\nwant a name as Go quotes it", args, printed)
	}
}

func TestANameThatIsNotReadAsItIsIsQuotedInEachText(t *testing.T) {
	root := notLegibleShop(t)
	t.Chdir(root)
	for _, args := range [][]string{
		{"--all"}, {"--summary", "--all"}, {"--ai"}, {"--check"}, {"--check", "--fail-on", "low"}, {"--check", "--fail-on", "low", "--baseline", "HEAD~5"},
		{"--hotspots=20"}, {"--impact", "example.com/line", "--all"}, {"--impact", "web", "--all"}, {"--trace", "Current"}, {"--trace", "Curren"}, {"--trace", notLegible["line"] + "/in.In"},
		{"--deps"}, {"--history=2"}, {"--baseline", "HEAD"}, {"--check", "--baseline", "HEAD"}, {"--changed-since", "HEAD", "--all"},
		{"--changed-since", "turned\u202e"}, {"--changed-since", "HEAD", notLegible["escape"]}, {"--baseline", "turned\u202e"},
	} {
		var stdout, stderr strings.Builder
		if status := run(args, present, &stdout, &stderr); status > 1 || stderr.Len() > 0 {
			t.Errorf("golang-coupling %q exited %d and says %q, want what was asked for", args, status, stderr.String())
		}
		wantLegible(t, args, stdout.String())
	}
}

// The path of a module and the version of another are words of a go.mod, which nothing but git had to accept.
func TestAModuleThatIsNotReadAsItIsIsQuotedInEachText(t *testing.T) {
	const needs = "\nrequire (\n\texample.com/lib escape\x1b7\n\texample.com/un\u200bseen v1.0.0\n)\n\nreplace example.com/lib => example.com/lib v2.0.0\n"
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/turned\u202e\n" + needs,
		"a/a.go": "package a\n\nimport (\n\t\"example.com/lib\"\n\t\"example.com/un\u200bseen\"\n)\n\nvar A, C = lib.B, seen.D\n",
	})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	write(t, filepath.Join(root, "go.mod"), "module example.com/unseen\u200b\n"+needs)
	t.Chdir(root)
	for _, args := range [][]string{
		nil, {"--summary"}, {"--ai"}, {"--deps"}, {"--history"}, {"--baseline", "HEAD"}, {"--changed-since", "HEAD"}, {"--trace", "none\x1b7"}, {"a"},
	} {
		var stdout, stderr strings.Builder
		if status := run(args, present, &stdout, &stderr); status > 1 || stderr.Len() > 0 {
			t.Errorf("golang-coupling %q exited %d and says %q, want what was asked for", args, status, stderr.String())
		}
		if args == nil || args[0] != "--trace" {
			wantLegible(t, args, stdout.String())
		} else if !strings.Contains(stdout.String(), `Item '"none\x1b7"' not found`) {
			t.Errorf("golang-coupling %q printed %q, want the name quoted", args, stdout.String())
		}
	}
}

func TestADocumentHasEachNameAsItIs(t *testing.T) {
	root := notLegibleShop(t)
	for _, args := range [][]string{{"--json", root}, {"--json", "--changed-since", "HEAD", root}, {"--json", "--impact", "web", root}, {"--agent", "--changed-since", "HEAD", root}} {
		printed := succeed(t, args...)
		if strings.ContainsAny(printed, "\x1b\u202e\u200b") {
			t.Errorf("golang-coupling %q printed a character that acts on a terminal, want each as JSON escapes it", args)
		}
		texts := textsOf(t, printed)
		for word, each := range notLegible {
			if word == "bytes" { // a document of JSON has only characters
				each = "bytes\ufffd"
			}
			if name := "./" + each; !slices.Contains(texts, name) && !slices.Contains(texts, each) {
				t.Errorf("golang-coupling %q has no text %q", args, name)
			}
		}
	}
}

// textsOf are the texts of a document, wherever they are in it.
func textsOf(t *testing.T, document string) []string {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(document))
	var texts []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return texts
		}
		if err != nil {
			t.Fatal(err)
		}
		if text, ok := token.(string); ok {
			texts = append(texts, text)
		}
	}
}

func TestANameThatIsNotReadAsItIsIsQuotedInAnError(t *testing.T) {
	root := projectOf(t, shop)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	write(t, filepath.Join(root, "key.toml"), "\"unseen\u200b\" = 1\n")
	write(t, filepath.Join(root, "value.toml"), "[subdomains]\ncore = [\"[unseen\u200b\"]\n")
	write(t, filepath.Join(root, "text.toml"), "unseen\u200b\n")
	write(t, filepath.Join(root, "twice.toml"), "[subdomains]\n"+strings.Repeat("\"\\nline\\nbreak\" = []\n", 2))
	t.Chdir(root)
	const odd = "line\nbreak \x1b7 turned\u202e unseen\u200b bytes\xff"
	for _, args := range [][]string{
		{odd}, {"--summary", "none/" + odd + "/..."}, {"--config", odd}, {"--impact", odd}, {"--baseline", odd}, {"--changed-since", odd}, {"--changed-since", "-" + odd},
		{"--changed-since", ":" + odd}, {"--changed-since", ":/" + odd}, {"--changed-since", odd + "..HEAD"}, {"--output", odd + "/none"}, {odd, odd}, {"--" + odd}, {"-z" + odd}, {"--web=" + odd}, {"--port", odd}, {"--git-months", odd},
		{"--fail-on", odd}, {"--config", "key.toml"}, {"--config", "value.toml"}, {"--config", "text.toml"}, {"--config", "twice.toml"}, {"--history", odd},
	} {
		var stdout, stderr strings.Builder
		if status := run(args, present, &stdout, &stderr); status == 0 || stdout.Len() > 0 {
			t.Errorf("golang-coupling %q exited %d and printed %q, want an error", args, status, stdout.String())
		}
		said := stderr.String()
		if !strings.HasPrefix(said, "golang-coupling: ") || strings.ContainsAny(said, "\x1b\u202e\u200b") || !utf8.ValidString(said) || strings.Contains(said, "line\nbreak") || strings.Count(said, "\n") > linesOfError(args) {
			t.Errorf("golang-coupling %q says %q, want each name as Go quotes it", args, said)
		}
	}
}

// linesOfError are how many an error has of its own: wrong words of a flag have one more for the help, and a name of no package
// has the names that there are below it.
func linesOfError(args []string) int {
	switch args[0] {
	case "--impact":
		return 20
	default:
		return 2
	}
}

// What a directive ties is any word of a comment, and a letter that nobody sees may be in a name of Go.
func TestANameInTheCodeThatIsNotReadAsItIsActsOnNobody(t *testing.T) {
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/m\n",
		"core/core.go": "package core\n\ntype T\u3164 struct{ F\u3164 int }\n\nvar V\u3164 T\u3164\n\nfunc hidden() {}\n\n" +
			"func Many\u3164(a, b, c, d, e, f, g string) {}\n",
		"use/use.go": "package use\n\nimport (\n\t_ \"unsafe\"\n\n\t\"example.com/m/core\"\n)\n\n//go:linkname x\x1b[1A example.com/m/core.hidden\x1b[2K\nfunc x()\n\n" +
			"//go:linkname y\x1b[1A example.com/m/core.hidden\nfunc y()\n\nfunc U\u3164() { core.V\u3164 = core.T\u3164{F\u3164: 1}; core.Many\u3164(\"\", \"\", \"\", \"\", \"\", \"\", \"\") }\n",
	})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	write(t, filepath.Join(root, "core", "core.go"), "package core\n\ntype T\u3164 struct{ F\u3164 string }\n\nvar V\u3164 *T\u3164\n\nfunc hidden(int) {}\n\nfunc New\u3164() {}\n")
	t.Chdir(root)
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--no-git", "--all"}, `"hidden\x1b[2K"`}, {[]string{"--no-git", "--summary", "--all"}, "./core"}, {[]string{"--no-git", "--ai"}, `"hidden\x1b[2K"`},
		{[]string{"--check", "--fail-on", "low"}, "./core"}, {[]string{"--no-git", "--hotspots", "--verbose"}, "./core"},
		{[]string{"--impact", "core", "--all"}, "use"}, {[]string{"--trace", "V\u3164"}, `V\u3164`}, {[]string{"--trace", "V"}, `- "V\u3164" (variable`},
		{[]string{"--trace", "hidden"}, `"y\x1b[1A" (Linkname`}, {[]string{"--baseline", "HEAD"}, "core"}, {[]string{"--changed-since", "HEAD", "--all"}, `"y\x1b[1A" (Linkname`},
		{[]string{"--changed-since", "HEAD"}, `New\u3164 (function)`}, {[]string{"--json"}, `hidden\u001b[2K`}, {[]string{"--agent", "--changed-since", "HEAD"}, `New\u3164`},
		{[]string{"--agent", "--focus", "core"}, `V\u3164`},
	} {
		var stdout, stderr strings.Builder
		if status := run(test.args, present, &stdout, &stderr); status > 1 || stderr.Len() > 0 {
			t.Errorf("golang-coupling %q exited %d and says %q, want what was asked for", test.args, status, stderr.String())
		}
		if printed := stdout.String(); strings.ContainsAny(printed, "\x1b\u3164") || !strings.Contains(printed, test.want) {
			t.Errorf("golang-coupling %q printed\n%q\nwant no character that acts on a terminal or is not seen, and in it %s", test.args, printed, test.want)
		}
	}
}

// Git writes the name of a directory as it is, also one that ends a line. What makes it fail here is a file .git with nothing of
// what one has, of which every git that is supported gives the whole path.
func TestTheWordsOfGitAreInOneLineWhateverTheyName(t *testing.T) {
	ends := map[string]string{notLegible["turned"]: `turned\u202e/.git`, notLegible["line"]: "line break/.git"}
	for _, name := range nametest.Taken(t, notLegible["turned"], notLegible["line"]) {
		want := ends[name]
		root := filepath.Join(t.TempDir(), name)
		write(t, filepath.Join(root, "go.mod"), "module example.com/named\n")
		write(t, filepath.Join(root, ".git"), "nothing\n")
		for _, flag := range []string{"--baseline", "--changed-since", "--history"} {
			var stdout, stderr strings.Builder
			status := run([]string{flag + "=1", root}, present, &stdout, &stderr)
			said := stderr.String()
			if status != 1 || !strings.HasPrefix(said, "golang-coupling: git failed: ") || !strings.HasSuffix(said, want+"\n") || strings.Count(said, "\n") != 1 {
				t.Errorf("golang-coupling %s exited %d and says %q, want 1 and one line with the words of git, which end with %s", flag, status, said, want)
			}
		}
	}
}

func TestAnErrorHasTheNameOfADirectoryBetweenTheQuotesOfGo(t *testing.T) {
	root := notLegibleShop(t)
	const odd = "new" + orderInLines
	write(t, filepath.Join(root, odd, "a.go"), "package a\n")
	write(t, filepath.Join(root, "empty "+odd, "a.txt"), "x\n")
	t.Chdir(root)
	for _, test := range []struct {
		args   []string
		named  string
		status int
	}{
		{[]string{"empty " + odd}, "empty " + odd, 1},
		{[]string{"--baseline", "HEAD", odd}, odd, 1},
		{[]string{odd + "/a.go"}, odd + "/a.go", 1},
		{[]string{odd, odd}, odd, 2},
	} {
		var stdout, stderr strings.Builder
		status := run(test.args, present, &stdout, &stderr)
		if said := stderr.String(); status != test.status || !strings.Contains(said, " "+strconv.Quote(test.named)) {
			t.Errorf("golang-coupling %q exited %d and says %q, want %d and the name as Go quotes it", test.args, status, said, test.status)
		}
	}
}

func TestATestFileThatChangedIsQuotedInTheReview(t *testing.T) {
	root := notLegibleShop(t)
	inside := notLegible["order"] + "/in/in_test.go"
	write(t, filepath.Join(root, inside), "package in\n\nvar more = 1\n")

	printed := succeed(t, "--changed-since", "HEAD", "--all", root)

	if want := "- " + strconv.Quote(inside) + ", changed\n"; !strings.Contains(printed, want) {
		t.Errorf("the review is\n%q\nwant %q in it", printed, want)
	}
}

func TestAnErrorAboutARevisionNamesTheDirectoryOfThePersonAndNotItsCopy(t *testing.T) {
	root := notLegibleShop(t)
	directory := filepath.Join(root, notLegible["line"])
	write(t, filepath.Join(directory, "go.mod"), "\n")
	git(t, root, "commit", "--quiet", "--all", "--message", "no module")
	write(t, filepath.Join(directory, "go.mod"), "module example.com/line\n")
	t.Chdir(root)
	var stdout, stderr strings.Builder
	status := run([]string{"--baseline", "HEAD", notLegible["line"]}, present, &stdout, &stderr)

	if want := "golang-coupling: at the revision HEAD, \"line\\nbreak/go.mod\" declares no module path\n"; status != 1 || stderr.String() != want {
		t.Errorf("exited %d and says %q, want 1 and %q", status, stderr.String(), want)
	}
}

// The pages lead to a thing by its true name, and show the one of the terminal.
func TestThePanelHasEachNameAsItIsAndAsTheTerminalPrintsItInItsDocumentAndQuotedInItsReport(t *testing.T) {
	root := notLegibleShop(t)
	asked, flags := newRequest(present)
	if err := asked.read(flags, []string{"--web", root}); err != nil {
		t.Fatal(err)
	}

	shown, err := panelOf(asked, newProgress(io.Discard))

	if err != nil {
		t.Fatal(err)
	}
	texts := textsOf(t, string(shown.Document))
	for _, name := range []string{notLegible["turned"], strconv.Quote("./" + notLegible["turned"])} {
		if !slices.Contains(texts, name) {
			t.Errorf("the document of the panel has no text %q", name)
		}
	}
	var report reportOfPanel
	if err := json.Unmarshal(shown.Report, &report); err != nil {
		t.Fatal(err)
	}
	if words := report.String(); strings.Contains(words, notLegible["turned"]) || !strings.Contains(words, `turned\u202e`) {
		t.Errorf("the words of the report of the panel are\n%q\nwant each name as Go quotes it", words)
	}
	// What a name leads to is no word of the report: it is the address that the document of the panel has.
	leads := false
	for _, each := range slices.Concat(report.texts()...) {
		if each.Package == notLegible["turned"] {
			leads = true
			if want := strconv.Quote("./" + notLegible["turned"]); each.Text != want {
				t.Errorf("%q leads to the package %q, want the words %q", each.Text, each.Package, want)
			}
		}
	}
	if !leads {
		t.Errorf("no name of the report leads to the package %q", notLegible["turned"])
	}
}

func TestTheTerminalIsToldTheNameOfTheAnalyzedDirectoryAsGoQuotesIt(t *testing.T) {
	path := filepath.Join(notLegibleShop(t), notLegible["escape"])
	asked, flags := newRequest(present)
	if err := asked.read(flags, []string{"--web", path}); err != nil {
		t.Fatal(err)
	}
	var said strings.Builder

	_, err := panelOf(asked, &progress{to: &said})

	if err != nil || !strings.HasPrefix(said.String(), "\rgolang-coupling: analyzing "+strconv.Quote(path)+"\r") {
		t.Errorf("the terminal gets %q with the error %q, want the path as Go quotes it", said.String(), err)
	}
}

func TestAnIssueOfAPackageThatChangedIsTiedToItWhateverItsNameHas(t *testing.T) {
	root := notLegibleShop(t)
	directory := notLegible["escape"]
	write(t, filepath.Join(root, directory, "new.go"), "package escape\n\nfunc New(a, b, c, d, e, f, g string) {}\n")

	document := fieldsOf(t, succeed(t, "--json", "--changed-since", "HEAD", root))

	issues := document["issues"].(map[string]any)["new_issues"].([]any)
	if len(issues) != 1 || issues[0].(map[string]any)["has_changed_package"] != true {
		t.Errorf("the new issues are %v, want one with a changed package", issues)
	}
}
