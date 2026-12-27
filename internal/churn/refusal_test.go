package churn_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// linkedClone is a clone that is not sparse and a second checkout of it.
func linkedClone(t *testing.T) (clone, linked repository) {
	t.Helper()
	directory := copyOf(t, "clone with a second checkout", func(directory string) {
		r := newRepositoryIn(t, filepath.Join(directory, "whole"))
		r.imports(on(daysAgo(9), "go.mod", "a/a.go", "b/b.go"))
		clone := r.cloneBeside()
		clone.git("worktree", "add", "--quiet", "-b", "other", filepath.Join(directory, "linked"))
	})
	clone, linked = repository{t, filepath.Join(directory, "clone")}, repository{t, filepath.Join(directory, "linked")}
	// Each of the two names where the other is, which in a copy is another place.
	clone.put(map[string]string{".git/worktrees/linked/gitdir": filepath.ToSlash(linked.dir) + "/.git\n"})
	linked.put(map[string]string{".git": "gitdir: " + filepath.ToSlash(clone.dir) + "/.git/worktrees/linked\n"})
	return clone.knowsItsFiles(), linked.knowsItsFiles()
}

// The sign that is read from the files of git has to say what git says of the same checkout where it reads it.
func TestTheSignOfASparseCheckoutThatGitRefusesIsWhatGitTellsWhereItReadsIt(t *testing.T) {
	wants := map[string]map[string]bool{} // of each case, whether each of its two checkouts is sparse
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
		"a list that takes everything": {func(clone, linked repository) {
			clone.list("# all\n\n/*\n")
			linked.list("/a/\n*\n")
		}, false, false},
		"a list that takes everything but one": {func(clone, linked repository) {
			clone.list("!/b/b.go\n/*\n")
			linked.list("/*\n!/b/\n")
		}, true, true},
		"a list that takes everything in the other form": {func(clone, _ repository) {
			clone.git("config", "core.sparseCheckoutCone", "true")
			clone.list("/*\n")
		}, false, false},
		"a list of what is at the root": {func(clone, _ repository) { clone.list("/*\n!/*/\n") }, true, false},
		"a setting that is turned off later": {func(clone, _ repository) {
			clone.put(map[string]string{".git/info/sparse-checkout": "/a/\n", ".git/config": "[core]\n\tsparseCheckout = true\n[other]\n\tx = 1\n[core]\n\tsparseCheckout = \"off\"\n"})
			clone.git("read-tree", "-m", "-u", "HEAD")
		}, false, false},
	} {
		clone, linked := linkedClone(t)
		test.prepare(clone, linked)
		wants[name] = map[string]bool{clone.dir: test.ofClone, linked.dir: test.ofLinked}
		for place, want := range wants[name] {
			_, lacks, err := churn.NotCheckedOut(place)
			if err != nil || len(lacks.Files) > 0 != want {
				t.Fatalf("with %s git says that %s lacks %q (error %v), want some: %t", name, place, lacks.Files, err, want)
			}
		}
	}
	gittest.RefuseRepositories(t)
	for name, places := range wants {
		for place, want := range places {
			_, _, err := churn.NotCheckedOut(place)

			got, isRefused := churn.RefusalOf(place, err)

			if !isRefused || !got.IsOfAnotherOwner || got.IsSparse != want {
				t.Errorf("with %s the refusal of %s is %+v, %t (error %v); want one for its owner that is sparse: %t", name, place, got, isRefused, err, want)
			}
		}
	}
}

func TestWhatHasTheMarkOfARepositoryIsRefusedOnlyWhenItMayBeOne(t *testing.T) {
	for name, test := range map[string]struct {
		mark string // the path of a file to write in the directory
		text string
		want bool
	}{
		"a directory with nothing of git":         {".git/notes.txt", "no repository\n", false},
		"a file that names a directory not there": {".git", "gitdir: ../nowhere\n", true},
		"a file that names nothing":               {".git", "nothing\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			isolateGit(t)
			r := repository{t: t, dir: t.TempDir()} // with no repository above, which git would answer for
			r.put(map[string]string{"lib/" + test.mark: test.text})
			place := filepath.Join(r.dir, "lib")
			_, _, err := churn.NotCheckedOut(place)

			got, isRefused := churn.RefusalOf(place, err)

			// The words are those of this git, whatever they are.
			if isRefused != test.want || isRefused && (got.Words == "" || !strings.Contains(err.Error(), "fatal: "+got.Words)) || got.IsOfAnotherOwner || got.IsSparse {
				t.Errorf("the refusal is %+v, %t (error %v), want one: %t, with the words of git and no sign", got, isRefused, err, test.want)
			}
		})
	}
}

// Only the name of a setting is read in what git says, and it is the same in the words of git 2.34, 2.53 and 2.56 for another owner.
// Any other words, those that no git has yet too, are told as they are, and the repository is refused by them all the same.
func TestTheWordsOfGitDecideNothingButWhoseTheRepositoryIs(t *testing.T) {
	clone := sparseClone(t)
	for said, want := range map[string]churn.Refusal{
		"fatal: detected dubious ownership in repository at '/r'\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory /r\n": {
			IsOfAnotherOwner: true, Words: "detected dubious ownership in repository at '/r'", IsSparse: true},
		"fatal: unsafe repository ('/r' is owned by someone else)\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory /r\n": {
			IsOfAnotherOwner: true, Words: "unsafe repository ('/r' is owned by someone else)", IsSparse: true},
		"fatal: not a git repository: /nowhere\n":                                {Words: "not a git repository: /nowhere", IsSparse: true},
		"fatal: gitfile does not point to a valid repository: /r/.git\n":         {Words: "gitfile does not point to a valid repository: /r/.git", IsSparse: true},
		"fatal: not a git repository (or any of the parent directories): .git\n": {Words: "not a git repository (or any of the parent directories): .git", IsSparse: true},
		"warning: first\nfatal: in words that no git has yet\nhint: do this\n":   {Words: "in words that no git has yet", IsSparse: true},
		"with no mark\n": {Words: "with no mark", IsSparse: true},
	} {
		err := fmt.Errorf("%w: %w", churn.ErrGitFailed, &exec.ExitError{Stderr: []byte(said)})

		if got, isRefused := churn.RefusalOf(clone.dir, err); !isRefused || got != want {
			t.Errorf("where git says %q the refusal is %+v, %t; want %+v", said, got, isRefused, want)
		}
	}
	ask := exec.Command("git", "config", "--get", "no.such")
	ask.Dir = clone.dir
	_, silent := ask.Output()
	if got, isRefused := churn.RefusalOf(clone.dir, silent); !isRefused || got.Words != "exit status 1" {
		t.Errorf("where git says nothing the refusal is %+v, %t (error %v); want how it ended", got, isRefused, silent)
	}
}

// A clone may lose a part of its .git, as in a copy that was cut short. Git then tells nothing of what the checkout does not have, or
// takes it for no repository.
func TestASparseCloneThatLostAPartOfItsGitIsRefused(t *testing.T) {
	for _, lost := range []string{"index", "HEAD", "objects", "refs"} {
		for _, isSparse := range []bool{true, false} {
			clone := sparseClone(t)
			if !isSparse {
				clone.git("sparse-checkout", "disable")
			}
			if err := os.RemoveAll(filepath.Join(clone.dir, ".git", lost)); err != nil {
				t.Fatal(err)
			}
			_, _, err := churn.NotCheckedOut(clone.dir)

			got, isRefused := churn.RefusalOf(clone.dir, err)

			if isSparse && (!isRefused || !got.IsSparse || got.Words == "") {
				t.Errorf("without its %s the refusal of a sparse clone is %+v, %t (error %v), want one that is sparse", lost, got, isRefused, err)
			}
			if !isSparse && lost == "index" && (isRefused || err != nil) || got.IsSparse != isSparse {
				t.Errorf("without its %s the refusal of a clone is %+v, %t (error %v); want it as sparse: %t", lost, got, isRefused, err, isSparse)
			}
		}
	}
}

func TestGitIsAskedForItsOwnWordsWhateverTheLanguageOfThePerson(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a script cannot be the git")
	}
	clone := sparseClone(t)
	tools := t.TempDir()
	const script = "#!/bin/sh\nif [ \"$LC_ALL\" = C ]; then echo 'warning: first' >&2; echo 'fatal: the cause' >&2; else echo 'Warnung: zuerst' >&2; echo 'Schwerwiegend: der Grund' >&2; fi\nexit 128\n"
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	_, _, err := churn.NotCheckedOut(clone.dir)

	if got, _ := churn.RefusalOf(clone.dir, err); got.Words != "the cause" {
		t.Errorf("the refusal is %+v (error %v), want the words after the mark", got, err)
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

// list makes the checkout sparse with this list, as it is.
func (r repository) list(patterns string) {
	r.t.Helper()
	r.git("config", "extensions.worktreeConfig", "true")
	r.git("config", "--worktree", "core.sparseCheckout", "true")
	r.put(map[string]string{"list": patterns})
	directory := r.git("rev-parse", "--absolute-git-dir")
	if err := os.MkdirAll(filepath.Join(directory, "info"), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(r.dir, "list"), filepath.Join(directory, "info", "sparse-checkout")); err != nil {
		r.t.Fatal(err)
	}
	r.git("read-tree", "-m", "-u", "HEAD")
}

// Which files such a list leaves out is what the index says, so without it a person is told that nobody knows.
func TestAListThatMayTakeEverythingIsTakenAsOneThatDoesNot(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/a.go", "b/b.go")
	r.list("/a/\n/b/\n")
	if _, lacks, err := churn.NotCheckedOut(r.dir); err != nil || len(lacks.Files) > 0 {
		t.Fatalf("git leaves out %q (error %v), want nothing", lacks.Files, err)
	}
	gittest.RefuseRepositories(t)
	_, _, err := churn.NotCheckedOut(r.dir)

	if got, isRefused := churn.RefusalAt(filepath.Join(r.dir, "a"), err); !isRefused || !got.IsSparse {
		t.Errorf("the refusal is %+v, %t, want one that is sparse", got, isRefused)
	}
}

// Git was there and was asked for nothing, or did not start: each has its own remedy.
func TestWhyGitWasNotAskedIsToldApart(t *testing.T) {
	clone := sparseClone(t)
	for name, test := range map[string]struct {
		err  error
		want churn.Refusal
	}{
		"no git":                 {churn.ErrNoGit, churn.Refusal{Unasked: churn.NotInstalled, Words: "git is not installed", IsSparse: true}},
		"an index":               {churn.UnreadIndex{Why: "is odd"}, churn.Refusal{Unasked: churn.IndexUnread, Words: "the index of the repository is odd", Remedy: churn.UnreadIndex{}.Remedy(), IsSparse: true}},
		"a partial clone":        {churn.Partial{Lacks: "lists"}, churn.Refusal{Unasked: churn.ListsMissing, Words: "the repository is a partial clone that lacks lists", IsSparse: true}},
		"one that is no program": {fmt.Errorf("%w: permission denied", churn.ErrGitFailed), churn.Refusal{Words: "permission denied", IsSparse: true}},
	} {
		if got, isRefused := churn.RefusalAt(filepath.Join(clone.dir, "a"), test.err); !isRefused || got != test.want {
			t.Errorf("%s: the refusal is %+v, %t; want %+v", name, got, isRefused, test.want)
		}
	}
	for _, err := range []error{nil, os.ErrNotExist} {
		if got, isRefused := churn.RefusalAt(clone.dir, err); isRefused {
			t.Errorf("with the error %v the refusal is %+v, want none", err, got)
		}
	}
}
