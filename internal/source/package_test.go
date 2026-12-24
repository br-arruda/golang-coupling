package source_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestAPackageHasTheImportPathOfItsDirectoryAndTheNameOfItsClause(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":                 "module example.com/a\n",
		"main.go":                "package main\n",
		"internal/store/b.go":    "// Package sql stores.\npackage sql\n",
		"internal/store/a.go":    "package sql\n\nfunc broken( {\n",
		"internal/store/go.sum":  "",
		"docs/readme.md":         "package docs\n",
		"internal/dir.go/doc.go": "package dir\n",
	})

	project := find(t, root)

	want := []string{
		"example.com/a: main in . of example.com/a: main.go",
		"example.com/a/internal/dir.go: dir in internal/dir.go of example.com/a: doc.go",
		"example.com/a/internal/store: sql in internal/store of example.com/a: a.go b.go",
	}
	if got := packages(t, root, project); !slices.Equal(got, want) {
		t.Errorf("the packages are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestThePackagesOfANestedModuleAreNotOfTheModuleAboveIt(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":        "module example.com/a\n",
		"b/b.go":        "package b\n",
		"b/tool/go.mod": "module example.com/tool\n",
		"b/tool/x/x.go": "package x\n",
		"b/z/z.go":      "package z\n",
	})

	project := find(t, root)

	want := []string{
		"example.com/a/b: b in b of example.com/a: b.go",
		"example.com/tool/x: x in b/tool/x of example.com/tool: x.go",
		"example.com/a/b/z: z in b/z of example.com/a: z.go",
	}
	if got := packages(t, root, project); !slices.Equal(got, want) {
		t.Errorf("the packages are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if project.Partial {
		t.Error("the project is said to be partial, want whole")
	}
}

func TestADirectoryInsideAModuleGivesOnlyItsPackagesAndSaysThatTheRestWasNotRead(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":                    "module example.com/outer\n",
		"a/go.mod":                  "module example.com/a\n",
		"a/a.go":                    "package a\n",
		"a/internal/store/store.go": "package store\n",
		"a/internal/store/sql/q.go": "package sql\n",
	})
	want := []string{
		"example.com/a/internal/store: store in a/internal/store of example.com/a: store.go",
		"example.com/a/internal/store/sql: sql in a/internal/store/sql of example.com/a: q.go",
	}
	absolute := filepath.Join(root, "a", "internal", "store")
	t.Chdir(filepath.Join(root, "a", "internal"))

	for _, path := range []string{absolute, "store", filepath.Join("..", "internal", "store") + string(filepath.Separator)} {
		project := find(t, path)

		if got := packages(t, root, project); !slices.Equal(got, want) {
			t.Errorf("the packages of %s are\n%s\nwant\n%s", path, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if got := modules(t, root, project); !slices.Equal(got, []string{"example.com/a in a"}) || !project.Partial {
			t.Errorf("the modules of %s are %q, partial %t, want the nearest one above it, partial", path, got, project.Partial)
		}
	}
}

// packages describes each package in a line, with the files that are read.
func packages(t *testing.T, root string, project *source.Project) []string {
	t.Helper()
	var lines []string
	for _, each := range project.Packages {
		line := each.ImportPath + ": " + each.Name + " in " + from(t, root, each.Dir) + " of " + each.Module.Path + ":"
		for _, file := range each.Files {
			if filepath.Dir(file.Path) != each.Dir {
				t.Errorf("the file %s is not in the directory of its package, %s", file.Path, each.Dir)
			}
			line += " " + filepath.Base(file.Path)
			if file.Generated {
				line += " (generated)"
			}
		}
		lines = append(lines, line)
	}
	return lines
}
