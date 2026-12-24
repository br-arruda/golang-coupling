package churn_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// readings are all that is read of a repository through its index.
type readings struct {
	Absent      churn.Absent
	Uncommitted []string
	Differences []churn.Difference
	Ignored     []string
	Changed     [][]string
}

func readingsOf(t *testing.T, directory string) readings {
	t.Helper()
	root, absent, notListed := churn.NotCheckedOut(directory)
	uncommitted, noStatus := churn.Uncommitted(root, ".")
	differences, noDifference := revisionOf(t, directory, "HEAD~1").Differences()
	ignored, notAsked := churn.Ignored(root, []string{"b/gen.go", "a/gen.go", "a/kept/gen.go", "a/new.go"})
	branch, noBranch := churn.BranchOf(directory, 6, present)
	changed, noChange := branch.Changed(".")
	if err := errors.Join(notListed, noStatus, noDifference, notAsked, noBranch, noChange); err != nil {
		t.Fatal(err)
	}
	return readings{absent, uncommitted, differences, ignored, changed}
}

// manyFiles is a repository with files at several depths, of which some directories have the same content.
func manyFiles(t *testing.T, options ...string) repository {
	t.Helper()
	isolateGit(t)
	r := repository{t: t, dir: t.TempDir()}
	r.git(append([]string{"init", "--quiet", "--initial-branch=main"}, options...)...)
	files := map[string]string{"go.mod": "module example.com/a\n", ".gitignore": "gen.go\n", "a/" + strings.Repeat("long", 40) + "/a.go": "package a\n"}
	for _, directory := range []string{"a", "a-b", "a.b", "b", "b/deep", "b/deep/er", "c", "c/deep", "c/deep/er", "sub", "z"} {
		for _, file := range []string{"a.go", "é.go", "link", "sdir", "z.go"} {
			files[directory+"/"+file] = "package " + file + "\n"
		}
	}
	r.put(files)
	r.commit(daysAgo(9))
	r.change("a/a.go", "b/deep/a.go", "a/kept/gen.go")
	r.git("add", "--force", "a", "b")
	r.git("update-index", "--chmod=+x", "b/deep/z.go")
	r.git("commit", "--quiet", "--message", "a program and a file that is ignored")
	r.git("reset", "--quiet", "--hard")
	return r
}

// sparseIndex leaves in the checkout only these directories, and in the index one entry for each of the others.
func sparseIndex(r repository, directories ...string) repository {
	r.git("sparse-checkout", "init", "--cone", "--sparse-index")
	r.git(append([]string{"sparse-checkout", "set"}, directories...)...)
	return r
}

func TestAnIndexOfAnyFormIsReadAsOneWithEveryFileInOnePart(t *testing.T) {
	whole := func(r repository) { r.git("sparse-checkout", "init", "--cone", "--no-sparse-index") }
	inOnePart := func(r repository) { r.git("update-index", "--no-split-index") }
	changes := func(r repository) {
		r.git("rm", "--quiet", "a/link")
		r.change("a/a.go", "a/new.go", "a/gen.go")
		r.git("add", "a")
		r.git("add", "--force", "a/gen.go")
		r.git("rm", "--quiet", "--cached", "a/kept/gen.go")
		r.put(map[string]string{"a/z.go": "package changed\n"})
		r.git("add", "a/z.go")
		r.put(map[string]string{"a/z.go": "package z.go\n"}) // which is staged with another text
	}
	inTwoParts := func(r repository) {
		r.git("config", "splitIndex.maxPercentChange", "100")
		r.git("update-index", "--split-index")
		changes(r)
		r.git("rm", "--quiet", "-r", "b/deep", "z/z.go")
		r.change("b/deep.go", "go.mod")
		r.git("add", "b", "go.mod")
	}
	isUsual := func(r repository) bool { // it has the path of a file that did not change, and of no directory
		index := filesIn(t, filepath.Join(r.dir, ".git"))["index"]
		return strings.Contains(index, ".b/a.go\x00") && !strings.Contains(index, "z/\x00")
	}
	for name, test := range map[string]struct {
		options []string
		prepare func(r repository)
		plain   func(r repository)
	}{
		"sparse":                {nil, func(r repository) { sparseIndex(r, "a", "c/deep") }, whole},
		"sparse, with changes":  {nil, func(r repository) { sparseIndex(r, "a", "c/deep"); changes(r) }, whole},
		"sparse, of the form 4": {nil, func(r repository) { sparseIndex(r, "a"); r.git("update-index", "--index-version", "4"); changes(r) }, whole},
		"sparse, with SHA-256":  {[]string{"--object-format=sha256"}, func(r repository) { sparseIndex(r, "a"); changes(r) }, whole},
		"sparse, with a file that is there against the rules": {nil, func(r repository) { sparseIndex(r, "a"); r.change("c/new.go") }, whole},
		"in two parts":                   {nil, inTwoParts, inOnePart},
		"in two parts, with SHA-256":     {[]string{"--object-format=sha256"}, inTwoParts, inOnePart},
		"in two parts, of the form 4":    {nil, func(r repository) { r.git("update-index", "--index-version", "4"); inTwoParts(r) }, inOnePart},
		"in two parts, as it was shared": {nil, func(r repository) { r.git("update-index", "--split-index") }, inOnePart},
	} {
		t.Run(name, func(t *testing.T) {
			r := manyFiles(t, test.options...)
			test.prepare(r)
			if isUsual(r) {
				t.Fatal("the index has the usual form")
			}

			got := readingsOf(t, r.dir)

			test.plain(r)
			if !isUsual(r) {
				t.Fatal("git left the index in its form")
			}
			if want := readingsOf(t, r.dir); !reflect.DeepEqual(got, want) {
				t.Errorf("what is read is\n%+v\nwant, as of the same index in the usual form,\n%+v", got, want)
			}
		})
	}
}

// Git takes a file with the size and the date that the index has as the same, but for one that changed when the index was
// written or later, which it compares.
func TestAFileThatChangedInTheMomentOfASparseIndexIsAChange(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	file, index := filepath.Join(r.dir, "a", "a.go"), filepath.Join(r.dir, ".git", "index")
	moment := time.Now().Add(-time.Hour).Truncate(time.Second)
	set := func(path string) {
		if err := os.Chtimes(path, moment, moment); err != nil {
			t.Fatal(err)
		}
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	r.git("config", "core.trustctime", "false")
	set(file)
	r.git("update-index", "--refresh")
	r.put(map[string]string{"a/a.go": strings.ToUpper(string(text))})
	set(file)
	set(index)

	if got, err := churn.Uncommitted(r.dir, "."); err != nil || !reflect.DeepEqual(got, []string{"a/a.go"}) {
		t.Errorf("the files that are not as committed are %q (error %v), want a/a.go", got, err)
	}
}

func TestASparseIndexWhoseListsAPartialCloneLacksIsToldWithTheRemedy(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	r.git("config", "remote.origin.promisor", "true")
	command := exec.Command("git", "pack-objects", "--quiet", filepath.Join(r.dir, ".git", "kept"))
	command.Dir, command.Stdin = r.dir, strings.NewReader(r.git("rev-parse", "HEAD", "HEAD^{tree}")+"\n")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	packs, _ := filepath.Glob(filepath.Join(r.dir, ".git", "kept-*"))
	objects := filepath.Join(r.dir, ".git", "objects")
	if err := errors.Join(os.RemoveAll(objects), os.MkdirAll(filepath.Join(objects, "pack"), 0o750)); err != nil {
		t.Fatal(err)
	}
	for _, pack := range packs {
		if err := os.Rename(pack, filepath.Join(objects, "pack", strings.Replace(filepath.Base(pack), "kept", "pack", 1))); err != nil {
			t.Fatal(err)
		}
	}

	_, _, err := churn.NotCheckedOut(r.dir)

	wantPartial(t, err, "lists of the files in directories (at least 4)")
}

func TestAnIndexOfAnUnknownFormIsAnErrorOfGit(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	file := filepath.Join(r.dir, ".git", "index")
	index, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"a later form":           "DIRC\x00\x00\x00\x05" + string(index[8:]),
		"a part of a later git":  strings.Replace(string(index), "sdir\x00", "next\x00\x00\x00\x00sdir\x00", 1),
		"half of it":             string(index[:len(index)/2]) + "sdir\x00",
		"more files than it has": "DIRC\x00\x00\x00\x03\xff\xff\xff\xff" + string(index[12:]),
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := churn.NotCheckedOut(r.dir); !errors.Is(err, churn.ErrGitFailed) || !strings.Contains(err.Error(), "the index of the repository: ") {
			t.Errorf("of %s the error is %v, want one that names the index", name, err)
		}
	}
}
