package churn_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// textsIn are the texts of the files of a directory at a state.
func textsIn(t *testing.T, past *churn.Past, state churn.State, directory string) map[string]string {
	t.Helper()
	files, err := past.Files(state, directory)
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for name, version := range files {
		if texts[name], err = past.Text(version); err != nil {
			t.Fatal(err)
		}
	}
	return texts
}

func TestTheFilesOfADirectoryAreReadAsTheyWereBeforeAndAfterACommit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			r := newRepository(t, "--object-format="+format)
			files := map[string]string{"go.mod": "module m\n", "a/b/one.go": "one\n", "a/b/empty.txt": "", "a/b/c/deep.go": "deep\n", "a/other.go": "other\n"}
			names := gittest.Import(t, r.dir, gittest.Commit{At: daysAgo(9), Files: files},
				gittest.Commit{At: daysAgo(8), Files: map[string]string{"a/b/one.go": "one more\n", "a/b/two words.go": "two\n"}})
			first, second := names[0], names[1]
			past := read(t, r.dir, 6).Past()
			defer past.Close()

			for _, test := range []struct {
				state     churn.State
				directory string
				want      map[string]string
			}{
				{churn.After(second), "a/b", map[string]string{"one.go": "one more\n", "two words.go": "two\n", "empty.txt": ""}},
				{churn.Before(second), "a/b", map[string]string{"one.go": "one\n", "empty.txt": ""}},
				{churn.After(first), "a/b", map[string]string{"one.go": "one\n", "empty.txt": ""}},
				{churn.After(first), ".", map[string]string{"go.mod": "module m\n"}},
				{churn.Before(first), "a/b", map[string]string{}},
				{churn.Before(first), ".", map[string]string{}},
				{churn.After(first), "a/gone", map[string]string{}},
				{churn.After(first), "a/other.go", map[string]string{}},
			} {
				if got := textsIn(t, past, test.state, test.directory); !maps.Equal(got, test.want) {
					t.Errorf("at %v the directory %s has %q, want %q", test.state, test.directory, got, test.want)
				}
			}
			for directory, want := range map[string]string{"a/b": ".", ".": "."} {
				if version, in, err := past.Nearest(churn.After(second), directory, "go.mod"); version == "" || in != want || err != nil {
					t.Errorf("the go.mod nearest to %s is %q in %s, with the error %v, want one in %s", directory, version, in, err, want)
				}
			}
			if version, _, err := past.Nearest(churn.After(second), "a/b", "go.work"); version != "" || err != nil {
				t.Errorf("the go.work is %q, with the error %v, want none", version, err)
			}
		})
	}
}

func TestALinkIsNoFileOfThePast(t *testing.T) {
	r := newRepository(t)
	gittest.Import(t, r.dir, gittest.Commit{At: daysAgo(9), Files: map[string]string{"a.go": "package a\n", "to-a": "a.go"}, Links: map[string]string{"link.go": "a.go"}})
	past := read(t, r.dir, 6).Past()
	defer past.Close()

	if got := textsIn(t, past, churn.After("HEAD"), "."); got["link.go"] != "" || got["a.go"] == "" {
		t.Errorf("the files are %q, want a.go and not the link", got)
	}
}

// A git before 2.45 ends at the first object that is missing, and what comes after is still read.
func TestWhatAPartialCloneLacksOfThePastIsAnErrorAndTheRestIsReadWithAnyGit(t *testing.T) {
	for _, does := range []string{"", forgetsTheVariable} {
		t.Run(does, func(t *testing.T) {
			clone, first, _ := partialClone(t, "blob:none")
			if does != "" {
				replaceGit(t, does)
			}
			past := read(t, clone.dir, 6).Past()
			defer past.Close()
			before := stateOfObjects(t, clone.dir)

			files, err := past.Files(churn.After(first), "a")
			if err != nil || len(files) == 0 {
				t.Fatalf("the files are %v, with the error %v, want those of a", files, err)
			}
			for name, version := range files {
				if text, err := past.Text(version); !errors.Is(err, churn.ErrNotThere) {
					t.Errorf("the text of %s is %q, with the error %v, want that it is not there", name, text, err)
				}
			}
			if got := textsIn(t, past, churn.After("HEAD"), "a"); len(got) == 0 {
				t.Error("after what was missing nothing is read, want the files of the last commit")
			}
			if after := stateOfObjects(t, clone.dir); !slices.Equal(after, before) {
				t.Errorf("the objects are %q and were %q, want none fetched", after, before)
			}
		})
	}
}

func stateOfObjects(t *testing.T, directory string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(filepath.Join(directory, ".git", "objects"), func(path string, _ os.DirEntry, err error) error {
		names = append(names, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestTheCommitsOfAPairAreThoseThatCountForIt(t *testing.T) {
	r := newRepository(t)
	var commits []made
	for day := range 4 {
		commits = append(commits, on(daysAgo(20-day), "a/a.go", "b/b.go"))
	}
	want := r.imports(append(commits, on(daysAgo(9), "a/a.go"),
		on(daysAgo(8), "a/a.go", "b/b.go", "c/1.go", "d/1.go", "e/1.go", "f/1.go", "g/1.go", "h/1.go", "i/1.go"))...)[:4] // the last is a wide one
	history := read(t, r.dir, 6)
	slices.Reverse(want)

	if len(history.Pairs) != 1 {
		t.Fatalf("the pairs are %v, want one", history.Pairs)
	}
	if got := history.Together(history.Pairs[0]); !slices.Equal(got, want) || len(got) != history.Pairs[0].Commits {
		t.Errorf("the commits of the pair are %q, want %q", got, want)
	}
}
