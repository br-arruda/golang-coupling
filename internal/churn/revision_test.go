package churn_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func revisionOf(t *testing.T, path, name string) churn.Revision {
	t.Helper()
	revision, err := churn.RevisionOf(path, name)
	if err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestTheHistoryOfARevisionIsThatOfItsCommitsAlone(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(200), "old.go")
	r.commitChange(daysAgo(30), "a/a.go")
	r.git("tag", "--annotate", "--message", "a version", "v1")
	r.commitChange(daysAgo(20), "a/a.go", "b/b.go")
	commit := r.git("rev-parse", "HEAD")
	r.git("branch", "before")
	r.commitChange(daysAgo(10), "a/a.go", "c.go")
	for name, want := range map[string]map[string]int{
		"v1": {"a/a.go": 1}, "before": {"a/a.go": 2, "b/b.go": 1}, commit: {"a/a.go": 2, "b/b.go": 1}, commit[:12]: {"a/a.go": 2, "b/b.go": 1},
		"HEAD~2": {"a/a.go": 1}, "HEAD": {"a/a.go": 3, "b/b.go": 1, "c.go": 1},
	} {
		history, err := revisionOf(t, filepath.Join(r.dir, "a"), name).Read(6, present)

		if err != nil {
			t.Fatal(err)
		}
		wantCommits(t, history, want)
		if whole := read(t, r.dir, 6); history.Root != whole.Root {
			t.Errorf("the root of the history of %s is %s, want %s", name, history.Root, whole.Root)
		}
	}
}

func TestARevisionThatDoesNotExistIsSaidSo(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(1), "a.go")
	for _, name := range []string{"mian", "", "HEAD~5", "a.go", "0123456789012345678901234567890123456789", "0123", "012"} {
		got, err := churn.RevisionOf(r.dir, name)

		want := "the revision " + name + " does not exist in the repository"
		if !errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
			t.Errorf("the revision %q is %+v with the error %v, want %q", name, got, err, want)
		}
	}
	if _, err := churn.RevisionOf(t.TempDir(), "HEAD"); !errors.Is(err, churn.ErrNoRepository) {
		t.Errorf("the error of a directory in no repository is %v, want %v", err, churn.ErrNoRepository)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := churn.RevisionOf(r.dir, "HEAD"); !errors.Is(err, churn.ErrNoGit) {
		t.Errorf("the error with no git is %v, want %v", err, churn.ErrNoGit)
	}
}

func TestANameOfSomethingElseThanACommitIsRefused(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(1), "a.go")
	for _, name := range []string{"^HEAD", "--all", "-q", "HEAD..HEAD", "HEAD...HEAD", "HEAD:a.go", r.git("rev-parse", "HEAD^{tree}")} {
		got, err := churn.RevisionOf(r.dir, name)

		want := "the revision " + name + " is not that of a commit: give the name of one, of a branch or of a tag"
		if !errors.Is(err, churn.ErrNoCommitName) || err.Error() != want {
			t.Errorf("the revision %q is %+v with the error %v, want %q", name, got, err, want)
		}
	}
}

func TestTheStartOfTheNamesOfManyCommitsIsToldAsAmbiguousWithEach(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go")
	tree := r.git("rev-parse", "HEAD^{tree}")
	started := map[string][]string{} // the names of the commits by their first four digits
	for number := range 100000 {
		r.t.Setenv("GIT_AUTHOR_DATE", daysAgo(9).Format(time.RFC3339))
		r.t.Setenv("GIT_COMMITTER_DATE", daysAgo(9-number%2).Format(time.RFC3339))
		name := r.git("commit-tree", "-m", fmt.Sprint(number), tree)
		start := name[:4]
		if started[start] = append(started[start], name); len(started[start]) < 2 {
			continue
		}

		_, err := churn.RevisionOf(r.dir, start)

		if !errors.Is(err, churn.ErrAmbiguous) || !strings.HasPrefix(err.Error(), "the revision "+start+" is ambiguous: git has 2 commits that start so ("+start) {
			t.Errorf("the error of %s is %v, want one that says that it is ambiguous", start, err)
		}
		for _, name := range started[start] {
			if !strings.Contains(fmt.Sprint(err), name[:5]) {
				t.Errorf("the error is %v, want it to name %s", err, name)
			}
			revisionOf(t, r.dir, name)
		}
		return
	}
	t.Error("no two commits start alike, so this test shows nothing")
}

func TestARevisionThatAShallowCloneDoesNotHaveIsToldWithHowToFetchIt(t *testing.T) {
	r := newRepository(t)
	for day := range 3 {
		r.commitChange(daysAgo(9-day), "a.go")
	}
	r.git("branch", "before", "HEAD~1")
	shallow := r.clone("--depth=1")
	for _, name := range []string{"before", "HEAD~2"} {
		_, err := churn.RevisionOf(shallow.dir, name)

		want := "the repository is a shallow clone that does not have the revision " + name + "; fetch the whole history with " +
			"`git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a GitHub workflow"
		if !errors.Is(err, churn.ErrShallow) || errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
			t.Errorf("the error of the revision %s is %v, want %q", name, err, want)
		}
	}
	revisionOf(t, shallow.dir, "HEAD")

	shallow.git("fetch", "--quiet", "--unshallow")

	revisionOf(t, shallow.dir, "HEAD~2")
}

func TestARevisionThatOnlyARemoteHasIsToldWithTheNameToGive(t *testing.T) {
	r := newRepository(t)
	for day := range 2 {
		r.commitChange(daysAgo(9-day), "a.go")
	}
	r.git("branch", "team/topic")
	for _, clone := range []repository{r.clone(), r.clone("--depth=1", "--no-single-branch")} {
		clone.git("remote", "add", "fork", r.dir)
		clone.git("fetch", "--quiet", "fork", "main:refs/remotes/fork/main", "main:refs/remotes/fork/only")
		clone.git("checkout", "--quiet", "--detach")
		clone.git("branch", "--quiet", "--delete", "--force", "main")
		for name, remote := range map[string]string{"main": "origin/main", "team/topic": "origin/team/topic", "only": "fork/only"} {
			_, err := churn.RevisionOf(clone.dir, name)

			want := "the revision " + name + " does not exist in the repository, but the branch " + remote + " of a remote does: give " + remote + " in its place"
			if !errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
				t.Errorf("the error of the revision %s is %v, want %q", name, err, want)
			}
			revisionOf(t, clone.dir, remote)
		}
		for _, name := range []string{"topic", "mai", "m*", "in/main"} {
			if _, err := churn.RevisionOf(clone.dir, name); err == nil || strings.Contains(err.Error(), "remote") {
				t.Errorf("the error of the revision %s is %v, want one that names no branch of a remote", name, err)
			}
		}
	}
}
