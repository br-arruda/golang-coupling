package churn

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// alsoWords are texts of this package that git has as commands too, and that start none: a kind of difference, and a directory of a repository.
var alsoWords = []string{"submodule", "refs"}

// A command of git that reads the files of a project waits for ever for a pipe among them, unless this package knows that it does. So one
// that is started for the first time has to be put among those that are known, by who learned what it reads. Any text of this package that
// is the name of a command counts, wherever it is written.
func TestEveryCommandOfGitThatIsStartedIsKnownWithWhatItReads(t *testing.T) {
	listed, err := exec.Command("git", "--list-cmds=main").Output()
	if err != nil {
		t.Fatal(err)
	}
	ofGit := strings.Fields(string(listed))
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]string{}
	for _, each := range entries {
		if !strings.HasSuffix(each.Name(), ".go") || strings.HasSuffix(each.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), each.Name(), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, declared := range file.Decls {
			if isTheListOfCommands(declared) {
				continue
			}
			ast.Inspect(declared, func(node ast.Node) bool {
				if literal, isLiteral := node.(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
					if text, err := strconv.Unquote(literal.Value); err == nil && slices.Contains(ofGit, text) {
						written[text] = each.Name()
					}
				}
				return true
			})
		}
	}

	for command, file := range written {
		if _, isKnown := commands[command]; !isKnown && !slices.Contains(alsoWords, command) {
			t.Errorf("%s has %q, a command of git that is not among the known ones: say there whether it reads the files of the working tree and the index", file, command)
		}
	}
	for command := range commands {
		if written[command] == "" {
			t.Errorf("%q is among the known commands of git, and nothing starts it", command)
		}
	}
}

func isTheListOfCommands(declared ast.Decl) bool {
	general, isGeneral := declared.(*ast.GenDecl)
	return isGeneral && slices.ContainsFunc(general.Specs, func(each ast.Spec) bool {
		value, isValue := each.(*ast.ValueSpec)
		return isValue && value.Names[0].Name == "commands"
	})
}

func TestACommandOfGitIsKnownAfterItsSettingsAndOneThatIsNotKnownMayReadTheFiles(t *testing.T) {
	for _, test := range []struct {
		arguments string
		want      reads
	}{
		{"-c filter.a.clean= -c b=c status --porcelain", reads{files: true, index: true}},
		{"--no-replace-objects cat-file --batch", reads{}},
		{"--work-tree=aside -c a=b ls-files -t", reads{files: true, index: true}},
		{"a-new-one", reads{files: true}},
	} {
		if got := readBy(strings.Fields(test.arguments)); got != test.want {
			t.Errorf("git %s reads %+v, want %+v", test.arguments, got, test.want)
		}
	}
}
