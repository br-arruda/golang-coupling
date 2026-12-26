package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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
	"lamp/l.go":      "package lamp\n\nfunc L() {}\n",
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

func movesIn(t *testing.T, path, name string) []coupling.PackageMove {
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
	if !reflect.DeepEqual(reviewed.Moves, then.Moves) {
		t.Errorf("the review has the moves %v, and the comparison %v", reviewed.Moves, then.Moves)
	}
	return then.Moves.Pairs()
}

func TestAPackageCameFromWhereWhatItDeclaresWasAtTheRevision(t *testing.T) {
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
		"a file of one, and the whole of another": {change: func(t *testing.T, root string) {
			t.Helper()
			move(t, root, "desk/c.go", "table/c.go", "lamp/l.go", "table/l.go")
		}, want: []coupling.PackageMove{{Was: "./lamp", Now: "./table"}}},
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

			if got := movesIn(t, filepath.Join(root, test.inside), "v1"); !slices.Equal(got, test.want) {
				t.Errorf("the packages that moved are %v, want %v", got, test.want)
			}
		})
	}
}

// Only what is there on the two sides is read, so a clone needs none of the commits between them.
func TestAPackageThatMovedIsKnownInAShallowClone(t *testing.T) {
	t.Parallel()
	root := committedHall(t)
	for _, file := range []string{"a", "b", "c"} {
		put(t, root, "desk/"+file+".go", "table/"+file+".go")
	}
	for range 2 {
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--allow-empty", "--message", "a change")
	}
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, root, "clone", "--quiet", "--no-local", "--depth", "1", ".", clone)
	git(t, clone, "fetch", "--quiet", "--depth", "1", "origin", "tag", "v1")

	if got, want := movesIn(t, clone, "v1"), (coupling.PackageMove{Was: "./desk", Now: "./table"}); !slices.Equal(got, []coupling.PackageMove{want}) {
		t.Errorf("the packages that moved are %v, want %v", got, want)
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
		changed := balance.Compare(then.Report, now.Report, then.Moves.Pairs()...).SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		if len(now.Report.Issues) == 0 || len(changed.New)+len(changed.Worsened)+len(changed.Resolved) > 0 {
			t.Errorf("moved: %t: the comparison is\n%+v\nwant nothing new, worse nor resolved", hasMoved, changed)
		}
	}
}
