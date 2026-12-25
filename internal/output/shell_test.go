package output

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// namesOfEachCharacter has each character that a command may show: alone, in front, between two others and at the end.
func namesOfEachCharacter() []string {
	names := []string{"", "$(touch pwned)", "`touch pwned`", "a'$(touch pwned)'b", "a\"$(touch pwned)\"b", "''", "\\'", "~root", "{a,b}", "a b", "é", "日本", "\u00a0", "😀"}
	for each := rune(0); each < 128; each++ {
		if name := string(each); canBeShown(name) {
			names = append(names, name, name+"a", "a"+name+"b", "a"+name)
		}
	}
	return names
}

func TestAShellGivesBackEachWordOfACommandAsItWasAndRunsNothingOfIt(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skipf("there is no sh here to give the words to: %v", err)
	}
	directory, names := t.TempDir(), namesOfEachCharacter()
	run := exec.Command(shell, "-c", `printf '%s\n' `+commandLine{arguments: names}.String())
	run.Dir = directory

	got, err := run.CombinedOutput()

	if want := strings.Join(names, "\n") + "\n"; err != nil || string(got) != want {
		t.Errorf("the shell gives (%v)\n%s\nwant\n%s", err, got, want)
	}
	if made, err := os.ReadDir(directory); err != nil || len(made) > 0 {
		t.Errorf("the shell made %v (%v), want nothing", made, err)
	}
}

func TestAWordOfACommandIsQuotedUnlessEachOfItsCharactersIsKnownToBePlain(t *testing.T) {
	for name, want := range map[string]string{
		"./store/v2.1_a-b+c@d%e=f:g,h": "./store/v2.1_a-b+c@d%e=f:g,h", "": "''", "it's": `'it'\''s'`, "e$(touch pwned)": "'e$(touch pwned)'", "a`b": "'a`b'",
		"st*r": "'st*r'", "a b": "'a b'", `a\b`: `'a\b'`, `a"b`: `'a"b'`, "~a": "'~a'", "a#b": "'a#b'", "a!b": "'a!b'", "é": "'é'", "a\nb": "'a\nb'",
	} {
		if got := forShell(name); got != want {
			t.Errorf("%q is written %s, want %s", name, got, want)
		}
	}
	const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+@%=:,"
	for each := rune(0); each < 256; each++ {
		if name := string(each); (forShell(name) == name) != strings.Contains(plain, name) {
			t.Errorf("%q is written %s, want it quoted unless it is one of %s", name, forShell(name), plain)
		}
	}
}

func TestOnlyANameThatIsReadAsItIsWrittenIsPutInACommand(t *testing.T) {
	for name, want := range map[string]bool{
		"a b": true, "日本": true, "$(a)": true, "a\nb": false, "a\rb": false, "a\tb": false, "a\x00": false, "\x1b[2K": false, "a\x7f": false, "a\u0085b": false,
		"a\u2028b": false, "a\u202eb": false, "a\u200bb": false, "a\xffb": false,
	} {
		if got := canBeShown(name); got != want {
			t.Errorf("%q can be shown in a command: %v, want %v", name, got, want)
		}
	}
}

func TestADirectoryThatNoCommandCanShowIsToldAndTheOthersKeepTheirs(t *testing.T) {
	of := reviewWith(review.Package{})
	for _, directory := range []string{"e$(touch pwned)", "a`b", "x\ny", "st*r", "plain"} {
		of.Tests.Packages = append(of.Tests.Packages, review.Candidate{Neighbour: inShop(directory), Module: ".", Changed: true})
	}
	of.Tests.Packages = append(of.Tests.Packages, review.Candidate{Neighbour: inShop("m\r/a"), Module: "m\r", Changed: true})

	expect(t, of, "  To run all of them:\n    go test './e$(touch pwned)' './a`b' './st*r' ./plain\n"+
		"  In no command, as the name of the directory has a character that cannot be written in one:\n    - \"./x\\ny\"\n    - \"./m\\r/a\"\n")
	got := onOneLine(t, written(t, ReviewJSON{Review: of}))
	for _, want := range []string{
		"\"commands\":[{\"arguments\":[\"go\",\"test\",\"./e$(touch pwned)\",\"./a`b\",\"./st*r\",\"./plain\"]}]",
		`"directory":"x\ny"},"is_changed":true,"uses_changed_names":[],"tests_import_changed_packages":[],"is_in_commands":false}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}

func TestThePathAndTheRevisionOfACommandAreWrittenAsTheOtherWords(t *testing.T) {
	of := reviewWithIssues()
	of.Path, of.Revision = "../it's $HOME", "v1;ls"
	expect(t, of, "\n    golang-coupling --check --baseline 'v1;ls' '../it'\\''s $HOME'\n")
	of.Path = "-x"
	expect(t, of, "\n    golang-coupling --check --baseline 'v1;ls' ./-x\n")

	of.Path = "a\nb"
	of.Parted = &review.Parted{At: commitOfReview}
	of.Tests.Packages = []review.Candidate{{Neighbour: inShop("store"), Module: ".", Changed: true}}
	const none = "No command is shown, as the path \"a\\nb\" has a character that cannot be written in one."
	expect(t, of, "To review only what was done since then:\n  "+none+"\n")
	expect(t, of, "For a gate on what is new or rose in severity:\n    "+none+"\n")
	expect(t, of, "  In no command, as the name of the directory has a character that cannot be written in one:\n    - \"a\\nb/store\"\n")
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"gate_command":null}`) || !strings.Contains(got, `"commands":[]`) {
		t.Errorf("the document is\n%s\nwant no command", got)
	}
}
