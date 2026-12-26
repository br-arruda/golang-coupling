package main

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// suite has two modules below the analyzed directory, and a package at the root of each. The first has an issue of each kind
// that names a package otherwise, and its module path sorts before that of the second one, and after it with a new name.
var suite = map[string]string{
	".coupling.toml":           "[thresholds]\nmax_dependents = 1\nmax_dependencies = 1\n[subdomains]\ncore = ['**/internal/rates']\n",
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
	root := t.TempDir()
	gittest.Init(t, root)
	files := maps.Clone(suite)
	var commits []gittest.Commit
	for _, value := range []string{"1", "2", "3", "4"} {
		files["shop/internal/web/w.go"] = suite["shop/internal/web/w.go"] + "\nconst Version = " + value + "\n"
		files["tax/tax.go"] = "package tax\n\nvar Fee = " + value + "\n"
		commits = append(commits, gittest.Commit{At: present.AddDate(0, -3, 0), Files: maps.Clone(files)})
	}
	gittest.Import(t, root, commits...)
	git(t, root, "reset", "--quiet", "--hard")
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
	t.Parallel()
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

// The file that git ignores imports a package by the path of now, and the revision has its module with another one.
func TestCodeThatGitIgnoresKeepsItsIssuesInAModuleWithAnotherPath(t *testing.T) {
	t.Parallel()
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".gitignore": "gen/\n", ".coupling.toml": "[subdomains]\ncore = ['rates']\n",
		"rates/r.go": "package rates\n\nvar Current int\n",
	})
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(root, "gen", "g.go"), "package gen\n\nimport \"example.com/shop/rates\"\n\nfunc Set() { rates.Current = 1 }\n")
	rename(t, root, "example.com/shop", "example.com/shop/v2")

	printed := succeed(t, "--baseline", "HEAD", root)
	gate := succeed(t, "--check", "--baseline", "HEAD", root)

	for _, want := range []string{
		"\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n",
		"\n  - 1 file that no revision has was taken as unchanged, with what the checkout has now, so what changed in such a file is not told: 1 that git ignores (gen/g.go).\n",
	} {
		if !strings.Contains(printed, want) {
			t.Errorf("the comparison is\n%s\nwant it to contain\n%s", printed, want)
		}
	}
	if !strings.Contains(gate, "Status: ✅ PASSED\n") {
		t.Errorf("the gate printed\n%s\nwant that it passed", gate)
	}
}

func TestAPackageInAnotherDirectoryIsAnotherPackage(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		change func(t *testing.T, root string)
		want   []string
	}{
		"moved in its module": {
			func(t *testing.T, root string) {
				t.Helper()
				git(t, root, "mv", "shop/internal/web", "shop/internal/site")
			},
			[]string{
				"New: 3\n  Resolved: 4\n  Worsened: 0\n  Unchanged: 2\n",
				"New Issues:\n  - [High] Cascading Change Risk: ./shop/internal/site → ./shop/internal/rates\n",
				"Resolved Issues:\n  - [High] Cascading Change Risk: ./shop/internal/web → ./shop/internal/rates\n",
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
	t.Parallel()
	root := suiteAt(t)
	if printed := succeed(t, "--baseline", "v1", root); strings.Contains(printed, "module path") {
		t.Errorf("the comparison with no change of a module speaks of one:\n%s", printed)
	}

	rename(t, root, "example.com/shop", "example.com/shop/v2")
	write(t, filepath.Join(root, "tax", "internal", "fee", "go.mod"), "module example.com/tax/internal/fee\n") // split out, with its import path

	want := "\nNotes of the baseline:\n  - The module path of 4 packages is not the one of the baseline: example.com/shop/v2 where it was example.com/shop (3 packages) " +
		"and example.com/tax/internal/fee where it was example.com/tax (1 package). An issue is looked for at the baseline by the directories of its packages first.\n"
	if printed := succeed(t, "--baseline", "v1", root); !strings.Contains(printed, want) || !strings.Contains(printed, "\n  New: 0\n  Resolved: 0\n") {
		t.Errorf("the comparison is\n%s\nwant no issue new nor resolved, and\n%s", printed, want)
	}
}

// The coupling that only the history shows is none of these: git gives the commits of a directory, and not where its files were.
func TestAModuleInAnotherDirectoryKeepsItsIssuesUnlessItsPathIsAnotherToo(t *testing.T) {
	t.Parallel()
	const kept, lost = "\n  New: 0\n  Resolved: 1\n  Worsened: 0\n  Unchanged: 5\n", "\n  New: 5\n  Resolved: 6\n  Worsened: 0\n  Unchanged: 0\n"
	const history = "Resolved Issues:\n  - [Medium] Hidden Coupling (diagnostic): ./shop/internal/web → ./tax\n"
	for name, test := range map[string]struct {
		moves   [][2]string
		renamed string
		status  int
		want    []string
	}{
		"moved alone": {moves: [][2]string{{"shop", "store"}}, want: []string{kept, history, "\nNotes of the baseline:\n" +
			"  - 3 packages are in other directories than at the baseline, with the same import paths (./store where it was ./shop, " +
			"./store/internal/rates where it was ./shop/internal/rates and ./store/internal/web where it was ./shop/internal/web). " +
			"An issue that the directories do not find there is looked for by the import paths of its packages.\n"}},
		"two modules that swapped their directories": {moves: [][2]string{{"shop", "other"}, {"tax", "shop"}, {"other", "tax"}}, want: []string{
			kept, history, "\n  - The module path of 2 packages is not the one of the baseline: ", "\n  - 5 packages are in other directories "}},
		"moved with another path, so that nothing ties it to what it was": {moves: [][2]string{{"shop", "store"}}, renamed: "example.com/store", status: 1,
			want: []string{lost, "\n  - [High] Cascading Change Risk: ./store → ./store/internal/rates\n", "\n  - [High] Cascading Change Risk: ./shop → ./shop/internal/rates\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			root := suiteAt(t)
			for _, each := range test.moves {
				git(t, root, "mv", each[0], each[1])
			}
			if test.renamed != "" {
				rename(t, root, "example.com/shop", test.renamed)
			}

			printed := succeed(t, "--baseline", "v1", "--all", root)
			status := run([]string{"--check", "--baseline", "v1", root}, present, io.Discard, io.Discard)

			for _, want := range test.want {
				if !strings.Contains(printed, want) {
					t.Errorf("the comparison is\n%s\nwant it to contain\n%s", printed, want)
				}
			}
			if status != test.status {
				t.Errorf("the gate exited %d, want %d", status, test.status)
			}
		})
	}
}
