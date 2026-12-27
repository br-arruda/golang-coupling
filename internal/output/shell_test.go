package output

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// printsItsWords is the variable that makes a program that prints the words that it was started with out of the one of these tests.
const printsItsWords = "GOLANG_COUPLING_PRINTS_ITS_WORDS"

func TestMain(m *testing.M) {
	if os.Getenv(printsItsWords) == "" {
		os.Exit(m.Run())
	}
	words, _ := json.Marshal(os.Args[1:])
	fmt.Println(string(words))
}

// namesOfEachCharacter has each character that a command may show: alone, in front, between two others and at the end.
func namesOfEachCharacter() []string {
	names := []string{"", "$(touch pwned)", "`touch pwned`", "@", "@head", "a@b", "a,b", "1.0", "x; touch pwned", "a\"$(touch pwned)\"b", `C:\Users\RUNNER~1\a b`, "~root", "{a,b}", "a b", NotAFlag("-c.toml"), NotAFlag("--%"), "é", "日本", "\u00a0", "😀"}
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

// A person on Windows is most likely to have PowerShell, which takes the quotes of a POSIX shell but not what it writes for a
// quote between them.
func TestPowerShellGivesTheSameWordsAsAPOSIXShell(t *testing.T) {
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skipf("there is no PowerShell here to give the words to: %v", err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	directory, home, names := t.TempDir(), t.TempDir(), namesOfEachCharacter()
	script := filepath.Join(home, "words.ps1")
	if err := os.WriteFile(script, []byte("& "+commandLine{arguments: append([]string{program, "of"}, names...)}.String()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script)
	run.Dir = directory
	run.Env = append(os.Environ(), printsItsWords+"=1", "HOME="+home, "XDG_CACHE_HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_DATA_HOME="+home,
		"POWERSHELL_TELEMETRY_OPTOUT=1", "POWERSHELL_UPDATECHECK=Off")

	printed, err := run.CombinedOutput()

	var got []string
	if wrong := json.Unmarshal(printed, &got); err != nil || wrong != nil || !slices.Equal(got, append([]string{"of"}, names...)) {
		t.Errorf("PowerShell gives (%v, %v)\n%s\nwant\n%q", err, wrong, printed, names)
	}
	if made, err := os.ReadDir(directory); err != nil || len(made) > 0 {
		t.Errorf("PowerShell made %v (%v), want nothing", made, err)
	}
}

// PowerShell ends a text at each of these, and what comes after it in the name would be a command.
func TestANameWithASingleQuoteOfAnyFormIsInNoCommand(t *testing.T) {
	for _, quote := range []string{"'", "\u2018", "\u2019", "\u201a", "\u201b"} {
		name := "a" + quote + "; touch pwned; echo " + quote + "b"
		of := reviewWithIssues()
		of.Path, of.Directory = ".", "."
		of.Tests.Packages = []review.Candidate{{Neighbour: inShop(name), Module: ".", Changed: true}, {Neighbour: inShop("store"), Module: ".", Changed: true}}
		expect(t, of, "  To run all of them:\n    go test ./store\n  In no command, as the name of the directory has a character that cannot be written in one:\n    - ./"+name+"\n")
		if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"is_in_commands":false}`) || !strings.Contains(got, `"commands":[{"arguments":["go","test","./store"]}]`) {
			t.Errorf("the document is\n%s\nwant the directory %s in no command", got, name)
		}
		of.Path, of.Directory = name, name
		expect(t, of, "  No command is shown, as the path "+name+" has a character that cannot be written in one.\n")
		of.Path, of.Directory, of.Revision = ".", ".", name
		expect(t, of, "  No command is shown, as the revision "+name+" has a character that cannot be written in one.\n")
	}
}

func TestAReviewSaysForWhichShellsItsCommandsAreWrittenWhenOneIsNotPlain(t *testing.T) {
	const quoted, variable = "A command here with single quotes is for a POSIX shell, as bash, and for PowerShell. cmd.exe takes them for a part of the words, and may run what is between them: use one of the others.\n",
		"One that starts with GOWORK=off is for a POSIX shell. In PowerShell, set the variable before the rest of it, in a line of its own: $env:GOWORK = 'off'.\n"
	of := func(change func(*Review)) string {
		of := reviewWithIssues()
		of.Path, of.Directory, of.Revision = "", "", "v1"
		of.Tests.Packages = []review.Candidate{{Neighbour: inShop("store"), Module: ".", Changed: true}}
		change(&of)
		return written(t, of)
	}
	for name, test := range map[string]struct {
		change                   func(*Review)
		saysQuoted, saysVariable bool
	}{
		"plain words":       {func(*Review) {}, false, false},
		"a path of Windows": {func(r *Review) { r.Path = `C:\Users\a` }, true, false},
		"a branch":          {func(r *Review) { r.Revision = "@{upstream}" }, true, false},
		"a directory":       {func(r *Review) { r.Tests.Packages[0].Neighbour = inShop("x y") }, true, false},
		"a module apart":    {func(r *Review) { r.Tests.Packages[0].Module, r.Tests.Packages[0].OutOfWorkspace = "store", true }, false, true},
		"a directory that was reached": {func(r *Review) {
			r.Tests.Reached = []review.ReachedCandidate{{Candidate: review.Candidate{Neighbour: inShop("x y"), Module: "."}, Steps: 1}}
		}, true, false},
		"no command to quote": {func(r *Review) { r.Path, r.Directory = "a\nb", "a\nb" }, false, false},
	} {
		got := of(test.change)
		if strings.Contains(got, quoted) != test.saysQuoted || strings.Contains(got, variable) != test.saysVariable {
			t.Errorf("with %s, the review is\n%s\nwant the sentence about quotes: %t, and the one about the variable: %t", name, got, test.saysQuoted, test.saysVariable)
		}
		if at := strings.Index(got, quoted); at > strings.Index(got, "golang-coupling --check") && at >= 0 {
			t.Errorf("with %s, the review is\n%s\nwant the sentence before the first command", name, got)
		}
	}
}

func TestAWordOfACommandIsQuotedUnlessEachOfItsCharactersIsKnownToBePlain(t *testing.T) {
	for name, want := range map[string]string{
		"./store/v2.1_a-b+c%e=f:g": "./store/v2.1_a-b+c%e=f:g", "a,b": "'a,b'", "": "''", "@head": "'@head'", "e$(touch pwned)": "'e$(touch pwned)'", "a`b": "'a`b'",
		"st*r": "'st*r'", "a b": "'a b'", `a\b`: `'a\b'`, `a"b`: `'a"b'`, "~a": "'~a'", "=ls": "'=ls'", "a=ls": "a=ls", "a#b": "'a#b'", "a!b": "'a!b'", "é": "'é'", "a\nb": "'a\nb'",
	} {
		if got := forShell(name); got != want {
			t.Errorf("%q is written %s, want %s", name, got, want)
		}
	}
	const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+%=:"
	for each := rune(0); each < 256; each++ {
		if name := "a" + string(each); (forShell(name) == name) != strings.Contains(plain, string(each)) {
			t.Errorf("%q is written %s, want it quoted unless it is one of %s", name, forShell(name), plain)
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
	of.Path, of.Revision = "../its $HOME", "v1;ls"
	expect(t, of, "\n    golang-coupling --check --baseline 'v1;ls' '../its $HOME'\n")
	of.Path = "-x"
	expect(t, of, "\n    golang-coupling --check --baseline 'v1;ls' ./-x\n")

	of.Path, of.Flags = "shop", []string{"--config", "=my limits", "--max-deps", "2"}
	expect(t, of, "\n    golang-coupling --check --baseline 'v1;ls' --config '=my limits' --max-deps 2 shop\n")
	of.Flags = []string{"--config", "it's"}
	expect(t, of, "\n    No command is shown, as the name of the configuration has a character that cannot be written in one.\n")
	of.Flags = nil

	of.Path, of.Directory = "a\nb", "a\nb"
	of.Parted = &review.Parted{At: commitOfReview}
	of.Tests.Packages = []review.Candidate{{Neighbour: inShop("store"), Module: ".", Changed: true}}
	const none = "No command is shown, as the path \"a\\nb\" has a character that cannot be written in one."
	expect(t, of, "To review only what was done since then:\n  "+none+"\n")
	expect(t, of, "For a gate on what is new or rose in severity:\n    "+none+"\n")
	expect(t, of, "  In no command, as the name of the directory has a character that cannot be written in one:\n    - \"a\\nb/store\"\n")
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"gate_command":null}`) || !strings.Contains(got, `"commands":[]`) || strings.Contains(got, "merge_base_command") {
		t.Errorf("the document is\n%s\nwant no command", got)
	}
}
