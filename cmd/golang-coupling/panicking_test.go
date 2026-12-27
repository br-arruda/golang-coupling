package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// panicking are declarations on which the checker of types of Go panics, each in another place of it. Go takes them for code: go build
// tells the panic as an error of the compiler. The first is go.dev/issue/78296.
var panicking = map[string]string{
	"an alias that is not complete": `
type a1 = interface{ M([w]struct {
	F func([2]E[k1], [3][]G[int])
}); N() [][m]any }

type T0 interface{ M() T1; N([]struct {
	I func([2]E[k1], [3][]G[int])
}) }

type k2 func(*struct {
	LongerName a1
}) k3

type k3 []k2

type G[T any] = map[k3]T
`,
	"a length that has the type itself": `
type T [len([]T{{}})]int
`,
}

func TestAPackageOnWhichTheCheckerOfGoPanicsIsToldAndTheOthersAreAnalyzed(t *testing.T) {
	t.Parallel()
	const note = "(./kit)"
	for name, declarations := range panicking {
		root := projectOf(t, map[string]string{
			"go.mod":     "module example.com/shop\n\ngo 1.27\n",
			"kit/kit.go": "package kit\n" + declarations + "\n// Size is the one of a box.\nfunc Size() int { return 1 }\n",
			"ok/ok.go":   "package ok\n\nimport \"example.com/shop/kit\"\n\n// K is one.\nvar K = kit.Size()\n",
		})
		for _, asks := range []string{"--no-git", "--no-git --summary", "--no-git --json", "--no-git --ai", "--no-git --hotspots", "--no-git --impact ./kit", "--deps", "--check"} {
			var first string
			for range 3 {
				command := exec.Command(built(t), append(strings.Fields(asks), root)...)
				var stdout, stderr bytes.Buffer
				command.Stdout, command.Stderr = &stdout, &stderr
				err := command.Run()
				if first == "" {
					first = stdout.String()
				}
				if isGate := asks == "--check"; (err != nil) != isGate || command.ProcessState.ExitCode() > 1 || stderr.Len() > 0 || stdout.String() != first || !strings.Contains(first, note) || strings.Contains(first, root) || strings.Contains(first, "goroutine") {
					t.Fatalf("with %s and %q it ends with %v and\n%.1500s\non the standard error, and prints\n%.1500s\nwant a note on ./kit, the same each time, and nothing of the panic, and only the gate to fail", name, asks, err, &stderr, &stdout)
				}
			}
		}
	}
}

// tangled is a project whose worst couplings are all in the file of the package kit, which ends with this code: it writes the variables of
// twelve packages.
func tangled(ending string) map[string]string {
	files := map[string]string{"go.mod": "module example.com/shop\n\ngo 1.27\n"}
	imports, body := "", ""
	for i := range 12 {
		name := fmt.Sprintf("p%d", i)
		files["far/"+name+"/p.go"] = "package " + name + "\n\n// State is what it has.\nvar State struct{ N int }\n\n// Do does it.\nfunc Do() int { return 1 }\n"
		imports += "\t\"example.com/shop/far/" + name + "\"\n"
		body += "\t" + name + ".State.N = " + name + ".Do()\n"
	}
	files["kit/kit.go"] = "package kit\n\nimport (\n" + imports + ")\n\n// Size is the one of a box.\nfunc Size() {\n" + body + "\t//ENDING\n}\n" + ending
	files["ok/ok.go"] = "package ok\n\nimport \"example.com/shop/kit\"\n\nfunc init() { kit.Size() }\n"
	return files
}

func TestCodeOnWhichTheCheckerOfGoPanicsGivesNoBetterGrade(t *testing.T) {
	t.Parallel()
	gradeOf := func(files map[string]string) string {
		_, after, _ := strings.Cut(succeed(t, "--no-git", "--summary", projectOf(t, files)), "Grade: ")
		return after[:1]
	}
	sound := gradeOf(tangled(""))
	if sound <= "B" {
		t.Fatalf("the grade of the sound project is %s, want one that a B is better than", sound)
	}
	for name, declarations := range panicking {
		if got := gradeOf(tangled(declarations)); got < sound {
			t.Errorf("with %s the grade is %s, want none better than the %s of the sound code", name, got, sound)
		}
		files := tangled("")
		files["kit/kit.go"] = strings.Replace(files["kit/kit.go"], "//ENDING", "type T [len([]T{{}})]int", 1)
		if got := gradeOf(files); got < sound {
			t.Errorf("with the code within the function that has all the uses the grade is %s, want none better than %s", got, sound)
		}
	}
}

// The note is of the side that it is told of: the revision, the code of now, or, with no word of the revision, both of them.
func TestAComparisonTellsOnWhichSideTheCheckerOfGoPanics(t *testing.T) {
	t.Parallel()
	const (
		sound = "package kit\n\n// Size is the one of a box.\nfunc Size() int { return 1 }\n"
		note  = "  - 1 package (./kit) has code whose types could not be checked, "
		one   = "Run-specific notes:\n" + note
	)
	failing := sound + panicking["a length that has the type itself"]
	for name, test := range map[string]struct{ then, now, inBaseline, inReview, inHistory string }{
		"the code of now": {sound, failing, one, one, "  - 1 of 2 points, the last "},
		"the revision":    {failing, sound, "Notes of the baseline:\n" + note, "Notes of HEAD:\n" + note, "  - 1 of 2 points, the last "},
		"both":            {failing, failing, one, one, one},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, map[string]string{
				".coupling.toml": "[subdomains]\ncore = [\"**\"]\n",
				"go.mod":         "module example.com/shop\n\ngo 1.27\n",
				"kit/kit.go":     test.then,
				"ok/ok.go":       "package ok\n\nimport \"example.com/shop/kit\"\n\n// K is one.\nvar K = kit.Size()\n",
			})
			write(t, filepath.Join(root, "kit", "kit.go"), test.now+"\n// More is new.\nvar More = 1\n")

			wantSaidOnce(t, succeed(t, "--baseline", "HEAD", root), test.inBaseline, note)
			wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), test.inReview, note, "More (variable)")
			git(t, root, "commit", "--quiet", "--all", "--message", "a change")
			wantSaidOnce(t, succeed(t, "--history", root), test.inHistory, "1 package (./kit) has code whose types could not be checked, ")
		})
	}
}

// What the names of a file stand for is known after a declaration that the checker fails on, as before it.
func TestAReviewKnowsTheNamesOfAFileOnWhichTheCheckerOfGoPanics(t *testing.T) {
	t.Parallel()
	const kit = "package kit\n\nimport own \"example.com/shop/ok\"\n\ntype T [len([]T{{}})]int\n\n// Size is the one of a box.\nfunc Size(own.K) (n own.K) { return n }\n"
	root := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n\ngo 1.27\n", "kit/kit.go": kit, "ok/ok.go": "package ok\n\n// K is one.\ntype K int\n"})
	write(t, filepath.Join(root, "kit", "kit.go"), strings.ReplaceAll(kit, "own", "other")+"\n// More is new.\nvar More other.K\n")

	printed := succeed(t, "--changed-since", "HEAD", root)

	wantSaidOnce(t, printed, "More (variable)")
	if strings.Contains(printed, "Size (function)") {
		t.Errorf("the review tells the function that only names its import by another name:\n%s", printed)
	}
}

// A sound project of enough couplings, each to a package whose volatility is declared, is an A.
func TestAGradeIsHeldWhereTheCheckerOfGoPanics(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/shop\n\ngo 1.27\n", ".coupling.toml": "[subdomains]\ngeneric = [\"**\"]\n", "kit/kit.go": "package kit\n\n// Size is one.\nfunc Size() int { return 1 }\n"}
	for i := range 12 {
		files[fmt.Sprintf("p%d/p.go", i)] = fmt.Sprintf("package p%d\n\nimport \"example.com/shop/kit\"\n\n// K is one.\nvar K = kit.Size()\n", i)
	}
	wantSaidOnce(t, succeed(t, "--no-git", "--summary", projectOf(t, files)), "\nGrade: A (from the issues) | ")

	files["kit/kit.go"] += panicking["a length that has the type itself"]
	wantSaidOnce(t, succeed(t, "--no-git", "--summary", projectOf(t, files)), "\nGrade: B (from the issues) | ",
		"\nWhy this grade: 1 package(s) have code whose types could not be checked: too little data to certify balance; grade capped at B.")
}
