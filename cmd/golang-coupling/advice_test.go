package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The panel tells a project with no issue how to stay so, by a command. It is read where the page has it, and run as it is.
func TestTheCommandThatThePanelNamesKeepsAProjectWithNoIssue(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "internal", "web", "pages", "js", "issues.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`To keep it so, let ', command\('golang-coupling ([^']+)'\)`).FindStringSubmatch(string(page))
	if named == nil {
		t.Fatal("the page of a project with no issue names no command that keeps it so")
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "go.mod"), "module example.com/many\n")
	write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ncore = ['app']\nsupporting = ['p*']\n")
	for i := range 40 {
		write(t, filepath.Join(root, fmt.Sprintf("p%d", i), "p.go"), fmt.Sprintf("package p%d\n\nfunc Of() {}\n", i))
	}
	t.Chdir(root)

	for _, test := range []struct{ dependencies, issues, status, alone int }{
		{25, 0, 0, 0},
		{35, 1, 1, 0}, // the gate on its own asks for no more than a grade, which one Medium issue does not lower
	} {
		write(t, filepath.Join(root, "app", "app.go"), usingPackages(test.dependencies))

		issues := fieldsOf(t, succeed(t, "--json"))["issues"].([]any)
		if len(issues) != test.issues {
			t.Fatalf("with %d dependencies the project has the issues %v, want %d", test.dependencies, issues, test.issues)
		}
		var stdout, stderr strings.Builder
		if status := run(strings.Fields(named[1]), present, &stdout, &stderr); status != test.status || stderr.Len() != 0 {
			t.Errorf("with %d issues golang-coupling %s exited %d and printed\n%s%s\nwant %d", test.issues, named[1], status, stdout.String(), stderr.String(), test.status)
		}
		if status := run([]string{"--check"}, present, &stdout, &stderr); status != test.alone {
			t.Errorf("with %d issues golang-coupling --check exited %d, want %d", test.issues, status, test.alone)
		}
	}
}

// usingPackages is the source of a package that uses so many others.
func usingPackages(count int) string {
	var imports, calls strings.Builder
	for i := range count {
		_, _ = fmt.Fprintf(&imports, "\t\"example.com/many/p%d\"\n", i)
		_, _ = fmt.Fprintf(&calls, "\tp%d.Of()\n", i)
	}
	return "package app\n\nimport (\n" + imports.String() + ")\n\nfunc Run() {\n" + calls.String() + "}\n"
}
