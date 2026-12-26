package churn_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

func TestAHistoryIsTheSameWhenAnotherOfTheRepositoryIsKnown(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(200), "old.go")
	r.commitChange(daysAgo(30), "a/a.go", "a/a_test.go")
	r.commitChange(daysAgo(29), inDirectories(8, "one.go")...)
	r.git("checkout", "--quiet", "-b", "other")
	r.commitChange(daysAgo(28), "b/b.go")
	r.git("checkout", "--quiet", "main")
	r.commitChange(daysAgo(20), "a/a.go", "notes.md")
	r.git("merge", "--quiet", "--no-edit", "other")
	r.git("checkout", "--quiet", "-b", "apart", "HEAD~1")
	r.commitChange(daysAgo(10), "a/a.go", "c/c.go")
	r.git("checkout", "--quiet", "main")
	whole, place := read(t, r.dir, 6), located(t, r.dir)
	for _, name := range []string{"HEAD", "HEAD~1", "HEAD~3", "other", "apart"} {
		revision := revisionIn(t, place, name)
		want, err := revision.Read(6, present, churn.History{}, everything)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 { // what is known stays as it was
			if got, err := revision.Read(6, present, whole, everything); !reflect.DeepEqual(got, want) || err != nil {
				t.Errorf("the history of %s is %+v with the error %v, want %+v and none", name, got, err, want)
			}
		}
	}
}

// What a commit did is shared whole. What is part of the project may not be the same at the two moments: a directory that is no
// part of it now, as one that was given a go.mod, was one of its packages at the revision, and the other way around. So is one that
// is test support at one of them alone.
func TestWhatIsPartOfTheProjectIsAskedForEachHistoryAndNotTakenWithWhatIsKnown(t *testing.T) {
	r := historyOf(t,
		on(daysAgo(30), "a/a.go", "b/b.go", "b/b_test.go"),
		on(daysAgo(29), "b/b.go"),
		on(daysAgo(28), append(inDirectories(churn.MaxDirectories, "one.go"), "b/b.go")...), // wide only with b
		on(daysAgo(27), "a/a.go", "c.go"))
	with := func(b churn.Part) func(string) churn.Part {
		return func(directory string) churn.Part {
			if filepath.Base(directory) == "b" {
				return b
			}
			return churn.OfProduct
		}
	}
	withoutB, bOfTests := with(churn.NoPart), with(churn.OfTests)
	place := located(t, r.dir)
	revision := revisionIn(t, place, "HEAD~1")
	for _, test := range []struct {
		name      string
		now, then func(string) churn.Part
		wide      int
	}{
		{"no part of it any more", withoutB, everything, 1}, {"part of it only now", everything, withoutB, 0},
		{"test support only now", bOfTests, everything, 1}, {"no test support any more", everything, bOfTests, 0},
	} {
		now, err := place.Read(6, present, test.now)
		if err != nil {
			t.Fatal(err)
		}
		want, err := revision.Read(6, present, churn.History{}, test.then)
		if err != nil {
			t.Fatal(err)
		}

		got, err := revision.Read(6, present, now, test.then)

		if !reflect.DeepEqual(got, want) || err != nil {
			t.Errorf("with a directory that is %s, the history is %+v with the error %v, want %+v and none", test.name, got, err, want)
		}
		if _, isThere := got.DirectoryCommits["b"]; got.Wide != test.wide || isThere != (test.wide == 1) {
			t.Errorf("with a directory that is %s, the history is %+v, want %d wide commits, and b in it only where it is of the product", test.name, got, test.wide)
		}
	}
}

// The clone lacks the lists of the files of the first commits, so to ask git what those changed is an error.
func TestOnlyTheCommitsThatAreNotKnownAreAskedOfGit(t *testing.T) {
	clone, _, origin := partialClone(t, "tree:0")
	revision := revisionOf(t, clone.dir, "HEAD")
	if _, err := revision.Read(6, present, churn.History{}, everything); err == nil {
		t.Fatal("the clone lacks nothing")
	}
	of := read(t, origin, 6)
	clone.commitChange(daysAgo(1), "a/a.go", "new/new.go")

	got, err := revisionOf(t, clone.dir, "HEAD").Read(6, present, of, everything)

	if err != nil || got.Counted != of.Counted+1 || got.Commits["a/a.go"] != of.Commits["a/a.go"]+1 || got.Commits["new/new.go"] != 1 {
		t.Errorf("the history is %+v with the error %v, want one commit more than in %+v", got, err, of)
	}
}

func TestATextThatIsKnownIsNotGivenAgain(t *testing.T) {
	r := newRepository(t)
	gittest.Import(t, r.dir, gittest.Commit{At: daysAgo(9), Files: map[string]string{"a/one.go": "one"}},
		gittest.Commit{At: daysAgo(8), Files: map[string]string{"a/one.go": "two"}})
	history := read(t, r.dir, 6)
	texts := map[churn.Version]string{}
	take := func(version churn.Version, text string) { texts[version] = text }
	first := func(version churn.Version) bool {
		return version == churn.Version(r.git("rev-parse", "HEAD~1:a/one.go"))
	}

	changes, err := history.ChangesIn([]string{"a"}, first, take)

	if len(changes) != 2 || len(texts) != 1 || texts[changes[0].Files[0].After] != "two" || err != nil {
		t.Errorf("the changes are %v, the texts %q and the error %v, want two, that of the last commit and none", changes, texts, err)
	}
}

func TestATextThatIsMissingIsCountedAmongAllThoseThatAreNeeded(t *testing.T) {
	clone, _, _ := partialClone(t, "blob:none")
	history := read(t, clone.dir, 6)
	isLast := func(version churn.Version) bool {
		return version == churn.Version(clone.git("rev-parse", "HEAD:a/a.go"))
	}

	_, alone := history.ChangesIn([]string{"a"}, noneIsKnown, func(churn.Version, string) {})
	_, known := history.ChangesIn([]string{"a"}, isLast, func(churn.Version, string) {})

	if _, isPartial := errors.AsType[churn.Partial](known); !isPartial || known.Error() != alone.Error() {
		t.Errorf("the error is %v, want %v", known, alone)
	}
}

func noneIsKnown(churn.Version) bool { return false }
