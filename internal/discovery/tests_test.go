package discovery_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAModuleThatTheNearestWorkspaceDoesNotUseIsOutOfIt(t *testing.T) {
	const used, unused = "go 1.27\n\nuse (\n\t.\n\t./tool\n)\n", "go 1.27\n\nuse .\n"
	for name, test := range map[string]struct {
		files map[string]string
		at    string
		want  []string
	}{
		"no workspace":             {nil, "", nil},
		"one that uses it":         {map[string]string{"go.work": used}, "", nil},
		"one that does not":        {map[string]string{"go.work": unused}, "", []string{"example.com/tool"}},
		"a nearer one that does":   {map[string]string{"go.work": unused, "tool/go.work": "use .\n"}, "", nil},
		"one above the directory":  {map[string]string{"go.work": unused, ".git/HEAD": ""}, "tool", []string{"example.com/tool"}},
		"one above the repository": {map[string]string{"go.work": unused, "tool/.git/HEAD": ""}, "tool", nil},
	} {
		files := map[string]string{
			"go.mod": "module example.com/a\n", "a_test.go": "package a\n", "tool/go.mod": "module example.com/tool\n", "tool/x/x_test.go": "package x\n",
			"tool/t.go": "package tool\n", "a.go": "package a\n",
		}
		maps.Copy(files, test.files)
		var got []string
		for _, each := range find(t, filepath.Join(write(t, files), test.at)).Tests() {
			if each.OutOfWorkspace {
				got = append(got, each.Module.Path)
			}
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("with %s, the modules out of the workspace are %q, want %q", name, got, test.want)
		}
	}
}

func TestTheTestFilesAreFoundInEveryDirectoryOfTheProjectWithTheirImports(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":                  "module example.com/a\n",
		"a.go":                    "package a\n",
		"store/store.go":          "package store\n",
		"store/b_test.go":         "package store_test\n\nimport (\n\t. \"example.com/a/store\"\n\t\"testing\"\n)\n",
		"store/a_test.go":         "package store\n",
		"store/a_windows.go":      "package store\n",
		"store/w_windows_test.go": "package store\n",
		"store/tagged_test.go":    "//go:build integration\n\npackage store\n\nimport \"example.com/a\"\n",
		"e2e/e2e_test.go":         "package e2e\n\nimport \"example.com/a/store\"\n",
		"broken/b_test.go":        "package broken\n\nimport (\n",
		"tool/go.mod":             "module example.com/tool\n",
		"tool/x/x_test.go":        "package x\n",
		"mixed/a.go":              "package one\n",
		"mixed/b.go":              "package two\n",
		"mixed/m_test.go":         "package one\n",
		"out/go.mod":              "",
		"out/o_test.go":           "package out\n",
		"testdata/t_test.go":      "package t\n",
		"none/none.go":            "package none\n",
	})

	var got []string
	for _, each := range find(t, root).Tests() {
		inside, err := filepath.Rel(root, each.Dir)
		if err != nil {
			t.Fatal(err)
		}
		line := fmt.Sprintf("%s: %s of %s:", filepath.ToSlash(inside), each.ImportPath, each.Module.Path)
		for _, file := range each.Files {
			line += fmt.Sprintf(" %s %v %v", filepath.Base(file.Path), file.Builds, file.Imports)
		}
		got = append(got, line)
	}

	want := []string{
		"broken: example.com/a/broken of example.com/a: b_test.go true []",
		"e2e: example.com/a/e2e of example.com/a: e2e_test.go true [example.com/a/store]",
		"store: example.com/a/store of example.com/a: a_test.go true [] b_test.go true [example.com/a/store testing] tagged_test.go false [example.com/a] w_windows_test.go false []",
		"tool/x: example.com/tool/x of example.com/tool: x_test.go true []",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the tests are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
