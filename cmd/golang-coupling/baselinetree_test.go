package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// generatedShop is a repository whose generated file git ignores, as it was at the tag v1: the package web gave away the address of a
// variable of that file. It gives what the file had.
func generatedShop(t *testing.T) (root, generated string) {
	t.Helper()
	root = projectOf(t, map[string]string{
		"go.mod": "module ex.com/m\n", "gen/kept.go": "package gen\n\nvar B int\n", ".gitignore": "*.pb.go\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n",
		"web/web.go": "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Do(use func(*int)) { use(&gen.A) }\n",
	})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	git(t, root, "tag", "v1")
	return root, "package gen\n\nvar A int\n"
}

// A variable is written since the change. Whether the package did more than read the generated code before is known only with that code.
func TestARevisionThatTheProjectPreparedIsComparedWithNothingUnknown(t *testing.T) {
	root, generated := generatedShop(t)
	write(t, filepath.Join(root, "web", "web.go"), "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Do() { gen.B = 1 }\n")
	base := filepath.Join(t.TempDir(), "base")
	git(t, root, "worktree", "add", "--quiet", base, "v1")
	write(t, filepath.Join(base, "gen", "x.pb.go"), generated)
	before, left := filesBelow(t, base), temporary(t)
	const note = "1 file that the revision does not have was read as part of it from %s, which the project prepared: gen/x.pb.go."

	wantSaidOnce(t, succeed(t, "--check", "--baseline", "v1", root), "New issues: 0 ", "Not compared issues: 1, ", "name that one with --baseline-tree beside --baseline.")
	var stdout, stderr strings.Builder
	code := run([]string{"--check", "--baseline", "v1", "--baseline-tree", base, root}, present, &stdout, &stderr)
	gate := stdout.String()
	if code != exitNotPassed || stderr.Len() != 0 || strings.Contains(gate, "Not compared") || strings.Contains(gate, "--baseline-tree") {
		t.Errorf("the gate exits with %d, and prints\n%s%s\nwant %d with everything compared", code, gate, stderr.String(), exitNotPassed)
	}
	wantSaidOnce(t, gate, "New issues: 1 ", "  - [High] Cascading Change Risk: ./web → ./gen\n", fmt.Sprintf(note, base))
	wantSaidOnce(t, succeed(t, "--baseline", "v1", "--baseline-tree", base, root), "  New: 1\n", fmt.Sprintf(note, base))
	document := succeed(t, "--baseline", "v1", "--baseline-tree", base, "--json", root)
	if wantSaidOnce(t, document, fmt.Sprintf(note, base)); strings.Contains(document, "not_compared_issues") {
		t.Errorf("an issue is not compared in\n%s", document)
	}

	if after := filesBelow(t, base); !maps.Equal(after, before) {
		t.Error("the command wrote in the directory of the revision")
	}
	wantEmpty(t, left)
}

func filesBelow(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		files[path] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestADirectoryThatIsNotTheRevisionEndsTheCommandWithItsFiles(t *testing.T) {
	root, _ := generatedShop(t)
	base := filepath.Join(t.TempDir(), "base")
	git(t, root, "worktree", "add", "--quiet", base, "v1")
	write(t, filepath.Join(base, "web", "web.go"), "package web\n")
	if err := os.Remove(filepath.Join(base, "gen", "kept.go")); err != nil {
		t.Fatal(err)
	}
	for directory, says := range map[string]string{
		base:           "is not the revision v1: 1 file is missing (gen/kept.go) and 1 file is not as git has it (web/web.go) there.",
		root:           "is the checkout that is compared with the revision v1",
		base + "/none": "cannot be read: ",
	} {
		var stdout, stderr strings.Builder

		code := run([]string{"--check", "--baseline", "v1", "--baseline-tree", directory, root}, present, &stdout, &stderr)

		if told := stderr.String(); code != exitError || stdout.Len() != 0 || strings.Count(told, "\n") != 1 || !strings.HasPrefix(told, name+": the directory "+directory+" "+says) {
			t.Errorf("with %s the command exits with %d and says\n%s%s\nwant %d and, in a line, %q", directory, code, stdout.String(), told, exitError, says)
		}
	}
}

// The commands of the README are those of a pipeline, in its order: git prepares the directory, the project generates its code there, and
// the comparison reads it. The generator of a project is its own, and here it only writes the file.
func TestThePipelineOfTheReadmePreparesTheRevisionAndComparesWithIt(t *testing.T) {
	root, generated := generatedShop(t)
	write(t, filepath.Join(root, "web", "web.go"), "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Do() { gen.B = 1 }\n")
	var commands []string
	for _, each := range block.FindAllStringSubmatch(readmeText(t), -1) {
		if ofPipeline.MatchString(each[1]) {
			commands = strings.Split(strings.TrimSpace(each[3]), "\n")
		}
	}
	if len(commands) != 3 {
		t.Fatalf("the pipeline of the README is %q, want three commands", commands)
	}
	for at := range commands {
		commands[at] = strings.ReplaceAll(commands[at], `"$BASE"`, "v1")
	}
	t.Chdir(root)

	prepares := strings.Fields(commands[0])
	if len(prepares) != 5 || prepares[0] != "git" {
		t.Fatalf("the first command is %q, want one of git with the directory and the revision", commands[0])
	}
	git(t, root, prepares[1:]...)
	base := prepares[3]
	if want := "(cd " + base + " && go generate ./...)"; commands[1] != want {
		t.Errorf("the second command is %q, want %q", commands[1], want)
	}
	write(t, filepath.Join(base, "gen", "x.pb.go"), generated)
	var stdout, stderr strings.Builder
	code := run(strings.Fields(commands[2])[1:], present, &stdout, &stderr)

	if code != exitNotPassed || !strings.Contains(stdout.String(), "from "+base+", which the project prepared: gen/x.pb.go.") || strings.Contains(stdout.String(), "Not compared") {
		t.Errorf("%s exits with %d and prints\n%s%s", commands[2], code, stdout.String(), stderr.String())
	}
}
