package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// twoCommits is a repository with a package that many write in and that is volatile, and with these files before and after its last commit.
// An empty text is of no file: it takes one away.
func twoCommits(t *testing.T, before, after map[string]string) string {
	t.Helper()
	root := t.TempDir()
	gittest.Init(t, root)
	files := map[string]string{
		"go.mod": "module ex.com/m\n\ngo 1.22\n", ".coupling.toml": "[subdomains]\ncore = ['store', 'big', 'large']\nsupporting = ['old', 'fresh', 'pkg/**', 'lib/**']\n",
		"store/s.go": "package store\n\ntype T struct{ N, M int }\n\nvar State, Other T\n",
	}
	maps.Copy(files, before)
	first := gittest.Commit{At: present.AddDate(0, -1, 0), Files: withText(files)}
	second := gittest.Commit{At: present.AddDate(0, 0, -1), Files: withText(after)}
	for name, text := range after {
		if text == "" {
			second.Removed = append(second.Removed, name)
		}
	}
	gittest.Import(t, root, first, second)
	gittest.CheckOut(t, root)
	return root
}

func withText(files map[string]string) map[string]string {
	files = maps.Clone(files)
	maps.DeleteFunc(files, func(_, text string) bool { return text == "" })
	return files
}

// ratchetOf is what the gate says of the last commit, with this exit code.
func ratchetOf(t *testing.T, root string, want int) string {
	t.Helper()
	var stdout, stderr strings.Builder
	if status := run([]string{"--check", "--baseline", "HEAD~1", root}, present, &stdout, &stderr); status != want {
		t.Fatalf("the gate exited %d; want %d:\n%s%s", status, want, stdout.String(), stderr.String())
	}
	return stdout.String()
}

// writing is a file whose function writes in another package.
func writing(name, function, write string) string {
	return "package " + name + "\n\nimport \"ex.com/m/store\"\n\nfunc " + function + "() { " + write + " }\n"
}

// Names of files that are common in Go say nothing of a package. Were it enough to share them, the High issue of one that a commit
// removed would excuse that of other code.
func TestOtherCodeInFilesWithTheSameNamesPaysForItsIssue(t *testing.T) {
	t.Parallel()
	const old, other = "store.State.N = 1", "println(1); store.Other.M = 2"
	functions := func(name, prefix string, count int) string {
		text := "package " + name + "\n"
		for at := range count {
			text += fmt.Sprintf("\nfunc %s%d() {}\n", prefix, at)
		}
		return text
	}
	for name, test := range map[string]struct{ before, after map[string]string }{
		"one file": {
			map[string]string{"old/types.go": writing("old", "Run", old)},
			map[string]string{"old/types.go": "", "fresh/types.go": writing("fresh", "Run", other)},
		},
		"three of five, with the issue in another": {
			map[string]string{
				"old/doc.go": "// Package old is it.\npackage old\n", "old/types.go": "package old\n\ntype Order struct{ Lines int }\n",
				"old/util.go": "package old\n\nfunc total() int { return 1 }\n", "old/b.go": writing("old", "Run", old), "old/c.go": "package old\n\nvar rate = 2\n",
			},
			map[string]string{
				"old/doc.go": "", "old/types.go": "", "old/util.go": "", "old/b.go": "", "old/c.go": "",
				"fresh/doc.go": "// Package fresh is other.\npackage fresh\n", "fresh/types.go": "package fresh\n\ntype Letter struct{ To string }\n",
				"fresh/util.go": "package fresh\n\nfunc send() string { return \"\" }\n", "fresh/a.go": writing("fresh", "Post", other), "fresh/d.go": "package fresh\n\nvar box = 'x'\n",
			},
		},
		"two equal stubs of three files": {
			map[string]string{"old/doc.go": "package it\n", "old/types.go": "package it\n\ntype Kind int\n", "old/run.go": writing("it", "Run", old)},
			map[string]string{
				"old/doc.go": "", "old/types.go": "", "old/run.go": "",
				"fresh/doc.go": "package it\n", "fresh/types.go": "package it\n\ntype Kind int\n", "fresh/post.go": writing("it", "Post", other),
			},
		},
		"too many functions": {
			map[string]string{"big/doc.go": "package big\n", "big/types.go": "package big\n\ntype A int\n", "big/order.go": functions("big", "Order", 250)},
			map[string]string{
				"big/doc.go": "", "big/types.go": "", "big/order.go": "",
				"large/doc.go": "package large\n", "large/types.go": "package large\n\ntype B int\n", "large/parse.go": functions("large", "Parse", 320),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			gate := ratchetOf(t, twoCommits(t, test.before, test.after), 1)

			wantSaidOnce(t, gate, "\nNew issues: 1 (fail-on: High or higher)\n", "Status: ❌ FAILED")
		})
	}
}

// template is a package as each of a family has it, but for the function that is its own.
func template(name, function, write string) string {
	text := "package " + name + "\n\nimport \"ex.com/m/store\"\n\ntype Repository struct{ rows map[int]string }\n\n" +
		"func NewRepository() *Repository { return &Repository{rows: map[int]string{}} }\n\n"
	for _, each := range []string{"Get(id int) string { return r.rows[id] }", "Create(id int, row string) { r.rows[id] = row }", "Delete(id int) { delete(r.rows, id) }", "Count() int { return len(r.rows) }"} {
		text += "func (r *Repository) " + each + "\n\n"
	}
	return text + "func " + function + "() { " + write + " }\n"
}

// What a package that stays declares as well is of the family, and no sign that the one that came is the one that went.
func TestAnotherPackageOfTheSameTemplatePaysForItsIssue(t *testing.T) {
	t.Parallel()
	before := map[string]string{"old/repository.go": template("old", "Ship", "store.State.N = 1"), "pkg/product/repository.go": template("product", "Price", "store.State.N++")}
	root := twoCommits(t, before, map[string]string{"old/repository.go": "", "fresh/repository.go": template("fresh", "Overdue", "store.Other.M = 2")})

	wantSaidOnce(t, ratchetOf(t, root, 1), "\nNew issues: 1 (fail-on: High or higher)\n", "Status: ❌ FAILED")
}

// Generated code is alike in packages that have nothing else in common, so its move is not known. A person who knows it is told where to look.
func TestGeneratedCodeThatMovedIsNamedWhereItsIssueIsNew(t *testing.T) {
	t.Parallel()
	generated := func(name string) string {
		return "// Code generated by it. DO NOT EDIT.\n\npackage " + name + "\n\nvar Last int\n"
	}
	write := func(name string) string {
		return "package old\n\nimport \"ex.com/m/" + name + "\"\n\nfunc Run() { " + filepath.Base(name) + ".Last = 1 }\n"
	}
	root := twoCommits(t, map[string]string{"big/pb.go": generated("big"), "old/run.go": write("big")},
		map[string]string{"big/pb.go": "", "large/pb.go": generated("large"), "old/run.go": write("large")})

	wantSaidOnce(t, ratchetOf(t, root, 1), "\nNew issues: 1 (fail-on: High or higher)\n",
		"Issues of the same kinds are told as resolved with packages that are no more (./big) and as new with others that the baseline does not have (./large). ")
}

// A file that git ignores is not of the revision, so what wrote in it is not known. That excuses the package that did, and no other.
func TestOtherCodeInAFileWithTheSameNamePaysForItsIssueWhereTheOldOneIsNotKnown(t *testing.T) {
	t.Parallel()
	root := twoCommits(t,
		map[string]string{".gitignore": "gen.go\n", "old/types.go": writing("old", "Run", "store.GenA.N = 1")},
		map[string]string{"old/types.go": "", "fresh/types.go": writing("fresh", "Run", "store.State.N = 1")})
	if err := os.WriteFile(filepath.Join(root, "store", "gen.go"), []byte("package store\n\nvar GenB T\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	gate := ratchetOf(t, root, 1)

	wantSaidOnce(t, gate, "\nNew issues: 1 (fail-on: High or higher)\n", "Status: ❌ FAILED")
}

// With two modules of one path, nothing tells of which one an import is, and one issue of it excuses another of the same import. It is one
// all the same: a package that is where it was keeps its own, and those that took files out of it have new ones.
func TestAnImportThatMayBeOfTwoPackagesPaysForOnePackageOnly(t *testing.T) {
	t.Parallel()
	const state = "package state\n\nvar V int\n"
	write := func(name, function string) string {
		return "package " + name + "\n\nimport \"ex.com/m/deep/x/state\"\n\nfunc " + function + "() { state.V = 1 }\n"
	}
	before := map[string]string{
		".coupling.toml": "[subdomains]\ncore = ['a/deep/x/state']\n",
		"a/go.mod":       "module ex.com/m\n\ngo 1.22\n", "z/go.mod": "module ex.com/m\n\ngo 1.22\n", "a/deep/x/state/s.go": state, "z/deep/x/state/s.go": state,
		"go.mod": "", "store/s.go": "", "c/go.mod": "module ex.com/c\n\ngo 1.22\n\nrequire ex.com/m v0.0.0\n",
		"c/zz/yy/use/a.go": write("use", "A"), "c/zz/yy/use/doc.go": "package use\n\ntype Doc int\n", "c/zz/yy/use/types.go": "package use\n\ntype Types int\n",
		"c/zz/yy/use/util.go": "package use\n\ntype Util int\n",
	}
	after := map[string]string{
		"c/zz/yy/use/doc.go": "", "c/zz/yy/use/types.go": "", "c/zz/yy/use/util.go": "",
		"c/zz/yy/m1/doc.go": write("m1", "One"), "c/zz/yy/m2/types.go": write("m2", "Two"), "c/zz/yy/m3/util.go": write("m3", "Three"),
	}

	gate := ratchetOf(t, twoCommits(t, before, after), 1)

	wantSaidOnce(t, gate, "Status: ❌ FAILED", "./c/zz/yy/m1 → ", "./c/zz/yy/m2 → ", "./c/zz/yy/m3 → ")
}

// A package is the same one by what it declares, whatever its files are called and however many move together.
func TestAPackageWithAnotherNameKeepsItsIssue(t *testing.T) {
	t.Parallel()
	three := func(directory string, names [3]string, isThere bool) map[string]string {
		files := map[string]string{}
		for at, name := range names {
			run, kind := writing(name, "Run", fmt.Sprintf("store.State.N = %d", at)), "package "+name+"\n\ntype Kind int\n"
			if !isThere {
				run, kind = "", ""
			}
			files[directory+"/"+name+"/doc.go"], files[directory+"/"+name+"/types.go"] = kind, run
		}
		return files
	}
	with := func(files map[string]string, others map[string]string) map[string]string {
		files = maps.Clone(files)
		maps.Copy(files, others)
		return files
	}
	was, is := [3]string{"x", "y", "b"}, [3]string{"x2", "y2", "b2"}
	const write = "store.State.N = 1"
	for name, test := range map[string]struct{ before, after map[string]string }{
		"three with the same names of files": {three("pkg", was, true), with(three("pkg", was, false), three("lib", is, true))},
		"a file with the name of the package": {
			map[string]string{"old/old.go": writing("old", "Run", write)}, map[string]string{"old/old.go": "", "fresh/fresh.go": writing("fresh", "Run", write)},
		},
		"one file that gets another beside it": {
			map[string]string{"old/run.go": writing("old", "Run", write)},
			map[string]string{"old/run.go": "", "fresh/run.go": writing("fresh", "Run", write), "fresh/more.go": "package fresh\n\ntype More struct{ Lines, Taxes, Rates, Fees int }\n"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			gate := ratchetOf(t, twoCommits(t, test.before, test.after), 0)

			wantSaidOnce(t, gate, "\nNew issues: 0 (fail-on: High or higher)\n", "Status: ✅ PASSED")
		})
	}
}

// Only what is there on the two sides is compared, so nothing depends on the commits between them, nor on a merge that did the move.
func TestAPackageThatAMergeMovedKeepsItsIssue(t *testing.T) {
	t.Parallel()
	commit := func(t *testing.T, root, file, text string) {
		t.Helper()
		write(t, filepath.Join(root, filepath.FromSlash(file)), text)
		git(t, root, "add", file)
		git(t, root, "commit", "--quiet", "--message", file)
	}
	for name, test := range map[string]struct {
		// late is the file of a branch, and isMoved says whether the other one moved the package before the merge.
		late    string
		isMoved bool
		inMerge [2]string
	}{
		"the move":             {"side.txt", false, [2]string{"old", "fresh"}},
		"the file of a branch": {"old/late.go", true, [2]string{"old/late.go", "fresh/late.go"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := twoCommits(t, map[string]string{"old/run.go": writing("it", "Run", "store.State.N = 1")}, map[string]string{"note.txt": "x"})
			git(t, root, "tag", "v1")
			git(t, root, "checkout", "--quiet", "-b", "side")
			commit(t, root, test.late, "package it\n\ntype Late struct{ Lines, Taxes, Rates, Fees int }\n")
			git(t, root, "checkout", "--quiet", "main")
			if test.isMoved {
				git(t, root, "mv", "old", "fresh")
			}
			commit(t, root, "main.txt", "main")
			git(t, root, "-c", "merge.directoryRenames=false", "merge", "--quiet", "--no-ff", "--no-commit", "side")
			git(t, root, "mv", test.inMerge[0], test.inMerge[1])
			git(t, root, "commit", "--quiet", "--message", "a merge")

			gate := succeed(t, "--check", "--baseline", "v1", root)

			wantSaidOnce(t, gate, "\nNew issues: 0 (fail-on: High or higher)\n", "Status: ✅ PASSED")
		})
	}
}
