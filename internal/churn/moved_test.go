package churn_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// movesSince gives where the files that moved since the tag v1 were at it.
func movesSince(t *testing.T, r repository) map[string]string {
	t.Helper()
	moves, err := revisionOf(t, r.dir, "v1").Moves(churn.History{})
	if err != nil {
		t.Fatal(err)
	}
	return moves
}

// rename moves a directory in the working tree, and tells git nothing.
func (r repository) rename(from, to string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(to))
	if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o750), os.Rename(filepath.Join(r.dir, filepath.FromSlash(from)), full)); err != nil {
		r.t.Fatal(err)
	}
}

func TestTheFilesThatMovedSinceARevisionAreKnownByWhereTheyWereThere(t *testing.T) {
	for name, test := range map[string]struct {
		change func(r repository)
		want   map[string]string
	}{
		"nothing moved": {func(r repository) { r.commitChange(daysAgo(8), "a/x.go", "c/new.go") }, nil},
		"in a commit": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(8))
		}, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"in a commit that also changed them": {func(r repository) {
			r.rename("a", "b")
			r.commitChange(daysAgo(8), "b/x.go", "b/y.go")
		}, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"in two commits, one after the other": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.rename("b/x.go", "c/x.go")
			r.commit(daysAgo(7))
		}, map[string]string{"c/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"and back": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.rename("b", "a")
			r.commit(daysAgo(7))
		}, nil},
		"and others came in their place": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.commitChange(daysAgo(7), "a/x.go")
			r.rename("a", "c")
			r.commit(daysAgo(6))
		}, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"staged": {func(r repository) { r.git("mv", "a", "b") }, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"not staged, and changed too": {func(r repository) {
			r.rename("a", "b")
			r.change("b/x.go")
		}, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"not staged, with another name": {func(r repository) { r.rename("a/x.go", "b/z.go") }, map[string]string{"b/z.go": "a/x.go"}},
		"in a commit, and then again with no commit": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.rename("b", "c")
		}, map[string]string{"c/x.go": "a/x.go", "c/y.go": "a/y.go"}},
		"in a branch that was merged after another that changed them": {func(r repository) {
			r.git("checkout", "--quiet", "-b", "moves")
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.git("checkout", "--quiet", "main")
			r.commitChange(daysAgo(7), "c/new.go")
			r.git("merge", "--quiet", "--no-edit", "moves")
		}, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"in two branches that were merged, by the same commit": {func(r repository) {
			r.git("checkout", "--quiet", "-b", "moves")
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.git("checkout", "--quiet", "main")
			r.commitChange(daysAgo(7), "c/new.go")
			r.git("cherry-pick", "moves")
			r.git("merge", "--quiet", "--no-edit", "moves")
		}, map[string]string{"b/x.go": "a/x.go", "b/y.go": "a/y.go"}},
		"in the revision alone, that is no ancestor": {func(r repository) {
			r.git("checkout", "--quiet", "-b", "other")
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.rename("b/x.go", "c/x.go")
			r.commit(daysAgo(7))
			r.git("tag", "--force", "v1")
			r.git("checkout", "--quiet", "main")
			r.commitChange(daysAgo(7), "a/x.go")
		}, map[string]string{"a/x.go": "c/x.go", "a/y.go": "b/y.go"}},
		"before the revision": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(8))
			r.git("tag", "--force", "v1")
			r.commitChange(daysAgo(7), "b/x.go")
		}, nil},
		"removed in a commit and added in the next": {func(r repository) {
			r.git("rm", "--quiet", "-r", "a")
			r.commit(daysAgo(8))
			r.commitChange(daysAgo(7), "b/x.go")
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			r.commitChange(daysAgo(9), "a/x.go", "a/y.go", "a/README.md")
			r.git("tag", "v1")
			test.change(r)

			if got := movesSince(t, r); !maps.Equal(got, test.want) {
				t.Errorf("the files that moved are %q, want %q", got, test.want)
			}
		})
	}
}

func TestTheMovesOfAShallowCloneAreNotKnownWhereItLacksACommitSinceTheRevision(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a/x.go"), on(daysAgo(8), "b/x.go").without("a/x.go"), on(daysAgo(7), "b/x.go"))
	r.git("tag", "v1", "HEAD~2")
	shallow := r.clone("--depth=1")
	shallow.git("fetch", "--quiet", "--depth=1", "origin", "tag", "v1")

	_, err := revisionOf(t, shallow.dir, "v1").Moves(churn.History{})

	if !errors.Is(err, churn.ErrCutSince) {
		t.Errorf("the error is %v, want %v", err, churn.ErrCutSince)
	}
}

// The commits that a history has read are not asked for again.
func TestTheMovesAskGitOnlyForTheCommitsThatTheHistoryDoesNotHave(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a/x.go"), on(daysAgo(8), "b/x.go").without("a/x.go"))
	r.checkOut()
	history := read(t, r.dir, 6)
	revision := revisionOf(t, r.dir, "HEAD~1")
	told := filepath.Join(t.TempDir(), "told")
	t.Setenv(toldGit, told)
	replaceGit(t, tellsWhatItIsTold)

	moves, err := revision.Moves(history)

	if want := map[string]string{"b/x.go": "a/x.go"}; err != nil || !maps.Equal(moves, want) {
		t.Errorf("the files that moved are %q with the error %v, want %q", moves, err, want)
	}
	if asked, err := os.ReadFile(told); err != nil || strings.Contains(string(asked), "diff-tree") {
		t.Errorf("git was asked\n%s\nwith the error %v, want no diff-tree", asked, err)
	}
}
