package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// suite has two modules below the analyzed directory, and a package at the root of each. The first has an issue of each kind
// that names a package otherwise, and its module path sorts before that of the second one, and after it with a new name.
var suite = map[string]string{
	".coupling.toml":           "[thresholds]\nmax_dependents = 1\nmax_dependencies = 1\n[subdomains]\ncore = ['shop/internal/rates']\n",
	"shop/go.mod":              "module example.com/shop\n",
	"shop/shop.go":             "package shop\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n",
	"shop/internal/web/w.go":   "package web\n\nimport (\n\t\"example.com/shop\"\n\t\"example.com/shop/internal/rates\"\n)\n\nfunc Reset(a, b, c int) { shop.Reset(); rates.Current = a }\n",
	"shop/internal/rates/r.go": "package rates\n\nvar Current int\n",
	"tax/go.mod":               "module example.com/tax\n",
	"tax/tax.go":               "package tax\n",
	"tax/internal/fee/f.go":    "package fee\n\nimport \"example.com/tax\"\n\nvar Fee = tax.Fee\n",
}

// suiteAt is a repository of the suite with the tag v1, where commits changed two packages of different modules together.
func suiteAt(t *testing.T) string {
	t.Helper()
	root := projectOf(t, suite)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	for _, value := range []string{"1", "2", "3", "4"} {
		write(t, filepath.Join(root, "shop", "internal", "web", "w.go"), suite["shop/internal/web/w.go"]+"\nconst Version = "+value+"\n")
		write(t, filepath.Join(root, "tax", "tax.go"), "package tax\n\nvar Fee = "+value+"\n")
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a change")
	}
	git(t, root, "tag", "v1")
	return root
}

// rename gives a module another path, in its go.mod and in every import of its packages.
func rename(t *testing.T, root, from, to string) {
	t.Helper()
	err := filepath.WalkDir(root, func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(file) != ".go" && entry.Name() != "go.mod" {
			return err
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		renamed := strings.NewReplacer("\""+from+"\"", "\""+to+"\"", "\""+from+"/", "\""+to+"/", "module "+from+"\n", "module "+to+"\n")
		return os.WriteFile(file, []byte(renamed.Replace(string(content))), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAModuleWithAnotherPathKeepsItsIssues(t *testing.T) {
	for name, renamed := range map[string][][2]string{
		"a new major version": {{"example.com/shop", "example.com/shop/v2"}},
		"another name, that sorts after that of the other module": {{"example.com/shop", "example.com/zoo"}},
		"both": {{"example.com/shop", "example.com/zoo"}, {"example.com/tax", "example.com/shop"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := suiteAt(t)
			for _, each := range renamed {
				rename(t, root, each[0], each[1])
			}

			printed := succeed(t, "--baseline", "v1", "--all", root)
			var gate strings.Builder
			status := run([]string{"--check", "--baseline", "v1", "--fail-on", "low", root}, present, &gate, io.Discard)

			if want := "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 6\n"; !strings.Contains(printed, want) {
				t.Errorf("the comparison is\n%s\nwant it to contain\n%s", printed, want)
			}
			if status != 0 || !strings.Contains(gate.String(), "Status: ✅ PASSED\n") {
				t.Errorf("the gate exited %d and printed\n%s\nwant 0 and that it passed", status, gate.String())
			}
		})
	}
}

func TestAPackageInAnotherDirectoryIsAnotherPackage(t *testing.T) {
	move := func(from, to string) func(t *testing.T, root string) {
		return func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "mv", from, to)
		}
	}
	for name, test := range map[string]struct {
		change func(t *testing.T, root string)
		want   []string
	}{
		"moved in its module": {
			func(t *testing.T, root string) {
				t.Helper()
				move("shop/internal/web", "shop/internal/site")(t, root)
			},
			[]string{
				"New: 3\n  Resolved: 4\n  Worsened: 0\n  Unchanged: 2\n",
				"New Issues:\n  - [High] Cascading Change Risk: ./shop/internal/site → ./shop/internal/rates\n",
				"Resolved Issues:\n  - [High] Cascading Change Risk: ./shop/internal/web → ./shop/internal/rates\n",
			},
		},
		"moved with its module, whose path stays": {
			move("shop", "store"),
			[]string{
				"New: 5\n  Resolved: 6\n  Worsened: 0\n  Unchanged: 0\n",
				"New Issues:\n  - [Low] High Afferent Coupling: 2 dependents → ./store/internal/rates\n",
				"Resolved Issues:\n  - [High] Cascading Change Risk: ./shop → ./shop/internal/rates\n",
			},
		},
		"taking the import paths of a module that is gone": {
			func(t *testing.T, root string) {
				t.Helper()
				git(t, root, "rm", "--quiet", "-r", "shop")
				rename(t, root, "example.com/tax", "example.com/shop")
				write(t, filepath.Join(root, "tax", "internal", "rates", "r.go"), "package rates\n")
			},
			[]string{"New: 0\n  Resolved: 6\n", "\n  - [Medium] High Afferent Coupling: 2 dependents → ./shop/internal/rates\n"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := suiteAt(t)
			test.change(t, root)

			printed := succeed(t, "--baseline", "v1", "--all", root)

			for _, want := range test.want {
				if !strings.Contains(printed, want) {
					t.Errorf("the comparison is\n%s\nwant it to contain\n%s", printed, want)
				}
			}
		})
	}
}

func TestTheComparisonSaysThatTheModulePathIsAnother(t *testing.T) {
	root := suiteAt(t)
	if printed := succeed(t, "--baseline", "v1", root); strings.Contains(printed, "module path") {
		t.Errorf("the comparison with no change of a module speaks of one:\n%s", printed)
	}

	rename(t, root, "example.com/shop", "example.com/shop/v2")
	write(t, filepath.Join(root, "tax", "internal", "fee", "go.mod"), "module example.com/tax/internal/fee\n") // split out, with its import path

	want := "\nNotes of the baseline:\n  - The module path of 4 packages is not the one of the baseline: example.com/shop/v2 where it was example.com/shop (3 packages) " +
		"and example.com/tax/internal/fee where it was example.com/tax (1 package). An issue is the same one in both when its packages are in the same directories.\n"
	if printed := succeed(t, "--baseline", "v1", root); !strings.Contains(printed, want) || !strings.Contains(printed, "\n  New: 0\n  Resolved: 0\n") {
		t.Errorf("the comparison is\n%s\nwant no issue new nor resolved, and\n%s", printed, want)
	}
}
