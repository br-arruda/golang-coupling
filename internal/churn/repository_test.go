package churn_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// The variables that turn the program of the tests into a git that does as the real one, of the path in the first, except
// for what the second says. The third is the file in which tellsWhatItIsTold writes.
const (
	realGit  = "TEST_REAL_GIT"
	otherGit = "TEST_OTHER_GIT"
	toldGit  = "TEST_TOLD_GIT"
)

// What the other git does.
const (
	saysInOtherWords   = "says in other words"
	forgetsTheVariable = "forgets the variable"
	tellsWhatItIsTold  = "tells what it is told"
	keepsTheIndex      = "keeps the index that it is given" // in the file of the third variable
	saysThatItIs       = "says that it is "                 // and what it answers for its version
	knowsNoCheckRules  = "check-rules"                      // as none before 2.41 does
	knowsNoSparse      = "sparse-checkout"
	comparesNoTree     = "diff-index"
	givesNoObject      = "neither a text nor a list of files"
)

func TestMain(m *testing.M) {
	path := os.Getenv(realGit)
	if path == "" {
		status := m.Run()
		if err := os.RemoveAll(replaced.directory); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(status)
	}
	if version, isOther := strings.CutPrefix(os.Getenv(otherGit), saysThatItIs); isOther && os.Args[len(os.Args)-1] == "version" {
		fmt.Println(version)
		return
	}
	command := exec.Command(path, os.Args[1:]...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	switch does := os.Getenv(otherGit); does {
	case knowsNoCheckRules, knowsNoSparse, comparesNoTree:
		if slices.Contains(os.Args, does) {
			_, _ = os.Stderr.WriteString("usage: git\n")
			os.Exit(129)
		}
	case givesNoObject:
		if slices.Contains(os.Args, "cat-file") || slices.Contains(os.Args, "ls-tree") {
			os.Exit(128)
		}
	case saysInOtherWords:
		command.Stderr = nil
	case forgetsTheVariable:
		command.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=0")
	case keepsTheIndex:
		if index := os.Getenv("GIT_INDEX_FILE"); index != os.DevNull {
			content, err := os.ReadFile(index)
			if err := errors.Join(err, os.WriteFile(os.Getenv(toldGit), content, 0o600)); err != nil {
				panic(err)
			}
		}
	case tellsWhatItIsTold:
		if err := tell(os.Getenv(toldGit)); err != nil {
			panic(err)
		}
	}
	if err := command.Run(); err != nil {
		if command.Stderr == nil {
			_, _ = os.Stderr.WriteString("fatal: said in other words\n")
		}
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exit.ExitCode()) // of some commands, a status is an answer
		}
		os.Exit(128)
	}
}

// tell adds to the file what git was told: the variables that matter to a reader and the arguments.
func tell(name string) error {
	file, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	var words []string
	for _, variable := range []string{"GIT_NO_LAZY_FETCH", "GIT_ALLOW_PROTOCOL", "GIT_OPTIONAL_LOCKS", "GIT_INDEX_FILE"} {
		words = append(words, variable+"="+os.Getenv(variable))
	}
	_, err = file.WriteString(strings.Join(append(words, os.Args[1:]...), " ") + "\n")
	return errors.Join(err, file.Close())
}

// replaced is where the other git is, which is the same program whatever it does. It has some megabytes, so it is written once.
var replaced struct{ directory string }

// replaceGit puts a git that does this in the place of the one of the machine.
func replaceGit(t *testing.T, does string) {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if replaced.directory == "" {
		tests, notNamed := os.Executable()
		program, notRead := os.ReadFile(tests)
		directory, notMade := os.MkdirTemp("", "other-git-")
		if err := errors.Join(notNamed, notRead, notMade); err != nil {
			t.Fatal(err)
		}
		replaced.directory = directory
		// The ending is what makes it a program on Windows, and means nothing elsewhere.
		if err := os.WriteFile(filepath.Join(directory, "git"+filepath.Ext(path)), program, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(realGit, path)
	t.Setenv(otherGit, does)
	t.Setenv("PATH", replaced.directory)
}

// repository is a temporary git repository that no setting of the machine reaches.
type repository struct {
	t   *testing.T
	dir string
}

func newRepository(t *testing.T, options ...string) repository {
	t.Helper()
	return newRepositoryIn(t, t.TempDir(), options...)
}

// newRepositoryIn is a new repository in this directory, started with these options of git init.
func newRepositoryIn(t *testing.T, directory string, options ...string) repository {
	t.Helper()
	isolateGit(t)
	gittest.Init(t, directory, options...)
	return repository{t: t, dir: directory}
}

// made is a commit of a history that is written at once.
type made struct {
	at               time.Time
	changed, removed []string
}

// on is what commitChange would commit at that moment.
func on(at time.Time, files ...string) made { return made{at: at, changed: files} }

func (m made) without(files ...string) made {
	m.removed = files
	return m
}

// historyOf is a repository with these commits, which one git writes in place of two for each. Nothing is checked out: a test that
// wants the files, and not only the history, asks for them with checkOut.
func historyOf(t *testing.T, all ...made) repository {
	t.Helper()
	r := newRepository(t)
	r.imports(all...)
	return r
}

// imports writes these commits in a repository that has none, and gives their names.
func (r repository) imports(all ...made) []string {
	r.t.Helper()
	has := map[string]string{}
	var commits []gittest.Commit
	for _, each := range all {
		files := map[string]string{}
		for _, file := range each.changed {
			has[file] += oneMoreLine(file)
			files[file] = has[file]
		}
		commits = append(commits, gittest.Commit{At: each.at, Files: files, Removed: each.removed})
	}
	return gittest.Import(r.t, r.dir, commits...)
}

// checkOut gives the working tree the files of the last commit.
func (r repository) checkOut() {
	r.t.Helper()
	r.git("reset", "--quiet", "--hard")
}

// knowsItsFiles has the index of a checkout that was copied take the files for those that it knows. Without it git leaves each file
// where it is that a sparse checkout would remove, as one that may have changed.
func (r repository) knowsItsFiles() repository {
	r.t.Helper()
	r.git("update-index", "-q", "--refresh")
	return r
}

// kept has the directories that several tests want, each as it was made for the first of them. No two of these tests run together.
var kept = map[string]gittest.Tree{}

// copyOf is a directory of its own for this test, with what is made in the first one of this name.
func copyOf(t *testing.T, name string, make func(directory string)) string {
	t.Helper()
	isolateGit(t)
	directory := t.TempDir()
	if tree, isThere := kept[name]; isThere {
		tree.Write(t, directory)
		return directory
	}
	make(directory)
	kept[name] = gittest.TreeOf(t, directory)
	return directory
}

func isolateGit(t *testing.T) {
	t.Helper()
	for _, variable := range os.Environ() {
		if name, value, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, value) // registers the return of the value after the test
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	settings := filepath.Join(t.TempDir(), "only.gitconfig")
	// Git starts no maintenance after a commit or a fetch, with its name of now nor with the one before git 2.29: it goes on
	// after the command ends and changes the files of the repository under the test.
	// What is written is not awaited on the disk, as git does on Windows for each object.
	if err := os.WriteFile(settings, []byte("[maintenance]\n\tauto = false\n[gc]\n\tauto = 0\n[core]\n\tfsync = none\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "Someone")
		t.Setenv("GIT_"+role+"_EMAIL", "someone@example.com")
	}
}

func (r repository) git(args ...string) string {
	r.t.Helper()
	command := exec.Command("git", args...)
	command.Dir = r.dir
	output, err := command.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// change gives each file a content it never had, and leaves the commit to the caller.
func (r repository) change(files ...string) {
	r.t.Helper()
	for _, file := range files {
		full := filepath.Join(r.dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			r.t.Fatalf("%q", err)
		}
		before, err := os.ReadFile(full)
		if err != nil && !os.IsNotExist(err) {
			r.t.Fatalf("%q", err)
		}
		if err := os.WriteFile(full, append(before, oneMoreLine(file)...), 0o600); err != nil {
			r.t.Fatalf("%q", err)
		}
	}
}

func oneMoreLine(file string) string { return "// one more line of " + file + "\n" }

// commit records everything that differs in the working tree, as done at that moment.
func (r repository) commit(at time.Time) {
	r.t.Helper()
	r.t.Setenv("GIT_AUTHOR_DATE", at.Format(time.RFC3339))
	r.t.Setenv("GIT_COMMITTER_DATE", at.Format(time.RFC3339))
	r.git("add", "--all")
	r.git("commit", "--quiet", "--message", "a change")
}

func (r repository) commitChange(at time.Time, files ...string) {
	r.t.Helper()
	r.change(files...)
	r.commit(at)
}

// clone copies the repository as from another machine, with these options of git.
func (r repository) clone(options ...string) repository {
	r.t.Helper()
	return r.cloneTo(filepath.Join(r.t.TempDir(), "clone"), options...)
}

func (r repository) cloneTo(directory string, options ...string) repository {
	r.t.Helper()
	r.git(append(append([]string{"clone", "--quiet", "--no-local"}, options...), r.dir, directory)...)
	return repository{t: r.t, dir: directory}
}

// cloneBeside makes the clone in the directory of that name beside the repository, and has it know the repository by where it is from
// there, so that a copy of the two has its own.
func (r repository) cloneBeside(options ...string) repository {
	r.t.Helper()
	clone := r.cloneTo(filepath.Join(filepath.Dir(r.dir), "clone"), options...)
	clone.git("config", "remote.origin.url", "../"+filepath.Base(r.dir))
	return clone
}

// present is the moment at which the tests read a history, whatever the clock of the machine says.
var present = time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC)

func daysAgo(days int) time.Time { return present.AddDate(0, 0, -days) }
