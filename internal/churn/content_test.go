package churn_test

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// write gives a file of the repository this content, and leaves the commit to the caller.
func (r repository) write(file, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// wantChanges compares the changes of these directories, each as the texts before and after of its files by their paths. A
// version that there is not is told apart from an empty file.
func wantChanges(t *testing.T, history churn.History, directories []string, want ...map[string][2]string) {
	t.Helper()
	texts := map[churn.Version]string{}
	changes, err := history.ChangesIn(directories, func(version churn.Version, text string) {
		if _, again := texts[version]; again {
			t.Errorf("the text %q is given again", text)
		}
		texts[version] = "text: " + text
	})
	if err != nil {
		t.Fatal(err)
	}
	told := func(version churn.Version) string { return cmp.Or(texts[version], "none") }
	var got []map[string][2]string
	for _, change := range changes {
		files := map[string][2]string{}
		for _, file := range change.Files {
			files[file.Path] = [2]string{told(file.Before), told(file.After)}
		}
		got = append(got, files)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the changes of %q are\n%q, want\n%q", directories, got, want)
	}
}

func TestEachCommitGivesTheTwoVersionsOfTheFilesThatItChangedInTheDirectoriesAskedFor(t *testing.T) {
	r := newRepository(t)
	r.write("a/one.go", "one")
	r.write("a/empty.go", "")
	r.write("a/below/deep.go", "deep")
	r.write("b/other.go", "other")
	r.write("main.go", "main\n\nwith lines\n")
	r.commit(daysAgo(9))
	r.write("a/one.go", "one, changed")
	r.write("a/two é.go", "two")
	r.write("a/one_test.go", "a test")
	r.write("a/notes.md", "notes")
	r.write("b/other.go", "other, changed")
	r.commit(daysAgo(8))
	r.write("b/other.go", "other, again")
	r.write("a/two_test.go", "a test")
	r.commit(daysAgo(7))
	r.git("rm", "--quiet", "a/one.go")
	r.commit(daysAgo(6))
	history := read(t, r.dir, 6)

	wantChanges(t, history, []string{"a", "."},
		map[string][2]string{"a/one.go": {"text: one, changed", "none"}},
		map[string][2]string{"a/one.go": {"text: one", "text: one, changed"}, "a/two é.go": {"none", "text: two"}},
		map[string][2]string{"a/one.go": {"none", "text: one"}, "a/empty.go": {"none", "text: "}, "main.go": {"none", "text: main\n\nwith lines\n"}},
	)
	wantChanges(t, history, []string{"a/below"}, map[string][2]string{"a/below/deep.go": {"none", "text: deep"}})
	wantChanges(t, history, []string{"nowhere"})
	wantChanges(t, history, nil)
}

func TestTheSameContentHasTheSameIdentityWhereverItIs(t *testing.T) {
	r := newRepository(t)
	r.write("a/one.go", "one")
	r.commit(daysAgo(9))
	r.git("mv", "a/one.go", "a/two.go")
	r.commit(daysAgo(8))

	changes, err := read(t, r.dir, 6).ChangesIn([]string{"a"}, func(churn.Version, string) {})

	if err != nil || len(changes) != 2 || len(changes[0].Files) != 2 {
		t.Fatalf("the changes are %v and the error %v, want two, the first of two files", changes, err)
	}
	removed, added, first := changes[0].Files[0], changes[0].Files[1], changes[1].Files[0]
	if removed.Before != first.After || added.After != first.After || first.After == "" {
		t.Errorf("the versions are %v, %v and %v, want the same", removed.Before, added.After, first.After)
	}
}

func TestAWideCommitGivesItsChangesTooAndIsToldApart(t *testing.T) {
	r := newRepository(t)
	r.write("a/one.go", "too old")
	r.commit(daysAgo(400))
	r.change(inDirectories(8, "one.go")...)
	r.write("a/one.go", "of a wide commit")
	r.commit(daysAgo(9))
	r.write("a/one.go", "of another commit")
	r.commit(daysAgo(8))

	history := read(t, r.dir, 6)

	wantNumbers(t, history, 1, 1)
	wantChanges(t, history, []string{"a"},
		map[string][2]string{"a/one.go": {"text: of a wide commit", "text: of another commit"}},
		map[string][2]string{"a/one.go": {"text: too old", "text: of a wide commit"}},
	)
	changes, err := history.ChangesIn([]string{"a"}, func(churn.Version, string) {})
	if err != nil || len(changes) != 2 || changes[0].Wide || !changes[1].Wide {
		t.Errorf("the changes are %+v and the error %v, want only the older one to be of a wide commit", changes, err)
	}
	if got := history.DirectoryCommits["a"]; got != 1 {
		t.Errorf("the directory has %d commits, want 1: a wide one is not among them", got)
	}
}

func TestALinkInThePlaceOfAFileIsNoVersionOfIt(t *testing.T) {
	r := newRepository(t)
	r.write("a/one.go", "one")
	r.commit(daysAgo(9))
	r.git("update-index", "--cacheinfo", "120000,"+r.git("rev-parse", "HEAD:a/one.go")+",a/one.go")
	r.git("commit", "--quiet", "--message", "a change of type")

	wantChanges(t, read(t, r.dir, 6), []string{"a"},
		map[string][2]string{"a/one.go": {"text: one", "none"}}, map[string][2]string{"a/one.go": {"none", "text: one"}})
}

func TestTheVersionsThatTheRepositoryHasAreGivenAlsoWhenAnotherIsMissing(t *testing.T) {
	r := newRepository(t)
	r.git("config", "uploadpack.allowFilter", "true")
	r.write("a/one.go", "one")
	r.commit(daysAgo(9))
	r.write("a/one.go", "one, changed")
	r.commit(daysAgo(8))
	history := read(t, r.clone("--filter=blob:none").dir, 6) // it has only the files of the last commit

	var given []string
	changes, err := history.ChangesIn([]string{"a"}, func(_ churn.Version, text string) { given = append(given, text) })

	if _, isPartial := errors.AsType[churn.Partial](err); !isPartial || changes != nil || !slices.Equal(given, []string{"one, changed"}) {
		t.Errorf("the changes are %v, the texts %q and the error %v, want none, only the text of the last commit and a partial clone",
			changes, given, err)
	}
}
