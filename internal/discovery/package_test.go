package discovery_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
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

func TestEveryListIsInTheOrderOfTheDirectoriesWithTheFilesOfEachOneFirst(t *testing.T) {
	files := map[string]string{"go.mod": "module example.com/z\n", "a/go.mod": "module example.com/y\n", "a-b/go.mod": "module example.com/x\n"}
	for _, directory := range []string{"", "a/", "a/b/", "a-b/", "B/"} {
		files[directory+"z.go"] = "package p\n"
		files[directory+"Y.go"] = "package p\n"
		files[directory+"z_test.go"] = "package p\n"
		files[directory+"mixed/a.go"] = "package a\n"
		files[directory+"mixed/b.go"] = "package b\n"
	}
	root := write(t, files)

	project := find(t, root)

	want := []string{".", "B", "a", "a/b", "a-b"}
	var packages, leftOut, mixed []string
	for _, each := range project.Packages {
		packages = append(packages, from(t, root, each.Dir))
	}
	for _, each := range project.LeftOut {
		leftOut = append(leftOut, from(t, root, filepath.Dir(each.Path)))
	}
	for _, each := range project.Mixed {
		mixed = append(mixed, from(t, root, each.Dir))
	}
	if !slices.Equal(packages, want) || !slices.Equal(leftOut, want) {
		t.Errorf("the packages are in %q and the files left out in %q, want %q for both", packages, leftOut, want)
	}
	if want := []string{"B/mixed", "a/b/mixed", "a/mixed", "a-b/mixed", "mixed"}; !slices.Equal(mixed, want) {
		t.Errorf("the mixed directories are %q, want %q", mixed, want)
	}
	if got := modules(t, root, project); !slices.Equal(got, []string{"example.com/z in .", "example.com/y in a", "example.com/x in a-b"}) {
		t.Errorf("the modules are %q, want them by directory", got)
	}
}

// packages describes each package in a line, with the files that are read.
func packages(t *testing.T, root string, project *discovery.Discovery) []string {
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

func TestThePathsOfTheAnswerGoThroughTheLinkByWhichTheDirectoryIsGiven(t *testing.T) {
	root := write(t, map[string]string{"real/go.mod": "module example.com/a\n", "real/b/b.go": "package b\n"})
	link(t, root, "linked", "real")

	project := find(t, filepath.Join(root, "linked"))

	if got := packages(t, root, project); !slices.Equal(got, []string{"example.com/a/b: b in linked/b of example.com/a: b.go"}) {
		t.Errorf("the packages are %q, want the one behind the link, with the path through it", got)
	}
	if from(t, root, project.Root) != "linked" {
		t.Errorf("the root is %q, want the analyzed directory as it is given", project.Root)
	}
}

func TestADirectoryWhoseFilesDeclareMoreThanOneNameIsLeftOutWithTheNames(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod":           "module example.com/a\n",
		"mixed/a.go":       "package zebra\n",
		"mixed/b.go":       "// Code generated by a tool. DO NOT EDIT.\npackage ant\n",
		"mixed/c.go":       "package zebra\n",
		"mixed/c_test.go":  "package zebra_test\n",
		"mixed/below/a.go": "package below\n",
		"one/a.go":         "package one\n",
		"one/a_test.go":    "package one_test\n",
		"one/gen.go":       "//go:build ignore\n\npackage main\n",
	})

	project := find(t, root)

	if len(project.Mixed) != 1 || from(t, root, project.Mixed[0].Dir) != "mixed" || !slices.Equal(project.Mixed[0].Names, []string{"ant", "zebra"}) {
		t.Errorf("the directories left out are %+v, want mixed, with ant and zebra", project.Mixed)
	}
	want := []string{"example.com/a/mixed/below: below in mixed/below of example.com/a: a.go", "example.com/a/one: one in one of example.com/a: a.go"}
	if got := packages(t, root, project); !slices.Equal(got, want) {
		t.Errorf("the packages are %q, want %q", got, want)
	}
}

func TestTheInputsAreTheFilesOnWhichTheReadingDepends(t *testing.T) {
	above := writeModules(t, map[string]string{
		"go.mod": "module example.com/a\n", "go.work": "go 1.27\n", "a.go": "package a\n",
		"in/a.go": "package in\n", "in/a_test.go": "package in\n", "in/a_windows.go": "package in\n", "in/out.go": "package in\n", "in/broken.go": "pack",
		"in/go.work": "go 1.27\n", "in/mixed/a.go": "package a\n", "in/mixed/b.go": "package b\n", "in/apart/go.mod": "", "in/apart/a.go": "package apart\n",
		"in/tool/go.mod": "module example.com/tool\n", "in/tool/a.go": "package tool\n", "in/testdata/a.go": "package testdata\n", "in/README.md": "",
	})
	inputs := func(directory string) []string {
		found, err := discovery.Find(filepath.Join(above, directory), func(file string) bool { return filepath.Base(file) == "out.go" })
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, file := range found.Inputs {
			relative, err := filepath.Rel(above, file)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, filepath.ToSlash(relative))
		}
		return got
	}

	got := inputs("in")

	want := []string{"go.mod", "in/apart/go.mod", "in/tool/go.mod", "in/go.work", "in/a.go", "in/a_test.go", "in/mixed/a.go", "in/mixed/b.go", "in/tool/a.go", "in/tool/p.go"}
	if !slices.Equal(got, want) {
		t.Errorf("the inputs are %q, want %q", got, want)
	}
	if got := inputs("in/tool"); !slices.Equal(got, []string{"in/tool/go.mod", "in/tool/a.go", "in/tool/p.go"}) {
		t.Errorf("the inputs of a whole module are %q, want its go.mod once and its files", got)
	}
}
