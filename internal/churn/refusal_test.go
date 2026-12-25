package churn_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// The sign that is read from the files of git has to say what git says of the same checkout where it reads it.
func TestTheSignOfASparseCheckoutThatGitRefusesIsWhatGitTellsWhereItReadsIt(t *testing.T) {
	for name, test := range map[string]struct {
		prepare  func(clone, linked repository)
		ofClone  bool
		ofLinked bool
	}{
		"nothing is sparse": {func(_, _ repository) {}, false, false},
		"the clone":         {func(clone, _ repository) { clone.lookOnlyIn("a") }, true, false},
		"the linked one":    {func(_, linked repository) { linked.lookOnlyIn("a") }, false, true},
		"no more, with the list still there": {func(clone, _ repository) {
			clone.lookOnlyIn("a")
			clone.git("sparse-checkout", "disable")
		}, false, false},
		"the setting alone": {func(clone, _ repository) { clone.git("config", "core.sparseCheckout", "true") }, false, false},
		"the setting of the clone for all, by hand": {func(clone, _ repository) {
			clone.git("config", "core.sparseCheckout", "yes")
			clone.put(map[string]string{".git/info/sparse-checkout": "/a/\n"})
			clone.git("read-tree", "-m", "-u", "HEAD")
		}, true, false},
		"a setting with no value, in other letters and in the line of its section": {func(clone, _ repository) {
			clone.put(map[string]string{".git/info/sparse-checkout": "/a/\n", ".git/config": "[CORE] SparseCheckout\n# [other]\n[core]\n\trepositoryformatversion = 0\n"})
			clone.git("read-tree", "-m", "-u", "HEAD")
		}, true, false},
		"a setting that is turned off later": {func(clone, _ repository) {
			clone.put(map[string]string{".git/info/sparse-checkout": "/a/\n", ".git/config": "[core]\n\tsparseCheckout = true\n[other]\n\tx = 1\n[core]\n\tsparseCheckout = \"off\"\n"})
			clone.git("read-tree", "-m", "-u", "HEAD")
		}, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			r.commitChange(daysAgo(9), "go.mod", "a/a.go", "b/b.go")
			clone := r.clone()
			linked := repository{t: t, dir: filepath.Join(t.TempDir(), "linked")}
			clone.git("worktree", "add", "--quiet", "-b", "other", linked.dir)
			test.prepare(clone, linked)
			for place, want := range map[string]bool{clone.dir: test.ofClone, linked.dir: test.ofLinked} {
				_, lacks, err := churn.NotCheckedOut(place)
				if err != nil || len(lacks.Files) > 0 != want {
					t.Fatalf("git says that %s lacks %q (error %v), want some: %t", place, lacks.Files, err, want)
				}
			}
			t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
			for place, want := range map[string]bool{clone.dir: test.ofClone, linked.dir: test.ofLinked} {
				_, _, err := churn.NotCheckedOut(place)

				got, isRefused := churn.RefusalOf(place, err)

				if !isRefused || !got.IsOfAnotherOwner || got.IsSparse != want {
					t.Errorf("the refusal of %s is %+v, %t (error %v); want one for its owner that is sparse: %t", place, got, isRefused, err, want)
				}
			}
		})
	}
}

func TestWhatHasTheMarkOfARepositoryIsRefusedOnlyWhenItMayBeOne(t *testing.T) {
	for name, test := range map[string]struct {
		mark string // the path of a file to write in the directory
		text string
		want string // the words of the refusal, empty for none
	}{
		"a directory with nothing of git":         {".git/notes.txt", "no repository\n", ""},
		"a file that names a directory not there": {".git", "gitdir: ../nowhere\n", "not a git repository: "},
	} {
		t.Run(name, func(t *testing.T) {
			isolateGit(t)
			r := repository{t: t, dir: t.TempDir()} // with no repository above, which git would answer for
			r.put(map[string]string{"lib/" + test.mark: test.text})
			place := filepath.Join(r.dir, "lib")
			_, _, err := churn.NotCheckedOut(place)

			got, isRefused := churn.RefusalOf(place, err)

			if isRefused != (test.want != "") || len(got.Words) < len(test.want) || got.Words[:len(test.want)] != test.want || got.IsOfAnotherOwner || got.IsSparse {
				t.Errorf("the refusal is %+v, %t (error %v), want the words %q and no sign", got, isRefused, err, test.want)
			}
		})
	}
}

// With its directory of git closed, git takes the place for one of the repository above it, and says nothing.
func TestARepositoryWithFilesOfGitThatCannotBeOpenedIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the permissions of a file stop neither root nor, as they are set here, a program on Windows")
	}
	for closed, want := range map[string]churn.Refusal{
		".git":        {Words: "its .git cannot be opened"},
		".git/config": {Words: "unable to access '.git/config': Permission denied", IsSparse: true}, // its list is there
	} {
		r, inside := newRepository(t), sparseClone(t)
		place := filepath.Join(r.dir, "lib")
		if err := os.Rename(inside.dir, place); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(place, filepath.FromSlash(closed))
		mode := stat(t, file).Mode()
		if err := os.Chmod(file, 0); err != nil {
			t.Fatal(err)
		}
		_, _, err := churn.NotCheckedOut(place)

		got, isRefused := churn.RefusalOf(place, err)

		if chmodErr := os.Chmod(file, mode); chmodErr != nil {
			t.Fatal(chmodErr)
		}
		if !isRefused || got != want {
			t.Errorf("with %s closed the refusal is %+v, %t (error %v), want %+v", closed, got, isRefused, err, want)
		}
	}
}
