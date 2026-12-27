package churn_test

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// worktree checks out a revision in a directory of its own, as a project does to prepare one.
func (r repository) worktree(revision string) repository {
	r.t.Helper()
	beside := repository{t: r.t, dir: filepath.Join(r.t.TempDir(), "base")}
	r.git("worktree", "add", "--quiet", "--detach", beside.dir, revision)
	return beside
}

func (r repository) remove(names ...string) {
	r.t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(r.dir, filepath.FromSlash(name))); err != nil {
			r.t.Fatal(err)
		}
	}
}

// wantPrepared wants the directory to depart so from the revision, and gives all that is told of it.
func wantPrepared(t *testing.T, revision churn.Revision, directory string, missing, changed, mayDiffer []string) churn.Prepared {
	t.Helper()
	got, err := revision.PreparedIn(directory)
	if err != nil || !slices.Equal(got.Missing, missing) || !slices.Equal(got.Changed, changed) || !slices.Equal(got.MayDiffer, mayDiffer) {
		t.Errorf("%s lacks %q, has %q otherwise and maybe %q (error %v), want %q, %q and %q",
			directory, got.Missing, got.Changed, got.MayDiffer, err, missing, changed, mayDiffer)
	}
	return got
}

func TestADirectoryIsPreparedWhenItHasEveryFileOfTheRevisionAsGitHasIt(t *testing.T) {
	r := newRepository(t)
	r.put(map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n", "docs/with space é.md": "One.\n", "b/b.go": "package b\n", "b/c.go": "package b\n"})
	r.commit(daysAgo(9))
	r.git("tag", "v1")
	r.put(map[string]string{"a.go": "package now\n", "new.go": "package a\n"})
	r.commit(daysAgo(8))
	v1 := revisionOf(t, r.dir, "v1")

	base := r.worktree("v1")
	base.put(map[string]string{"gen/z.go": "package gen\n", "b/z.go": "package b\n"})
	got := wantPrepared(t, v1, base.dir, nil, nil, nil)
	if want := map[string]bool{"go.mod": true, "a.go": true, "docs/with space é.md": true, "b/b.go": true, "b/c.go": true}; !maps.Equal(got.Files, want) {
		t.Errorf("the files of the revision are %v, want %v", got.Files, want)
	}

	// What git was told not to look at is looked at, and so is a file with the same size and date.
	base.git("update-index", "--assume-unchanged", "a.go")
	base.git("update-index", "--skip-worktree", "docs/with space é.md")
	base.put(map[string]string{"a.go": "package z\n", "docs/with space é.md": "Two.\n"})
	base.remove("b/b.go", "b/c.go")
	base.put(map[string]string{"b/c.go/d.go": "package d\n"})
	wantPrepared(t, v1, base.dir, []string{"b/b.go"}, []string{"a.go", "b/c.go", "docs/with space é.md"}, nil)

	// A directory that is no checkout is looked at in the same way.
	plain := repository{t: t, dir: t.TempDir()}
	plain.put(map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n", "docs/with space é.md": "One.\n", "b": "no directory\n"})
	wantPrepared(t, v1, plain.dir, []string{"b/b.go", "b/c.go"}, nil, nil)
}

func TestAFileThatOnlyTheCheckoutWritesOtherwiseIsAsGitHasIt(t *testing.T) {
	r := newRepository(t)
	r.git("config", "filter.lfs.process", "exit 1")
	r.git("config", "filter.secret.clean", "tr a-z A-Z")
	r.put(map[string]string{
		".gitattributes": "*.lfs filter=lfs\n*.secret filter=secret\n", "a.go": "package a\n\nfunc F() {}\n", "id.go": "package id // $Id$\n",
		"mixed.txt": "one\r\ntwo\n",
	})
	for file, committed := range map[string]string{"same.lfs": pointerOf("large\n"), "other.lfs": pointerOf("large\n"), "word.secret": "WORD\n"} {
		r.put(map[string]string{"content": committed})
		r.git("update-index", "--add", "--cacheinfo", "100644,"+r.git("hash-object", "-w", "--no-filters", "content")+","+file)
	}
	r.remove("content")
	r.git("add", ".gitattributes", "a.go", "id.go", "mixed.txt")
	r.git("commit", "--quiet", "--message", "files that a checkout writes otherwise")
	base := repository{t: t, dir: t.TempDir()}
	base.put(map[string]string{
		".gitattributes": "*.lfs filter=lfs\r\n*.secret filter=secret\r\n", "a.go": "package a\r\n\r\nfunc F() {}\r\n", "id.go": "package id // $Id: 0123abc $\n",
		"mixed.txt": "one\r\ntwo\r\n", "same.lfs": "large\n", "other.lfs": "small\n", "word.secret": "word\n",
	})

	wantPrepared(t, revisionOf(t, r.dir, "HEAD"), base.dir, nil, []string{"other.lfs"}, []string{"word.secret"})
}

func TestALinkOfTheRevisionIsALinkOrAFileWithWhereItLeads(t *testing.T) {
	r := newRepository(t)
	r.put(map[string]string{"a.go": "package a\n", "to-a": "a.go"})
	toA := r.git("hash-object", "-w", "to-a")
	r.remove("to-a")
	r.git("add", "a.go")
	for _, each := range []string{"link.go", "file.go", "elsewhere.go", "text.go"} {
		r.git("update-index", "--add", "--cacheinfo", "120000,"+toA+","+each)
	}
	r.git("commit", "--quiet", "--message", "links")
	base := repository{t: t, dir: t.TempDir()}
	base.put(map[string]string{"b.go": "package a\n", "file.go": "a.go", "text.go": "package a\n"})
	for link, to := range map[string]string{"link.go": "a.go", "elsewhere.go": "b.go", "a.go": "b.go"} {
		if err := os.Symlink(to, filepath.Join(base.dir, link)); err != nil {
			t.Skipf("this system does not let the tests make a link: %v", err)
		}
	}

	wantPrepared(t, revisionOf(t, r.dir, "HEAD"), base.dir, nil, []string{"a.go", "elsewhere.go", "text.go"}, nil)
}

func TestADirectoryMayLackOnlyWhatASparseCheckoutLeavesOut(t *testing.T) {
	clone := sparseClone(t)
	base := clone.worktree("HEAD")
	base.lookOnlyIn("a")
	head := revisionOf(t, clone.dir, "HEAD")

	wantPrepared(t, head, base.dir, nil, nil, nil)

	clone.git("sparse-checkout", "disable")
	wantPrepared(t, head, base.dir, []string{"b/b.go", "b/deep/é.go", "c/c.go"}, nil, nil)
}

func TestASubmoduleThatIsThereIsAsTheRevisionNamesIt(t *testing.T) {
	inner := newRepository(t)
	inner.commitChange(daysAgo(9), "lib.go", "kept.go")
	r := repository{t: t, dir: t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	r.commitChange(daysAgo(9), "a.go")
	allowed := []string{"-c", "protocol.file.allow=always", "submodule", "--quiet"}
	r.git(append(allowed, "add", inner.dir, "sub")...)
	r.commit(daysAgo(8))
	head := revisionOf(t, r.dir, "HEAD")
	base := r.worktree("HEAD")

	if got := wantPrepared(t, head, base.dir, nil, nil, nil); len(got.Submodules) != 0 || got.Files["sub/lib.go"] {
		t.Errorf("a submodule that is not there is told as %+v", got)
	}
	base.git(append(allowed, "update", "--init")...)
	if got := wantPrepared(t, head, base.dir, nil, nil, nil); !reflect.DeepEqual(got.Submodules, []string{"sub"}) || !got.Files["sub/lib.go"] {
		t.Errorf("a submodule that is there is told as %+v", got)
	}
	sub := repository{t: t, dir: filepath.Join(base.dir, "sub")}
	sub.put(map[string]string{"lib.go": "package other\n"})
	sub.remove("kept.go")
	wantPrepared(t, head, base.dir, []string{"sub/kept.go"}, []string{"sub/lib.go"}, nil)
	sub.commit(daysAgo(7))
	wantPrepared(t, head, base.dir, nil, []string{"sub"}, nil)
}

func TestTheDirectoryThatIsLookedAtIsNotWritten(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go", "b.go")
	base := r.worktree("HEAD")
	base.change("a.go")
	for _, directory := range []string{r.dir, base.dir} {
		if err := os.Chtimes(filepath.Join(directory, "b.go"), present, present); err != nil {
			t.Fatal(err)
		}
	}
	before := []map[string]string{filesIn(t, r.dir), filesIn(t, base.dir)}

	wantPrepared(t, revisionOf(t, r.dir, "HEAD"), base.dir, nil, []string{"a.go"}, nil)

	if after := []map[string]string{filesIn(t, r.dir), filesIn(t, base.dir)}; !reflect.DeepEqual(after, before) {
		t.Error("a file of the repository or of the directory was written")
	}
}

func TestTheCommitThatIsCheckedOutIsToldOnlyOfTheRootOfACheckout(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/a.go")
	commit := r.git("rev-parse", "HEAD")
	base := r.worktree("HEAD")
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for directory, want := range map[string]string{r.dir: commit, base.dir: commit, filepath.Join(r.dir, "a"): "", t.TempDir(): ""} {
		if got, err := churn.CheckedOutIn(directory); got != want || err != nil {
			t.Errorf("in %s the commit %q is checked out (error %v), want %q", directory, got, err, want)
		}
	}
	if got, err := churn.CheckedOutIn(broken); got != "" || err == nil || !strings.Contains(err.Error(), "git") {
		t.Errorf("of a directory with a mark that git cannot read, the commit is %q (error %v), want an error", got, err)
	}
}
