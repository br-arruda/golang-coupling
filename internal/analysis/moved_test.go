package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// hall has a package of three files that another one uses, with a test, and a small one.
var hall = map[string]string{
	"go.mod":         "module example.com/hall\n\ngo 1.24\n",
	"desk/a.go":      "package desk\n\nfunc A() {}\n",
	"desk/b.go":      "package desk\n\nfunc B() {}\n",
	"desk/c.go":      "package desk\n\nfunc C() {}\n",
	"desk/a_test.go": "package desk\n",
	"door/d.go":      "package door\n\nimport \"example.com/hall/desk\"\n\nfunc Open() { desk.A() }\n",
	"lamp/l.go":      "package lamp\n",
}

func committedHall(t *testing.T) string {
	t.Helper()
	root := realDirectory(t)
	gittest.Init(t, root)
	gittest.Import(t, root, gittest.Commit{At: present.AddDate(0, -2, 0), Files: hall})
	gittest.CheckOut(t, root)
	git(t, root, "tag", "v1")
	return root
}

// put moves a file, and gives it the package clause of the directory where it goes. It tells git nothing.
func put(t *testing.T, root, from, to string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(from)))
	if err != nil {
		t.Fatal(err)
	}
	_, declared, _ := strings.Cut(string(text), "\n")
	write(t, filepath.Join(root, filepath.FromSlash(to)), "package "+filepath.Base(filepath.Dir(filepath.FromSlash(to)))+"\n"+declared)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(from))); err != nil {
		t.Fatal(err)
	}
}

func movesIn(t *testing.T, path, name string) (moves []coupling.PackageMove, notes string) {
	t.Helper()
	options := analysis.Options{Path: path, AllIssues: true, Present: present}
	revision, err := analysis.RevisionOf(options, name)
	if err != nil {
		t.Fatal(err)
	}
	now, err := revision.Now()
	if err != nil {
		t.Fatal(err)
	}
	then, err := revision.Run(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	_, reviewed, err := revision.Review(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reviewed.Moves, then.Moves) {
		t.Errorf("the review has the moves %v, and the comparison %v", reviewed.Moves, then.Moves)
	}
	for _, each := range then.Manifest.Notes {
		notes += each.Name + ": " + each.Text + "\n"
	}
	return then.Moves, notes
}

func TestAPackageCameFromWhereMostOfItsFilesWereAtTheRevision(t *testing.T) {
	t.Parallel()
	move := func(t *testing.T, root string, files ...string) {
		t.Helper()
		for i := 0; i < len(files); i += 2 {
			put(t, root, files[i], files[i+1])
		}
	}
	whole := []string{"desk/a.go", "table/a.go", "desk/b.go", "table/b.go", "desk/c.go", "table/c.go"}
	for name, test := range map[string]struct {
		change func(t *testing.T, root string)
		inside string
		want   []coupling.PackageMove
	}{
		"nothing moved": {change: func(t *testing.T, root string) {
			t.Helper()
			write(t, filepath.Join(root, "new", "n.go"), "package new\n")
		}},
		"the whole package": {change: func(t *testing.T, root string) { t.Helper(); move(t, root, whole...) },
			want: []coupling.PackageMove{{Was: "./desk", Now: "./table"}}},
		"the whole package, in a commit": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, whole...)
			git(t, root, "add", "--all")
			git(t, root, "commit", "--quiet", "--message", "a move")
		}, want: []coupling.PackageMove{{Was: "./desk", Now: "./table"}}},
		"split in two": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, "desk/a.go", "table/a.go", "desk/b.go", "table/b.go", "desk/c.go", "chair/c.go")
		}, want: []coupling.PackageMove{{Was: "./desk", Now: "./chair"}, {Was: "./desk", Now: "./table"}}},
		"a file of it": {change: func(t *testing.T, root string) { t.Helper(); move(t, root, "desk/c.go", "chair/c.go") },
			want: []coupling.PackageMove{{Was: "./desk", Now: "./chair"}}},
		"a file of it to a package with as many": {change: func(t *testing.T, root string) { t.Helper(); move(t, root, "desk/c.go", "lamp/c.go") }},
		"two joined in one that was there": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, "desk/a.go", "lamp/a.go", "desk/b.go", "lamp/b.go", "desk/c.go", "lamp/c.go")
		}, want: []coupling.PackageMove{{Was: "./desk", Now: "./lamp"}}},
		"two joined in a new one": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, append(slices.Clone(whole), "lamp/l.go", "table/l.go")...)
		}, want: []coupling.PackageMove{{Was: "./desk", Now: "./table"}}},
		"half of a package from each of two": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, "desk/c.go", "table/c.go", "lamp/l.go", "table/l.go")
		}},
		"below the analyzed directory": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, "desk/a.go", "desk/top/a.go", "desk/b.go", "desk/top/b.go")
		}, inside: "desk", want: []coupling.PackageMove{{Was: ".", Now: "./top"}}},
		"from outside the analyzed directory": {change: func(t *testing.T, root string) { t.Helper(); move(t, root, "lamp/l.go", "desk/lamp/l.go") }, inside: "desk"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := committedHall(t)
			test.change(t, root)

			got, notes := movesIn(t, filepath.Join(root, test.inside), "v1")

			if !slices.Equal(got, test.want) || strings.Contains(notes, "moves-not-read") {
				t.Errorf("the packages that moved are %v, want %v, and the notes\n%s", got, test.want, notes)
			}
		})
	}
}

// A package that a clone cannot tell to have moved is told as one that may have, and only when there is one.
func TestWhereThePackagesWereIsSaidNotToBeKnownInAShallowClone(t *testing.T) {
	t.Parallel()
	root := committedHall(t)
	for _, directory := range []string{"table", "rack"} {
		for _, file := range []string{"a", "b", "c"} {
			if directory == "table" {
				put(t, root, "desk/"+file+".go", "table/"+file+".go")
			} else {
				write(t, filepath.Join(root, "rack", file+".go"), "package rack\n")
			}
		}
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a change")
	}
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, root, "clone", "--quiet", "--no-local", "--depth", "1", ".", clone)
	git(t, clone, "fetch", "--quiet", "--depth", "1", "origin", "tag", "v1")

	moves, notes := movesIn(t, clone, "v1")

	if want := "moves-not-read: Whether 2 packages with files that are not at the revision (./rack, ./table) came from another directory is not known, " +
		"because the repository is a shallow clone that does not have every commit since the revision. An issue of one that did is told as new, and as resolved where it was.\n"; len(moves) > 0 || !strings.Contains(notes, want) {
		t.Errorf("the packages that moved are %v, and the notes\n%s\nwant none, and\n%s", moves, notes, want)
	}
	if _, notes := movesIn(t, clone, "HEAD"); strings.Contains(notes, "moves-not-read") {
		t.Errorf("with nothing changed the notes are\n%s", notes)
	}
}

// The code that git ignores is where the package is now, so what the revision did with it is as unknown as in a package that stayed.
func TestACouplingWithGeneratedCodeOfAPackageThatMovedIsNotComparedAsOneOfAPackageThatStayed(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod": "module example.com/hall\n\ngo 1.24\n", ".gitignore": "gen.go\n", ".coupling.toml": "[subdomains]\ncore = ['desk', 'table']\n",
		"desk/a.go": "package desk\n\nfunc A() {}\n", "desk/b.go": "package desk\n\nfunc B() {}\n",
		"door/d.go": "package door\n\nimport \"example.com/hall/desk\"\n\nfunc Open() { desk.State = 1 }\n",
	}
	const generated = "// Code generated by a tool. DO NOT EDIT.\n\npackage %s\n\nvar State int\n"
	for _, hasMoved := range []bool{false, true} {
		root := realDirectory(t)
		gittest.Init(t, root)
		gittest.Import(t, root, gittest.Commit{At: present.AddDate(0, -2, 0), Files: files})
		gittest.CheckOut(t, root)
		place := "desk"
		if hasMoved {
			place = "table"
			put(t, root, "desk/a.go", "table/a.go")
			put(t, root, "desk/b.go", "table/b.go")
			write(t, filepath.Join(root, "door", "d.go"), "package door\n\nimport \"example.com/hall/table\"\n\nfunc Open() { table.State = 1 }\n")
		}
		write(t, filepath.Join(root, place, "gen.go"), fmt.Sprintf(generated, place))

		now, then, _, _ := comparedWith(t, root, "HEAD")
		changed := balance.Compare(then.Report, now.Report, then.Moves...).SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		if len(now.Report.Issues) == 0 || len(changed.New)+len(changed.Worsened)+len(changed.Resolved) > 0 {
			t.Errorf("moved: %t: the comparison is\n%+v\nwant nothing new, worse nor resolved", hasMoved, changed)
		}
	}
}
